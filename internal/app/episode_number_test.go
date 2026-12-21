package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
	"moviego/internal/tmdb"
)

func TestParseSourceEpisode(t *testing.T) {
	cases := []struct {
		label string
		title string
		want  parsedEpisode
	}{
		{label: "第 1 集", title: "星海彼岸", want: parsedEpisode{Number: 1}},
		{label: "第12集", title: "嫁金钗", want: parsedEpisode{Number: 12}},
		{label: "第十二集", title: "嫁金钗", want: parsedEpisode{Number: 12}},
		{label: "第二十三话", title: "某剧", want: parsedEpisode{Number: 23}},
		{label: "S02E03", title: "某剧", want: parsedEpisode{Number: 3}},
		{label: "EP05", title: "某剧", want: parsedEpisode{Number: 5}},
		{label: "[1.74GB] 4KXIN E11.mkv", title: "嫁金钗", want: parsedEpisode{Number: 11}},
		{label: "[1.74GB] 4KXIN E12.mkv", title: "嫁金钗", want: parsedEpisode{Number: 12}},
		{label: "醉梦.2026.E03.1080p.mkv", title: "醉梦", want: parsedEpisode{Number: 3}},
		{label: "12.mp4", title: "某剧", want: parsedEpisode{Number: 12}},
		{label: "[05]", title: "某剧", want: parsedEpisode{Number: 5}},
		{label: "流浪地球2.mp4", title: "流浪地球2", want: parsedEpisode{}},
		{label: "番外", title: "某剧", want: parsedEpisode{Extra: true}},
		{label: "预告01", title: "某剧", want: parsedEpisode{Extra: true}},
		{label: "第01-02集", title: "某剧", want: parsedEpisode{Extra: true}},
		{label: "第1集 第2集", title: "某剧", want: parsedEpisode{Extra: true}},
		{label: "HD中字", title: "某电影", want: parsedEpisode{}},
		{label: "正片", title: "某电影", want: parsedEpisode{Extra: true}},
	}
	for _, tc := range cases {
		if got := parseSourceEpisode(tc.label, tc.title); got != tc.want {
			t.Errorf("parseSourceEpisode(%q, %q) = %+v, want %+v", tc.label, tc.title, got, tc.want)
		}
	}
}

func TestParseChineseNumber(t *testing.T) {
	cases := map[string]int{
		"12": 12, "十": 10, "十二": 12, "二十": 20, "二十三": 23,
		"一百零五": 105, "两": 2, "零": 0, "abc": 0,
	}
	for raw, want := range cases {
		if got := parseChineseNumber(raw); got != want {
			t.Errorf("parseChineseNumber(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestSourceEpisodeMatchUsesLabelNumber(t *testing.T) {
	td := &tmdb.Detail{Episodes: map[int]tmdb.Episode{
		11: {Number: 11, Name: "第十一集", Still: "https://img/11.jpg"},
		12: {Number: 12, Name: "第十二集", Still: "https://img/12.jpg"},
	}}
	number, ep, ok := sourceEpisodeMatch(td, "[1.74GB] 4KXIN E12.mkv", "嫁金钗", 1)
	if !ok || number != 12 || ep.Name != "第十二集" {
		t.Fatalf("match E12 = (%d, %+v, %v), want TMDB episode 12", number, ep, ok)
	}
	// A numbered label missing from TMDB must not fall back to its position.
	number, _, ok = sourceEpisodeMatch(td, "第 2 集", "嫁金钗", 1)
	if ok || number != 2 {
		t.Fatalf("match 第 2 集 = (%d, %v), want unnumbered fallback without metadata", number, ok)
	}
	number, _, ok = sourceEpisodeMatch(td, "番外", "嫁金钗", 0)
	if ok || number != 1 {
		t.Fatalf("match 番外 = (%d, %v), want fallback position 1 without metadata", number, ok)
	}
}

func TestDetailEpisodeCardsMapByEpisodeNumber(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	a.prevRoute.Set(routeHome)
	ds := demoDetail()
	ds.Vod.Name = "嫁金钗"
	ds.Detail.Item.Name = "嫁金钗"
	ds.Detail.Sources[0].Episodes = []moviego.Episode{
		{Name: "[1.74GB] 4KXIN E11.mkv", URL: "https://example.com/11"},
		{Name: "[1.74GB] 4KXIN E12.mkv", URL: "https://example.com/12"},
	}
	ds.TMDB = &tmdb.Detail{Episodes: map[int]tmdb.Episode{
		11: {Number: 11, Name: "第十一集标题"},
		12: {Number: 12, Name: "第十二集标题"},
	}}
	a.detail.Set(ds)
	a.detailSource.Set(0)

	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	for _, want := range []string{"第 11 集", "第 12 集", "第十一集标题", "第十二集标题"} {
		if !tt.HasExactText(want) {
			t.Fatalf("detail cards missing %q: %v", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{"第 1 集", "第 2 集"} {
		if tt.HasExactText(unwanted) {
			t.Fatalf("detail cards still show positional label %q: %v", unwanted, tt.Texts())
		}
	}
}
