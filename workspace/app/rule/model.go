package rule

import (
	"encoding/json"
	"time"
)

type Rule struct {
	ID, UserID, Name string
	Symbols          []string
	Condition        Condition
	ConditionJSON    json.RawMessage
	CreatedAt        time.Time
}
type Condition interface{ conditionNode() }
type All struct{ Items []Condition }

func (All) conditionNode() {}

type Any struct{ Items []Condition }

func (Any) conditionNode() {}

type Comparison struct {
	NodeID string
	Left   Operand
	Op     Operator
	Right  Operand
}

func (Comparison) conditionNode() {}

type Operand interface{ operandNode() }
type Value struct{ Number float64 }

func (Value) operandNode() {}

type Price struct{}

func (Price) operandNode() {}

type Indicator struct {
	Name       string         `json:"name"`
	Interval   string         `json:"interval"`
	Output     string         `json:"output,omitempty"`
	TimePeriod int            `json:"time_period,omitempty"`
	Parameters map[string]any `json:"parameters,omitempty"`
}

func (Indicator) operandNode() {}

type Field struct{ Path string }

func (Field) operandNode() {}

type Operator string

const (
	GT           Operator = "gt"
	GTE          Operator = "gte"
	LT           Operator = "lt"
	LTE          Operator = "lte"
	CrossesAbove Operator = "crosses_above"
	CrossesBelow Operator = "crosses_below"
)

func (o Operator) Valid() bool {
	switch o {
	case GT, GTE, LT, LTE, CrossesAbove, CrossesBelow:
		return true
	}
	return false
}
