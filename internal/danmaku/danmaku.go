package danmaku

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBase is a public LogVar Danmu API deployment. Deployers can point
// MOVIEGO_DANMAKU_URL at their own service (root or token path, optionally
// ending in /danmaku).
const DefaultBase = "https://danmu.let.gs/87654321"

var (
	ErrNotFound    = errors.New("danmaku: no matching comments")
	ErrBadResponse = errors.New("danmaku: bad response")
)

// Mode is where a comment shows.
type Mode uint8

const (
	Scroll Mode = iota
	Top
	Bottom
)

// Item is one comment. Time is seconds from the start of the video; Color is
// 0xRRGGBB.
type Item struct {
	Time  float64
	Text  string
	Mode  Mode
	Color uint32
}

// Track is an episode's comments sorted by time.
type Track struct {
	Items     []Item
	Candidate Candidate // the candidate the comments came from
}

// Query describes the title and episode to match.
type Query struct {
	Name          string
	Year          string
	Episode       string // episode name from the source
	SearchEpisode string // episode text sent to the service, e.g. "第1集"
	EpisodeNumber int    // 0 when unknown (movies)
	IsMovie       bool
}

// Candidate is one match returned by the service.
type Candidate struct {
	Name string
	URL  string
}

// CandidateInfo is the display breakdown of a candidate label, e.g.
// "云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集".
type CandidateInfo struct {
	Candidate  Candidate
	Title      string
	Year       string
	Episode    int
	HasEpisode bool
	Source     string
	Platform   string
	ID         string
}

// Client talks to a LogVar Danmu API deployment.
type Client struct {
	base       string
	http       *http.Client
	mu         sync.Mutex
	cache      map[string]*Track
	cacheOrder []string
}

const maxCachedTracks = 4

// NewClient uses MOVIEGO_DANMAKU_URL when set, else DefaultBase.
func NewClient() *Client {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("MOVIEGO_DANMAKU_URL")), "/")
	if base == "" {
		base = DefaultBase
	}
	return NewClientWithBase(base)
}

// NewClientWithBase creates a client for a service root or token path.
func NewClientWithBase(base string) *Client {
	return &Client{
		base:  strings.TrimRight(strings.TrimSpace(base), "/"),
		http:  &http.Client{Timeout: 90 * time.Second},
		cache: map[string]*Track{},
	}
}

func (c *Client) searchEndpoint() string {
	if strings.HasSuffix(c.base, "/danmaku") {
		return c.base
	}
	return c.base + "/danmaku"
}

// Load searches for the episode, picks the best matching candidate and
// parses its comments. Results are cached in memory per title + episode.
func (c *Client) Load(ctx context.Context, q Query) (*Track, error) {
	if c == nil || c.base == "" {
		return nil, ErrNotFound
	}
	if strings.TrimSpace(q.Name) == "" {
		return nil, ErrNotFound
	}
	key := cacheKey(q)
	c.mu.Lock()
	cached := c.cache[key]
	c.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	candidates, err := c.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	matched := selectCandidates(q, candidates)
	if len(matched) == 0 {
		return nil, ErrNotFound
	}
	track, err := c.fetchTrack(ctx, jsonCommentURL(matched[0].URL), 64<<20)
	if err != nil {
		return nil, err
	}
	if len(track.Items) == 0 {
		return nil, ErrNotFound
	}
	track.Candidate = matched[0]
	c.cachePut(key, track)
	return track, nil
}

// LoadCandidate loads comments from one candidate URL picked by hand, such
// as from a search result.
func (c *Client) LoadCandidate(ctx context.Context, cand Candidate) (*Track, error) {
	if c == nil || c.base == "" {
		return nil, ErrNotFound
	}
	rawURL := strings.TrimSpace(cand.URL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, ErrBadResponse
	}
	key := "url:" + rawURL
	c.mu.Lock()
	cached := c.cache[key]
	c.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	track, err := c.fetchTrack(ctx, jsonCommentURL(rawURL), 64<<20)
	if err != nil {
		return nil, err
	}
	if len(track.Items) == 0 {
		return nil, ErrNotFound
	}
	track.Candidate = Candidate{Name: strings.TrimSpace(cand.Name), URL: rawURL}
	c.cachePut(key, track)
	return track, nil
}

func (c *Client) cachePut(key string, track *Track) {
	c.mu.Lock()
	if _, exists := c.cache[key]; !exists {
		c.cacheOrder = append(c.cacheOrder, key)
		if len(c.cacheOrder) > maxCachedTracks {
			delete(c.cache, c.cacheOrder[0])
			c.cacheOrder = c.cacheOrder[1:]
		}
	}
	c.cache[key] = track
	c.mu.Unlock()
}

func (c *Client) fetchTrack(ctx context.Context, rawURL string, limit int64) (*Track, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "MovieGo/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("danmaku: http %d", resp.StatusCode)
	}
	lr := &io.LimitedReader{R: resp.Body, N: limit + 1}
	track, err := ParseCommentsReader(lr)
	if err != nil {
		return nil, err
	}
	if lr.N <= 0 {
		return nil, ErrBadResponse
	}
	return track, nil
}

// Search queries the FongMi /danmaku endpoint for candidates.
func (c *Client) Search(ctx context.Context, q Query) ([]Candidate, error) {
	if c == nil || c.base == "" {
		return nil, ErrNotFound
	}
	u, err := url.Parse(c.searchEndpoint())
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("danmaku: invalid service url")
	}
	params := u.Query()
	params.Set("name", strings.TrimSpace(q.Name))
	if ep := strings.TrimSpace(q.SearchEpisode); ep != "" {
		params.Set("episode", ep)
	}
	u.RawQuery = params.Encode()
	body, err := c.get(ctx, u.String(), 1<<20)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, ErrBadResponse
	}
	out := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		rawURL := strings.TrimSpace(row.URL)
		if rawURL == "" {
			continue
		}
		pu, err := url.Parse(rawURL)
		if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
			continue
		}
		out = append(out, Candidate{Name: strings.TrimSpace(row.Name), URL: rawURL})
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "MovieGo/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("danmaku: http %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrBadResponse
	}
	return data, nil
}

func jsonCommentURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set("format", "json")
	u.RawQuery = q.Encode()
	return u.String()
}

func cacheKey(q Query) string {
	ep := strconv.Itoa(q.EpisodeNumber)
	if q.EpisodeNumber == 0 {
		ep = "movie:" + normalizeTitle(q.SearchEpisode)
	}
	return normalizeTitle(q.Name) + "|" + normalizeYear(q.Year) + "|" + ep
}

// ParseComments parses a LogVar / dandanplay comment JSON response.
func ParseComments(body []byte) (*Track, error) {
	return ParseCommentsReader(bytes.NewReader(body))
}

// ParseCommentsReader streams a comment response. It avoids decoding the
// whole body into maps, so very popular movies with hundreds of thousands
// of comments (30 MB+) stay manageable.
func ParseCommentsReader(r io.Reader) (*Track, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, ErrBadResponse
	}
	items := make([]Item, 0, 1024)
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '[':
			for dec.More() {
				if err := decodeComment(dec, &items); err != nil {
					return nil, err
				}
			}
			if _, err := dec.Token(); err != nil {
				return nil, ErrBadResponse
			}
		case '{':
			seenComments := false
			failed := false
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, ErrBadResponse
				}
				key, _ := keyTok.(string)
				switch key {
				case "comments":
					seenComments = true
					arrTok, err := dec.Token()
					if err != nil {
						return nil, ErrBadResponse
					}
					if d, ok := arrTok.(json.Delim); !ok || d != '[' {
						return nil, ErrBadResponse
					}
					for dec.More() {
						if err := decodeComment(dec, &items); err != nil {
							return nil, err
						}
					}
					if _, err := dec.Token(); err != nil {
						return nil, ErrBadResponse
					}
				case "success":
					var ok bool
					if err := dec.Decode(&ok); err != nil || !ok {
						failed = true
					}
				case "errorCode":
					var raw json.RawMessage
					if err := dec.Decode(&raw); err != nil || !zeroJSONCode(raw) {
						failed = true
					}
				default:
					var skip json.RawMessage
					if err := dec.Decode(&skip); err != nil {
						return nil, ErrBadResponse
					}
				}
			}
			if _, err := dec.Token(); err != nil {
				return nil, ErrBadResponse
			}
			if failed || !seenComments {
				return nil, ErrBadResponse
			}
		default:
			return nil, ErrBadResponse
		}
	default:
		return nil, ErrBadResponse
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Time < items[j].Time })
	return &Track{Items: items}, nil
}

func decodeComment(dec *json.Decoder, items *[]Item) error {
	var row struct {
		P string `json:"p"`
		M string `json:"m"`
	}
	if err := dec.Decode(&row); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return nil // skip a malformed entry, keep the rest
		}
		return ErrBadResponse
	}
	if row.P == "" || row.M == "" {
		return nil
	}
	if item, ok := parseItem(row.P, row.M); ok {
		*items = append(*items, item)
	}
	return nil
}

func zeroJSONCode(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "0", "0.0", "null", `"0"`, `""`:
		return true
	}
	return false
}

func parseItem(p, text string) (Item, bool) {
	parts := strings.Split(p, ",")
	if len(parts) == 0 {
		return Item{}, false
	}
	ts, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || ts < 0 || ts != ts {
		return Item{}, false
	}
	mode := Scroll
	if len(parts) > 1 {
		if m, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
			switch m {
			case 4:
				mode = Bottom
			case 5:
				mode = Top
			case 6, 7, 8, 9:
				return Item{}, false // positioned / script comments
			}
		}
	}
	colorIdx := 2
	if len(parts) >= 8 {
		colorIdx = 3 // dandanplay V2 puts font size in slot 3 and color in slot 4
	}
	color := uint32(0xFFFFFF)
	if len(parts) > colorIdx {
		if c, err := strconv.ParseUint(strings.TrimSpace(parts[colorIdx]), 10, 32); err == nil {
			color = uint32(c) & 0xFFFFFF
		}
	}
	text = cleanText(text)
	if text == "" {
		return Item{}, false
	}
	return Item{Time: ts, Text: text, Mode: mode, Color: color}, true
}

func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\u200e', '\u200f', '\u2060', '\ufeff':
			return -1
		}
		return r
	}, s)
	// The service appends its like count after a thin space (U+200A).
	if i := strings.LastIndex(s, "\u200a"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// --- candidate labels -------------------------------------------------------

var (
	fromRe     = regexp.MustCompile(`(?i)\bfrom\s+([A-Za-z0-9_.&+-]+)`)
	platformRe = regexp.MustCompile(`-\s*【([^】]+)】`)
	commentRe  = regexp.MustCompile(`/comment/(\d+)`)
)

// DescribeCandidate splits a candidate label into title, year, episode and
// source parts for a search result list.
func DescribeCandidate(c Candidate) CandidateInfo {
	name := strings.TrimSpace(c.Name)
	_, year, ep, hasEp := candidateInfo(name)
	info := CandidateInfo{
		Candidate:  c,
		Year:       year,
		Episode:    ep,
		HasEpisode: hasEp,
	}
	if m := fromRe.FindStringSubmatch(name); m != nil {
		info.Source = m[1]
	}
	if m := platformRe.FindStringSubmatch(name); m != nil {
		info.Platform = strings.TrimSpace(m[1])
	}
	if m := commentRe.FindStringSubmatch(c.URL); m != nil {
		info.ID = m[1]
	}
	cut := len(name)
	for _, sep := range []string{"(", "（", "【", "[", " from "} {
		if i := strings.Index(name, sep); i > 0 && i < cut {
			cut = i
		}
	}
	title := strings.TrimSpace(name[:cut])
	if cut == len(name) {
		if loc := cnEpisodeRe.FindStringIndex(name); loc != nil && loc[0] > 0 {
			title = strings.TrimSpace(name[:loc[0]])
		}
	}
	title = strings.TrimRight(strings.TrimSpace(title), " -")
	if title == "" {
		title = name
	}
	info.Title = title
	return info
}

// --- matching ---------------------------------------------------------------

var (
	yearRe        = regexp.MustCompile(`[（(]\s*((?:19|20)\d{2})\s*[)）]`)
	cnEpisodeRe   = regexp.MustCompile(`第\s*([0-9零〇一二两三四五六七八九十百]+)\s*[集话話期回]`)
	seRe          = regexp.MustCompile(`(?:^|[^a-z0-9])s\d{1,2}\s*[._-]?\s*e(\d{1,4})(?:[^0-9]|$)`)
	epRe          = regexp.MustCompile(`(?:^|[^a-z0-9])(?:episode|ep|e)\s*(\d{1,4})(?:[^0-9]|$)`)
	bracketNumRe  = regexp.MustCompile(`[\[【（(]\s*(\d{1,4})\s*[\]】）)]`)
	digitsOnlyRe  = regexp.MustCompile(`^\d{1,4}$`)
	allEventRegex = cnEpisodeRe
)

func normalizeTitle(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicodeLetterOrDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func unicodeLetterOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
		(r >= 0x4e00 && r <= 0x9fff) || (r >= 0x3040 && r <= 0x30ff) ||
		(r >= 0xac00 && r <= 0xd7af) || (r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x20000 && r <= 0x2ebef)
}

func halfWidth(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xFF01 && r <= 0xFF5E {
			return r - 0xFEE0
		}
		if r == 0x3000 {
			return ' '
		}
		return r
	}, s)
}

func normalizeYear(raw string) string {
	s := halfWidth(strings.TrimSpace(raw))
	for i := 0; i+4 <= len(s); i++ {
		part := s[i : i+4]
		if (strings.HasPrefix(part, "19") || strings.HasPrefix(part, "20")) && digitsOnly(part) {
			return part
		}
	}
	return ""
}

func digitsOnly(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func splitQueryTitle(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	year := ""
	if loc := yearRe.FindStringSubmatchIndex(s); loc != nil {
		year = s[loc[2]:loc[3]]
		s = strings.TrimSpace(s[:loc[0]] + " " + s[loc[1]:])
	}
	return normalizeTitle(s), year
}

// candidateInfo extracts the work title, year and episode number from a
// candidate label such as:
//
//	云初令(2026)【电视剧】from iqiyi - 【qiyi】 云初令第1集 云初进入大循环时代
func candidateInfo(name string) (base, year string, ep int, hasEp bool) {
	s := strings.TrimSpace(name)
	cut := len(s)
	for _, sep := range []string{"(", "（", "【", "[", " from "} {
		if i := strings.Index(s, sep); i > 0 && i < cut {
			cut = i
		}
	}
	title := strings.TrimSpace(s[:cut])
	if cut == len(s) {
		if loc := allEventRegex.FindStringIndex(s); loc != nil && loc[0] > 0 {
			title = strings.TrimSpace(s[:loc[0]])
		}
	}
	base = normalizeTitle(title)
	if m := yearRe.FindStringSubmatch(s); m != nil {
		year = m[1]
	}
	if m := allEventRegex.FindStringSubmatch(s); m != nil {
		if n, ok := parseChineseNumber(m[1]); ok && n > 0 {
			return base, year, n, true
		}
	}
	// Fall back to labels like "S01E03", "EP03" or "[05]" in the tail,
	// after removing the year so "(2026)" is not read as an episode.
	if cut < len(s) {
		tail := yearRe.ReplaceAllString(s[cut:], " ")
		if n, ok := ParseEpisodeNumber(tail); ok && n > 0 {
			return base, year, n, true
		}
	}
	return base, year, 0, false
}

type mediaKind uint8

const (
	kindUnknown mediaKind = iota
	kindMovie
	kindSeries
)

func candidateKind(name string) mediaKind {
	s := strings.ToLower(name)
	for _, word := range []string{"电视剧", "连续剧", "短剧", "国产剧", "港台剧", "欧美剧", "日剧", "韩剧", "泰剧", "海外剧", "动漫", "番剧", "综艺"} {
		if strings.Contains(s, word) {
			return kindSeries
		}
	}
	for _, word := range []string{"电影", "纪录片", "片"} {
		if strings.Contains(s, word) {
			return kindMovie
		}
	}
	return kindUnknown
}

func selectCandidates(q Query, candidates []Candidate) []Candidate {
	qbase, titleYear := splitQueryTitle(q.Name)
	if qbase == "" {
		return nil
	}
	// A year from the source is only a hint (sources often get it wrong);
	// a year written in the title itself is authoritative.
	yearHint := titleYear
	if yearHint == "" {
		yearHint = normalizeYear(q.Year)
	}
	type scored struct {
		c        Candidate
		yearRank int
		kindRank int
		index    int
	}
	var list []scored
	for i, cand := range candidates {
		base, cyear, cep, hasEp := candidateInfo(cand.Name)
		if base != qbase {
			continue
		}
		if titleYear != "" && cyear != "" && cyear != titleYear {
			continue
		}
		kind := candidateKind(cand.Name)
		if q.IsMovie {
			if kind == kindSeries {
				continue
			}
			if hasEp && cep > 1 {
				continue
			}
		} else {
			if !hasEp || cep != q.EpisodeNumber {
				continue
			}
		}
		yearRank := 0
		if yearHint != "" {
			switch cyear {
			case yearHint:
			default:
				if cyear != "" {
					yearRank = 1
				}
			}
		}
		kindRank := 1
		if !q.IsMovie && kind == kindSeries || q.IsMovie && kind == kindMovie {
			kindRank = 0
		} else if kind == kindUnknown {
			kindRank = 1
		} else {
			kindRank = 2
		}
		list = append(list, scored{c: cand, yearRank: yearRank, kindRank: kindRank, index: i})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].yearRank != list[j].yearRank {
			return list[i].yearRank < list[j].yearRank
		}
		if list[i].kindRank != list[j].kindRank {
			return list[i].kindRank < list[j].kindRank
		}
		return list[i].index < list[j].index
	})
	out := make([]Candidate, len(list))
	for i := range list {
		out[i] = list[i].c
	}
	return out
}

// ParseEpisodeNumber extracts an episode number from an episode label such
// as "第 1 集", "第03集", "S01E03", "EP03", "[05]" or "03".
func ParseEpisodeNumber(name string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(halfWidth(name)))
	if s == "" {
		return 0, false
	}
	if m := cnEpisodeRe.FindStringSubmatch(s); m != nil {
		if n, ok := parseChineseNumber(m[1]); ok && n > 0 {
			return n, true
		}
	}
	if m := seRe.FindStringSubmatch(s); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n, true
		}
	}
	if m := epRe.FindStringSubmatch(s); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n, true
		}
	}
	if digitsOnlyRe.MatchString(s) {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n, true
		}
	}
	if m := bracketNumRe.FindStringSubmatch(s); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n, true
		}
	}
	return 0, false
}

func parseChineseNumber(raw string) (int, bool) {
	if n, err := strconv.Atoi(raw); err == nil {
		return n, true
	}
	digits := map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	units := map[rune]int{'十': 10, '百': 100}
	total, cur := 0, 0
	seen := false
	for _, r := range raw {
		if d, ok := digits[r]; ok {
			cur = d
			seen = true
			continue
		}
		if u, ok := units[r]; ok {
			if cur == 0 {
				cur = 1
			}
			total += cur * u
			cur = 0
			seen = true
			continue
		}
		return 0, false
	}
	if !seen {
		return 0, false
	}
	return total + cur, true
}
