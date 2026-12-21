package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"moviego/internal/posterurl"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPosterTransportFallbackAndHeaders(t *testing.T) {
	wantPNG := testPNG(t)
	var gotHeaders http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/relay":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html>blocked</html>")
		case "/img.png":
			gotHeaders = r.Header.Clone()
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(wantPNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	relay := srv.URL + "/relay?url=" + url.QueryEscape(srv.URL+"/img.png")
	src := posterurl.Parse(relay + "@Referer=https://site.example/@User-Agent=Custom UA")
	if src.FallbackURL != srv.URL+"/img.png" {
		t.Fatalf("fallback = %q", src.FallbackURL)
	}
	posterSources.put(src)

	req, err := http.NewRequest(http.MethodGet, src.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := &posterTransport{base: http.DefaultTransport}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, wantPNG) {
		t.Fatalf("status=%d len=%d", resp.StatusCode, len(got))
	}
	if gotHeaders.Get("Referer") != "https://site.example/" {
		t.Fatalf("Referer = %q", gotHeaders.Get("Referer"))
	}
	if gotHeaders.Get("User-Agent") != "Custom UA" {
		t.Fatalf("User-Agent = %q", gotHeaders.Get("User-Agent"))
	}
}

func TestPreparePosterHeaders(t *testing.T) {
	u, _ := url.Parse("https://img1.doubanio.com/view/photo.jpg")
	req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
	preparePosterRequest(req, u, nil)
	if got := req.Header.Get("User-Agent"); got != posterUserAgent {
		t.Fatalf("User-Agent = %q", got)
	}
	if got := req.Header.Get("Referer"); got != doubanReferer {
		t.Fatalf("Referer = %q", got)
	}
	if got := req.Header.Get("Accept"); got != posterAccept {
		t.Fatalf("Accept = %q", got)
	}
}

func TestPreparePosterHeadersKeepsExplicitReferer(t *testing.T) {
	u, _ := url.Parse("https://img.example.com/a.jpg")
	req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
	preparePosterRequest(req, u, map[string]string{"Referer": "https://site.example/", "User-Agent": "Suffix UA"})
	if got := req.Header.Get("Referer"); got != "https://site.example/" {
		t.Fatalf("Referer = %q", got)
	}
	if got := req.Header.Get("User-Agent"); got != "Suffix UA" {
		t.Fatalf("User-Agent = %q", got)
	}
}

func TestPosterHostBreakerSkipsDownHost(t *testing.T) {
	wantPNG := testPNG(t)
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(wantPNG)
	}))
	defer srv.Close()

	host := posterHostOf(srv.URL)
	posterHosts.fail(host)
	defer posterHosts.ok(host)
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/a.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := &posterTransport{base: http.DefaultTransport}
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatal("request to a host in cooldown should fail fast")
	}
	if hits != 0 {
		t.Fatalf("down host was still contacted %d times", hits)
	}
	posterHosts.ok(host)
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip after cooldown reset: %v", err)
	}
	resp.Body.Close()
	if hits != 1 {
		t.Fatalf("host hits = %d, want 1", hits)
	}
}

func TestDoubanMirrorAttempts(t *testing.T) {
	src := posterurl.Parse("https://img9.doubanio.com/view/photo/s_ratio_poster/public/p1.jpg@Referer=https://api.douban.com/")
	attempts := posterAttemptsFor(src)
	if len(attempts) < 4 {
		t.Fatalf("attempts = %d", len(attempts))
	}
	if attempts[0].url != "https://img9.doubanio.com/view/photo/s_ratio_poster/public/p1.jpg" {
		t.Fatalf("first = %q", attempts[0].url)
	}
	gotMirror := false
	for _, att := range attempts[1:] {
		if att.url == "https://img3.doubanio.com/view/photo/s_ratio_poster/public/p1.jpg" {
			gotMirror = true
		}
		if att.url == attempts[0].url {
			t.Fatalf("duplicate attempt %q", att.url)
		}
	}
	if !gotMirror {
		t.Fatalf("missing img3 mirror in %v", attempts)
	}
	if mirrors := doubanMirrorURLs("https://example.com/a.jpg"); len(mirrors) != 0 {
		t.Fatalf("non-douban mirrors = %v", mirrors)
	}
}

func TestDoubanHighResPosterURL(t *testing.T) {
	for _, raw := range []string{
		"https://img3.doubanio.com/view/photo/s_ratio_poster/public/p1.jpg",
		"https://img9.doubanio.com/view/photo/m_ratio_poster/public/p1.jpg",
	} {
		got, ok := doubanHighResPosterURL(raw)
		if !ok {
			t.Fatalf("%q should upgrade", raw)
		}
		want := strings.Replace(raw, "s_ratio_poster", "l_ratio_poster", 1)
		want = strings.Replace(want, "m_ratio_poster", "l_ratio_poster", 1)
		if got != want {
			t.Fatalf("upgrade(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{
		"https://img3.doubanio.com/view/photo/l_ratio_poster/public/p1.jpg",
		"https://example.com/view/photo/s_ratio_poster/public/p1.jpg",
	} {
		if got, ok := doubanHighResPosterURL(raw); ok {
			t.Fatalf("upgrade(%q) = %q, want unchanged", raw, got)
		}
	}
}
