package database

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapDatabaseError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "no rows", err: pgx.ErrNoRows, want: ErrPostNotFound},
		{name: "unique violation", err: &pgconn.PgError{Code: "23505"}, want: ErrPostConflict},
		{name: "connection failure", err: &pgconn.PgError{Code: "08006"}, want: ErrDatabaseUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mapDatabaseError(test.err); !errors.Is(got, test.want) {
				t.Fatalf("mapDatabaseError() = %v, want %v", got, test.want)
			}
		})
	}
}
