package moviego

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveSources loads a set of public configuration addresses when
// LIVE_SOURCES=1 is set in the environment.
func TestLiveSources(t *testing.T) {
	if os.Getenv("LIVE_SOURCES") != "1" {
		t.Skip("set LIVE_SOURCES=1 to run")
	}
	urls := []string{
		"http://www.xn--sss604efuw.cc/tv",
		"https://www.y456y.com",
		"https://9280.kstore.vip/newwex.json",
		"https://9763.kstore.vip/aowu.json",
		"https://8815.kstore.vip/tvbox/wmz",
	}
	loader := NewSourceLoader()
	for _, u := range urls {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		raw, base, err := loader.Fetch(ctx, u)
		cancel()
		if err != nil {
			t.Errorf("%s: fetch: %v", u, err)
			continue
		}
		parsed, err := ParseSource(raw, base)
		if err != nil {
			t.Errorf("%s: parse: %v (raw %d bytes)", u, err, len(raw))
			continue
		}
		cfg := parsed.Config
		if cfg == nil {
			t.Logf("%s: depot with %d entries", u, len(parsed.Depot))
			continue
		}
		cms, jar, script := 0, 0, 0
		for _, s := range cfg.Sites {
			switch {
			case s.IsCMS():
				cms++
			case s.IsJarSource():
				jar++
			case s.IsScriptSource():
				script++
			}
		}
		t.Logf("%s: sites=%d (cms=%d jar=%d script=%d) parses=%d spider=%s", u, len(cfg.Sites), cms, jar, script, len(cfg.Parses), cfg.Spider)
	}
}
