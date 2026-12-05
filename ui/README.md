# Blog UI

A React and TypeScript SPA for the blog application.

The UI communicates only with same-origin `/auth/*` and `/api/*` routes. In development, Vite proxies those routes to the BFF. In Docker, Nginx proxies them to the BFF.

## Requirements

- Node.js 24+
- npm
- A running BFF

## Development

```bash
cd ui
npm install
npm run dev
```

The UI listens on `http://localhost:3000`. Vite proxies:

- `/auth/*` to `http://localhost:8081`
- `/api/*` to `http://localhost:8081`

## Production build

```bash
cd ui
npm install
npm run build
npm run preview
```

The Docker build produces static files served by Nginx. [nginx.conf](nginx.conf) forwards `/auth/*` and `/api/*` to the BFF service.

## Authentication behavior

The SPA never receives Auth0 access or refresh tokens. It relies on the BFF's HTTP-only session cookie and sends the session CSRF token in `X-CSRF-Token` for mutations.
