package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const sessionCookieName = "blog_session"

type server struct {
	config    bffConfig
	client    *http.Client
	discovery *oidcDiscovery
	sessions  *sessionStore
	apiProxy  *httputil.ReverseProxy
}

func main() {
	config := bffConfig{
		Address:       environment("BFF_ADDRESS", ":8081"),
		APIURL:        environment("API_URL", "http://localhost:8080"),
		PublicURL:     strings.TrimRight(environment("BFF_PUBLIC_URL", "http://localhost:3000"), "/"),
		Auth0Domain:   environment("AUTH0_DOMAIN", ""),
		Auth0ClientID: environment("AUTH0_CLIENT_ID", ""),
		Auth0Secret:   environment("AUTH0_CLIENT_SECRET", ""),
		Auth0Audience: environment("AUTH0_AUDIENCE", ""),
		AllowedEmails: parseAllowedEmails(environment("AUTH0_ALLOWED_EMAILS", "")),
		CookieSecure:  environment("COOKIE_SECURE", "false") == "true",
	}
	if config.Auth0Domain == "" || config.Auth0ClientID == "" || config.Auth0Secret == "" || config.Auth0Audience == "" {
		log.Fatal("AUTH0_DOMAIN, AUTH0_CLIENT_ID, AUTH0_CLIENT_SECRET, and AUTH0_AUDIENCE are required")
	}
	if len(config.AllowedEmails) == 0 {
		log.Fatal("AUTH0_ALLOWED_EMAILS is required")
	}

	upstream, err := url.Parse(config.APIURL)
	if err != nil {
		log.Fatalf("invalid API_URL: %v", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	discovery, err := fetchDiscovery(client, config.Auth0Domain)
	if err != nil {
		log.Fatalf("Auth0 discovery failed: %v", err)
	}

	app := &server{
		config:    config,
		client:    client,
		discovery: discovery,
		sessions:  newSessionStore(),
		apiProxy:  httputil.NewSingleHostReverseProxy(upstream),
	}

	log.Printf("BFF listening on %s", config.Address)
	if err := http.ListenAndServe(config.Address, app.routes()); err != nil {
		log.Fatal(err)
	}
}

func (app *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", app.health)
	mux.HandleFunc("GET /auth/login", app.login)
	mux.HandleFunc("GET /auth/callback", app.callback)
	mux.HandleFunc("POST /auth/logout", app.logout)
	mux.HandleFunc("GET /auth/me", app.me)
	mux.HandleFunc("GET /auth/csrf", app.csrf)
	mux.Handle("/api/", http.StripPrefix("/api", http.HandlerFunc(app.proxyAPI)))
	return mux
}

func (app *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (app *server) login(w http.ResponseWriter, r *http.Request) {
	state, err := randomString(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal_error", "message": "could not start login"})
		return
	}
	verifier, err := randomString(48)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal_error", "message": "could not start login"})
		return
	}
	app.sessions.putPending(state, verifier)

	redirectURI := app.config.PublicURL + "/auth/callback"
	values := url.Values{
		"response_type":         {"code"},
		"client_id":             {app.config.Auth0ClientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"openid profile email post:read post:write post:delete"},
		"audience":              {app.config.Auth0Audience},
		"state":                 {state},
		"code_challenge":        {codeChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, app.discovery.AuthorizationEndpoint+"?"+values.Encode(), http.StatusFound)
}

func (app *server) callback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	pending, ok := app.sessions.takePending(state)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_login_state", "message": "login state is invalid or expired"})
		return
	}
	if providerError := r.URL.Query().Get("error"); providerError != "" {
		description := r.URL.Query().Get("error_description")
		if description == "" {
			description = providerError
		}
		log.Printf("Auth0 login failed: %s: %s", providerError, description)
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "login_failed", "message": description})
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "missing_authorization_code", "message": "authorization code is missing"})
		return
	}

	redirectURI := app.config.PublicURL + "/auth/callback"
	tokens, err := exchangeCode(app.client, app.discovery.TokenEndpoint, app.config.Auth0ClientID, app.config.Auth0Secret, code, pending.Verifier, redirectURI)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "token_exchange_failed", "message": "could not exchange authorization code"})
		return
	}

	identity, err := fetchUserinfo(app.client, app.discovery.UserinfoEndpoint, tokens.AccessToken)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "userinfo_failed", "message": "could not retrieve user information"})
		return
	}
	if !app.config.isAllowedEmail(identity.Email) {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "login_not_allowed", "message": "this account is not allowed to access the blog"})
		return
	}

	sessionID, err := randomString(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal_error", "message": "could not create session"})
		return
	}
	csrfToken, err := randomString(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal_error", "message": "could not create CSRF token"})
		return
	}

	expiresAt := time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second)
	app.sessions.putSession(sessionID, &session{
		Subject: identity.Subject, Name: identity.Name, Email: identity.Email,
		Permissions: []string{"post:read", "post:write", "post:delete"},
		AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken,
		ExpiresAt: expiresAt, CSRFToken: csrfToken,
	})
	app.setSessionCookie(w, sessionID)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (app *server) logout(w http.ResponseWriter, r *http.Request) {
	sessionID, session, ok := app.currentSession(r)
	if ok && r.Header.Get("X-CSRF-Token") != session.CSRFToken {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "csrf_failed", "message": "invalid CSRF token"})
		return
	}
	if ok {
		app.sessions.deleteSession(sessionID)
	}
	app.clearSessionCookie(w)

	response := map[string]string{"status": "logged_out"}
	if app.discovery.EndSessionEndpoint != "" {
		values := url.Values{"returnTo": {app.config.PublicURL}, "client_id": {app.config.Auth0ClientID}}
		response["logoutUrl"] = app.discovery.EndSessionEndpoint + "?" + values.Encode()
	}
	writeJSON(w, http.StatusOK, response)
}

func (app *server) me(w http.ResponseWriter, r *http.Request) {
	_, session, ok := app.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "unauthenticated", "message": "not logged in"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject": session.Subject, "name": session.Name, "email": session.Email, "permissions": session.Permissions, "csrfToken": session.CSRFToken})
}

func (app *server) csrf(w http.ResponseWriter, r *http.Request) {
	_, session, ok := app.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "unauthenticated", "message": "not logged in"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"csrfToken": session.CSRFToken})
}

func (app *server) proxyAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		_, session, ok := app.currentSession(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "unauthenticated", "message": "authentication required"})
			return
		}
		if r.Header.Get("X-CSRF-Token") != session.CSRFToken {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": "csrf_failed", "message": "invalid CSRF token"})
			return
		}

		requiredPermission := ""
		if r.Method == http.MethodPost && r.URL.Path == "/posts" {
			requiredPermission = "post:write"
		} else if (r.Method == http.MethodPatch || r.Method == http.MethodPut) && strings.HasPrefix(r.URL.Path, "/posts/") {
			requiredPermission = "post:write"
		} else if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/posts/") {
			requiredPermission = "post:delete"
		}
		if requiredPermission != "" && !session.hasPermission(requiredPermission) {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": "insufficient_permissions", "message": "insufficient permissions"})
			return
		}
		if (r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut) && strings.HasPrefix(r.URL.Path, "/posts") {
			if err := setRequestAuthor(r, session.displayName()); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_json", "message": "invalid post body"})
				return
			}
		}
	}

	_, session, ok := app.currentSession(r)
	if ok {
		if time.Now().Add(time.Minute).After(session.ExpiresAt) && session.RefreshToken != "" {
			refreshed, err := refreshTokens(app.client, app.discovery.TokenEndpoint, app.config.Auth0ClientID, app.config.Auth0Secret, session.RefreshToken)
			if err == nil {
				session.AccessToken = refreshed.AccessToken
				if refreshed.RefreshToken != "" {
					session.RefreshToken = refreshed.RefreshToken
				}
				session.ExpiresAt = time.Now().Add(time.Duration(refreshed.ExpiresIn) * time.Second)
			}
		}
		if session.AccessToken != "" {
			r.Header.Set("Authorization", "Bearer "+session.AccessToken)
		}
	}

	r.Header.Del("Cookie")
	app.apiProxy.ServeHTTP(w, r)
}

func (app *server) currentSession(r *http.Request) (string, *session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", nil, false
	}
	value, ok := app.sessions.getSession(cookie.Value)
	return cookie.Value, value, ok
}

func setRequestAuthor(r *http.Request, author string) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return err
	}
	encodedAuthor, err := json.Marshal(author)
	if err != nil {
		return err
	}
	payload["author"] = encodedAuthor

	body, err = json.Marshal(payload)
	if err != nil {
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return nil
}

func (app *server) setSessionCookie(w http.ResponseWriter, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: sessionID, Path: "/", HttpOnly: true,
		Secure: app.config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 12 * 60 * 60,
	})
}

func (app *server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: app.config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func environment(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
