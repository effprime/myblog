# Blog API

A REST API for blog posts, built in Go with PostgreSQL.

There is currently no authentication.

## Requirements

- Go 1.26+
- PostgreSQL

## Configuration

| Environment variable | Required | Default | Description |
| --- | --- | --- | --- |
| `DATABASE_DSN` | Yes | | PostgreSQL connection string |
| `DATABASE_TABLE` | No | `posts` | PostgreSQL table name |
| `HTTP_ADDRESS` | No | `:8080` | HTTP listen address |

Run the database migration in `migrations/000001_initial_schema.up.sql`, then start the API:

```bash
DATABASE_DSN="postgres://user:password@localhost:5432/blog?sslmode=disable" go run .
```

The API listens on `http://localhost:8080` by default.

## API

### List posts

```http
GET /posts
```

Optional query parameters:

- `author`
- `contents` or `q`
- `created_at_start`, `created_at_end`
- `updated_at_start`, `updated_at_end`
- `limit`
- `offset`

Time filters use RFC 3339 format.

### Get a post

```http
GET /posts/{id}
```

### Create a post

```http
POST /posts
Content-Type: application/json

{
  "contents": "Post contents",
  "author": "Author name"
}
```

Both fields are required.

### Update a post

```http
PATCH /posts/{id}
Content-Type: application/json

{
  "contents": "Updated contents",
  "author": "Author name"
}
```

`PUT /posts/{id}` is also supported.

### Delete a post

```http
DELETE /posts/{id}
```

## Docker

Build and run the image:

```bash
docker build -t blog-api .
docker run --rm -p 8080:8080 \
  -e DATABASE_DSN="postgres://user:password@host.docker.internal:5432/blog?sslmode=disable" \
  blog-api
```