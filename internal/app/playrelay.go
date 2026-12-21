package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// mediaRelay re-serves local proxy media URLs with clean HTTP Range headers.
// Some jar payloads (for example Quark netdisk playback) answer with broken
// Content-Range values and chunked bodies that mpv/ffmpeg rejects.
type mediaRelay struct {
	server   *http.Server
	listener net.Listener
	base     string
	client   *http.Client
	mu       sync.Mutex
	totals   map[string]int64
}

func needsMediaRelay(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".mp4", ".m4v", ".mkv", ".mov", ".avi", ".webm", ".wmv",
		".flv", ".ts", ".m2ts", ".mpg", ".mpeg", ".rmvb", ".3gp":
		return true
	}
	return strings.Contains(u.Path, "/proxy/play/")
}

func mediaMime(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "application/octet-stream"
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".mp4", ".m4v", ".mov":
		return "video/mp4"
	case ".mkv":
		return "video/x-matroska"
	case ".webm":
		return "video/webm"
	case ".avi":
		return "video/x-msvideo"
	case ".wmv":
		return "video/x-ms-wmv"
	case ".flv":
		return "video/x-flv"
	case ".ts", ".m2ts":
		return "video/mp2t"
	case ".mpg", ".mpeg":
		return "video/mpeg"
	case ".3gp":
		return "video/3gpp"
	case ".rmvb":
		return "application/vnd.rn-realmedia-vbr"
	}
	return "application/octet-stream"
}

func startMediaRelay() (*mediaRelay, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	m := &mediaRelay{
		listener: ln,
		base:     "http://" + ln.Addr().String(),
		totals:   map[string]int64{},
	}
	m.client = &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: 30 * time.Second,
			DisableCompression:    true,
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/r/", m.handle)
	m.server = &http.Server{Handler: mux}
	go func() { _ = m.server.Serve(ln) }()
	return m, nil
}

func (m *mediaRelay) close() {
	if m == nil {
		return
	}
	if m.server != nil {
		_ = m.server.Close()
	}
	if m.client != nil {
		m.client.CloseIdleConnections()
	}
}

// relayMediaURL routes a loopback video URL through the clean media relay.
func (a *App) relayMediaURL(raw string) string {
	if !needsMediaRelay(raw) {
		return raw
	}
	a.relayMu.Lock()
	defer a.relayMu.Unlock()
	if a.relay == nil {
		if m, err := startMediaRelay(); err == nil {
			a.relay = m
		}
	}
	if a.relay == nil {
		return raw
	}
	return a.relay.base + "/r/" + base64.RawURLEncoding.EncodeToString([]byte(raw))
}

type relayRange struct {
	present bool
	bad     bool
	start   int64 // -1 means a suffix range
	end     int64 // -1 means open ended
	suffix  int64
}

func parseRelayRange(header string) relayRange {
	header = strings.TrimSpace(header)
	if header == "" {
		return relayRange{}
	}
	if len(header) < 6 || !strings.EqualFold(header[:6], "bytes=") {
		return relayRange{present: true, bad: true}
	}
	spec := strings.TrimSpace(header[6:])
	if i := strings.IndexByte(spec, ','); i >= 0 {
		spec = strings.TrimSpace(spec[:i])
	}
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return relayRange{present: true, bad: true}
	}
	left, right := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if left == "" {
		n, err := strconv.ParseInt(right, 10, 64)
		if err != nil || n <= 0 {
			return relayRange{present: true, bad: true}
		}
		return relayRange{present: true, start: -1, end: -1, suffix: n}
	}
	start, err := strconv.ParseInt(left, 10, 64)
	if err != nil || start < 0 {
		return relayRange{present: true, bad: true}
	}
	if right == "" {
		return relayRange{present: true, start: start, end: -1}
	}
	end, err := strconv.ParseInt(right, 10, 64)
	if err != nil || end < start {
		return relayRange{present: true, bad: true}
	}
	return relayRange{present: true, start: start, end: end}
}

func contentRangeTotal(value string) int64 {
	slash := strings.LastIndex(value, "/")
	if slash < 0 {
		return 0
	}
	total, err := strconv.ParseInt(strings.TrimSpace(value[slash+1:]), 10, 64)
	if err != nil || total <= 0 {
		return 0
	}
	return total
}

// upstreamTotal finds the full media size for proxies that omit it on a
// range starting at zero.
func (m *mediaRelay) upstreamTotal(ctx context.Context, target string) int64 {
	m.mu.Lock()
	total := m.totals[target]
	m.mu.Unlock()
	if total > 0 {
		return total
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("Range", "bytes=1-")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := m.client.Do(req)
	if err != nil {
		return 0
	}
	total = contentRangeTotal(resp.Header.Get("Content-Range"))
	_ = resp.Body.Close()
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	if total > 0 {
		m.mu.Lock()
		m.totals[target] = total
		m.mu.Unlock()
	}
	return total
}

func (m *mediaRelay) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/r/")
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || !needsMediaRelay(string(raw)) {
		http.Error(w, "bad media target", http.StatusBadRequest)
		return
	}
	target := string(raw)
	rr := parseRelayRange(r.Header.Get("Range"))
	if rr.bad {
		http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
		return
	}

	total := int64(0)
	start := int64(0)
	if rr.present && rr.start >= 0 {
		start = rr.start
	} else if rr.present {
		total = m.upstreamTotal(r.Context(), target)
		if total <= 0 {
			http.Error(w, "unknown media length", http.StatusBadGateway)
			return
		}
		start = total - rr.suffix
		if start < 0 {
			start = 0
		}
	}

	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		http.Error(w, "bad target", http.StatusBadGateway)
		return
	}
	upReq.Header.Set("Range", "bytes="+strconv.FormatInt(start, 10)+"-")
	upReq.Header.Set("Accept-Encoding", "identity")
	up, err := m.client.Do(upReq)
	if err != nil {
		http.Error(w, "upstream media unavailable", http.StatusBadGateway)
		return
	}
	defer up.Body.Close()

	if total <= 0 {
		total = contentRangeTotal(up.Header.Get("Content-Range"))
	}
	if total <= 0 {
		total = m.upstreamTotal(r.Context(), target)
	}
	if total <= 0 && up.StatusCode == http.StatusOK && up.ContentLength > 0 {
		total = up.ContentLength
	}
	if total <= 0 {
		http.Error(w, "unknown media length", http.StatusBadGateway)
		return
	}

	var body io.Reader = up.Body
	if up.StatusCode == http.StatusOK && start > 0 {
		if _, err := io.CopyN(io.Discard, up.Body, start); err != nil {
			http.Error(w, "upstream seek failed", http.StatusBadGateway)
			return
		}
	}

	end := int64(-1)
	if rr.present {
		if rr.start < 0 {
			end = total - 1
		} else if rr.end >= 0 {
			end = rr.end
		} else {
			end = total - 1
		}
		if end >= total {
			end = total - 1
		}
		if start >= total || end < start {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
			http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
	} else {
		start = 0
		end = total - 1
	}

	w.Header().Set("Content-Type", mediaMime(target))
	w.Header().Set("Accept-Ranges", "bytes")
	if rr.present {
		length := end - start + 1
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
		w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		w.WriteHeader(http.StatusPartialContent)
		if r.Method != http.MethodHead {
			_, _ = io.CopyN(w, body, length)
		}
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.CopyN(w, body, total)
	}
}
