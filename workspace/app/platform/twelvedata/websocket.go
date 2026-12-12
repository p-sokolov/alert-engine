package twelvedata

import (
	"context"
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/twelve-data/alert-engine/app/rule"
	"log/slog"
	"sort"
	"sync"
	"time"
)

type Stream struct {
	URL, APIKey string
	Index       *rule.Index
	Events      *rule.EventProcessor
	Logger      *slog.Logger
	mu          sync.Mutex
	symbols     []string
}

func NewStream(url, key string, index *rule.Index, events *rule.EventProcessor, logger *slog.Logger) *Stream {
	return &Stream{URL: url, APIKey: key, Index: index, Events: events, Logger: logger}
}
func (s *Stream) Start(ctx context.Context) { go s.loop(ctx) }
func (s *Stream) loop(ctx context.Context) {
	delay := time.Second
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, s.URL+"?apikey="+s.APIKey, nil)
		if err == nil {
			delay = time.Second
			s.sync(conn)
			err = s.read(ctx, conn)
			_ = conn.Close()
		}
		if err != nil && s.Logger != nil {
			s.Logger.Warn("twelve data websocket disconnected", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if delay < 30*time.Second {
			delay *= 2
		}
	}
}
func (s *Stream) sync(c *websocket.Conn) {
	symbols := s.Index.Symbols()
	sort.Strings(symbols)
	s.mu.Lock()
	same := len(symbols) == len(s.symbols)
	if same {
		for i := range symbols {
			if symbols[i] != s.symbols[i] {
				same = false
				break
			}
		}
	}
	s.symbols = symbols
	s.mu.Unlock()
	if !same && len(symbols) > 0 {
		_ = c.WriteJSON(map[string]any{"action": "subscribe", "params": map[string]string{"symbols": join(symbols)}})
	}
}
func (s *Stream) read(ctx context.Context, c *websocket.Conn) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				s.sync(c)
			}
		}
	}()
	for {
		_, b, err := c.ReadMessage()
		if err != nil {
			return err
		}
		var m struct {
			Event     string      `json:"event"`
			Symbol    string      `json:"symbol"`
			Price     json.Number `json:"price"`
			Timestamp json.Number `json:"timestamp"`
		}
		if json.Unmarshal(b, &m) != nil || m.Event != "price" || m.Symbol == "" {
			continue
		}
		p, e := m.Price.Float64()
		if e != nil {
			continue
		}
		// WebSocket triggered_at is the event receipt time. The provider
		// timestamp is informational and must not become alert.triggered_at.
		if err = s.Events.Process(ctx, []rule.Tick{{Symbol: m.Symbol, Price: p, Timestamp: time.Now().UTC()}}); err != nil && s.Logger != nil {
			s.Logger.Warn("tick processing failed", "error", err)
		}
	}
}
func join(a []string) string {
	out := ""
	for i, v := range a {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}
