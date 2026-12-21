package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

func TestInteractions(t *testing.T) {
	a := demoApp(t)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("热播电影") {
		t.Fatalf("home did not render: %v", tt.Texts())
	}

	if err := tt.Click("我的"); err != nil {
		t.Fatalf("click 我的: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeMine {
		t.Fatalf("route = %q, want mine", a.route.Peek())
	}
	if !tt.HasText("共 3 条观看记录") {
		t.Fatalf("history count missing: %v", tt.Texts())
	}

	if err := tt.Click("我的收藏"); err != nil {
		t.Fatalf("click 我的收藏: %v", err)
	}
	tt.Frame()
	if !tt.HasText("星海彼岸") {
		t.Fatalf("favorites missing: %v", tt.Texts())
	}

	if err := tt.Click("取消收藏"); err != nil {
		t.Fatalf("click 取消收藏: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeMine {
		t.Fatalf("nested button triggered card click, route=%q", a.route.Peek())
	}
	if got := len(a.store.Favorites()); got != 3 {
		t.Fatalf("favorites after remove = %d, want 3", got)
	}

	if err := tt.Click("观看记录"); err != nil {
		t.Fatalf("click 观看记录: %v", err)
	}
	tt.Frame()
	if err := tt.Click("清空历史"); err != nil {
		t.Fatalf("click 清空历史: %v", err)
	}
	tt.Frame()
	if got := len(a.store.History()); got != 0 {
		t.Fatalf("history after clear = %d, want 0", got)
	}
	if !tt.HasText("还没有观看记录") {
		t.Fatalf("empty history state missing")
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	tt.Frame()
	if !a.showSettings.Peek() {
		t.Fatal("settings dialog did not open")
	}
	for _, want := range []string{"通用", "播放", "缓存", "实验性功能", "更新", "语言", "外观"} {
		if !tt.HasText(want) {
			t.Fatalf("settings dialog missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("配置源与桥接"); err != nil {
		t.Fatalf("click 配置源与桥接: %v", err)
	}
	tt.Frame()
	if !a.showSettings.Peek() {
		t.Fatal("settings dialog closed after picking config section")
	}
	if a.settingsTab.Peek() != settingsTabConfig {
		t.Fatalf("settings tab = %d, want config", a.settingsTab.Peek())
	}
	if !tt.HasText("已保存的配置") || !tt.HasText("导入配置") {
		t.Fatalf("config section missing cards: %v", tt.Texts())
	}
	if tt.HasText("重启桥接") || tt.HasText("重新桥接") {
		t.Fatalf("config section still shows bridge controls: %v", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("close settings dialog: %v", err)
	}
	tt.Frame()
	if a.showSettings.Peek() {
		t.Fatal("settings dialog did not close")
	}

	a.route.Set(routeSearch)
	tt.Frame()
	if tt.HasText("搜索范围") {
		t.Fatal("search scope section should be removed from the search page")
	}

	if err := tt.Click("片库"); err != nil {
		t.Fatalf("click 片库: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeCatalog {
		t.Fatalf("route = %q, want catalog", a.route.Peek())
	}

	if err := tt.Click("切换站点"); err != nil {
		t.Fatalf("click 切换站点: %v", err)
	}
	tt.Frame()
	if !a.showSitePicker.Peek() {
		t.Fatalf("site picker did not open")
	}
	if !tt.HasText("选择站点") {
		t.Fatalf("site picker dialog missing")
	}
	if err := tt.Click("demo2"); err != nil {
		t.Fatalf("click demo2: %v", err)
	}
	tt.Frame()
	if a.showSitePicker.Peek() {
		t.Fatalf("site picker did not close")
	}
	if a.siteKey.Peek() != "demo2" {
		t.Fatalf("site = %q, want demo2", a.siteKey.Peek())
	}
	if a.route.Peek() != routeCatalog {
		t.Fatalf("route after picking a site = %q, want catalog", a.route.Peek())
	}

	if err := tt.Click("首页"); err != nil {
		t.Fatalf("click 首页: %v", err)
	}
	tt.Frame()
	if a.route.Peek() != routeHome {
		t.Fatalf("route = %q, want home", a.route.Peek())
	}
}

func TestPlayerHeaderDragsWindow(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.detail.Set(demoDetail())
	a.playerInfo.Set(&playSession{
		Site:    moviego.Site{Key: "demo1", Name: "银河影院"},
		Vod:     moviego.VodItem{ID: "1", Name: "星海彼岸"},
		Sources: demoDetail().Detail.Sources, SourceIdx: 0, EpIdx: 7,
	})
	a.playerOpen.Set(true)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("星海彼岸") {
		t.Fatalf("player header did not render: %v", tt.Texts())
	}
	tt.Drag(ui.Point{X: 700, Y: 26}, ui.Point{X: 780, Y: 64})
	if got := tt.WindowDrags(); got == 0 {
		t.Fatal("dragging the player header did not move the window")
	}

	if err := tt.Click("返回详情"); err != nil {
		t.Fatalf("click 返回详情: %v", err)
	}
	tt.Frame()
	if a.playerOpen.Peek() {
		t.Fatal("back button did not close the player")
	}
}
