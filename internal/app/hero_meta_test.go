package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/doubanmeta"
)

func TestHeroRatingAndFactsFromDetail(t *testing.T) {
	item := doubanmeta.Subject{ID: "1", Title: "嫁金钗", Year: "2026", Note: "2026 / 中国大陆"}
	detail := &doubanmeta.Detail{
		Rating: 6.7, HasRating: true, Year: "2026",
		Genres:    []string{"剧情", "爱情"},
		Countries: []string{"中国大陆"},
		Languages: []string{"汉语普通话"},
	}
	score, ok := heroRating(item, detail)
	if !ok || score != 6.7 {
		t.Fatalf("heroRating = (%v, %v), want (6.7, true)", score, ok)
	}
	facts := heroFacts(item, detail)
	want := []string{"2026", "中国大陆", "剧情 · 爱情", "汉语普通话"}
	if len(facts) != len(want) {
		t.Fatalf("heroFacts = %v, want %v", facts, want)
	}
	for i := range want {
		if facts[i] != want[i] {
			t.Fatalf("heroFacts[%d] = %q, want %q", i, facts[i], want[i])
		}
	}
	// Without a detail the collection summary is still used.
	if facts := heroFacts(item, nil); len(facts) != 1 || facts[0] != "2026 / 中国大陆" {
		t.Fatalf("fallback heroFacts = %v", facts)
	}
}

func TestHomeHeroShowsRatingFactsAndSynopsis(t *testing.T) {
	a := demoApp(t)
	a.heroItems.Set([]doubanmeta.Subject{{
		ID: "1", Title: "嫁金钗", Year: "2026", Note: "2026 / 中国大陆",
	}})
	a.heroDetails.Set(map[string]*doubanmeta.Detail{
		"1": {
			Rating: 6.7, HasRating: true, Year: "2026",
			Overview:  "阿丑原是街上倒夜香的低贱少女，意外成为国公府世子的冲喜新娘。",
			Genres:    []string{"剧情", "爱情", "古装"},
			Countries: []string{"中国大陆"},
			Languages: []string{"汉语普通话"},
		},
	})
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	for _, want := range []string{
		"评分", "6.7", "2026", "中国大陆", "剧情 · 爱情 · 古装", "汉语普通话",
		"阿丑原是街上倒夜香的低贱少女，意外成为国公府世子的冲喜新娘。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("home hero missing %q: %v", want, tt.Texts())
		}
	}
}
