package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type bffConfig struct {
	Address       string
	APIURL        string
	PublicURL     string
	Auth0Domain   string
	Auth0ClientID string
	Auth0Secret   string
	Auth0Audience string
	AllowedEmails map[string]struct{}
	CookieSecure  bool
}

type oidcDiscovery struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
}

type userinfo struct {
	Subject string `json:"sub"`
	Name    string `json:"name"`
	Email   string `json:"email"`
}

type pendingLogin struct {
	Verifier  string
	ExpiresAt time.Time
}

type session struct {
	Subject      string
	Name         string
	Email        string
	Permissions  []string
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	CSRFToken    string
}

type sessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*session
	pending  map[string]pendingLogin
}

func newSessionStore() *sessionStore {
	return &sessionStore{sessions: make(map[string]*session), pending: make(map[string]pendingLogin)}
}

func (store *sessionStore) putPending(state, verifier string) {
	store.mu.Lock()
	store.pending[state] = pendingLogin{Verifier: verifier, ExpiresAt: time.Now().Add(10 * time.Minute)}
	store.mu.Unlock()
}

func (store *sessionStore) takePending(state string) (pendingLogin, bool) {
	store.mu.Lock()
	pending, ok := store.pending[state]
	delete(store.pending, state)
	store.mu.Unlock()
	return pending, ok && time.Now().Before(pending.ExpiresAt)
}

func (store *sessionStore) putSession(id string, value *session) {
	store.mu.Lock()
	store.sessions[id] = value
	store.mu.Unlock()
}

func (store *sessionStore) getSession(id string) (*session, bool) {
	store.mu.RLock()
	value, ok := store.sessions[id]
	store.mu.RUnlock()
	return value, ok
}

func (store *sessionStore) deleteSession(id string) {
	store.mu.Lock()
	delete(store.sessions, id)
	store.mu.Unlock()
}

func parseAllowedEmails(value string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for _, email := range strings.Split(value, ",") {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" {
			allowed[email] = struct{}{}
		}
	}
	return allowed
}

func (config bffConfig) isAllowedEmail(email string) bool {
	_, allowed := config.AllowedEmails[strings.ToLower(strings.TrimSpace(email))]
	return allowed
}

func (session *session) hasPermission(permission string) bool {
	for _, granted := range session.Permissions {
		if granted == permission {
			return true
		}
	}
	return false
}

func (session *session) displayName() string {
	if name := strings.TrimSpace(session.Name); name != "" {
		return name
	}
	if email := strings.TrimSpace(session.Email); email != "" {
		return email
	}
	return session.Subject
}

func randomString(size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func codeChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func fetchDiscovery(client *http.Client, domain string) (*oidcDiscovery, error) {
	endpoint := "https://" + strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://"), "/") + "/.well-known/openid-configuration"
	response, err := client.Get(endpoint)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("openid discovery failed")
	}
	var discovery oidcDiscovery
	if err := json.NewDecoder(response.Body).Decode(&discovery); err != nil {
		return nil, err
	}
	return &discovery, nil
}

func exchangeCode(client *http.Client, endpoint, clientID, secret, code, verifier, redirectURI string) (*tokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"client_secret": {secret},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
	}
	response, err := client.PostForm(endpoint, form)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("token exchange failed")
	}
	var tokens tokenResponse
	if err := json.NewDecoder(response.Body).Decode(&tokens); err != nil {
		return nil, err
	}
	return &tokens, nil
}

func fetchUserinfo(client *http.Client, endpoint, accessToken string) (*userinfo, error) {
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("userinfo request failed")
	}
	var identity userinfo
	if err := json.NewDecoder(response.Body).Decode(&identity); err != nil {
		return nil, err
	}
	return &identity, nil
}

func refreshTokens(client *http.Client, endpoint, clientID, secret, refreshToken string) (*tokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"client_secret": {secret},
		"refresh_token": {refreshToken},
	}
	response, err := client.PostForm(endpoint, form)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("token refresh failed")
	}
	var tokens tokenResponse
	if err := json.NewDecoder(response.Body).Decode(&tokens); err != nil {
		return nil, err
	}
	return &tokens, nil
}
