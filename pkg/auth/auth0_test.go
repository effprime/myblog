package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	bloghandler "github.com/effprime/blog/pkg/handler"
	"github.com/golang-jwt/jwt/v5"
)

func TestNewAuth0ConfigurationErrors(t *testing.T) {
	if _, err := NewAuth0(Auth0Config{Audience: "https://blog-api"}); !errors.Is(err, ErrAuth0InvalidDomain) {
		t.Fatalf("NewAuth0() error = %v, want ErrAuth0InvalidDomain", err)
	}
	if _, err := NewAuth0(Auth0Config{Domain: "example.us.auth0.com"}); !errors.Is(err, ErrAuth0MissingAudience) {
		t.Fatalf("NewAuth0() error = %v, want ErrAuth0MissingAudience", err)
	}
}

func TestAuth0Authenticate(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{
				"kty": "RSA",
				"kid": "test-key",
				"n":   base64.RawURLEncoding.EncodeToString(privateKey.PublicKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}),
			},
		}})
	}))
	defer jwksServer.Close()

	authenticator, err := NewAuth0(Auth0Config{
		Domain:   "example.us.auth0.com",
		Audience: "https://blog-api",
	})
	if err != nil {
		t.Fatal(err)
	}
	authenticator.jwksURL = jwksServer.URL

	claims := auth0Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "https://example.us.auth0.com/",
			Subject:   "auth0|123",
			Audience:  jwt.ClaimStrings{"https://blog-api"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		Scope:       "openid profile post:write",
		Permissions: []string{"post:delete"},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/posts", nil)
	request.Header.Set("Authorization", "Bearer "+signed)
	identity, err := authenticator.Authenticate(request)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if identity.Subject != "auth0|123" {
		t.Fatalf("Subject = %q", identity.Subject)
	}
	if !identity.HasPermission("post:write") || !identity.HasPermission("post:delete") {
		t.Fatalf("Permissions = %v", identity.Permissions)
	}
}

func TestAuth0RejectsWrongAudience(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{
				"kty": "RSA",
				"kid": "test-key",
				"n":   base64.RawURLEncoding.EncodeToString(privateKey.PublicKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}),
			},
		}})
	}))
	defer jwksServer.Close()

	authenticator, err := NewAuth0(Auth0Config{
		Domain:   "example.us.auth0.com",
		Audience: "https://blog-api",
	})
	if err != nil {
		t.Fatal(err)
	}
	authenticator.jwksURL = jwksServer.URL

	claims := auth0Claims{RegisteredClaims: jwt.RegisteredClaims{
		Issuer:    "https://example.us.auth0.com/",
		Subject:   "auth0|123",
		Audience:  jwt.ClaimStrings{"https://another-api"},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/posts", nil)
	request.Header.Set("Authorization", "Bearer "+signed)
	if _, err := authenticator.Authenticate(request); !errors.Is(err, bloghandler.ErrUnauthenticated) {
		t.Fatalf("Authenticate() error = %v, want ErrUnauthenticated", err)
	}
}
