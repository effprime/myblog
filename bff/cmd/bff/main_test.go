package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	app := &server{sessions: newSessionStore()}
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()

	app.health(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", response.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("health body = %v", body)
	}
}

func TestSessionMeAndCsrf(t *testing.T) {
	store := newSessionStore()
	store.putSession("session-id", &session{
		Subject: "auth0|123", Name: "Ada", Email: "ada@example.com",
		CSRFToken: "csrf-token", ExpiresAt: time.Now().Add(time.Hour),
	})
	app := &server{sessions: store}

	request := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-id"})
	response := httptest.NewRecorder()
	app.me(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("me status = %d, want %d", response.Code, http.StatusOK)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["csrfToken"] != "csrf-token" {
		t.Fatalf("csrfToken = %v", body["csrfToken"])
	}
}

func TestAllowedEmailPolicy(t *testing.T) {
	config := bffConfig{AllowedEmails: parseAllowedEmails("User@Example.com, second@example.com")}
	if !config.isAllowedEmail("user@example.com") {
		t.Fatal("allowed email was rejected")
	}
	if config.isAllowedEmail("someone@example.com") {
		t.Fatal("unlisted email was allowed")
	}
}

func TestSetRequestAuthorUsesSessionIdentity(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/posts", strings.NewReader(`{"contents":"Hello","author":"Spoofed"}`))

	if err := setRequestAuthor(request, "Ada"); err != nil {
		t.Fatal(err)
	}

	var post struct {
		Contents string `json:"contents"`
		Author   string `json:"author"`
	}
	if err := json.NewDecoder(request.Body).Decode(&post); err != nil {
		t.Fatal(err)
	}
	if post.Contents != "Hello" || post.Author != "Ada" {
		t.Fatalf("post = %#v", post)
	}
}

func TestLogoutReturnsProviderURL(t *testing.T) {
	store := newSessionStore()
	store.putSession("session-id", &session{CSRFToken: "csrf-token"})
	app := &server{
		config:    bffConfig{PublicURL: "http://localhost:3000", Auth0ClientID: "client-id"},
		discovery: &oidcDiscovery{EndSessionEndpoint: "https://tenant.example/logout"},
		sessions:  store,
	}
	request := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-id"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response := httptest.NewRecorder()

	app.logout(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want %d", response.Code, http.StatusOK)
	}
	if location := response.Header().Get("Location"); location != "" {
		t.Fatalf("logout redirect = %q", location)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(body["logoutUrl"], "https://tenant.example/logout?") {
		t.Fatalf("logoutUrl = %q", body["logoutUrl"])
	}
}

func TestSessionPermissionMapping(t *testing.T) {
	session := &session{Permissions: []string{"post:read", "post:write", "post:delete"}}
	if !session.hasPermission("post:write") || !session.hasPermission("post:delete") {
		t.Fatalf("permissions = %v", session.Permissions)
	}
	if session.hasPermission("post:admin") {
		t.Fatal("unexpected permission granted")
	}
}

func TestMutationRequiresPermission(t *testing.T) {
	store := newSessionStore()
	store.putSession("session-id", &session{CSRFToken: "csrf-token", Permissions: []string{"post:read"}})
	app := &server{sessions: store, apiProxy: nil}

	request := httptest.NewRequest(http.MethodPost, "/posts", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-id"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response := httptest.NewRecorder()
	app.proxyAPI(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("proxy mutation status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestMutationRequiresCSRF(t *testing.T) {
	store := newSessionStore()
	store.putSession("session-id", &session{CSRFToken: "csrf-token"})
	app := &server{
		sessions: store,
		apiProxy: nil,
	}

	request := httptest.NewRequest(http.MethodPost, "/api/posts", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-id"})
	response := httptest.NewRecorder()
	app.proxyAPI(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("proxy mutation status = %d, want %d", response.Code, http.StatusForbidden)
	}
}
