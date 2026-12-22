package app

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	hlsTSPacketSize     = 188
	hlsRepairProbeBytes = 4096
)

// hlsRepairServer re-serves HLS streams whose segments are MPEG-TS packets
// hidden behind an image header prefix. For example the "nby" line serves
// segments from an image CDN: each segment starts with a small PNG header
// followed by aligned 188-byte MPEG-TS packets. libavformat probes such a
// segment as an image and fails with "no audio or video data played", so the
// playlist is rewritten to point at this local server, which strips the prefix
// from each segment before mpv reads it.
type hlsRepairServer struct {
	server   *http.Server
	listener net.Listener
	base     string
	client   *http.Client
	mu       sync.Mutex
	sessions map[string]*hlsRepairSession
	seq      atomic.Int64
}

type hlsRepairSession struct {
	playlist string
	headers  map[string]string
	created  time.Time
}

func startHLSRepair() (*hlsRepairServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	m := &hlsRepairServer{
		listener: ln,
		base:     "http://" + ln.Addr().String(),
		sessions: map[string]*hlsRepairSession{},
	}
	m.client = &http.Client{
		Timeout: 45 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/play.m3u8", m.handlePlaylist)
	mux.HandleFunc("/seg.ts", m.handleSegment)
	m.server = &http.Server{Handler: mux}
	go func() { _ = m.server.Serve(ln) }()
	return m, nil
}

func (m *hlsRepairServer) close() {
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

func (m *hlsRepairServer) newSession(playlist string, headers map[string]string) string {
	id := "r" + strconv.FormatInt(m.seq.Add(1), 36) + strconv.FormatInt(time.Now().UnixNano(), 36)
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		if strings.TrimSpace(v) != "" {
			copied[k] = v
		}
	}
	m.mu.Lock()
	if len(m.sessions) >= 24 {
		cutoff := time.Now().Add(-2 * time.Hour)
		for k, s := range m.sessions {
			if s.created.Before(cutoff) {
				delete(m.sessions, k)
			}
		}
		if len(m.sessions) >= 64 {
			m.sessions = map[string]*hlsRepairSession{}
		}
	}
	m.sessions[id] = &hlsRepairSession{playlist: playlist, headers: copied, created: time.Now()}
	m.mu.Unlock()
	return id
}

func (m *hlsRepairServer) session(id string) *hlsRepairSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

func (m *hlsRepairServer) fetch(ctx context.Context, target string, headers map[string]string, maxBytes int64, rangeHeader string) ([]byte, *url.URL, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	for k, v := range headers {
		if strings.EqualFold(k, "host") || strings.TrimSpace(v) == "" {
			continue
		}
		req.Header.Set(k, v)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, resp.Header, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, nil, resp.Header, err
	}
	if int64(len(data)) > maxBytes {
		return nil, nil, resp.Header, errors.New("upstream response too large")
	}
	final := req.URL
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL
	}
	return data, final, resp.Header, nil
}

// disguisedTSPrefix returns the offset of the first aligned run of MPEG-TS
// packets when it is not at byte zero. Such a prefix (an image header, for
// example) makes libavformat probe the wrong container. It returns 0 when the
// data starts with TS sync bytes or does not look like an MPEG-TS stream.
func disguisedTSPrefix(data []byte) int {
	for off := 1; off < hlsTSPacketSize; off++ {
		if off+hlsTSPacketSize*4 > len(data) {
			break
		}
		ok := true
		for k := 0; k < 4; k++ {
			if data[off+k*hlsTSPacketSize] != 0x47 {
				ok = false
				break
			}
		}
		if ok {
			return off
		}
	}
	return 0
}

func hlsNormalizedLines(body string) []string {
	text := strings.ReplaceAll(body, "\r\n", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	return strings.Split(text, "\n")
}

func hlsLooksLikePlaylist(body string) bool {
	for _, line := range hlsNormalizedLines(body) {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		return strings.HasPrefix(t, "#EXTM3U")
	}
	return false
}

// firstHLSChild returns the first URL in a playlist. variant reports that the
// URL follows #EXT-X-STREAM-INF and is therefore another playlist.
func firstHLSChild(lines []string, base *url.URL) (raw string, variant bool) {
	expectVariant := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			if strings.HasPrefix(t, "#EXT-X-STREAM-INF") {
				expectVariant = true
			}
			continue
		}
		ref, err := url.Parse(t)
		if err != nil {
			continue
		}
		if base != nil {
			ref = base.ResolveReference(ref)
		}
		return ref.String(), expectVariant
	}
	return "", false
}

func (m *hlsRepairServer) probeDisguised(ctx context.Context, playlist string, headers map[string]string, depth int) bool {
	body, final, _, err := m.fetch(ctx, playlist, headers, 4<<20, "")
	if err != nil || !hlsLooksLikePlaylist(string(body)) {
		return false
	}
	child, variant := firstHLSChild(hlsNormalizedLines(string(body)), final)
	if child == "" {
		return false
	}
	if variant {
		if depth >= 3 {
			return false
		}
		return m.probeDisguised(ctx, child, headers, depth+1)
	}
	probe, _, _, err := m.fetch(ctx, child, headers, hlsRepairProbeBytes, fmt.Sprintf("bytes=0-%d", hlsRepairProbeBytes-1))
	if err != nil {
		return false
	}
	return disguisedTSPrefix(probe) > 0
}

func rewriteHLSPlaylist(body string, base *url.URL, serverBase, sessionID string) string {
	lines := hlsNormalizedLines(body)
	out := make([]string, 0, len(lines)+1)
	expectVariant := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			if strings.HasPrefix(t, "#EXT-X-STREAM-INF") {
				expectVariant = true
			}
			out = append(out, t)
			continue
		}
		ref, err := url.Parse(t)
		if err != nil {
			continue
		}
		if base != nil {
			ref = base.ResolveReference(ref)
		}
		enc := base64.RawURLEncoding.EncodeToString([]byte(ref.String()))
		if expectVariant {
			out = append(out, serverBase+"/play.m3u8?s="+url.QueryEscape(sessionID)+"&u="+enc)
			expectVariant = false
		} else {
			out = append(out, serverBase+"/seg.ts?s="+url.QueryEscape(sessionID)+"&u="+enc)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func (m *hlsRepairServer) handlePlaylist(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("s")
	sess := m.session(id)
	if sess == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	target := sess.playlist
	if enc := q.Get("u"); enc != "" {
		if b, err := base64.RawURLEncoding.DecodeString(enc); err == nil && len(b) > 0 {
			target = string(b)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	body, final, _, err := m.fetch(ctx, target, sess.headers, 4<<20, "")
	if err != nil {
		http.Error(w, "playlist unavailable", http.StatusBadGateway)
		return
	}
	rewritten := rewriteHLSPlaylist(string(body), final, m.base, id)
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(rewritten)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, rewritten)
}

func (m *hlsRepairServer) handleSegment(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	raw, err := base64.RawURLEncoding.DecodeString(q.Get("u"))
	if err != nil || len(raw) == 0 {
		http.Error(w, "invalid segment", http.StatusBadRequest)
		return
	}
	var headers map[string]string
	if sess := m.session(q.Get("s")); sess != nil {
		headers = sess.headers
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	data, _, _, err := m.fetch(ctx, string(raw), headers, 96<<20, "")
	if err != nil {
		http.Error(w, "segment unavailable", http.StatusBadGateway)
		return
	}
	if off := disguisedTSPrefix(data); off > 0 {
		data = data[off:]
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

// ensureHLSRepair returns the shared HLS repair server, starting it on first use.
func (a *App) ensureHLSRepair() *hlsRepairServer {
	a.hlsMu.Lock()
	defer a.hlsMu.Unlock()
	if a.hlsSrv != nil {
		return a.hlsSrv
	}
	m, err := startHLSRepair()
	if err != nil {
		return nil
	}
	a.hlsSrv = m
	return m
}

// maybeRepairHLS wraps a resolved playback URL in the local HLS repair proxy
// when its segments are MPEG-TS hidden behind an image header prefix. URLs
// that are local, live, or a plain .m3u8 address are returned unchanged.
func (a *App) maybeRepairHLS(raw string, headers map[string]string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return raw
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
		return raw
	}
	lower := strings.ToLower(raw)
	if !strings.Contains(lower, "m3u8") {
		return raw
	}
	pathLower := strings.ToLower(u.Path)
	if strings.HasSuffix(pathLower, ".m3u8") && !strings.Contains(pathLower, "/nby/") {
		return raw
	}
	m := a.ensureHLSRepair()
	if m == nil {
		return raw
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if !m.probeDisguised(ctx, raw, headers, 0) {
		return raw
	}
	id := m.newSession(raw, headers)
	return m.base + "/play.m3u8?s=" + url.QueryEscape(id)
}
