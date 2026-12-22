package doubanmeta

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Collections of the rexxar API used by the home page.
const (
	CollectionMovieShowing = "movie_showing" // 今日焦点
	CollectionMovieHot     = "movie_hot"     // 热播电影
	CollectionTVHot        = "tv_hot"        // 热播剧集
	CollectionTVDomestic   = "tv_domestic"   // 热搜（国产剧）
	CollectionShowHot      = "show_hot"      // 热播综艺
	CollectionTVAnimation  = "tv_animation"  // 热门动漫
)

// Subject is one item of a Douban collection.
type Subject struct {
	ID        string
	Title     string
	Year      string
	Rating    float64
	HasRating bool
	Cover     string
	Note      string
}

// Comment is one hot short review of a subject.
type Comment struct {
	ID     string
	Author string
	Text   string
	Stars  int
	Votes  int
}

// Photo is one poster or still of a subject.
type Photo struct {
	ID     string
	Type   string
	URL    string
	Width  int
	Height int
}

// memo caches one kind of answer for a while, including the "none" answer,
// so a page asking again does not hit the network again.
type memo[T any] struct {
	mu    sync.Mutex
	items map[string]memoEntry[T]
	ttl   time.Duration
}

type memoEntry[T any] struct {
	value T
	ok    bool
	until time.Time
}

func newMemo[T any](ttl time.Duration) *memo[T] {
	return &memo[T]{items: map[string]memoEntry[T]{}, ttl: ttl}
}

func (m *memo[T]) get(key string) (T, bool, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.items[key]
	if !ok || time.Now().After(e.until) {
		var zero T
		return zero, false, false
	}
	return e.value, e.ok, true
}

func (m *memo[T]) put(key string, value T, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.items) > 128 {
		for k := range m.items {
			delete(m.items, k)
			if len(m.items) <= 64 {
				break
			}
		}
	}
	m.items[key] = memoEntry[T]{value: value, ok: ok, until: time.Now().Add(m.ttl)}
}

type collectionResponse struct {
	Items []struct {
		ID     flexText `json:"id"`
		Title  string   `json:"title"`
		Year   flexText `json:"year"`
		Rating struct {
			Value float64 `json:"value"`
			Count int     `json:"count"`
			Max   float64 `json:"max"`
		} `json:"rating"`
		Cover *struct {
			URL string `json:"url"`
		} `json:"cover"`
		Pic *struct {
			Large  string `json:"large"`
			Normal string `json:"normal"`
			Small  string `json:"small"`
		} `json:"pic"`
		EpisodesInfo string `json:"episodes_info"`
		CardSubtitle string `json:"card_subtitle"`
	} `json:"subject_collection_items"`
	Total int `json:"total"`
}

type interestsResponse struct {
	Interests []struct {
		ID      flexText `json:"id"`
		Comment string   `json:"comment"`
		User    struct {
			Name string `json:"name"`
		} `json:"user"`
		Rating struct {
			Value float64 `json:"value"`
		} `json:"rating"`
		VoteCount int `json:"vote_count"`
	} `json:"interests"`
}

type photoImage struct {
	URL    string  `json:"url"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type photosResponse struct {
	Photos []struct {
		ID        flexText `json:"id"`
		PhotoType string   `json:"photo_type"`
		OwnerURI  string   `json:"owner_uri"`
		Image     struct {
			Large photoImage `json:"large"`
			Raw   photoImage `json:"raw"`
		} `json:"image"`
	} `json:"photos"`
	Total int `json:"total"`
}

// Collection returns one page of a Douban collection, such as the hot
// movies, and the total number of items it holds.
func (c *Client) Collection(ctx context.Context, name string, start, count int) ([]Subject, int, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, 0, nil
	}
	if count <= 0 {
		count = 24
	}
	params := url.Values{}
	params.Set("start", strconv.Itoa(max(start, 0)))
	params.Set("count", strconv.Itoa(count))
	var resp collectionResponse
	if err := c.getJSON(ctx, "subject_collection/"+name+"/items", params, &resp); err != nil {
		return nil, 0, err
	}
	items := make([]Subject, 0, len(resp.Items))
	seen := map[string]bool{}
	for _, row := range resp.Items {
		title := strings.TrimSpace(row.Title)
		cover := ""
		if row.Cover != nil {
			cover = strings.TrimSpace(row.Cover.URL)
		}
		if cover == "" && row.Pic != nil {
			cover = firstNonEmpty(row.Pic.Large, row.Pic.Normal, row.Pic.Small)
		}
		if title == "" || cover == "" || seen[title] {
			continue
		}
		seen[title] = true
		item := Subject{
			ID:    string(row.ID),
			Title: title,
			Year:  yearOf(string(row.Year)),
			Cover: cover,
			Note:  collectionNote(row.EpisodesInfo, row.CardSubtitle),
		}
		if r, ok := validRating(row.Rating.Value, row.Rating.Count, row.Rating.Max); ok {
			item.Rating, item.HasRating = r, true
		}
		items = append(items, item)
	}
	return items, resp.Total, nil
}

// collectionNote prefers the episode badge of a collection item and falls
// back to the year and country of its subtitle.
func collectionNote(episodesInfo, subtitle string) string {
	if info := strings.TrimSpace(episodesInfo); info != "" {
		return info
	}
	parts := strings.Split(subtitle, "/")
	if len(parts) > 2 {
		parts = parts[:2]
	}
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " / ")
}

// HotComments returns the hottest short reviews of a subject.
func (c *Client) HotComments(ctx context.Context, kind, id string, count int) ([]Comment, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	if count <= 0 {
		count = 5
	}
	params := url.Values{}
	params.Set("order_by", "hot")
	params.Set("start", "0")
	params.Set("count", strconv.Itoa(count))
	var resp interestsResponse
	if err := c.getJSON(ctx, kind+"/"+id+"/interests", params, &resp); err != nil {
		return nil, err
	}
	var out []Comment
	seen := map[string]bool{}
	for _, row := range resp.Interests {
		text := strings.TrimSpace(row.Comment)
		if text == "" {
			continue
		}
		key := string(row.ID)
		if key != "" {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		author := strings.TrimSpace(row.User.Name)
		if author == "" {
			author = "豆瓣用户"
		}
		item := Comment{ID: key, Author: author, Text: text}
		if stars := int(row.Rating.Value); stars >= 1 && stars <= 5 {
			item.Stars = stars
		}
		if row.VoteCount > 0 {
			item.Votes = row.VoteCount
		}
		out = append(out, item)
	}
	return out, nil
}

// Photos returns the posters (type "R") or stills (type "S") of a subject,
// widest first, keeping only pictures wide enough to back a page.
func (c *Client) Photos(ctx context.Context, kind, id, photoType string, count int) ([]Photo, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	if count <= 0 {
		count = 30
	}
	params := url.Values{}
	params.Set("type", photoType)
	params.Set("start", "0")
	params.Set("count", strconv.Itoa(count))
	params.Set("items_only", "1")
	var resp photosResponse
	if err := c.getJSON(ctx, kind+"/"+id+"/photos", params, &resp); err != nil {
		return nil, err
	}
	var out []Photo
	seen := map[string]bool{}
	for _, row := range resp.Photos {
		img := row.Image.Raw
		if img.URL == "" {
			img = row.Image.Large
		}
		url := strings.TrimSpace(img.URL)
		if url == "" || seen[url] || !isDoubanImageURL(url) {
			continue
		}
		w, h := int(img.Width), int(img.Height)
		if w < 640 || h < 320 || w*5 < h*7 {
			continue
		}
		seen[url] = true
		out = append(out, Photo{ID: string(row.ID), Type: row.PhotoType, URL: url, Width: w, Height: h})
	}
	return out, nil
}

// isDoubanImageURL reports whether url points at a Douban picture host.
func isDoubanImageURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, ".doubanio.com") || strings.HasSuffix(host, ".douban.com")
}

// HighResPoster swaps a Douban poster thumbnail for the original (raw)
// picture, the largest version Douban keeps; the raw path redirects to the
// large copy when no original is stored.
func HighResPoster(raw string) string {
	return strings.NewReplacer(
		"/view/photo/s_ratio_poster/public/", "/view/photo/raw/public/",
		"/view/photo/m_ratio_poster/public/", "/view/photo/raw/public/",
		"/view/photo/l_ratio_poster/public/", "/view/photo/raw/public/",
	).Replace(raw)
}

func (c *Client) stillMemo() *memo[string] {
	c.stillsOnce.Do(func() { c.stills = newMemo[string](30 * time.Minute) })
	return c.stills
}

func (c *Client) introMemo() *memo[string] {
	c.introsOnce.Do(func() { c.intros = newMemo[string](30 * time.Minute) })
	return c.intros
}

// Still returns the widest horizontal still of a subject, which backs the
// home hero. It is empty when the subject has none.
func (c *Client) Still(ctx context.Context, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	m := c.stillMemo()
	if v, _, hit := m.get(id); hit {
		return v
	}
	var best string
	bestWidth := 0
	for _, kind := range []string{"movie", "tv"} {
		photos, err := c.Photos(ctx, kind, id, "S", 20)
		if err != nil {
			continue
		}
		for _, p := range photos {
			if p.Width > p.Height && p.Width > bestWidth {
				best, bestWidth = p.URL, p.Width
			}
		}
		if best != "" {
			break
		}
	}
	m.put(id, best, best != "")
	return best
}

// fetchDetail reads a subject's detail payload trying each kind path in
// turn. Douban's IP rate limit (subject_ip_rate_limit 1309) hits these
// endpoints intermittently, and the shared subject/{id} path — which
// answers for both kinds — often stays reachable when movie/{id} and
// tv/{id} do not, so it backs the kind-specific paths up.
func (c *Client) fetchDetail(ctx context.Context, kinds []string, id string) (*detailResponse, error) {
	for _, kind := range kinds {
		var d detailResponse
		if err := c.getJSON(ctx, kind+"/"+id, nil, &d); err != nil {
			continue
		}
		if d.ID == "" {
			continue
		}
		return &d, nil
	}
	return nil, fmt.Errorf("douban api: subject %s unreachable", id)
}

// Intro returns the overview of a subject by its Douban id.
func (c *Client) Intro(ctx context.Context, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	m := c.introMemo()
	if v, _, hit := m.get(id); hit {
		return v
	}
	intro := ""
	if d, err := c.fetchDetail(ctx, []string{"subject", "movie", "tv"}, id); err == nil {
		intro = strings.Join(strings.Fields(d.Intro), " ")
	}
	if intro == "" {
		intro = c.introFromWeb(ctx, id)
	}
	m.put(id, intro, intro != "")
	return intro
}

const mobileUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1"

var (
	// subjectIntroRe takes the first paragraph of the subject-intro section
	// of the mobile web page.
	subjectIntroRe = regexp.MustCompile(`(?s)class="subject-intro".*?<p[^>]*>(.*?)</p>`)
	introTagRe     = regexp.MustCompile(`<[^>]*>`)
)

// introFromWeb reads the subject's intro off its mobile web page, which
// stays reachable when the rexxar detail API rate limits the network's IP.
func (c *Client) introFromWeb(ctx context.Context, id string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://m.douban.com/movie/subject/"+url.PathEscape(id)+"/", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", mobileUserAgent)
	req.Header.Set("Referer", "https://m.douban.com/")
	client := c.http
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return ""
	}
	m := subjectIntroRe.FindSubmatch(body)
	if m == nil {
		return ""
	}
	text := html.UnescapeString(introTagRe.ReplaceAllString(string(m[1]), " "))
	return strings.Join(strings.Fields(text), " ")
}

type recommendationsResponse []struct {
	ID           flexText `json:"id"`
	Title        string   `json:"title"`
	CardSubtitle string   `json:"card_subtitle"`
	Pic          struct {
		Large  string `json:"large"`
		Normal string `json:"normal"`
	} `json:"pic"`
}

// Recommendations returns Douban's "people also like" list for a subject.
func (c *Client) Recommendations(ctx context.Context, kind, id string, count int) ([]Subject, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	if kind != "tv" {
		kind = "movie"
	}
	if count <= 0 {
		count = 12
	}
	var rows recommendationsResponse
	if err := c.getJSON(ctx, kind+"/"+id+"/recommendations", nil, &rows); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Subject
	for _, row := range rows {
		title := strings.TrimSpace(row.Title)
		sid := strings.TrimSpace(string(row.ID))
		if title == "" || sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		cover := strings.TrimSpace(row.Pic.Large)
		if cover == "" {
			cover = strings.TrimSpace(row.Pic.Normal)
		}
		year := ""
		if parts := strings.Split(strings.TrimSpace(row.CardSubtitle), "/"); len(parts) > 0 {
			year = yearOf(parts[0])
		}
		out = append(out, Subject{
			ID:    sid,
			Title: title,
			Year:  year,
			Cover: HighResPoster(cover),
			Note:  strings.TrimSpace(row.CardSubtitle),
		})
		if len(out) >= count {
			break
		}
	}
	return out, nil
}
