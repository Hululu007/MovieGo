package moviego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"moviego/internal/posterurl"
)

// DefaultUserAgent is sent with HTTP CMS requests unless a site sets its own.
const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// CMS talks to plain HTTP collection APIs (TVBox type 0 XML and type 1 JSON).
type CMS struct {
	Client *http.Client
}

// NewCMS returns a CMS client with sensible timeouts.
func NewCMS() *CMS {
	return &CMS{Client: &http.Client{Timeout: 20 * time.Second}}
}

func buildEndpoint(endpoint string, params [][2]string) string {
	if len(params) == 0 {
		return endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	q := u.Query()
	for _, p := range params {
		q.Set(p[0], p[1])
	}
	u.RawQuery = q.Encode()
	// Preserve a query-only endpoint such as "https://host/api.php/provide/vod/?ac=list".
	return u.String()
}

func (c *CMS) request(ctx context.Context, site Site, endpoint string, params [][2]string, postBody []byte) ([]byte, string, error) {
	target := buildEndpoint(endpoint, params)
	var bodyReader io.Reader
	method := http.MethodGet
	if postBody != nil {
		method = http.MethodPost
		bodyReader = bytes.NewReader(postBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return nil, target, err
	}
	ua := DefaultUserAgent
	for k, v := range site.Header {
		if strings.EqualFold(k, "user-agent") && strings.TrimSpace(v) != "" {
			ua = v
		}
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	if postBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range site.Header {
		if v == "" {
			continue
		}
		switch strings.ToLower(k) {
		case "host", "content-length":
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, target, fmt.Errorf("请求站点失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, target, fmt.Errorf("读取站点响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, target, fmt.Errorf("站点返回状态码 %d", resp.StatusCode)
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return data, finalURL, nil
}

// Home fetches the home page: categories and featured videos.
func extendParamOf(site Site) string {
	ext := strings.TrimSpace(site.Ext)
	if ext == "" {
		return ""
	}
	if site.Type == 4 {
		return ext
	}
	if strings.HasPrefix(ext, "http://") || strings.HasPrefix(ext, "https://") {
		return ""
	}
	return ext
}

func (c *CMS) Home(ctx context.Context, site Site) (*PageResult, error) {
	endpoint := site.CMSEndpoint()
	if endpoint == "" {
		return nil, errors.New("站源没有有效的 HTTP 地址")
	}
	var baseParams [][2]string
	if site.Type == 4 {
		baseParams = append(baseParams, [2]string{"filter", "1"})
	}
	ext := extendParamOf(site)
	if ext != "" {
		baseParams = append(baseParams, [2]string{"extend", ext})
	}
	body, finalURL, err := c.request(ctx, site, endpoint, baseParams, nil)
	if err != nil {
		return nil, err
	}
	pr := parsePageContent(body, site, finalURL)
	if len(pr.Categories) == 0 && len(pr.List) == 0 && site.Type != 4 {
		fallback := [][2]string{{"ac", "videolist"}, {"pg", "1"}}
		if ext != "" {
			fallback = append(fallback, [2]string{"extend", ext})
		}
		if b, u, e := c.request(ctx, site, endpoint, fallback, nil); e == nil {
			pr = parsePageContent(b, site, u)
		}
	}
	if len(pr.Categories) == 0 && len(pr.List) == 0 && site.Type == 1 {
		fallback := [][2]string{{"ac", "detail"}, {"pg", "1"}}
		if ext != "" {
			fallback = append(fallback, [2]string{"extend", ext})
		}
		if b, u, e := c.request(ctx, site, endpoint, fallback, nil); e == nil {
			pr = parsePageContent(b, site, u)
		}
	}
	if len(site.Categories) > 0 && len(pr.Categories) > 0 {
		allowed := map[string]bool{}
		for _, n := range site.Categories {
			allowed[n] = true
		}
		var filtered []Category
		for _, cat := range pr.Categories {
			if allowed[cat.Name] {
				filtered = append(filtered, cat)
			}
		}
		if len(filtered) > 0 {
			pr.Categories = filtered
		}
	}
	return pr, nil
}

// Category fetches one page of a category. extend carries active filter
// values; type 1 sites receive them as f=<JSON> and type 4 sites as
// ext=<base64 UTF8 JSON>.
func (c *CMS) Category(ctx context.Context, site Site, tid string, page int, extend map[string]string) (*PageResult, error) {
	if page < 1 {
		page = 1
	}
	endpoint := site.CMSEndpoint()
	if endpoint == "" {
		return nil, errors.New("站源没有有效的 HTTP 地址")
	}
	ac := "detail"
	if site.Type == 0 {
		ac = "videolist"
	}
	params := [][2]string{{"ac", ac}, {"t", tid}, {"pg", strconv.Itoa(page)}}
	ext := extendParamOf(site)
	if ext != "" {
		params = append(params, [2]string{"extend", ext})
	}
	extendJSON := []byte("{}")
	if len(extend) > 0 {
		if b, err := json.Marshal(extend); err == nil {
			extendJSON = b
		}
	}
	if site.Type == 1 && len(extend) > 0 {
		params = append(params, [2]string{"f", string(extendJSON)})
	}
	if site.Type == 4 {
		params = append(params, [2]string{"ext", base64.StdEncoding.EncodeToString(extendJSON)})
	}
	body, finalURL, err := c.request(ctx, site, endpoint, params, nil)
	if err != nil {
		return nil, err
	}
	pr := parsePageContent(body, site, finalURL)
	if len(pr.List) == 0 && site.Type == 1 {
		params[0][1] = "videolist"
		if b, u, e := c.request(ctx, site, endpoint, params, nil); e == nil {
			pr = parsePageContent(b, site, u)
		}
	}
	if len(pr.List) == 0 && site.Type != 4 {
		altParams := [][2]string{{"t", tid}, {"pg", strconv.Itoa(page)}}
		if ext != "" {
			altParams = append(altParams, [2]string{"extend", ext})
		}
		if site.Type == 1 && len(extend) > 0 {
			altParams = append(altParams, [2]string{"f", string(extendJSON)})
		}
		if b, u, e := c.request(ctx, site, endpoint, altParams, nil); e == nil {
			alt := parsePageContent(b, site, u)
			if len(alt.List) > 0 {
				pr = alt
			}
		}
	}
	return pr, nil
}

// Detail fetches the detail of one video.
func (c *CMS) Detail(ctx context.Context, site Site, id string) (*VodDetail, error) {
	endpoint := site.CMSEndpoint()
	if endpoint == "" {
		return nil, errors.New("站源没有有效的 HTTP 地址")
	}
	ac := "detail"
	if site.Type == 0 {
		ac = "videolist"
	}
	ext := extendParamOf(site)
	detailParams := [][2]string{{"ac", ac}, {"ids", id}}
	if ext != "" {
		detailParams = append(detailParams, [2]string{"extend", ext})
	}
	body, finalURL, err := c.request(ctx, site, endpoint, detailParams, nil)
	if err != nil {
		return nil, err
	}
	if d := parseDetailContent(body, site, finalURL); d != nil && (d.Item.Name != "" || len(d.Sources) > 0) {
		return d, nil
	}
	if site.Type == 4 {
		return nil, errors.New("没有找到该影片的详情")
	}
	// Fallback: some CMS only accept the singular "id" parameter.
	fallback := [][2]string{{"ac", "detail"}, {"id", id}}
	if ext != "" {
		fallback = append(fallback, [2]string{"extend", ext})
	}
	if b, u, e := c.request(ctx, site, endpoint, fallback, nil); e == nil {
		if d := parseDetailContent(b, site, u); d != nil && (d.Item.Name != "" || len(d.Sources) > 0) {
			return d, nil
		}
	}
	return nil, errors.New("没有找到该影片的详情")
}

// Play calls the HTTP play interface of a type 4 site and returns its play
// intent. The response may be a JSON object or a plain media address.
func (c *CMS) Play(ctx context.Context, site Site, flag, id string) (*PlaySpec, error) {
	if site.Type != 4 {
		return nil, errors.New("该站点不支持 HTTP 播放接口")
	}
	endpoint := site.CMSEndpoint()
	if endpoint == "" {
		return nil, errors.New("站源没有有效的 HTTP 地址")
	}
	params := [][2]string{{"play", id}, {"flag", flag}}
	if ext := extendParamOf(site); ext != "" {
		params = append(params, [2]string{"extend", ext})
	}
	body, _, err := c.request(ctx, site, endpoint, params, nil)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil, errors.New("站源未返回播放地址")
	}
	if strings.HasPrefix(text, "\"") {
		var s string
		if err := json.Unmarshal([]byte(text), &s); err == nil {
			text = strings.TrimSpace(s)
		}
	}
	var spec *PlaySpec
	if !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
		if strings.HasPrefix(text, "<") {
			return nil, errors.New("站源返回的内容不是播放地址")
		}
		spec = &PlaySpec{URL: text, Header: site.Header}
	} else {
		m, err := parseJSONObject(text)
		if err != nil {
			return nil, errors.New("站源播放响应格式无效")
		}
		if m["error"] != nil {
			if msg := strings.TrimSpace(asString(m["error"])); msg != "" && msg != "true" {
				if len([]rune(msg)) <= 200 {
					return nil, errors.New(msg)
				}
			}
			return nil, errors.New("站源播放接口返回错误")
		}
		spec, err = parsePlayerContent(text)
		if err != nil {
			return nil, err
		}
		if spec.Header == nil {
			spec.Header = site.Header
		}
	}
	if err := validatePlayURL(spec.URL); err != nil {
		return nil, err
	}
	return spec, nil
}

func validatePlayURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return errors.New("站源未返回有效媒体地址")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "rtmp", "rtsp":
		if u.Host == "" {
			return errors.New("站源未返回有效媒体地址")
		}
	case "file":
	default:
		return errors.New("站源未返回有效媒体地址")
	}
	return nil
}

// Search searches videos by keyword.
func (c *CMS) Search(ctx context.Context, site Site, wd string, page int) (*PageResult, error) {
	if page < 1 {
		page = 1
	}
	query := strings.TrimSpace(wd)
	if query == "" {
		return &PageResult{}, nil
	}
	endpoint := site.CMSEndpoint()
	if endpoint == "" {
		return nil, errors.New("站源没有有效的 HTTP 地址")
	}
	params := [][2]string{{"wd", query}, {"pg", strconv.Itoa(page)}}
	if site.Type == 4 {
		params = append(params, [2]string{"quick", "0"})
	}
	ext := extendParamOf(site)
	if ext != "" {
		params = append(params, [2]string{"extend", ext})
	}
	body, finalURL, err := c.request(ctx, site, endpoint, params, nil)
	if err != nil {
		return nil, err
	}
	pr := parsePageContent(body, site, finalURL)
	if len(pr.List) == 0 && site.Type != 4 {
		ac := "detail"
		if site.Type == 0 {
			ac = "videolist"
		}
		params2 := [][2]string{{"ac", ac}, {"wd", query}, {"pg", strconv.Itoa(page)}}
		if ext != "" {
			params2 = append(params2, [2]string{"extend", ext})
		}
		if b, u, e := c.request(ctx, site, endpoint, params2, nil); e == nil {
			pr = parsePageContent(b, site, u)
		}
	}
	if len(pr.List) == 0 && site.Type == 1 {
		params3 := [][2]string{{"ac", "videolist"}, {"wd", query}, {"pg", strconv.Itoa(page)}}
		if ext != "" {
			params3 = append(params3, [2]string{"extend", ext})
		}
		if b, u, e := c.request(ctx, site, endpoint, params3, nil); e == nil {
			pr = parsePageContent(b, site, u)
		}
	}
	if site.Type != 4 && len(pr.List) > 0 {
		pr = c.fillMissingPics(ctx, site, pr)
	}
	return pr, nil
}

// fillMissingPics asks the site's detail endpoint for posters of search hits
// that came back without one, mirroring TVBox SiteApi.fetchPic.
func (c *CMS) fillMissingPics(ctx context.Context, site Site, pr *PageResult) *PageResult {
	seen := map[string]bool{}
	var ids []string
	for _, item := range pr.List {
		id := strings.TrimSpace(item.ID)
		if strings.TrimSpace(item.Pic) != "" || id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		if len(ids) >= 20 {
			break
		}
	}
	if len(ids) == 0 {
		return pr
	}
	ac := "detail"
	if site.Type == 0 {
		ac = "videolist"
	}
	params := [][2]string{{"ac", ac}, {"ids", strings.Join(ids, ",")}}
	if ext := extendParamOf(site); ext != "" {
		params = append(params, [2]string{"extend", ext})
	}
	body, finalURL, err := c.request(ctx, site, site.CMSEndpoint(), params, nil)
	if err != nil {
		return pr
	}
	details := parsePageContent(body, site, finalURL)
	pics := map[string]string{}
	for _, item := range details.List {
		if item.ID != "" && strings.TrimSpace(item.Pic) != "" {
			pics[item.ID] = item.Pic
		}
	}
	if len(pics) == 0 {
		return pr
	}
	out := *pr
	out.List = append([]VodItem(nil), pr.List...)
	for i := range out.List {
		if strings.TrimSpace(out.List[i].Pic) == "" {
			if pic := pics[out.List[i].ID]; pic != "" {
				out.List[i].Pic = pic
			}
		}
	}
	return &out
}

func parsePageContent(body []byte, site Site, finalURL string) *PageResult {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return &PageResult{Page: 1, PageCount: 1}
	}
	if strings.HasPrefix(text, "<") {
		if pr, ok := parseXMLPage([]byte(text), site, finalURL); ok {
			return pr
		}
	}
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		mapObj, err := parseJSONObject(text)
		if err == nil {
			return pageFromMap(mapObj, site, finalURL)
		}
	}
	return &PageResult{Page: 1, PageCount: 1}
}

func listFromMap(m map[string]any) []any {
	for _, key := range []string{"list", "data", "items", "results"} {
		if arr, ok := m[key].([]any); ok {
			return arr
		}
	}
	if data, ok := m["data"].(map[string]any); ok {
		for _, key := range []string{"list", "data", "items", "results"} {
			if arr, ok := data[key].([]any); ok {
				return arr
			}
		}
	}
	return nil
}

func classesFromMap(m map[string]any) []any {
	for _, key := range []string{"class", "types", "classes", "categories"} {
		if arr, ok := m[key].([]any); ok {
			return arr
		}
	}
	return nil
}

func resolvePic(pic string, baseURL string) string {
	pic = strings.TrimSpace(pic)
	if pic == "" {
		return pic
	}
	head, suffix := posterurl.SplitSuffix(pic)
	if head == "" {
		return pic
	}
	if strings.HasPrefix(head, "http://") || strings.HasPrefix(head, "https://") || strings.HasPrefix(head, "data:") {
		return head + suffix
	}
	if u, err := url.Parse(baseURL); err == nil && u.Scheme != "" {
		ref, err := url.Parse(head)
		if err == nil {
			return u.ResolveReference(ref).String() + suffix
		}
	}
	return head + suffix
}

func pageFromMap(m map[string]any, site Site, finalURL string) *PageResult {
	pr := &PageResult{
		Page:      asInt(m["page"], 1),
		PageCount: asInt(m["pagecount"], 1),
		Limit:     asInt(m["limit"], 20),
		Total:     asInt(m["total"], 0),
		Filters:   parseFilters(m["filters"]),
	}
	for _, raw := range classesFromMap(m) {
		cm, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		cat := categoryFromMap(cm)
		if cat.ID != "" && cat.Name != "" {
			pr.Categories = append(pr.Categories, cat)
		}
	}
	for _, raw := range listFromMap(m) {
		vm, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		item := itemFromMap(vm)
		item.SiteKey = site.Key
		item.SiteName = site.Name
		item.Pic = resolvePic(item.Pic, finalURL)
		if item.ID != "" || item.Name != "" {
			pr.List = append(pr.List, item)
		}
	}
	if pr.Total == 0 {
		pr.Total = len(pr.List)
	}
	if pr.PageCount < 1 {
		pr.PageCount = 1
	}
	return pr
}

func parseDetailContent(body []byte, site Site, finalURL string) *VodDetail {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil
	}
	if strings.HasPrefix(text, "<") {
		if d, ok := parseXMLDetail([]byte(text), site, finalURL); ok {
			return d
		}
		return nil
	}
	m, err := parseJSONObject(text)
	if err != nil {
		return nil
	}
	// Unwrap string or nested data envelopes until a list is found.
	var cur any = m
	for depth := 0; depth < 4; depth++ {
		mm, ok := cur.(map[string]any)
		if !ok {
			break
		}
		if list := listFromMap(mm); len(list) > 0 {
			if first, ok := list[0].(map[string]any); ok {
				d := detailFromMap(first, site)
				d.Item.Pic = resolvePic(d.Item.Pic, finalURL)
				return d
			}
			break
		}
		next, hasData := mm["data"]
		if !hasData {
			break
		}
		switch t := next.(type) {
		case string:
			parsed, err := parseJSONObject(t)
			if err != nil {
				return nil
			}
			cur = parsed
		case map[string]any:
			cur = t
		default:
			return nil
		}
	}
	return nil
}

type xmlDoc struct {
	XMLName xml.Name
	List    xmlList `xml:"list"`
}

type xmlList struct {
	Page        string     `xml:"page,attr"`
	PageCount   string     `xml:"pagecount,attr"`
	PageSize    string     `xml:"pagesize,attr"`
	RecordCount string     `xml:"recordcount,attr"`
	Classes     []xmlClass `xml:"class>ty"`
	Videos      []xmlVideo `xml:"video"`
}

type xmlClass struct {
	ID   string `xml:"id,attr"`
	Name string `xml:",chardata"`
}

type xmlVideo struct {
	ID       string  `xml:"id"`
	Name     string  `xml:"name"`
	Type     string  `xml:"type"`
	Pic      string  `xml:"pic"`
	Lang     string  `xml:"lang"`
	Area     string  `xml:"area"`
	Year     string  `xml:"year"`
	State    string  `xml:"state"`
	Note     string  `xml:"note"`
	Actor    string  `xml:"actor"`
	Director string  `xml:"director"`
	Des      string  `xml:"des"`
	DL       []xmlDD `xml:"dl>dd"`
}

type xmlDD struct {
	Flag string `xml:"flag,attr"`
	Body string `xml:",chardata"`
}

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func parseXMLPage(body []byte, site Site, finalURL string) (*PageResult, bool) {
	var doc xmlDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, false
	}
	if doc.List.Page == "" && len(doc.List.Classes) == 0 && len(doc.List.Videos) == 0 && doc.XMLName.Local == "" {
		return nil, false
	}
	pr := &PageResult{
		Page:      atoiDefault(doc.List.Page, 1),
		PageCount: atoiDefault(doc.List.PageCount, 1),
		Limit:     atoiDefault(doc.List.PageSize, 20),
		Total:     atoiDefault(doc.List.RecordCount, 0),
	}
	for _, c := range doc.List.Classes {
		id := strings.TrimSpace(c.ID)
		name := strings.TrimSpace(c.Name)
		if id != "" && name != "" {
			pr.Categories = append(pr.Categories, Category{ID: id, Name: name})
		}
	}
	for _, v := range doc.List.Videos {
		remarks := strings.TrimSpace(v.Note)
		if remarks == "" {
			remarks = strings.TrimSpace(v.State)
		}
		item := VodItem{
			ID:       strings.TrimSpace(v.ID),
			Name:     strings.TrimSpace(v.Name),
			Pic:      resolvePic(v.Pic, finalURL),
			Remarks:  remarks,
			Year:     strings.TrimSpace(v.Year),
			Area:     strings.TrimSpace(v.Area),
			TypeName: strings.TrimSpace(v.Type),
			Lang:     strings.TrimSpace(v.Lang),
			Actor:    cleanCredits(v.Actor),
			Director: cleanCredits(v.Director),
			Content:  stripHTML(v.Des),
			SiteKey:  site.Key,
			SiteName: site.Name,
		}
		if item.ID != "" || item.Name != "" {
			pr.List = append(pr.List, item)
		}
	}
	if pr.Total == 0 {
		pr.Total = len(pr.List)
	}
	if pr.PageCount < 1 {
		pr.PageCount = 1
	}
	return pr, true
}

func parseXMLDetail(body []byte, site Site, finalURL string) (*VodDetail, bool) {
	var doc xmlDoc
	if err := xml.Unmarshal(body, &doc); err != nil || len(doc.List.Videos) == 0 {
		return nil, false
	}
	v := doc.List.Videos[0]
	remarks := strings.TrimSpace(v.Note)
	if remarks == "" {
		remarks = strings.TrimSpace(v.State)
	}
	item := VodItem{
		ID:       strings.TrimSpace(v.ID),
		Name:     strings.TrimSpace(v.Name),
		Pic:      resolvePic(v.Pic, finalURL),
		Remarks:  remarks,
		Year:     strings.TrimSpace(v.Year),
		Area:     strings.TrimSpace(v.Area),
		TypeName: strings.TrimSpace(v.Type),
		Lang:     strings.TrimSpace(v.Lang),
		Actor:    strings.TrimSpace(v.Actor),
		Director: strings.TrimSpace(v.Director),
		Content:  stripHTML(v.Des),
		SiteKey:  site.Key,
		SiteName: site.Name,
	}
	d := &VodDetail{Item: item, Content: item.Content}
	for i, dd := range v.DL {
		flag := strings.TrimSpace(dd.Flag)
		if flag == "" {
			flag = "线路" + strconv.Itoa(i+1)
		}
		eps := parseEpisodeBlock(strings.TrimSpace(dd.Body))
		if len(eps) == 0 {
			continue
		}
		d.Sources = append(d.Sources, PlaySource{Flag: flag, FlagName: flag, Episodes: eps})
	}
	return d, true
}
