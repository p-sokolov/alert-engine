package rule

import "context"

type Repository interface {
	Create(context.Context, Rule, []byte) error
	ListByUser(context.Context, string) ([]StoredRule, error)
	Delete(context.Context, string, string) (bool, error)
	Get(context.Context, string, string) (StoredRule, bool, error)
	ListAll(context.Context) ([]StoredRule, error)
}
type StoredRule struct {
	ID, UserID, Name string
	Symbols          []string
	ConditionJSON    []byte
}
