package rule

type OperandValues interface {
	Price() (float64, bool)
	Indicator(spec Indicator) (float64, bool)
	Field(path string) (float64, bool)
}

type ComparisonValues struct {
	Left, Right float64
	Available   bool
}
type NodeValues map[string]ComparisonValues

type Evaluation struct {
	Matched bool
	Next    NodeValues
}

type Evaluator struct{}

// Evaluate always visits every child of all/any. This deliberately avoids
// stale previous operand values hidden behind boolean short-circuiting.
func (Evaluator) Evaluate(condition Condition, values OperandValues, previous NodeValues) Evaluation {
	next := make(NodeValues)
	matched := evaluateCondition(condition, values, previous, next)
	return Evaluation{Matched: matched, Next: next}
}

func evaluateCondition(condition Condition, values OperandValues, previous, next NodeValues) bool {
	switch node := condition.(type) {
	case All:
		matched := true
		for _, child := range node.Items {
			if !evaluateCondition(child, values, previous, next) {
				matched = false
			}
		}
		return matched
	case Any:
		matched := false
		for _, child := range node.Items {
			if evaluateCondition(child, values, previous, next) {
				matched = true
			}
		}
		return matched
	case Comparison:
		left, leftOK := resolveOperand(node.Left, values)
		right, rightOK := resolveOperand(node.Right, values)
		if !leftOK || !rightOK {
			next[node.NodeID] = ComparisonValues{}
			return false
		}
		next[node.NodeID] = ComparisonValues{Left: left, Right: right, Available: true}
		switch node.Op {
		case GT:
			return left > right
		case GTE:
			return left >= right
		case LT:
			return left < right
		case LTE:
			return left <= right
		case CrossesAbove:
			prior, ok := previous[node.NodeID]
			return ok && prior.Available && prior.Left <= prior.Right && left > right
		case CrossesBelow:
			prior, ok := previous[node.NodeID]
			return ok && prior.Available && prior.Left >= prior.Right && left < right
		}
	}
	return false
}

func resolveOperand(operand Operand, values OperandValues) (float64, bool) {
	switch value := operand.(type) {
	case Value:
		return value.Number, true
	case Price:
		return values.Price()
	case Indicator:
		return values.Indicator(value)
	case Field:
		return values.Field(value.Path)
	}
	return 0, false
}

func Fires(previousMatched, matched bool) bool { return !previousMatched && matched }
