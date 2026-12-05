package handler

import (
	"context"
	"errors"
	"net/http"
)

var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrForbidden       = errors.New("forbidden")
)

type Identity struct {
	Subject     string
	Permissions []string
}

func (identity *Identity) HasPermission(permission string) bool {
	for _, granted := range identity.Permissions {
		if granted == permission {
			return true
		}
	}
	return false
}

type Authenticator interface {
	Authenticate(r *http.Request) (*Identity, error)
}

type authContextKey struct{}

func WithIdentity(ctx context.Context, identity *Identity) context.Context {
	return context.WithValue(ctx, authContextKey{}, identity)
}

func IdentityFromContext(ctx context.Context) (*Identity, bool) {
	identity, ok := ctx.Value(authContextKey{}).(*Identity)
	return identity, ok
}
