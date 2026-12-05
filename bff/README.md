# Blog BFF

The backend-for-frontend manages Auth0 authorization-code login, HTTP-only sessions, refresh tokens, CSRF protection, and API proxying.

## Requirements

- Go 1.26+
- An Auth0 tenant
- A running blog API

## Configuration

| Environment variable | Required | Default | Description |
| --- | --- | --- | --- |
| `BFF_ADDRESS` | No | `:8081` | BFF listen address |
| `BFF_PUBLIC_URL` | With UI | `http://localhost:3000` | Public UI/base URL |
| `API_URL` | No | `http://localhost:8080` | Blog API upstream |
| `AUTH0_DOMAIN` | Yes | | Auth0 tenant domain |
| `AUTH0_CLIENT_ID` | Yes | | Auth0 regular-web-application client ID |
| `AUTH0_CLIENT_SECRET` | Yes | | Auth0 regular-web-application client secret |
| `AUTH0_AUDIENCE` | Yes | | Blog API audience |
| `AUTH0_ALLOWED_EMAILS` | Yes | | Comma-separated emails allowed to create sessions |
| `COOKIE_SECURE` | No | `false` | Set `true` when serving HTTPS |

Configure Auth0 callback and logout URLs for the UI origin:

```text
Callback: http://localhost:3000/auth/callback
Logout:   http://localhost:3000
Allowed web origin: http://localhost:3000
```

## Run

```bash
cd bff
AUTH0_DOMAIN="tenant.us.auth0.com" \
AUTH0_CLIENT_ID="client-id" \
AUTH0_CLIENT_SECRET="client-secret" \
AUTH0_AUDIENCE="https://blog-api" \
API_URL="http://localhost:8080" \
go run ./cmd/bff
```

The server listens on `http://localhost:8081` by default.

## Routes

- `GET /health`: health check
- `GET /auth/login`: start Auth0 authorization-code login
- `GET /auth/callback`: complete authorization-code exchange
- `GET /auth/me`: return the server-side session identity
- `POST /auth/logout`: end the session
- `GET /auth/csrf`: return a CSRF token
- `/api/*`: authenticated proxy to the blog API

Mutating `/api/*` requests require `X-CSRF-Token` from the session. The BFF adds the access bearer token when forwarding requests.

## Personal access allowlist

Set `AUTH0_ALLOWED_EMAILS` to one or more comma-separated emails. A login session is created only for an exact email match. The matching session receives `post:read`, `post:write`, and `post:delete` permissions. Other authenticated users receive `403 login_not_allowed` and no session.
