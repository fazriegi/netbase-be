# NetBase BE

[![CI](https://github.com/fazriegi/netbase-be/actions/workflows/ci.yml/badge.svg)](https://github.com/fazriegi/netbase-be/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)](https://www.postgresql.org/)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](https://www.docker.com/)

Backend API for **NetBase**, a personal finance platform for tracking assets, liabilities, cashflow transactions, financial milestones, and historical net worth.

- **Live Demo:** [netbase.fegi.dev](https://netbase.fegi.dev)
- **API Collection:** [Postman Collection](postman/netbase.postman_collection.json)

---

## Tech Stack

- **Language & HTTP:** Go 1.27 (`net/http` standard library router, `log/slog`)
- **Database:** PostgreSQL 16, [`sqlx`](https://github.com/jmoiron/sqlx), [`golang-migrate`](https://github.com/golang-migrate/migrate)
- **Precision Math:** [`shopspring/decimal`](https://github.com/shopspring/decimal) for monetary calculations
- **Scheduling:** [`gocron`](https://github.com/go-co-op/gocron) for background jobs
- **Auth & Validation:** JWT (`golang-jwt/jwt/v5`), `bcrypt` (`x/crypto`), `go-playground/validator/v10`
- **Logging:** Structured JSON `log/slog` with [`lumberjack`](https://github.com/natefinch/lumberjack) file rotation
- **Infrastructure:** Multi-stage Docker build, Docker Compose, GitHub Actions CI/CD, GHCR

---

## Key Features

- **Authentication & User Settings** — Registration with default category seeding, login, `HttpOnly` JWT access/refresh cookie auth with refresh token rotation, logout revocation, profile, and customizable financial cycle start day.
- **Asset Management** — CRUD for liquid, investment (with Yahoo Finance ticker support), and physical assets, plus custom asset categories.
- **Liability Management** — CRUD for short-term and long-term liabilities with category-specific detail validation.
- **Transactions & Cashflow** — Income and expense tracking with optional transactional balance updates (assets & liabilities), negative-balance protection, summary metrics, and category cashflow allocation.
- **Net Worth & Financial Milestones** — Real-time net worth calculation, historical net worth trends across timeframes, and target milestone tracking with automatic completion status updates.
- **Dashboard Analytics** — Consolidated cashflow overview (custom billing cycle), savings rate, debt-to-asset ratio, net worth growth, and active milestone progress.
- **Scheduled Background Jobs** — Panic-safe cron schedulers:
  - `03:00` daily — Clean up expired refresh tokens
  - `17:00` weekdays — Sync stock prices via Yahoo Finance (RapidAPI)
  - `23:59` daily — Record daily net worth snapshots

---

## Architecture & Project Structure

Built with **Clean Architecture** to keep domain logic independent from delivery and persistence layers:

```text
.
├── main.go                           # Entrypoint, wiring, and graceful shutdown
├── internal/
│   ├── domain/                       # Entities, DTOs, and repository interfaces
│   ├── usecase/                      # Business logic and transaction orchestration
│   ├── repository/                   # PostgreSQL implementations (sqlx) & tx manager
│   ├── delivery/
│   │   ├── http/
│   │   │   ├── handler/              # REST handlers, routing, /healthz & /readyz
│   │   │   └── middleware/           # Auth, security, rate limiting, logging, recovery
│   │   └── cron/                     # Scheduled jobs (gocron)
│   └── infrastructure/
│       └── yahoo/                    # External stock price provider (RapidAPI)
├── pkg/                              # Shared utilities (context keys, HTTP, JWT, logger, validator)
├── db/
│   ├── ERD.png                       # Entity Relationship Diagram
│   └── migrations/                   # Versioned SQL migrations (golang-migrate)
├── postman/                          # Postman API collection
└── .github/workflows/                # CI and CD GitHub Actions workflows
```

---

## Security & Observability Highlights

### Security

- **HttpOnly JWT Cookies** — Access and refresh tokens stored in `HttpOnly` cookies with configurable `Secure` and `SameSite` attributes.
- **Per-Route Rate Limiting** — Isolated IP-based rate limiters on auth endpoints (`/v1/register`, `/v1/login`, `/v1/refresh_token`) with dynamic `Retry-After` headers.
- **Request Security Middleware** — Origin-based CSRF verification on state-changing methods (`POST`, `PUT`, `PATCH`, `DELETE`), strict `application/json` `Content-Type` enforcement (including chunked requests), and a 1 MB request body limit returning `413 Payload Too Large`.
- **Transactional Integrity** — Row-level locking (`FOR UPDATE`) and database transactions for balance-mutating operations and stock price updates.
- **Graceful Shutdown** — Handles `SIGINT`/`SIGTERM` cleanly across HTTP server, cron schedulers, database connections, and log files.

### Observability

- **Structured JSON Logging (`log/slog`)** — Logs to both `stdout` and rotating log files (`lumberjack`) with relative source file paths.
- **End-to-End Request Tracing** — `RequestIDMiddleware` generates or propagates `X-Request-ID`, and a custom `slog.Handler` (`ContextHandler`) automatically attaches `request_id` to every context-aware log across middleware, handlers, and usecases.
- **Health & Readiness Probes**:
  - `GET /healthz` — Liveness probe (`200 OK`, no DB dependency).
  - `GET /readyz` — Readiness probe (`200 OK` / `503 Service Unavailable`, verifies PostgreSQL connectivity with a 2s timeout).

---

## Database Design

![ERD](db/ERD.png)

Schema changes are managed as versioned SQL migrations in [`db/migrations/`](db/migrations/) using `golang-migrate`.

---

## Getting Started

### Option 1: Docker Compose (Recommended)

#### Prerequisites

- [Docker](https://docs.docker.com/get-docker/) and [Docker Compose](https://docs.docker.com/compose/install/)

#### Steps

1. **Clone the repository and configure environment variables:**

   ```bash
   git clone https://github.com/fazriegi/netbase-be.git
   cd netbase-be
   cp .env.example .env
   ```

2. **Edit `.env`** with your local credentials and secrets.

3. **Build and start the stack:**

   ```bash
   docker compose up --build -d
   ```

   > This starts PostgreSQL 16, runs all SQL migrations from `db/migrations/` via `golang-migrate`, builds the multi-stage Go binary image, and launches the API server.

4. **Useful Docker commands:**

   ```bash
   docker compose ps          # Check container status
   docker compose logs -f web # Tail backend logs
   docker compose down        # Stop containers
   docker compose down -v     # Stop containers and wipe database volume
   ```

---

### Option 2: Local Development

#### Prerequisites

- Go 1.27+
- PostgreSQL 16+
- [`golang-migrate`](https://github.com/golang-migrate/migrate) CLI (for running migrations locally)

#### Steps

1. **Clone and install dependencies:**

   ```bash
   git clone https://github.com/fazriegi/netbase-be.git
   cd netbase-be
   go mod tidy
   ```

2. **Configure `.env`:**

   ```bash
   cp .env.example .env
   ```

3. **Run database migrations:**

   ```bash
   make migrate-up    # Apply all up migrations (loads .env)
   make migrate-down  # Roll back the last migration
   ```

4. **Run the server, tests, or full verification:**

   ```bash
   make run    # Build (-trimpath) and run bin/netbase-be
   make test   # Run unit tests with race detector
   make vet    # Run go vet
   make check  # Verify modules, vet, and run race-enabled tests (matches CI)
   make clean  # Remove build artifacts
   ```

---

## Environment Variables

| Variable          | Required     | Default / Example                             | Description                                                       |
| ----------------- | ------------ | --------------------------------------------- | ----------------------------------------------------------------- |
| `NAME`            | No           | `NETBASE-BE`                                  | Application identifier                                            |
| `ENV`             | No           | `development`                                 | Runtime environment (`development`, `production`)                 |
| `PORT`            | No           | `8080`                                        | HTTP server port                                                  |
| `LOG_FILE`        | No           | `app.log`                                     | Path for rotating JSON log output                                 |
| `DB_USER`         | Yes (Docker) | `postgres`                                    | PostgreSQL username                                               |
| `DB_PASSWORD`     | Yes (Docker) | `password`                                    | PostgreSQL password                                               |
| `DB_HOST`         | Yes (Local)  | `localhost`                                   | PostgreSQL host                                                   |
| `DB_PORT`         | No           | `5432`                                        | PostgreSQL port                                                   |
| `DB_NAME`         | Yes (Docker) | `netbase`                                     | PostgreSQL database name                                          |
| `DB_SSLMODE`      | No           | `disable`                                     | PostgreSQL SSL mode (`disable`, `require`, etc.)                  |
| `DATABASE_URL`    | Yes          | `postgres://...`                              | Full PostgreSQL connection DSN                                    |
| `JWT_SECRET`      | Yes          | `secret_key_for_jwt`                          | Signing key for JWT access and refresh tokens                     |
| `ALLOWED_ORIGIN`  | No           | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated allowed CORS & CSRF origins                       |
| `COOKIE_SECURE`   | No           | `false`                                       | Set `true` in production over HTTPS                               |
| `COOKIE_SAMESITE` | No           | `lax`                                         | Set `none` (requires `COOKIE_SECURE=true`) for cross-site cookies |
| `RAPID_API_KEY`   | No           | `xxxxx`                                       | RapidAPI key for Yahoo Finance stock price updates                |

---

## CI/CD & Deployment

This project uses **GitHub Actions** for automated testing, container builds, and VPS deployment:

### 1. Continuous Integration (CI)

- **Workflow:** [`.github/workflows/ci.yml`](.github/workflows/ci.yml)
- **Trigger:** Push and pull requests to `master` and `development`.
- **Checks:** `go mod verify`, `go test -v -race ./...`, and static binary build verification.

### 2. Docker Image & Continuous Deployment (CD)

- **Workflow:** [`.github/workflows/deploy.yml`](.github/workflows/deploy.yml)
- **Trigger:** Push to `master` (or manual `workflow_dispatch`).
- **Steps:** Builds a multi-stage Docker image, pushes it to **GitHub Container Registry** (`ghcr.io/fazriegi/netbase-be:latest`), and deploys over SSH using `docker-compose.prod.yml`.

### Required GitHub Secrets

Configure the following secrets in **Settings > Secrets and variables > Actions**:

| Secret              | Description                                                          |
| ------------------- | -------------------------------------------------------------------- |
| `SSH_HOST`          | IP address or domain name of your VPS                                |
| `SSH_USER`          | SSH username (e.g., `ubuntu`, `deploy`)                              |
| `SSH_KEY`           | Private SSH key for server access                                    |
| `SSH_PORT`          | _(Optional)_ SSH port (defaults to `22`)                             |
| `REMOTE_TARGET_DIR` | _(Optional)_ Target directory on server (defaults to `~/netbase-be`) |

### Manual Production Deployment

On your VPS, place `docker-compose.prod.yml` and `.env` in your project directory (`~/netbase-be`):

```bash
# 1. Pull the latest backend image from GHCR
docker compose -f docker-compose.prod.yml pull web

# 2. Start or update services (PostgreSQL, Migrations, and Backend API)
docker compose -f docker-compose.prod.yml up -d

# 3. Tail backend logs
docker compose -f docker-compose.prod.yml logs -f web
```

---

## Author

Fazri Egi — [GitHub](https://github.com/fazriegi)
