package rule

import "sync"

// Index contains immutable slices after every mutation. It is an in-process
// candidate index; PostgreSQL remains the source of truth.
type Index struct {
	mu       sync.RWMutex
	bySymbol map[string]map[string]Rule
}

func NewIndex() *Index { return &Index{bySymbol: make(map[string]map[string]Rule)} }

func (i *Index) Upsert(rule Rule) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, symbol := range rule.Symbols {
		if i.bySymbol[symbol] == nil {
			i.bySymbol[symbol] = make(map[string]Rule)
		}
		i.bySymbol[symbol][rule.ID] = rule
	}
}

func (i *Index) Remove(rule Rule) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, symbol := range rule.Symbols {
		delete(i.bySymbol[symbol], rule.ID)
		if len(i.bySymbol[symbol]) == 0 {
			delete(i.bySymbol, symbol)
		}
	}
}

func (i *Index) RulesFor(symbol string) []Rule {
	i.mu.RLock()
	defer i.mu.RUnlock()
	items := make([]Rule, 0, len(i.bySymbol[symbol]))
	for _, item := range i.bySymbol[symbol] {
		items = append(items, item)
	}
	return items
}

func (i *Index) Symbols() []string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	out := make([]string, 0, len(i.bySymbol))
	for symbol := range i.bySymbol {
		if len(symbol) >= 5 && symbol[:5] == "EVAL:" {
			continue
		}
		out = append(out, symbol)
	}
	return out
}
