package main

import (
	"context"
	"fmt"
	"time"

	"moviego/internal/moviego"
	"moviego/internal/store"
)

func main() {
	st, _ := store.New(store.DefaultDir())
	settings := st.Settings()
	configs := st.Configs()
	var raw, base string
	for _, c := range configs {
		if c.Location == settings.ConfigSource && c.Raw != "" {
			raw, base = c.Raw, c.BaseURL
			break
		}
	}
	if raw == "" && len(configs) > 0 {
		raw, base = configs[0].Raw, configs[0].BaseURL
	}
	ps, _ := moviego.ParseSource([]byte(raw), base)
	bridge := moviego.NewBridge(".mygo/dev/windows-amd64", st.Dir())
	defer bridge.Close()
	svc := moviego.NewService(bridge)
	cfg := ps.Config
	svc.SetConfig(cfg, settings.ConfigSource)
	var sites []moviego.Site
	for _, s := range cfg.Sites {
		if s.Supported() {
			sites = append(sites, s)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	site := sites[0]
	for _, ext := range []map[string]string{
		nil,
		{"sort": "rank"},
		{"sort": "time"},
		{"area": "欧美"},
	} {
		pr, err := svc.CategoryWithFilters(ctx, site, "hot_gaia", 1, ext)
		if err != nil {
			fmt.Println(ext, "err:", err)
			continue
		}
		names := make([]string, 0, 5)
		for i, it := range pr.List {
			if i >= 5 {
				break
			}
			names = append(names, it.Name)
		}
		fmt.Println(ext, "->", len(pr.List), names)
	}
}
