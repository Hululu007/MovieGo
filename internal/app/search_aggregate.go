package app

import (
	"sort"

	"moviego/internal/moviego"
)

// searchAggregator collects every site's search results as separate entries:
// the same title from two sites stays two cards, so no source picker is needed.
type searchAggregator struct {
	items []moviego.VodItem
	seen  map[string]bool
}

func newSearchAggregator() *searchAggregator {
	return &searchAggregator{seen: map[string]bool{}}
}

// AddSite adds one site's search results, skipping junk and duplicate titles
// from the same site. It returns how many entries were added.
func (a *searchAggregator) AddSite(site moviego.Site, items []moviego.VodItem, query string) int {
	ranked := moviego.RankSearchItems(items, query)
	added := 0
	for _, v := range ranked {
		if moviego.IsSearchJunkVod(v) {
			continue
		}
		if v.SiteKey == "" {
			v.SiteKey = site.Key
		}
		if v.SiteName == "" {
			v.SiteName = site.Name
		}
		key := moviego.SearchGroupKey(v.Name, query)
		if key == "" {
			key = "id:" + v.ID
		}
		key = v.SiteKey + "|" + key
		if a.seen[key] {
			continue
		}
		if added >= 16 {
			break
		}
		a.seen[key] = true
		a.items = append(a.items, v)
		added++
	}
	return added
}

// Cards builds one display card per entry, sorted by how well the title
// matches the query.
func (a *searchAggregator) Cards(query string) []card {
	out := make([]card, 0, len(a.items))
	for _, v := range a.items {
		out = append(out, card{Vod: v})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := moviego.SearchRank(out[i].Vod.Name, query), moviego.SearchRank(out[j].Vod.Name, query)
		if ri != rj {
			return ri < rj
		}
		return len([]rune(out[i].Vod.Name)) < len([]rune(out[j].Vod.Name))
	})
	return out
}
