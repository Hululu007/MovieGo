package doubanmeta

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSearchKeyword(t *testing.T) {
	cases := map[string]string{
		"陈情令":      "陈情令",
		"庆余年 第二季":  "庆余年",
		"繁花（2023）": "繁花",
		"某剧【特别版】":  "某剧",
		"  三体  ":   "三体",
	}
	for in, want := range cases {
		if got := SearchKeyword(in); got != want {
			t.Errorf("SearchKeyword(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupEnrichesFromDoubanAPI(t *testing.T) {
	var sawSearchQuery, sawUA, sawReferer bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == browserUserAgent {
			sawUA = true
		}
		if r.Header.Get("Referer") == "https://m.douban.com/" {
			sawReferer = true
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/subjects":
			if r.URL.Query().Get("q") == "陈情令" {
				sawSearchQuery = true
			}
			_, _ = io.WriteString(w, `{"subjects":{"items":[
				{"target_type":"tv","target_id":"27195020","target":{"id":"27195020","title":"陈情令","year":"2019","cover_url":"https://img9.doubanio.com/view/photo/m_ratio_poster/public/p2563766934.jpg","rating":{"value":7.7,"count":1849531,"max":10}}}
			]}}`)
		case "/tv/27195020":
			_, _ = io.WriteString(w, `{"id":"27195020","type":"tv","title":"陈情令","year":"2019","intro":"十六年前，天下五分……","genres":["剧情","古装"],"countries":["中国大陆"],"languages":["汉语普通话"],"cover_url":"https://img9.doubanio.com/view/photo/m/public/p2563766934.jpg","rating":{"value":7.7,"count":1849531,"max":10},"directors":[{"name":"郑伟文"},{"name":"陈家霖"}],"actors":[{"name":"肖战"}]}`)
		case "/tv/27195020/celebrities":
			_, _ = io.WriteString(w, `{"directors":[{"name":"郑伟文"}],"actors":[
				{"id":"1350001","name":"肖战","character":"饰 魏无羡","avatar":{"large":"https://img3.doubanio.com/personage/xiao.jpg"}},
				{"id":"1350002","name":"王一博","character":"饰 蓝忘机","avatar":{"normal":"https://img3.doubanio.com/personage/wang.jpg"}},
				{"name":"肖战","character":"饰 魏无羡","avatar":{}}
			]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{
		http:  &http.Client{Timeout: 5 * time.Second},
		base:  srv.URL,
		cache: map[string]cacheEntry{},
		now:   time.Now,
	}
	detail, err := c.Lookup(context.Background(), Query{Title: "陈情令（2019）", Year: "2019", TypeName: "国产剧"})
	if err != nil {
		t.Fatal(err)
	}
	if detail == nil {
		t.Fatal("nil detail")
	}
	if !sawSearchQuery || !sawUA || !sawReferer {
		t.Fatalf("request checks: query=%v ua=%v referer=%v", sawSearchQuery, sawUA, sawReferer)
	}
	if detail.ID != "27195020" || detail.Kind != "tv" || detail.KindLabel() != "剧集" {
		t.Fatalf("identity = %+v", detail)
	}
	if detail.Overview == "" || detail.Cover == "" || !detail.HasRating || detail.Rating != 7.7 {
		t.Fatalf("metadata = %+v", detail)
	}
	if len(detail.Genres) != 2 || len(detail.Countries) != 1 || len(detail.Directors) != 1 {
		t.Fatalf("genres/countries/directors = %v %v %v", detail.Genres, detail.Countries, detail.Directors)
	}
	if len(detail.Cast) != 2 {
		t.Fatalf("cast = %+v", detail.Cast)
	}
	if detail.Cast[0].ID != "1350001" || detail.Cast[0].Name != "肖战" || detail.Cast[0].Role != "魏无羡" || detail.Cast[0].Portrait == "" {
		t.Fatalf("cast[0] = %+v", detail.Cast[0])
	}
	if detail.Cast[1].Portrait == "" {
		t.Fatalf("cast[1] portrait missing: %+v", detail.Cast[1])
	}
	// Second lookup must use the cache and not hit the server.
	srv.Close()
	cached, err := c.Lookup(context.Background(), Query{Title: "陈情令", Year: "2019", TypeName: "剧集"})
	if err != nil || cached == nil || cached.ID != detail.ID {
		t.Fatalf("cached lookup = %+v, err=%v", cached, err)
	}
}

func TestLookupRejectsMismatchedTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/search/subjects") {
			_, _ = io.WriteString(w, `{"subjects":{"items":[{"target_type":"movie","target":{"id":"1","title":"别的片","year":"2020"}}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"1","type":"movie","title":"别的片","year":"2020"}`)
	}))
	defer srv.Close()
	c := &Client{http: srv.Client(), base: srv.URL, cache: map[string]cacheEntry{}, now: time.Now}
	detail, err := c.Lookup(context.Background(), Query{Title: "陈情令"})
	if err != nil || detail != nil {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
}
