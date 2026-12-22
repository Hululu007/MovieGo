package danmaku

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseComments(t *testing.T) {
	body := `{"count":7,"comments":[
		{"p":"4.2,1,16777215,[iqiyi]","m":"普通弹幕\u200a🔥7.1k"},
		{"p":"1.5,5,16711680,[bili]","m":"顶部"},
		{"p":"2.5,4,255,[bili]","m":"底部"},
		{"p":"3.5,1,123,123,0,0,0,0","m":"八段颜色在第四段"},
		{"p":"5.0,7,255,[bili]","m":"高级跳过"},
		{"p":"6.0,1,16777215,[bili]","m":"\u200b"},
		{"p":"bad,1,255,[bili]","m":"错误时间"},
		{"p":"7.0,1,-5,[bili]","m":"负数颜色"}
	]}`
	track, err := ParseComments([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(track.Items) != 5 {
		t.Fatalf("got %d items, want 5: %+v", len(track.Items), track.Items)
	}
	// Sorted by time.
	wantTimes := []float64{1.5, 2.5, 3.5, 4.2, 7.0}
	for i, it := range track.Items {
		if it.Time != wantTimes[i] {
			t.Fatalf("item %d time = %v, want %v", i, it.Time, wantTimes[i])
		}
	}
	if track.Items[0].Mode != Top || track.Items[0].Color != 16711680 || track.Items[0].Text != "顶部" {
		t.Errorf("top item = %+v", track.Items[0])
	}
	if track.Items[1].Mode != Bottom || track.Items[1].Color != 255 {
		t.Errorf("bottom item = %+v", track.Items[1])
	}
	if track.Items[2].Color != 123 || track.Items[2].Mode != Scroll {
		t.Errorf("v2 item = %+v", track.Items[2])
	}
	if track.Items[3].Text != "普通弹幕" {
		t.Errorf("like tail not stripped: %q", track.Items[3].Text)
	}
	if track.Items[4].Color != 0xFFFFFF {
		t.Errorf("negative color = %#x, want white", track.Items[4].Color)
	}
}

func TestParseCommentsRejectsErrors(t *testing.T) {
	for _, body := range []string{
		`{"message":"Not found"}`,
		`{"errorCode":1,"comments":[]}`,
		`{"success":false,"comments":[]}`,
		`not json`,
	} {
		if _, err := ParseComments([]byte(body)); err == nil {
			t.Errorf("ParseComments(%s) succeeded, want error", body)
		}
	}
}

func TestParseCommentsAcceptsDirectArray(t *testing.T) {
	track, err := ParseComments([]byte(`[{"p":"1,1,255","m":"a"},{"p":"2,4,16777215","m":"b"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(track.Items) != 2 || track.Items[1].Mode != Bottom {
		t.Fatalf("items = %+v", track.Items)
	}
}

func TestParseEpisodeNumber(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"第 1 集", 1, true},
		{"第12集", 12, true},
		{"第十二集", 12, true},
		{"第二十三集", 23, true},
		{"第一百零一集", 101, true},
		{"S01E03", 3, true},
		{"s2e12", 12, true},
		{"EP07", 7, true},
		{"E08", 8, true},
		{"Episode 9", 9, true},
		{"[05]", 5, true},
		{"03", 3, true},
		{"HD", 0, false},
		{"正片", 0, false},
		{"1080P", 0, false},
		{"预告", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseEpisodeNumber(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseEpisodeNumber(%q) = (%d,%v), want (%d,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSelectCandidates(t *testing.T) {
	candidates := []Candidate{
		{Name: "星绽繁花(2026)【电视剧】from iqiyi - 【qiyi】 星绽繁花第1集", URL: "wrong-title"},
		{Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第2集 表面心连心", URL: "ep2"},
		{Name: "云初令(2025)【电视剧】from iqiyi - 【qiyi】 云初令第1集", URL: "wrong-year"},
		{Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集 云初进入大循环时代", URL: "ep1-iqiyi"},
		{Name: "云初令(2026)【电视剧】from 360 - 【qiyi】 第1集", URL: "ep1-360"},
		{Name: "流浪地球2(2023)【华语电影】from tencent - 【qq】 流浪地球2", URL: "movie"},
		{Name: "流浪地球2(2023)【电视剧】from tencent - 【qq】 流浪地球2 第2集", URL: "movie-series"},
	}
	series := Query{Name: "云初令", Year: "2026", SearchEpisode: "第1集", EpisodeNumber: 1}
	got := selectCandidates(series, candidates)
	if len(got) != 3 || got[0].URL != "ep1-iqiyi" || got[1].URL != "ep1-360" || got[2].URL != "wrong-year" {
		t.Fatalf("series matches = %+v", got)
	}

	movie := Query{Name: "流浪地球2", Year: "2023", IsMovie: true}
	got = selectCandidates(movie, candidates)
	if len(got) != 1 || got[0].URL != "movie" {
		t.Fatalf("movie matches = %+v", got)
	}

	// A mismatched source year is only a hint, not an exclusion.
	badYear := Query{Name: "云初令", Year: "2025", SearchEpisode: "第1集", EpisodeNumber: 1}
	got = selectCandidates(badYear, candidates)
	if len(got) != 3 || got[0].URL != "wrong-year" {
		t.Fatalf("year hint matches = %+v", got)
	}

	// A year in the title itself is authoritative.
	titled := Query{Name: "云初令 (2025)", SearchEpisode: "第1集", EpisodeNumber: 1}
	got = selectCandidates(titled, candidates)
	if len(got) != 1 || got[0].URL != "wrong-year" {
		t.Fatalf("title year matches = %+v", got)
	}
}

func TestClientLoadAndCache(t *testing.T) {
	var searchHits, commentHits atomic.Int32
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/danmaku", func(w http.ResponseWriter, r *http.Request) {
		searchHits.Add(1)
		if got := r.URL.Query().Get("name"); got != "云初令" {
			t.Errorf("name = %q", got)
		}
		if got := r.URL.Query().Get("episode"); got != "第1集" {
			t.Errorf("episode = %q", got)
		}
		_, _ = w.Write([]byte(`[
			{"name":"云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集","url":"` + srv.URL + `/api/v2/comment/1?format=xml"}
		]`))
	})
	mux.HandleFunc("/api/v2/comment/1", func(w http.ResponseWriter, r *http.Request) {
		commentHits.Add(1)
		if r.URL.Query().Get("format") != "json" {
			http.Error(w, "want json", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"count":2,"comments":[
			{"p":"1.0,1,16777215,[iqiyi]","m":"第一条"},
			{"p":"2.0,5,255,[iqiyi]","m":"顶部"}
		]}`))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	c := NewClientWithBase(srv.URL)
	q := Query{Name: "云初令", Year: "2026", Episode: "第 1 集", SearchEpisode: "第1集", EpisodeNumber: 1}
	first, err := c.Load(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Load(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("second Load did not return the cached track")
	}
	if searchHits.Load() != 1 || commentHits.Load() != 1 {
		t.Fatalf("hits: search=%d comment=%d, want 1 and 1", searchHits.Load(), commentHits.Load())
	}
	if len(first.Items) != 2 || first.Items[0].Text != "第一条" {
		t.Fatalf("track = %+v", first.Items)
	}
	if first.Candidate.URL == "" || first.Candidate.Name == "" {
		t.Fatalf("track candidate not recorded: %+v", first.Candidate)
	}

	// A base that already ends in /danmaku is used as is.
	c2 := NewClientWithBase(srv.URL + "/danmaku")
	if got := c2.searchEndpoint(); got != srv.URL+"/danmaku" {
		t.Fatalf("searchEndpoint = %q", got)
	}
}

func TestDescribeCandidate(t *testing.T) {
	series := DescribeCandidate(Candidate{
		Name: "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集 云初进入大循环时代",
		URL:  "https://example.com/api/v2/comment/10034?format=xml",
	})
	if series.Title != "云初令" || series.Year != "2026" || series.Episode != 1 || !series.HasEpisode {
		t.Fatalf("series info = %+v", series)
	}
	if series.Source != "iqiyi" || series.Platform != "qiyi" || series.ID != "10034" {
		t.Fatalf("series details = %+v", series)
	}
	movie := DescribeCandidate(Candidate{
		Name: "流浪地球2(2023)【电影】from tencent&bilibili&iqiyi - 【qq&bilibili&qiyi】 流浪地球2",
		URL:  "https://example.com/api/v2/comment/10033?format=xml",
	})
	if movie.Title != "流浪地球2" || movie.Year != "2023" || movie.HasEpisode {
		t.Fatalf("movie info = %+v", movie)
	}
	if movie.Source != "tencent&bilibili&iqiyi" || movie.Platform != "qq&bilibili&qiyi" || movie.ID != "10033" {
		t.Fatalf("movie details = %+v", movie)
	}
	plain := DescribeCandidate(Candidate{Name: "某剧 - 第2集", URL: "https://example.com/comment/5"})
	if plain.Title != "某剧" || plain.Episode != 2 || !plain.HasEpisode {
		t.Fatalf("plain info = %+v", plain)
	}
}

func TestLoadCandidate(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("format") != "json" {
			http.Error(w, "want json", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"comments":[{"p":"1.5,1,255","m":"手动选择"}]}`))
	}))
	defer srv.Close()
	cand := Candidate{Name: "某剧 第1集", URL: srv.URL + "/api/v2/comment/7?format=xml"}
	c := NewClientWithBase(srv.URL)
	first, err := c.LoadCandidate(context.Background(), cand)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.Items[0].Text != "手动选择" {
		t.Fatalf("track = %+v", first.Items)
	}
	if first.Candidate.URL != cand.URL || first.Candidate.Name != cand.Name {
		t.Fatalf("candidate = %+v", first.Candidate)
	}
	second, err := c.LoadCandidate(context.Background(), cand)
	if err != nil {
		t.Fatal(err)
	}
	if second != first || hits.Load() != 1 {
		t.Fatalf("cache miss: hits=%d", hits.Load())
	}
	if _, err := c.LoadCandidate(context.Background(), Candidate{URL: "ftp://example.com/x"}); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("invalid url err = %v", err)
	}
}

func TestClientLoadNotFound(t *testing.T) {
	var commentHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/danmaku" {
			_, _ = w.Write([]byte(`[{"name":"别的剧(2026)【电视剧】别的剧第1集","url":"http://` + strings.TrimPrefix(r.Host, "http://") + `/comment"}]`))
			return
		}
		commentHits.Add(1)
		_, _ = w.Write([]byte(`{"comments":[{"p":"1,1,255","m":"x"}]}`))
	}))
	defer srv.Close()

	c := NewClientWithBase(srv.URL)
	_, err := c.Load(context.Background(), Query{Name: "云初令", SearchEpisode: "第1集", EpisodeNumber: 1})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if commentHits.Load() != 0 {
		t.Fatalf("fetched comments for a non-matching candidate")
	}
}
