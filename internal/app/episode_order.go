package app

import (
	"sort"

	"moviego/internal/moviego"
)

// episodeOrder returns source episode indices in natural episode order:
// numbered entries ascend by their parsed episode number (descend when desc),
// while extras and unnumbered entries trail in source order. Duplicate episode
// numbers collapse into one card, preferring preferred (the history episode)
// when it is one of the duplicates. A line with no numbered entry keeps its
// original order, reversed when desc.
func episodeOrder(eps []moviego.Episode, title string, preferred int, desc bool) []int {
	order := make([]int, 0, len(eps))
	type numberedEpisode struct {
		index  int
		number int
	}
	var numbered []numberedEpisode
	var trailing []int
	slots := map[int]int{}
	for i := range eps {
		p := parseSourceEpisode(eps[i].Name, title)
		if p.Extra || p.Number <= 0 {
			trailing = append(trailing, i)
			continue
		}
		if slot, ok := slots[p.Number]; ok {
			if i == preferred {
				numbered[slot].index = i
			}
			continue
		}
		slots[p.Number] = len(numbered)
		numbered = append(numbered, numberedEpisode{index: i, number: p.Number})
	}
	if len(numbered) == 0 {
		for i := range eps {
			order = append(order, i)
		}
		if desc {
			reverseInts(order)
		}
		return order
	}
	sort.SliceStable(numbered, func(i, j int) bool {
		if desc {
			return numbered[i].number > numbered[j].number
		}
		return numbered[i].number < numbered[j].number
	})
	for _, item := range numbered {
		order = append(order, item.index)
	}
	return append(order, trailing...)
}

func reverseInts(v []int) {
	for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
		v[i], v[j] = v[j], v[i]
	}
}

// adjacentEpisode returns the raw source index of the previous or next
// episode in natural ascending order, so next-episode playback follows the
// numbered order instead of the source's raw file order. Extras are never
// entered automatically; lines without numbered entries fall back to source
// order.
func adjacentEpisode(eps []moviego.Episode, title string, rawIdx, delta int) (int, bool) {
	order := episodeOrder(eps, title, rawIdx, false)
	numbered := 0
	for _, idx := range order {
		p := parseSourceEpisode(eps[idx].Name, title)
		if p.Extra || p.Number <= 0 {
			break
		}
		numbered++
	}
	if numbered == 0 {
		for pos, idx := range order {
			if idx != rawIdx {
				continue
			}
			next := pos + delta
			if next < 0 || next >= len(order) {
				return 0, false
			}
			return order[next], true
		}
		return 0, false
	}
	for pos := 0; pos < numbered; pos++ {
		if order[pos] != rawIdx {
			continue
		}
		next := pos + delta
		if next < 0 || next >= numbered {
			return 0, false
		}
		return order[next], true
	}
	return 0, false
}
