CREATE TABLE IF NOT EXISTS rules (
    id text PRIMARY KEY,
    user_id text NOT NULL,
    name text NOT NULL,
    condition jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz NULL
);

CREATE TABLE IF NOT EXISTS rule_symbols (
    rule_id text NOT NULL REFERENCES rules(id),
    symbol text NOT NULL,
    PRIMARY KEY (rule_id, symbol)
);

CREATE INDEX IF NOT EXISTS rule_symbols_by_symbol ON rule_symbols (symbol, rule_id);

CREATE TABLE IF NOT EXISTS rule_states (
    rule_id text NOT NULL REFERENCES rules(id),
    symbol text NOT NULL,
    last_matched boolean NOT NULL,
    node_values jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (rule_id, symbol)
);

CREATE TABLE IF NOT EXISTS instrument_cursors (
    symbol text PRIMARY KEY,
    last_tick_at timestamptz NOT NULL,
    last_price double precision NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS alerts (
    id text PRIMARY KEY,
    user_id text NOT NULL,
    rule_id text NOT NULL REFERENCES rules(id),
    symbol text NOT NULL,
    triggered_at timestamptz NOT NULL,
    detected_at timestamptz NOT NULL,
    values jsonb NOT NULL
);

CREATE INDEX IF NOT EXISTS alerts_by_user_detected ON alerts (user_id, detected_at, id);
