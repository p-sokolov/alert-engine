package rule

import "testing"

func TestParseCreateInputRejectsUnsupportedInterval(t *testing.T) {
	_, _, err := ParseCreateInput([]byte(`{"name":"bad","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"13min","time_period":14}},"op":"lt","right":{"value":30}}}`))
	if err == nil {
		t.Fatal("expected interval validation error")
	}
}

func TestParseCreateInputBuildsNestedTree(t *testing.T) {
	input, condition, err := ParseCreateInput([]byte(`{"name":"nested","symbols":["AAPL"],"condition":{"any":[{"left":{"price":{}},"op":"gt","right":{"value":1}},{"all":[{"left":{"price":{}},"op":"lt","right":{"value":2}}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if input.Name != "nested" {
		t.Fatalf("unexpected input: %#v", input)
	}
	if _, ok := condition.(Any); !ok {
		t.Fatalf("expected any, got %T", condition)
	}
}

func TestParserRejectsNullOperandsAndMixedContexts(t *testing.T) {
	for _, body := range []string{
		`{"name":"x","symbols":["A"],"condition":{"left":{"value":null},"op":"gt","right":{"value":1}}}`,
		`{"name":"x","symbols":["A"],"condition":{"left":{"price":null},"op":"gt","right":{"value":1}}}`,
		`{"name":"x","symbols":["A"],"condition":{"all":[{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"gt","right":{"value":1}},{"left":{"indicator":{"name":"rsi","interval":"1day","time_period":14}},"op":"gt","right":{"value":1}}]}}`,
	} {
		if _, _, err := ParseCreateInput([]byte(body)); err == nil {
			t.Fatalf("expected validation error for %s", body)
		}
	}
}

func TestIndicatorOutputDefaultsAndParameters(t *testing.T) {
	_, condition, err := ParseCreateInput([]byte(`{"name":"macd","symbols":["AAPL"],"condition":{"left":{"indicator":{"name":"macd","interval":"1day","fast_period":12}},"op":"gt","right":{"value":0}}}`))
	if err != nil {
		t.Fatal(err)
	}
	comparison, ok := condition.(Comparison)
	if !ok {
		t.Fatalf("expected comparison, got %T", condition)
	}
	indicator, ok := comparison.Left.(Indicator)
	if !ok {
		t.Fatalf("expected indicator, got %T", comparison.Left)
	}
	if indicator.Output != "macd" {
		t.Fatalf("default output = %q, want macd", indicator.Output)
	}
	if indicator.Parameters["fast_period"] != float64(12) {
		t.Fatalf("parameters = %#v", indicator.Parameters)
	}

	_, condition, err = ParseCreateInput([]byte(`{"name":"bbands","symbols":["AAPL"],"condition":{"left":{"indicator":{"name":"bbands","interval":"1day"}},"op":"gt","right":{"value":0}}}`))
	if err != nil {
		t.Fatal(err)
	}
	indicator = condition.(Comparison).Left.(Indicator)
	if indicator.Output != "upper_band" {
		t.Fatalf("default output = %q, want upper_band", indicator.Output)
	}
}
