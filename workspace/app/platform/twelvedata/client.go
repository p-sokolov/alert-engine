package twelvedata

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/twelve-data/alert-engine/app/rule"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Client struct {
	BaseURL, APIKey string
	HTTPClient      *http.Client
	mu              sync.Mutex
	window          time.Time
	credits         int
	cache           map[string]cachedBody
	inflight        map[string]*pending
}
type pending struct {
	done chan struct{}
	body []byte
	err  error
}
type cachedBody struct {
	body    []byte
	expires time.Time
}

func New(base, key string) *Client {
	if base == "" {
		base = "https://api.twelvedata.com"
	}
	return &Client{BaseURL: strings.TrimRight(base, "/"), APIKey: key, HTTPClient: &http.Client{Timeout: 20 * time.Second}, cache: map[string]cachedBody{}, inflight: map[string]*pending{}}
}

type response struct {
	Status  string           `json:"status"`
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Values  []map[string]any `json:"values"`
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out *response) error {
	body, err := c.fetch(ctx, path, q)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("twelve data: invalid response: %w", err)
	}
	if out.Status == "error" || out.Code != 0 {
		return fmt.Errorf("twelve data: %s", out.Message)
	}
	return nil
}

func (c *Client) getJSON(ctx context.Context, path string, q url.Values) (map[string]any, error) {
	bodyBytes, err := c.fetch(ctx, path, q)
	if err != nil {
		return nil, err
	}
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		return nil, fmt.Errorf("twelve data: invalid response: %w", err)
	}
	if body["status"] == "error" {
		return nil, fmt.Errorf("twelve data: %v", body["message"])
	}
	return body, nil
}

func (c *Client) fetch(ctx context.Context, path string, q url.Values) ([]byte, error) {
	key := path + "?" + q.Encode()
	c.mu.Lock()
	if cached, ok := c.cache[key]; ok && time.Now().Before(cached.expires) {
		c.mu.Unlock()
		return cached.body, nil
	}
	delete(c.cache, key)
	if p, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-p.done:
			return p.body, p.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	p := &pending{done: make(chan struct{})}
	c.inflight[key] = p
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.inflight, key); close(p.done); c.mu.Unlock() }()
	for {
		if err := c.reserve(ctx); err != nil {
			p.err = err
			return nil, err
		}
		params := url.Values{}
		for k, v := range q {
			params[k] = append([]string(nil), v...)
		}
		params.Set("apikey", c.APIKey)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+params.Encode(), nil)
		if err != nil {
			p.err = err
			return nil, err
		}
		res, err := c.HTTPClient.Do(req)
		if err != nil {
			p.err = err
			return nil, err
		}
		body, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			p.err = readErr
			return nil, readErr
		}
		if res.StatusCode == http.StatusTooManyRequests {
			if err := waitWindow(ctx); err != nil {
				p.err = err
				return nil, err
			}
			continue
		}
		if res.StatusCode >= 300 {
			p.err = fmt.Errorf("twelve data: HTTP %s", res.Status)
			return nil, p.err
		}
		c.mu.Lock()
		c.cache[key] = cachedBody{body: body, expires: time.Now().Add(time.Minute)}
		c.mu.Unlock()
		p.body = body
		return body, nil
	}
}
func (c *Client) reserve(ctx context.Context) error {
	for {
		c.mu.Lock()
		now := time.Now()
		if c.window.IsZero() || now.Sub(c.window) >= time.Minute {
			c.window = now.Truncate(time.Minute)
			c.credits = 0
		}
		if c.credits < 610 {
			c.credits++
			c.mu.Unlock()
			return nil
		}
		wait := time.Until(c.window.Add(time.Minute))
		c.mu.Unlock()
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
func waitWindow(ctx context.Context) error {
	now := time.Now()
	wait := time.Until(now.Truncate(time.Minute).Add(time.Minute))
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (c *Client) Daily(ctx context.Context, symbol string, days int, specs []rule.Indicator, fields []string) ([]rule.DailyPoint, error) {
	q := url.Values{"symbol": {symbol}, "interval": {"1day"}, "outputsize": {strconv.Itoa(days + 100)}}
	var candles response
	if err := c.get(ctx, "/time_series", q, &candles); err != nil {
		return nil, err
	}
	by := map[string]*rule.DailyPoint{}
	for _, v := range candles.Values {
		d := fmt.Sprint(v["datetime"])
		if len(d) >= 10 {
			d = d[:10]
		}
		close, ok := number(v["close"])
		if !ok {
			continue
		}
		by[d] = &rule.DailyPoint{Date: d, Price: close, Indicators: map[string]float64{}, Fields: map[string]float64{}}
	}
	for _, spec := range specs {
		iq := url.Values{"symbol": {symbol}, "interval": {spec.Interval}, "outputsize": {strconv.Itoa(days + 100)}, "time_period": {strconv.Itoa(spec.TimePeriod)}}
		for k, v := range spec.Parameters {
			iq.Set(k, fmt.Sprint(v))
		}
		var ind response
		if err := c.get(ctx, "/"+spec.Name, iq, &ind); err != nil {
			return nil, err
		}
		for _, v := range ind.Values {
			d := fmt.Sprint(v["datetime"])
			if len(d) >= 10 {
				d = d[:10]
			}
			// Twelve Data names the single output line after the indicator
			// (for example "rsi" or "sma"). Multi-line indicators carry an
			// explicit output selected by the rule parser.
			output := spec.Output
			if output == "" {
				output = spec.Name
			}
			n, ok := number(v[output])
			if ok && by[d] != nil {
				by[d].Indicators[indicatorKey(spec)] = n
			}
		}
	}
	fieldEndpoints := map[string][]string{}
	for _, path := range fields {
		parts := strings.Split(path, ".")
		if len(parts) > 1 {
			fieldEndpoints[parts[0]] = append(fieldEndpoints[parts[0]], path)
		}
	}
	for endpoint, paths := range fieldEndpoints {
		body, err := c.getJSON(ctx, "/"+endpoint, url.Values{"symbol": {symbol}})
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			if v, ok := fieldValue(body, strings.Split(path, ".")[1:]); ok {
				if n, ok := number(v); ok {
					for _, point := range by {
						point.Fields[path] = n
					}
				}
			}
		}
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sortStrings(keys)
	out := make([]rule.DailyPoint, 0, len(keys))
	cutoff := time.Now().UTC().Format("2006-01-02")
	for _, k := range keys {
		if k < cutoff {
			out = append(out, *by[k])
		}
	}
	if len(out) > days {
		out = out[len(out)-days:]
	}
	return out, nil
}

func fieldValue(v any, parts []string) (any, bool) {
	if v == nil {
		return nil, false
	}
	for _, part := range parts {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			v, ok = x[part]
			if !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		case nil:
			return nil, false
		default:
			return nil, false
		}
	}
	if v == nil {
		return nil, false
	}
	return v, true
}
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		n, e := x.Float64()
		return n, e == nil
	case string:
		n, e := strconv.ParseFloat(x, 64)
		return n, e == nil
	}
	return 0, false
}
func indicatorKey(s rule.Indicator) string {
	return s.Name + "|" + s.Interval + "|" + s.Output + "|" + strconv.Itoa(s.TimePeriod) + "|" + fmt.Sprint(s.Parameters)
}
func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
