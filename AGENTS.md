# Engineering decisions

- The application is a Go modular monolith: Gin for HTTP, Cobra commands, PostgreSQL through pgx. Do not split it into services.
- `app/rule` owns rule parsing, validation and condition evaluation. It must not depend on Gin, pgx, or Twelve Data clients.
- WebSocket ticks and `POST /eval/ticks` will enter the same market-event processor. `/eval/ticks` is public and has no authentication.
- Rules are indexed by symbol in memory; PostgreSQL is the source of truth. Rule mutations and event processing will coordinate through ordered per-symbol gates.
- A batch of eval ticks will use one PostgreSQL transaction, acquire all affected symbols in lexical order, and either commit all state/alerts or roll back all changes.
- Timestamps are non-decreasing per symbol: equal timestamps are valid events and must not be deduplicated. Alert correctness comes from atomic rule-state transitions, not a timestamp uniqueness constraint.
- Live `rule_states` are keyed by `(rule_id, symbol)`. Backtests are side-effect-free and do not share or persist this state.
- Event processing will batch read and write rule states. External HTTP calls must happen before a PostgreSQL transaction, never inside it.
- Use `float64` in Go and `double precision` in PostgreSQL for the MVP.
- Do not add level 4--9 infrastructure until a concrete level requires it.
- Read `TWELVE_DATA_API_KEY` from `.env`/environment. Never log or return the key.
- Organizer clarifications: WebSocket `triggered_at` is event receipt time; an older WebSocket timestamp represents a correction to a closed candle; EVAL uses supplied timestamps; un-warmed indicators are unavailable; an indicator crossing is true only on the tick closing that indicator's candle.
- Rules mixing stream intervals with `1day` indicators or `field` are rejected with HTTP 400; this avoids ambiguous evaluation context.
