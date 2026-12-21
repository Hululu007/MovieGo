package moviego

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Site is one content site from a TVBox configuration.
type Site struct {
	Key         string
	OriginalKey string
	Name        string
	Type        int
	API         string
	Searchable  int
	QuickSearch int
	Filterable  int
	Ext         string
	Jar         string
	PlayURL     string
	Categories  []string
	Header      map[string]string
	Icon        string
	Logo        string
	Flags       []string
}

// IsJarSource reports whether the site runs a Java spider class.
func (s Site) IsJarSource() bool {
	return s.Type != 4 && strings.HasPrefix(strings.TrimSpace(s.API), "csp_")
}

// IsScriptSource reports whether the site runs a script spider (js, py, php).
func (s Site) IsScriptSource() bool {
	if s.Type == 4 || s.Type == 0 || s.Type == 1 {
		return false
	}
	a := strings.ToLower(strings.TrimSpace(s.API))
	if strings.HasPrefix(a, "csp_") {
		return false
	}
	if i := strings.IndexAny(a, "?#"); i >= 0 {
		a = a[:i]
	}
	return strings.HasSuffix(a, ".js") || strings.HasSuffix(a, ".py") || strings.HasSuffix(a, ".php")
}

// UsesCompanion reports whether the site is executed by the bridge service.
func (s Site) UsesCompanion() bool {
	return s.Type != 4 && (s.Type == 3 || s.IsJarSource() || s.IsScriptSource())
}

// CMSEndpoint returns the HTTP endpoint used by a CMS-style site. Type 4
// sites only use api; other sites may carry the endpoint in ext or in a JSON
// ext object when api is not an HTTP address.
func (s Site) CMSEndpoint() string {
	a := strings.TrimSpace(s.API)
	if strings.HasPrefix(a, "http://") || strings.HasPrefix(a, "https://") {
		return a
	}
	if s.Type == 4 {
		return ""
	}
	ext := strings.TrimSpace(s.Ext)
	if strings.HasPrefix(ext, "http://") || strings.HasPrefix(ext, "https://") {
		return ext
	}
	if strings.HasPrefix(ext, "{") && strings.HasSuffix(ext, "}") {
		if m, err := parseJSONObject(ext); err == nil {
			for _, key := range []string{"url", "api", "site"} {
				if c := strings.TrimSpace(asString(m[key])); strings.HasPrefix(c, "http://") || strings.HasPrefix(c, "https://") {
					return c
				}
			}
		}
	}
	return ""
}

// IsCMS reports whether the site is a plain HTTP CMS endpoint (type 0, 1 or 4).
func (s Site) IsCMS() bool {
	if s.UsesCompanion() {
		return false
	}
	return s.CMSEndpoint() != ""
}

// Supported reports whether this client can execute the site.
func (s Site) Supported() bool {
	return s.IsCMS() || s.UsesCompanion()
}

// SupportsSearch reports whether the site can be searched.
func (s Site) SupportsSearch() bool {
	return s.Searchable != 0 && strings.TrimSpace(s.API) != "" && s.Supported()
}

// Kind returns a short label for badges in the UI.
func (s Site) Kind() string {
	switch {
	case s.IsJarSource():
		return ""
	case s.IsScriptSource():
		return "脚本"
	case s.Type == 4:
		return "HTTP"
	case s.Type == 1:
		return "JSON"
	case s.Type == 0:
		return "XML"
	}
	return "CMS"
}

// Parse is one playback parser from a configuration.
type Parse struct {
	Name   string
	Type   int
	URL    string
	Ext    string
	Header map[string]string
}

// LiveSource is one live playlist entry from a configuration.
type LiveSource struct {
	Name   string
	Group  string
	URL    string
	EPG    string
	Logo   string
	Header map[string]string
}

// Config is a parsed TVBox configuration.
type Config struct {
	Spider    string
	Wallpaper string
	Sites     []Site
	Parses    []Parse
	Flags     []string
	Lives     []LiveSource
	Title     string
}

// DepotEntry is one entry of a multi-warehouse (depot) config list.
type DepotEntry struct {
	Name string
	URL  string
	Note string
}

// ParsedSource is the result of parsing a configuration document.
type ParsedSource struct {
	Config *Config
	Depot  []DepotEntry
}

var (
	// ErrInvalidConfig reports a document that is not a TVBox configuration.
	ErrInvalidConfig = errors.New("无法识别的配置格式，请提供 JSON 或 Base64 配置")
	// ErrDepot reports a multi-warehouse document whose entries need a choice.
	ErrDepot = errors.New("这是一个多仓配置，请选择要导入的仓库")
)

// markerRe finds the 8-character marker that precedes Base64 configuration
// payloads, including ones appended to an image file.
var markerRe = regexp.MustCompile(`[A-Za-z0-9]{8}\*\*`)

var preRe = regexp.MustCompile(`(?is)<pre[^>]*>([\s\S]*?)</pre>`)

// DecodeConfigText decodes plain, Base64, marker Base64, 2423-encrypted or
// image-embedded configuration text into strict JSON bytes.
func DecodeConfigText(raw []byte) ([]byte, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil, ErrInvalidConfig
	}
	if m := preRe.FindStringSubmatch(text); len(m) == 2 {
		if inner := strings.TrimSpace(m[1]); inner != "" {
			text = inner
		}
	}
	if strings.HasPrefix(text, "2423") {
		if plain, ok := decrypt2423(text); ok {
			text = strings.TrimSpace(plain)
		}
	}
	if jsonLooksStructured(text) {
		return finishConfigJSON(text)
	}
	// Marker Base64: either a plain marker at the start or data appended after
	// an image or other wrapper. Try each marker candidate until one decodes.
	for _, loc := range markerRe.FindAllStringIndex(text, 8) {
		payload := strings.TrimSpace(text[loc[1]:])
		if out, ok := decodeMarkerPayload(payload); ok {
			return out, nil
		}
	}
	if idx := strings.Index(text[:min(len(text), 64)], "**"); idx >= 0 {
		if out, ok := decodeMarkerPayload(text[idx+2:]); ok {
			return out, nil
		}
	}
	if decoded, ok := tryBase64(text); ok {
		t := strings.TrimSpace(string(decoded))
		if strings.HasPrefix(t, "2423") {
			if plain, ok := decrypt2423(t); ok {
				t = strings.TrimSpace(plain)
			}
		}
		if jsonLooksStructured(t) {
			return finishConfigJSON(t)
		}
		if jsonBytes, err := DecodeConfigText(decoded); err == nil {
			return jsonBytes, nil
		}
	}
	return nil, ErrInvalidConfig
}

// decodeMarkerPayload decodes the Base64 body that follows a marker.
func decodeMarkerPayload(payload string) ([]byte, bool) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, payload)
	if clean == "" {
		return nil, false
	}
	// Keep only the leading Base64 run; binary trailers after an image are dropped.
	end := 0
	for end < len(clean) {
		c := clean[end]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '-' || c == '_' || c == '=' {
			end++
			continue
		}
		break
	}
	clean = clean[:end]
	if len(clean) < 8 {
		return nil, false
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		out, err := enc.DecodeString(clean)
		if err != nil || len(out) == 0 {
			continue
		}
		t := strings.TrimSpace(string(bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})))
		if strings.HasPrefix(t, "2423") {
			if plain, ok := decrypt2423(t); ok {
				t = strings.TrimSpace(plain)
			}
		}
		if jsonLooksStructured(t) {
			if cleaned, err := finishConfigJSON(t); err == nil {
				return cleaned, true
			}
		}
	}
	return nil, false
}

// finishConfigJSON sanitizes relaxed JSON and validates that it decodes.
func finishConfigJSON(text string) ([]byte, error) {
	cleaned := sanitizeLenientJSON(text)
	dec := json.NewDecoder(strings.NewReader(cleaned))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, ErrInvalidConfig
	}
	switch v.(type) {
	case map[string]any, []any:
		return []byte(cleaned), nil
	}
	return nil, ErrInvalidConfig
}

func tryBase64(s string) ([]byte, bool) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, s)
	if len(clean) < 8 {
		return nil, false
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if out, err := enc.DecodeString(clean); err == nil && len(out) > 0 {
			return out, true
		}
	}
	return nil, false
}

// decrypt2423 opens the hex encoded AES-128-CBC config envelope.
func decrypt2423(text string) (string, bool) {
	s := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, text)
	if !strings.HasPrefix(s, "2423") {
		return "", false
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", false
	}
	keyEnd := strings.Index(s[4:], "2324")
	if keyEnd < 0 {
		return "", false
	}
	dataStart := 4 + keyEnd + 4
	ivStart := len(s) - 26
	if ivStart <= dataStart {
		return "", false
	}
	cipherHex := s[dataStart:ivStart]
	if cipherHex == "" || len(cipherHex)%32 != 0 {
		return "", false
	}
	keyBytes, err := hex.DecodeString(s[:dataStart])
	if err != nil {
		return "", false
	}
	key := strings.NewReplacer("$#", "", "#$", "").Replace(string(keyBytes))
	ivBytes, err := hex.DecodeString(s[ivStart:])
	if err != nil {
		return "", false
	}
	iv := string(ivBytes)
	data, err := hex.DecodeString(cipherHex)
	if err != nil {
		return "", false
	}
	block, err := aes.NewCipher(pad16(key))
	if err != nil {
		return "", false
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return "", false
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, pad16(iv)).CryptBlocks(plain, data)
	plain, ok := pkcs7Unpad(plain)
	if !ok {
		return "", false
	}
	return string(plain), true
}

func pad16(s string) []byte {
	b := []byte(s + "0000000000000000")
	if len(b) > 16 {
		b = b[:16]
	}
	return b
}

func pkcs7Unpad(data []byte) ([]byte, bool) {
	if len(data) == 0 {
		return nil, false
	}
	pad := int(data[len(data)-1])
	if pad < 1 || pad > 16 || pad > len(data) {
		return nil, false
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, false
		}
	}
	return data[:len(data)-pad], true
}

// ParseSource parses a TVBox configuration or depot document.
func ParseSource(raw []byte, baseURL string) (*ParsedSource, error) {
	jsonBytes, err := DecodeConfigText(raw)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(jsonBytes))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("配置 JSON 解析失败: %w", err)
	}
	top, ok := root.(map[string]any)
	if !ok {
		if list, ok := root.([]any); ok {
			top = map[string]any{"sites": list}
		} else {
			return nil, ErrInvalidConfig
		}
	}

	base := parseBaseURL(baseURL)

	// Depot entries may come from "urls" or from url-only entries in "sites".
	var depot []DepotEntry
	if urls, ok := top["urls"].([]any); ok {
		for _, item := range urls {
			if e, ok := depotEntryOf(item, base); ok {
				depot = append(depot, e)
			}
		}
	}
	var siteMaps []map[string]any
	depotRefs := 0
	if sites, ok := top["sites"].([]any); ok {
		for _, item := range sites {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			api := mapStr(m, "api")
			if _, hasType := m["type"]; !hasType && api == "" && mapStr(m, "url") != "" {
				depotRefs++
				continue
			}
			siteMaps = append(siteMaps, m)
		}
	}
	if len(siteMaps) == 0 && (len(depot) > 0 || depotRefs > 0) {
		if sites, ok := top["sites"].([]any); ok && len(depot) > 0 {
			// keep urls only unless there are also url-only site entries
			for _, item := range sites {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if _, hasType := m["type"]; !hasType && mapStr(m, "api") == "" {
					if e, ok := depotEntryOf(m, base); ok {
						depot = append(depot, e)
					}
				}
			}
		} else if len(depot) == 0 {
			if sites, ok := top["sites"].([]any); ok {
				for _, item := range sites {
					if e, ok := depotEntryOf(item, base); ok {
						depot = append(depot, e)
					}
				}
			}
		}
		if len(depot) == 0 {
			return nil, ErrDepot
		}
		return &ParsedSource{Depot: depot}, nil
	}

	cfg := &Config{
		Spider:    mapStr(top, "spider"),
		Wallpaper: mapStr(top, "wallpaper"),
		Title:     mapStr(top, "name", "title"),
	}
	cfg.Spider = resolveResource(base, cfg.Spider, ".jar")
	if f, ok := top["flags"].([]any); ok {
		for _, v := range f {
			if s := strings.TrimSpace(asString(v)); s != "" {
				cfg.Flags = append(cfg.Flags, s)
			}
		}
	}
	cfg.Lives = parseLives(top["lives"], base)
	if parses, ok := top["parses"].([]any); ok {
		for _, item := range parses {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			p := Parse{
				Name:   mapStr(m, "name"),
				Type:   asInt(m["type"], 0),
				URL:    resolveParseURL(base, mapStr(m, "url")),
				Ext:    extToString(m["ext"]),
				Header: headerMap(m["header"]),
			}
			if p.URL == "" {
				continue
			}
			cfg.Parses = append(cfg.Parses, p)
		}
	}

	for _, m := range siteMaps {
		api := strings.TrimSpace(mapStr(m, "api"))
		if api == "" {
			continue
		}
		key := mapStr(m, "key")
		if key == "" {
			key = fmt.Sprintf("site_%d", len(cfg.Sites)+1)
		}
		name := mapStr(m, "name")
		if name == "" {
			name = key
		}
		site := Site{
			Key:         key,
			OriginalKey: key,
			Name:        name,
			Type:        asInt(m["type"], 0),
			API:         resolveSiteAPI(base, api),
			Searchable:  asInt(m["searchable"], 1),
			QuickSearch: asInt(m["quickSearch"], 1),
			Filterable:  asInt(m["filterable"], 1),
			Icon:        resolveURLString(base, mapStr(m, "icon", "logo")),
			Logo:        resolveURLString(base, mapStr(m, "logo")),
			Header:      headerMap(m["header"]),
			Flags:       cfg.Flags,
		}
		jar := mapStr(m, "jar")
		if jar == "" {
			jar = cfg.Spider
		}
		site.Jar = resolveJar(base, jar)
		site.Ext = resolveExt(base, site, extToString(m["ext"]))
		site.PlayURL = resolveParseURL(base, mapStr(m, "playUrl"))
		if cats, ok := m["categories"].([]any); ok {
			for _, c := range cats {
				if s := strings.TrimSpace(asString(c)); s != "" {
					site.Categories = append(site.Categories, s)
				}
			}
		}
		cfg.Sites = append(cfg.Sites, site)
	}
	if len(cfg.Sites) == 0 && len(cfg.Parses) == 0 && len(cfg.Lives) == 0 {
		return nil, ErrInvalidConfig
	}
	return &ParsedSource{Config: cfg}, nil
}

// parseLives flattens TVBox live entries, including nested groups and channels,
// into a list of playlists or direct channel addresses.
func parseLives(v any, base *url.URL) []LiveSource {
	var out []LiveSource
	var visit func(item map[string]any, group, epg, logo string, headers map[string]string)
	visit = func(item map[string]any, group, epg, logo string, headers map[string]string) {
		g := mapStr(item, "group")
		if g == "" {
			g = group
		}
		e := mapStr(item, "epg")
		if e == "" {
			e = epg
		}
		l := mapStr(item, "logo")
		if l == "" {
			l = logo
		}
		merged := map[string]string{}
		for k, val := range headers {
			merged[k] = val
		}
		for k, val := range headerMap(item["header"]) {
			merged[k] = val
		}
		if ua := mapStr(item, "ua", "userAgent"); ua != "" {
			merged["User-Agent"] = ua
		}
		if groups, ok := item["groups"].([]any); ok {
			childGroup := g
			if childGroup == "" {
				childGroup = mapStr(item, "name")
			}
			for _, raw := range groups {
				if m, ok := raw.(map[string]any); ok {
					visit(m, childGroup, e, l, merged)
				}
			}
			return
		}
		if channels, ok := item["channels"].([]any); ok {
			for _, raw := range channels {
				if m, ok := raw.(map[string]any); ok {
					visit(m, g, e, l, merged)
				}
			}
			return
		}
		var urls []string
		if u := resolveURLString(base, mapStr(item, "url")); u != "" {
			urls = append(urls, u)
		}
		if arr, ok := item["urls"].([]any); ok {
			for _, raw := range arr {
				if u := resolveURLString(base, strings.TrimSpace(asString(raw))); u != "" {
					urls = append(urls, u)
				}
			}
		}
		if len(urls) == 0 {
			return
		}
		var hdr map[string]string
		if len(merged) > 0 {
			hdr = merged
		}
		for _, u := range urls {
			out = append(out, LiveSource{
				Name:   mapStr(item, "name"),
				Group:  g,
				URL:    u,
				EPG:    e,
				Logo:   l,
				Header: hdr,
			})
		}
	}
	switch t := v.(type) {
	case []any:
		for _, raw := range t {
			if m, ok := raw.(map[string]any); ok {
				visit(m, "", "", "", nil)
			}
		}
	case map[string]any:
		visit(t, "", "", "", nil)
	}
	return out
}

func depotEntryOf(item any, base *url.URL) (DepotEntry, bool) {
	switch t := item.(type) {
	case string:
		u := resolveURLString(base, strings.TrimSpace(t))
		if u == "" {
			return DepotEntry{}, false
		}
		return DepotEntry{Name: depotName(u), URL: u}, true
	case map[string]any:
		u := resolveURLString(base, mapStr(t, "url", "api"))
		if u == "" {
			return DepotEntry{}, false
		}
		name := mapStr(t, "name", "title")
		if name == "" {
			name = depotName(u)
		}
		return DepotEntry{Name: name, URL: u, Note: mapStr(t, "note", "desc", "description")}, true
	}
	return DepotEntry{}, false
}

func depotName(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

func extToString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case map[string]any, []any:
		if b, err := json.Marshal(t); err == nil {
			return string(b)
		}
	}
	return asString(v)
}

func parseBaseURL(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return nil
	}
	return u
}

func hasScheme(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "data:") || strings.HasPrefix(s, "file:")
}

func resolveURLString(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || base == nil || hasScheme(raw) {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return base.Scheme + ":" + raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(ref).String()
}

func resolveSiteAPI(base *url.URL, api string) string {
	api = strings.TrimSpace(api)
	if base == nil || api == "" || hasScheme(api) {
		return api
	}
	if strings.HasPrefix(api, "csp_") {
		return api
	}
	lower := strings.ToLower(api)
	if strings.Contains(lower, ".js") || strings.Contains(lower, ".py") || strings.Contains(lower, ".php") || strings.Contains(lower, "/") {
		return resolveURLString(base, api)
	}
	return api
}

func resolveResource(base *url.URL, raw string, suffix string) string {
	raw = strings.TrimSpace(raw)
	if base == nil || raw == "" || hasScheme(raw) {
		return raw
	}
	if strings.HasPrefix(raw, "csp_") {
		return raw
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, suffix) || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		return resolveURLString(base, raw)
	}
	return raw
}

func resolveJar(base *url.URL, jar string) string {
	jar = strings.TrimSpace(jar)
	if jar == "" || base == nil || hasScheme(jar) {
		return jar
	}
	parts := strings.Split(jar, ";")
	head := parts[0]
	if head != "" && !strings.HasPrefix(head, "csp_") {
		if strings.Contains(strings.ToLower(head), ".jar") || strings.HasPrefix(head, "./") || strings.HasPrefix(head, "../") || strings.Contains(head, "/") {
			parts[0] = resolveURLString(base, head)
			return strings.Join(parts, ";")
		}
	}
	return jar
}

func resolveParseURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	if strings.HasPrefix(raw, "json:") {
		return "json:" + resolveParseURL(base, strings.TrimSpace(raw[len("json:"):]))
	}
	if base == nil || hasScheme(raw) || strings.HasPrefix(raw, "csp_") {
		return raw
	}
	if strings.Contains(raw, "/") || strings.Contains(raw, ".") || strings.Contains(raw, "?") {
		return resolveURLString(base, raw)
	}
	return raw
}

func resolveExt(base *url.URL, site Site, ext string) string {
	ext = strings.TrimSpace(ext)
	if ext == "" || base == nil {
		return ext
	}
	if strings.HasPrefix(ext, "{") || strings.HasPrefix(ext, "[") {
		var v any
		dec := json.NewDecoder(strings.NewReader(ext))
		dec.UseNumber()
		if err := dec.Decode(&v); err == nil {
			v = absolutizeExtValue(v, base, "")
			if b, err := json.Marshal(v); err == nil {
				return string(b)
			}
		}
		return ext
	}
	if strings.Contains(ext, "$$$") {
		return ext
	}
	if hasScheme(ext) {
		return ext
	}
	lower := strings.ToLower(ext)
	if site.IsScriptSource() && (strings.Contains(lower, ".js") || strings.Contains(lower, ".py") || strings.Contains(lower, ".php") || strings.HasPrefix(ext, "./") || strings.HasPrefix(ext, "../") || strings.HasPrefix(ext, "/")) {
		return resolveURLString(base, ext)
	}
	if strings.HasPrefix(ext, "./") || strings.HasPrefix(ext, "../") || strings.HasPrefix(ext, "/") {
		return resolveURLString(base, ext)
	}
	return ext
}

func absolutizeExtValue(v any, base *url.URL, key string) any {
	switch t := v.(type) {
	case string:
		switch key {
		case "userScript", "userScriptUrl", "script", "scriptUrl":
			if !hasScheme(t) && base != nil {
				return resolveURLString(base, t)
			}
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = absolutizeExtValue(val, base, k)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = absolutizeExtValue(val, base, "")
		}
		return out
	}
	return v
}
