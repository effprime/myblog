# Blog Monorepo

A blog application composed of three independent projects:

- [API](api/README.md): Go REST API and PostgreSQL data access.
- [BFF](bff/README.md): Go backend-for-frontend that owns browser sessions and proxies API requests.
- [UI](ui/README.md): React and TypeScript SPA.

Database migrations live in [api/migrations](api/migrations).

## Architecture

```text
Browser
  -> UI (React)
  -> /auth/* and /api/*
     -> BFF (Go)
        -> Auth0
        -> API (Go)
           -> PostgreSQL
```

The browser uses an HTTP-only session cookie created by the BFF. It does not receive Auth0 access or refresh tokens. The BFF forwards access tokens to the API and requires CSRF tokens for mutations.

## Development

Start PostgreSQL and the API, BFF, and UI with Docker Compose:

```bash
AUTH0_DOMAIN="tenant.us.auth0.com" \
AUTH0_CLIENT_ID="your-auth0-client-id" \
AUTH0_CLIENT_SECRET="your-auth0-client-secret" \
AUTH0_AUDIENCE="https://blog-api" \
AUTH0_ALLOWED_EMAILS="you@example.com" \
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

## Publishing Docker images

The GitHub Actions workflow at `.github/workflows/publish-images.yml` builds and pushes the API, BFF, and UI images to Docker Hub. Add these repository settings in GitHub (**Settings → Secrets and variables → Actions**):

- Repository secret `DOCKERHUB_USERNAME`: your Docker Hub username.
- Repository secret `DOCKERHUB_TOKEN`: a Docker Hub access token with read/write permissions. Use a token rather than your Docker Hub password.

Create the Docker Hub repositories `myblog-api`, `myblog-bff`, and `myblog-ui` under that account and set them public if anyone should be able to pull them.

The workflow only publishes when manually started from **Actions → Publish Docker images → Run workflow**. Choose a branch or Git tag using GitHub's ref selector. Branch builds publish using the short commit hash as the image tag; Git-tag builds publish under the selected tag name (characters Docker does not allow are converted to hyphens) and also get the short commit hash as an alias. It does not publish automatically on pushes or run for pull requests. Only people with write access to this GitHub repository can manually run the workflow; anyone can pull images if their Docker Hub repositories are public.

## Individual projects

```bash
cd api && go test ./...
cd bff && go test ./...
cd ui && npm install && npm run build
```
