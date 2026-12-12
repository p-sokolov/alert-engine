package rule

import "testing"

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
