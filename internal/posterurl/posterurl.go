// Package posterurl parses picture URLs returned by TVBox-compatible sites.
//
// TVBox spiders often append request headers to a picture address:
//
//	https://host/a.jpg@Referer=https://x/@User-Agent=Mozilla/5.0 (...)
//	https://host/a.jpg@Headers={"Referer":"https://x"}
//	https://host/a.jpg@Cookie=a=1; b=2
//
// The real image URL is the part before the first marker; the markers carry
// per-image request headers that must be sent when downloading the image.
package posterurl

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Source is the parsed form of a picture address.
type Source struct {
	// URL is the address to request, with any @header suffix removed.
	URL string
	// Headers are the normalized headers declared in the suffix.
	Headers map[string]string
	// FallbackURL is the original picture when URL is a relay such as
	// https://host/db.php?url=<original>. Empty when there is no relay.
	FallbackURL string
}

var markers = []string{
	"@Headers=",
	"@Cookie=",
	"@Referer=",
	"@User-Agent=",
}

// Parse splits pic into its real URL, headers and relay fallback.
func Parse(pic string) Source {
	raw := strings.TrimSpace(pic)
	if raw == "" {
		return Source{}
	}
	urlPart, _ := SplitSuffix(raw)
	headers := map[string]string{}

	if rest, ok := after(raw, "@Headers="); ok {
		var decoded any
		dec := json.NewDecoder(strings.NewReader(rest))
		dec.UseNumber()
		if dec.Decode(&decoded) == nil {
			if obj, ok := decoded.(map[string]any); ok {
				for k, v := range obj {
					if k == "" || v == nil {
						continue
					}
					val := fmt.Sprint(v)
					if n, ok := v.(json.Number); ok {
						val = n.String()
					}
					if val = strings.TrimSpace(val); val != "" {
						headers[fixHeader(k)] = val
					}
				}
			}
		}
	}
	if val, ok := markerValue(raw, "@Cookie="); ok {
		headers["Cookie"] = val
	}
	if val, ok := markerValue(raw, "@Referer="); ok {
		headers["Referer"] = val
	}
	if val, ok := markerValue(raw, "@User-Agent="); ok {
		headers["User-Agent"] = val
	}

	return Source{
		URL:         urlPart,
		Headers:     headers,
		FallbackURL: RelayTarget(urlPart),
	}
}

// SplitSuffix returns the URL part before the first @header marker and the
// untouched suffix, if any. Without a known marker the whole address is URL.
func SplitSuffix(pic string) (urlPart, suffix string) {
	raw := strings.TrimSpace(pic)
	idx := -1
	for _, m := range markers {
		if i := strings.Index(raw, m); i >= 0 && (idx < 0 || i < idx) {
			idx = i
		}
	}
	if idx < 0 {
		return raw, ""
	}
	return strings.TrimSpace(raw[:idx]), raw[idx:]
}

// RelayTarget returns the http(s) URL carried in a relay query string.
func RelayTarget(rawURL string) string {
	q := strings.IndexByte(rawURL, '?')
	if q < 0 {
		return ""
	}
	for _, part := range strings.Split(rawURL[q+1:], "&") {
		val, ok := strings.CutPrefix(part, "url=")
		if !ok {
			continue
		}
		if decoded, err := url.PathUnescape(val); err == nil {
			val = decoded
		}
		if strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://") {
			return val
		}
	}
	return ""
}

func after(raw, marker string) (string, bool) {
	i := strings.Index(raw, marker)
	if i < 0 {
		return "", false
	}
	return raw[i+len(marker):], true
}

func markerValue(raw, marker string) (string, bool) {
	rest, ok := after(raw, marker)
	if !ok {
		return "", false
	}
	if end := strings.IndexByte(rest, '@'); end >= 0 {
		rest = rest[:end]
	}
	rest = strings.TrimSpace(rest)
	return rest, rest != ""
}

func fixHeader(key string) string {
	k := strings.TrimSpace(key)
	switch strings.ToLower(k) {
	case "ua", "user-agent":
		return "User-Agent"
	case "referer", "referrer":
		return "Referer"
	case "cookie":
		return "Cookie"
	}
	return k
}
