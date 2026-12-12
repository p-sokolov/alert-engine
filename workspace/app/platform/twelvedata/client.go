package twelvedata

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/twelve-data/alert-engine/app/rule"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	BaseURL, APIKey string
	HTTPClient      *http.Client
}

func New(base, key string) *Client {
	if base == "" {
		base = "https://api.twelvedata.com"
	}
	return &Client{BaseURL: strings.TrimRight(base, "/"), APIKey: key, HTTPClient: &http.Client{Timeout: 20 * time.Second}}
}

type response struct {
	Status  string           `json:"status"`
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Values  []map[string]any `json:"values"`
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out *response) error {
	q.Set("apikey", c.APIKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if err = json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("twelve data: invalid response: %w", err)
	}
	if res.StatusCode >= 300 || out.Status == "error" || out.Code != 0 {
		return fmt.Errorf("twelve data: %s", out.Message)
	}
	return nil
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
