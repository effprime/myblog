# Blog Monorepo

A blog application composed of separate API, BFF, and UI projects.

## Projects

- `api/`: Go REST API and PostgreSQL data access.
- `bff/`: Go backend-for-frontend; owns browser sessions and proxies API requests.
- `ui/`: React and TypeScript SPA.
- `migrations/`: Database migrations are located under `api/migrations/`.

## Development

Start PostgreSQL and the API, BFF, and UI with Docker Compose:

```bash
AUTH0_DOMAIN="tenant.us.auth0.com" \
AUTH0_CLIENT_ID="your-auth0-client-id" \
AUTH0_CLIENT_SECRET="your-auth0-client-secret" \
AUTH0_AUDIENCE="https://blog-api" \
docker compose up --build
```

Local ports:

- UI: `http://localhost:3000`
- BFF: `http://localhost:8081`
- API: `http://localhost:8080`
- PostgreSQL: `localhost:5432`

The BFF proxies API requests from `/api/*` to the blog API. It uses Auth0 authorization-code flow with PKCE, stores OAuth tokens in server-side sessions, sets an HTTP-only session cookie, and requires an `X-CSRF-Token` header for mutations.

Configure this regular web application in Auth0:

- Allowed callback URLs: `http://localhost:3000/auth/callback`
- Allowed logout URLs: `http://localhost:3000`
- Allowed web origins: `http://localhost:3000`
- Grant types: Authorization Code, Refresh Token

Enable RBAC and add API permissions `post:read`, `post:write`, and `post:delete` to the access token. The API also accepts `scope` and `permissions` claims.

## Individual projects

```bash
cd api && go test ./...
cd bff && go test ./...
cd ui && npm install && npm run build
```
