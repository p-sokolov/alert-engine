package twelvedata

import (
	"context"
	"github.com/twelve-data/alert-engine/app/rule"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func TestDailyReadsIndexedFundamentalField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/time_series" {
			_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","close":"100"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"earnings":[{"surprise_prc":"3.5","eps_actual":"2.1","eps_estimate":"2.0"}]}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "secret")
	points, err := c.Daily(context.Background(), "AAPL", 30, nil, []string{"earnings.earnings.0.surprise_prc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 1 || points[0].Fields["earnings.earnings.0.surprise_prc"] != 3.5 {
		t.Fatalf("unexpected fields: %#v", points)
	}
}

func TestDailyMissingOrNullFundamentalPathRemainsUnavailable(t *testing.T) {
	for _, body := range []string{
		`{"earnings":null}`,
		`{"earnings":{"earnings":[]}}`,
		`{"earnings":{"earnings":[{"surprise_prc":null}]}}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/time_series" {
				_, _ = w.Write([]byte(`{"values":[{"datetime":"2026-12-11","close":"100"}]}`))
				return
			}
			_, _ = w.Write([]byte(body))
		}))
		c := New(srv.URL, "secret")
		points, err := c.Daily(context.Background(), "SPY", 30, nil, []string{"earnings.earnings.0.surprise_prc"})
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(points) != 1 {
			t.Fatalf("points=%d, want 1", len(points))
		}
		if _, ok := points[0].Fields["earnings.earnings.0.surprise_prc"]; ok {
			t.Fatalf("missing/null field became available: %#v", points[0].Fields)
		}
	}
}

func TestClientCachesIdenticalRequests(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; _, _ = w.Write([]byte(`{"values":[]}`)) }))
	defer srv.Close()
	c := New(srv.URL, "secret")
	var a, b response
	if err := c.get(context.Background(), "/time_series", nil, &a); err != nil {
		t.Fatal(err)
	}
	if err := c.get(context.Background(), "/time_series", nil, &b); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("identical requests=%d, want 1", calls)
	}
}

func TestClientDeduplicatesConcurrentRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		_, _ = w.Write([]byte(`{"values":[]}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "secret")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out response
			if err := c.get(context.Background(), "/time_series", nil, &out); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("requests=%d, want 1", calls.Load())
	}
}

func TestClient429HonorsContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "rate limit", http.StatusTooManyRequests) }))
	defer srv.Close()
	c := New(srv.URL, "secret")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var out response
	if err := c.get(ctx, "/time_series", nil, &out); err == nil {
		t.Fatal("expected cancellation after 429")
	}
}

func TestClientCreditLimitBlocksAfter610(t *testing.T) {
	c := New("http://unused", "secret")
	ctx := context.Background()
	for i := 0; i < 610; i++ {
		if err := c.reserve(ctx); err != nil {
			t.Fatal(err)
		}
	}
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := c.reserve(short); err == nil {
		t.Fatal("expected the 611th credit to wait")
	}
}
