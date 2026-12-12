package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twelve-data/alert-engine/app/rule"
)

type RuleRepository struct{ pool *pgxpool.Pool }

func NewRuleRepository(pool *pgxpool.Pool) *RuleRepository { return &RuleRepository{pool: pool} }

func (r *RuleRepository) Create(ctx context.Context, item rule.Rule, conditionJSON []byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO rules (id, user_id, name, condition) VALUES ($1, $2, $3, $4)`, item.ID, item.UserID, item.Name, conditionJSON)
	if err != nil {
		return fmt.Errorf("insert rule: %w", err)
	}
	batch := &pgx.Batch{}
	for _, symbol := range item.Symbols {
		batch.Queue(`INSERT INTO rule_symbols (rule_id, symbol) VALUES ($1, $2)`, item.ID, symbol)
	}
	results := tx.SendBatch(ctx, batch)
	for range item.Symbols {
		if _, err := results.Exec(); err != nil {
			results.Close()
			return fmt.Errorf("insert rule symbol: %w", err)
		}
	}
	if err := results.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *RuleRepository) ListByUser(ctx context.Context, userID string) ([]rule.StoredRule, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT r.id, r.user_id, r.name, r.condition, array_agg(rs.symbol ORDER BY rs.symbol)
		FROM rules r JOIN rule_symbols rs ON rs.rule_id = r.id
		WHERE r.user_id = $1 AND r.deleted_at IS NULL
		GROUP BY r.id ORDER BY r.created_at, r.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]rule.StoredRule, 0)
	for rows.Next() {
		var item rule.StoredRule
		if err := rows.Scan(&item.ID, &item.UserID, &item.Name, &item.ConditionJSON, &item.Symbols); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *RuleRepository) Delete(ctx context.Context, userID, ruleID string) (bool, error) {
	command, err := r.pool.Exec(ctx, `UPDATE rules SET deleted_at = now() WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`, ruleID, userID)
	if err != nil {
		return false, err
	}
	return command.RowsAffected() == 1, nil
}

func (r *RuleRepository) Get(ctx context.Context, userID, ruleID string) (rule.StoredRule, bool, error) {
	var item rule.StoredRule
	err := r.pool.QueryRow(ctx, `SELECT r.id,r.user_id,r.name,r.condition,COALESCE(array_agg(rs.symbol ORDER BY rs.symbol),'{}') FROM rules r LEFT JOIN rule_symbols rs ON rs.rule_id=r.id WHERE r.id=$1 AND r.user_id=$2 AND r.deleted_at IS NULL GROUP BY r.id`, ruleID, userID).Scan(&item.ID, &item.UserID, &item.Name, &item.ConditionJSON, &item.Symbols)
	if err == pgx.ErrNoRows {
		return rule.StoredRule{}, false, nil
	}
	if err != nil {
		return rule.StoredRule{}, false, err
	}
	return item, true, nil
}

func (r *RuleRepository) ListAll(ctx context.Context) ([]rule.StoredRule, error) {
	rows, err := r.pool.Query(ctx, `SELECT r.id,r.user_id,r.name,r.condition,array_agg(rs.symbol ORDER BY rs.symbol) FROM rules r JOIN rule_symbols rs ON rs.rule_id=r.id WHERE r.deleted_at IS NULL GROUP BY r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []rule.StoredRule
	for rows.Next() {
		var item rule.StoredRule
		if err := rows.Scan(&item.ID, &item.UserID, &item.Name, &item.ConditionJSON, &item.Symbols); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
