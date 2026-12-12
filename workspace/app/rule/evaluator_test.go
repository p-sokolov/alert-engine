package rule

import "testing"

type testValues struct {
	price      float64
	indicators map[string]float64
	fields     map[string]float64
}

func (v testValues) Price() (float64, bool) { return v.price, true }
func (v testValues) Indicator(spec Indicator) (float64, bool) {
	value, ok := v.indicators[spec.Name]
	return value, ok
}
func (v testValues) Field(path string) (float64, bool) { value, ok := v.fields[path]; return value, ok }

func TestFirstEvaluationCanFireNonCrossingRule(t *testing.T) {
	condition := Comparison{NodeID: "root", Left: Price{}, Op: GT, Right: Value{Number: 100}}
	evaluation := (Evaluator{}).Evaluate(condition, testValues{price: 101}, nil)
	if !evaluation.Matched {
		t.Fatal("first true comparison must match")
	}
	if !Fires(false, evaluation.Matched) {
		t.Fatal("first false-to-true transition must fire")
	}
}

func TestCrossingNeedsPreviousValueAndAcceptsEqualTimestampSequence(t *testing.T) {
	condition := Comparison{NodeID: "root", Left: Price{}, Op: CrossesAbove, Right: Value{Number: 10}}
	evaluator := Evaluator{}
	first := evaluator.Evaluate(condition, testValues{price: 10}, nil)
	if first.Matched {
		t.Fatal("first value is not a crossing")
	}
	// These represent two valid ticks with the same timestamp; sequence, not
	// timestamp uniqueness, determines the previous value used by a crossing.
	second := evaluator.Evaluate(condition, testValues{price: 11}, first.Next)
	if !second.Matched {
		t.Fatal("equal-timestamp next tick must still cross")
	}
}

func TestAllEvaluatesLaterCrossingAfterEarlierFalse(t *testing.T) {
	condition := All{Items: []Condition{
		Comparison{NodeID: "root.all.0", Left: Price{}, Op: LT, Right: Value{Number: 0}},
		Comparison{NodeID: "root.all.1", Left: Price{}, Op: CrossesAbove, Right: Value{Number: 10}},
	}}
	evaluator := Evaluator{}
	first := evaluator.Evaluate(condition, testValues{price: 10}, nil)
	if _, ok := first.Next["root.all.1"]; !ok {
		t.Fatal("all must update later child despite false first child")
	}
	second := evaluator.Evaluate(condition, testValues{price: 11}, first.Next)
	if second.Matched {
		t.Fatal("first false child still makes all false")
	}
	if got := second.Next["root.all.1"]; got.Left != 11 || !got.Available {
		t.Fatalf("crossing child state was stale: %#v", got)
	}
}

func TestNestedAnyAndAll(t *testing.T) {
	condition := All{Items: []Condition{
		Any{Items: []Condition{
			Comparison{NodeID: "root.all.0.any.0", Left: Price{}, Op: GT, Right: Value{Number: 100}},
			Comparison{NodeID: "root.all.0.any.1", Left: Price{}, Op: LT, Right: Value{Number: 0}},
		}},
		Comparison{NodeID: "root.all.1", Left: Price{}, Op: LT, Right: Value{Number: 200}},
	}}
	if !(Evaluator{}).Evaluate(condition, testValues{price: 150}, nil).Matched {
		t.Fatal("nested all/any should match")
	}
}

func TestAnyEvaluatesLaterCrossingAfterEarlierTrue(t *testing.T) {
	condition := Any{Items: []Condition{
		Comparison{NodeID: "root.any.0", Left: Price{}, Op: GT, Right: Value{Number: 0}},
		Comparison{NodeID: "root.any.1", Left: Price{}, Op: CrossesAbove, Right: Value{Number: 10}},
	}}
	e := Evaluator{}
	first := e.Evaluate(condition, testValues{price: 10}, nil)
	second := e.Evaluate(condition, testValues{price: 11}, first.Next)
	if _, ok := second.Next["root.any.1"]; !ok {
		t.Fatal("any must evaluate later branch")
	}
	if !second.Matched {
		t.Fatal("first branch remains true")
	}
}
