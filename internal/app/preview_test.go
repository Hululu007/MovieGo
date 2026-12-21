package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mpv "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"

	"moviego/internal/doubanmeta"
	"moviego/internal/moviego"
	"moviego/internal/store"
)

func demoItems() []moviego.VodItem {
	return []moviego.VodItem{
		{ID: "1", Name: "星海彼岸", Remarks: "全 24 集", Year: "2026", Area: "中国大陆", TypeName: "科幻", Score: "8.9", SiteKey: "demo1", SiteName: "银河影院", Content: "一支深空探测队在星海彼岸发现失落的文明遗迹，随着调查深入，成员们逐渐意识到这趟旅程从一开始就写好了结局。"},
		{ID: "2", Name: "长夜将明", Remarks: "HD 中字", Year: "2025", Area: "美国", TypeName: "悬疑", Score: "8.4", SiteKey: "demo1", SiteName: "银河影院", Content: "在一座常年被雾笼罩的港口小镇，一桩旧案重启调查。"},
		{ID: "3", Name: "风起长安", Remarks: "更新至 18 集", Year: "2026", Area: "中国大陆", TypeName: "古装", Score: "8.1", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "4", Name: "夏日回声", Remarks: "正片", Year: "2025", Area: "日本", TypeName: "动画", Score: "9.1", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "5", Name: "无名之辈 2", Remarks: "抢先版", Year: "2026", Area: "中国大陆", TypeName: "喜剧", Score: "7.6", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "6", Name: "深蓝之下", Remarks: "全 12 集", Year: "2025", Area: "英国", TypeName: "纪录片", Score: "9.3", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "7", Name: "逆光而行", Remarks: "HD", Year: "2026", Area: "韩国", TypeName: "剧情", Score: "8.0", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "8", Name: "北境传说", Remarks: "全 8 集", Year: "2024", Area: "冰岛", TypeName: "奇幻", Score: "8.7", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "9", Name: "都市夜归人", Remarks: "更新至 30 集", Year: "2026", Area: "中国大陆", TypeName: "都市", Score: "7.9", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "10", Name: "雾中列车", Remarks: "HD 国语", Year: "2025", Area: "法国", TypeName: "惊悚", Score: "8.2", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "11", Name: "云端牧场", Remarks: "正片", Year: "2024", Area: "新西兰", TypeName: "家庭", Score: "8.8", SiteKey: "demo1", SiteName: "银河影院"},
		{ID: "12", Name: "最后的信号", Remarks: "全 10 集", Year: "2026", Area: "德国", TypeName: "科幻", Score: "8.5", SiteKey: "demo1", SiteName: "银河影院"},
	}
}

func demoApp(t *testing.T) *App {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, err := New("resources", st)
	if err != nil {
		t.Fatal(err)
	}
	a.bootOnce.Do(func() {})
	t.Cleanup(func() { a.Close() })

	sites := []moviego.Site{
		{Key: "demo1", Name: "银河影院", Type: 3, API: "csp_Demo", Searchable: 1},
		{Key: "demo2", Name: "极光影视", Type: 3, API: "csp_Demo2", Searchable: 1},
		{Key: "demo3", Name: "星河点播", Type: 1, API: "https://example.com/api.php/provide/vod/", Searchable: 1},
		{Key: "demo4", Name: "旧日片库", Type: 0, API: "https://example.com/api.php/provide/vod/at/xml/", Searchable: 0},
	}
	cfg := &moviego.Config{Title: "演示配置", Spider: "", Sites: sites}
	a.svc.SetConfig(cfg, "https://example.com/tv.json")
	a.sites.Set(sites)
	a.configName.Set("演示配置")
	a.configMeta.Set("4 个可用站点")
	a.siteKey.Set("demo1")
	a.siteName.Set("银河影院")
	a.activeConfigLoc.Set("https://example.com/tv.json")
	a.cats.Set([]moviego.Category{
		{ID: "1", Name: "电影"}, {ID: "2", Name: "连续剧"}, {ID: "3", Name: "综艺"},
		{ID: "4", Name: "动漫"}, {ID: "5", Name: "纪录片"}, {ID: "6", Name: "短剧"},
	})
	a.setCards(demoItems())
	a.page.Set(1)
	a.pageCount.Set(3)
	a.total.Set(48)

	// Saved configs
	_, _ = st.SaveConfig(store.SavedConfig{Name: "演示配置", Location: "https://example.com/tv.json", Kind: "url", Raw: "{}", BaseURL: "https://example.com/"})
	_, _ = st.SaveConfig(store.SavedConfig{Name: "本地测试源", Location: "/home/user/configs/local.json", Kind: "file", Raw: "{}"})
	_, _ = st.SaveConfig(store.SavedConfig{Name: "备用多仓", Location: "http://example.net/depot", Kind: "url"})
	a.refreshConfigs()

	// History
	now := time.Now().Unix()
	_ = st.SaveHistory(store.HistoryItem{SiteKey: "demo1", SiteName: "银河影院", VodID: "1", VodName: "星海彼岸", Flag: "line1", FlagName: "蓝光线路", EpisodeName: "第 8 集", EpisodeIndex: 7, SourceIndex: 0, Position: 754, Duration: 2712, UpdatedAt: now - 300})
	_ = st.SaveHistory(store.HistoryItem{SiteKey: "demo1", SiteName: "银河影院", VodID: "4", VodName: "夏日回声", Flag: "line1", FlagName: "极速线路", EpisodeName: "正片", EpisodeIndex: 0, SourceIndex: 0, Position: 3120, Duration: 6480, UpdatedAt: now - 7200})
	_ = st.SaveHistory(store.HistoryItem{SiteKey: "demo2", SiteName: "极光影视", VodID: "2", VodName: "长夜将明", Flag: "line2", FlagName: "备用线路", EpisodeName: "第 1 集", EpisodeIndex: 0, SourceIndex: 0, Position: 61, Duration: 2820, UpdatedAt: now - 90000})
	// Favorites
	_, _ = st.ToggleFavorite(store.FavoriteItem{SiteKey: "demo1", SiteName: "银河影院", VodID: "1", Name: "星海彼岸", Remarks: "全 24 集", Year: "2026", Area: "中国大陆", TypeName: "科幻"})
	_, _ = st.ToggleFavorite(store.FavoriteItem{SiteKey: "demo2", SiteName: "极光影视", VodID: "6", Name: "深蓝之下", Remarks: "全 12 集", Year: "2025", Area: "英国", TypeName: "纪录片"})
	_, _ = st.ToggleFavorite(store.FavoriteItem{SiteKey: "demo1", SiteName: "银河影院", VodID: "4", Name: "夏日回声", Remarks: "正片", Year: "2025", Area: "日本", TypeName: "动画"})
	_, _ = st.ToggleFavorite(store.FavoriteItem{SiteKey: "demo2", SiteName: "极光影视", VodID: "3", Name: "风起长安", Remarks: "更新至 18 集", Year: "2026", Area: "中国大陆", TypeName: "古装"})
	a.refreshLibrary()
	a.detailHistory.Set(nil)
	a.bridgeStatus.Set(moviego.BridgeStatus{State: moviego.BridgeRunning, Port: 41235, JavaPath: "/usr/bin/java", JavaVersion: "21.0.13", LogPath: st.Dir() + "/logs/bridge.log"})
	return a
}

func demoDetail() *detailState {
	site := moviego.Site{Key: "demo1", Name: "银河影院", Type: 3, API: "csp_Demo"}
	item := moviego.VodItem{ID: "1", Name: "星海彼岸", Remarks: "全 24 集", Year: "2026", Area: "中国大陆", TypeName: "科幻", Score: "8.9", Lang: "国语", SiteKey: "demo1", SiteName: "银河影院",
		Director: "林舟", Actor: "顾南 姜晚 周亦 白露", Content: "一支深空探测队在星海彼岸发现失落的文明遗迹，随着调查深入，成员们逐渐意识到这趟旅程从一开始就写好了结局。"}
	eps := make([]moviego.Episode, 0, 24)
	for i := 1; i <= 24; i++ {
		eps = append(eps, moviego.Episode{Name: "第 " + itoa(i) + " 集", URL: "https://example.com/ep" + itoa(i)})
	}
	eps2 := make([]moviego.Episode, 0, 6)
	for i := 1; i <= 6; i++ {
		eps2 = append(eps2, moviego.Episode{Name: "第 " + itoa(i) + " 集", URL: "https://example.com/b" + itoa(i)})
	}
	det := &moviego.VodDetail{
		Item:    item,
		Content: item.Content + "\n\n本片以细腻的镜头语言描绘了人类面对未知时的勇气与脆弱，配乐与摄影同样出色。",
		Sources: []moviego.PlaySource{
			{Flag: "line1", FlagName: "蓝光线路", Episodes: eps},
			{Flag: "line2", FlagName: "备用线路", Episodes: eps2},
		},
	}
	return &detailState{Site: site, Vod: item, Detail: det}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string([]byte{byte('0' + n/10), byte('0' + n%10)})
}

func demoSearch(a *App) {
	items := demoItems()
	out := make([]card, 0, len(items))
	for i, v := range items {
		out = append(out, card{Key: "s" + itoa(i+1), Vod: v})
	}
	a.searchCards.Set(out)
	a.searchState.Set("done")
	a.searchSummary.Set("在 3 个站点中找到 14 个结果")
}

func writePNG(t *testing.T, dir, name string, a *App, w, h int) {
	t.Helper()
	img := ui.Render(func() { a.View() }, w, h, 1)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%dx%d)", name, img.Rect.Dx(), img.Rect.Dy())
}

func TestPreviewScreens(t *testing.T) {
	if os.Getenv("MOVIEGO_PREVIEW") != "1" {
		t.Skip("set MOVIEGO_PREVIEW=1 to render preview images")
	}
	dir := os.Getenv("MOVIEGO_PREVIEW_DIR")
	if dir == "" {
		dir = "/tmp/moviego-preview"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOVIEGO_CACHE_DIR", t.TempDir())

	// Home
	a := demoApp(t)
	a.route.Set(routeHome)
	writePNG(t, dir, "01-home", a, 1420, 900)

	// Home with the billboard and rails filled in
	hf := demoApp(t)
	hf.heroItems.Set([]doubanmeta.Subject{
		{ID: "1292052", Title: "星海彼岸", Year: "2026", Rating: 9.1, HasRating: true, Note: "科幻 · 冒险"},
		{ID: "1291546", Title: "长夜将明", Year: "2025", Rating: 8.6, HasRating: true, Note: "悬疑 · 剧情"},
	})
	hf.hotMovies.Set([]doubanmeta.Subject{
		{Title: "星海彼岸", Year: "2026", Rating: 8.9, HasRating: true},
		{Title: "长夜将明", Year: "2025", Rating: 8.4, HasRating: true},
		{Title: "风起长安", Year: "2026", Rating: 8.1, HasRating: true},
		{Title: "夏日回声", Year: "2025", Rating: 9.1, HasRating: true},
		{Title: "无名之辈 2", Year: "2026", Rating: 7.6, HasRating: true},
		{Title: "深蓝之下", Year: "2025", Rating: 9.3, HasRating: true},
	})
	hf.route.Set(routeHome)
	writePNG(t, dir, "01b-home-feeds", hf, 1420, 900)

	// Home loading
	a.homeLoading.Set(true)
	a.setCards(nil)
	a.cats.Set(nil)
	writePNG(t, dir, "02-home-loading", a, 1420, 900)
	a.homeLoading.Set(false)
	a.homeError.Set("无法连接站点：请求超时，请检查网络后重试")
	writePNG(t, dir, "03-home-error", a, 1420, 900)
	a.homeError.Set("")

	// Welcome (no config)
	b := demoApp(t)
	b.configName.Set("")
	b.configMeta.Set("尚未导入配置")
	b.sites.Set(nil)
	b.configs.Set(nil)
	b.setCards(nil)
	b.cats.Set(nil)
	writePNG(t, dir, "04-welcome", b, 1420, 900)

	// Search with results
	c := demoApp(t)
	c.route.Set(routeSearch)
	c.query.Set("星海")
	demoSearch(c)
	writePNG(t, dir, "05-search-results", c, 1420, 900)

	// Search idle
	c2 := demoApp(t)
	c2.route.Set(routeSearch)
	writePNG(t, dir, "06-search-idle", c2, 1420, 900)

	// Detail
	d := demoApp(t)
	d.route.Set(routeDetail)
	d.prevRoute.Set(routeHome)
	ds := demoDetail()
	d.detail.Set(ds)
	h := store.HistoryItem{SiteKey: "demo1", SiteName: "银河影院", VodID: "1", VodName: "星海彼岸", Flag: "line1", FlagName: "蓝光线路", EpisodeName: "第 8 集", EpisodeIndex: 7, SourceIndex: 0, Position: 754, Duration: 2712, UpdatedAt: time.Now().Unix()}
	d.detailHistory.Set(&h)
	d.detailSource.Set(0)
	d.detailPlayEp.Set(7)
	writePNG(t, dir, "07-detail", d, 1420, 900)

	// Detail loading
	d2 := demoApp(t)
	d2.route.Set(routeDetail)
	d2.prevRoute.Set(routeHome)
	d2.detail.Set(&detailState{Site: moviego.Site{Key: "demo1", Name: "银河影院"}, Vod: moviego.VodItem{ID: "1", Name: "星海彼岸"}, Loading: true})
	writePNG(t, dir, "08-detail-loading", d2, 1420, 900)

	// Mine: history and favorites side by side
	e := demoApp(t)
	e.route.Set(routeMine)
	writePNG(t, dir, "09-mine-history", e, 1420, 900)

	// Catalog
	cat := demoApp(t)
	cat.route.Set(routeCatalog)
	writePNG(t, dir, "10b-catalog", cat, 1420, 900)

	// Live
	lv := demoApp(t)
	lv.liveState.Set(&liveViewState{
		Channels: []moviego.LiveChannel{
			{Name: "CCTV-1 综合", Group: "央视频道", URL: "https://example.com/1.m3u8"},
			{Name: "CCTV-5 体育", Group: "央视频道", URL: "https://example.com/5.m3u8"},
			{Name: "湖南卫视", Group: "卫视频道", URL: "https://example.com/hn.m3u8"},
			{Name: "浙江卫视", Group: "卫视频道", URL: "https://example.com/zj.m3u8"},
			{Name: "东方卫视", Group: "卫视频道", URL: "https://example.com/df.m3u8"},
			{Name: "北京新闻", Group: "地方频道", URL: "https://example.com/bj.m3u8"},
			{Name: "上海纪实", Group: "地方频道", URL: "https://example.com/sh.m3u8"},
		},
		Groups: []string{"央视频道", "卫视频道", "地方频道"},
	})
	lv.route.Set(routeLive)
	writePNG(t, dir, "10c-live", lv, 1420, 900)

	// Folder
	fd := demoApp(t)
	fd.folder.Set(&folderState{
		SiteKey: "demo1", SiteName: "银河影院",
		Path:  []moviego.VodItem{{Name: "云盘合集"}},
		Items: demoItems(), Page: 1, PageCount: 3, Total: 48,
	})
	fd.prevRoute.Set(routeCatalog)
	fd.route.Set(routeFolder)
	writePNG(t, dir, "10d-folder", fd, 1420, 900)

	// Catalog loading
	cl := demoApp(t)
	cl.homeLoading.Set(true)
	cl.setCards(nil)
	cl.cats.Set(nil)
	cl.route.Set(routeCatalog)
	writePNG(t, dir, "10e-catalog-loading", cl, 1420, 900)

	// Config sources section inside settings
	g := demoApp(t)
	g.openSettings(settingsTabConfig)
	writePNG(t, dir, "11-config-dialog", g, 1420, 900)

	// Site picker
	h2 := demoApp(t)
	h2.showSitePicker.Set(true)
	writePNG(t, dir, "12-site-picker", h2, 1420, 900)

	// Depot picker
	p := demoApp(t)
	p.depotEntries.Set([]moviego.DepotEntry{
		{Name: "测试仓库 A", URL: "https://example.com/a.json", Note: "综合线路，更新较快"},
		{Name: "测试仓库 B", URL: "https://example.com/b.json", Note: "备用仓库"},
		{Name: "测试仓库 C", URL: "https://example.com/c.json"},
	})
	p.showDepot.Set(true)
	writePNG(t, dir, "13-depot", p, 1420, 900)

	// Player (loading chrome)
	pl := demoApp(t)
	pl.route.Set(routeDetail)
	pl.detail.Set(demoDetail())
	pl.playerInfo.Set(&playSession{Site: moviego.Site{Key: "demo1", Name: "银河影院"}, Vod: moviego.VodItem{ID: "1", Name: "星海彼岸"}, Sources: demoDetail().Detail.Sources, SourceIdx: 0, EpIdx: 7})
	pl.playerOpen.Set(true)
	pl.playerLoading.Set(true)
	writePNG(t, dir, "14-player-loading", pl, 1420, 900)
	pl.playerLoading.Set(false)
	pl.playerErr.Set("站点需要登录后观看，请先在站源中完成登录")
	writePNG(t, dir, "15-player-error", pl, 1420, 900)

	if mp4 := os.Getenv("MOVIEGO_PREVIEW_VIDEO"); mp4 != "" {
		pv := demoApp(t)
		pv.route.Set(routeDetail)
		pv.detail.Set(demoDetail())
		pv.playerInfo.Set(&playSession{Site: moviego.Site{Key: "demo1", Name: "银河影院"}, Vod: moviego.VodItem{ID: "1", Name: "星海彼岸"}, Sources: demoDetail().Detail.Sources, SourceIdx: 0, EpIdx: 7})
		p, err := mpv.New(mpv.Options{AudioOutput: "null", HWDec: mpv.HWDecNone})
		if err != nil {
			t.Logf("open preview video: %v", err)
		} else if err := p.Open(mp4); err != nil {
			t.Logf("open preview video: %v", err)
			_ = p.Close()
		} else {
			t.Cleanup(func() { _ = p.Close() })
			pv.playerOpen.Set(true)
			pv.playGen.Store(1)
			pv.player.Set(p)
			pv.onPlayerNotify(1)
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				st := snapshotStatus(p.Snapshot())
				if st.Position > 0.3 && st.State == mpv.StatePlaying {
					break
				}
				time.Sleep(60 * time.Millisecond)
			}
			pv.onPlayerNotify(1)
			writePNG(t, dir, "14b-player-controls", pv, 1420, 900)
		}
	}

	// Smaller window
	sm := demoApp(t)
	writePNG(t, dir, "16-home-small", sm, 1080, 720)

	// Preferences dialog
	pref := demoApp(t)
	pref.openSettings(0)
	writePNG(t, dir, "17-preferences-general", pref, 1420, 900)
	prefDark := demoApp(t)
	prefDark.appearance.Set(2)
	prefDark.openSettings(1)
	writePNG(t, dir, "18-preferences-playback-dark", prefDark, 1420, 900)
	prefCache := demoApp(t)
	prefCache.openSettings(2)
	writePNG(t, dir, "19-preferences-cache", prefCache, 1420, 900)
	prefExp := demoApp(t)
	prefExp.openSettings(3)
	writePNG(t, dir, "20-preferences-experimental", prefExp, 1420, 900)
	prefUpd := demoApp(t)
	prefUpd.openSettings(4)
	prefUpd.updateState.Set("disabled")
	writePNG(t, dir, "21-preferences-update", prefUpd, 1420, 900)
	prefEn := demoApp(t)
	prefEn.language.Set("en")
	prefEn.openSettings(0)
	writePNG(t, dir, "22-preferences-general-en", prefEn, 1420, 900)

	// Dark pages
	darkCat := demoApp(t)
	darkCat.appearance.Set(2)
	darkCat.route.Set(routeCatalog)
	writePNG(t, dir, "23-dark-catalog", darkCat, 1420, 900)

	darkMine := demoApp(t)
	darkMine.appearance.Set(2)
	darkMine.route.Set(routeMine)
	writePNG(t, dir, "24-dark-mine", darkMine, 1420, 900)

	darkLive := demoApp(t)
	darkLive.appearance.Set(2)
	darkLive.liveState.Set(&liveViewState{
		Channels: []moviego.LiveChannel{
			{Name: "CCTV-1 综合", Group: "央视频道", URL: "https://example.com/1.m3u8"},
			{Name: "CCTV-5 体育", Group: "央视频道", URL: "https://example.com/5.m3u8"},
			{Name: "湖南卫视", Group: "卫视频道", URL: "https://example.com/hn.m3u8"},
			{Name: "浙江卫视", Group: "卫视频道", URL: "https://example.com/zj.m3u8"},
		},
		Groups: []string{"央视频道", "卫视频道"},
	})
	darkLive.route.Set(routeLive)
	writePNG(t, dir, "25-dark-live", darkLive, 1420, 900)

	darkDetail := demoApp(t)
	darkDetail.appearance.Set(2)
	darkDetail.detail.Set(demoDetail())
	darkDetail.prevRoute.Set(routeHome)
	darkDetail.route.Set(routeDetail)
	writePNG(t, dir, "26-dark-detail", darkDetail, 1420, 900)
}
