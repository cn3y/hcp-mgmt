# Golf HCP Manager

A web-based golf handicap manager following DGV/WHS rules.

> **⚠️ Vibe-coded**
> This project was built entirely with AI assistance (Claude) — without manual
> line-by-line code review. The calculation logic was implemented to the best of
> our knowledge but does not replace official DGV software. In particular, the
> **9-hole SD supplement table** (`NineHoleSupplement`) contains approximated values
> that should be verified against the official DGV document. Use at your own risk.

## Features

- **Handicap Index** per DGV/WHS: Net Double Bogey, Score Differential, best 8 of 20 × 0.96
- **DGV-specific rules**: 26.5 brake, 4-year rule, 9-hole supplement table (since April 2024)
- **WHS adjustments**: Soft/Hard Cap, Exceptional Score Reduction (ESR)
- **Courses** with hole-by-hole data (par, stroke index) per tee (CR, slope, par)
- **Rounds** with gross score per hole, 9 or 18 holes
- Mark rounds as **HCP-relevant** or **training round** with "what if" simulation
- **Handicap history** as a time series
- **Delete** courses (only without rounds) and rounds; deleting an HCP round rebuilds the handicap history from the remaining rounds
- Light/dark theme, mobile-first

## Tech Stack

| Component | Technology |
|---|---|
| Backend | Go + [chi](https://github.com/go-chi/chi) |
| Templating | [templ](https://templ.guide) |
| Frontend | [HTMX](https://htmx.org) |
| CSS | Custom theme (CSS custom properties) |
| Database | SQLite (default) or PostgreSQL |
| Migrations | [goose](https://github.com/pressly/goose) |
| Container | Docker / k3s |

## Quick Start (Docker)

```bash
docker compose up
```

Open http://localhost:8080. Data is stored in a Docker volume.

> **No login:** the app has no authentication. Anyone who can reach port 8080
> can read and change all data. Run it only in a trusted network or behind an
> authenticating reverse proxy — see [Security](#security).

The image is built automatically on every push to `main`:
`ghcr.io/cn3y/hcp-mgmt:latest`

### PostgreSQL instead of SQLite

Use the separate compose file, which starts the app together with PostgreSQL 17:

```bash
POSTGRES_PASSWORD='choose-a-strong-password' docker compose -f docker-compose.postgres.yml up -d
```

To use an existing PostgreSQL server, set:

```env
DB_DRIVER=postgres
DATABASE_URL=postgres://user:pass@host:5432/dbname?sslmode=disable
```

The schema is created automatically on startup.

## Local Development

Requirements: Go 1.27+, [templ CLI](https://templ.guide/quick-start/installation) (same version as in `go.mod`)

```bash
# One-time: install the templ CLI and make sure $(go env GOPATH)/bin is on your PATH
go install github.com/a-h/templ/cmd/templ@v0.3.1118
export PATH="$PATH:$(go env GOPATH)/bin"

# Build and run (generates templates first) → http://localhost:8080, data in ./data/hcp.db
make run

# Regenerate templates only
make generate

# Tests (SQLite; integration tests also run against PostgreSQL if
# TEST_POSTGRES_URL is set — that database is wiped!)
make test
TEST_POSTGRES_URL='postgres://user@localhost:5432/hcp_test?sslmode=disable' make test

# Update vendored HTMX: bump HTMX_VERSION in the Makefile, then
make htmx
```

`go.sum` is committed, so no `go mod tidy` is needed after cloning. If you do run it,
run `make generate` first — `go mod tidy` fails while the generated templ packages are missing.

## Security

- **No authentication.** Expose the app only on a private network (home LAN, VPN,
  Tailscale) or put an authenticating reverse proxy in front of it.
- **Reverse proxy:** forward the original `Host` header. The built-in CSRF protection
  compares the browser's `Origin` with `Host` and rejects form submissions otherwise.
  Terminate TLS at the proxy.
- **Hardening built in:** strict Content-Security-Policy (no inline scripts), CSRF
  protection, security headers, server-side input validation, request size limit and
  timeouts, generic error messages (details only in the server log), foreign keys
  enforced on SQLite.
- **Container** runs as unprivileged user `app` (UID 10001); only `/data` is writable.

### Upgrading an existing Docker volume

Images before the non-root change ran as root, so an existing SQLite volume is owned
by root. Fix the ownership once before starting the new image:

```bash
docker compose down
docker run --rm -v hcp-mgmt_hcp-data:/data alpine chown -R 10001:10001 /data
docker compose up -d
```

(The volume name depends on the compose project; check with `docker volume ls`.)

## Handicap Calculation

All DGV/WHS logic lives in [`internal/service/handicap.go`](internal/service/handicap.go).

**Flow per HCP-relevant round:**
1. Adjusted Gross Score per hole (Net Double Bogey cap)
2. Score Differential = `(113 / Slope) × (AGS − CR)`
3. For 9-hole rounds: SD + supplement value from lookup table (`NineHoleSupplement`)
4. Best N of up to 20 differentials (progressive: 1 for 3–5 rounds … 8 from 20 rounds)
5. Average × 0.96
6. ESR: −1 or −2 if SD is ≥ 7.0 or ≥ 10.0 below HI at time of play
7. Soft Cap (+4.4) / Hard Cap (+9.4) above Low HI of the past 365 days
8. 26.5 brake (DGV): once HI has been below 26.5, it can never exceed 26.5 again
9. 4-year rule (DGV): only differentials from the last 4 years are counted

## License

[PolyForm Noncommercial License 1.0.0](LICENSE) — personal and non-commercial use
permitted, commercial use explicitly prohibited.
