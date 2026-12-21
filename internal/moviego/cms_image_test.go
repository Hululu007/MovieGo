package moviego

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolvePicKeepsSuffix(t *testing.T) {
	got := resolvePic("/upload/a.jpg@Referer=https://site.example/", "https://api.example.com/vod/")
	want := "https://api.example.com/upload/a.jpg@Referer=https://site.example/"
	if got != want {
		t.Fatalf("resolvePic = %q, want %q", got, want)
	}
}

func TestCMSXMLPageResolvesRelativePic(t *testing.T) {
	body := []byte(`<rss><list page="1" pagecount="1"><video><id>1</id><name>A</name><pic>/upload/a.jpg</pic></video></list></rss>`)
	pr, ok := parseXMLPage(body, Site{}, "https://api.example.com/vod/")
	if !ok || len(pr.List) != 1 {
		t.Fatalf("ok=%v list=%d", ok, len(pr.List))
	}
	if pr.List[0].Pic != "https://api.example.com/upload/a.jpg" {
		t.Fatalf("Pic = %q", pr.List[0].Pic)
	}
}

func TestCMSSearchFillsMissingPics(t *testing.T) {
	var detailCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if q.Get("ac") == "detail" && q.Get("ids") == "1,2" {
			detailCalled = true
			_, _ = fmt.Fprint(w, `{"list":[{"vod_id":"1","vod_name":"A","vod_pic":"/upload/a.jpg"},{"vod_id":"2","vod_name":"B","vod_pic":"/upload/b.jpg"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"list":[{"vod_id":"1","vod_name":"A"},{"vod_id":"2","vod_name":"B"}]}`)
	}))
	defer srv.Close()

	// Answer the detail fetch regardless of parameter order.
	c := NewCMS()
	site := Site{Key: "s", Name: "S", Type: 1, API: srv.URL + "/api.php/provide/vod/"}
	pr, err := c.Search(context.Background(), site, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !detailCalled {
		t.Fatalf("detail request was not made")
	}
	if len(pr.List) != 2 {
		t.Fatalf("list = %d", len(pr.List))
	}
	if pr.List[0].Pic != srv.URL+"/upload/a.jpg" || pr.List[1].Pic != srv.URL+"/upload/b.jpg" {
		t.Fatalf("pics = %q, %q", pr.List[0].Pic, pr.List[1].Pic)
	}
}
