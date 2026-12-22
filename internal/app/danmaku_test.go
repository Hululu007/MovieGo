package app

import (
	"strings"
	"testing"
	"time"

	mpv "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/danmaku"
	"moviego/internal/moviego"
	"moviego/internal/store"
)

func TestDanmakuQueryFor(t *testing.T) {
	series := &playSession{
		Vod: moviego.VodItem{Name: "云初令", Year: "2026", TypeName: "国产剧"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{
			{Name: "第 1 集"}, {Name: "第 2 集"},
		}}},
		EpIdx: 0,
	}
	q, ok := danmakuQueryFor(series)
	if !ok {
		t.Fatal("series query not recognized")
	}
	if q.Name != "云初令" || q.Year != "2026" || q.EpisodeNumber != 1 || q.SearchEpisode != "第1集" || q.IsMovie {
		t.Fatalf("series query = %+v", q)
	}

	series.EpIdx = 1
	q, ok = danmakuQueryFor(series)
	if !ok || q.EpisodeNumber != 2 || q.SearchEpisode != "第2集" {
		t.Fatalf("episode 2 query = %+v, ok=%v", q, ok)
	}

	movie := &playSession{
		Vod:     moviego.VodItem{Name: "流浪地球2", Year: "2023", TypeName: "科幻片"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "HD"}}}},
	}
	q, ok = danmakuQueryFor(movie)
	if !ok || !q.IsMovie || q.SearchEpisode != "" {
		t.Fatalf("movie query = %+v, ok=%v", q, ok)
	}

	single := &playSession{
		Vod:     moviego.VodItem{Name: "某电影", TypeName: ""},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "正片"}}}},
	}
	if q, ok := danmakuQueryFor(single); !ok || !q.IsMovie {
		t.Fatalf("single-item query = %+v, ok=%v", q, ok)
	}

	ambiguous := &playSession{
		Vod:     moviego.VodItem{Name: "某剧", TypeName: "国产剧"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "正片"}, {Name: "花絮"}}}},
	}
	if _, ok := danmakuQueryFor(ambiguous); ok {
		t.Fatal("multi-item session without episode numbers should be skipped")
	}

	live := &playSession{IsLive: true}
	if _, ok := danmakuQueryFor(live); ok {
		t.Fatal("live session should not get danmaku")
	}
}

func TestDanmakuLayoutKeepsScrollItemsSeparated(t *testing.T) {
	items := make([]danmaku.Item, 0, 24)
	for i := 0; i < 24; i++ {
		items = append(items, danmaku.Item{
			Time:  float64(i) * 0.05,
			Text:  "这是一条长度不同的弹幕",
			Mode:  danmaku.Scroll,
			Color: 0xFFFFFF,
		})
	}
	l := danmakuLayout{}
	l.setTrack(&danmaku.Track{Items: items})
	l.configure(1000, 600, 20, 0.75)
	l.seek(0)
	for step := 0; step <= 60*8; step++ {
		tm := float64(step) / 60
		l.advance(tm)
		byLane := map[int][]*danmakuPlaced{}
		for _, p := range l.active {
			byLane[p.lane] = append(byLane[p.lane], p)
		}
		for lane, list := range byLane {
			for i := 0; i < len(list); i++ {
				for j := i + 1; j < len(list); j++ {
					a := list[i]
					b := list[j]
					aRight := l.scrollX(a, tm) + a.width
					bLeft := l.scrollX(b, tm)
					if a.item.Time > b.item.Time {
						a, b = b, a
						aRight = l.scrollX(a, tm) + a.width
						bLeft = l.scrollX(b, tm)
					}
					if bLeft < aRight+1 {
						t.Fatalf("t=%.2f lane=%d overlap: prev right=%.1f next left=%.1f", tm, lane, aRight, bLeft)
					}
				}
			}
		}
	}
}

func TestDanmakuLayoutFixedItemsUseLanes(t *testing.T) {
	l := danmakuLayout{}
	l.setTrack(&danmaku.Track{Items: []danmaku.Item{
		{Time: 1, Text: "顶部1", Mode: danmaku.Top},
		{Time: 1, Text: "顶部2", Mode: danmaku.Top},
		{Time: 2, Text: "底部1", Mode: danmaku.Bottom},
	}})
	l.configure(1000, 600, 20, 0.75)
	l.seek(0)
	l.advance(1)
	topLanes := map[int]bool{}
	bottomLanes := map[int]bool{}
	for _, p := range l.active {
		switch p.item.Mode {
		case danmaku.Top:
			topLanes[p.lane] = true
		case danmaku.Bottom:
			bottomLanes[p.lane] = true
		}
	}
	if len(topLanes) != 2 {
		t.Fatalf("top comments lanes = %v, want 2", topLanes)
	}
	l.advance(2)
	// Top comments at t=1 last 4s; the bottom one at t=2 starts at lane 0.
	foundBottomLane0 := false
	for _, p := range l.active {
		if p.item.Mode == danmaku.Bottom && p.lane == 0 {
			foundBottomLane0 = true
		}
	}
	if !foundBottomLane0 {
		t.Fatal("bottom comment did not get lane 0")
	}
	l.advance(6)
	if len(l.active) != 0 {
		t.Fatalf("fixed comments still active after 4s: %+v", l.active)
	}
}

func TestDanmakuLayerDrawsAndHidesWhenOff(t *testing.T) {
	a := demoApp(t)
	a.pStatus.Set(playerStatus{State: mpv.StatePlaying, Position: 5})
	a.danmakuTrack.Set(&danmaku.Track{Items: []danmaku.Item{
		{Time: 5, Text: "测试弹幕", Mode: danmaku.Top, Color: 0xFFFFFF},
	}})
	const bg = 0x80
	brightPixels := func() int {
		img := ui.Render(func() {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(bg, bg, bg, 1)),
			)).Children(func() { a.danmakuLayer() })
		}, 640, 240, 1)
		n := 0
		bounds := img.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := img.RGBAAt(x, y)
				if c.R > bg+30 || c.G > bg+30 || c.B > bg+30 {
					n++
				}
			}
		}
		return n
	}
	a.danmakuOn.Set(true)
	if n := brightPixels(); n == 0 {
		t.Fatal("danmaku layer drew nothing while enabled")
	}
	a.danmakuOn.Set(false)
	if n := brightPixels(); n != 0 {
		t.Fatalf("danmaku layer drew %d bright pixels while disabled", n)
	}
}

func TestToggleDanmakuPersists(t *testing.T) {
	a := demoApp(t)
	if !a.danmakuOn.Peek() {
		t.Fatal("danmaku toggle should default to on")
	}
	a.toggleDanmaku()
	if a.danmakuOn.Peek() || a.store.Settings().Danmaku {
		t.Fatal("turning danmaku off did not stick")
	}
	a.toggleDanmaku()
	if !a.danmakuOn.Peek() || !a.store.Settings().Danmaku {
		t.Fatal("turning danmaku back on did not stick")
	}
}

func TestDanmakuStyleSettings(t *testing.T) {
	a := demoApp(t)
	if a.danmakuSize.Peek() != store.DefaultDanmakuSize || a.danmakuArea.Peek() != store.DefaultDanmakuArea {
		t.Fatalf("danmaku defaults = %v/%v", a.danmakuSize.Peek(), a.danmakuArea.Peek())
	}
	l := danmakuLayout{}
	l.setTrack(&danmaku.Track{Items: []danmaku.Item{{Time: 1, Text: "测试弹幕", Mode: danmaku.Scroll, Color: 0xFFFFFF}}})
	l.configure(1000, 600, 20, 0.75)
	l.seek(0)
	for tm := 0.05; tm <= 2.0001; tm += 0.05 {
		l.advance(tm)
	}
	if len(l.active) != 1 {
		t.Fatalf("initial active = %d", len(l.active))
	}
	if !l.configure(1000, 600, 30, 0.5) {
		t.Fatal("style change should reconfigure the layout")
	}
	if l.lineHeight != 45 || l.lanes != 6 {
		t.Fatalf("layout = lineHeight %v lanes %d, want 45/6", l.lineHeight, l.lanes)
	}
	l.rebuild(2)
	if len(l.active) != 1 {
		t.Fatalf("active after style rebuild = %d", len(l.active))
	}

	a.danmakuOpen.Set(true)
	a.danmakuSize.Set(28)
	a.danmakuArea.Set(0.5)
	a.hideDanmakuPanel()
	got := a.store.Settings()
	if got.DanmakuSize != 28 || got.DanmakuArea != 0.5 {
		t.Fatalf("persisted danmaku style = %v/%v", got.DanmakuSize, got.DanmakuArea)
	}
	b, err := New("resources", a.store)
	if err != nil {
		t.Fatal(err)
	}
	if b.danmakuSize.Peek() != 28 || b.danmakuArea.Peek() != 0.5 {
		t.Fatalf("loaded danmaku style = %v/%v", b.danmakuSize.Peek(), b.danmakuArea.Peek())
	}
}

func TestPlayerDanmakuButtonToggles(t *testing.T) {
	a := demoApp(t)
	a.playerInfo.Set(&playSession{
		Vod:     moviego.VodItem{Name: "云初令", TypeName: "国产剧"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "第 1 集"}}}},
	})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			a.playerControls(&mpv.Player{})
		})
	}, 1400, 800)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("弹幕") {
		t.Fatalf("danmaku button missing from VOD controls: %v", tt.Texts())
	}
	tt.Click("弹幕")
	tt.Advance(400 * time.Millisecond)
	if !a.danmakuOpen.Peek() {
		t.Fatal("clicking 弹幕 did not open the danmaku panel")
	}
	if !a.danmakuOn.Peek() {
		t.Fatal("opening the panel should not turn danmaku off")
	}
	if !tt.HasText("搜索") || !tt.HasText("弹幕已开启") {
		t.Fatalf("danmaku panel content missing: %v", tt.Texts())
	}
	if !tt.HasText("弹幕大小") || !tt.HasText("显示区域") {
		t.Fatalf("danmaku style sliders missing: %v", tt.Texts())
	}
	tt.Click("开关弹幕")
	if a.danmakuOn.Peek() {
		t.Fatal("panel switch did not turn danmaku off")
	}
	tt.Click("开关弹幕")
	if !a.danmakuOn.Peek() {
		t.Fatal("panel switch did not turn danmaku back on")
	}
	tt.Click("关闭")
	if a.danmakuOpen.Peek() {
		t.Fatal("close button did not close the danmaku panel")
	}

	live := demoApp(t)
	live.playerInfo.Set(&playSession{IsLive: true})
	tt2 := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			live.playerControls(&mpv.Player{})
		})
	}, 1400, 240)
	defer tt2.Close()
	tt2.Frame()
	if tt2.HasText("弹幕") {
		t.Fatalf("danmaku button should be hidden for live playback: %v", tt2.Texts())
	}
}

func TestDanmakuSearchResults(t *testing.T) {
	cands := []danmaku.Candidate{
		{Name: "别的剧(2026)【电视剧】from iqiyi - 【qiyi】 别的剧第1集", URL: "wrong-title"},
		{Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第2集", URL: "ep2"},
		{Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集", URL: "ep1"},
		{Name: "云初令(2025)【电视剧】from 360 - 【qiyi】 第1集", URL: "ep1-old"},
	}
	q := danmaku.Query{Name: "云初令", Year: "2026", EpisodeNumber: 1}
	infos, total, matching, hides := danmakuSearchResults(cands, q, true)
	if total != 4 || matching != 3 || len(infos) != 3 || hides {
		t.Fatalf("only current episode: total=%d matching=%d len=%d hides=%v", total, matching, len(infos), hides)
	}
	seen := map[string]bool{}
	for _, info := range infos {
		seen[info.Candidate.URL] = true
	}
	if !seen["ep1"] || !seen["ep1-old"] || !seen["wrong-title"] || seen["ep2"] {
		t.Fatalf("only current urls = %v", seen)
	}
	infos, _, _, _ = danmakuSearchResults(cands, q, false)
	if len(infos) != 4 {
		t.Fatalf("all results len = %d", len(infos))
	}
	// Matching episodes sort before the rest.
	if infos[0].Episode != 1 || infos[1].Episode != 1 || infos[2].Episode != 1 || infos[3].Episode != 2 {
		t.Fatalf("all results order = %+v", infos)
	}
	q3 := danmaku.Query{Name: "云初令", EpisodeNumber: 3}
	infos, total, matching, hides = danmakuSearchResults(cands, q3, true)
	if len(infos) != 0 || total != 4 || matching != 0 || !hides {
		t.Fatalf("missing episode: len=%d total=%d matching=%d hides=%v", len(infos), total, matching, hides)
	}
}

func TestDanmakuPanelSearchAndUse(t *testing.T) {
	a := demoApp(t)
	a.playerInfo.Set(&playSession{
		Vod:     moviego.VodItem{Name: "云初令", Year: "2026", TypeName: "国产剧"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "第 1 集"}}}},
	})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			a.playerControls(&mpv.Player{})
		})
	}, 1400, 800)
	defer tt.Close()
	a.danmakuOpen.Set(true)
	keyword := "云初令"
	a.danmakuKeyword.Set(keyword)
	a.danmakuOnlyEp.Set(true)
	a.danmakuCandidates.Set([]danmaku.Candidate{
		{Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集", URL: "https://example.com/comment/1"},
		{Name: "云初令(2026)【电视剧】from 360 - 【qiyi】 第2集", URL: "https://example.com/comment/2"},
	})
	a.danmakuSearched.Set(true)
	tt.Frame()
	if !tt.HasText("云初令 (2026)") || !tt.HasText("仅第 1 集") {
		t.Fatalf("search results not shown: %v", tt.Texts())
	}
	if tt.HasText("第 2 集") {
		t.Fatalf("episode filter did not hide episode 2: %v", tt.Texts())
	}
	a.danmakuOnlyEp.Set(false)
	tt.Frame()
	if !tt.HasText("第 2 集") {
		t.Fatalf("episode 2 missing after turning filter off: %v", tt.Texts())
	}
	tt.Click("使用")
	if a.danmakuOpen.Peek() {
		t.Fatal("choosing a candidate should close the panel")
	}
	if !strings.HasSuffix(a.danmakuManualCandidate.URL, "/comment/1") {
		t.Fatalf("manual candidate = %+v", a.danmakuManualCandidate)
	}

	// A manual pick also works when automatic matching cannot read the episode.
	b := demoApp(t)
	b.playerInfo.Set(&playSession{
		Vod:     moviego.VodItem{Name: "某剧", Year: "2026", TypeName: "国产剧"},
		Sources: []moviego.PlaySource{{Episodes: []moviego.Episode{{Name: "正片"}, {Name: "花絮"}}}},
	})
	b.useDanmakuCandidate(danmaku.Candidate{Name: "某剧 第1集", URL: "https://example.com/comment/9"})
	if !strings.HasSuffix(b.danmakuManualCandidate.URL, "/comment/9") {
		t.Fatalf("fallback manual candidate = %+v", b.danmakuManualCandidate)
	}
}

func TestDanmakuSearchKeyword(t *testing.T) {
	cases := map[string]string{
		"云初令":               "云初令",
		"[4K] 流浪地球2 (2023)": "流浪地球2",
		"【高清】某剧":            "某剧",
		"  ":                "",
	}
	for in, want := range cases {
		if got := danmakuSearchKeyword(in); got != want {
			t.Errorf("danmakuSearchKeyword(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDanmakuSettingDefaultsAndPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Settings().Danmaku {
		t.Fatal("danmaku should default to on")
	}
	if err := st.UpdateSettings(func(s *store.Settings) { s.Danmaku = false }); err != nil {
		t.Fatal(err)
	}
	st2, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st2.Settings().Danmaku {
		t.Fatal("danmaku off did not persist")
	}
}
