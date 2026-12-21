package moviego

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SearchRank returns the relevance bucket of a title for a query:
// 0 exact, 1 exact after removing year/quality labels, 2 prefix,
// 3 contains, 4 other.
func SearchRank(name, query string) int {
	q := titleKey(foldSearchText(query))
	if q == "" {
		return 4
	}
	title := foldSearchText(name)
	full := titleKey(title)
	if full == q {
		return 0
	}
	clean := titleKey(withoutEdgeLabels(title))
	if clean == q {
		return 1
	}
	if strings.HasPrefix(full, q) || strings.HasPrefix(clean, q) {
		return 2
	}
	if strings.Contains(full, q) {
		return 3
	}
	return 4
}

// SearchAggregateKey returns the normalized title used to group search
// results that point to the same movie.
func SearchAggregateKey(name string) string {
	v := strings.TrimSpace(name)
	if v == "" {
		return ""
	}
	key := titleKey(withoutEdgeLabels(foldSearchText(v)))
	if key == "" {
		key = titleKey(foldSearchText(v))
	}
	return key
}

// IsSearchJunkResult reports whether a search entry is a site search
// helper/listing page rather than a movie or series.
func IsSearchJunkResult(name string) bool {
	v := strings.TrimSpace(name)
	if v == "" {
		return true
	}
	return searchJunkResultRe.MatchString(v)
}

// IsSearchJunkVod reports whether a search entry is unrelated to the
// film/series itself: short-video clips, commentary, OST/MV, trailers and
// SEO-style listing titles.
func IsSearchJunkVod(v VodItem) bool {
	if IsSearchJunkResult(v.Name) {
		return true
	}
	if searchClipDurationRe.MatchString(strings.TrimSpace(v.Remarks)) {
		return true
	}
	title := foldSearchText(strings.TrimSpace(v.Name))
	if searchListingTitleRe.MatchString(title) {
		return true
	}
	if searchLatinJunkRe.MatchString(title) {
		return true
	}
	for _, kw := range searchJunkKeywords {
		if strings.Contains(title, kw) {
			return true
		}
	}
	return false
}

// SearchGroupKey returns the grouping key for one search result. Variants of
// the query title (year, quality, episode update suffixes, etc.) collapse to
// the normalized query title; sequels such as "Title 2" stay separate.
func SearchGroupKey(name, query string) string {
	if IsSearchJunkResult(name) {
		return ""
	}
	folded := foldSearchText(strings.TrimSpace(name))
	cleaned := withoutEdgeLabels(folded)
	base := titleKey(cleaned)
	if base == "" {
		return ""
	}
	q := titleKey(withoutEdgeLabels(foldSearchText(strings.TrimSpace(query))))
	if q != "" && strings.HasPrefix(base, q) && len([]rune(base)) > len([]rune(q)) {
		if rest, ok := titleRemainder(cleaned, q); ok && isSearchVariantSuffix(rest) {
			return q
		}
	}
	return base
}

func titleRemainder(cleaned, q string) (string, bool) {
	idx := 0
	var key strings.Builder
	for i, r := range cleaned {
		part := titleKey(string(r))
		key.WriteString(part)
		idx = i + len(string(r))
		if key.String() == q {
			return cleaned[idx:], true
		}
		if !strings.HasPrefix(q, key.String()) {
			return "", false
		}
	}
	return "", false
}

func isSearchVariantSuffix(rest string) bool {
	trimmed := strings.TrimSpace(rest)
	if trimmed == "" {
		return true
	}
	first, _ := utf8.DecodeRuneInString(trimmed)
	if unicode.IsSpace(first) || strings.ContainsRune("·•・:：.,，。!！?？…'\"“”‘’《》〈〉「」『』()[]【】_-–—/\\|", first) {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, kw := range []string{
		"更新", "更", "全", "第", "集", "完结", "正片", "抢先",
		"hd", "bd", "tc", "ts", "4k", "8k", "1080", "720", "2160", "uhd", "hdr",
		"超清", "高清", "蓝光", "臻彩", "杜比", "国语", "中字", "中文字幕",
	} {
		if strings.HasPrefix(lower, kw) {
			return true
		}
	}
	return false
}

// RankSearchItems returns a copy of items ordered by search relevance.
// Items in the same bucket keep their original order.
func RankSearchItems(items []VodItem, query string) []VodItem {
	if strings.TrimSpace(query) == "" || len(items) < 2 {
		return items
	}
	out := append([]VodItem(nil), items...)
	sort.SliceStable(out, func(i, j int) bool {
		return SearchRank(out[i].Name, query) < SearchRank(out[j].Name, query)
	})
	return out
}

var titleSeparatorsRe = regexp.MustCompile(`[\s\p{Z}·•・:：.,，。!！?？…'"“”‘’《》〈〉「」『』()\[\]【】_\-–—]+`)

func titleKey(text string) string {
	return titleSeparatorsRe.ReplaceAllString(text, "")
}

func foldSearchText(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == 0x3000:
			b.WriteRune(' ')
		case r >= 0xff01 && r <= 0xff5e:
			b.WriteRune(r - 0xfee0)
		default:
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

const (
	searchQualityLabel = `(?:4k|8k|hd|bd|(?:2160|1080|720)p|hdr10\+?|hdr|uhd|超清|高清|蓝光|臻彩|杜比视界)`
	searchEdgeLabel    = `(?:(?:18|19|20)\d{2}年?|` + searchQualityLabel + `(?:[ /]+` + searchQualityLabel + `)*)`
	searchBracketLabel = `(?:\(\s*` + searchEdgeLabel + `\s*\)|\[\s*` + searchEdgeLabel + `\s*\]|【\s*` + searchEdgeLabel + `\s*】)`
)

var (
	searchJunkResultRe   = regexp.MustCompile(`搜索\s*(?:结果|到|页)?\s*(?:共|有|找到)?\s*\d+\s*条|相关搜索|搜索结果|搜索页`)
	searchClipDurationRe = regexp.MustCompile(`^\d{1,2}:\d{1,2}(?::\d{1,2})?$`)
	searchListingTitleRe = regexp.MustCompile(`^(?:\d{4}年?)?(?:电视剧|影视剧|电影|综艺|动漫|纪录片|短剧|网剧)《[^》]+》`)
	searchLatinJunkRe    = regexp.MustCompile(`(?:^|[^a-z])(?:ost|bgm|mv)(?:$|[^a-z])`)
	searchJunkKeywords   = []string{
		"解说", "观感", "影评", "剧评", "点评", "评价", "总结", "解析", "盘点",
		"混剪", "剪辑", "花絮", "幕后", "采访", "预告", "片段", "名场面",
		"原声", "主题曲", "插曲", "片尾曲", "片头曲", "背景音乐",
		"速看", "抢先看", "一口气看完", "最新剧情", "最新一集", "剧情介绍", "剧情解析",
		"大结局", "持续更",
	}
	searchLeadingLabelRe  = regexp.MustCompile(`^` + searchBracketLabel)
	searchTrailingLabelRe = regexp.MustCompile(searchBracketLabel + `$`)
)

func withoutEdgeLabels(title string) string {
	value := strings.TrimSpace(title)
	for {
		next := strings.TrimSpace(searchTrailingLabelRe.ReplaceAllString(searchLeadingLabelRe.ReplaceAllString(value, ""), ""))
		if next == value {
			return value
		}
		value = next
	}
}
