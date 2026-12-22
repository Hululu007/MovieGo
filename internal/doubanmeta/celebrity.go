package doubanmeta

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CelebrityFact is one labelled detail of a person, such as 出生日期.
type CelebrityFact struct {
	Label string
	Value string
}

// CelebrityWork is one acting credit of a person.
type CelebrityWork struct {
	ID     string
	Title  string
	Year   string
	Role   string
	Poster string
	Rating float64
}

// Celebrity is the profile of one person from Douban.
type Celebrity struct {
	ID        string
	Name      string
	LatinName string
	Portrait  string
	Summary   string
	Facts     []CelebrityFact
	Works     []CelebrityWork
}

type celebrityResponse struct {
	ID         flexText `json:"id"`
	Title      string   `json:"title"`
	LatinTitle string   `json:"latin_title"`
	Cover      struct {
		Large struct {
			URL string `json:"url"`
		} `json:"large"`
		Normal struct {
			URL string `json:"url"`
		} `json:"normal"`
	} `json:"cover"`
	CoverImg struct {
		URL string `json:"url"`
	} `json:"cover_img"`
	Extra struct {
		ShortInfo string     `json:"short_info"`
		Info      [][]string `json:"info"`
	} `json:"extra"`
}

type celebrityWorksResponse struct {
	Works []struct {
		Roles []string `json:"roles"`
		Work  struct {
			ID    flexText `json:"id"`
			Title string   `json:"title"`
			Year  flexText `json:"year"`
			Pic   struct {
				Large  string `json:"large"`
				Normal string `json:"normal"`
			} `json:"pic"`
			Rating struct {
				Value float64 `json:"value"`
				Count int     `json:"count"`
				Max   float64 `json:"max"`
			} `json:"rating"`
		} `json:"work"`
	} `json:"works"`
}

func (c *Client) celebrityMemo() *memo[*Celebrity] {
	c.celebsOnce.Do(func() { c.celebs = newMemo[*Celebrity](30 * time.Minute) })
	return c.celebs
}

// Celebrity returns the profile, facts and known works of a Douban celebrity.
func (c *Client) Celebrity(ctx context.Context, id string) (*Celebrity, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	m := c.celebrityMemo()
	if v, _, hit := m.get(id); hit {
		return v, nil
	}
	var resp celebrityResponse
	if err := c.getJSON(ctx, "celebrity/"+url.PathEscape(id), nil, &resp); err != nil {
		return nil, err
	}
	out := &Celebrity{
		ID:        firstNonEmpty(string(resp.ID), id),
		Name:      strings.TrimSpace(resp.Title),
		LatinName: strings.TrimSpace(resp.LatinTitle),
		Portrait:  strings.TrimSpace(firstNonEmpty(resp.Cover.Large.URL, resp.Cover.Normal.URL, resp.CoverImg.URL)),
		Summary:   strings.Join(strings.Fields(resp.Extra.ShortInfo), " "),
	}
	seenFacts := map[string]bool{}
	for _, row := range resp.Extra.Info {
		if len(row) < 2 {
			continue
		}
		label := strings.TrimSpace(row[0])
		value := strings.Join(strings.Fields(row[1]), " ")
		if label == "" || value == "" || seenFacts[label] {
			continue
		}
		seenFacts[label] = true
		out.Facts = append(out.Facts, CelebrityFact{Label: label, Value: value})
	}
	if out.Name != "" {
		params := url.Values{}
		params.Set("start", "0")
		params.Set("count", strconv.Itoa(12))
		var works celebrityWorksResponse
		if err := c.getJSON(ctx, "celebrity/"+url.PathEscape(id)+"/works", params, &works); err == nil {
			seenWorks := map[string]bool{}
			for _, row := range works.Works {
				title := strings.TrimSpace(row.Work.Title)
				wid := strings.TrimSpace(string(row.Work.ID))
				if title == "" || wid == "" || seenWorks[wid] {
					continue
				}
				seenWorks[wid] = true
				w := CelebrityWork{
					ID:     wid,
					Title:  title,
					Year:   yearOf(string(row.Work.Year)),
					Role:   celebrityWorkRole(row.Roles),
					Poster: HighResPoster(firstNonEmpty(row.Work.Pic.Large, row.Work.Pic.Normal)),
				}
				if r, ok := validRating(row.Work.Rating.Value, row.Work.Rating.Count, row.Work.Rating.Max); ok {
					w.Rating = r
				}
				out.Works = append(out.Works, w)
			}
		}
	}
	m.put(id, out, true)
	return out, nil
}

// celebrityWorkRole pulls the character name out of a Douban role label such
// as "演员 (饰 安迪·杜佛兰 Andy Dufresne)".
func celebrityWorkRole(roles []string) string {
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if i := strings.Index(role, "饰 "); i >= 0 {
			role = strings.TrimSpace(role[i+len("饰 "):])
			role = strings.TrimSpace(strings.TrimSuffix(role, ")"))
			if role != "" {
				return role
			}
		}
		if strings.Contains(role, "配音") {
			return "配音"
		}
	}
	return ""
}
