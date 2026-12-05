package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
