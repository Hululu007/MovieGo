package moviego

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// LiveChannel is one playable live channel parsed from a playlist.
type LiveChannel struct {
	Name   string
	Group  string
	URL    string
	Logo   string
	EPG    string
	Header map[string]string
}

var (
	liveM3URe       = regexp.MustCompile(`(?im)^#EXT(?:M3U|INF)`)
	liveStreamExtRe = regexp.MustCompile(`(?i)\.(m3u8|flv|ts|mp4|mpd|mp3|aac)(\?|#|$)`)
	liveSchemeRe    = regexp.MustCompile(`(?i)(https?|rtmps?|rtsps?|udp|rtp|file)://`)
)

// FetchLiveText downloads or reads a live playlist.
func (l *SourceLoader) FetchLiveText(ctx context.Context, location string, header map[string]string) ([]byte, string, error) {
	location = strings.TrimSpace(location)
	if location == "" {
		return nil, "", fmt.Errorf("直播源地址不能为空")
	}
	if u, err := url.Parse(location); err == nil && u.Scheme == "file" {
		p := u.Path
		if u.Host != "" && u.Host != "localhost" {
			p = "//" + u.Host + p
		}
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("无法读取直播源文件: %w", err)
		}
		if len(data) > MaxConfigBytes {
			return nil, "", fmt.Errorf("直播源文件超过 24 MB 上限")
		}
		return data, location, nil
	}
	if strings.HasPrefix(location, "/") || (len(location) > 2 && location[1] == ':' && (location[2] == '\\' || location[2] == '/')) {
		data, err := os.ReadFile(location)
		if err != nil {
			return nil, "", fmt.Errorf("无法读取直播源文件: %w", err)
		}
		if len(data) > MaxConfigBytes {
			return nil, "", fmt.Errorf("直播源文件超过 24 MB 上限")
		}
		return data, location, nil
	}
	if !strings.HasPrefix(location, "http://") && !strings.HasPrefix(location, "https://") {
		if _, err := os.Stat(location); err == nil {
			data, err := os.ReadFile(location)
			if err != nil {
				return nil, "", fmt.Errorf("无法读取直播源文件: %w", err)
			}
			if len(data) > MaxConfigBytes {
				return nil, "", fmt.Errorf("直播源文件超过 24 MB 上限")
			}
			return data, location, nil
		}
		return nil, "", fmt.Errorf("直播源地址需要以 http:// 或 https:// 开头")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, NormalizeConfigURL(location), nil)
	if err != nil {
		return nil, "", err
	}
	ua := DefaultUserAgent
	for k, v := range header {
		if strings.EqualFold(k, "user-agent") && strings.TrimSpace(v) != "" {
			ua = v
		}
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	for k, v := range header {
		if strings.TrimSpace(v) == "" {
			continue
		}
		switch strings.ToLower(k) {
		case "host", "content-length":
			continue
		}
		req.Header.Set(k, v)
	}
	client := l.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载直播源失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("下载直播源失败：服务器返回 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxConfigBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取直播源失败: %w", err)
	}
	if len(data) > MaxConfigBytes {
		return nil, "", fmt.Errorf("直播源超过 24 MB 上限")
	}
	finalURL := location
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return data, finalURL, nil
}

// LoadLiveChannels loads all configured live sources and returns the merged
// channels. Failures for one source are collected but do not drop the rest.
func LoadLiveChannels(ctx context.Context, loader *SourceLoader, sources []LiveSource) ([]LiveChannel, []error) {
	type sourceResult struct {
		channels []LiveChannel
		err      error
	}
	results := make([]sourceResult, len(sources))
	sem := make(chan struct{}, 4)
	done := make(chan struct{}, len(sources))
	for i, src := range sources {
		go func(idx int, src LiveSource) {
			sem <- struct{}{}
			defer func() { <-sem; done <- struct{}{} }()
			if liveStreamExtRe.MatchString(src.URL) {
				ch := LiveChannel{
					Name:   src.Name,
					Group:  src.Group,
					URL:    src.URL,
					Logo:   src.Logo,
					EPG:    src.EPG,
					Header: src.Header,
				}
				if ch.Name == "" {
					ch.Name = src.URL
				}
				if ch.Group == "" {
					ch.Group = "未分组"
				}
				results[idx] = sourceResult{channels: []LiveChannel{ch}}
				return
			}
			raw, base, err := loader.FetchLiveText(ctx, src.URL, src.Header)
			if err != nil {
				results[idx] = sourceResult{err: fmt.Errorf("%s: %w", liveSourceLabel(src), err)}
				return
			}
			list := ParseLivePlaylist(string(raw), base, src)
			if len(list) == 0 {
				results[idx] = sourceResult{err: fmt.Errorf("%s: 未找到有效频道", liveSourceLabel(src))}
				return
			}
			results[idx] = sourceResult{channels: list}
		}(i, src)
	}
	for range sources {
		<-done
	}
	var channels []LiveChannel
	var errs []error
	seen := map[string]bool{}
	for _, res := range results {
		if res.err != nil {
			errs = append(errs, res.err)
			continue
		}
		for _, ch := range res.channels {
			key := ch.Group + "\x00" + ch.Name + "\x00" + ch.URL
			if seen[key] {
				continue
			}
			seen[key] = true
			channels = append(channels, ch)
		}
	}
	return channels, errs
}

func liveSourceLabel(src LiveSource) string {
	if strings.TrimSpace(src.Name) != "" {
		return strings.TrimSpace(src.Name)
	}
	return src.URL
}

// ParseLivePlaylist parses M3U, TVBox TXT or JSON playlists into channels.
func ParseLivePlaylist(content, baseURL string, defaults LiveSource) []LiveChannel {
	text := strings.TrimPrefix(content, "\ufeff")
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if list := parseJSONLivePlaylist(trimmed, baseURL, defaults); len(list) > 0 {
			return list
		}
	}
	upper := strings.ToUpper(trimmed)
	if strings.Contains(upper, "#EXT-X-TARGETDURATION") || strings.Contains(upper, "#EXT-X-STREAM-INF") || strings.Contains(upper, "#EXT-X-MEDIA-SEQUENCE") {
		// HLS media playlists list segments, not channels.
		return nil
	}
	if liveM3URe.MatchString(text) {
		return parseM3ULive(text, baseURL, defaults)
	}
	return parseTXTLive(text, baseURL, defaults)
}

func parseM3ULive(text, baseURL string, defaults LiveSource) []LiveChannel {
	var out []LiveChannel
	var pendingName, pendingGroup, pendingLogo string
	pendingHeaders := map[string]string{}
	var pending bool
	reset := func() {
		pendingName, pendingGroup, pendingLogo = "", "", ""
		pendingHeaders = map[string]string{}
		pending = false
	}
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "#EXTINF"):
			pending = true
			meta := ""
			if i := strings.Index(line, ":"); i >= 0 {
				meta = line[i+1:]
			}
			attrs := parseLiveAttrs(meta)
			pendingName = ""
			if comma := liveMetadataComma(meta); comma >= 0 {
				pendingName = strings.TrimSpace(meta[comma+1:])
			}
			if pendingName == "" {
				pendingName = attrs["tvg-name"]
			}
			pendingGroup = attrs["group-title"]
			if pendingGroup == "" {
				pendingGroup = attrs["tvg-group"]
			}
			pendingLogo = attrs["tvg-logo"]
			// Per-entry HTTP headers on #EXTINF (APTV style) also apply.
			if ua := strings.TrimSpace(attrs["http-user-agent"]); ua != "" {
				pendingHeaders["User-Agent"] = ua
			}
			if ref := strings.TrimSpace(attrs["http-referrer"]); ref != "" {
				pendingHeaders["Referer"] = ref
			}
			if ref := strings.TrimSpace(attrs["http-referer"]); ref != "" {
				pendingHeaders["Referer"] = ref
			}
		case strings.HasPrefix(upper, "#EXTGRP:"):
			pendingGroup = strings.TrimSpace(line[len("#EXTGRP:"):])
			pending = true
		case strings.HasPrefix(upper, "#EXTVLCOPT:"):
			opt := strings.TrimSpace(line[len("#EXTVLCOPT:"):])
			if i := strings.Index(opt, "="); i > 0 {
				key := strings.ToLower(strings.TrimSpace(opt[:i]))
				val := strings.TrimSpace(opt[i+1:])
				switch key {
				case "http-user-agent":
					pendingHeaders["User-Agent"] = val
				case "http-referrer", "http-referer":
					pendingHeaders["Referer"] = val
				}
			}
		case strings.HasPrefix(line, "#"):
			continue
		default:
			if !pending {
				continue
			}
			addr := resolveLiveAddress(line, baseURL)
			if !isLiveAddress(addr) {
				continue
			}
			name := pendingName
			if name == "" {
				name = addr
			}
			group := pendingGroup
			if group == "" {
				group = defaults.Group
			}
			if group == "" {
				group = "未分组"
			}
			logo := pendingLogo
			if logo == "" {
				logo = defaults.Logo
			}
			hdr := mergeLiveHeaders(defaults.Header, pendingHeaders)
			out = append(out, LiveChannel{
				Name:   name,
				Group:  group,
				URL:    addr,
				Logo:   logo,
				EPG:    defaults.EPG,
				Header: hdr,
			})
			reset()
		}
	}
	return out
}

func parseTXTLive(text, baseURL string, defaults LiveSource) []LiveChannel {
	var out []LiveChannel
	group := defaults.Group
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		comma := strings.Index(line, ",")
		if comma < 1 {
			continue
		}
		name := strings.TrimSpace(line[:comma])
		rest := strings.TrimSpace(line[comma+1:])
		if strings.EqualFold(rest, "#genre#") {
			if name != "" {
				group = name
			}
			continue
		}
		for _, part := range splitLiveAddresses(rest) {
			addr := resolveLiveAddress(part, baseURL)
			if name == "" || !isLiveAddress(addr) {
				continue
			}
			g := group
			if g == "" {
				g = "未分组"
			}
			out = append(out, LiveChannel{
				Name:   name,
				Group:  g,
				URL:    addr,
				Logo:   defaults.Logo,
				EPG:    defaults.EPG,
				Header: mergeLiveHeaders(defaults.Header, nil),
			})
		}
	}
	return out
}

func parseJSONLivePlaylist(text, baseURL string, defaults LiveSource) []LiveChannel {
	var root any
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return nil
	}
	base, _ := url.Parse(strings.TrimSpace(baseURL))
	if base != nil && base.Scheme == "" {
		base = nil
	}
	var out []LiveChannel
	seen := map[string]bool{}
	var visit func(v any, group string)
	addChannel := func(name, rawURL, g, logo string) {
		addr := resolveLiveAddress(rawURL, baseURL)
		if name == "" || !isLiveAddress(addr) {
			return
		}
		if g == "" {
			g = defaults.Group
		}
		if g == "" {
			g = "未分组"
		}
		if logo == "" {
			logo = defaults.Logo
		}
		key := g + "\x00" + name + "\x00" + addr
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, LiveChannel{Name: name, Group: g, URL: addr, Logo: logo, EPG: defaults.EPG, Header: mergeLiveHeaders(defaults.Header, nil)})
	}
	visit = func(v any, group string) {
		switch t := v.(type) {
		case []any:
			for _, item := range t {
				visit(item, group)
			}
		case map[string]any:
			g := mapStr(t, "group")
			if g == "" {
				g = group
			}
			logo := mapStr(t, "logo")
			name := mapStr(t, "name", "title")
			if u := mapStr(t, "url"); u != "" {
				addChannel(name, u, g, logo)
			}
			if urls, ok := t["urls"].([]any); ok {
				for _, item := range urls {
					if u := strings.TrimSpace(asString(item)); u != "" {
						addChannel(name, u, g, logo)
					}
				}
			}
			if groups, ok := t["groups"].([]any); ok {
				childGroup := g
				if childGroup == "" {
					childGroup = name
				}
				for _, item := range groups {
					visit(item, childGroup)
				}
			}
			if channels, ok := t["channels"].([]any); ok {
				for _, item := range channels {
					visit(item, g)
				}
			}
			if lives, ok := t["lives"].([]any); ok {
				for _, item := range lives {
					visit(item, g)
				}
			}
		}
	}
	visit(root, defaults.Group)
	return out
}

func parseLiveAttrs(s string) map[string]string {
	out := map[string]string{}
	re := regexp.MustCompile(`([\w-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s,]+))`)
	for _, m := range re.FindAllStringSubmatch(s, -1) {
		val := m[2]
		if val == "" {
			val = m[3]
		}
		if val == "" {
			val = m[4]
		}
		out[strings.ToLower(m[1])] = val
	}
	return out
}

func liveMetadataComma(s string) int {
	var quote rune
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ',':
			return i
		}
	}
	return -1
}

func splitLiveAddresses(s string) []string {
	var out []string
	last := 0
	for _, loc := range liveSchemeRe.FindAllStringIndex(s, -1) {
		idx := loc[0]
		if idx > 0 && s[idx-1] == '#' {
			out = append(out, s[last:idx-1])
			last = idx
		}
	}
	out = append(out, s[last:])
	var cleaned []string
	for _, part := range out {
		if p := strings.TrimSpace(part); p != "" {
			cleaned = append(cleaned, p)
		}
	}
	return cleaned
}

func resolveLiveAddress(raw, baseURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if liveSchemeRe.MatchString(raw) {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		if u, err := url.Parse(baseURL); err == nil && u.Scheme != "" {
			return u.Scheme + ":" + raw
		}
		return "https:" + raw
	}
	if u, err := url.Parse(baseURL); err == nil && u.Scheme != "" {
		if ref, err := url.Parse(raw); err == nil {
			return u.ResolveReference(ref).String()
		}
	}
	return raw
}

func isLiveAddress(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	return liveSchemeRe.MatchString(raw)
}

func mergeLiveHeaders(base, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, layer := range []map[string]string{base, extra} {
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
