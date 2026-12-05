package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrPostNotFound        = errors.New("post not found")
	ErrPostConflict        = errors.New("post conflict")
	ErrDatabaseUnavailable = errors.New("database unavailable")
)

func mapDatabaseError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPostNotFound
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ErrDatabaseUnavailable
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrPostConflict
		case "08000", "08003", "08006", "08001", "08004", "57P01", "57P02", "57P03":
			return ErrDatabaseUnavailable
		}
	}
	return err
}
