# Blog API

A REST API for blog posts, built in Go with PostgreSQL.

Authentication is injected through the handler package. Public reads remain available; mutating operations require an authenticator implementation.

## Requirements

- Go 1.26+
- PostgreSQL

## Configuration

| Environment variable | Required | Default | Description |
| --- | --- | --- | --- |
| `DATABASE_DSN` | Yes | | PostgreSQL connection string |
| `DATABASE_TABLE` | No | `posts` | PostgreSQL table name |
| `HTTP_ADDRESS` | No | `:8080` | HTTP listen address |
| `AUTH0_DOMAIN` | Yes | | Auth0 tenant domain, for example `tenant.us.auth0.com` |
| `AUTH0_AUDIENCE` | Yes | | Auth0 API identifier/audience |

Run the migrations in `migrations/000001_initial_schema.up.sql` and `migrations/000002_add_post_categories.up.sql`, then start the API:

```bash
DATABASE_DSN="postgres://user:password@localhost:5432/blog?sslmode=disable" go run .
```

The API listens on `http://localhost:8080` by default.

### Auth0 authentication

Start the API with an Auth0 tenant and API audience:

```bash
AUTH0_DOMAIN="tenant.us.auth0.com" \
AUTH0_AUDIENCE="https://blog-api" \
DATABASE_DSN="postgres://user:password@localhost:5432/blog?sslmode=disable" \
go run .
```

The authenticator validates Auth0 RS256 access JWTs against the tenant JWKS endpoint. It requires the exact issuer `https://<domain>/` and configured audience. Auth0 `scope` and `permissions` claims are combined into normalized API permissions.

Required permissions:

- `POST /posts`, `PATCH /posts/{id}`, and `PUT /posts/{id}`: `post:write`
- `DELETE /posts/{id}`: `post:delete`

### Authentication interface

The HTTP handlers depend on a provider-independent `Authenticator` interface:

```go
type Authenticator interface {
    Authenticate(r *http.Request) (*Identity, error)
}
```

An implementation returns an `Identity` with a subject and normalized permissions:

- `post:write` for create and update
- `post:delete` for delete

The provider implementation decides how credentials are validated and which provider claims map to those permissions. A later BFF may implement this interface by validating a session and resolving the user's permissions.

## API

### List posts

```http
GET /posts
```

Optional query parameters:

- `author`
- `category`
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
  "author": "Author name",
  "category": "philosophy"
}
```

Both fields are required.

### Update a post

```http
PATCH /posts/{id}
Content-Type: application/json

{
  "contents": "Updated contents",
  "author": "Author name",
  "category": "technology"
}
```

`PUT /posts/{id}` is also supported.

### Delete a post

```http
DELETE /posts/{id}
```

### List categories

```http
GET /categories
```

Returns categories derived from posts:

```json
{"Categories":["philosophy","technology","uncategorized"]}
```

Category values must be lowercase slugs containing lowercase letters, numbers, and hyphens. Categories are created implicitly when a post is created or updated.

## Docker

Build and run the image:

```bash
docker build -t blog-api .
docker run --rm -p 8080:8080 \
  -e DATABASE_DSN="postgres://user:password@host.docker.internal:5432/blog?sslmode=disable" \
  -e AUTH0_DOMAIN="tenant.us.auth0.com" \
  -e AUTH0_AUDIENCE="https://blog-api" \
  blog-api
```