package moviego

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveBridge exercises configuration loading and Java spider calls against
// public sources when LIVE_BRIDGE=1 is set.
func TestLiveBridge(t *testing.T) {
	if os.Getenv("LIVE_BRIDGE") != "1" {
		t.Skip("set LIVE_BRIDGE=1 to run")
	}
	_ = os.Setenv("MOVIEGO_BRIDGE", filepath.Join("..", "..", "resources", "bridge"))
	dataDir := t.TempDir()
	bridge := NewBridge(filepath.Join("..", "..", "resources"), dataDir)
	defer bridge.Close()
	svc := NewService(bridge)
	loader := NewSourceLoader()
	urls := []string{
		"http://www.xn--sss604efuw.cc/tv",
		"https://www.y456y.com",
		"https://9280.kstore.vip/newwex.json",
		"https://9763.kstore.vip/aowu.json",
		"https://8815.kstore.vip/tvbox/wmz",
	}
	ctx := context.Background()
	for _, u := range urls {
		fctx, cancel := context.WithTimeout(ctx, 40*time.Second)
		raw, base, err := loader.Fetch(fctx, u)
		cancel()
		if err != nil {
			t.Errorf("%s: fetch: %v", u, err)
			continue
		}
		parsed, err := ParseSource(raw, base)
		if err != nil || parsed.Config == nil {
			t.Errorf("%s: parse: %v", u, err)
			continue
		}
		cfg := parsed.Config
		svc.SetConfig(cfg, u)
		tried := 0
		for _, site := range cfg.Sites {
			if !site.UsesCompanion() || tried >= 3 {
				continue
			}
			if skipForLive(site) {
				continue
			}
			tried++
			sctx, cancel := context.WithTimeout(ctx, 110*time.Second)
			pr, err := svc.Home(sctx, site)
			cancel()
			if err != nil {
				var be *BridgeError
				if errors.As(err, &be) {
					t.Logf("[%s] site %q home error: %v (stage=%s detail=%s)", u, site.Name, err, be.Stage, trimForLog(be.Detail))
				} else {
					t.Logf("[%s] site %q home error: %v", u, site.Name, err)
				}
				continue
			}
			t.Logf("[%s] site %q key=%s kind=%s home: cats=%d list=%d", u, site.Name, site.Key, site.Kind(), len(pr.Categories), len(pr.List))
			if len(pr.Categories) > 0 {
				cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
				cp, err := svc.Category(cctx, site, pr.Categories[0].ID, 1)
				cancel()
				if err != nil {
					t.Logf("  category error: %v", err)
					continue
				}
				t.Logf("  category %q: list=%d page=%d/%d", pr.Categories[0].Name, len(cp.List), cp.Page, cp.PageCount)
				var pick *VodItem
				for i := range cp.List {
					if cp.List[i].ID != "" {
						pick = &cp.List[i]
						break
					}
				}
				if pick == nil {
					continue
				}
				dctx, cancel := context.WithTimeout(ctx, 60*time.Second)
				d, err := svc.Detail(dctx, site, pick.ID)
				cancel()
				if err != nil {
					t.Logf("  detail error: %v", err)
					continue
				}
				t.Logf("  detail %q: content=%d runes sources=%d", d.Item.Name, len([]rune(d.Content)), len(d.Sources))
				if len(d.Sources) == 0 || len(d.Sources[0].Episodes) == 0 {
					continue
				}
				src := d.Sources[0]
				ep := src.Episodes[0]
				pctx, cancel := context.WithTimeout(ctx, 70*time.Second)
				spec, err := svc.Play(pctx, site, src.Flag, ep.URL)
				cancel()
				if err != nil {
					t.Logf("  play error: %v", err)
					continue
				}
				rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				resolved, err := svc.ResolvePlay(rctx, site, spec, src.FlagName)
				cancel()
				if err != nil {
					t.Logf("  resolve error: %v", err)
					continue
				}
				t.Logf("  play ep %q -> url=%s parse=%d jx=%d header=%d resolved=%s", ep.Name, trimForLog(spec.URL), spec.Parse, spec.JX, len(spec.Header), trimForLog(resolved.URL))
				break
			}
		}
	}
}

func trimForLog(s string) string {
	r := []rune(s)
	if len(r) > 110 {
		return string(r[:110]) + "…"
	}
	return s
}

func skipForLive(s Site) bool {
	n := s.Name + " " + s.Key
	for _, bad := range []string{"设置", "配置", "文件", "云盘", "网盘", "中心", "本地", "设置中心", "Config", "Local", "MDrive", "MyPan"} {
		if strings.Contains(n, bad) {
			return true
		}
	}
	return false
}
