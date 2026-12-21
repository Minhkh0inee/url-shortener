# Frontend UI Plan

Planning doc only — nothing here is implemented yet.

## Scope (driven by what the API actually supports)

Backend exposes exactly three user-facing operations, no auth, no list/history endpoint:
- `POST /url` `{ long_url }` → `201 { short_code, short_url }` (rate-limited 20/min/IP, `429` with `Retry-After` header on limit, `400 INVALID_URL` on bad/unsafe input)
- `GET /url/{short_code}` → `302` redirect to the long URL, or `404 NOT_FOUND`
- `GET /url/{short_code}/stats` → `200 { short_code, long_url, clicks }`, or `404`

All errors come back as `{ code, error }` JSON. There is no way to list previously created links server-side, so the UI cannot show a "history" list unless we add client-side persistence (localStorage) — noted as optional below, not in scope by default.

No router library is installed (`package.json` has none). Given only two "views" exist, plan is a **single page with local view state**, not react-router — avoids a new dependency for two screens.

## Page: Home (`/`)

One page, two states toggled by local component state (not URL routes):

1. **Shorten view** (default)
   - `Input` for the long URL + `Button` "Shorten"
   - On submit: `POST /url`
     - loading: disable button, show spinner/pending text
     - success: show result card — short URL text, "Copy" button, "Check stats" link/button (switches to Stats view with that code prefilled)
     - error: inline message under the input, using `error` from the JSON body (`INVALID_URL` → "that URL looks invalid or unreachable", `RATE_LIMITED`/`429` → show `Retry-After` as a countdown, anything else → generic failure text)
   - Client-side pre-validation before hitting the API: non-empty, `new URL()` parses, scheme is http/https — mirrors backend's own check so obviously-bad input doesn't cost a rate-limit hit

2. **Stats view** (reached from the result card, or a manual "Check stats" entry point with its own short-code input)
   - `Input` for short code (or passed in from the shorten result) + `Button` "Look up"
   - On submit: `GET /url/{code}/stats`
     - success: `Card` showing short code, full long URL (truncated with title/tooltip for overflow), click count
     - 404: "no link found for that code"
   - "Back to shorten" action returns to view 1

Both views share one `Card` as the main container, consistent with the current `App.tsx` centered-card layout.

## Components

Already available (`frontend/src/components/ui/`): `Button`, `Card` (+ `CardHeader`/`CardFooter`), `Input`.

Needed additions (install via shadcn CLI when implementing, not now):
- `Label` — for the URL/short-code inputs
- `Alert` (or just styled `<p>` using `--destructive` token) — error messages
- Something for copy feedback — simplest is a transient "Copied!" text swap on the Copy button, no toast library needed

No `Dialog`, `Tabs`, or `Table` needed for this scope — resist adding them.

## State / data flow

- One `useState` for `view: "shorten" | "stats"`
- Shorten form: `longUrl`, `status: "idle" | "loading" | "error"`, `result: { shortCode, shortUrl } | null`, `errorMsg`
- Stats form: `code`, `status`, `stats: { shortCode, longUrl, clicks } | null`, `errorMsg`
- A tiny `fetch` wrapper (not a client lib) hitting `import.meta.env.VITE_API_BASE_URL` (new env var — backend's `BASE_URL` already produces absolute short URLs, so the frontend only needs the API origin for form submissions)
- No global state management — two forms, no cross-cutting state, `useState` is enough

## Theming / visual

Already set up: neutral shadcn theme, light/dark CSS vars in `index.css`, Geist Variable font. No new design tokens needed. Keep the existing centered single-card layout from `App.tsx` rather than introducing a new shell/nav — there's nothing to navigate to.

## Explicitly out of scope (flag if priorities change)

- Any link history/dashboard (needs a new backend list endpoint)
- Auth / per-user links
- QR code generation for short URLs
- Custom short codes (backend always generates random base62)
- Dark mode toggle UI (CSS vars support it, but no toggle exists yet — currently dark/light is unstyled control, defaults to system via `.dark` class only if something adds it)

## Open decision for you

- Keep "stats" as a manual lookup form, or should the result screen auto-poll stats after creating a link? Default plan above is manual lookup only (matches API, no polling complexity).
