package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"moviego/internal/doubanmeta"
	"moviego/internal/store"
	"moviego/internal/tmdb"
)

func TestCastAvatarOpensActorProfile(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.TMDB = &tmdb.Detail{Cast: []tmdb.Person{{Name: "测试演员", Role: "测试角色"}}}
	ds.Meta = &doubanmeta.Detail{Cast: []doubanmeta.Person{{ID: "123", Name: "豆瓣演员", Role: "豆瓣角色"}}}
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("演职员"); err != nil {
		t.Fatalf("click 演职员: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if err := tt.Click("测试演员"); err != nil {
		t.Fatalf("click actor: %v", err)
	}
	tt.Frame()
	if !a.showActor.Peek() {
		t.Fatal("actor dialog did not open")
	}
	if sel := a.actorSel.Peek(); sel == nil || sel.Name != "测试演员" || sel.Role != "测试角色" {
		t.Fatalf("actor selection = %+v", sel)
	}
	for _, want := range []string{"演员资料", "饰 测试角色", "暂无更多资料"} {
		if !tt.HasText(want) {
			t.Fatalf("actor dialog missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("close actor dialog: %v", err)
	}
	tt.Frame()
	if a.showActor.Peek() {
		t.Fatal("actor dialog did not close")
	}
}

func TestCastAvatarFallsBackToDoubanCast(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.Meta = &doubanmeta.Detail{Cast: []doubanmeta.Person{{ID: "1054521", Name: "蒂姆·罗宾斯", Role: "安迪"}}}
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("演职员"); err != nil {
		t.Fatalf("click 演职员: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if err := tt.Click("蒂姆·罗宾斯"); err != nil {
		t.Fatalf("click actor: %v", err)
	}
	tt.Frame()
	sel := a.actorSel.Peek()
	if sel == nil || sel.DoubanID != "1054521" {
		t.Fatalf("douban actor selection = %+v", sel)
	}
}

func TestActorDialogShowsDetailedInfo(t *testing.T) {
	a := demoApp(t)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	a.actorSel.Set(&actorProfile{Name: "蒂姆·罗宾斯", Role: "安迪", DoubanID: "1054521"})
	a.actorData.Set(&actorInfo{
		LatinName: "Tim Robbins",
		Bio:       "美国演员、导演。",
		Facts:     []actorFact{{Label: "性别", Value: "男"}, {Label: "出生日期", Value: "1958年10月16日"}},
		Works:     []actorWork{{Key: "douban:1292052", Title: "肖申克的救赎", Year: "1994", Rating: "9.7"}},
	})
	a.showActor.Set(true)
	tt.Frame()
	for _, want := range []string{
		"演员资料", "蒂姆·罗宾斯", "Tim Robbins", "饰 安迪",
		"个人简介", "美国演员、导演。", "性别", "出生日期", "1958年10月16日",
		"代表作品", "肖申克的救赎",
	} {
		if !tt.HasText(want) {
			t.Fatalf("actor dialog missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("暂无更多资料") {
		t.Fatal("actor dialog should not show the empty hint once details loaded")
	}
}

func TestCastRoleUsesChineseDoubanRoleOrDropsForeignText(t *testing.T) {
	old := uiLang
	setUILanguage(store.LanguageChinese)
	defer setUILanguage(old)

	meta := &doubanmeta.Detail{Cast: []doubanmeta.Person{{Name: "张天阳", Role: "谢景行"}}}
	if got := castRole("张天阳", "Xie Jingyu", meta); got != "谢景行" {
		t.Fatalf("matched role = %q, want 谢景行", got)
	}
	if got := castRole("张天阳", "Xie Jingyu", nil); got != "" {
		t.Fatalf("unmatched pinyin role = %q, want empty", got)
	}
	if got := castRole("张天阳", "谢景行", nil); got != "谢景行" {
		t.Fatalf("chinese role = %q, want 谢景行", got)
	}
	if got := castRole("张天阳", "Xie Jingyu", &doubanmeta.Detail{Cast: []doubanmeta.Person{{Name: "张天阳", Role: "Xie Jingyu"}}}); got != "" {
		t.Fatalf("english douban role = %q, want empty", got)
	}
	// The English interface keeps the TMDB role as it is.
	setUILanguage(store.LanguageEnglish)
	if got := castRole("张天阳", "Xie Jingyu", nil); got != "Xie Jingyu" {
		t.Fatalf("english UI role = %q, want Xie Jingyu", got)
	}
}

func TestCastAvatarDropsPinyinRoleWithoutChineseMeta(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.TMDB = &tmdb.Detail{Cast: []tmdb.Person{{Name: "张天阳", Role: "Xie Jingyu"}}}
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("演职员"); err != nil {
		t.Fatalf("click 演职员: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("Xie Jingyu") {
		t.Fatalf("pinyin role should not show in the rail: %v", tt.Texts())
	}
	if err := tt.Click("张天阳"); err != nil {
		t.Fatalf("click actor: %v", err)
	}
	tt.Frame()
	if sel := a.actorSel.Peek(); sel == nil || sel.Role != "" {
		t.Fatalf("actor selection role = %+v, want empty", sel)
	}
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "饰 ") {
			t.Fatalf("dialog should not show the foreign role %q", text)
		}
	}
}

func TestCastAvatarUsesDoubanChineseRole(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.TMDB = &tmdb.Detail{Cast: []tmdb.Person{{Name: "张天阳", Role: "Xie Jingyu"}}}
	ds.Meta = &doubanmeta.Detail{Cast: []doubanmeta.Person{{Name: "张天阳", Role: "谢景行"}}}
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("演职员"); err != nil {
		t.Fatalf("click 演职员: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("Xie Jingyu") {
		t.Fatalf("pinyin role should be replaced by the Douban role: %v", tt.Texts())
	}
	if err := tt.Click("张天阳"); err != nil {
		t.Fatalf("click actor: %v", err)
	}
	tt.Frame()
	if !tt.HasText("饰 谢景行") {
		t.Fatalf("dialog missing Chinese role: %v", tt.Texts())
	}
}

func TestActorWorkClickOpensSearch(t *testing.T) {
	a := demoApp(t)
	a.svc.SetConfig(nil, "")
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	a.actorSel.Set(&actorProfile{Name: "蒂姆·罗宾斯", Role: "安迪", DoubanID: "1054521"})
	a.actorData.Set(&actorInfo{
		Works: []actorWork{{Key: "douban:1292052", Title: "肖申克的救赎", Year: "1994", Rating: "9.7"}},
	})
	a.showActor.Set(true)
	tt.Frame()
	if err := tt.Click("肖申克的救赎"); err != nil {
		t.Fatalf("click work: %v", err)
	}
	tt.Frame()
	if a.showActor.Peek() {
		t.Fatal("actor dialog should close after picking a work")
	}
	if a.route.Peek() != routeSearch {
		t.Fatalf("route = %q, want search", a.route.Peek())
	}
	if a.query.Peek() != "肖申克的救赎" {
		t.Fatalf("query = %q, want 肖申克的救赎", a.query.Peek())
	}
}

func TestActorWorkBackReturnsToDetail(t *testing.T) {
	a := demoApp(t)
	a.svc.SetConfig(nil, "")
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	a.detail.Set(ds)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	a.actorSel.Set(&actorProfile{Name: "蒂姆·罗宾斯", Role: "安迪", DoubanID: "1054521"})
	a.actorData.Set(&actorInfo{
		Works: []actorWork{{Key: "douban:1292052", Title: "肖申克的救赎", Year: "1994", Rating: "9.7"}},
	})
	a.showActor.Set(true)
	tt.Frame()
	if err := tt.Click("肖申克的救赎"); err != nil {
		t.Fatalf("click work: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeSearch {
		t.Fatalf("route after picking a work = %q, want search", a.route.Peek())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click 返回: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeDetail {
		t.Fatalf("route after back = %q, want detail", a.route.Peek())
	}
	if cur := a.detail.Peek(); cur == nil || cur.Detail == nil {
		t.Fatalf("detail state lost after back: %+v", cur)
	}
	if !tt.HasText("星海彼岸") {
		t.Fatalf("detail page did not restore: %v", tt.Texts())
	}
	// Back on the detail page still returns to the page it was opened from.
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click 返回 on detail: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeHome {
		t.Fatalf("route after detail back = %q, want home", a.route.Peek())
	}
}

func TestWorkSearchBackFlowKeepsDetailBackTarget(t *testing.T) {
	a := demoApp(t)
	a.svc.SetConfig(nil, "")
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeSearch)
	a.detail.Set(demoDetail())
	a.playActorWork(actorWork{Title: "肖申克的救赎"})
	if a.route.Peek() != routeSearch {
		t.Fatalf("route after work = %q, want search", a.route.Peek())
	}
	a.navBack()
	if a.route.Peek() != routeDetail || a.detail.Peek() == nil {
		t.Fatalf("back from work search = %q, detail=%v", a.route.Peek(), a.detail.Peek() != nil)
	}
	a.detailBack()
	if a.route.Peek() != routeSearch {
		t.Fatalf("detail back = %q, want search", a.route.Peek())
	}
	// The search back no longer loops to the closed detail page.
	a.navBack()
	if a.route.Peek() != routeHome {
		t.Fatalf("search back = %q, want home", a.route.Peek())
	}
}
