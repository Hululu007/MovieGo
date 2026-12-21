package moviego

import (
	"encoding/json"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Category is a site category shown in the browse page.
type Category struct {
	ID   string
	Name string
}

// VodItem is a video card returned by a site.
type VodItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Pic      string `json:"pic"`
	Remarks  string `json:"remarks"`
	Year     string `json:"year"`
	Area     string `json:"area"`
	TypeName string `json:"typeName"`
	Score    string `json:"score"`
	Lang     string `json:"lang"`
	Actor    string `json:"actor"`
	Director string `json:"director"`
	Content  string `json:"content"`
	SiteKey  string `json:"siteKey"`
	SiteName string `json:"siteName"`
	Action   string `json:"action,omitempty"`
	Tag      string `json:"tag,omitempty"`
}

// IsFolder reports whether the item opens a browsable folder instead of a detail page.
func (v VodItem) IsFolder() bool {
	return strings.EqualFold(strings.TrimSpace(v.Tag), "folder")
}

// FilterValue is one option of a category filter.
type FilterValue struct {
	Name  string
	Value string
}

// Filter is one filter group of a category.
type Filter struct {
	Key    string
	Name   string
	Values []FilterValue
}

// PageResult is a page of videos with its categories.
type PageResult struct {
	Page       int
	PageCount  int
	Limit      int
	Total      int
	Categories []Category
	List       []VodItem
	Filters    map[string][]Filter
}

// Episode is one playable episode of a source.
type Episode struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// PlaySource is one play line with its episodes.
type PlaySource struct {
	Flag     string    `json:"flag"`
	FlagName string    `json:"flagName"`
	Episodes []Episode `json:"episodes"`
}

// VodDetail is the full description of a video.
type VodDetail struct {
	Item    VodItem
	Content string
	Sources []PlaySource
}

// PlaySpec is the answer of a site to a play request.
type PlaySpec struct {
	URL    string
	Parse  int
	JX     int
	Header map[string]string
}

// ResolvedPlay is a direct media address ready for the player.
type ResolvedPlay struct {
	URL    string
	Header map[string]string
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		return t.String()
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func asInt(v any, def int) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return int(n)
		}
	case string:
		s := strings.TrimSpace(t)
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return int(f)
		}
	case bool:
		if t {
			return 1
		}
		return 0
	}
	return def
}

func mapStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			s := strings.TrimSpace(asString(v))
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func parseJSONObject(data string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	switch t := v.(type) {
	case map[string]any:
		return t, nil
	case []any:
		return map[string]any{"list": t}, nil
	default:
		return map[string]any{}, nil
	}
}

func itemFromMap(m map[string]any) VodItem {
	return VodItem{
		ID:       mapStr(m, "vod_id", "id", "vodId"),
		Name:     mapStr(m, "vod_name", "name", "title"),
		Pic:      mapStr(m, "vod_pic", "pic", "cover", "vod_pic_thumb"),
		Remarks:  mapStr(m, "vod_remarks", "note", "remarks", "vod_note"),
		Year:     mapStr(m, "vod_year", "year"),
		Area:     mapStr(m, "vod_area", "area"),
		TypeName: mapStr(m, "type_name", "typeName", "type", "vod_type"),
		Score:    mapStr(m, "vod_score", "score"),
		Lang:     mapStr(m, "vod_lang", "lang"),
		Actor:    cleanCredits(mapStr(m, "vod_actor", "actor")),
		Director: cleanCredits(mapStr(m, "vod_director", "director")),
		Content:  stripHTML(mapStr(m, "vod_content", "des", "desc", "content")),
		Action:   strings.TrimSpace(mapStr(m, "action")),
		Tag:      strings.TrimSpace(mapStr(m, "vod_tag", "tag", "vod_class")),
	}
}

func categoryFromMap(m map[string]any) Category {
	return Category{
		ID:   mapStr(m, "type_id", "id", "tid"),
		Name: mapStr(m, "type_name", "name"),
	}
}

func parseFilters(v any) map[string][]Filter {
	out := map[string][]Filter{}
	root, ok := v.(map[string]any)
	if !ok {
		return out
	}
	for catID, rawGroups := range root {
		groups, ok := rawGroups.([]any)
		if !ok {
			continue
		}
		var parsed []Filter
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				continue
			}
			f := Filter{Key: mapStr(gm, "key"), Name: mapStr(gm, "name")}
			if vals, ok := gm["value"].([]any); ok {
				for _, item := range vals {
					vm, ok := item.(map[string]any)
					if !ok {
						continue
					}
					f.Values = append(f.Values, FilterValue{Name: mapStr(vm, "n", "name"), Value: mapStr(vm, "v", "value")})
				}
			}
			if f.Key != "" {
				parsed = append(parsed, f)
			}
		}
		out[catID] = parsed
	}
	return out
}

func parseEpisodeBlock(block string) []Episode {
	var out []Episode
	for _, part := range strings.Split(block, "#") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, link := "", part
		if i := strings.Index(part, "$"); i >= 0 {
			name = strings.TrimSpace(part[:i])
			link = strings.TrimSpace(part[i+1:])
		} else {
			name = "正片"
		}
		if link == "" {
			continue
		}
		if name == "" {
			name = link
		}
		out = append(out, Episode{Name: name, URL: link})
	}
	return out
}

func detailFromMap(m map[string]any, site Site) *VodDetail {
	item := itemFromMap(m)
	item.SiteKey = site.Key
	item.SiteName = site.Name
	d := &VodDetail{Item: item, Content: item.Content}
	fromRaw := listFieldString(m["vod_play_from"])
	urlRaw := listFieldString(m["vod_play_url"])
	if fromRaw == "" && urlRaw == "" {
		// Some sites nest the play data in a string.
		if s, ok := m["vod_play_list"].(string); ok {
			if parsed, err := parseJSONObject(s); err == nil && len(parsed) > 0 {
				m = parsed
				fromRaw = listFieldString(m["vod_play_from"])
				urlRaw = listFieldString(m["vod_play_url"])
			}
		}
	}
	froms := strings.Split(fromRaw, "$$$")
	urls := strings.Split(urlRaw, "$$$")
	for i, block := range urls {
		if strings.TrimSpace(block) == "" {
			continue
		}
		flag := ""
		if i < len(froms) {
			flag = strings.TrimSpace(froms[i])
		}
		if flag == "" {
			flag = "线路" + strconv.Itoa(i+1)
		}
		eps := parseEpisodeBlock(block)
		if len(eps) == 0 {
			continue
		}
		d.Sources = append(d.Sources, PlaySource{Flag: flag, FlagName: flag, Episodes: eps})
	}
	return d
}

func listFieldString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if s := strings.TrimSpace(asString(item)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "$$$")
	default:
		return asString(v)
	}
}

var (
	creditLinkRe = regexp.MustCompile(`\[a=[^\]]*\](.*?)\[/a\]`)
	creditOpenRe = regexp.MustCompile(`\[a=[^\]]*\]`)
)

// cleanCredits drops the TVBox cast markup that wraps actor names, as
// [a=cr:{"id":"...","name":"..."}]Name[/a], and decodes entities.
func cleanCredits(s string) string {
	if s == "" {
		return ""
	}
	s = creditLinkRe.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "[/a]", " ")
	s = creditOpenRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(html.UnescapeString(s))
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}

func stripHTML(s string) string {
	if s == "" {
		return ""
	}
	re := strings.NewReplacer(
		"<br>", "\n", "<br/>", "\n", "<br />", "\n", "<BR>", "\n",
		"</p>", "\n", "</P>", "\n", "</div>", "\n", "</li>", "\n",
	)
	s = re.Replace(s)
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	s = html.UnescapeString(b.String())
	// Some sources escape their copy twice, which leaves a literal "&nbsp;".
	if strings.Contains(s, "&") {
		s = html.UnescapeString(s)
	}
	lines := strings.Split(s, "\n")
	var out []string
	blank := 0
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			blank++
			if blank > 1 {
				continue
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func headerMap(v any) map[string]string {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]string, len(t))
		for k, val := range t {
			out[k] = asString(val)
		}
		return out
	case string:
		s := strings.TrimSpace(t)
		if s == "" || s == "[]" {
			return nil
		}
		if strings.HasPrefix(s, "{") {
			m, err := parseJSONObject(s)
			if err == nil {
				return headerMap(m)
			}
		}
	}
	return nil
}
