package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
	"moviego/internal/store"
)

func TestSearchAggregatorKeepsResultsFromEachSite(t *testing.T) {
	siteA := moviego.Site{Key: "a", Name: "站点甲"}
	siteB := moviego.Site{Key: "b", Name: "站点乙"}
	agg := newSearchAggregator()
	n := agg.AddSite(siteA, []moviego.VodItem{
		{ID: "1", Name: "流浪地球"},
		{ID: "2", Name: "流浪地球"},
		{ID: "3", Name: "流浪地球 2"},
	}, "流浪地球")
	if n != 2 {
		t.Fatalf("AddSite unique count = %d, want 2", n)
	}
	cards := agg.Cards("流浪地球")
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2", len(cards))
	}
	for _, c := range cards {
		if c.Vod.Name == "流浪地球" && (c.Vod.ID != "1" || c.Vod.SiteKey != "a") {
			t.Fatalf("same-site duplicate not folded: %+v", c)
		}
	}
	if agg.AddSite(siteB, []moviego.VodItem{{ID: "9", Name: "流浪地球"}}, "流浪地球") != 1 {
		t.Fatalf("item from another site not counted")
	}
	cards = agg.Cards("流浪地球")
	if len(cards) != 3 {
		t.Fatalf("cards after second site = %d, want 3 (one per site entry)", len(cards))
	}
	perSite := map[string]int{}
	for _, c := range cards {
		if c.Vod.Name == "流浪地球" {
			perSite[c.Vod.SiteKey]++
		}
	}
	if perSite["a"] != 1 || perSite["b"] != 1 {
		t.Fatalf("site entries = %v, want one from a and one from b", perSite)
	}
	if cards[0].Vod.Name != "流浪地球" {
		t.Fatalf("best title match is not first: %+v", cards[0])
	}
}

func TestSearchAggregatorKeepsCardKeysStable(t *testing.T) {
	siteA := moviego.Site{Key: "a", Name: "站点甲"}
	siteB := moviego.Site{Key: "b", Name: "站点乙"}
	agg := newSearchAggregator()
	agg.AddSite(siteA, []moviego.VodItem{
		{ID: "1", Name: "云初令"},
		{ID: "2", Name: "云初令2"},
	}, "云初令")
	before := map[string]bool{}
	for _, c := range agg.Cards("云初令") {
		if c.Key == "" || before[c.Key] {
			t.Fatalf("card key missing or repeated: %+v", c)
		}
		before[c.Key] = true
	}
	agg.AddSite(siteB, []moviego.VodItem{{ID: "9", Name: "云初令"}}, "云初令")
	for _, c := range agg.Cards("云初令") {
		if c.Vod.SiteKey == "a" && !before[c.Key] {
			t.Fatalf("existing card key changed after another site answered: %+v", c)
		}
	}
}

func TestSearchAggregateKeyNormalizesLabels(t *testing.T) {
	if got, want := moviego.SearchAggregateKey("【HD】流浪地球"), moviego.SearchAggregateKey("流浪地球"); got != want {
		t.Fatalf("key = %q, want %q", got, want)
	}
	if moviego.SearchAggregateKey("  ") != "" {
		t.Fatalf("empty key should be empty")
	}
}

func TestDetailHasNoPosterDialog(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.detail.Set(demoDetail())
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("查看大图"); err == nil {
		t.Fatal("detail hero should no longer be clickable to open a poster dialog")
	}
	if tt.HasText("点击空白处或按 Esc 关闭") {
		t.Fatal("poster dialog should not be reachable from detail")
	}
}

func TestResolveUILanguageDefaultsChinese(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "")
	if got := resolveUILanguage(store.LanguageSystem, ""); got != store.LanguageChinese {
		t.Fatalf("empty locale = %q, want Chinese", got)
	}
	t.Setenv("LANG", "en_US.UTF-8")
	if got := resolveUILanguage(store.LanguageSystem, ""); got != store.LanguageEnglish {
		t.Fatalf("en locale = %q, want English", got)
	}
	t.Setenv("LANG", "zh_CN.UTF-8")
	if got := resolveUILanguage(store.LanguageSystem, "en_US"); got != store.LanguageChinese {
		t.Fatalf("zh env = %q, want Chinese", got)
	}
}

func TestSearchGroupKeyFiltersJunkAndVariants(t *testing.T) {
	site := moviego.Site{Key: "panta", Name: "盘他"}
	agg := newSearchAggregator()
	n := agg.AddSite(site, []moviego.VodItem{
		{ID: "1", Name: "云初令"},
		{ID: "2", Name: "云初令[2026][更09集][4K]"},
		{ID: "3", Name: "云初令(2026)4K高码率"},
		{ID: "4", Name: "云初令 更新至05集 IQ 4K"},
		{ID: "5", Name: "云初令 第01集 剧集更新全"},
		{ID: "6", Name: "云初令 全24集！虚"},
		{ID: "7", Name: "云初令2"},
		{ID: "8", Name: "云初令的搜索有37条"},
		{ID: "9", Name: "云初令的搜索有25条"},
	}, "云初令")
	if n != 2 {
		t.Fatalf("AddSite unique count = %d, want 2 (title + sequel)", n)
	}
	cards := agg.Cards("云初令")
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2: %+v", len(cards), cards)
	}
	for _, c := range cards {
		if c.Vod.Name == "云初令2" {
			continue
		}
		if c.Vod.Name != "云初令" {
			t.Fatalf("variant group not folded/sorted: %+v", c)
		}
	}
	for _, c := range cards {
		if moviego.IsSearchJunkResult(c.Vod.Name) {
			t.Fatalf("junk card survived: %q", c.Vod.Name)
		}
	}
	siteB := moviego.Site{Key: "bibi", Name: "哔哔合集"}
	agg.AddSite(siteB, []moviego.VodItem{{ID: "10", Name: "云初令 全24集"}}, "云初令")
	cards = agg.Cards("云初令")
	if len(cards) != 3 {
		t.Fatalf("cards after second site = %d, want 3", len(cards))
	}
	foundB := false
	for _, c := range cards {
		if c.Vod.SiteKey == "bibi" && c.Vod.Name == "云初令 全24集" {
			foundB = true
		}
	}
	if !foundB {
		t.Fatalf("second site's entry missing: %+v", cards)
	}
}
