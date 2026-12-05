package auth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	bloghandler "github.com/effprime/blog/pkg/handler"
	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrAuth0InvalidDomain   = errors.New("invalid Auth0 domain")
	ErrAuth0MissingAudience = errors.New("Auth0 audience is required")
)

type Auth0Config struct {
	Domain   string
	Audience string
}

type Auth0Authenticator struct {
	issuer   string
	audience string
	jwksURL  string
	client   *http.Client

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expiresAt time.Time
}

type auth0Claims struct {
	jwt.RegisteredClaims
	Scope       string   `json:"scope,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func NewAuth0(config Auth0Config) (*Auth0Authenticator, error) {
	domain := strings.TrimSpace(config.Domain)
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimRight(domain, "/")
	if domain == "" || strings.Contains(domain, "/") {
		return nil, ErrAuth0InvalidDomain
	}
	if strings.TrimSpace(config.Audience) == "" {
		return nil, ErrAuth0MissingAudience
	}

	issuer := "https://" + domain + "/"
	return &Auth0Authenticator{
		issuer:   issuer,
		audience: strings.TrimSpace(config.Audience),
		jwksURL:  issuer + ".well-known/jwks.json",
		client:   &http.Client{Timeout: 10 * time.Second},
		keys:     make(map[string]*rsa.PublicKey),
	}, nil
}

func (auth *Auth0Authenticator) Authenticate(r *http.Request) (*bloghandler.Identity, error) {
	tokenValue := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(tokenValue) < 7 || !strings.EqualFold(tokenValue[:7], "Bearer ") {
		return nil, bloghandler.ErrUnauthenticated
	}
	tokenValue = strings.TrimSpace(tokenValue[7:])
	if tokenValue == "" {
		return nil, bloghandler.ErrUnauthenticated
	}

	claims := &auth0Claims{}
	_, err := jwt.ParseWithClaims(
		tokenValue,
		claims,
		auth.keyFunc,
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(auth.issuer),
		jwt.WithAudience(auth.audience),
	)
	if err != nil {
		return nil, bloghandler.ErrUnauthenticated
	}

	permissions := make([]string, 0, len(claims.Permissions))
	permissions = append(permissions, claims.Permissions...)
	permissions = append(permissions, strings.Fields(claims.Scope)...)

	return &bloghandler.Identity{
		Subject:     claims.Subject,
		Permissions: unique(permissions),
	}, nil
}

func (auth *Auth0Authenticator) keyFunc(token *jwt.Token) (any, error) {
	kid, _ := token.Header["kid"].(string)
	if kid == "" {
		return nil, bloghandler.ErrUnauthenticated
	}
	return auth.getKey(kid)
}

func (auth *Auth0Authenticator) getKey(kid string) (*rsa.PublicKey, error) {
	auth.mu.Lock()
	if time.Now().Before(auth.expiresAt) {
		key := auth.keys[kid]
		auth.mu.Unlock()
		if key != nil {
			return key, nil
		}
	} else {
		auth.mu.Unlock()
	}

	response, err := auth.client.Get(auth.jwksURL)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, bloghandler.ErrUnauthenticated
	}

	var jwks jwksResponse
	if err := json.NewDecoder(response.Body).Decode(&jwks); err != nil {
		return nil, err
	}

	keys := make(map[string]*rsa.PublicKey)
	for _, keyData := range jwks.Keys {
		if keyData.Kty != "RSA" || keyData.Kid == "" {
			continue
		}
		key, err := rsaPublicKey(keyData)
		if err != nil {
			continue
		}
		keys[keyData.Kid] = key
	}

	auth.mu.Lock()
	auth.keys = keys
	auth.expiresAt = time.Now().Add(10 * time.Minute)
	key := auth.keys[kid]
	auth.mu.Unlock()
	if key == nil {
		return nil, bloghandler.ErrUnauthenticated
	}
	return key, nil
}

func rsaPublicKey(key jwk) (*rsa.PublicKey, error) {
	modulus, err := base64.RawURLEncoding.DecodeString(key.N)
	if err != nil {
		return nil, err
	}
	exponent, err := base64.RawURLEncoding.DecodeString(key.E)
	if err != nil {
		return nil, err
	}

	e := 0
	for _, b := range exponent {
		e = e<<8 + int(b)
	}
	if e < 3 {
		return nil, bloghandler.ErrUnauthenticated
	}

	return &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: e}, nil
}

func unique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
