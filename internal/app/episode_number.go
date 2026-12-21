package app

import (
	"regexp"
	"strconv"
	"strings"

	"moviego/internal/tmdb"
)

// parsedEpisode is the episode identity read from a source's episode label.
type parsedEpisode struct {
	Number int
	Extra  bool // 花絮、预告、合并集等不参与 TMDB 匹配的条目
}

var (
	epExtraLabelRe = regexp.MustCompile(`番外|花絮|预告|預告|特辑|特輯|特别篇|特別篇|片花|(?:^|[^a-z])(?:trailer|preview)(?:[^a-z]|$)|(?:^|[^a-z])(?:ova|oad|ona|sp|special)(?:[0-9]|$|[^a-z0-9])|^正片$`)
	epMultiLabelRe = regexp.MustCompile(
		`(?:^|[^a-z0-9])(?:s\d{1,2})?(?:episode|ep|e)\s*\d{1,4}\s*(?:[-~～—–+&,、/]\s*(?:s\d{1,2})?(?:episode|ep|e)?\s*\d{1,4}(?:[^a-z0-9]|$)|[._ ]*(?:episode|ep|e)\s*\d{1,4}(?:[^0-9]|$))` +
			`|第\s*[0-9零〇一二两三四五六七八九十百]+\s*[集话話期回]?\s*[-~～—–+&,、至到]\s*第?\s*[0-9零〇一二两三四五六七八九十百]+\s*[集话話期回]` +
			`|第\s*[0-9零〇一二两三四五六七八九十百]+\s*[集话話期回]\s*第\s*[0-9零〇一二两三四五六七八九十百]+\s*[集话話期回]` +
			`|(?:^|[^a-z0-9.])\d{1,4}\s*[-~～—–+&,、至到]\s*\d{1,4}(?:[^a-z0-9]|$)`,
	)
	epSplitLabelRe = regexp.MustCompile(`(?:[（(]?\s*[上下中][）)]?(?:集|篇|部|\.\w+|$)|part\s*\d+)`)
	epCNRe         = regexp.MustCompile(`第\s*([0-9零〇一二两三四五六七八九十百]+)\s*[集话話期回]`)
	epSeasonCodeRe = regexp.MustCompile(`s(\d{1,2})\s*[._-]?\s*e(\d{1,4})(?:[^0-9]|$)`)
	epMarkerRe     = regexp.MustCompile(`(?:^|[^a-z0-9])(?:episode|ep|e)\s*(\d{1,4})(?:[^0-9]|$)`)
	epPureNumRe    = regexp.MustCompile(`^\d{1,4}$`)
	epDigitsRe     = regexp.MustCompile(`\d+`)
	epBracketNumRe = regexp.MustCompile(`[\[【(（]\s*(\d{1,4})\s*[\]】)）]`)
	epExtRe        = regexp.MustCompile(`\.(?:mp4|mkv|avi|ts|flv|rmvb|rm|m4v|mov|wmv|webm|iso|m2ts)$`)
	epSizeRe       = regexp.MustCompile(`\d+(?:\.\d+)?\s*(?:gb|mb|g|m|kbps|mbps|fps|bit)\b`)
	epQualityRe    = regexp.MustCompile(`\d{3,4}\s*[pi]\b|\b[2-8]k\b|[xh]\.?26[45]|\b(?:19|20)\d{2}\b`)
	epAudioRe      = regexp.MustCompile(`\b(?:dts|ddp?|aac|ac3|atmos|truehd)\s*\d*(?:\.\d)?\b`)
	epTitleBracket = regexp.MustCompile(`[\[【(（][^\]】)）]*[\]】)）]`)
	epQualityTagRe = regexp.MustCompile(`(?i)^(?:4k|8k|hd|bd|tc|ts|hdr|uhd|1080p?|720p?|2160p?|蓝光|高清|超清|标清|国语|粤语|国粤|中字|中英字幕|双语|未删减|完整版|完结|全集|更新至.*)$`)
	epYearOnlyRe   = regexp.MustCompile(`^(?:19|20)\d{2}$`)
)

// parseSourceEpisode extracts the real episode number from a source episode
// label. Explicit markers (第X集、SxxEyy、Exx) win; otherwise the title, file
// extension, size, resolution, codec and year are stripped before reading a
// loose number, and ambiguous labels are left unnumbered. Extras, split parts
// and multi-episode labels are flagged Extra so they never borrow TMDB data.
func parseSourceEpisode(label, title string) parsedEpisode {
	normalized := normalizeEpisodeLabel(label)
	if normalized == "" {
		return parsedEpisode{}
	}
	if epExtraLabelRe.MatchString(normalized) || epMultiLabelRe.MatchString(normalized) || epSplitLabelRe.MatchString(normalized) {
		return parsedEpisode{Extra: true}
	}
	e := strings.ToLower(strings.TrimSpace(halfWidth(label)))
	if m := epCNRe.FindStringSubmatch(e); m != nil {
		if n := parseChineseNumber(m[1]); n > 0 {
			return parsedEpisode{Number: n}
		}
	}
	if m := epSeasonCodeRe.FindStringSubmatch(e); m != nil {
		if n, err := strconv.Atoi(m[2]); err == nil && n > 0 {
			return parsedEpisode{Number: n}
		}
	}
	if m := epMarkerRe.FindStringSubmatch(e); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return parsedEpisode{Number: n}
		}
	}
	if epPureNumRe.MatchString(e) {
		if n, err := strconv.Atoi(e); err == nil && n > 0 {
			return parsedEpisode{Number: n}
		}
	}
	if base := strings.ToLower(stripEpisodeTitle(title)); base != "" {
		e = strings.ReplaceAll(e, base, " ")
	}
	e = epExtRe.ReplaceAllString(e, " ")
	e = epSizeRe.ReplaceAllString(e, " ")
	e = epQualityRe.ReplaceAllString(e, " ")
	e = epAudioRe.ReplaceAllString(e, " ")
	nums := looseEpisodeNumbers(e)
	if len(nums) == 0 {
		return parsedEpisode{}
	}
	distinct := map[int]bool{}
	for _, n := range nums {
		distinct[n] = true
	}
	if len(distinct) > 1 {
		return parsedEpisode{}
	}
	if m := epBracketNumRe.FindStringSubmatch(e); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return parsedEpisode{Number: n}
		}
	}
	return parsedEpisode{Number: nums[0]}
}

// sourceEpisodeMatch resolves the number a card should show and the TMDB
// episode metadata it should borrow. The source label owns the number, so a
// netdisk line whose first file is E11 is shown and matched as episode 11
// instead of episode 1 by list position.
func sourceEpisodeMatch(td *tmdb.Detail, label, title string, position int) (int, tmdb.Episode, bool) {
	parsed := parseSourceEpisode(label, title)
	if parsed.Extra || parsed.Number <= 0 {
		return position + 1, tmdb.Episode{}, false
	}
	if td == nil {
		return parsed.Number, tmdb.Episode{}, false
	}
	ep, ok := td.Episodes[parsed.Number]
	return parsed.Number, ep, ok
}

// episodeDisplayNumber is the 1-based number shown on the episode card.
func episodeDisplayNumber(label, title string, position int) int {
	if parsed := parseSourceEpisode(label, title); !parsed.Extra && parsed.Number > 0 {
		return parsed.Number
	}
	return position + 1
}

// looseEpisodeNumbers finds standalone 1-4 digit numbers, ignoring digits that
// touch letters, decimals or hashes that survive the stripping passes.
func looseEpisodeNumbers(s string) []int {
	var out []int
	for _, loc := range epDigitsRe.FindAllStringIndex(s, -1) {
		start, end := loc[0], loc[1]
		if end-start > 4 {
			continue
		}
		if start > 0 && isEpisodeWordByte(s[start-1]) {
			continue
		}
		if end < len(s) {
			c := s[end]
			if isEpisodeWordByte(c) {
				continue
			}
			if c == '.' && end+1 < len(s) && s[end+1] >= '0' && s[end+1] <= '9' {
				continue
			}
		}
		if n, err := strconv.Atoi(s[start:end]); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func isEpisodeWordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '.'
}

func normalizeEpisodeLabel(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(halfWidth(label)), " "))
}

func halfWidth(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == 0x3000:
			b.WriteRune(' ')
		case r >= 0xFF01 && r <= 0xFF5E:
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// stripEpisodeTitle removes brackets, quality tags and a trailing year, leaving
// a title that can no longer be mistaken for an episode number.
func stripEpisodeTitle(title string) string {
	text := epTitleBracket.ReplaceAllString(halfWidth(title), " ")
	tokens := strings.Fields(text)
	kept := tokens[:0]
	for _, tok := range tokens {
		if epQualityTagRe.MatchString(tok) {
			continue
		}
		kept = append(kept, tok)
	}
	if len(kept) > 1 && epYearOnlyRe.MatchString(kept[len(kept)-1]) {
		kept = kept[:len(kept)-1]
	}
	return strings.Join(kept, " ")
}

// parseChineseNumber turns Chinese numerals ("十二", "一百零五") or ASCII
// digits into an int, returning 0 when it cannot be parsed.
func parseChineseNumber(raw string) int {
	if n, err := strconv.Atoi(raw); err == nil {
		return n
	}
	digits := map[rune]int{
		'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3,
		'四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	}
	total, current := 0, 0
	seen := false
	for _, ch := range raw {
		if d, ok := digits[ch]; ok {
			current = d
			seen = true
		} else if ch == '十' {
			mult := 1
			if seen && current == 0 {
				mult = 0
			} else if current != 0 {
				mult = current
			}
			total += mult * 10
			current = 0
			seen = false
		} else if ch == '百' {
			mult := 1
			if current != 0 {
				mult = current
			}
			total += mult * 100
			current = 0
			seen = false
		} else {
			return 0
		}
	}
	value := total + current
	if value == 0 {
		return 0
	}
	return value
}
