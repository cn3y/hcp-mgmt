# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with this repository.

## Commands

```bash
# Setup (once): templ CLI, version must match github.com/a-h/templ in go.mod
go install github.com/a-h/templ/cmd/templ@v0.3.1118   # ends up in $(go env GOPATH)/bin – add to PATH
# go.sum is committed; run `go mod tidy` only AFTER `make generate` (it needs the generated packages)
# HTMX is vendored (static/js/htmx.min.js, committed); update via HTMX_VERSION + `make htmx`

# Code generation (required before build — templ compiles .templ → _templ.go)
make generate

# Build
make build

# Run locally (SQLite default, no Docker needed)
make run

# Run tests
make test                          # all tests (SQLite)
TEST_POSTGRES_URL=postgres://… make test   # also run integration tests on PostgreSQL (wipes that DB!)
go test ./internal/service/...     # HCP calculation logic + round lifecycle integration test

# Docker (compose files pull ghcr.io/cn3y/hcp-mgmt:latest; build locally with:)
docker build -t hcp-mgmt .
docker compose up                                   # SQLite
POSTGRES_PASSWORD=… docker compose -f docker-compose.postgres.yml up   # PostgreSQL

# Clean generated files
make clean
```

## Architecture

**Layer order:** `handler → service → repository → db`

- `internal/model/` — pure data structs with `db:""` tags, no business logic
- `internal/repository/` — all SQL queries via `sqlx`; one file per entity. Write portable SQL with `?` placeholders (rebound per driver by `queryer` in `db.go`); get new IDs via `r.db.insertID` (`RETURNING id`), never `LastInsertId` (unsupported by pgx)
- `internal/service/handicap.go` — all DGV/WHS calculation logic (pure functions + HandicapService)
- `internal/service/round.go` — orchestrates round creation: adjusts scores, calculates SD, triggers HCP recalculation; `Delete` removes a round and, for HCP rounds, calls `HandicapService.Rebuild`, which clears the player's SDs/history and replays all remaining HCP rounds in date order
- `internal/handler/` — HTTP handlers; call services, render templ components
  - `validate.go` — all form parsing/validation (returns user-facing German messages)
  - `security.go` — security headers/CSP, static file server (no directory listing), `serverError`
- `internal/templates/` — `.templ` files (type-safe Go templates); `layout/base.templ` wraps all pages
- `internal/db/db.go` — opens SQLite or PostgreSQL based on `DB_DRIVER` env; runs embedded goose migrations on startup
- `static/css/theme.css` — single CSS file using CSS custom properties for light/dark theme via `data-theme` on `<html>`
- `static/js/app.js` — all custom JavaScript (theme toggle, active nav, 9/18-hole score inputs)

**Frontend:** HTMX (minimal JS) + server-side templ rendering. Dark/light toggle uses `localStorage` + `data-theme` attribute.

## Security rules

The app is hardened; keep it that way when changing code:

- **CSP is strict** (`script-src 'self'; style-src 'self'`, see `handler/security.go`). Never add inline `<script>`/`<style>`, `style="…"`, `on*="…"` handlers, `javascript:` URLs or `hx-on`/`hx-vars` (htmx runs with `allowEval:false`). Put JS in `static/js/app.js` and attach listeners there; put styles in `theme.css`.
- **Validate every form value server-side** in `handler/validate.go` before use — especially values used as sizes/lengths (e.g. `holes_played`). Compare floats as `!(x >= min && x <= max)` so NaN is rejected.
- **Never send `err.Error()` to the client.** Use `serverError(w, r, err)` (logs, generic 500). Errors meant for users come from validation or `service.InputError`.
- **SQL only with placeholders** — never build queries with string concatenation/`fmt.Sprintf`.
- **CSRF**: `http.CrossOriginProtection` wraps the router; state-changing requests must be POST from the same origin. Don't add state-changing GET routes.
- Request bodies are limited to 1 MiB; server has read/write timeouts.
- SQLite runs with `foreign_keys(1)`; PostgreSQL enforces them anyway — rely on FKs, but still check existence in handlers to return 404 instead of 500.
- There is **no authentication**; deployments must restrict access (private network or auth proxy).


## Database switching

Default: SQLite at `./data/hcp.db`. Set env vars to use PostgreSQL:
```
DB_DRIVER=postgres
DATABASE_URL=postgres://user:pass@host:5432/dbname?sslmode=disable
```
Migrations live in `internal/db/migrations/sqlite/` and `internal/db/migrations/postgres/` — **every schema change needs a file with the same version number in both directories.** `docker-compose.postgres.yml` runs the app with PostgreSQL 17.

## DGV/WHS handicap rules implemented

All logic lives in `internal/service/handicap.go`:

- **Net Double Bogey** per hole: `par + 2 + handicap_strokes_on_hole` (capped in `AdjustedGrossScore`)
- **Score Differential**: `(113 / Slope) × (AGS - CR)` (via `ScoreDifferential`)
- **9-Loch Ergänzungstabelle** (since April 2024): `NineHoleSupplement(hi)` adds a lookup-table value to convert 9-hole SD to 18-hole equivalent. **Verify the table values against the official DGV document** — current values are approximations.
- **Handicap Index**: best N of last 20 differentials (progressive: 1/2/3…8) × 0.96
- **ESR** (Exceptional Score Reduction): −1 or −2 strokes if SD is ≥7.0 or ≥10.0 below HI at time of play
- **Soft Cap / Hard Cap**: +4.4 / +9.4 above Low HI of last 365 days
- **26.5-Bremse** (DGV-specific): once HI has been below 26.5, it can never exceed 26.5 again
- **4-year rule** (DGV-specific): only SDs from the last 4 years count (enforced in `repository/handicap.go`)

## templ workflow

`.templ` files must be compiled before `go build`. The `make generate` / `make build` targets handle this. Generated `*_templ.go` files are in the same directory as the `.templ` files — do not edit them manually.

## Adding a new page

1. Add a `.templ` component in `internal/templates/pages/` (no inline JS/CSS — see Security rules)
2. Add a handler function in `internal/handler/`; validate input via `validate.go`, report errors via `serverError`
3. Register the route in `cmd/server/main.go`
4. Run `make generate` to pick up the new template
