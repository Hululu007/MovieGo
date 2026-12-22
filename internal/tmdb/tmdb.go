// Package tmdb fetches film and series metadata from TMDB, which supplies
// high resolution backdrops, per-episode stills, cast portraits and similar
// titles. It never blocks the app: callers fall back to Douban when the key
// is missing or the request fails.
package tmdb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	// api.themoviedb.org is frequently unreachable from mainland networks;
	// api.tmdb.org is the official mirror used by desktop clients there.
	defaultBaseURL = "https://api.tmdb.org/3"
	imageBaseURL   = "https://image.tmdb.org/t/p"
	browserUA      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
)

// Person is one cast member with a TMDB portrait.
type Person struct {
	ID       int
	Name     string
	Role     string
	Portrait string
}

// Episode is one episode of a season with its still and title.
type Episode struct {
	Number int
	Name   string
	Still  string
}

// Recommendation is one similar title returned by TMDB.
type Recommendation struct {
	ID          int
	Kind        string
	Title       string
	Year        string
	Poster      string
	Overview    string
	VoteAverage float64
}

// Detail is the TMDB metadata collected for one film or series.
type Detail struct {
	ID              int
	Kind            string // "movie" or "tv"
	Title           string
	Year            string
	Overview        string
	Rating          float64
	Backdrop        string
	Logo            string
	Cast            []Person
	Recommendations []Recommendation
	Episodes        map[int]Episode
}

// Query describes the item to look up on TMDB.
type Query struct {
	Title    string
	Year     string
	TypeName string
}

type cacheEntry struct {
	detail *Detail
	until  time.Time
}

// Client is a small cached TMDB client.
type Client struct {
	http   *http.Client
	base   string
	key    string
	now    func() time.Time
	mu     sync.Mutex
	cache  map[string]cacheEntry
	seMu   sync.Mutex
	seSon  map[string]seasonEntry
	pmu    sync.Mutex
	people map[int]personEntry
}

type seasonEntry struct {
	rows  map[int]Episode
	until time.Time
}

type personEntry struct {
	detail *PersonDetail
	until  time.Time
}

// packagedAPIKey is filled at build time with an obfuscated key blob through
// -ldflags "-X moviego/internal/tmdb.packagedAPIKey=..." so release builds can
// ship working out of the box while the secret stays out of the repository and
// the binary has no plaintext key.
var packagedAPIKey string

// decodePackagedKey reverses the build-time obfuscation: the blob is the
// base64 of the reversed key. This only hides the plaintext from string scans,
// it is not cryptographic protection.
func decodePackagedKey(blob string) string {
	blob = strings.TrimSpace(blob)
	if blob == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return ""
	}
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	return strings.TrimSpace(string(raw))
}

// NewClient resolves the API key from the process environment, then from the
// build-time injected key, then from the user's persistent environment.
func NewClient() *Client {
	key := strings.TrimSpace(os.Getenv("MOVIEGO_TMDB_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("TMDB_API_KEY"))
	}
	if key == "" {
		key = decodePackagedKey(packagedAPIKey)
	}
	if key == "" {
		key = userEnvKey()
	}
	return &Client{
		http:   &http.Client{Timeout: 15 * time.Second},
		base:   defaultBaseURL,
		key:    key,
		now:    time.Now,
		cache:  map[string]cacheEntry{},
		seSon:  map[string]seasonEntry{},
		people: map[int]personEntry{},
	}
}

// Enabled reports whether an API key is configured.
func (c *Client) Enabled() bool { return c != nil && c.key != "" }

var (
	bracketRe = regexp.MustCompile(`[\(\[【][^\)\]】]*[\)\]】]`)
	seasonRe  = regexp.MustCompile(`第[一二三四五六七八九十百0-9]+季`)
	yearRe    = regexp.MustCompile(`(?:18|19|20)\d{2}`)
)

func searchKeyword(title string) string {
	v := strings.TrimSpace(title)
	v = strings.ReplaceAll(v, "（", "(")
	v = strings.ReplaceAll(v, "）", ")")
	v = bracketRe.ReplaceAllString(v, " ")
	v = seasonRe.ReplaceAllString(v, " ")
	v = strings.Join(strings.Fields(v), " ")
	if v == "" {
		return strings.TrimSpace(title)
	}
	return v
}

func normalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = seasonRe.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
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

func yearOf(s string) string {
	if m := yearRe.FindString(s); m != "" {
		return m
	}
	return ""
}

type searchResponse struct {
	Results []searchRow `json:"results"`
}

type searchRow struct {
	ID           int     `json:"id"`
	MediaType    string  `json:"media_type"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	OriginalName string  `json:"original_name"`
	OriginalTit  string  `json:"original_title"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	Popularity   float64 `json:"popularity"`
}

type detailResponse struct {
	ID               int     `json:"id"`
	Title            string  `json:"title"`
	Name             string  `json:"name"`
	Overview         string  `json:"overview"`
	VoteAverage      float64 `json:"vote_average"`
	BackdropPath     string  `json:"backdrop_path"`
	ReleaseDate      string  `json:"release_date"`
	FirstAirDate     string  `json:"first_air_date"`
	OriginalLanguage string  `json:"original_language"`
	Seasons          []struct {
		SeasonNumber int `json:"season_number"`
		EpisodeCount int `json:"episode_count"`
	} `json:"seasons"`
	Images struct {
		Backdrops []imageRow `json:"backdrops"`
		Logos     []imageRow `json:"logos"`
	} `json:"images"`
	Credits struct {
		Cast []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
		} `json:"cast"`
	} `json:"credits"`
	Recommendations struct {
		Results []recRow `json:"results"`
	} `json:"recommendations"`
	Similar struct {
		Results []recRow `json:"results"`
	} `json:"similar"`
}

type imageRow struct {
	FilePath string  `json:"file_path"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Iso      string  `json:"iso_639_1"`
	Aspect   float64 `json:"aspect_ratio"`
}

type recRow struct {
	ID           int     `json:"id"`
	MediaType    string  `json:"media_type"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	OriginalName string  `json:"original_name"`
	OriginalTit  string  `json:"original_title"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	PosterPath   string  `json:"poster_path"`
	Overview     string  `json:"overview"`
	VoteAverage  float64 `json:"vote_average"`
}

type seasonResponse struct {
	Episodes []struct {
		EpisodeNumber int    `json:"episode_number"`
		Name          string `json:"name"`
		StillPath     string `json:"still_path"`
	} `json:"episodes"`
}

func (c *Client) getJSON(ctx context.Context, path string, params url.Values, out any) error {
	params.Set("api_key", c.key)
	params.Set("language", "zh-CN")
	u := strings.TrimRight(c.base, "/") + "/" + strings.TrimLeft(path, "/") + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", browserUA)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb %s: %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Lookup resolves a film or series on TMDB and returns its detail, including
// the season episode stills when it is a TV show.
func (c *Client) Lookup(ctx context.Context, q Query) (*Detail, error) {
	if !c.Enabled() {
		return nil, nil
	}
	title := searchKeyword(q.Title)
	if title == "" {
		return nil, nil
	}
	year := yearOf(q.Year)
	hint := kindHint(q.TypeName)
	cacheKey := strings.ToLower(normalizeTitle(title)) + "|" + year + "|" + hint
	if d := c.cacheGet(cacheKey); d != nil {
		return d, nil
	}

	params := url.Values{}
	params.Set("query", title)
	params.Set("include_adult", "false")
	params.Set("page", "1")
	var sr searchResponse
	if err := c.getJSON(ctx, "search/multi", params, &sr); err != nil {
		return nil, err
	}
	norm := normalizeTitle(title)
	bestIdx := -1
	bestScore := 0
	d := detailResponse{}
	bestKind := ""
	for _, row := range sr.Results {
		kind := row.MediaType
		if kind != "movie" && kind != "tv" {
			continue
		}
		if hint != "" && kind != hint {
			continue
		}
		names := []string{row.Title, row.Name, row.OriginalTit, row.OriginalName}
		if !matchesAny(names, norm) {
			continue
		}
		candYear := yearOf(firstNonEmpty(row.ReleaseDate, row.FirstAirDate))
		score := 1
		if year != "" && candYear == year {
			score += 2
		}
		if row.Popularity > 20 {
			score++
		}
		if score > bestScore {
			bestScore = score
			bestIdx = row.ID
			bestKind = kind
		}
	}
	if bestIdx < 0 {
		return nil, nil
	}

	dp := url.Values{}
	dp.Set("append_to_response", "images,credits,recommendations,similar")
	dp.Set("include_image_language", "zh,en,null")
	if err := c.getJSON(ctx, bestKind+"/"+strconv.Itoa(bestIdx), dp, &d); err != nil {
		return nil, err
	}
	if d.ID != 0 && d.ID != bestIdx {
		return nil, nil
	}
	detail := &Detail{
		ID:       bestIdx,
		Kind:     bestKind,
		Title:    firstNonEmpty(d.Title, d.Name, title),
		Year:     yearOf(firstNonEmpty(d.ReleaseDate, d.FirstAirDate)),
		Overview: strings.TrimSpace(d.Overview),
		Rating:   d.VoteAverage,
		Backdrop: pickBackdrop(d.Images.Backdrops, d.BackdropPath),
		Logo:     pickLogo(d.Images.Logos, d.OriginalLanguage),
	}
	for i, row := range d.Credits.Cast {
		name := strings.TrimSpace(row.Name)
		if name == "" || i >= 30 {
			continue
		}
		portrait := ""
		if p := strings.TrimSpace(row.ProfilePath); p != "" {
			portrait = imageBaseURL + "/w185" + p
		}
		detail.Cast = append(detail.Cast, Person{
			ID:       row.ID,
			Name:     name,
			Role:     strings.TrimSpace(row.Character),
			Portrait: portrait,
		})
	}
	seen := map[string]bool{}
	for _, group := range [][]recRow{d.Recommendations.Results, d.Similar.Results} {
		for _, row := range group {
			if len(detail.Recommendations) >= 20 {
				break
			}
			kind := row.MediaType
			if kind == "" {
				kind = bestKind
			}
			if (kind != "movie" && kind != "tv") || row.ID <= 0 {
				continue
			}
			if kind == bestKind && row.ID == detail.ID {
				continue
			}
			title := firstNonEmpty(row.Title, row.Name, row.OriginalTit, row.OriginalName)
			if title == "" {
				continue
			}
			key := kind + ":" + strconv.Itoa(row.ID)
			if seen[key] {
				continue
			}
			seen[key] = true
			poster := ""
			if p := strings.TrimSpace(row.PosterPath); p != "" {
				poster = imageBaseURL + "/w342" + p
			}
			detail.Recommendations = append(detail.Recommendations, Recommendation{
				ID:          row.ID,
				Kind:        kind,
				Title:       title,
				Year:        yearOf(firstNonEmpty(row.ReleaseDate, row.FirstAirDate)),
				Poster:      poster,
				Overview:    strings.TrimSpace(row.Overview),
				VoteAverage: row.VoteAverage,
			})
		}
	}
	if bestKind == "tv" {
		season := 1
		for _, s := range d.Seasons {
			if s.SeasonNumber > 0 {
				season = s.SeasonNumber
				break
			}
		}
		if eps, err := c.Season(ctx, bestIdx, season); err == nil && len(eps) > 0 {
			detail.Episodes = eps
		}
	}
	c.cachePut(cacheKey, detail)
	return detail, nil
}

// Season returns the episodes of one TV season keyed by episode number.
func (c *Client) Season(ctx context.Context, tvID, season int) (map[int]Episode, error) {
	if !c.Enabled() || tvID <= 0 {
		return nil, nil
	}
	key := strconv.Itoa(tvID) + ":" + strconv.Itoa(season)
	if rows := c.seasonGet(key); rows != nil {
		return rows, nil
	}
	var resp seasonResponse
	path := "tv/" + strconv.Itoa(tvID) + "/season/" + strconv.Itoa(season)
	if err := c.getJSON(ctx, path, url.Values{}, &resp); err != nil {
		return nil, err
	}
	out := map[int]Episode{}
	for _, row := range resp.Episodes {
		if row.EpisodeNumber <= 0 {
			continue
		}
		still := ""
		if p := strings.TrimSpace(row.StillPath); p != "" {
			still = imageBaseURL + "/w780" + p
		}
		out[row.EpisodeNumber] = Episode{
			Number: row.EpisodeNumber,
			Name:   strings.TrimSpace(row.Name),
			Still:  still,
		}
	}
	c.seasonPut(key, out)
	return out, nil
}

// PersonWork is one acting credit of a person.
type PersonWork struct {
	ID        int
	Kind      string // "movie" or "tv"
	Title     string
	Year      string
	Character string
	Poster    string
	Rating    float64
}

// PersonDetail is the biography and acting credits of one person.
type PersonDetail struct {
	ID           int
	Name         string
	AlsoKnownAs  []string
	Biography    string
	Birthday     string
	Deathday     string
	Gender       int
	PlaceOfBirth string
	Department   string
	Profile      string
	Works        []PersonWork
}

type personResponse struct {
	ID                 int      `json:"id"`
	Name               string   `json:"name"`
	AlsoKnownAs        []string `json:"also_known_as"`
	Biography          string   `json:"biography"`
	Birthday           string   `json:"birthday"`
	Deathday           string   `json:"deathday"`
	Gender             int      `json:"gender"`
	PlaceOfBirth       string   `json:"place_of_birth"`
	KnownForDepartment string   `json:"known_for_department"`
	ProfilePath        string   `json:"profile_path"`
	CombinedCredits    struct {
		Cast []personCreditRow `json:"cast"`
	} `json:"combined_credits"`
}

type personCreditRow struct {
	ID           int     `json:"id"`
	MediaType    string  `json:"media_type"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Character    string  `json:"character"`
	PosterPath   string  `json:"poster_path"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	Popularity   float64 `json:"popularity"`
	VoteAverage  float64 `json:"vote_average"`
	VoteCount    int     `json:"vote_count"`
	Adult        bool    `json:"adult"`
}

// Person returns the biography and acting credits of a person by TMDB id.
func (c *Client) Person(ctx context.Context, id int) (*PersonDetail, error) {
	if !c.Enabled() || id <= 0 {
		return nil, nil
	}
	if d := c.personGet(id); d != nil {
		return d, nil
	}
	params := url.Values{}
	params.Set("append_to_response", "combined_credits")
	var resp personResponse
	if err := c.getJSON(ctx, "person/"+strconv.Itoa(id), params, &resp); err != nil {
		return nil, err
	}
	out := &PersonDetail{
		ID:           resp.ID,
		Name:         strings.TrimSpace(resp.Name),
		AlsoKnownAs:  cleanNames(resp.AlsoKnownAs),
		Biography:    strings.TrimSpace(resp.Biography),
		Birthday:     strings.TrimSpace(resp.Birthday),
		Deathday:     strings.TrimSpace(resp.Deathday),
		Gender:       resp.Gender,
		PlaceOfBirth: strings.TrimSpace(resp.PlaceOfBirth),
		Department:   strings.TrimSpace(resp.KnownForDepartment),
	}
	if out.ID == 0 {
		out.ID = id
	}
	if p := strings.TrimSpace(resp.ProfilePath); p != "" {
		out.Profile = imageBaseURL + "/w342" + p
	}
	out.Works = personWorks(resp.CombinedCredits.Cast)
	c.personPut(id, out)
	return out, nil
}

func cleanNames(rows []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, row := range rows {
		name := strings.TrimSpace(row)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// personWorks picks the best known acting credits, most popular first.
func personWorks(rows []personCreditRow) []PersonWork {
	type scored struct {
		work  PersonWork
		score float64
		votes int
		order int
	}
	seen := map[string]bool{}
	var list []scored
	for i, row := range rows {
		kind := strings.TrimSpace(row.MediaType)
		if row.Adult || (kind != "movie" && kind != "tv") || row.ID <= 0 {
			continue
		}
		title := firstNonEmpty(row.Title, row.Name)
		if title == "" {
			continue
		}
		key := kind + ":" + strconv.Itoa(row.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		poster := ""
		if p := strings.TrimSpace(row.PosterPath); p != "" {
			poster = imageBaseURL + "/w185" + p
		}
		list = append(list, scored{
			work: PersonWork{
				ID:        row.ID,
				Kind:      kind,
				Title:     title,
				Year:      yearOf(firstNonEmpty(row.ReleaseDate, row.FirstAirDate)),
				Character: strings.TrimSpace(row.Character),
				Poster:    poster,
				Rating:    row.VoteAverage,
			},
			score: row.Popularity,
			votes: row.VoteCount,
			order: i,
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		if list[i].votes != list[j].votes {
			return list[i].votes > list[j].votes
		}
		return list[i].order < list[j].order
	})
	if len(list) > 12 {
		list = list[:12]
	}
	out := make([]PersonWork, 0, len(list))
	for _, item := range list {
		out = append(out, item.work)
	}
	return out
}

func (c *Client) personGet(id int) *PersonDetail {
	c.pmu.Lock()
	defer c.pmu.Unlock()
	e, ok := c.people[id]
	if !ok || c.now().After(e.until) {
		return nil
	}
	return e.detail
}

func (c *Client) personPut(id int, d *PersonDetail) {
	c.pmu.Lock()
	defer c.pmu.Unlock()
	if c.people == nil {
		c.people = map[int]personEntry{}
	}
	c.people[id] = personEntry{detail: d, until: c.now().Add(30 * time.Minute)}
}

func matchesAny(names []string, norm string) bool {
	for _, n := range names {
		if n != "" && normalizeTitle(n) == norm {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func pickBackdrop(rows []imageRow, fallbackPath string) string {
	type cand struct {
		path  string
		rank  int
		width int
		order int
	}
	var cands []cand
	fallback := strings.TrimSpace(fallbackPath)
	for i, row := range rows {
		p := strings.TrimSpace(row.FilePath)
		if p == "" {
			continue
		}
		if row.Height > 0 && row.Width > 0 && row.Width <= row.Height {
			if p == fallback {
				fallback = ""
			}
			continue
		}
		if row.Aspect > 0 && row.Aspect <= 1 {
			if p == fallback {
				fallback = ""
			}
			continue
		}
		rank := 2
		if row.Width >= 1920 {
			rank = 0
		}
		if strings.TrimSpace(row.Iso) == "" {
			// keep rank unchanged: unlabelled art is preferred
		} else {
			rank++
		}
		cands = append(cands, cand{path: p, rank: rank, width: row.Width, order: i})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		if cands[i].width != cands[j].width {
			return cands[i].width > cands[j].width
		}
		return cands[i].order < cands[j].order
	})
	if len(cands) > 0 {
		return imageBaseURL + "/original" + cands[0].path
	}
	if fallback != "" {
		return imageBaseURL + "/original" + fallback
	}
	return ""
}

// pickLogo chooses a transparent title logo, preferring Chinese artwork.
func pickLogo(rows []imageRow, originalLanguage string) string {
	orig := strings.ToLower(strings.TrimSpace(originalLanguage))
	if i := strings.Index(orig, "-"); i > 0 {
		orig = orig[:i]
	}
	for _, want := range []string{"zh", orig, "en"} {
		if want == "" {
			continue
		}
		for _, row := range rows {
			p := strings.TrimSpace(row.FilePath)
			if p == "" {
				continue
			}
			lang := strings.ToLower(strings.TrimSpace(row.Iso))
			if i := strings.Index(lang, "-"); i > 0 {
				lang = lang[:i]
			}
			if lang == want {
				return imageBaseURL + "/w500" + p
			}
		}
	}
	for _, row := range rows {
		if p := strings.TrimSpace(row.FilePath); p != "" {
			return imageBaseURL + "/w500" + p
		}
	}
	return ""
}

func (c *Client) cacheGet(key string) *Detail {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[key]
	if !ok || c.now().After(e.until) {
		return nil
	}
	return e.detail
}

func (c *Client) cachePut(key string, d *Detail) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache[key] = cacheEntry{detail: d, until: c.now().Add(30 * time.Minute)}
}

func (c *Client) seasonGet(key string) map[int]Episode {
	c.seMu.Lock()
	defer c.seMu.Unlock()
	e, ok := c.seSon[key]
	if !ok || c.now().After(e.until) {
		return nil
	}
	return e.rows
}

func (c *Client) seasonPut(key string, rows map[int]Episode) {
	c.seMu.Lock()
	defer c.seMu.Unlock()
	c.seSon[key] = seasonEntry{rows: rows, until: c.now().Add(30 * time.Minute)}
}
