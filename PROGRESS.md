# Progress

## Accepted design

- Modular Go monolith with Gin, Cobra, PostgreSQL and pgx.
- One domain event pipeline for WebSocket and eval ticks; public eval endpoint, no authorization.
- Typed, recursive condition AST with explicit validation and operand resolvers.
- PostgreSQL transactions atomically persist alerts, rule state and cursors. Multi-symbol eval batches use sorted locking and one transaction.
- A symbol index narrows candidates; PostgreSQL remains authoritative.
- Equal tick timestamps are allowed and are not an idempotency key.
- MVP uses float64/double precision and deliberately excludes level 4--9 infrastructure.

## Plan

- [x] Stage 1: application skeleton, migrations/bootstrap, rule CRUD, AST parser/evaluator, unit tests.
- [ ] Stage 2: daily REST backtest (level 1).
- [ ] Stage 3: WebSocket plus common tick pipeline and public eval endpoint (level 2).
- [ ] Stage 4: durable restart and reconnect verification (level 3).

## Stage 1 acceptance criteria

- Invalid rule JSON/schema returns a useful 400; valid daily and stream rules return 201 with an ID.
- Rule CRUD is user-isolated.
- The evaluator handles nested `all`/`any`, crossings, initial values and equal timestamps correctly.
- All comparison children are evaluated even when an `all`/`any` result is already determined, so next crossing state is not stale.
- `go test -race ./...` passes.

## Stage 1 actual result

- Completed parser support for indicator output, MACD/BBANDS defaults and preservation of extra indicator parameters.
- Mixed stream/daily/field rules are rejected with a validation error.
- Null value and price operands are rejected; repository errors are returned as 500 rather than validation 400.
- Added Docker Compose, Dockerfile, embedded migration command and corrected Taskfile test/build/migrate tasks.
- RuleIndex is restored on startup and updated on delete.
- Unit suite, build and vet pass. Public validation/CRUD evals were not runnable in this environment because Docker Desktop's PostgreSQL daemon is unavailable (`docker version` cannot connect to `dockerDesktopLinuxEngine`). The compose/bootstrap files are present; run `docker compose up -d postgres`, `go run ./cmd/app migrate`, then `go run ./cmd/app serve` and the public eval sections when the daemon is available.

## Remaining Stage 1 limitations

- No real PostgreSQL integration test was executed yet because the local Docker daemon is unavailable.
- Daily backtest, WebSocket, alerts endpoint and `/eval/ticks` remain intentionally unimplemented for the next stages.
- Migration bootstrap is idempotent for the current initial schema via `IF NOT EXISTS`; a versioned migration table is not needed until additional migrations exist.

## Recovery audit

- Restored missing Stage 1 files from `old_version/alert-engine` into the active `workspace` checkout.
- Existing `model.go`, `parser.go`, `repository.go`, `index.go` and `evaluator.go` were preserved.
- Restored repository/bootstrap files were reconciled with current interfaces: PostgreSQL `Get`/`ListAll`, embedded migrations, index restoration, and index removal on delete.
- `httpapi/router.go` was also restored because it was required by the existing `serve` command, although it was not in the originally listed missing files.
- Verified `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` successfully.

## Stage 1 final verification

- Added `TestIndicatorOutputDefaultsAndParameters` for MACD output default, BBANDS output default, and preservation of extra parameters.
- Removed duplicate `build` task and replaced undefined compose variables with explicit `.env`/`docker-compose.yml` paths; removed unavailable dev tasks.
- Updated `.dockerignore` to exclude environment files, Go caches, temporary output and local binaries.
- `gofmt`, `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` pass using system temporary Go caches (no new project-local caches were created).
- PostgreSQL and public validation/CRUD evals remain blocked because Docker Desktop's Linux daemon is unavailable in this environment; the Docker client reports that `dockerDesktopLinuxEngine` cannot be found.
- Stage 2 has not started.
