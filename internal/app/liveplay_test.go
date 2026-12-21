package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mpv "github.com/arixbit/mygo-player"

	"moviego/internal/moviego"
	"moviego/internal/store"
)

// TestLiveLibmpvPlay resolves a real episode through a public source and plays
// it with the bundled libmpv player when LIVE_PLAY=1 is set.
func TestLiveLibmpvPlay(t *testing.T) {
	if os.Getenv("LIVE_PLAY") != "1" {
		t.Skip("set LIVE_PLAY=1 to run")
	}
	if os.Getenv("MOVIEGO_BRIDGE") == "" {
		t.Setenv("MOVIEGO_BRIDGE", filepath.Join("..", "..", "resources", "bridge"))
	}
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, err := New("resources", st)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.bootOnce.Do(func() {})

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	loader := moviego.NewSourceLoader()
	raw, base, err := loader.Fetch(ctx, "https://www.y456y.com")
	cancel()
	if err != nil {
		t.Fatalf("fetch config: %v", err)
	}
	parsed, err := moviego.ParseSource(raw, base)
	if err != nil || parsed.Config == nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg := parsed.Config
	a.svc.SetConfig(cfg, "https://www.y456y.com")

	// Prefer the Bili spider; fall back to other companion sites.
	var sites []moviego.Site
	for _, site := range cfg.Sites {
		if !site.UsesCompanion() {
			continue
		}
		key := strings.ToLower(site.Key + " " + site.Name + " " + site.API)
		if strings.Contains(key, "bili") {
			sites = append([]moviego.Site{site}, sites...)
		} else if len(sites) < 8 {
			sites = append(sites, site)
		}
	}
	if len(sites) == 0 {
		t.Fatal("no companion sites in config")
	}
	for _, site := range sites {
		if tryPlaySite(t, a, site) {
			return
		}
		if t.Failed() {
			return
		}
	}
	t.Fatal("no site produced a playable stream")
}

func tryPlaySite(t *testing.T, a *App, site moviego.Site) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	home, err := a.svc.Home(ctx, site)
	cancel()
	if err != nil {
		t.Logf("site %q home: %v", site.Name, err)
		return false
	}
	cat := ""
	if len(home.Categories) > 0 {
		cat = home.Categories[0].ID
	}
	var items []moviego.VodItem
	if cat != "" {
		cctx, ccancel := context.WithTimeout(context.Background(), 45*time.Second)
		page, perr := a.svc.Category(cctx, site, cat, 1)
		ccancel()
		if perr != nil {
			t.Logf("site %q category: %v", site.Name, perr)
			return false
		}
		items = page.List
	} else {
		items = home.List
	}
	var pick *moviego.VodItem
	for i := range items {
		if items[i].ID != "" {
			pick = &items[i]
			break
		}
	}
	if pick == nil {
		t.Logf("site %q has no items", site.Name)
		return false
	}
	dctx, dcancel := context.WithTimeout(context.Background(), 45*time.Second)
	detail, err := a.svc.Detail(dctx, site, pick.ID)
	dcancel()
	if err != nil || len(detail.Sources) == 0 || len(detail.Sources[0].Episodes) == 0 {
		t.Logf("site %q detail: %v", site.Name, err)
		return false
	}
	src := detail.Sources[0]
	ep := src.Episodes[0]
	pctx, pcancel := context.WithTimeout(context.Background(), 70*time.Second)
	spec, err := a.svc.Play(pctx, site, src.Flag, ep.URL)
	pcancel()
	if err != nil {
		t.Logf("site %q play: %v", site.Name, err)
		return false
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
	resolved, err := a.svc.ResolvePlay(rctx, site, spec, src.FlagName)
	rcancel()
	if err != nil {
		t.Logf("site %q resolve: %v", site.Name, err)
		return false
	}
	t.Logf("site %q %q ep %q -> url=%s header=%v", site.Name, detail.Item.Name, ep.Name, resolved.URL, keysOf(resolved.Header))

	p, err := mpv.New(mpv.Options{AudioOutput: "null", HWDec: mpv.HWDecNone})
	if err != nil {
		t.Fatalf("mpv.New: %v", err)
	}
	defer func() { _ = p.Close() }()
	if err := p.Open(resolved.URL, libmpvOpenOptions(resolved.Header, 0)); err != nil {
		t.Logf("mpv.Open: %v", err)
		return false
	}
	deadline := time.Now().Add(25 * time.Second)
	var last playerStatus
	for time.Now().Before(deadline) {
		last = snapshotStatus(p.Snapshot())
		if last.State == mpv.StatePlaying && last.Position > 0.3 {
			t.Logf("libmpv playing: state=%d pos=%.2fs dur=%.2fs", last.State, last.Position, last.Duration)
			return true
		}
		if last.ErrMsg != "" {
			t.Logf("mpv error: %s", last.ErrMsg)
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("libmpv did not start: state=%d pos=%.2f err=%q", last.State, last.Position, last.ErrMsg)
	return false
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
