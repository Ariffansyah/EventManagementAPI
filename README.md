# Event Management API

A REST API for managing events, users, and ticket registrations, built with Go and [Gin](https://gin-gonic.com/), backed by [Supabase](https://supabase.com) (Postgres).

## Features

- **Events** — CRUD with quota tracking, registration counts, and status workflow (`DRAFT`, `PUBLISHED`, `CANCELLED`, `COMPLETED`)
- **Users** — registration and login with Argon2id password hashing and JWT bearer auth
- **Role-based access control** — `ADMIN`, `PANITIA`, `USER` roles mapped to fine-grained permissions
- **Tickets** — registration, QR check-in, and cancellation, with quota enforcement and ownership checks (users can only act on their own tickets unless they hold a manage permission)
- **QR check-in** — each ticket carries a random 128-bit token; scanning it checks the holder in, scoped to the event being scanned for, and a second scan is rejected
- **Validation** — request bodies validated with clear, field-level error messages
- **Centralized error handling** — Postgres errors (not found, unique violations, foreign key violations, check constraints, malformed UUIDs) mapped to consistent JSON responses and HTTP status codes
- **Rate limiting** — login and registration limited per client IP, backed by Postgres so limits hold across multiple server instances
- **Pagination** — `page`/`limit` query params on every list endpoint
- **Caching** — in-memory response cache for public event endpoints, invalidated on writes
- **Structured logging** — JSON logs via `log/slog`, with a unique request ID per request for tracing
- **Graceful shutdown** — drains in-flight requests on `SIGINT`/`SIGTERM` instead of dropping them
- **Interactive API docs** — Swagger UI served at `/docs`

## Tech stack

| | |
|---|---|
| Language | Go |
| Web framework | [Gin](https://github.com/gin-gonic/gin) |
| Database | PostgreSQL ([Supabase](https://supabase.com)) |
| DB driver | [pgx v5](https://github.com/jackc/pgx) |
| Auth | JWT ([golang-jwt](https://github.com/golang-jwt/jwt)) + Argon2id (`golang.org/x/crypto/argon2`) |
| API docs | OpenAPI 3.0 + Swagger UI |

## Project structure

```
.
├── main.go                    entrypoint: config, DB connection, server lifecycle
├── migrations/                versioned SQL migrations (up/down)
├── docs/                      OpenAPI spec + Swagger UI page, served at /docs
└── internal/
    ├── routes/                route registration and middleware wiring
    ├── handlers/              request handlers (users, events, tickets, auth)
    ├── models/                 database row structs
    ├── middleware/             auth, RBAC, rate limiting, logging, recovery, CORS
    ├── rbac/                   role and permission definitions
    ├── password/               Argon2id password hashing
    ├── cache/                  in-memory TTL cache
    └── database/               connection pool setup
```

## Getting started

### Prerequisites

- Go 1.26 or later
- A [Supabase](https://supabase.com) project (or any PostgreSQL database)

### Setup

1. **Create a database.** In Supabase: **Project Settings → Database → Connection pooling**, and copy the pooled connection string (port `6543`) — pooled connections are strongly recommended over the direct connection for hosted deployments.

2. **Configure environment variables.**

   ```bash
   cp .env.example .env
   ```

   | Variable | Required | Description |
   |---|---|---|
   | `DATABASE_URL` | yes | PostgreSQL connection string |
   | `JWT_SECRET` | yes | Secret used to sign/verify JWTs — the server refuses to start without it |
   | `PORT` | no | Port to listen on (default `8080`) |
   | `GIN_MODE` | no | `debug` or `release` |
   | `DB_MAX_CONNS` | no | Max DB connections in the pool (default `5`) |

3. **Run the migrations** in `migrations/` against your database, in order (`0001`, `0002`, `0003`, ...) — via the Supabase SQL editor, `psql`, or your migration tool of choice.

4. **Install dependencies and run:**

   ```bash
   go mod download
   go run .
   ```

5. **Verify it's running:**

   ```bash
   curl localhost:8080/health
   ```

## API documentation

Full API documentation — every endpoint, request/response schema, auth requirements, and status codes — is served as interactive Swagger UI at [`/docs`](http://localhost:8080/docs) once the server is running (raw OpenAPI spec at `/docs/openapi.json`).
