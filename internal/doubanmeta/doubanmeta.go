// Package doubanmeta fetches film metadata from Douban's mobile API to
// supplement sparse VOD details with overview, poster, rating and cast.
package doubanmeta

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const defaultBaseURL = "https://m.douban.com/rexxar/api/v2"

const browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"

// Person is one director or cast member.
type Person struct {
	ID       string
	Name     string
	Role     string
	Portrait string
}

// Detail is the metadata collected for one film or series.
type Detail struct {
	ID        string
	Kind      string // "movie" or "tv"
	Title     string
	Year      string
	Overview  string
	Cover     string
	Genres    []string
	Countries []string
	Languages []string
	Rating    float64
	HasRating bool
	Directors []Person
	Cast      []Person
}

// KindLabel returns the Chinese label of the subject kind.
func (d *Detail) KindLabel() string {
	if d == nil {
		return ""
	}
	if d.Kind == "tv" {
		return "剧集"
	}
	if d.Kind == "movie" {
		return "电影"
	}
	return ""
}

// Query describes the item to look up on Douban.
type Query struct {
	Title    string
	Year     string
	TypeName string
}

// Client is a small cached Douban metadata client.
type Client struct {
	http  *http.Client
	base  string
	mu    sync.Mutex
	cache map[string]cacheEntry
	now   func() time.Time

	stillsOnce sync.Once
	stills     *memo[string]
	introsOnce sync.Once
	intros     *memo[string]
	celebsOnce sync.Once
	celebs     *memo[*Celebrity]
}

type cacheEntry struct {
	detail *Detail
	until  time.Time
}

// NewClient returns a client using Douban's public mobile API.
func NewClient() *Client {
	return &Client{
		http:  &http.Client{Timeout: 15 * time.Second},
		base:  defaultBaseURL,
		cache: map[string]cacheEntry{},
		now:   time.Now,
	}
}

var (
	bracketContentRe = regexp.MustCompile(`[\(\[【][^\)\]】]*[\)\]】]`)
	seasonMarkerRe   = regexp.MustCompile(`第[一二三四五六七八九十百0-9]+季`)
	yearRe           = regexp.MustCompile(`(?:18|19|20)\d{2}`)
)

// SearchKeyword normalizes a title for searching VOD sources, dropping year
// brackets and season markers.
func SearchKeyword(title string) string {
	v := strings.TrimSpace(title)
	v = strings.ReplaceAll(v, "（", "(")
	v = strings.ReplaceAll(v, "）", ")")
	v = bracketContentRe.ReplaceAllString(v, " ")
	v = seasonMarkerRe.ReplaceAllString(v, " ")
	v = strings.Join(strings.Fields(v), " ")
	if v == "" {
		return strings.TrimSpace(title)
	}
	return v
}

func normalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsSpace(r), unicode.IsPunct(r), unicode.IsSymbol(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func yearOf(s string) string {
	return yearRe.FindString(s)
}

func kindHint(typeName string) string {
	t := strings.ToLower(strings.TrimSpace(typeName))
	if t == "" {
		return ""
	}
	switch {
	case strings.Contains(t, "综艺"), strings.Contains(t, "动漫"), strings.Contains(t, "动画"),
		strings.Contains(t, "连续剧"), strings.Contains(t, "电视剧"), strings.Contains(t, "剧集"),
		strings.Contains(t, "短剧"), strings.Contains(t, "国产剧"), strings.Contains(t, "欧美剧"),
		strings.Contains(t, "美剧"), strings.Contains(t, "韩剧"), strings.Contains(t, "日剧"),
		strings.Contains(t, "港剧"), strings.Contains(t, "台剧"), strings.HasSuffix(t, "剧"):
		return "tv"
	case strings.Contains(t, "电影"), strings.HasSuffix(t, "片"):
		return "movie"
	}
	return ""
}

type flexText string

func (t *flexText) UnmarshalJSON(b []byte) error {
	trimmed := strings.TrimSpace(string(b))
	if trimmed == "" || trimmed == "null" {
		*t = ""
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = flexText(strings.TrimSpace(s))
		return nil
	}
	var num json.Number
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if dec.Decode(&num) == nil {
		*t = flexText(num.String())
		return nil
	}
	*t = ""
	return nil
}

type searchResponse struct {
	Subjects struct {
		Items []struct {
			Target struct {
				ID       flexText `json:"id"`
				Title    string   `json:"title"`
				Year     flexText `json:"year"`
				CoverURL string   `json:"cover_url"`
				Rating   struct {
					Value float64 `json:"value"`
					Count int     `json:"count"`
					Max   float64 `json:"max"`
				} `json:"rating"`
			} `json:"target"`
			TargetID   flexText `json:"target_id"`
			TargetType string   `json:"target_type"`
		} `json:"items"`
	} `json:"subjects"`
}

type detailResponse struct {
	ID        flexText `json:"id"`
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Year      flexText `json:"year"`
	Intro     string   `json:"intro"`
	Genres    []string `json:"genres"`
	Countries []string `json:"countries"`
	Languages []string `json:"languages"`
	CoverURL  string   `json:"cover_url"`
	Rating    struct {
		Value float64 `json:"value"`
		Count int     `json:"count"`
		Max   float64 `json:"max"`
	} `json:"rating"`
	Directors []struct {
		Name string `json:"name"`
	} `json:"directors"`
	Actors []struct {
		Name string `json:"name"`
	} `json:"actors"`
}

type castPerson struct {
	ID              flexText `json:"id"`
	Name            string   `json:"name"`
	Character       string   `json:"character"`
	SimpleCharacter string   `json:"simple_character"`
	Avatar          struct {
		Large  string `json:"large"`
		Normal string `json:"normal"`
	} `json:"avatar"`
}

type castResponse struct {
	Directors []castPerson `json:"directors"`
	Actors    []castPerson `json:"actors"`
}

type candidate struct {
	id        string
	kind      string
	title     string
	year      string
	coverURL  string
	rating    float64
	hasRating bool
	score     int
}

// DetailByID loads a subject's metadata straight from its Douban id. The
// collection feeds already carry ids, so no search step is needed.
func (c *Client) DetailByID(ctx context.Context, id string) *Detail {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	d, err := c.fetchDetail(ctx, []string{"movie", "tv", "subject"}, id)
	if err != nil {
		return nil
	}
	kind := d.Type
	if kind != "movie" && kind != "tv" {
		kind = "movie"
	}
	detail := &Detail{
		ID:        id,
		Kind:      kind,
		Title:     strings.TrimSpace(d.Title),
		Year:      yearOf(string(d.Year)),
		Overview:  strings.Join(strings.Fields(d.Intro), " "),
		Cover:     strings.TrimSpace(d.CoverURL),
		Genres:    cleanStrings(d.Genres),
		Countries: cleanStrings(d.Countries),
		Languages: cleanStrings(d.Languages),
	}
	if rating, ok := validRating(d.Rating.Value, d.Rating.Count, d.Rating.Max); ok {
		detail.Rating, detail.HasRating = rating, true
	}
	return detail
}

// Lookup resolves a film or series by title/year and returns its Douban
// metadata. It returns (nil, nil) when no confident match is found.
func (c *Client) Lookup(ctx context.Context, q Query) (*Detail, error) {
	title := SearchKeyword(q.Title)
	if title == "" {
		return nil, nil
	}
	year := yearOf(q.Year)
	hint := kindHint(q.TypeName)
	key := strings.ToLower(normalizeTitle(title)) + "|" + year + "|" + hint
	if cached := c.cacheGet(key); cached != nil {
		return cached, nil
	}

	candidates, err := c.sortedCandidates(ctx, title, year, hint)
	if err != nil {
		return nil, err
	}
	norm := normalizeTitle(title)
	for _, cand := range candidates {
		d, err := c.fetchDetail(ctx, []string{cand.kind, "subject"}, cand.id)
		if err != nil {
			continue
		}
		if normalizeTitle(d.Title) != norm {
			continue
		}
		if d.Type != "" && d.Type != cand.kind {
			continue
		}
		detail := &Detail{
			ID:        cand.id,
			Kind:      cand.kind,
			Title:     firstNonEmpty(d.Title, cand.title),
			Year:      firstNonEmpty(yearOf(string(d.Year)), cand.year),
			Overview:  strings.TrimSpace(d.Intro),
			Cover:     firstNonEmpty(d.CoverURL, cand.coverURL),
			Genres:    cleanStrings(d.Genres),
			Countries: cleanStrings(d.Countries),
			Languages: cleanStrings(d.Languages),
		}
		if rating, ok := validRating(d.Rating.Value, d.Rating.Count, d.Rating.Max); ok {
			detail.Rating, detail.HasRating = rating, true
		} else if cand.hasRating {
			detail.Rating, detail.HasRating = cand.rating, true
		}

		var cast castResponse
		if err := c.getJSON(ctx, cand.kind+"/"+cand.id+"/celebrities", nil, &cast); err == nil {
			detail.Directors = castPeople(cast.Directors, 0)
			detail.Cast = castPeople(cast.Actors, 30)
		}
		if len(detail.Directors) == 0 {
			for _, p := range d.Directors {
				if name := strings.TrimSpace(p.Name); name != "" {
					detail.Directors = append(detail.Directors, Person{Name: name})
				}
			}
		}
		if len(detail.Cast) == 0 {
			for _, p := range d.Actors {
				if name := strings.TrimSpace(p.Name); name != "" {
					detail.Cast = append(detail.Cast, Person{Name: name})
				}
			}
		}
		c.cachePut(key, detail)
		return detail, nil
	}
	return nil, nil
}

func (c *Client) search(ctx context.Context, title string) ([]candidate, error) {
	var resp searchResponse
	params := url.Values{}
	params.Set("q", title)
	params.Set("type", "movie")
	params.Set("count", "20")
	params.Set("start", "0")
	if err := c.getJSON(ctx, "search/subjects", params, &resp); err != nil {
		return nil, err
	}
	norm := normalizeTitle(title)
	var out []candidate
	for i, row := range resp.Subjects.Items {
		kind := strings.TrimSpace(row.TargetType)
		if kind != "movie" && kind != "tv" {
			continue
		}
		id := string(row.Target.ID)
		if id == "" {
			id = string(row.TargetID)
		}
		if id == "" {
			continue
		}
		t := strings.TrimSpace(row.Target.Title)
		if normalizeTitle(t) != norm {
			continue
		}
		cand := candidate{
			id:       id,
			kind:     kind,
			title:    t,
			year:     yearOf(string(row.Target.Year)),
			coverURL: strings.TrimSpace(row.Target.CoverURL),
			score:    -i,
		}
		if r, ok := validRating(row.Target.Rating.Value, row.Target.Rating.Count, row.Target.Rating.Max); ok {
			cand.rating, cand.hasRating = r, true
		}
		out = append(out, cand)
	}
	return out, nil
}

func (c *Client) getJSON(ctx context.Context, path string, params url.Values, out any) error {
	base := c.base
	if base == "" {
		base = defaultBaseURL
	}
	rawURL := strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
	if len(params) > 0 {
		rawURL += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Referer", "https://m.douban.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	client := c.http
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
		return fmt.Errorf("douban api: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("douban api: %w", err)
	}
	return nil
}

func (c *Client) cacheGet(key string) *Detail {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		return nil
	}
	now := c.now
	if now == nil {
		now = time.Now
	}
	e, ok := c.cache[key]
	if !ok || now().After(e.until) {
		return nil
	}
	return e.detail
}

// ClearCache drops all cached metadata.
func (c *Client) ClearCache() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = map[string]cacheEntry{}
}

func (c *Client) cachePut(key string, detail *Detail) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string]cacheEntry{}
	}
	now := c.now
	if now == nil {
		now = time.Now
	}
	if len(c.cache) > 128 {
		for k := range c.cache {
			delete(c.cache, k)
			if len(c.cache) <= 64 {
				break
			}
		}
	}
	c.cache[key] = cacheEntry{detail: detail, until: now().Add(30 * time.Minute)}
}

func validRating(value float64, count int, max float64) (float64, bool) {
	if value <= 0 || value > 10 {
		return 0, false
	}
	if count == 0 {
		return 0, false
	}
	if max != 0 && max != 10 {
		return 0, false
	}
	return value, true
}

func castPeople(rows []castPerson, limit int) []Person {
	seen := map[string]bool{}
	var out []Person
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		portrait := strings.TrimSpace(row.Avatar.Large)
		if portrait == "" {
			portrait = strings.TrimSpace(row.Avatar.Normal)
		}
		role := cleanRole(row.Character)
		if role == "" {
			role = cleanRole(row.SimpleCharacter)
		}
		out = append(out, Person{ID: strings.TrimSpace(string(row.ID)), Name: name, Role: role, Portrait: portrait})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func cleanRole(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "饰")
	return strings.TrimSpace(s)
}

func cleanStrings(rows []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, row := range rows {
		s := strings.TrimSpace(row)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// scoreCandidates ranks candidates by the query's year and kind hints.
func scoreCandidates(candidates []candidate, year, hint string) []candidate {
	for i := range candidates {
		c := &candidates[i]
		if year != "" && c.year != "" {
			if c.year == year {
				c.score += 40
			} else {
				c.score -= 30
			}
		}
		if hint != "" {
			if c.kind == hint {
				c.score += 20
			} else {
				c.score -= 10
			}
		}
		if c.hasRating {
			c.score++
		}
	}
	sorted := append([]candidate(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].score > sorted[j].score })
	return sorted
}

// sortCandidatesForLookup applies year/kind scoring; kept separate so Lookup
// can use the query hints.
func (c *Client) sortedCandidates(ctx context.Context, title, year, hint string) ([]candidate, error) {
	cands, err := c.search(ctx, title)
	if err != nil {
		return nil, err
	}
	return scoreCandidates(cands, year, hint), nil
}
