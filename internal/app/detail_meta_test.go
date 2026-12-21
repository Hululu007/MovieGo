package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/doubanmeta"
	"moviego/internal/moviego"
)

func TestSearchPlaceholderTitle(t *testing.T) {
	title, ok := searchPlaceholderTitle("msearch:陈情令")
	if !ok || title != "陈情令" {
		t.Fatalf("title=%q ok=%v", title, ok)
	}
	if _, ok := searchPlaceholderTitle("12345"); ok {
		t.Fatal("regular detail id treated as search placeholder")
	}
	title, ok = searchPlaceholderTitle("msearch:###以他人之名###https://img9.doubanio.com/p2938352566.jpg")
	if !ok || title != "以他人之名" {
		t.Fatalf("msearch title=%q ok=%v", title, ok)
	}
}

func TestApplyDoubanMetaFillsMissingFields(t *testing.T) {
	item := moviego.VodItem{ID: "1", Name: "陈情令"}
	det := &moviego.VodDetail{Item: item}
	meta := &doubanmeta.Detail{
		Kind:      "tv",
		Year:      "2019",
		Overview:  "十六年前，天下五分……",
		Cover:     "https://img9.doubanio.com/view/photo/m/public/p2563766934.jpg",
		Genres:    []string{"剧情", "古装"},
		Countries: []string{"中国大陆"},
		Languages: []string{"汉语普通话"},
		Rating:    7.7,
		HasRating: true,
		Directors: []doubanmeta.Person{{Name: "郑伟文"}, {Name: "陈家霖"}},
		Cast:      []doubanmeta.Person{{Name: "肖战", Role: "魏无羡"}, {Name: "王一博", Role: "蓝忘机"}},
	}
	applyDoubanMeta(&item, det, meta)
	if item.Pic != meta.Cover {
		t.Fatalf("Pic = %q", item.Pic)
	}
	if det.Content != meta.Overview || item.Content != meta.Overview {
		t.Fatalf("Content = %q / %q", det.Content, item.Content)
	}
	if item.Year != "2019" || item.Area != "中国大陆" || item.TypeName != "剧情 · 古装" || item.Lang != "汉语普通话" {
		t.Fatalf("facts = %+v", item)
	}
	if item.Score != "豆瓣 7.7" {
		t.Fatalf("Score = %q", item.Score)
	}
	if item.Director != "郑伟文 / 陈家霖" || item.Actor != "肖战 / 王一博" {
		t.Fatalf("credits = %q / %q", item.Director, item.Actor)
	}
}

func TestApplyDoubanMetaKeepsExistingFields(t *testing.T) {
	item := moviego.VodItem{
		ID: "1", Name: "陈情令", Pic: "https://site.example/poster.jpg",
		Content: "站点简介", Year: "2019", Area: "中国大陆", TypeName: "国产剧",
		Lang: "国语", Score: "8.0", Director: "站点导演", Actor: "站点主演",
	}
	det := &moviego.VodDetail{Item: item, Content: item.Content}
	meta := &doubanmeta.Detail{
		Kind: "tv", Year: "2020", Overview: "豆瓣简介", Cover: "https://img9.doubanio.com/x.jpg",
		Genres: []string{"剧情"}, Countries: []string{"中国"}, Languages: []string{"普通话"},
		Rating: 9.0, HasRating: true, Directors: []doubanmeta.Person{{Name: "豆瓣导演"}},
		Cast: []doubanmeta.Person{{Name: "豆瓣演员"}},
	}
	applyDoubanMeta(&item, det, meta)
	if item.Pic != "https://site.example/poster.jpg" || item.Content != "站点简介" ||
		item.Year != "2019" || item.Area != "中国大陆" || item.TypeName != "国产剧" ||
		item.Lang != "国语" || item.Score != "8.0" || item.Director != "站点导演" || item.Actor != "站点主演" {
		t.Fatalf("existing fields overwritten: %+v", item)
	}
}

func TestNeedsDoubanMeta(t *testing.T) {
	full := moviego.VodItem{
		Name: "片名", Pic: "p", Content: "c", Actor: "a", Director: "d",
		Score: "8.0", Year: "2020", Area: "中国", TypeName: "电影",
	}
	if needsDoubanMeta(full, &moviego.VodDetail{Item: full, Content: "c"}) {
		t.Fatal("complete item should not need metadata")
	}
	sparse := moviego.VodItem{Name: "片名"}
	if !needsDoubanMeta(sparse, &moviego.VodDetail{Item: sparse}) {
		t.Fatal("sparse item should need metadata")
	}
}

func TestOpenDetailRedirectsSearchPlaceholderToSearch(t *testing.T) {
	a := demoApp(t)
	// Avoid launching real site requests; we only verify navigation state.
	a.svc.SetConfig(nil, "")
	a.setCards([]moviego.VodItem{{ID: "msearch:星海彼岸", Name: "星海彼岸", SiteKey: "demo1", SiteName: "银河影院"}})
	a.openDetail("demo1", "msearch:星海彼岸", false)
	if a.route.Peek() != routeSearch {
		t.Fatalf("route = %q, want %q", a.route.Peek(), routeSearch)
	}
	if a.query.Peek() != "星海彼岸" {
		t.Fatalf("query = %q", a.query.Peek())
	}
	if a.detail.Peek() != nil {
		t.Fatal("placeholder item should not open a detail page")
	}
}

func TestCatalogCardWithoutIDFallsBackToSearch(t *testing.T) {
	a := demoApp(t)
	a.svc.SetConfig(nil, "")
	a.setCards([]moviego.VodItem{{Name: "后会友期", SiteKey: "demo1", SiteName: "银河影院"}})
	a.route.Set(routeCatalog)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("后会友期"); err != nil {
		t.Fatalf("click 后会友期: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeSearch {
		t.Fatalf("route = %q, want search", a.route.Peek())
	}
	if a.query.Peek() != "后会友期" {
		t.Fatalf("query = %q", a.query.Peek())
	}
}
