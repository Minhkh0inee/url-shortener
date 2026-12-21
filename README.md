# URL Shortener

A URL shortener with a Go API, PostgreSQL, Redis and a React frontend.

**Live:** https://url-shortener.minh-khoi.com · **API:** https://api-url-shortener.minh-khoi.com

## Architecture

```mermaid
flowchart LR
    B[Browser] --> F[React app<br/>Vercel]
    B --> A[Go API<br/>Railway]
    A --> R[(Redis<br/>Upstash)]
    A --> P[(PostgreSQL<br/>Neon)]
```

The backend is layered: `handler` → `service` → `store`. The cached store wraps the Postgres store behind the same interface, so the service does not know a cache exists.

## Design decisions

- **Cache-aside redirects.** A cache hit redirects from Redis and records the click in Postgres in the background. Unknown codes are cached briefly to avoid repeated database misses.
- **Reuse of short codes.** Shortening a URL that already exists returns its code, looked up through a reverse Redis key first. Two simultaneous first requests can still create two codes.
- **SSRF protection.** The API fetches a new URL before accepting it. The HTTP client resolves DNS itself and rejects private, loopback and link-local addresses, which also covers DNS rebinding and redirects.
- **Rate limiting.** 20 creations per minute per IP, using a fixed window in Redis. If Redis fails during a request, the limiter lets it through.

## API

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/url` | Body `{"long_url": "https://example.com"}`, returns `short_code` and `short_url` |
| `GET` | `/url/{short_code}` | Redirects to the long URL |
| `GET` | `/url/{short_code}/stats` | Long URL and click count |
| `GET` | `/health`, `/health/db` | Service and database checks |

## Run locally

You need Go 1.26, Node 22 and Docker.

1. Start PostgreSQL and Redis: `make up` (the table is created on first start)
2. Create `.env` in the repository root:

   ```
   DATABASE_URL=postgresql://shortener:shortener@localhost:5433/shortener?sslmode=disable
   REDIS_URL=redis://localhost:6380
   ```

3. Start the API: `make run`
4. In a second terminal: `npm --prefix frontend ci && make web-dev`

`make down` stops the containers. To use hosted services instead, put their URLs in `.env` and run `db/schema.sql` against the database once.

## Configuration

| Variable | Required | Purpose |
|----------|----------|---------|
| `DATABASE_URL` | yes | PostgreSQL connection string |
| `REDIS_URL` | yes | `redis://` or `rediss://` URL |
| `BASE_URL` | no | Prefix for short links (default `http://localhost:8080`) |
| `PORT` | no | Default `8080` |
| `TRUST_PROXY` | no | `true` to read the client IP from `X-Real-IP` (Railway) |
| `CORS_ORIGIN` | no | The one browser origin allowed to call the API |
| `VITE_API_BASE_URL` | no | Frontend build: API address |

## Tests

```bash
make test-cover
```
