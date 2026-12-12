package twelvedata

import (
	"context"
	"github.com/twelve-data/alert-engine/app/rule"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDailyUsesCandlesAndIndicatorOutput(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/time_series" {
			_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","close":"10"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","macd_signal":"2"}]}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "secret")
	points, err := c.Daily(context.Background(), "AAPL", 30, []rule.Indicator{{Name: "macd", Interval: "1day", Output: "macd_signal"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 1 || points[0].Price != 10 {
		t.Fatalf("unexpected points: %#v", points)
	}
	if calls != 2 {
		t.Fatalf("calls=%d, want 2", calls)
	}
}

func TestDailyReadsSingleLineRSIAndSMAOutputs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/time_series":
			_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","close":"100"}]}`))
		case "/rsi":
			_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","rsi":"28.5"}]}`))
		case "/sma":
			_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","sma":"101.25"}]}`))
		default:
			t.Fatalf("unexpected endpoint %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "secret")
	specs := []rule.Indicator{{Name: "rsi", Interval: "1day", TimePeriod: 14}, {Name: "sma", Interval: "1day", TimePeriod: 20}}
	points, err := c.Daily(context.Background(), "AAPL", 30, specs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 1 {
		t.Fatalf("points=%d, want 1", len(points))
	}
	if got, ok := points[0].Indicators[indicatorKey(specs[0])]; !ok || got != 28.5 {
		t.Fatalf("rsi=%v, present=%v", got, ok)
	}
	if got, ok := points[0].Indicators[indicatorKey(specs[1])]; !ok || got != 101.25 {
		t.Fatalf("sma=%v, present=%v", got, ok)
	}
}
