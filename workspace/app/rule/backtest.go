package rule

import (
	"context"
	"fmt"
)

type DailyPoint struct {
	Date       string
	Price      float64
	Indicators map[string]float64
	Fields     map[string]float64
}

type DailyDataSource interface {
	Daily(ctx context.Context, symbol string, days int, specs []Indicator, fields []string) ([]DailyPoint, error)
}

type BacktestAlert struct {
	Symbol      string         `json:"symbol"`
	TriggeredAt string         `json:"triggered_at"`
	Values      map[string]any `json:"values,omitempty"`
}

func (s *Service) Backtest(ctx context.Context, userID, ruleID string, days int, source DailyDataSource) ([]BacktestAlert, error) {
	if days <= 0 || days > 3650 {
		return nil, &ValidationError{Message: "days must be between 1 and 3650"}
	}
	stored, ok, err := s.repository.Get(ctx, userID, ruleID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("rule not found")
	}
	condition, err := parseCondition(stored.ConditionJSON, "root")
	if err != nil {
		return nil, err
	}
	r := Rule{ID: stored.ID, UserID: stored.UserID, Name: stored.Name, Symbols: stored.Symbols, Condition: condition}
	specs, fields := collectDailyOperands(condition)
	var alerts []BacktestAlert
	for _, symbol := range r.Symbols {
		points, err := source.Daily(ctx, symbol, days, specs, fields)
		if err != nil {
			return nil, err
		}
		var previous NodeValues
		matched := false
		for _, point := range points {
			values := dailyValues{point: point}
			eval := (Evaluator{}).Evaluate(condition, values, previous)
			if Fires(matched, eval.Matched) {
				alerts = append(alerts, BacktestAlert{Symbol: symbol, TriggeredAt: point.Date, Values: map[string]any{"price": point.Price}})
			}
			matched, previous = eval.Matched, eval.Next
		}
	}
	return alerts, nil
}

type dailyValues struct{ point DailyPoint }

func (d dailyValues) Price() (float64, bool) { return d.point.Price, true }
func (d dailyValues) Indicator(spec Indicator) (float64, bool) {
	v, ok := d.point.Indicators[indicatorKey(spec)]
	return v, ok
}
func (d dailyValues) Field(path string) (float64, bool) { v, ok := d.point.Fields[path]; return v, ok }

func indicatorKey(spec Indicator) string {
	return spec.Name + "|" + spec.Interval + "|" + spec.Output + "|" + fmt.Sprint(spec.TimePeriod) + "|" + fmt.Sprint(spec.Parameters)
}
func collectDailyOperands(c Condition) ([]Indicator, []string) {
	seenI, seenF := map[string]bool{}, map[string]bool{}
	var is []Indicator
	var fs []string
	var walk func(Condition)
	walk = func(n Condition) {
		switch x := n.(type) {
		case All:
			for _, v := range x.Items {
				walk(v)
			}
		case Any:
			for _, v := range x.Items {
				walk(v)
			}
		case Comparison:
			for _, o := range []Operand{x.Left, x.Right} {
				switch v := o.(type) {
				case Indicator:
					if v.Interval == "1day" && !seenI[indicatorKey(v)] {
						seenI[indicatorKey(v)] = true
						is = append(is, v)
					}
				case Field:
					if !seenF[v.Path] {
						seenF[v.Path] = true
						fs = append(fs, v.Path)
					}
				}
			}
		}
	}
	walk(c)
	return is, fs
}
