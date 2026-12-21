package moviego

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Service dispatches site requests to the right backend: HTTP CMS or the bridge service.
type Service struct {
	mu     sync.RWMutex
	cfg    *Config
	CMS    *CMS
	Bridge *Bridge
	srcURL string
}

// NewService builds a site service around a bridge.
func NewService(bridge *Bridge) *Service {
	return &Service{CMS: NewCMS(), Bridge: bridge}
}

// SetConfig installs the active configuration.
func (s *Service) SetConfig(cfg *Config, sourceLocation string) {
	s.mu.Lock()
	s.cfg = cfg
	s.srcURL = sourceLocation
	s.mu.Unlock()
}

// Config returns the active configuration.
func (s *Service) Config() *Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// SiteByKey finds a site in the active configuration.
func (s *Service) SiteByKey(key string) (Site, bool) {
	cfg := s.Config()
	if cfg == nil {
		return Site{}, false
	}
	for _, site := range cfg.Sites {
		if site.Key == key {
			return site, true
		}
	}
	return Site{}, false
}

// Home fetches the categories and featured videos of a site.
func (s *Service) Home(ctx context.Context, site Site) (*PageResult, error) {
	if !site.UsesCompanion() {
		return s.CMS.Home(ctx, site)
	}
	raw, err := s.Bridge.Call(ctx, site, "homeContent", map[string]string{"filter": "true"}, 90*time.Second)
	if err != nil {
		return cmsFallback(site, err, func() (*PageResult, error) { return s.CMS.Home(ctx, site) })
	}
	pr, err := parseSpiderPage(raw, site)
	if err != nil {
		return nil, err
	}
	if len(site.Categories) > 0 && len(pr.Categories) > 0 {
		allowed := map[string]bool{}
		for _, n := range site.Categories {
			allowed[n] = true
		}
		var filtered []Category
		for _, c := range pr.Categories {
			if allowed[c.Name] {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) > 0 {
			pr.Categories = filtered
		}
	}
	return pr, nil
}

// Category fetches one page of a category.
func (s *Service) Category(ctx context.Context, site Site, tid string, page int) (*PageResult, error) {
	return s.CategoryWithFilters(ctx, site, tid, page, nil)
}

// CategoryWithFilters fetches one page of a category with filter selections.
// Filter values are sent to CMS sites (type 1 as f, type 4 as ext); companion
// sites receive the plain category request.
func (s *Service) CategoryWithFilters(ctx context.Context, site Site, tid string, page int, extend map[string]string) (*PageResult, error) {
	if page < 1 {
		page = 1
	}
	if !site.UsesCompanion() {
		return s.CMS.Category(ctx, site, tid, page, extend)
	}
	params := map[string]string{
		"tid":    tid,
		"pg":     strconv.Itoa(page),
		"filter": "true",
	}
	if len(extend) > 0 {
		if b, err := json.Marshal(extend); err == nil {
			params["extend"] = string(b)
		}
	}
	raw, err := s.Bridge.Call(ctx, site, "categoryContent", params, 60*time.Second)
	if err != nil {
		return cmsFallback(site, err, func() (*PageResult, error) {
			return s.CMS.Category(ctx, site, tid, page, extend)
		})
	}
	return parseSpiderPage(raw, site)
}

// Detail fetches the full detail of a video.
func (s *Service) Detail(ctx context.Context, site Site, id string) (*VodDetail, error) {
	if !site.UsesCompanion() {
		return s.CMS.Detail(ctx, site, id)
	}
	raw, err := s.Bridge.Call(ctx, site, "detailContent", map[string]string{"id": id}, 60*time.Second)
	if err != nil {
		return cmsFallback(site, err, func() (*VodDetail, error) { return s.CMS.Detail(ctx, site, id) })
	}
	d, err := parseSpiderDetail(raw, site)
	if err != nil {
		return nil, err
	}
	if d.Item.ID == "" {
		d.Item.ID = id
	}
	if d.Item.Name == "" {
		d.Item.Name = id
	}
	return d, nil
}

// Search searches videos on a site.
func (s *Service) Search(ctx context.Context, site Site, wd string, page int) (*PageResult, error) {
	if page < 1 {
		page = 1
	}
	if !site.UsesCompanion() {
		return s.CMS.Search(ctx, site, wd, page)
	}
	raw, err := s.Bridge.Call(ctx, site, "searchContent", map[string]string{
		"wd":    wd,
		"quick": "false",
		"pg":    strconv.Itoa(page),
	}, 45*time.Second)
	if err != nil {
		return cmsFallback(site, err, func() (*PageResult, error) { return s.CMS.Search(ctx, site, wd, page) })
	}
	return parseSpiderPage(raw, site)
}

// cmsFallback tries the CMS HTTP endpoint when the bridge service fails and the
// site exposes one (some crawler sources carry an HTTP endpoint in ext).
func cmsFallback[T any](site Site, bridgeErr error, call func() (T, error)) (T, error) {
	var zero T
	if site.CMSEndpoint() == "" {
		return zero, bridgeErr
	}
	if out, err := call(); err == nil {
		return out, nil
	}
	return zero, bridgeErr
}

// Play asks a site for the playback intent of one episode.
func (s *Service) Play(ctx context.Context, site Site, flag, id string) (*PlaySpec, error) {
	if !site.UsesCompanion() {
		// Type 4 sites expose an HTTP play interface.
		if site.Type == 4 {
			return s.CMS.Play(ctx, site, flag, id)
		}
		// Other CMS sites put the episode's play address directly in the detail
		// response; there is no playerContent RPC for them.
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("站源未返回播放地址")
		}
		return &PlaySpec{URL: strings.TrimSpace(id), Header: site.Header}, nil
	}
	raw, err := s.Bridge.Call(ctx, site, "playerContent", map[string]string{
		"flag": flag,
		"id":   id,
	}, 75*time.Second)
	if err != nil {
		return nil, err
	}
	return parsePlayerContent(raw)
}

// PerformAction triggers a site action such as opening the netdisk login
// dialog from a config-center list entry.
func (s *Service) PerformAction(ctx context.Context, site Site, action string) (string, error) {
	action = strings.TrimSpace(action)
	if action == "" {
		return "", nil
	}
	if !site.UsesCompanion() {
		return "", errors.New("该站点不支持动作操作")
	}
	timeout := 60 * time.Second
	lower := strings.ToLower(action)
	if strings.HasSuffix(lower, "_scan") || strings.HasSuffix(lower, "_import") {
		timeout = 5 * time.Minute
	}
	return s.Bridge.Call(ctx, site, "action", map[string]string{"action": action}, timeout)
}

var (
	mediaExtRe = regexp.MustCompile(`(?i)\.(m3u8|mp4|flv|mkv|mov|webm|avi|ts|m4v|mp3|aac)(\?|#|$)`)
	mediaURLRe = regexp.MustCompile(`(?i)https?://[^\s"'<>\\]+?\.(?:m3u8|mp4|flv|mkv|mov|webm|ts|m4v)(?:[^\s"'<>\\]*)`)
	rawURLRe   = regexp.MustCompile(`(?i)(?:https?:)?//[^\s"'<>\\]+`)

	// joinedOriginRe matches an origin accidentally prefixed to an absolute
	// media URL, e.g. https://cdn.examplehttps://real.example/video.m3u8.
	joinedOriginRe = regexp.MustCompile(`(?i)^https?://(\[[0-9a-f:.]+\]|[a-z0-9.-]+)(?::[0-9]+)?(https?)(:?)//`)
)

func looksLikeDirectMedia(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return false
	}
	lower := strings.ToLower(u)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "rtmp") && !strings.HasPrefix(lower, "rtsp") && !strings.HasPrefix(lower, "file://") && !strings.HasPrefix(lower, "/") {
		return false
	}
	path := lower
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if mediaExtRe.MatchString(lower) {
		return true
	}
	if strings.Contains(lower, ".m3u8") || strings.Contains(lower, ".mp4") {
		return true
	}
	// Local files without extension check.
	if strings.HasPrefix(u, "/") {
		return true
	}
	return false
}

// isDirectMediaPath is the strict check for parse=1 sources: only an http(s)
// URL whose path ends with a known media extension counts as direct media.
// Extensions in the query string or host are parser pages.
func isDirectMediaPath(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	path := strings.ToLower(u.Path)
	for _, ext := range []string{".m3u8", ".mp4", ".flv", ".mkv", ".webm", ".mov", ".mpd", ".mp3", ".m4a", ".aac", ".flac"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// recoverJoinedURL repairs an origin prefix glued onto a second absolute URL
// by some Emby-like spiders.
func recoverJoinedURL(raw string) string {
	raw = strings.TrimSpace(raw)
	m := joinedOriginRe.FindStringSubmatch(raw)
	if m == nil {
		return raw
	}
	target := m[2] + "://" + raw[len(m[0]):]
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || u.User != nil {
		return raw
	}
	if m[3] == "" && !strings.Contains(strings.ToLower(m[1]), "emby") && !strings.HasSuffix(strings.ToLower(u.Hostname()), ".115cdn.net") {
		return raw
	}
	return target
}

// mergeHeaders merges header layers with later layers overriding earlier ones
// case-insensitively while keeping the casing of the winning key.
func mergeHeaders(layers ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, layer := range layers {
		for k, v := range layer {
			if strings.TrimSpace(v) == "" {
				continue
			}
			for existing := range out {
				if strings.EqualFold(existing, k) && existing != k {
					delete(out, existing)
				}
			}
			out[k] = strings.TrimSpace(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ResolvePlay turns a site's play intent into a direct media URL.
func (s *Service) ResolvePlay(ctx context.Context, site Site, spec *PlaySpec, flag string) (*ResolvedPlay, error) {
	if spec == nil || strings.TrimSpace(spec.URL) == "" {
		return nil, errors.New("站源未返回播放地址")
	}
	raw := recoverJoinedURL(spec.URL)
	header := mergeHeaders(site.Header, spec.Header)

	if site.IsCMS() {
		if prefix := strings.TrimSpace(site.PlayURL); strings.HasPrefix(prefix, "json:") {
			ep, err := s.parseSiteJSON(ctx, prefix, raw, header)
			if err != nil {
				return nil, err
			}
			return ep, nil
		}
		needsParse := spec.Parse == 1 || spec.JX == 1
		if !needsParse {
			if looksLikeDirectMedia(raw) {
				return &ResolvedPlay{URL: raw, Header: header}, nil
			}
			if resolved, h, attempted, lastErr := s.tryParsers(ctx, raw, flag, header); resolved != "" {
				return &ResolvedPlay{URL: resolved, Header: h}, nil
			} else if attempted && lastErr != nil {
				return nil, lastErr
			}
			return &ResolvedPlay{URL: raw, Header: header}, nil
		}
		if looksLikeDirectMedia(raw) {
			return &ResolvedPlay{URL: raw, Header: header}, nil
		}
		if resolved, h, _, _ := s.tryParsers(ctx, raw, flag, header); resolved != "" {
			return &ResolvedPlay{URL: resolved, Header: h}, nil
		}
		if resolved, h, ok := resolveWebJSONPlayback(ctx, raw, header); ok {
			return &ResolvedPlay{URL: resolved, Header: h}, nil
		}
		return nil, errors.New("该线路需要解析，但没有可用的解析结果")
	}

	needsParse := spec.Parse == 1 || spec.JX == 1
	if needsParse && !isDirectMediaPath(raw) {
		if resolved, h, _, _ := s.tryParsers(ctx, raw, flag, header); resolved != "" {
			return &ResolvedPlay{URL: resolved, Header: h}, nil
		}
		if resolved, h, ok := resolveWebJSONPlayback(ctx, raw, header); ok {
			return &ResolvedPlay{URL: resolved, Header: h}, nil
		}
		return nil, errors.New("该线路需要解析，但没有可用的解析结果")
	}
	return &ResolvedPlay{URL: raw, Header: header}, nil
}

// tryParsers attempts configured type-1 JSON parsers. Parsers matching flag are
// tried first, then the remaining ones, up to four attempts.
func (s *Service) tryParsers(ctx context.Context, raw, flag string, header map[string]string) (resolved string, outHeader map[string]string, attempted bool, lastErr error) {
	cfg := s.Config()
	if cfg == nil || len(cfg.Parses) == 0 {
		return "", nil, false, nil
	}
	var ordered []Parse
	if flag != "" {
		for _, p := range cfg.Parses {
			if strings.EqualFold(p.Name, flag) && p.Type == 1 {
				ordered = append(ordered, p)
			}
		}
	}
	for _, p := range cfg.Parses {
		if p.Type == 1 {
			ordered = append(ordered, p)
		}
	}
	seen := map[string]bool{}
	attempts := 0
	for _, p := range ordered {
		if seen[p.URL] || attempts >= 4 {
			continue
		}
		seen[p.URL] = true
		attempts++
		attempted = true
		target := strings.TrimSpace(p.URL) + raw
		u, ok := fetchParserURL(ctx, target, p.Header)
		if !ok {
			lastErr = errors.New("播放地址解析失败，请更换线路或站点")
			continue
		}
		return recoverJoinedURL(u), mergeHeaders(header, p.Header), true, nil
	}
	if attempted && lastErr == nil {
		lastErr = errors.New("播放地址解析失败，请更换线路或站点")
	}
	return "", nil, attempted, lastErr
}

// parseSiteJSON handles the `json:<endpoint>` playUrl prefix used by some CMS
// sites; the episode value is URL-encoded and appended to the endpoint.
func (s *Service) parseSiteJSON(ctx context.Context, prefix, raw string, header map[string]string) (*ResolvedPlay, error) {
	endpoint := strings.TrimSpace(strings.TrimPrefix(prefix, "json:"))
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("站点 JSON 解析地址无效")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint+url.QueryEscape(raw), nil)
	if err != nil {
		return nil, err
	}
	ua := DefaultUserAgent
	for k, v := range header {
		if strings.EqualFold(k, "user-agent") && strings.TrimSpace(v) != "" {
			ua = v
		}
	}
	for k, v := range header {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	req.Header.Set("User-Agent", ua)
	resp, err := (&http.Client{Timeout: 14 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("网页解析服务请求失败，请稍后重试")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, errors.New("网页解析服务请求失败，请稍后重试")
	}
	m, err := parseJSONObject(strings.TrimSpace(string(body)))
	if err != nil {
		return nil, errors.New("站点 JSON 解析服务未返回有效 JSON")
	}
	if data, ok := m["data"].(map[string]any); ok && asString(m["url"]) == "" {
		m = data
	}
	media := strings.TrimSpace(asString(m["url"]))
	if media == "" || !strings.Contains(media, "://") {
		return nil, errors.New("站点 JSON 解析未返回可播放地址")
	}
	parsed, err := url.Parse(media)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "rtmp" && parsed.Scheme != "rtsp") {
		return nil, errors.New("站点 JSON 解析未返回可播放地址")
	}
	out := mergeHeaders(header, headerMap(m["header"]), headerMap(m["headers"]))
	return &ResolvedPlay{URL: media, Header: out}, nil
}

// resolveWebJSONPlayback handles pages that embed a bootstrap JSON object and
// expose /api/parse as a fallback when parse=1 has no configured parsers.
func resolveWebJSONPlayback(ctx context.Context, pageURL string, header map[string]string) (string, map[string]string, bool) {
	page, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || page == nil || page.Host == "" || (page.Scheme != "http" && page.Scheme != "https") {
		return "", nil, false
	}
	base := mergeHeaders(header)
	if base == nil {
		base = map[string]string{}
	}
	hasUA := false
	for k := range base {
		if strings.EqualFold(k, "user-agent") {
			hasUA = true
			break
		}
	}
	if !hasUA {
		base["User-Agent"] = DefaultUserAgent
	}
	client := &http.Client{
		Timeout: 14 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	reqCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", nil, false
	}
	for k, v := range base {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, false
	}
	defer resp.Body.Close()
	htmlBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", nil, false
	}
	m := webBootstrapRe.FindSubmatch(htmlBytes)
	if m == nil {
		return "", nil, false
	}
	var bootstrap map[string]any
	dec := json.NewDecoder(bytes.NewReader(m[1]))
	dec.UseNumber()
	if err := dec.Decode(&bootstrap); err != nil {
		return "", nil, false
	}
	urlVal, _ := bootstrap["url"].(string)
	_, tIsNum := bootstrap["t"].(json.Number)
	key, _ := bootstrap["key"].(string)
	if bootstrap["error"] != nil || urlVal == "" || len(urlVal) > 16384 ||
		!tIsNum || key == "" || len(key) > 1024 {
		return "", nil, false
	}

	endpoint := *page
	endpoint.Path = "/api/parse"
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	bridgeHeaders := map[string]string{}
	for k, v := range base {
		switch strings.ToLower(k) {
		case "origin", "referer", "content-type", "content-length", "host", "cookie":
			continue
		}
		bridgeHeaders[k] = v
	}
	bridgeHeaders["Origin"] = page.Scheme + "://" + page.Host
	bridgeHeaders["Referer"] = pageURL
	bridgeHeaders["Content-Type"] = "application/json"

	cookies := map[string]string{}
	if raw := headerValue(base, "cookie"); raw != "" {
		for _, pair := range strings.Split(raw, ";") {
			if i := strings.Index(pair, "="); i > 0 {
				cookies[strings.TrimSpace(pair[:i])] = strings.TrimSpace(pair[i+1:])
			}
		}
	}
	for _, c := range resp.Cookies() {
		domain := strings.TrimPrefix(strings.ToLower(c.Domain), ".")
		if domain != "" && !strings.EqualFold(page.Hostname(), domain) && !strings.HasSuffix(strings.ToLower(page.Hostname()), "."+domain) {
			continue
		}
		if c.Secure && page.Scheme != "https" {
			continue
		}
		if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			delete(cookies, c.Name)
			continue
		}
		path := c.Path
		if path == "" {
			if i := strings.LastIndex(page.Path, "/"); i > 0 {
				path = page.Path[:i]
			} else {
				path = "/"
			}
		}
		if endpoint.Path != path && !strings.HasPrefix(endpoint.Path, strings.TrimSuffix(path, "/")+"/") {
			continue
		}
		cookies[c.Name] = c.Value
	}
	if len(cookies) > 0 {
		var pairs []string
		for k, v := range cookies {
			pairs = append(pairs, k+"="+v)
		}
		bridgeHeaders["Cookie"] = strings.Join(pairs, "; ")
	}
	body := map[string]any{
		"url":             urlVal,
		"t":               bootstrap["t"],
		"key":             key,
		"client_fallback": false,
	}
	if asInt(bootstrap["act"], 0) == 99 {
		body["act"] = 99
	}
	payload, _ := json.Marshal(body)
	postReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return "", nil, false
	}
	for k, v := range bridgeHeaders {
		postReq.Header.Set(k, v)
	}
	postResp, err := client.Do(postReq)
	if err != nil {
		return "", nil, false
	}
	defer postResp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(postResp.Body, 1<<20))
	if err != nil {
		return "", nil, false
	}
	var out map[string]any
	dec = json.NewDecoder(bytes.NewReader(respBody))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return "", nil, false
	}
	if asInt(out["code"], 0) != 200 {
		return "", nil, false
	}
	media, _ := out["url"].(string)
	media = strings.TrimSpace(media)
	parsed, err := url.Parse(media)
	if err != nil || parsed == nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", nil, false
	}
	if ext, ok := out["ext"]; ok && ext != nil && asString(ext) != "" {
		return "", nil, false
	}
	outHeaders := map[string]string{}
	for k, v := range base {
		if strings.EqualFold(k, "user-agent") || strings.EqualFold(k, "referer") {
			outHeaders[k] = v
		}
	}
	hasReferer := false
	for k := range outHeaders {
		if strings.EqualFold(k, "referer") {
			hasReferer = true
		}
	}
	if !hasReferer {
		outHeaders["Referer"] = pageURL
	}
	return media, outHeaders, true
}

func headerValue(headers map[string]string, name string) string {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

var webBootstrapRe = regexp.MustCompile(`(?is)<script\b[^>]*>\s*window\.__HHJX_BOOTSTRAP__\s*=\s*(\{[\s\S]*?\})\s*;?\s*</script\s*>`)

func fetchParserURL(ctx context.Context, target string, headers map[string]string) (string, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return "", false
	}
	ua := DefaultUserAgent
	for k, v := range headers {
		if strings.EqualFold(k, "user-agent") && strings.TrimSpace(v) != "" {
			ua = v
		}
	}
	req.Header.Set("User-Agent", ua)
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := (&http.Client{Timeout: 14 * time.Second}).Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", false
	}
	text := strings.TrimSpace(string(body))
	if strings.HasPrefix(text, "{") {
		if u := extractURLFromJSON([]byte(text)); u != "" {
			return u, true
		}
	}
	if m := mediaURLRe.FindString(text); m != "" {
		return strings.ReplaceAll(m, `\/`, "/"), true
	}
	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		if line := strings.SplitN(text, "\n", 2)[0]; looksLikeDirectMedia(line) {
			return strings.TrimSpace(line), true
		}
	}
	return "", false
}

func extractURLFromJSON(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return ""
	}
	var walk func(any, int) string
	walk = func(node any, depth int) string {
		if depth > 6 {
			return ""
		}
		switch t := node.(type) {
		case map[string]any:
			for _, key := range []string{"url", "URL", "playUrl", "play_url", "src"} {
				if s, ok := t[key].(string); ok {
					u := strings.TrimSpace(strings.ReplaceAll(s, `\/`, "/"))
					if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
						return u
					}
				}
			}
			for _, key := range []string{"data", "result", "video", "info"} {
				if child, ok := t[key]; ok {
					if s, ok := child.(string); ok {
						s = strings.TrimSpace(s)
						if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
							return s
						}
						if strings.HasPrefix(s, "{") {
							var nested any
							d2 := json.NewDecoder(strings.NewReader(s))
							d2.UseNumber()
							if d2.Decode(&nested) == nil {
								if u := walk(nested, depth+1); u != "" {
									return u
								}
							}
						}
					} else if u := walk(child, depth+1); u != "" {
						return u
					}
				}
			}
		case string:
			s := strings.TrimSpace(strings.ReplaceAll(t, `\/`, "/"))
			if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
				return s
			}
			if strings.HasPrefix(s, "{") {
				var nested any
				d2 := json.NewDecoder(strings.NewReader(s))
				d2.UseNumber()
				if d2.Decode(&nested) == nil {
					return walk(nested, depth+1)
				}
			}
		}
		return ""
	}
	return walk(v, 0)
}

func parseSpiderPage(raw string, site Site) (*PageResult, error) {
	text := strings.TrimSpace(raw)
	pr := &PageResult{Page: 1, PageCount: 1, Limit: 20}
	if text == "" {
		return pr, nil
	}
	m, err := parseJSONObject(text)
	if err != nil {
		return nil, fmt.Errorf("站源返回的数据格式无效")
	}
	pr.Page = asInt(m["page"], 1)
	pr.PageCount = asInt(m["pagecount"], 1)
	pr.Limit = asInt(m["limit"], 20)
	pr.Total = asInt(m["total"], 0)
	pr.Filters = parseFilters(m["filters"])
	for _, rawCat := range classesFromMap(m) {
		cm, ok := rawCat.(map[string]any)
		if !ok {
			continue
		}
		cat := categoryFromMap(cm)
		if cat.ID != "" && cat.Name != "" {
			pr.Categories = append(pr.Categories, cat)
		}
	}
	for _, rawItem := range listFromMap(m) {
		vm, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		item := itemFromMap(vm)
		item.SiteKey = site.Key
		item.SiteName = site.Name
		if item.ID != "" || item.Name != "" {
			pr.List = append(pr.List, item)
		}
	}
	if pr.Total == 0 {
		pr.Total = len(pr.List)
	}
	if pr.PageCount < 1 {
		pr.PageCount = 1
	}
	return pr, nil
}

func parseSpiderDetail(raw string, site Site) (*VodDetail, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, errors.New("站点未返回影片详情")
	}
	if strings.HasPrefix(text, "<") {
		return nil, errors.New("站点返回的详情格式不受支持")
	}
	var decoded any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		return nil, errors.New("站源返回的数据格式无效")
	}
	for depth := 0; depth < 6; depth++ {
		switch t := decoded.(type) {
		case string:
			s := strings.TrimSpace(t)
			if s == "" || strings.HasPrefix(s, "<") {
				return nil, errors.New("站点未返回影片详情")
			}
			var next any
			if err := json.Unmarshal([]byte(s), &next); err != nil {
				return nil, errors.New("站源返回的数据格式无效")
			}
			decoded = next
		case map[string]any:
			if _, hasList := t["list"]; hasList {
				goto done
			}
			next, hasData := t["data"]
			if !hasData {
				next, hasData = t["html"]
			}
			if !hasData {
				goto done
			}
			if code, ok := t["code"]; ok {
				cs := asString(code)
				if cs != "0" && cs != "200" && cs != "" {
					return nil, errors.New("站点未返回影片详情")
				}
			}
			decoded = next
		default:
			return nil, errors.New("站源返回的数据格式无效")
		}
	}
done:
	m, ok := decoded.(map[string]any)
	if !ok {
		return nil, errors.New("站源返回的数据格式无效")
	}
	list, ok := m["list"].([]any)
	if !ok || len(list) == 0 {
		return nil, errors.New("站点未返回影片详情")
	}
	var found *VodDetail
	for _, rawItem := range list {
		vm, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		d := detailFromMap(vm, site)
		if d.Item.Name != "" || len(d.Sources) > 0 {
			found = d
			break
		}
	}
	if found == nil {
		return nil, errors.New("站点未返回影片详情")
	}
	return found, nil
}

func parsePlayerContent(raw string) (*PlaySpec, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, errors.New("站源未返回播放地址")
	}
	if !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
		if strings.HasPrefix(text, "<") {
			return nil, errors.New("站源返回的内容不是播放地址")
		}
		if strings.Contains(text, "://") {
			return &PlaySpec{URL: text}, nil
		}
		if len([]rune(text)) <= 200 && !strings.ContainsAny(text, " \t\r\n") {
			return nil, errors.New(text)
		}
		return nil, errors.New("站源未返回播放地址")
	}
	m, err := parseJSONObject(text)
	if err != nil {
		return nil, errors.New("站源播放响应格式无效")
	}
	u := extractPlayURL(m["url"])
	if u == "" {
		for _, key := range []string{"msg", "message", "error", "tip", "tips", "toast"} {
			if s, ok := m[key].(string); ok {
				s = strings.TrimSpace(s)
				if s != "" && len([]rune(s)) <= 200 {
					return nil, errors.New(s)
				}
			}
		}
		return nil, errors.New("站源未返回播放地址")
	}
	spec := &PlaySpec{
		URL:    u,
		Parse:  asInt(m["parse"], 0),
		JX:     asInt(m["jx"], 0),
		Header: headerMap(m["header"]),
	}
	if spec.Header == nil {
		spec.Header = headerMap(m["headers"])
	}
	if spec.Parse != 1 {
		spec.Parse = 0
	}
	if spec.JX != 1 {
		spec.JX = 0
	}
	return spec, nil
}

func extractPlayURL(raw any) string {
	switch t := raw.(type) {
	case string:
		u := strings.TrimSpace(t)
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "rtmp") || strings.HasPrefix(u, "rtsp") || strings.HasPrefix(u, "file://") || strings.HasPrefix(u, "/") || strings.Contains(u, "://") {
			return u
		}
		return ""
	case map[string]any:
		values, ok := t["values"].([]any)
		if !ok {
			return ""
		}
		selected := -1
		if pos, ok := t["position"]; ok {
			selected = asInt(pos, 0)
		}
		var first, chosen string
		for i, item := range values {
			vm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			v := strings.TrimSpace(asString(vm["v"]))
			if !strings.Contains(v, "://") {
				continue
			}
			if first == "" {
				first = v
			}
			if i == selected {
				chosen = v
				break
			}
		}
		if chosen != "" {
			return chosen
		}
		return first
	case []any:
		var first string
		prev := ""
		for _, item := range t {
			s := strings.TrimSpace(asString(item))
			if strings.Contains(s, "://") {
				if first == "" {
					first = s
				}
				_ = prev
				break
			}
			prev = s
		}
		return first
	}
	return ""
}

// BuildDepotURL resolves a relative URL against a base.
func resolveAgainst(baseURL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || hasScheme(ref) {
		return ref
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return u.ResolveReference(r).String()
}
