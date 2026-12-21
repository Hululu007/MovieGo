package moviego

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

// MaxConfigBytes caps downloaded configuration documents.
const MaxConfigBytes = 24 << 20

// ConfigUserAgent identifies the app as a TVBox-style client when fetching
// configuration documents. Some providers return a config only to such clients.
const ConfigUserAgent = "okhttp/3.15"

// SourceLoader fetches configuration documents from URLs or local files.
type SourceLoader struct {
	Client *http.Client
}

// NewSourceLoader returns a loader with a 25s timeout.
func NewSourceLoader() *SourceLoader {
	return &SourceLoader{Client: &http.Client{Timeout: 25 * time.Second}}
}

var wrappedConfigURLRe = regexp.MustCompile(`(?i)^(https?://[^/\s]+)/(https?://.+)$`)

// NormalizeConfigURL rewrites repository web addresses to raw download links:
// GitHub blob/raw, Gitee blob and GitLab /-/blob become their raw counterparts.
// Proxy addresses that wrap a raw GitHub URL keep their proxy prefix, and
// internationalized host names are converted to ASCII.
func NormalizeConfigURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	if m := wrappedConfigURLRe.FindStringSubmatch(raw); m != nil {
		inner := NormalizeConfigURL(m[2])
		if u, err := url.Parse(inner); err == nil && strings.EqualFold(u.Hostname(), "raw.githubusercontent.com") {
			prefix := m[1]
			if pu, err := url.Parse(prefix); err == nil {
				prefix = asciiHostURL(pu)
			}
			return prefix + "/" + inner
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	host := strings.ToLower(u.Hostname())
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "github.com" && len(segs) >= 5 && (segs[2] == "blob" || segs[2] == "raw"):
		u.Host = "raw.githubusercontent.com"
		u.Path = "/" + strings.Join(append(append([]string{}, segs[:2]...), segs[3:]...), "/")
		u.RawPath = ""
	case host == "gitee.com" && len(segs) >= 5 && segs[2] == "blob":
		u.Path = "/" + strings.Join(append(append(append([]string{}, segs[:2]...), "raw"), segs[3:]...), "/")
		u.RawPath = ""
	case len(segs) >= 6 && segs[2] == "-" && segs[3] == "blob":
		u.Path = "/" + strings.Join(append(append(append([]string{}, segs[:2]...), "-", "raw"), segs[4:]...), "/")
		u.RawPath = ""
	}
	return asciiHostURL(u)
}

func asciiHostURL(u *url.URL) string {
	host := u.Hostname()
	if host == "" {
		return u.String()
	}
	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil || ascii == "" || ascii == host {
		return u.String()
	}
	if port := u.Port(); port != "" {
		u.Host = net.JoinHostPort(ascii, port)
	} else {
		u.Host = ascii
	}
	return u.String()
}

// Fetch downloads or reads a configuration. It returns the raw bytes and the
// base URL used to resolve relative addresses inside the document.
func (l *SourceLoader) Fetch(ctx context.Context, location string) ([]byte, string, error) {
	location = strings.TrimSpace(location)
	if location == "" {
		return nil, "", fmt.Errorf("配置地址不能为空")
	}
	if u, err := url.Parse(location); err == nil && u.Scheme == "file" {
		p := u.Path
		if u.Host != "" && u.Host != "localhost" {
			p = "//" + u.Host + p
		}
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
		return l.readFile(p)
	}
	if strings.HasPrefix(location, "/") || (len(location) > 2 && location[1] == ':' && (location[2] == '\\' || location[2] == '/')) {
		return l.readFile(location)
	}
	if !strings.HasPrefix(location, "http://") && !strings.HasPrefix(location, "https://") {
		// Treat other locations as local paths when they exist on disk.
		if _, err := os.Stat(location); err == nil {
			return l.readFile(location)
		}
		return nil, "", fmt.Errorf("配置地址需要以 http:// 或 https:// 开头")
	}
	target := NormalizeConfigURL(location)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", ConfigUserAgent)
	req.Header.Set("Accept", "*/*")
	resp, err := l.Client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载配置失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("下载配置失败：服务器返回 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxConfigBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取配置失败: %w", err)
	}
	if len(data) > MaxConfigBytes {
		return nil, "", fmt.Errorf("配置文件超过 24 MB 上限")
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return data, finalURL, nil
}

// ReadFile loads a local configuration file and returns its file:// base URL.
func (l *SourceLoader) ReadFile(path string) ([]byte, string, error) {
	return l.readFile(path)
}

func (l *SourceLoader) readFile(path string) ([]byte, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, "", fmt.Errorf("无法解析配置文件路径: %w", err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, "", fmt.Errorf("无法读取配置文件: %w", err)
	}
	if st.Size() > MaxConfigBytes {
		return nil, "", fmt.Errorf("配置文件超过 24 MB 上限")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, "", fmt.Errorf("无法读取配置文件: %w", err)
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	return data, u.String(), nil
}
