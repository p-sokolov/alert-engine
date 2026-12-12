package rule

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

var supportedIntervals = map[string]struct{}{
	"1min": {}, "5min": {}, "1h": {}, "1day": {},
}

type CreateInput struct {
	Name      string          `json:"name"`
	Symbols   []string        `json:"symbols"`
	Condition json.RawMessage `json:"condition"`
}

func ParseCreateInput(body []byte) (CreateInput, Condition, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var input CreateInput
	if err := decoder.Decode(&input); err != nil {
		return CreateInput{}, nil, invalid("invalid JSON: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return CreateInput{}, nil, invalid("invalid JSON: unexpected trailing value")
	} else if err != io.EOF {
		return CreateInput{}, nil, invalid("invalid JSON: %v", err)
	}
	if strings.TrimSpace(input.Name) == "" {
		return CreateInput{}, nil, invalid("name is required")
	}
	if len(input.Symbols) == 0 {
		return CreateInput{}, nil, invalid("symbols must not be empty")
	}
	seen := make(map[string]struct{}, len(input.Symbols))
	for i, symbol := range input.Symbols {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			return CreateInput{}, nil, invalid("symbols[%d] must not be empty", i)
		}
		if _, ok := seen[symbol]; ok {
			return CreateInput{}, nil, invalid("symbols[%d] duplicates %q", i, symbol)
		}
		seen[symbol] = struct{}{}
		input.Symbols[i] = symbol
	}
	if len(input.Condition) == 0 {
		return CreateInput{}, nil, invalid("condition is required")
	}
	condition, err := parseCondition(input.Condition, "root")
	if err != nil {
		return CreateInput{}, nil, err
	}
	if err := validateContext(condition); err != nil {
		return CreateInput{}, nil, err
	}
	return input, condition, nil
}

func validateContext(condition Condition) error {
	var stream, daily, field bool
	var walk func(Condition)
	walk = func(node Condition) {
		switch n := node.(type) {
		case All:
			for _, c := range n.Items {
				walk(c)
			}
		case Any:
			for _, c := range n.Items {
				walk(c)
			}
		case Comparison:
			for _, op := range []Operand{n.Left, n.Right} {
				switch v := op.(type) {
				case Indicator:
					if v.Interval == "1day" {
						daily = true
					} else {
						stream = true
					}
				case Field:
					field = true
				}
			}
		}
	}
	walk(condition)
	if field && stream {
		return invalid("rule cannot mix field or daily data with stream indicators")
	}
	if daily && stream {
		return invalid("rule cannot mix 1day indicators with stream indicators")
	}
	return nil
}

func parseCondition(raw json.RawMessage, path string) (Condition, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, invalid("%s must be an object", path)
	}
	if len(object) == 0 {
		return nil, invalid("%s must not be empty", path)
	}
	if rawItems, ok := object["all"]; ok {
		if len(object) != 1 {
			return nil, invalid("%s: all cannot be combined with other keys", path)
		}
		return parseGroup(rawItems, path+".all", true)
	}
	if rawItems, ok := object["any"]; ok {
		if len(object) != 1 {
			return nil, invalid("%s: any cannot be combined with other keys", path)
		}
		return parseGroup(rawItems, path+".any", false)
	}
	if len(object) != 3 {
		return nil, invalid("%s must be all, any, or a comparison", path)
	}
	leftRaw, leftOK := object["left"]
	opRaw, opOK := object["op"]
	rightRaw, rightOK := object["right"]
	if !leftOK || !opOK || !rightOK {
		return nil, invalid("%s comparison requires left, op, and right", path)
	}
	var op Operator
	if err := json.Unmarshal(opRaw, &op); err != nil || !op.Valid() {
		return nil, invalid("%s.op is unsupported", path)
	}
	left, err := parseOperand(leftRaw, path+".left")
	if err != nil {
		return nil, err
	}
	right, err := parseOperand(rightRaw, path+".right")
	if err != nil {
		return nil, err
	}
	return Comparison{NodeID: path, Left: left, Op: op, Right: right}, nil
}

func parseGroup(raw json.RawMessage, path string, all bool) (Condition, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return nil, invalid("%s must be a non-empty array", path)
	}
	parsed := make([]Condition, 0, len(items))
	for i, item := range items {
		condition, err := parseCondition(item, fmt.Sprintf("%s.%d", path, i))
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, condition)
	}
	if all {
		return All{Items: parsed}, nil
	}
	return Any{Items: parsed}, nil
}

func parseOperand(raw json.RawMessage, path string) (Operand, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || len(object) != 1 {
		return nil, invalid("%s must contain exactly one known operand", path)
	}
	if valueRaw, ok := object["value"]; ok {
		var value float64
		if string(valueRaw) == "null" {
			return nil, invalid("%s.value must not be null", path)
		}
		if err := json.Unmarshal(valueRaw, &value); err != nil {
			return nil, invalid("%s.value must be a number", path)
		}
		return Value{Number: value}, nil
	}
	if priceRaw, ok := object["price"]; ok {
		var details map[string]json.RawMessage
		if string(priceRaw) == "null" {
			return nil, invalid("%s.price must not be null", path)
		}
		if err := json.Unmarshal(priceRaw, &details); err != nil || details == nil || len(details) != 0 {
			return nil, invalid("%s.price must be an empty object", path)
		}
		return Price{}, nil
	}
	if indicatorRaw, ok := object["indicator"]; ok {
		var rawSpec map[string]json.RawMessage
		if err := json.Unmarshal(indicatorRaw, &rawSpec); err != nil || rawSpec == nil {
			return nil, invalid("%s.indicator is invalid", path)
		}
		var spec Indicator
		if err := json.Unmarshal(indicatorRaw, &spec); err != nil {
			return nil, invalid("%s.indicator is invalid", path)
		}
		if spec.Name == "" {
			return nil, invalid("%s.indicator.name is required", path)
		}
		if raw, ok := rawSpec["time_period"]; ok {
			if string(raw) == "null" || json.Unmarshal(raw, &spec.TimePeriod) != nil || spec.TimePeriod <= 0 {
				return nil, invalid("%s.indicator.time_period must be positive", path)
			}
		}
		if spec.Name != "macd" && spec.Name != "bbands" && spec.TimePeriod <= 0 {
			return nil, invalid("%s.indicator.time_period must be positive", path)
		}
		if _, ok := supportedIntervals[spec.Interval]; !ok {
			return nil, invalid("%s.indicator.interval %q is unsupported", path, spec.Interval)
		}
		if spec.Name == "macd" && spec.Output == "" {
			spec.Output = "macd"
		}
		if spec.Name == "bbands" && spec.Output == "" {
			spec.Output = "upper_band"
		}
		allowed := map[string]map[string]bool{"macd": {"macd": true, "macd_signal": true, "macd_hist": true}, "bbands": {"upper_band": true, "middle_band": true, "lower_band": true}}
		if outputs := allowed[spec.Name]; len(outputs) > 0 && !outputs[spec.Output] {
			return nil, invalid("%s.indicator.output %q is unsupported for %s", path, spec.Output, spec.Name)
		}
		params := make(map[string]any)
		for key, raw := range rawSpec {
			if key != "name" && key != "interval" && key != "output" && key != "time_period" {
				var value any
				if json.Unmarshal(raw, &value) == nil {
					params[key] = value
				}
			}
		}
		spec.Parameters = params
		return spec, nil
	}
	if fieldRaw, ok := object["field"]; ok {
		var field string
		if err := json.Unmarshal(fieldRaw, &field); err != nil || strings.TrimSpace(field) == "" {
			return nil, invalid("%s.field must be a non-empty path", path)
		}
		return Field{Path: field}, nil
	}
	return nil, invalid("%s contains an unknown operand", path)
}
