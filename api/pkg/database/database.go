package database

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sq "github.com/Masterminds/squirrel"
)

type Post struct {
	Contents string `json:"contents"`
	Author   string `json:"author"`
	Category string `json:"category"`
}

type PostResource struct {
	Post
	ID        string    `json:"id"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type ColumnValues struct {
	Columns []string
	Values  []any
}

func (p *PostResource) ToColumnValues() (*ColumnValues, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}

	m := map[string]any{}
	err = json.Unmarshal(b, &m)
	if err != nil {
		return nil, err
	}

	columns := slices.Sorted(maps.Keys(m))
	// values need to be in order of columns
	values := []any{}
	for _, column := range columns {
		v, ok := m[column]
		if !ok {
			return nil, fmt.Errorf("PostResource column %s missing value in converted map", column)
		}
		values = append(values, v)
	}

	return &ColumnValues{
		Columns: columns,
		Values:  values,
	}, nil
}

func PostColumns() []string {
	return []string{
		"id",
		"contents",
		"author",
		"category",
		"created_at",
		"updated_at",
	}
}

type TimeRange struct {
	Start time.Time
	End   time.Time
}

func (tr *TimeRange) Build(builder sq.SelectBuilder, columnName string) sq.SelectBuilder {
	if !tr.Start.IsZero() {
		builder = builder.Where(sq.GtOrEq{columnName: tr.Start})
	}
	if !tr.End.IsZero() {
		builder = builder.Where(sq.LtOrEq{columnName: tr.End})
	}
	return builder
}

type PaginationFilter struct {
	Limit  uint64
	Offset uint64
}

func (pf *PaginationFilter) Build(builder sq.SelectBuilder) sq.SelectBuilder {
	if pf.Limit > 0 {
		builder = builder.Limit(pf.Limit)
	}
	if pf.Offset > 0 {
		builder = builder.Offset(pf.Offset)
	}
	return builder
}

type PostFilter struct {
	Author     string
	Category   string
	Contents   string
	CreatedAt  *TimeRange
	UpdatedAt  *TimeRange
	Pagination *PaginationFilter
}

func (pf *PostFilter) Build(builder sq.SelectBuilder) sq.SelectBuilder {
	if pf.Author != "" {
		builder = builder.Where(sq.Eq{"author": pf.Author})
	}
	if pf.Category != "" {
		builder = builder.Where(sq.Eq{"category": pf.Category})
	}
	if pf.Contents != "" {
		builder = builder.Where(sq.ILike{"contents": "%" + pf.Contents + "%"})
	}
	if pf.CreatedAt != nil {
		builder = pf.CreatedAt.Build(builder, "created_at")
	}
	if pf.UpdatedAt != nil {
		builder = pf.UpdatedAt.Build(builder, "updated_at")
	}

	if pf.Pagination != nil {
		builder = pf.Pagination.Build(builder)
	}

	return builder
}

type PostsResponse struct {
	Posts []PostResource
}

type CategoriesResponse struct {
	Categories []string
}

type Database interface {
	GetPost(ctx context.Context, id string) (*PostResource, error)
	GetPosts(ctx context.Context, filter *PostFilter) (*PostsResponse, error)
	GetCategories(ctx context.Context) (*CategoriesResponse, error)
	SavePost(ctx context.Context, post *Post) error
	UpdatePost(ctx context.Context, id string, post *Post) error
	DeletePost(ctx context.Context, id string) error
	Cleanup() error
}

type postgresDatabase struct {
	pool     *pgxpool.Pool
	settings *PostgresSettings
}

type PostgresSettings struct {
	DSN     string
	Table   string
	Timeout time.Duration
}

func NewSQLDatabase(settings *PostgresSettings) (Database, error) {
	ctx, cancel := context.WithTimeout(context.Background(), settings.Timeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, settings.DSN)
	if err != nil {
		return nil, err
	}

	err = pool.Ping(ctx)
	if err != nil {
		return nil, err
	}

	return &postgresDatabase{pool: pool, settings: settings}, nil
}

func (db *postgresDatabase) Cleanup() error {
	db.pool.Close()
	return nil
}

func (db *postgresDatabase) query(ctx context.Context, builder sq.SelectBuilder) (pgx.Rows, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDatabaseError(err)
	}
	return rows, nil
}

func (db *postgresDatabase) GetPost(ctx context.Context, id string) (*PostResource, error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	builder := psql.Select(PostColumns()...).From(db.settings.Table).Where(sq.Eq{"id": id})

	rows, err := db.query(ctx, builder)
	if err != nil {
		return nil, err
	}

	post, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[PostResource])
	if err != nil {
		return nil, mapDatabaseError(err)
	}
	return post, nil
}

func (db *postgresDatabase) GetPosts(ctx context.Context, filter *PostFilter) (*PostsResponse, error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	resource := PostResource{}
	columnValues, err := resource.ToColumnValues()
	if err != nil {
		return nil, err
	}

	builder := psql.Select(columnValues.Columns...).From(db.settings.Table).OrderBy("created_at DESC")

	if filter != nil {
		builder = filter.Build(builder)
	}

	rows, err := db.query(ctx, builder)
	if err != nil {
		return nil, err
	}

	posts, err := pgx.CollectRows(rows, pgx.RowToStructByName[PostResource])
	if err != nil {
		return nil, mapDatabaseError(err)
	}

	return &PostsResponse{Posts: posts}, nil
}

func (db *postgresDatabase) GetCategories(ctx context.Context) (*CategoriesResponse, error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	builder := psql.Select("DISTINCT category").From(db.settings.Table).OrderBy("category ASC")

	rows, err := db.query(ctx, builder)
	if err != nil {
		return nil, err
	}
	categories, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, mapDatabaseError(err)
	}

	return &CategoriesResponse{Categories: categories}, nil
}

func (db *postgresDatabase) SavePost(ctx context.Context, post *Post) error {
	now := time.Now()
	id := uuid.New()

	resource := newPostResource(post, id.String(), now)

	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	columnValues, err := resource.ToColumnValues()
	if err != nil {
		return err
	}

	builder := psql.Insert(db.settings.Table).Columns(columnValues.Columns...).Values(columnValues.Values...)

	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(ctx, query, args...)
	if err != nil {
		return mapDatabaseError(err)
	}

	return nil
}

func newPostResource(post *Post, id string, now time.Time) PostResource {
	return PostResource{
		Post:      *post,
		ID:        id,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func (db *postgresDatabase) UpdatePost(ctx context.Context, id string, post *Post) error {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	builder := psql.Update(db.settings.Table).Where(sq.Eq{"id": id})
	builder = builder.Set("contents", post.Contents).Set("author", post.Author).Set("category", post.Category).Set("updated_at", time.Now())

	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}

	result, err := db.pool.Exec(ctx, query, args...)
	if err != nil {
		return mapDatabaseError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrPostNotFound
	}

	return nil
}

func (db *postgresDatabase) DeletePost(ctx context.Context, id string) error {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	builder := psql.Delete(db.settings.Table).Where(sq.Eq{"id": id})

	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}

	result, err := db.pool.Exec(ctx, query, args...)
	if err != nil {
		return mapDatabaseError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrPostNotFound
	}

	return nil
}
