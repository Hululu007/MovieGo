package app

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func tsPackets(n int) []byte {
	out := make([]byte, n*hlsTSPacketSize)
	for i := 0; i < n; i++ {
		out[i*hlsTSPacketSize] = 0x47
		out[i*hlsTSPacketSize+1] = 0x40
	}
	return out
}

func TestDisguisedTSPrefix(t *testing.T) {
	ts := tsPackets(6)
	if got := disguisedTSPrefix(ts); got != 0 {
		t.Fatalf("plain TS prefix = %d, want 0", got)
	}
	prefixed := append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, make([]byte, 118)...)
	prefixed = append(prefixed, ts...)
	if got := disguisedTSPrefix(prefixed); got != 126 {
		t.Fatalf("PNG-prefixed TS prefix = %d, want 126", got)
	}
	if got := disguisedTSPrefix(make([]byte, 512)); got != 0 {
		t.Fatalf("random data prefix = %d, want 0", got)
	}
}

func TestRewriteHLSPlaylist(t *testing.T) {
	base, _ := url.Parse("http://cdn.example/path/list.m3u8?token=1")
	body := "#EXTM3U\r\n#EXT-X-VERSION:3\r\n#EXTINF:5.0,\r\nseg0.ts?k=2\r\n#EXTINF:5.0,\r\nhttps://cdn.example/seg1.ts\r\n#EXT-X-ENDLIST\r\n"
	out := rewriteHLSPlaylist(body, base, "http://127.0.0.1:9999", "s1")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 7 {
		t.Fatalf("rewritten lines = %d (%v), want 7", len(lines), lines)
	}
	if lines[0] != "#EXTM3U" || lines[1] != "#EXT-X-VERSION:3" || lines[2] != "#EXTINF:5.0," || lines[6] != "#EXT-X-ENDLIST" {
		t.Fatalf("comment lines changed: %v", lines)
	}
	for i, want := range []string{"http://cdn.example/path/seg0.ts?k=2", "https://cdn.example/seg1.ts"} {
		line := lines[3+i*2]
		prefix := "http://127.0.0.1:9999/seg.ts?s=s1&u="
		if !strings.HasPrefix(line, prefix) {
			t.Fatalf("segment line %q does not use local proxy", line)
		}
		got, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(line, prefix))
		if err != nil || string(got) != want {
			t.Fatalf("segment %d decoded to %q (%v), want %q", i, got, err, want)
		}
	}

	master := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=800000\nv720.m3u8\n"
	masterOut := rewriteHLSPlaylist(master, base, "http://127.0.0.1:9999", "s2")
	if !strings.Contains(masterOut, "http://127.0.0.1:9999/play.m3u8?s=s2&u=") {
		t.Fatalf("variant playlist not wrapped: %s", masterOut)
	}
}

func TestMaybeRepairHLSStripsDisguisedPrefix(t *testing.T) {
	ts := tsPackets(8)
	prefixed := append([]byte{0x89, 'P', 'N', 'G'}, make([]byte, 122)...)
	prefixed = append(prefixed, ts...)

	var segHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getM3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:9\n#EXTINF:8.0,\nseg0.ts\n#EXT-X-ENDLIST\n")
		case "/seg0.ts":
			segHits++
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(prefixed)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	m, err := startHLSRepair()
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	raw := srv.URL + "/getM3u8?url=NBY-test.m3u8"
	headers := map[string]string{"User-Agent": "okhttp/3.15"}
	if !m.probeDisguised(context.Background(), raw, headers, 0) {
		t.Fatal("probeDisguised did not detect the disguised segment")
	}
	id := m.newSession(raw, headers)
	wrapped := m.base + "/play.m3u8?s=" + url.QueryEscape(id)
	if !strings.HasPrefix(wrapped, "http://127.0.0.1:") {
		t.Fatalf("proxy URL = %q, want local proxy URL", wrapped)
	}
	resp, err := http.Get(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("playlist status = %d", resp.StatusCode)
	}
	segLine := ""
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(line, "http://127.0.0.1:") {
			segLine = strings.TrimSpace(line)
		}
	}
	if segLine == "" {
		t.Fatalf("no local segment URL in playlist: %s", body)
	}
	segResp, err := http.Get(segLine)
	if err != nil {
		t.Fatal(err)
	}
	segBody, _ := io.ReadAll(segResp.Body)
	_ = segResp.Body.Close()
	if segResp.StatusCode != 200 || segResp.Header.Get("Content-Type") != "video/mp2t" {
		t.Fatalf("segment status=%d type=%q", segResp.StatusCode, segResp.Header.Get("Content-Type"))
	}
	if string(segBody) != string(ts) {
		t.Fatalf("segment body length = %d, want %d (prefix stripped)", len(segBody), len(ts))
	}
	if segHits == 0 {
		t.Fatal("upstream segment was not fetched")
	}
}

func TestMaybeRepairHLSSkipsNormalStreams(t *testing.T) {
	ts := tsPackets(8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getM3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:8.0,\nseg0.ts\n#EXT-X-ENDLIST\n")
		case "/seg0.ts":
			_, _ = w.Write(ts)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	m, err := startHLSRepair()
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	raw := srv.URL + "/getM3u8?url=plain.m3u8"
	if m.probeDisguised(context.Background(), raw, nil, 0) {
		t.Fatal("plain TS stream was detected as disguised")
	}
	a := &App{}
	if got := a.maybeRepairHLS(srv.URL+"/list.m3u8", nil); got != srv.URL+"/list.m3u8" {
		t.Fatalf("plain .m3u8 URL was wrapped: %q", got)
	}
}
