package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/posterurl"
)

// Poster images are fetched like a desktop browser would, and TVBox sites'
// @Referer/@User-Agent/@Cookie suffixes are honoured per image.
const (
	posterUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
	posterAccept    = "image/avif,image/webp,image/*,*/*;q=0.8"
	doubanReferer   = "https://m.douban.com/"
)

const (
	maxRememberedPosterSources = 8192
	posterClientTimeout        = 10 * time.Second
	posterDialTimeout          = 4 * time.Second
	posterTLSHandshakeTimeout  = 5 * time.Second
	posterHeaderTimeout        = 6 * time.Second
	posterHostCooldown         = 45 * time.Second
)

// posterHostBreaker remembers image hosts that recently timed out or answered
// with a non-image page, so a list full of pictures from a dead host fails at
// once instead of holding the download workers for the whole timeout.
type posterHostBreaker struct {
	mu   sync.Mutex
	down map[string]time.Time
}

var posterHosts = &posterHostBreaker{down: map[string]time.Time{}}

func (b *posterHostBreaker) isDown(host string, now time.Time) bool {
	if host == "" {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	until, ok := b.down[host]
	if !ok {
		return false
	}
	if !now.Before(until) {
		delete(b.down, host)
		return false
	}
	return true
}

func (b *posterHostBreaker) fail(host string) {
	if host == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if len(b.down) > 512 {
		for k, until := range b.down {
			if !now.Before(until) {
				delete(b.down, k)
			}
		}
	}
	b.down[host] = now.Add(posterHostCooldown)
}

func (b *posterHostBreaker) ok(host string) {
	if host == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.down, host)
}

func posterHostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// rememberedPosterSources carries the per-image headers from posterImage to
// the shared netimage HTTP transport, keyed by the cleaned image URL.
type posterSourceStore struct {
	mu    sync.Mutex
	m     map[string]posterurl.Source
	order []string
}

var posterSources = &posterSourceStore{m: map[string]posterurl.Source{}}

func (s *posterSourceStore) put(src posterurl.Source) {
	if src.URL == "" || (len(src.Headers) == 0 && src.FallbackURL == "") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[src.URL]; !ok {
		s.order = append(s.order, src.URL)
	}
	s.m[src.URL] = src
	if len(s.order) > maxRememberedPosterSources {
		drop := len(s.order) - maxRememberedPosterSources*3/4
		for _, k := range s.order[:drop] {
			delete(s.m, k)
		}
		s.order = append([]string(nil), s.order[drop:]...)
	}
}

func (s *posterSourceStore) get(rawURL string) (posterurl.Source, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.m[rawURL]
	return src, ok
}

func posterSourceFor(rawURL string) posterurl.Source {
	if src, ok := posterSources.get(rawURL); ok {
		return src
	}
	return posterurl.Source{URL: rawURL, FallbackURL: posterurl.RelayTarget(rawURL)}
}

var installPosterClientOnce sync.Once

// installPosterClient configures netimage with a browser-like client once.
func installPosterClient() {
	installPosterClientOnce.Do(func() {
		base := http.DefaultTransport
		if tr, ok := http.DefaultTransport.(*http.Transport); ok {
			clone := tr.Clone()
			clone.DialContext = (&net.Dialer{Timeout: posterDialTimeout, KeepAlive: 30 * time.Second}).DialContext
			clone.TLSHandshakeTimeout = posterTLSHandshakeTimeout
			clone.ResponseHeaderTimeout = posterHeaderTimeout
			clone.ExpectContinueTimeout = time.Second
			// Keep enough idle connections for the image loader's 30 workers.
			clone.MaxIdleConns = 60
			clone.MaxIdleConnsPerHost = 30
			base = clone
		}
		netimage.SetClient(&http.Client{
			Transport: &posterTransport{base: base},
			Timeout:   posterClientTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("stopped after 10 redirects")
				}
				var extra map[string]string
				if len(via) > 0 {
					extra = posterSourceFor(via[0].URL.String()).Headers
				}
				preparePosterRequest(req, req.URL, extra)
				return nil
			},
		})
	})
}

// posterTransport applies per-image headers and retries the direct picture
// URL when a site relay fails or returns a non-image response.
type posterTransport struct {
	base http.RoundTripper
}

type posterAttempt struct {
	url     string
	headers map[string]string
}

var doubanImageHostRe = regexp.MustCompile(`^img[0-9]+\.doubanio\.com$`)

// doubanMirrorURLs returns the same Douban image path on its other image
// hosts. Some Douban edges (notably img9 with Go's TLS fingerprint) answer
// with an HTTP 200 HTML challenge, while the other hosts serve the picture.
func doubanMirrorURLs(rawURL string) []string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if !doubanImageHostRe.MatchString(host) {
		return nil
	}
	var out []string
	for _, mirror := range []string{"img1.doubanio.com", "img2.doubanio.com", "img3.doubanio.com", "img9.doubanio.com"} {
		if mirror == host {
			continue
		}
		v := *u
		v.Host = mirror
		if port := u.Port(); port != "" {
			v.Host = net.JoinHostPort(mirror, port)
		}
		out = append(out, v.String())
	}
	return out
}

// doubanSizeFallbacks returns the large copy of a Douban original (raw)
// picture, for when the original cannot be fetched.
func doubanSizeFallbacks(rawURL string) []string {
	u, err := url.Parse(rawURL)
	if err != nil || !isDoubanHost(u.Hostname()) {
		return nil
	}
	if !strings.Contains(u.Path, "/view/photo/raw/") {
		return nil
	}
	v := *u
	v.Path = strings.Replace(u.Path, "/view/photo/raw/", "/view/photo/l_ratio_poster/", 1)
	return []string{v.String()}
}

func posterAttemptsFor(src posterurl.Source) []posterAttempt {
	var attempts []posterAttempt
	seen := map[string]bool{}
	add := func(raw string) {
		if raw == "" || seen[raw] {
			return
		}
		seen[raw] = true
		attempts = append(attempts, posterAttempt{url: raw, headers: src.Headers})
		for _, mirror := range doubanMirrorURLs(raw) {
			if seen[mirror] {
				continue
			}
			seen[mirror] = true
			attempts = append(attempts, posterAttempt{url: mirror, headers: src.Headers})
		}
	}
	add(src.URL)
	if src.FallbackURL != "" && src.FallbackURL != src.URL {
		add(src.FallbackURL)
	}
	for _, alt := range doubanSizeFallbacks(src.URL) {
		add(alt)
	}
	return attempts
}

func (t *posterTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	key := req.URL.String()
	src := posterSourceFor(key)
	all := posterAttemptsFor(src)
	now := time.Now()
	attempts := make([]posterAttempt, 0, len(all))
	for _, att := range all {
		if posterHosts.isDown(posterHostOf(att.url), now) {
			continue
		}
		attempts = append(attempts, att)
	}
	if len(attempts) == 0 {
		return nil, fmt.Errorf("netimage: %s: host temporarily unavailable", src.URL)
	}

	var lastErr error
	for i, att := range attempts {
		last := i == len(attempts)-1
		host := posterHostOf(att.url)
		resp, err := t.fetch(req, att.url, att.headers)
		if err != nil {
			posterHosts.fail(host)
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode >= 500 {
				posterHosts.fail(host)
			}
			if last {
				return resp, nil
			}
			drainPosterResponse(resp)
			lastErr = fmt.Errorf("netimage: %s: %s", att.url, resp.Status)
			continue
		}
		ok, body, snapErr := sniffPosterBody(resp.Body)
		if snapErr != nil {
			posterHosts.fail(host)
			resp.Body.Close()
			lastErr = snapErr
			if last {
				return nil, snapErr
			}
			continue
		}
		resp.Body = body
		if ok || last {
			if ok {
				posterHosts.ok(host)
			}
			return resp, nil
		}
		posterHosts.fail(host)
		resp.Body.Close()
		lastErr = fmt.Errorf("netimage: %s is not an image", att.url)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("netimage: no image request attempted")
}

func (t *posterTransport) fetch(req *http.Request, rawURL string, extra map[string]string) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	out := req.Clone(req.Context())
	out.URL = u
	out.Host = ""
	out.RequestURI = ""
	preparePosterRequest(out, u, extra)
	return t.base.RoundTrip(out)
}

func preparePosterRequest(req *http.Request, u *url.URL, extra map[string]string) {
	h := req.Header
	if h == nil {
		h = make(http.Header)
		req.Header = h
	}
	if h.Get("User-Agent") == "" {
		h.Set("User-Agent", posterUserAgent)
	}
	if h.Get("Accept") == "" {
		h.Set("Accept", posterAccept)
	}
	if isDoubanHost(u.Hostname()) {
		h.Set("Referer", doubanReferer)
	}
	for k, v := range extra {
		if v == "" {
			continue
		}
		switch strings.ToLower(k) {
		case "host", "content-length":
			continue
		}
		h.Set(k, v)
	}
}

func isDoubanHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "douban.com" || strings.HasSuffix(host, ".douban.com") ||
		host == "doubanio.com" || strings.HasSuffix(host, ".doubanio.com")
}

func drainPosterResponse(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))
	_ = resp.Body.Close()
}

type posterSniffBody struct {
	io.Reader
	io.Closer
}

func sniffPosterBody(body io.ReadCloser) (bool, io.ReadCloser, error) {
	prefix := make([]byte, 512)
	n, err := io.ReadFull(body, prefix)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, nil, err
	}
	prefix = prefix[:n]
	ok := looksLikePoster(prefix)
	return ok, posterSniffBody{
		Reader: io.MultiReader(bytes.NewReader(prefix), body),
		Closer: body,
	}, nil
}

func looksLikePoster(prefix []byte) bool {
	if len(prefix) == 0 {
		return false
	}
	if strings.HasPrefix(http.DetectContentType(prefix), "image/") {
		return true
	}
	trimmed := bytes.ToLower(bytes.TrimSpace(prefix))
	if bytes.Contains(trimmed, []byte("<html")) {
		return false
	}
	return bytes.Contains(trimmed, []byte("<svg"))
}

var dataPosterMIME = regexp.MustCompile(`(?i)^data:image/[a-z0-9.+-]+(?:;[^,;]+)*;base64$`)

type dataPosterCache struct {
	mu    sync.Mutex
	m     map[string]ui.ImageSource
	order []string
}

var dataPosters = &dataPosterCache{m: map[string]ui.ImageSource{}}

func (c *dataPosterCache) get(key string) (ui.ImageSource, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	src, ok := c.m[key]
	return src, ok
}

func (c *dataPosterCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = map[string]ui.ImageSource{}
	c.order = nil
}

func (c *dataPosterCache) put(key string, src ui.ImageSource) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[key]; !ok {
		c.order = append(c.order, key)
	}
	c.m[key] = src
	for len(c.order) > 32 {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
}

func decodeDataPoster(rawURL string, maxSide int) (ui.ImageSource, bool) {
	if len(rawURL) > 8<<20 {
		return nil, false
	}
	if src, ok := dataPosters.get(rawURL); ok {
		return src, true
	}
	comma := strings.IndexByte(rawURL, ',')
	if comma < 0 || !dataPosterMIME.MatchString(rawURL[:comma]) {
		return nil, false
	}
	encoded := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, rawURL[comma+1:])
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data) > 6<<20 {
		return nil, false
	}
	if maxSide <= 0 {
		maxSide = 2048
	}
	var src ui.ImageSource
	if bmp, derr := ui.DecodeBitmapScaled(data, maxSide); derr == nil {
		src = bmp
	} else if svg, serr := ui.ParseSVG(data); serr == nil {
		src = svg
	} else {
		return nil, false
	}
	dataPosters.put(rawURL, src)
	return src, true
}

// doubanHighResPosterURL promotes a Douban thumbnail URL (s_ratio_poster or
// m_ratio_poster, roughly 270-540px wide) to its large l_ratio_poster copy
// (1080px wide). The original URL is kept as a fallback for
// older pictures that have no large variant.
func doubanHighResPosterURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !isDoubanHost(u.Hostname()) {
		return "", false
	}
	for _, token := range []string{"/view/photo/s_ratio_poster/", "/view/photo/m_ratio_poster/"} {
		if strings.Contains(u.Path, token) {
			v := *u
			v.Path = strings.Replace(u.Path, token, "/view/photo/l_ratio_poster/", 1)
			return v.String(), true
		}
	}
	return "", false
}

// posterImage shows a poster for pic, handling TVBox @header suffixes, relay
// fallbacks, data: images and Douban's referer requirements. Larger cards ask
// for the high-resolution Douban copy when one exists.
func posterImage(pic string, opts netimage.Options) ui.Element {
	installPosterClient()
	src := posterurl.Parse(pic)
	if src.URL == "" {
		return posterPlaceholder(opts)
	}
	if strings.HasPrefix(strings.ToLower(src.URL), "data:") {
		if img, ok := decodeDataPoster(src.URL, opts.MaxSide); ok {
			fit := opts.Fit
			if fit == 0 {
				fit = ui.Cover
			}
			return ui.Image(func() ui.ImageSource { return img }).Fit(fit).Element
		}
		return posterPlaceholder(opts)
	}
	if opts.MaxSide >= 300 {
		if hi, ok := doubanHighResPosterURL(src.URL); ok {
			src.FallbackURL = src.URL
			src.URL = hi
		}
	}
	if len(src.Headers) > 0 || src.FallbackURL != "" {
		posterSources.put(src)
	}
	return netimage.Image(src.URL, opts)
}

// posterLogo shows a transparent title logo inside its box, aligned to the
// left edge so unused width stays on the right of the title.
func posterLogo(pic string, maxSide int) ui.Element {
	installPosterClient()
	src := posterurl.Parse(pic)
	opts := netimage.Options{MaxSide: maxSide, Placeholder: s.Transparent, Fit: ui.ScaleDown}
	if src.URL == "" {
		return posterPlaceholder(opts)
	}
	if strings.HasPrefix(strings.ToLower(src.URL), "data:") {
		if img, ok := decodeDataPoster(src.URL, maxSide); ok {
			return ui.Image(func() ui.ImageSource { return img }).Fit(ui.ScaleDown).ObjectPosition(0, 0.5).Element
		}
		return posterPlaceholder(opts)
	}
	if len(src.Headers) > 0 || src.FallbackURL != "" {
		posterSources.put(src)
	}
	loader := netimage.Load(src.URL, opts)
	return ui.Image(func() ui.ImageSource { return loader.Get() }).Fit(ui.ScaleDown).ObjectPosition(0, 0.5).Element
}

// posterAvailable reports whether pic resolves to something to load.
func posterAvailable(pic string) bool {
	return posterurl.Parse(pic).URL != ""
}

func posterPlaceholder(opts netimage.Options) ui.Element {
	fill := opts.Placeholder
	if !fill.IsSet() {
		fill = s.Palette.Border
	}
	return ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(fill)))
}
