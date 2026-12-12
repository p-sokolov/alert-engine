package rule

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Service struct {
	repository Repository
	index      *Index
}

func NewService(repository Repository, index *Index) *Service {
	return &Service{repository: repository, index: index}
}

func (s *Service) Create(ctx context.Context, userID string, body []byte) (Rule, error) {
	input, condition, err := ParseCreateInput(body)
	if err != nil {
		return Rule{}, err
	}
	conditionJSON, err := json.Marshal(input.Condition)
	if err != nil {
		return Rule{}, fmt.Errorf("encode condition: %w", err)
	}
	item := Rule{ID: newID(), UserID: userID, Name: input.Name, Symbols: input.Symbols, Condition: condition, ConditionJSON: conditionJSON}
	if err := s.repository.Create(ctx, item, conditionJSON); err != nil {
		return Rule{}, err
	}
	s.index.Upsert(item)
	return item, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Rule, error) {
	stored, err := s.repository.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]Rule, 0, len(stored))
	for _, item := range stored {
		condition, err := parseCondition(item.ConditionJSON, "root")
		if err != nil {
			return nil, fmt.Errorf("stored rule %s is invalid: %w", item.ID, err)
		}
		items = append(items, Rule{ID: item.ID, UserID: item.UserID, Name: item.Name, Symbols: item.Symbols, Condition: condition, ConditionJSON: item.ConditionJSON})
	}
	return items, nil
}

func (s *Service) Get(ctx context.Context, userID, ruleID string) (Rule, bool, error) {
	item, ok, err := s.repository.Get(ctx, userID, ruleID)
	if err != nil || !ok {
		return Rule{}, ok, err
	}
	condition, err := parseCondition(item.ConditionJSON, "root")
	if err != nil {
		return Rule{}, false, err
	}
	return Rule{ID: item.ID, UserID: item.UserID, Name: item.Name, Symbols: item.Symbols, Condition: condition, ConditionJSON: item.ConditionJSON}, true, nil
}

func (s *Service) Delete(ctx context.Context, userID, ruleID string) (bool, error) {
	stored, found, err := s.repository.Get(ctx, userID, ruleID)
	if err != nil || !found {
		return found, err
	}
	deleted, err := s.repository.Delete(ctx, userID, ruleID)
	if deleted {
		s.index.Remove(Rule{ID: stored.ID, Symbols: stored.Symbols})
	}
	return deleted, err
}

func (s *Service) RestoreIndex(ctx context.Context) error {
	items, err := s.repository.ListAll(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		condition, err := parseCondition(item.ConditionJSON, "root")
		if err != nil {
			return err
		}
		s.index.Upsert(Rule{ID: item.ID, UserID: item.UserID, Name: item.Name, Symbols: item.Symbols, Condition: condition, ConditionJSON: item.ConditionJSON})
	}
	return nil
}

func newID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		panic("crypto/rand unavailable")
	}
	return hex.EncodeToString(bytes)
}
