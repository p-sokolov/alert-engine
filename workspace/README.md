# Twelve Data Alert Engine

Go modular monolith using Gin, Cobra, pgx/PostgreSQL, and Twelve Data REST/WebSocket APIs.

Implemented levels: Level 1 daily backtesting; Level 2 live WebSocket alerts; Level 3 durable restart recovery; Level 6 fundamentals. Level 5 and Level 7 infrastructure was prepared with symbol indexing, bounded in-process state, a 610-credit limiter, one-minute cache, concurrent request deduplication, and 429 handling.

User-run public results: Reachability 1/1, Validation 8/8, CRUD 5/5, Daily 13/13, Stream 9/9, Restart 3/3. Fundamentals are 2/3 because F03 expects a missing SPY earnings field while the live API returns `surprise_prc=13.45`.

## Run

Requirements: Go 1.24+, PostgreSQL 16+, and a Twelve Data API key. Copy `.env.example` to `.env`, set `TWELVE_DATA_API_KEY`, then run `go run ./cmd/app migrate` and `go run ./cmd/app serve`. `task up` starts the Docker Compose stack. The Docker image runs `alert-engine serve`.

Environment variables are `DATABASE_URL` (required), `HTTP_ADDR` (default `:8080`), `TWELVE_DATA_API_KEY`, `TWELVE_DATA_BASE_URL` (default `https://api.twelvedata.com`), and `TWELVE_DATA_WS_URL`. Railway should provide these as service environment variables; no Railway-specific file is committed.

## API

| Method | Path | Purpose |
|---|---|---|
| POST | `/users/{user_id}/rules` | Create/validate a rule |
| GET | `/users/{user_id}/rules` | List rules |
| DELETE | `/users/{user_id}/rules/{rule_id}` | Delete a rule |
| GET | `/users/{user_id}/rules/{rule_id}/backtest?days=30` | Isolated daily backtest |
| GET | `/users/{user_id}/alerts?since=...` | Persisted alerts |
| POST | `/eval/ticks` | Public atomic EVAL batch |

There is no committed OpenAPI document. This table matches the Gin routes in `app/platform/httpapi/router.go`; exact response shapes are covered by the original README and public evals. EVAL returns `{"accepted":N}` only after commit; equal timestamps are accepted and earlier timestamps roll back the batch.

## Architecture

`app/rule` owns parsing and evaluation. `RuleIndex` maps symbols to candidate rules, so a tick only evaluates rules for its symbol. PostgreSQL is authoritative. WebSocket and EVAL ticks share one event processor. Rule state, crossing operands, cursors, and alerts are persisted; state and alerts are written in one transaction. Alerts occur only on false-to-true transitions.

Startup runs migrations, restores the rule index, and rebuilds WebSocket subscriptions. Reconnect uses bounded backoff. `EVAL:` symbols are never subscribed. The REST client limits 610 requests/minute, caches identical successful responses for one minute, deduplicates concurrent identical requests, and waits for the next window after 429.

## Checks

Run `go test -race ./...`, `go build ./cmd/app`, and `go vet ./...`. Public checks: `python evals/run_evals.py --url https://YOUR_PUBLIC_HOST`; daily only: `--only daily`; stream only: `--only stream`; restart state: `--only stream --save-state state.json`, restart the service, then `--after-restart state.json`.

## Limitations

F03 is a live-data/public-test mismatch; no SPY exception was added. A full end-to-end Level 5 PostgreSQL benchmark was not run because PostgreSQL was unavailable in development; the measured parallel index benchmark was 396,114 ns/op with 10,000 indexed rules. Stream indicators, news, UI, and other later levels are out of scope.
