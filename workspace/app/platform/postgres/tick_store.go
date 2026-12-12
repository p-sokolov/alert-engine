package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twelve-data/alert-engine/app/rule"
	"time"
)

type TickStore struct{ pool *pgxpool.Pool }

func NewTickStore(pool *pgxpool.Pool) *TickStore { return &TickStore{pool: pool} }

type priceValues struct{ p float64 }

func (v priceValues) Price() (float64, bool)                 { return v.p, true }
func (priceValues) Indicator(rule.Indicator) (float64, bool) { return 0, false }
func (priceValues) Field(string) (float64, bool)             { return 0, false }
func (s *TickStore) ProcessTicks(ctx context.Context, ticks []rule.Tick, lookup func(string) []rule.Rule) error {
	if len(ticks) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, t := range ticks {
		if t.Symbol == "" || t.Timestamp.IsZero() {
			return fmt.Errorf("invalid tick")
		}
		var last time.Time
		err := tx.QueryRow(ctx, `SELECT last_tick_at FROM instrument_cursors WHERE symbol=$1 FOR UPDATE`, t.Symbol).Scan(&last)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if err == nil && t.Timestamp.Before(last) {
			return fmt.Errorf("%s timestamp %s is before the previous tick", t.Symbol, t.Timestamp.Format(time.RFC3339Nano))
		}
		for _, r := range lookup(t.Symbol) {
			var matched bool
			var raw []byte
			err := tx.QueryRow(ctx, `SELECT last_matched,node_values FROM rule_states WHERE rule_id=$1 AND symbol=$2 FOR UPDATE`, r.ID, t.Symbol).Scan(&matched, &raw)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			prev := rule.NodeValues{}
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &prev)
			}
			ev := (rule.Evaluator{}).Evaluate(r.Condition, priceValues{t.Price}, prev)
			if rule.Fires(matched, ev.Matched) {
				b, _ := json.Marshal(map[string]any{"price": t.Price})
				_, err = tx.Exec(ctx, `INSERT INTO alerts(id,user_id,rule_id,symbol,triggered_at,detected_at,values) VALUES($1,$2,$3,$4,$5,$6,$7)`, newID(), r.UserID, r.ID, t.Symbol, t.Timestamp, time.Now().UTC(), b)
				if err != nil {
					return err
				}
			}
			nb, _ := json.Marshal(ev.Next)
			_, err = tx.Exec(ctx, `INSERT INTO rule_states(rule_id,symbol,last_matched,node_values) VALUES($1,$2,$3,$4) ON CONFLICT(rule_id,symbol) DO UPDATE SET last_matched=EXCLUDED.last_matched,node_values=EXCLUDED.node_values,updated_at=now()`, r.ID, t.Symbol, ev.Matched, nb)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO instrument_cursors(symbol,last_tick_at,last_price) VALUES($1,$2,$3) ON CONFLICT(symbol) DO UPDATE SET last_tick_at=EXCLUDED.last_tick_at,last_price=EXCLUDED.last_price,updated_at=now()`, t.Symbol, t.Timestamp, t.Price)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func (s *TickStore) Alerts(ctx context.Context, user string, since *time.Time) ([]rule.Alert, error) {
	q := `SELECT id,rule_id,symbol,triggered_at,detected_at,values FROM alerts WHERE user_id=$1`
	args := []any{user}
	if since != nil {
		q += ` AND detected_at >= $2`
		args = append(args, *since)
	}
	q += ` ORDER BY detected_at,id`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rule.Alert
	for rows.Next() {
		var a rule.Alert
		var b []byte
		if err := rows.Scan(&a.AlertID, &a.RuleID, &a.Symbol, &a.TriggeredAt, &a.DetectedAt, &b); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(b, &a.Values)
		out = append(out, a)
	}
	return out, rows.Err()
}
func newID() string { b := make([]byte, 16); _, _ = rand.Read(b); return hex.EncodeToString(b) }
