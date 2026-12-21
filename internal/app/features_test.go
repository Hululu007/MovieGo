package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

func TestHomeContinueWatchingAndLivePage(t *testing.T) {
	a := demoApp(t)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("继续观看") {
		t.Fatalf("home missing continue watching: %v", tt.Texts())
	}
	if !tt.HasText("直播") {
		t.Fatalf("sidebar missing live entry: %v", tt.Texts())
	}
	if err := tt.Click("直播"); err != nil {
		t.Fatalf("click 直播: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeLive {
		t.Fatalf("route = %q, want live", a.route.Peek())
	}
	if !tt.HasText("还没有直播频道") {
		t.Fatalf("live empty state missing: %v", tt.Texts())
	}

	// Large live lists render in pages instead of building every card at once.
	channels := make([]moviego.LiveChannel, 0, 130)
	for i := 0; i < 130; i++ {
		channels = append(channels, moviego.LiveChannel{
			Name: fmt.Sprintf("频道 %03d", i), Group: "测试", URL: "https://example.com/live.m3u8",
		})
	}
	a.liveLimit.Set(livePageSize)
	a.liveState.Set(&liveViewState{Channels: channels})
	tt.Frame()
	if !tt.HasText("加载更多频道（已显示 120 / 130）") {
		t.Fatalf("live load more missing: %v", tt.Texts())
	}
	for i := 0; i < 30; i++ {
		if _, ok := tt.Find("加载更多频道（已显示 120 / 130）"); ok {
			tt.Scroll(ui.Point{X: 750, Y: 500}, 0, 600)
		}
	}
	if err := tt.Click("加载更多频道（已显示 120 / 130）"); err != nil {
		t.Fatalf("click load more: %v", err)
	}
	tt.Frame()
	if a.liveLimit.Peek() != livePageSize*2 {
		t.Fatalf("live limit = %d, want %d", a.liveLimit.Peek(), livePageSize*2)
	}
	if tt.HasText("加载更多频道（已显示 120 / 130）") {
		t.Fatal("live load more should disappear after all channels are shown")
	}

	// Category filters render for the active category without a toggle button.
	a.navigate(routeCatalog)
	a.activeCat.Set("1")
	a.activeCatName.Set("电影")
	a.filters.Set([]moviego.Filter{{
		Key: "area", Name: "地区",
		Values: []moviego.FilterValue{{Name: "大陆", Value: "大陆"}, {Name: "美国", Value: "美国"}},
	}})
	tt.Frame()
	if !tt.HasText("地区") || !tt.HasText("大陆") {
		t.Fatalf("category filter bar missing: %v", tt.Texts())
	}
}

func TestSearchPageFiltersAndMotion(t *testing.T) {
	a := demoApp(t)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	a.route.Set(routeSearch)
	a.query.Set("星海")
	a.searchState.Set("done")
	a.searchSummary.Set("聚合搜索 · 已返回 14 条")
	tt.Frame()

	items := demoItems()
	cards := make([]card, 0, len(items))
	for i, v := range items {
		if i%2 == 1 {
			v.SiteKey, v.SiteName = "demo2", "极光影视"
		}
		cards = append(cards, card{Key: fmt.Sprintf("s%d", i+1), Vod: v})
	}
	a.searchCards.Set(cards[:6])
	tt.Frame()
	if !tt.HasText("站点筛选") || !tt.HasText("极光影视") {
		t.Fatalf("search sidebar missing: %v", tt.Texts())
	}

	// Hovering a result runs a transition that settles.
	if err := tt.Hover("星海彼岸"); err != nil {
		t.Fatalf("hover result: %v", err)
	}
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("hovering a result did not animate")
	}
	tt.Advance(time.Second)
	if tt.Animating() {
		t.Fatal("hover transition did not settle")
	}

	// Streaming more results animates the new cards in.
	a.searchCards.Set(cards)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("streamed results did not animate in")
	}
	tt.Advance(2 * time.Second)
	if tt.Animating() {
		t.Fatal("enter transition did not settle")
	}
	if !tt.HasText("最后的信号") {
		t.Fatalf("streamed card missing: %v", tt.Texts())
	}

	// Picking a site keeps only that site's entries.
	if err := tt.Click("极光影视"); err != nil {
		t.Fatalf("click site filter: %v", err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if a.searchFilter.Peek() != "demo2" {
		t.Fatalf("filter = %q, want demo2", a.searchFilter.Peek())
	}
	if tt.HasText("星海彼岸") || !tt.HasText("长夜将明") {
		t.Fatalf("filtered results wrong: %v", tt.Texts())
	}
}

func TestScoreVisibleHidesZero(t *testing.T) {
	for _, s := range []string{"", " ", "0", "0.0", "0分", "豆瓣 0.0"} {
		if scoreVisible(s) {
			t.Fatalf("zero score %q should be hidden", s)
		}
	}
	for _, s := range []string{"7.5", "豆瓣 7.7", "8.0分"} {
		if !scoreVisible(s) {
			t.Fatalf("score %q should be shown", s)
		}
	}
}

func TestRemarksVisibleHidesZeroRating(t *testing.T) {
	for _, s := range []string{"", " ", "0", "0.0", "0分"} {
		if remarksVisible(s) {
			t.Fatalf("zero rating remarks %q should be hidden", s)
		}
	}
	for _, s := range []string{"HD", "更新至 18 集", "全 24 集", "8.4", "9.0分"} {
		if !remarksVisible(s) {
			t.Fatalf("remarks %q should be shown", s)
		}
	}
}
