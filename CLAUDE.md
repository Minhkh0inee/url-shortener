# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

Backend (Go, run from repo root):
- `make run` — run the server from `./cmd`
- `make build` — build binary to `./bin/url-shortener`
- `make test` — run all tests verbosely (`go test -v ./...`)
- `make test-cover` — run tests with race detector and coverage (`go test -race -cover ./...`)
- `go test ./internal/store/... -run TestName -v` — run a single test by name
- `make tidy` — `go mod tidy`
- `make add PKG=<module path>` — add a dependency and tidy go.mod/go.sum
- `make up` / `make down` — start/stop local DB & Redis via Docker Compose

Frontend (`frontend/`, Vite + React + TS):
- `make web-dev` or `npm --prefix frontend run dev` — dev server
- `make web-build` or `npm --prefix frontend run build` — typecheck (`tsc -b`) + build
- `npm --prefix frontend run lint` — ESLint

Required env vars (see `.env`, loaded automatically by the Makefile): `DATABASE_URL`, `REDIS_URL`, `BASE_URL` (optional, defaults to `http://localhost:8080`), `PORT` (optional, defaults to `8080`), `TRUST_PROXY` (optional, `true` on Railway), `CORS_ORIGIN` (optional, the frontend's origin, e.g. `https://app.example.com`). `config.Load()` fails fast if `DATABASE_URL` or `REDIS_URL` is missing.

## Architecture

Standard layered Go service: `cmd/main.go` wires everything (Postgres pool → Redis client → cached store → service → handlers → router → `http.Server` with graceful shutdown on SIGINT/SIGTERM).

- **`internal/store`** — persistence layer, two implementations composed via decoration:
  - `PostgresURLStore` (`postgres.go`): source of truth, `pgxpool`-backed. Maps `pgx.ErrNoRows` → `apperror.ErrNotFound` and unique-violation (`23505`) → `apperror.ErrConflict`.
  - `CachedURLStore` (`cached_url.go`): wraps a `service.URLRepository` with Redis. Redis holds `LongURL` only (not full click counts), so `IncrementClicks` on a cache hit returns a partial `model.URL` and asynchronously increments Postgres in a detached goroutine (3s timeout) — cache reads never block on the DB write. Also does negative caching (`__NOT_FOUND__` sentinel, 5 min TTL capped by the positive TTL) to avoid repeated DB misses for unknown codes.
  - Both implement `service.URLRepository` (`Create`, `GetByCode`, `IncrementClicks`), so the service layer is storage-agnostic.

- **`internal/service`** — business logic:
  - `URLService.CreateShortURL`: validates the URL is syntactically well-formed and scheme http/https, then performs an outbound SSRF-safe fetch via `SafeGet` before accepting it, generates a random base62(7) code with crypto/rand, and retries up to 5 times on `ErrCodeTaken` collisions.
  - `url_validation.go` implements the SSRF defense used by `CreateShortURL`: `NewSafeHTTPClient` builds an `http.Client` whose `DialContext` resolves DNS itself and checks every resolved IP with `IsSafeIP` (rejects loopback/private/link-local/CGNAT/reserved ranges) before connecting — this blocks DNS-rebinding attacks, not just literal private-IP inputs. Redirects are capped and re-validated for scheme.
  - Errors from this layer are always `*apperror.AppError` so handlers can pass them straight to `apperrors.WriteError`.

- **`internal/errors`** — `AppError{Code, ClientMsg, HTTPStatus, Err}` is the one error shape the HTTP layer understands. `WriteError` unwraps it with `errors.As`, logs the underlying `Err` (error level for 5xx, warn for 4xx) with request ID attached, and writes only `{code, error}` (never the internal `Err`) to the client. Any error that isn't an `*AppError` becomes a generic `INTERNAL_ERROR` 500 — handlers should wrap errors in `AppError` before returning them if they want a specific status/message.

- **`internal/logger`** — `RequestIDMiddleware` (outermost, generates/propagates `X-Request-Id`) wraps `LoggingMiddleware` (access logging + panic recovery via deferred status check) in `main.go`. Both read/write the request ID via context, and `apperrors.WriteError` pulls it from context too, so request IDs correlate access logs, error logs, and client-visible error responses.

- **`internal/middleware` + `internal/ratelimit`** — `RateLimit` is a generic `func(ratelimit.Limiter, prefix, trustProxy) Middleware`; only `POST /url` has it applied (20 req/min per IP, fixed window via a Lua script in Redis, fails open on Redis errors). `trustProxy` (env `TRUST_PROXY=true`, default off) takes the client IP from `X-Real-IP`, which Railway's edge sets. Enable it only behind a proxy that overwrites that header.

- **`internal/routes`** — single `http.ServeMux` using Go 1.22+ method+path patterns (`"POST /url"`, `"GET /url/{short_code}"`, etc.). This is the one place that knows the full route table; check it before assuming middleware applies to an endpoint.

- **`pkg/config`** — flat `Config` struct read once at startup from env vars; no hot-reload, no secrets manager integration.

The frontend (`frontend/`) is a separate Vite + React 19 + TypeScript + Tailwind v4 app using shadcn/ui-style components under `src/components/ui/` and a `cn()` helper in `src/lib/utils.ts`; it calls the backend through `src/lib/api.ts` (Vite dev proxy locally, `VITE_API_BASE_URL` in production).
