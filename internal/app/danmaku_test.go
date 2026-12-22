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

func TestSyncPlayerTracksSkipsDanmakuSubtitle(t *testing.T) {
	a := demoApp(t)
	a.syncPlayerTracks(mpv.Snapshot{Tracks: []mpv.Track{
		{ID: 1, Type: mpv.TrackAudio, Selected: true},
		{ID: 2, Type: mpv.TrackSub, Title: "中文", Selected: true},
		{ID: 3, Type: mpv.TrackSub, ExternalFilename: "/tmp/moviego-danmaku-1.ass"},
		{ID: 4, Type: mpv.TrackSub, ExternalFilename: "/tmp/moviego-danmaku-2.ass", Selected: true},
	}, AudioTrackID: 1, SubTrackID: 2})
	subs := a.subTracks.Peek()
	if len(subs) != 1 || subs[0].ID != 2 {
		t.Fatalf("subtitle list = %+v, want only the real subtitle", subs)
	}
	if a.subTrackID.Peek() != 2 {
		t.Fatalf("selected subtitle = %d, want 2", a.subTrackID.Peek())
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
