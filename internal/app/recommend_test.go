package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"moviego/internal/tmdb"
)

func TestRecommendationsUseFlipCardsWithSynopsis(t *testing.T) {
	a := demoApp(t)
	a.svc.SetConfig(nil, "")
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.Recs = []tmdb.Recommendation{{
		Title:       "九重紫",
		Year:        "2024",
		Overview:    "一段相似推荐简介。",
		VoteAverage: 7.9,
	}}
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("相似推荐"); err != nil {
		t.Fatalf("click 相似推荐: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !tt.HasText("九重紫") {
		t.Fatalf("recommendation card missing: %v", tt.Texts())
	}

	if err := tt.Hover("九重紫"); err != nil {
		t.Fatalf("hover recommendation: %v", err)
	}
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("hovering a recommendation card did not animate")
	}
	tt.Advance(time.Second)
	if !tt.HasText("一段相似推荐简介。") {
		t.Fatalf("flipped card missing synopsis: %v", tt.Texts())
	}
	if !tt.HasText("2024") || !tt.HasText("7.9") {
		t.Fatalf("card meta missing: %v", tt.Texts())
	}

	if err := tt.Click("九重紫"); err != nil {
		t.Fatalf("click recommendation: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeSearch || a.query.Peek() != "九重紫" {
		t.Fatalf("click recommendation = route %q query %q", a.route.Peek(), a.query.Peek())
	}
}
