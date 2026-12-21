package app

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/doubanmeta"
	"moviego/internal/moviego"
	"moviego/internal/tmdb"
)

func TestDetailEpisodeCardsSortByNumber(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.Vod.Name = "嫁金钗"
	ds.Detail.Item.Name = "嫁金钗"
	ds.Detail.Sources[0].Episodes = []moviego.Episode{
		{Name: "[1.7GB] 4KXIN E12.mkv", URL: "https://example.com/12"},
		{Name: "[1.7GB] 4KXIN E11.mkv", URL: "https://example.com/11"},
		{Name: "[1.7GB] 4KXIN E11.mkv", URL: "https://example.com/11b"},
		{Name: "[1.7GB] 4KXIN E13.mkv", URL: "https://example.com/13"},
		{Name: "[1.7GB] 4KXIN E13.mkv", URL: "https://example.com/13b"},
	}
	a.detail.Set(ds)
	a.detailSource.Set(0)

	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	numberRe := regexp.MustCompile(`^第 (\d+) 集$`)
	numbers := func() []string {
		var out []string
		for _, text := range tt.Texts() {
			if m := numberRe.FindStringSubmatch(text); m != nil {
				out = append(out, m[1])
			}
		}
		return out
	}
	tt.Frame()
	if !tt.HasExactText("共 3 集") {
		t.Fatalf("deduped episode count missing: %v", tt.Texts())
	}
	if got := fmt.Sprint(numbers()); got != "[11 12 13]" {
		t.Fatalf("ascending card order = %s, want [11 12 13]", got)
	}
	a.episodeDesc.Set(true)
	tt.Frame()
	if got := fmt.Sprint(numbers()); got != "[13 12 11]" {
		t.Fatalf("descending card order = %s, want [13 12 11]", got)
	}
}

func TestEpisodeOrderByNumber(t *testing.T) {
	var eps []moviego.Episode
	for i := 11; i <= 30; i++ {
		eps = append(eps, moviego.Episode{
			Name: fmt.Sprintf("[1.74GB] 4KXIN E%02d.mkv", i),
			URL:  fmt.Sprintf("https://example.com/%d", i),
		})
	}
	for i := 1; i <= 10; i++ {
		eps = append(eps, moviego.Episode{
			Name: fmt.Sprintf("[0.9GB] 4KXIN E%02d.mkv", i),
			URL:  fmt.Sprintf("https://example.com/%d", i),
		})
	}
	eps = append(eps, moviego.Episode{Name: "番外", URL: "https://example.com/sp"})

	asc := episodeOrder(eps, "嫁金钗", -1, false)
	if len(asc) != len(eps) {
		t.Fatalf("asc order length = %d, want %d", len(asc), len(eps))
	}
	for i := 0; i < 30; i++ {
		if got := episodeDisplayNumber(eps[asc[i]].Name, "嫁金钗", asc[i]); got != i+1 {
			t.Fatalf("asc[%d] = episode %d, want %d", i, got, i+1)
		}
	}
	if eps[asc[30]].Name != "番外" {
		t.Fatalf("asc trailing = %q, want 番外", eps[asc[30]].Name)
	}

	desc := episodeOrder(eps, "嫁金钗", -1, true)
	for i := 0; i < 30; i++ {
		if got := episodeDisplayNumber(eps[desc[i]].Name, "嫁金钗", desc[i]); got != 30-i {
			t.Fatalf("desc[%d] = episode %d, want %d", i, got, 30-i)
		}
	}
	if eps[desc[30]].Name != "番外" {
		t.Fatalf("desc trailing = %q, want 番外", eps[desc[30]].Name)
	}

	rawE10 := 29 // E10 sits at the end of the raw source list
	next, ok := adjacentEpisode(eps, "嫁金钗", rawE10, 1)
	if !ok || episodeDisplayNumber(eps[next].Name, "嫁金钗", next) != 11 {
		t.Fatalf("next after E10 = (%d, %v), want episode 11", next, ok)
	}
	prev, ok := adjacentEpisode(eps, "嫁金钗", 0, -1)
	if !ok || episodeDisplayNumber(eps[prev].Name, "嫁金钗", prev) != 10 {
		t.Fatalf("previous before E11 = (%d, %v), want episode 10", prev, ok)
	}
	if _, ok := adjacentEpisode(eps, "嫁金钗", rawE10-10, 1); ok {
		t.Fatal("expected no next after the last numbered episode")
	}
}

func TestEpisodeOrderDedupesNumbers(t *testing.T) {
	var eps []moviego.Episode
	// 瓜子-style line: every episode appears several times, then out of order.
	for i := 1; i <= 3; i++ {
		for ep := 3; ep >= 1; ep-- {
			eps = append(eps, moviego.Episode{
				Name: fmt.Sprintf("第%d集", ep),
				URL:  fmt.Sprintf("https://example.com/%d", ep),
			})
		}
	}
	eps = append(eps, moviego.Episode{Name: "番外", URL: "https://example.com/sp"})
	if got := len(episodeOrder(eps, "嫁金钗", -1, false)); got != 4 {
		t.Fatalf("deduped order length = %d, want 4 (3 episodes + extra)", got)
	}
	order := episodeOrder(eps, "嫁金钗", -1, false)
	for i := 0; i < 3; i++ {
		if got := episodeDisplayNumber(eps[order[i]].Name, "嫁金钗", order[i]); got != i+1 {
			t.Fatalf("order[%d] = episode %d, want %d", i, got, i+1)
		}
	}
	// The saved history entry is preferred among duplicates of the same number.
	preferred := 5 // second copy of 第1集
	order = episodeOrder(eps, "嫁金钗", preferred, false)
	if order[0] != preferred {
		t.Fatalf("preferred duplicate kept index %d, want %d", order[0], preferred)
	}
}

func TestDetailSynopsisPrefersMetadataOverPlaceholder(t *testing.T) {
	item := moviego.VodItem{ID: "1", Name: "嫁金钗", Content: "内详"}
	det := &moviego.VodDetail{Item: item, Content: "内详"}
	d := &detailState{Vod: item, Detail: det}
	if got := detailSynopsis(d); got != "" {
		t.Fatalf("placeholder synopsis = %q, want empty", got)
	}
	d.TMDB = &tmdb.Detail{Overview: "TMDB 简介"}
	if got := detailSynopsis(d); got != "TMDB 简介" {
		t.Fatalf("TMDB priority = %q, want TMDB 简介", got)
	}
	d.TMDB = &tmdb.Detail{}
	d.Meta = &doubanmeta.Detail{Overview: "豆瓣简介"}
	if got := detailSynopsis(d); got != "豆瓣简介" {
		t.Fatalf("Douban fallback = %q, want 豆瓣简介", got)
	}
	d.Meta = nil
	det.Content = "站点简介"
	det.Item.Content = "站点简介"
	if got := detailSynopsis(d); got != "站点简介" {
		t.Fatalf("site synopsis = %q, want 站点简介", got)
	}
}

func TestPlanLineCandidatesMatchesEpisodeNumber(t *testing.T) {
	var cms []moviego.Episode
	for i := 1; i <= 12; i++ {
		cms = append(cms, moviego.Episode{Name: fmt.Sprintf("第%d集", i), URL: fmt.Sprintf("https://cms/%d", i)})
	}
	sources := []moviego.PlaySource{
		{Flag: "netdisk1", FlagName: "夸父原1", Episodes: []moviego.Episode{
			{Name: "[1.74GB] 4KXIN E11.mkv", URL: "https://disk/11"},
			{Name: "[1.74GB] 4KXIN E12.mkv", URL: "https://disk/12"},
		}},
		{Flag: "line2", FlagName: "夸父智1", Episodes: cms},
		{Flag: "empty", FlagName: "空线路"},
		{Flag: "dup", FlagName: "同地址线路", Episodes: []moviego.Episode{
			{Name: "第11集", URL: "https://disk/11"},
		}},
	}
	tried := map[string]bool{lineKey(0, sources[0]): true}
	got := planLineCandidates(sources, "嫁金钗", 0, 0, tried, 2)
	if len(got) != 1 {
		t.Fatalf("candidates = %+v, want exactly line 2", got)
	}
	if got[0].sourceIdx != 1 || got[0].episodeIdx != 10 {
		t.Fatalf("candidate = %+v, want source 1 episode index 10 (第11集)", got[0])
	}

	// Unnumbered entries fall back to the same source position.
	plain := []moviego.PlaySource{
		{Flag: "a", Episodes: []moviego.Episode{{Name: "正片", URL: "https://a/1"}}},
		{Flag: "b", Episodes: []moviego.Episode{{Name: "HD", URL: "https://b/1"}}},
	}
	if c := planLineCandidates(plain, "电影", 0, 0, nil, 1); len(c) != 1 || c[0].episodeIdx != 0 {
		t.Fatalf("plain candidate = %+v, want same index 0", c)
	}
}

func TestDefaultSourceIndexSkipsFailedAndEmpty(t *testing.T) {
	sources := []moviego.PlaySource{
		{Flag: "empty"},
		{Flag: "bad", Episodes: []moviego.Episode{{Name: "第1集", URL: "u1"}}},
		{Flag: "good", Episodes: []moviego.Episode{{Name: "第1集", URL: "u2"}}},
	}
	failed := map[string]bool{lineKey(1, sources[1]): true}
	if got := defaultSourceIndex(sources, 1, failed); got != 2 {
		t.Fatalf("defaultSourceIndex = %d, want 2", got)
	}
	if got := defaultSourceIndex(sources, -1, nil); got != 1 {
		t.Fatalf("defaultSourceIndex without failures = %d, want 1", got)
	}
}

func TestClassifyPlaybackFailure(t *testing.T) {
	cases := []struct {
		raw  string
		want playbackFailureKind
	}{
		{"HTTP error 403 Forbidden", failurePermanent},
		{"Failed to open https://example.com/v.mkv", failurePermanent},
		{"Failed to recognize file format.", failurePermanent},
		{"播放启动超时", failurePermanent},
		{"Connection timed out", failureTransient},
		{"stream ends prematurely", failureTransient},
		{"", failureUnknown},
		{"something odd happened", failureUnknown},
	}
	for _, tc := range cases {
		if got := classifyPlaybackFailure(tc.raw); got != tc.want {
			t.Errorf("classifyPlaybackFailure(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestIsExpiredPlaybackError(t *testing.T) {
	cases := map[string]bool{
		"HTTP error 403 Forbidden":        true,
		"HTTP/1.1 410 Gone":               true,
		"Server returned 403 Forbidden":   true,
		"status code: 410":                true,
		"Connection timed out":            false,
		"播放出错：403":                        false,
		"Failed to recognize file format": false,
	}
	for raw, want := range cases {
		if got := isExpiredPlaybackError(raw); got != want {
			t.Errorf("isExpiredPlaybackError(%q) = %v, want %v", raw, got, want)
		}
	}
}
