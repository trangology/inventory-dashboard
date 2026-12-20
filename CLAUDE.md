# Intelligent Inventory Dashboard: working notes for Claude Code

A Go REST API with PostgreSQL that lists a dealership's vehicles, flags aging
stock (more than 90 days in stock) and saves actions on aging vehicles. This is
a technical assessment; the client side is stubbed with an OpenAPI contract and
a cURL script.

## Read first

- `docs/plan.md`: the approved implementation plan (assumptions A1-A13,
  acceptance criteria AC1-AC14, steps 1-7, submission requirements).
- `docs/ai-collaboration-log.md`: decisions and review findings so far. Keep
  adding to it.

## How to work on this repo

- Idiomatic Go only; don't borrow conventions from other languages. No
  unnecessary or redundant code: every file and dependency must trace to a
  requirement or an acceptance criterion.
- Ask before changing scope or architecture. Small, reversible choices: make
  them and say so.
- After each step, report what changed, which checks actually ran, and what is
  still unverified.
- When review finds a meaningful issue or a decision changes, add a log entry:
  the direction given, what was found, what changed, how it was verified.
- One commit per plan step. Commit author is a placeholder for now
  (`Inventory Dashboard Dev <dev@example.com>`, repo-local config only).
- The domain (`internal/domain/...`) must not import adapters, pgx, goose or
  `net/http`. `make check-deps` enforces this.

## Status at handover (2026-12-18)

The first part was built in a cloud workspace whose network blocked the Go
module proxy, so nothing that needs pgx or goose has been compiled yet. There
is no git history and no `go.sum` yet.

| Part | State |
|---|---|
| `internal/domain/inventory` + unit tests | Done. `go test -race` passes. |
| `internal/adapter/httpapi` handlers, errors, middleware + `handlers_test.go` | Done. Tests pass against a stub repository. |
| `internal/adapter/postgres/migrations/00001_init.sql`, `seed.sql` | Run against PostgreSQL 16: up, down, up; seed is idempotent (28 vehicles, 4 actions); the list query's plan uses both indexes. |
| `api/openapi.yaml` | Lints valid with `npx @redocly/cli lint api/openapi.yaml` (3 by-design exceptions in `.redocly.lint-ignore.yaml`). |
| `make check-deps` | Passes. |
| `internal/adapter/postgres/postgres.go`, `repository.go` | Written, **not compiled**. |
| `cmd/server/main.go` | Written, **not compiled**. |
| `internal/adapter/httpapi/api_test.go` (end-to-end, AC1-AC11) | Written, **not compiled or run**. |
| `scripts/demo.sh` | Syntax-checked only; never run against the server. |
| `Dockerfile`, `compose.yaml`, Makefile `test` target | Written, never run (no Docker in the cloud workspace). |
| `docs/system-design.md`, `README.md` | Not started (step 6). |

Changes already made against the plan (log entries 16 and 17):
- `POST .../actions` returns `201` with the saved action and **no `Location`
  header**, because no endpoint reads a single action.
- The domain declares `ErrUnavailable`; the Postgres adapter wraps connection
  failures and timeouts in it; `httpapi` maps it to `503`.

## Next steps

1. `go mod tidy` (adds pgx v5 and goose v3, creates `go.sum`), then
   `go build ./...` and fix compile errors. Things worth checking:
   - the goose v3 Provider API: `goose.NewProvider(goose.DialectPostgres, db, fsys)`;
   - pgx scanning `date` into `time.Time`, and the `::text` casts used for UUIDs;
   - the seed runs as one multi-statement `tx.Exec` with no arguments, which
     relies on pgx using the simple protocol in that case.
2. Start the database: `docker compose up -d db` (host port **5433**; the
   `inventory_test` database is created only when the volume is first made).
   Run everything:
   `TEST_DATABASE_URL='postgres://inventory:inventory@localhost:5433/inventory_test?sslmode=disable' go test -race -count=1 ./...`
   Also run `make test` (tests in a container) and `make lint`, and
   staticcheck: `go run honnef.co/go/tools/cmd/staticcheck@latest ./...`.
3. `docker compose up --build`, then `make demo`. By hand: restart the app and
   check the action is still listed (AC6); `docker compose stop db` and check
   the API and `/readyz` return 503 (AC11). Stopping the database while the
   app runs may produce errors that `storageError` in
   `internal/adapter/postgres/repository.go` doesn't yet classify as
   unavailable; if so, fix that and log it.
4. `git init`, then commit in plan-step order (scaffold, list flow, save flow,
   hardening, client stub).
5. Step 6: `docs/system-design.md` and `README.md`, following the plan's
   Submission section. Paste real output (test summary, `make demo`
   transcript, fresh-clone check), each labelled with where it ran. The README's
   AI Collaboration Narrative tells two log entries in full; prefer findings
   from implementation that have real test output.
6. Step 7: a seven-minute video outline, delivered separately, not committed.

This file is for development; delete it or keep it in the repo as you prefer.
