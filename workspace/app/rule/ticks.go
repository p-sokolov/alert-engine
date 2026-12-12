package rule

import (
	"context"
	"time"
)

type Tick struct {
	Symbol    string    `json:"symbol"`
	Price     float64   `json:"price"`
	Timestamp time.Time `json:"timestamp"`
}
type Alert struct {
	AlertID     string         `json:"alert_id"`
	RuleID      string         `json:"rule_id"`
	Symbol      string         `json:"symbol"`
	TriggeredAt time.Time      `json:"triggered_at"`
	DetectedAt  time.Time      `json:"detected_at"`
	Values      map[string]any `json:"values"`
}
type TickStore interface {
	ProcessTicks(context.Context, []Tick, func(string) []Rule) error
	Alerts(context.Context, string, *time.Time) ([]Alert, error)
}
type EventProcessor struct {
	store TickStore
	index *Index
}

func NewEventProcessor(store TickStore, index *Index) *EventProcessor {
	return &EventProcessor{store: store, index: index}
}
func (p *EventProcessor) Process(ctx context.Context, ticks []Tick) error {
	return p.store.ProcessTicks(ctx, ticks, p.index.RulesFor)
}
func (p *EventProcessor) Alerts(ctx context.Context, user string, since *time.Time) ([]Alert, error) {
	return p.store.Alerts(ctx, user, since)
}
