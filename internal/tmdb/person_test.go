package tmdb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPersonProfileFromTMDBAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/person/192" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{
			"id": 192,
			"name": "摩根·弗里曼",
			"also_known_as": ["Morgan Porterfield Freeman Jr."],
			"biography": "美国演员。",
			"birthday": "1937-06-01",
			"deathday": null,
			"gender": 2,
			"place_of_birth": "Memphis, Tennessee, USA",
			"known_for_department": "Acting",
			"profile_path": "/jPsLqiYGSofU4s6BjrxnefMfabb.jpg",
			"combined_credits": {"cast": [
				{"id": 33, "media_type": "movie", "title": "不可饶恕", "character": "Ned", "poster_path": "/a.jpg", "release_date": "1992-08-07", "popularity": 9.0, "vote_average": 7.9, "vote_count": 100},
				{"id": 70, "media_type": "movie", "title": "百万美元宝贝", "character": "Eddie", "poster_path": "/b.jpg", "release_date": "2004-12-05", "popularity": 7.0, "vote_average": 8.0, "vote_count": 200},
				{"id": 33, "media_type": "movie", "title": "不可饶恕", "character": "Ned", "poster_path": "/a.jpg", "release_date": "1992-08-07", "popularity": 1.0}
			]}
		}`)
	}))
	defer srv.Close()

	c := &Client{
		http:   &http.Client{Timeout: 5 * time.Second},
		base:   srv.URL,
		key:    "test-key",
		now:    time.Now,
		cache:  map[string]cacheEntry{},
		seSon:  map[string]seasonEntry{},
		people: map[int]personEntry{},
	}
	pd, err := c.Person(context.Background(), 192)
	if err != nil || pd == nil {
		t.Fatalf("pd=%+v err=%v", pd, err)
	}
	if pd.Name != "摩根·弗里曼" || pd.Birthday != "1937-06-01" || pd.Gender != 2 || pd.PlaceOfBirth != "Memphis, Tennessee, USA" {
		t.Fatalf("profile = %+v", pd)
	}
	if pd.Biography != "美国演员。" || len(pd.AlsoKnownAs) != 1 || pd.Department != "Acting" {
		t.Fatalf("bio/aliases/department = %+v", pd)
	}
	if pd.Profile != imageBaseURL+"/w342/jPsLqiYGSofU4s6BjrxnefMfabb.jpg" {
		t.Fatalf("profile = %q", pd.Profile)
	}
	if len(pd.Works) != 2 {
		t.Fatalf("works = %+v", pd.Works)
	}
	if pd.Works[0].ID != 33 || pd.Works[0].Title != "不可饶恕" || pd.Works[0].Year != "1992" || pd.Works[0].Poster != imageBaseURL+"/w185/a.jpg" {
		t.Fatalf("works[0] = %+v", pd.Works[0])
	}
	if pd.Works[1].ID != 70 {
		t.Fatalf("works[1] = %+v", pd.Works[1])
	}
	// Cached: no further request.
	srv.Close()
	cached, err := c.Person(context.Background(), 192)
	if err != nil || cached == nil || cached.Name != pd.Name {
		t.Fatalf("cached = %+v, err=%v", cached, err)
	}
}
