# Twelve Data Alert Engine

Public production deployment: https://alert-engine-production-f0e57dd6.up.railway.app

Go modular monolith using Gin, Cobra, pgx/PostgreSQL, and Twelve Data REST/WebSocket APIs. It validates rules, runs daily backtests, processes live WebSocket and public evaluation ticks, persists alert state, and recovers it after restart.

## Confirmed submission results

| Check | Result |
|---|---:|
| Reachability | 1/1 |
| Validation | 8/8 |
| CRUD | 5/5 |
| Daily backtest | 13/13 |
| Fundamentals | 2/3 |
| Stream | 9/9 |
| Detection latency | median 20 ms, maximum 32 ms |
| Level 1 | PASS, 10/10 |
| Level 2 | PASS, 15/15 |
| Level 3 restart recovery | PASS, 3/3 locally |

Level 3 was verified with a local `kill -9` recovery test. Levels 5, 6, and 7 are not claimed as fully passed. Fundamentals are implemented and partially verified, but are not a complete level claim.

Known limitation: F03 expects no earnings surprise for SPY, while the live Twelve Data response contains `earnings[0].surprise_prc = 13.45`. No SPY-specific exception or evaluator change was added.

## Run locally

Requirements: Go 1.24+, PostgreSQL 16+, and a Twelve Data API key.

```bash
cp .env.example .env
# Set TWELVE_DATA_API_KEY in .env
go run ./cmd/app migrate
go run ./cmd/app serve
```

Alternatively, `task up` starts PostgreSQL and the application with Docker Compose. The Docker image installs Debian's `ca-certificates` package for verified REST and WebSocket TLS.

Environment variables: `DATABASE_URL` (required), `HTTP_ADDR` (optional; Railway's `PORT` is used when absent), `TWELVE_DATA_API_KEY`, `TWELVE_DATA_BASE_URL` (default `https://api.twelvedata.com`), and `TWELVE_DATA_WS_URL` (default `wss://ws.twelvedata.com/v1/quotes/price`).

## API

The complete contract is in [openapi.yaml](openapi.yaml).

| Method | Path | Purpose |
|---|---|---|
| POST | `/users/{user_id}/rules` | Create and validate a rule |
| GET | `/users/{user_id}/rules` | List rules |
| DELETE | `/users/{user_id}/rules/{rule_id}` | Delete a rule |
| GET | `/users/{user_id}/rules/{rule_id}/backtest?days=30` | Side-effect-free daily backtest |
| GET | `/users/{user_id}/alerts?since=...` | List persisted alerts |
| POST | `/eval/ticks` | Public atomic evaluation tick batch |

## Architecture and guarantees

`app/rule` owns parsing, validation, and evaluation and has no infrastructure dependencies. Rules are indexed by symbol in memory for fast candidate lookup; PostgreSQL remains the source of truth. WebSocket ticks and `/eval/ticks` use the same event processor.

Live `rule_states` are durable per `(rule_id, symbol)`. Rule-state transitions and alerts are committed atomically, so alerts fire only on false-to-true crossings and repeated ticks do not create duplicate alerts. Batch EVAL ticks use one PostgreSQL transaction; affected symbols are coordinated in lexical order. Backtests do not read or write live state.

Startup runs migrations, restores the rule index, and starts WebSocket subscriptions. The REST client has a thread-safe 610-credit/minute limiter, one-minute cache for successful identical requests, concurrent request deduplication, and 429 backoff. External REST calls occur before event-state transactions.

## Verification

```bash
go test -race ./...
go build ./cmd/app
go vet ./...
python evals/run_evals.py --url https://alert-engine-production-f0e57dd6.up.railway.app
```

For restart verification, use `--only stream --save-state state.json`, restart the service, then run `--after-restart state.json`.

## Submission files

The repository includes [Dockerfile](Dockerfile), [docker-compose.yml](docker-compose.yml), [.env.example](.env.example), [openapi.yaml](openapi.yaml), embedded PostgreSQL migrations, and Taskfile commands for local setup.

## 2–3 minute demo script

1. Open the public URL and state the confirmed score: Level 1 10/10 and Level 2 15/15, with 20 ms median detection latency.
2. Create a price-crossing rule with `POST /users/demo/rules`, then submit two ordered ticks to `POST /eval/ticks`; show the single alert from `GET /users/demo/alerts`.
3. Explain that rules are indexed by symbol, state and alerts are committed atomically in PostgreSQL, and a false-to-true transition prevents repeats.
4. Show the daily backtest endpoint and mention the 13/13 result. Close with the local `kill -9` restart recovery result (3/3) and the documented F03 live-data limitation.
