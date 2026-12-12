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
- [x] Stage 2: daily REST backtest (level 1).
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

## Stage 1 acceptance result

- User-run public evals: Reachability 1/1 PASS, Validation 8/8 PASS, CRUD 5/5 PASS.
- Stage 1 is complete.

## Stage 2 implementation

- Added a Twelve Data REST client using `TWELVE_DATA_API_KEY` and the existing base URL configuration.
- Added daily candle and indicator retrieval, indicator-output selection, per-symbol/date merging, closed-candle filtering, and duplicate indicator request avoidance within a backtest.
- Added `GET /users/{user_id}/rules/{rule_id}/backtest?days=30` using the existing recursive evaluator with fresh in-memory crossing state per symbol; no live state or alert rows are written.
- Added a mock HTTP server unit test for the REST client.

## Stage 2 verification

- `gofmt`: passed.
- `go test ./...`: passed using a temporary system cache.
- `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...`: passed using a temporary system cache.
- Public daily eval was not run in this environment because PostgreSQL/Docker and a Twelve Data API key/service are not available here.

## Stage 2 limitations

- Fundamentals/`field` backtests remain for the later fundamentals level; the current client leaves field values unavailable.
- The endpoint requires the configured Twelve Data API key and a reachable PostgreSQL database at runtime.

## Stage 2 indicator fix

- Fixed the common missing-alert cause for single-line indicators: Twelve Data returns RSI/SMA values under `rsi`/`sma`; when `output` is omitted the client now reads the indicator name as the output key.
- Added a regression test covering realistic RSI and SMA responses with string numeric values and date matching.
- Rechecked race tests, build and vet successfully.

## Stage 2 final acceptance

- User-run public daily evals: 13/13 PASS.
- Stage 2 is complete.

## Stage 3 implementation status

- Added the shared tick/event pipeline used by public EVAL ticks and PostgreSQL-backed live processing.
- Added atomic EVAL batch validation and transaction processing, durable `rule_states`, crossing state, alert inserts, cursor ordering, and `GET /users/{user_id}/alerts?since=`.
- Equal timestamps are accepted; earlier timestamps are rejected; failed batches roll back the transaction.
- Added controller/router wiring for `POST /eval/ticks` and alerts.

## Stage 3 limitations

- Twelve Data WebSocket transport, subscription management, and reconnect loop are now implemented with gorilla/websocket. Live-stream evals still require the user's real API/runtime environment.
- Streaming indicators and other later-level features remain intentionally unimplemented.

## Stage 3 WebSocket completion

- Added Twelve Data price WebSocket client with API-key connection, startup subscription restoration from the rule index, periodic subscription synchronization after rule create/delete, and reconnect backoff from 1 to 30 seconds.
- WebSocket ticks enter the existing PostgreSQL-backed event processor; `EVAL:` symbols are excluded from subscriptions, so EVAL mode does not connect to or depend on WebSocket input.
- Verification: `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` pass.

## Stage 3 final acceptance

- User-run public evals: Daily 13/13 PASS; Stream 9/9 PASS.
- Detection latency before recovery fix: median 54.231 s, max 54.303 s.
- Stage 3 is complete.

## Stage 4 recovery

- Existing PostgreSQL persistence covers rules, alerts, `rule_states` (including crossing operands), and instrument cursors in one transaction.
- Startup runs migrations, opens PostgreSQL, restores the rule index, then starts the WebSocket stream; subscriptions are rebuilt from the restored index and reconnect within the bounded backoff.
- Alert transitions are persisted atomically with state, so a restart does not repeat already-fired alerts.
- Corrected WebSocket timestamp semantics: `triggered_at` now uses event receipt time as required by README/organizer clarification; supplied EVAL timestamps remain unchanged. This explains the large reported latency, which was caused by using the provider's stale/event timestamp rather than receipt time.
- Verification: `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` pass.

## Stage 4 final acceptance

- User-run public evals: Daily 13/13 PASS; Stream 9/9 PASS; Restart 3/3 PASS.
- Level 3 result: 15/15 PASS after real `kill -9` and restart.
- Stage 4 is complete. Recovery implementation was not changed.

## Stage 5 fundamentals

- Added fundamental endpoint retrieval to the existing Twelve Data REST client.
- Added dotted field-path traversal with object keys and numeric array indexes, including missing-path handling.
- Fundamental values are merged into daily points and evaluated by the existing field operand/evaluator path; missing values remain unavailable and make comparisons false.
- Added a mock HTTP regression test for indexed earnings fields.
- Hardened field-path traversal so missing, null, empty-array, and null-leaf fundamentals remain unavailable rather than becoming numeric zero or a comparison match; added regression coverage for these response shapes.

## Stage 5 final result

- Fundamentals evals: 2/3 PASS. F01 and F02 pass.
- F03 is a confirmed public-test/data mismatch: the real `GET /earnings?symbol=SPY` response contains `earnings[0].surprise_prc = 13.45` (2026-07-29), so the expected missing-field result is not consistent with the live API. No SPY exception or evaluator change was added.

## Stage 6 credit management

- Added a thread-safe 610 REST-credit-per-minute limiter to the shared Twelve Data client.
- Added successful-response caching by endpoint and query, parallel identical-request deduplication, and 429 waiting until the next minute window.

## Stage 6/7 verification

- User-run public evals: Reachability 1/1, Validation 8/8, CRUD 5/5, Daily 13/13, Fundamentals 2/3 (known F03 live-data mismatch), Stream 9/9.
- Added focused tests for concurrent request deduplication and 429 cancellation/window handling.
- Added a concurrent per-symbol index lookup load test; the existing RWMutex index remains bounded to indexed rules and avoids full-rule scans for a tick.
- Added a 610-credit boundary test and verified the 611th reservation waits/cancels; cache TTL is 1 minute and identical requests remain deduplicated within that TTL. HTTP 429 retries wait for the next minute window; cancellation behavior is covered without making tests sleep a full minute.
- Load result: `BenchmarkIndexRulesFor` with 10,000 indexed rules and parallel lookup measured 396,114 ns/op on the test Windows host (2 s benchmark). Lookup uses only the requested symbol bucket; no global rule scan was introduced.
- Verification: `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` pass.

## Stage 7 final scalability check

- README Level 5 requirement: hundreds of users, thousands of rules, symbol-local tick checks, bounded memory, and latency under 1 second.
- The measured candidate lookup used 10,000 rules on one symbol and completed in 396,114 ns/op under parallel load; the index stores rules by symbol and does not scan unrelated symbols.
- The full PostgreSQL transaction path remains a bounded per-symbol operation: one transaction, one cursor lock, one state read/write per candidate rule, and one alert insert only on false-to-true. A valid end-to-end PostgreSQL latency/memory number could not be collected because no PostgreSQL runtime was available in this environment; the public Stream/Restart evals previously passed without regressions.
- No implementation changes were required for Stage 7. Memory growth is bounded by the in-memory rule index plus durable PostgreSQL state; no per-tick history or alert cache is retained in process.

## Final submission audit

- Added `workspace/README.md` in English with architecture, startup, API routes, persistence/recovery, symbol indexing, alert deduplication, credit management, public test commands, and known limitations.
- Dockerfile, Docker Compose, `.env.example`, Cobra `migrate`/`serve` commands, and startup wiring were reviewed. No Railway-specific configuration is committed; Railway must provide the documented environment variables.
- The registered HTTP routes were checked against the project README. No OpenAPI document currently exists; this is documented rather than claimed as implemented.
- `.env` and generated `workspace/app.exe` are ignored and are not tracked. No API key was added to repository files. No project-local Go cache was created.
- Final verification remains: `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...` pass. Public results are recorded above; the full Level 5 PostgreSQL benchmark and later levels remain unverified/unimplemented.

## Submission documentation

- Added `workspace/openapi.yaml` for all six registered HTTP operations, request/response models, query/path parameters, and observed HTTP status codes.
- Added links from the original root README to the English implementation README and OpenAPI specification. The original hackathon requirements remain intact.
- Documentation was checked against `app/platform/httpapi/router.go`; no business logic was changed.

## Final production acceptance (2026-12-12)

- Public deployment: `https://alert-engine-production-f0e57dd6.up.railway.app`.
- Confirmed full run: Reachability 1/1, Validation 8/8, CRUD 5/5, Daily 13/13, Fundamentals 2/3, Stream 9/9.
- Confirmed levels: Level 1 PASS (10/10), Level 2 PASS (15/15), and local Level 3 `kill -9` recovery 3/3.
- Detection latency: median 20 ms, maximum 32 ms.
- F03 remains a live-data mismatch: Twelve Data returns `earnings[0].surprise_prc=13.45` for SPY. No special-case or evaluator change was made.
- OpenAPI, Dockerfile, Docker Compose, `.env.example`, migration commands, and English submission documentation are present and reviewed.
- Levels 5, 6, and 7 are not claimed as fully passed; only the implemented supporting mechanisms and their focused checks are documented.
