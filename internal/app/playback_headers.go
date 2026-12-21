package app

import (
	"net/url"
	"strings"
)

const playbackUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// withBrowserHeaderFallbacks adds a browser User-Agent and a site Referer only
// when the site did not provide them.
// Local/LAN URLs and non-HTTP schemes are left untouched.
func withBrowserHeaderFallbacks(headers map[string]string, rawURL string) map[string]string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return headers
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || host == "::1" || strings.HasPrefix(host, "127.") {
		return headers
	}
	has := func(name string) bool {
		for k := range headers {
			if strings.EqualFold(k, name) {
				return true
			}
		}
		return false
	}
	out := make(map[string]string, len(headers)+2)
	for k, v := range headers {
		out[k] = v
	}
	if !has("user-agent") {
		out["User-Agent"] = playbackUserAgent
	}
	if !has("referer") {
		out["Referer"] = u.Scheme + "://" + u.Host + "/"
	}
	return out
}

// playbackRequestHeaders adds browser fallbacks for VOD only. Live streams
// keep the headers from their playlist/config: many IPTV CDNs reject a
// browser User-Agent or Referer even though the stream URL is valid.
func playbackRequestHeaders(headers map[string]string, rawURL string, live bool) map[string]string {
	if live {
		return headers
	}
	return withBrowserHeaderFallbacks(headers, rawURL)
}
