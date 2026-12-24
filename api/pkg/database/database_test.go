package database

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestNewPostResourcePreservesPostFields(t *testing.T) {
	post := &Post{Contents: "Post body", Author: "Ada", Category: "philosophy"}
	resource := newPostResource(post, "post-id", time.Now())

	values, err := resource.ToColumnValues()
	if err != nil {
		t.Fatal(err)
	}

	columns := make(map[string]any, len(values.Columns))
	for i, column := range values.Columns {
		columns[column] = values.Values[i]
	}
	if columns["contents"] != post.Contents {
		t.Fatalf("contents = %v, want %q", columns["contents"], post.Contents)
	}
	if columns["author"] != post.Author {
		t.Fatalf("author = %v, want %q", columns["author"], post.Author)
	}
	if columns["category"] != post.Category {
		t.Fatalf("category = %v, want %q", columns["category"], post.Category)
	}
}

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
