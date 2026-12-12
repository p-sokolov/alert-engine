package rule

import (
	"sync"
	"testing"
)

func TestIndexUpsertAndRemove(t *testing.T) {
	i := NewIndex()
	r := Rule{ID: "r1", Symbols: []string{"A", "B"}}
	i.Upsert(r)
	if len(i.RulesFor("A")) != 1 || len(i.RulesFor("B")) != 1 {
		t.Fatal("rule was not indexed")
	}
	i.Remove(r)
	if len(i.RulesFor("A")) != 0 || len(i.RulesFor("B")) != 0 {
		t.Fatal("rule was not removed")
	}
}

func TestIndexConcurrentLookup(t *testing.T) {
	i := NewIndex()
	for n := 0; n < 100; n++ {
		i.Upsert(Rule{ID: string(rune(n)), Symbols: []string{"EUR/USD"}})
	}
	var wg sync.WaitGroup
	for n := 0; n < 1000; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if len(i.RulesFor("EUR/USD")) != 100 {
				t.Error("unexpected candidate count")
			}
		}()
	}
	wg.Wait()
}

func BenchmarkIndexRulesFor(b *testing.B) {
	i := NewIndex()
	for n := 0; n < 10000; n++ {
		i.Upsert(Rule{ID: string(rune(n)), Symbols: []string{"EUR/USD"}})
	}
	b.ResetTimer()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			_ = i.RulesFor("EUR/USD")
		}
	})
}
