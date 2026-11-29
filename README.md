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

The image is built automatically on every push to `main`:
`ghcr.io/cn3y/hcp-mgmt:latest`

### PostgreSQL instead of SQLite

Uncomment the Postgres block in `docker-compose.yml` and set:

```env
DB_DRIVER=postgres
DATABASE_URL=postgres://hcp:hcp@postgres:5432/hcp?sslmode=disable
```

## Local Development

Requirements: Go 1.26+, [templ CLI](https://templ.guide/quick-start/installation)

```bash
# HTMX is vendored in static/js/htmx.min.js; to update, bump HTMX_VERSION in the Makefile and run:
# make htmx

# Dependencies
go mod tidy

# Build and run
make run

# Regenerate templates only
make generate

# Tests (handicap calculation logic)
make test
```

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
