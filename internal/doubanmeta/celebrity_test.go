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

func TestCelebrityProfileFromDoubanAPI(t *testing.T) {
	var sawWorks bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/celebrity/1054521":
			_, _ = io.WriteString(w, `{"id":"27260288","title":"蒂姆·罗宾斯","latin_title":"Tim Robbins","cover":{"large":{"url":"https://img9.doubanio.com/view/celebrity/l/public/p17525.jpg"}},"extra":{"short_info":"演员 导演 / 肖申克的救赎","info":[["性别","男"],["出生日期","1958年10月16日"],["出生地","美国,加利福尼亚州"]]}}`)
		case "/celebrity/1054521/works":
			sawWorks = true
			_, _ = io.WriteString(w, `{"works":[{"roles":["演员 (饰 安迪·杜佛兰 Andy Dufresne)"],"work":{"id":"1292052","title":"肖申克的救赎","year":"1994","pic":{"large":"https://img3.doubanio.com/view/photo/m_ratio_poster/public/p2936346968.jpg"},"rating":{"value":9.7,"count":3374984,"max":10}}}]}`)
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
	celeb, err := c.Celebrity(context.Background(), "1054521")
	if err != nil || celeb == nil {
		t.Fatalf("celeb=%+v err=%v", celeb, err)
	}
	if !sawWorks {
		t.Fatal("works endpoint was not requested")
	}
	if celeb.Name != "蒂姆·罗宾斯" || celeb.LatinName != "Tim Robbins" || !strings.Contains(celeb.Portrait, "p17525") {
		t.Fatalf("identity = %+v", celeb)
	}
	if len(celeb.Facts) != 3 || celeb.Facts[1].Label != "出生日期" || celeb.Facts[1].Value != "1958年10月16日" {
		t.Fatalf("facts = %+v", celeb.Facts)
	}
	if len(celeb.Works) != 1 {
		t.Fatalf("works = %+v", celeb.Works)
	}
	w := celeb.Works[0]
	if w.Title != "肖申克的救赎" || w.Year != "1994" || w.Role != "安迪·杜佛兰 Andy Dufresne" || w.Rating != 9.7 || !strings.Contains(w.Poster, "p2936346968") {
		t.Fatalf("work = %+v", w)
	}
	// The cached profile answers without another request.
	srv.Close()
	cached, err := c.Celebrity(context.Background(), "1054521")
	if err != nil || cached == nil || cached.Name != celeb.Name {
		t.Fatalf("cached = %+v, err=%v", cached, err)
	}
}
