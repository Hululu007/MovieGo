package doubanmeta

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(srv *httptest.Server) *Client {
	return &Client{http: srv.Client(), base: srv.URL, cache: map[string]cacheEntry{}, now: time.Now}
}

func TestCollectionParsesBillboardItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/subject_collection/movie_showing/items" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("count") != "10" || r.URL.Query().Get("start") != "0" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"subject_collection_items":[
			{"id":"1","title":"悲惨世界","year":"2026","rating":{"value":8.4,"count":120,"max":10},
			 "cover":{"url":"https://img9.doubanio.com/cover1.jpg"},
			 "card_subtitle":"2026 / 法国 / 剧情"},
			{"id":"2","title":"无封面","year":"2025","rating":{"value":7.0,"count":10,"max":10}},
			{"id":"3","title":"云初令","year":"2026","rating":{"value":7.7,"count":90,"max":10},
			 "pic":{"large":"https://img9.doubanio.com/cover3.jpg"},"episodes_info":"更新至第9集"},
			{"id":"4","title":"悲惨世界","year":"2026","rating":{"value":8.4,"count":120,"max":10},
			 "cover":{"url":"https://img9.doubanio.com/cover4.jpg"}}
		],"total":33}`)
	}))
	defer srv.Close()

	items, total, err := newTestClient(srv).Collection(context.Background(), CollectionMovieShowing, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 33 || len(items) != 2 {
		t.Fatalf("total=%d items=%d", total, len(items))
	}
	first := items[0]
	if first.ID != "1" || first.Title != "悲惨世界" || first.Year != "2026" || first.Cover != "https://img9.doubanio.com/cover1.jpg" {
		t.Fatalf("first = %+v", first)
	}
	if !first.HasRating || first.Rating != 8.4 || first.Note != "2026 / 法国" {
		t.Fatalf("rating/note = %+v", first)
	}
	if items[1].Cover != "https://img9.doubanio.com/cover3.jpg" || items[1].Note != "更新至第9集" {
		t.Fatalf("second = %+v", items[1])
	}
}
func TestHotCommentsParsesReviews(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/1/interests" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("order_by") != "hot" || r.URL.Query().Get("count") != "5" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"interests":[
			{"id":"a","comment":" 好看 ","user":{"name":"小明"},"rating":{"value":5},"vote_count":12},
			{"id":"a","comment":"重复","user":{"name":"小红"},"rating":{"value":4},"vote_count":1},
			{"id":"b","comment":"","user":{"name":"空"}},
			{"id":"c","comment":"无评分","user":{},"rating":{"value":9},"vote_count":-3}
		]}`)
	}))
	defer srv.Close()

	rows, err := newTestClient(srv).HotComments(context.Background(), "movie", "1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Author != "小明" || rows[0].Text != "好看" || rows[0].Stars != 5 || rows[0].Votes != 12 {
		t.Fatalf("first = %+v", rows[0])
	}
	if rows[1].Author != "豆瓣用户" || rows[1].Stars != 0 || rows[1].Votes != 0 {
		t.Fatalf("second = %+v", rows[1])
	}
}

func TestPhotosKeepsWideDoubanPictures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/1/photos" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("type") != "S" || r.URL.Query().Get("items_only") != "1" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"photos":[
			{"id":"1","photo_type":"still","image":{"large":{"url":"https://img1.doubanio.com/wide.jpg","width":1600,"height":900}}},
			{"id":"2","photo_type":"still","image":{"large":{"url":"https://img1.doubanio.com/small.jpg","width":320,"height":180}}},
			{"id":"3","photo_type":"still","image":{"large":{"url":"https://img1.doubanio.com/tall.jpg","width":900,"height":1400}}},
			{"id":"4","photo_type":"still","image":{"large":{"url":"https://example.com/other.jpg","width":1600,"height":900}}}
		],"total":4}`)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	photos, err := c.Photos(context.Background(), "movie", "1", "S", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) != 1 || photos[0].URL != "https://img1.doubanio.com/wide.jpg" {
		t.Fatalf("photos = %+v", photos)
	}
	if still := c.Still(context.Background(), "1"); still != "https://img1.doubanio.com/wide.jpg" {
		t.Fatalf("still = %q", still)
	}
}

func TestHighResPosterSwapsThumbnailPath(t *testing.T) {
	in := "https://img9.doubanio.com/view/photo/s_ratio_poster/public/p123.jpg"
	want := "https://img9.doubanio.com/view/photo/raw/public/p123.jpg"
	if got := HighResPoster(in); got != want {
		t.Fatalf("HighResPoster = %q, want %q", got, want)
	}
	if got := HighResPoster("https://example.com/a.jpg"); got != "https://example.com/a.jpg" {
		t.Fatalf("unrelated URL changed: %q", got)
	}
}
