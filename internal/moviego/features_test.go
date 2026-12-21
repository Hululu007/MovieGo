package moviego

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNormalizeConfigURL(t *testing.T) {
	cases := map[string]string{
		"https://github.com/owner/repo/blob/main/tv.json":                       "https://raw.githubusercontent.com/owner/repo/main/tv.json",
		"https://github.com/owner/repo/raw/main/tv.json?t=1":                    "https://raw.githubusercontent.com/owner/repo/main/tv.json?t=1",
		"https://gitee.com/owner/repo/blob/master/tv.json":                      "https://gitee.com/owner/repo/raw/master/tv.json",
		"https://gitlab.com/owner/repo/-/blob/main/tv.json":                     "https://gitlab.com/owner/repo/-/raw/main/tv.json",
		"https://proxy.example/https://github.com/owner/repo/blob/main/tv.json": "https://proxy.example/https://raw.githubusercontent.com/owner/repo/main/tv.json",
		"https://例子.测试/tv.json":                                                 "https://xn--fsqu00a.xn--0zwm56d/tv.json",
		"https://example.com/tv.json":                                           "https://example.com/tv.json",
	}
	for in, want := range cases {
		if got := NormalizeConfigURL(in); got != want {
			t.Errorf("NormalizeConfigURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLenientConfigCommentsAndBareValues(t *testing.T) {
	raw := `
# configuration comment
{
  sites: [
    // comment after comma
    { key: demo, name: 'TVBox 演示', type: 1, api: https://example.com/api.php/provide/vod/, searchable: 1 },
  ],
  lives: [
    { name: 直播, group: 央卫, channels: [ { name: CCTV1, urls: [ https://example.com/a.m3u8, https://example.com/b.m3u8 ] } ] },
  ],
}`
	parsed, err := ParseSource([]byte(raw), "https://example.com/config/tv.json")
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	cfg := parsed.Config
	if len(cfg.Sites) != 1 || cfg.Sites[0].Name != "TVBox 演示" || !cfg.Sites[0].IsCMS() {
		t.Fatalf("site = %+v", cfg.Sites)
	}
	if len(cfg.Lives) != 2 {
		t.Fatalf("lives = %+v", cfg.Lives)
	}
	if cfg.Lives[0].Group != "央卫" || cfg.Lives[0].URL != "https://example.com/a.m3u8" || cfg.Lives[0].Name != "CCTV1" {
		t.Fatalf("live[0] = %+v", cfg.Lives[0])
	}
}

func TestParseURLKeepsJSONPrefix(t *testing.T) {
	raw := `{"parses":[{"name":"a","type":1,"url":"json:parse.php?url="}]}`
	parsed, err := ParseSource([]byte(raw), "https://example.com/config/tv.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Config.Parses[0].URL; got != "json:https://example.com/config/parse.php?url=" {
		t.Fatalf("parse URL = %q", got)
	}
}

func TestCMSEndpointFromExt(t *testing.T) {
	site := Site{Key: "s", Name: "S", Type: 1, API: "csp_App", Ext: `{"url":"https://api.example.com/provide/vod/"}`}
	if site.CMSEndpoint() != "https://api.example.com/provide/vod/" {
		t.Fatalf("endpoint = %q", site.CMSEndpoint())
	}
	crawler := Site{Key: "s2", Name: "S2", Type: 1, API: "local", Ext: "https://ext.example.com/api.php/provide/vod/"}
	if !crawler.IsCMS() || crawler.CMSEndpoint() != "https://ext.example.com/api.php/provide/vod/" {
		t.Fatalf("ext endpoint = %q, isCMS = %v", crawler.CMSEndpoint(), crawler.IsCMS())
	}
	type4 := Site{Key: "t4", Name: "T4", Type: 4, API: "https://t4.example.com/api", Ext: "token"}
	if !type4.IsCMS() || !type4.Supported() || type4.Kind() != "HTTP" {
		t.Fatalf("type4 unsupported: %+v", type4)
	}
}

func TestType4CMSFlow(t *testing.T) {
	var paths []string
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.Query())
		switch r.URL.Query().Get("play") {
		case "ep1":
			_, _ = io.WriteString(w, `{"url":"https://cdn.example.com/live.m3u8","parse":1,"header":{"Referer":"https://ref.example/"}}`)
		case "ep2":
			_, _ = io.WriteString(w, `{"error":"线路维护中"}`)
		default:
			_, _ = io.WriteString(w, `{"code":1,"list":[{"vod_id":"1","vod_name":"测试影片","vod_pic":"https://img.example.com/p.jpg"}],"filters":{"1":[{"key":"area","name":"地区","value":[{"n":"大陆","v":"大陆"}]}]}}`)
		}
	}))
	defer srv.Close()

	cms := NewCMS()
	site := Site{Key: "t4", Name: "T4", Type: 4, API: srv.URL + "/api", Ext: "cfg"}
	ctx := context.Background()

	if _, err := cms.Home(ctx, site); err != nil {
		t.Fatalf("Home: %v", err)
	}
	if got := queries[len(queries)-1]; got.Get("filter") != "1" || got.Get("extend") != "cfg" {
		t.Fatalf("home params = %v", got)
	}

	pr, err := cms.Category(ctx, site, "1", 1, nil)
	if err != nil {
		t.Fatalf("Category: %v", err)
	}
	if len(pr.List) != 1 {
		t.Fatalf("category list = %d", len(pr.List))
	}
	q := queries[len(queries)-1]
	if q.Get("ac") != "detail" || q.Get("t") != "1" || q.Get("ext") != base64.StdEncoding.EncodeToString([]byte("{}")) {
		t.Fatalf("category params = %v", q)
	}

	if _, err := cms.Category(ctx, site, "1", 1, map[string]string{"area": "大陆"}); err != nil {
		t.Fatalf("Category filtered: %v", err)
	}
	q = queries[len(queries)-1]
	wantExt := base64.StdEncoding.EncodeToString([]byte(`{"area":"大陆"}`))
	if q.Get("ext") != wantExt {
		t.Fatalf("filtered ext = %q, want %q", q.Get("ext"), wantExt)
	}

	if _, err := cms.Search(ctx, site, "测试", 1); err != nil {
		t.Fatalf("Search: %v", err)
	}
	q = queries[len(queries)-1]
	if q.Get("wd") != "测试" || q.Get("quick") != "0" {
		t.Fatalf("search params = %v", q)
	}

	svc := NewService(nil)
	spec, err := svc.Play(ctx, site, "line1", "ep1")
	if err != nil {
		t.Fatalf("Play: %v", err)
	}
	if spec.URL != "https://cdn.example.com/live.m3u8" || spec.Parse != 1 || spec.Header["Referer"] != "https://ref.example/" {
		t.Fatalf("spec = %+v", spec)
	}
	resolved, err := svc.ResolvePlay(ctx, site, spec, "line1")
	if err != nil || resolved.URL != spec.URL || resolved.Header["Referer"] != "https://ref.example/" {
		t.Fatalf("ResolvePlay = %+v, %v", resolved, err)
	}
	if _, err := svc.Play(ctx, site, "line1", "ep2"); err == nil || !strings.Contains(err.Error(), "线路维护中") {
		t.Fatalf("play error = %v", err)
	}
}

func TestSearchRanking(t *testing.T) {
	items := []VodItem{
		{ID: "1", Name: "流浪地球2"},
		{ID: "2", Name: "流浪地球"},
		{ID: "3", Name: "流浪地球（2023）"},
		{ID: "4", Name: "流浪地球·特别篇"},
	}
	got := RankSearchItems(items, "流浪地球")
	want := []string{"流浪地球", "流浪地球（2023）", "流浪地球2", "流浪地球·特别篇"}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("rank[%d] = %q, want %q (all: %+v)", i, got[i].Name, name, got)
		}
	}
	if SearchRank("【4K】测试影片", "测试影片") != 1 {
		t.Fatalf("decorated label rank = %d", SearchRank("【4K】测试影片", "测试影片"))
	}
	if SearchRank("ＴＥＳＴ", "test") != 0 {
		t.Fatalf("full-width folding failed")
	}
}

func TestParseLivePlaylists(t *testing.T) {
	m3u := "#EXTM3U\n" +
		"#EXTINF:-1 tvg-logo=\"https://logo.example/1.png\" group-title=\"央视\" http-user-agent=\"AptvPlayer-UA\" http-referrer=\"https://ref.example/\",CCTV-1\n" +
		"#EXTVLCOPT:http-user-agent=LiveUA/1.0\n" +
		"#EXTVLCOPT:http-referrer=https://ref.example/\n" +
		"https://stream.example/cctv1.m3u8\n" +
		"#EXTINF:-1 group-title=\"卫视\" http-user-agent=\"ExtUA/2.0\",浙江卫视\n" +
		"https://stream.example/zj.m3u8\n"
	channels := ParseLivePlaylist(m3u, "https://list.example/live.m3u", LiveSource{})
	if len(channels) != 2 {
		t.Fatalf("m3u channels = %+v", channels)
	}
	if channels[0].Name != "CCTV-1" || channels[0].Group != "央视" || channels[0].Logo == "" ||
		channels[0].Header["User-Agent"] != "LiveUA/1.0" || channels[0].Header["Referer"] != "https://ref.example/" {
		t.Fatalf("m3u channel[0] = %+v", channels[0])
	}
	if channels[1].Group != "卫视" || channels[1].URL != "https://stream.example/zj.m3u8" ||
		channels[1].Header["User-Agent"] != "ExtUA/2.0" {
		t.Fatalf("m3u channel[1] = %+v", channels[1])
	}

	txt := "央卫,#genre#\nCCTV-1,https://a.example/1.m3u8#https://b.example/1.m3u8\nCCTV-2,https://a.example/2.m3u8\n地方,#genre#\n湖南卫视,https://a.example/hn.m3u8\n"
	channels = ParseLivePlaylist(txt, "https://list.example/live.txt", LiveSource{})
	if len(channels) != 4 {
		t.Fatalf("txt channels = %+v", channels)
	}
	if channels[0].Group != "央卫" || channels[1].Group != "央卫" || channels[2].Group != "央卫" || channels[3].Group != "地方" || channels[3].Name != "湖南卫视" {
		t.Fatalf("txt groups = %+v", channels)
	}
	if channels[0].Name != "CCTV-1" || channels[1].Name != "CCTV-1" || channels[0].URL != "https://a.example/1.m3u8" || channels[1].URL != "https://b.example/1.m3u8" {
		t.Fatalf("txt multi urls = %+v", channels[:2])
	}

	js := `{"lives":[{"name":"网络源","channels":[{"name":"CCTV-1","urls":["https://a.example/1.m3u8"]},{"name":"CCTV-2","group":"卫视","url":"https://a.example/2.m3u8"}]}]}`
	channels = ParseLivePlaylist(js, "https://list.example/live.json", LiveSource{Group: "默认"})
	if len(channels) != 2 || channels[1].Group != "卫视" || channels[0].Group != "默认" {
		t.Fatalf("json channels = %+v", channels)
	}

	hls := "#EXTM3U\n#EXT-X-TARGETDURATION:10\n#EXTINF:10,\nseg1.ts\n"
	if got := ParseLivePlaylist(hls, "", LiveSource{}); len(got) != 0 {
		t.Fatalf("hls playlist should not be parsed as channels: %+v", got)
	}
}

func TestSearchGroupKey(t *testing.T) {
	q := "云初令"
	want := SearchGroupKey("云初令", q)
	for _, name := range []string{
		"云初令", "【HD】云初令", "云初令[2026][更09集]", "云初令(2026)4K高码率",
		"云初令 更新至05集", "云初令 第01集", "云初令 全24集",
	} {
		if got := SearchGroupKey(name, q); got != want {
			t.Fatalf("SearchGroupKey(%q) = %q, want %q", name, got, want)
		}
	}
	if got := SearchGroupKey("云初令2", q); got == want {
		t.Fatalf("sequel %q merged into %q", got, want)
	}
	for _, junk := range []string{"云初令的搜索有37条", "云初令 搜索结果", "相关搜索：云初令"} {
		if !IsSearchJunkResult(junk) || SearchGroupKey(junk, q) != "" {
			t.Fatalf("junk result not filtered: %q", junk)
		}
	}
}

func TestIsSearchJunkVod(t *testing.T) {
	junk := []VodItem{
		{Name: "云初令观感总结：优缺点并存", Remarks: "6:23"},
		{Name: "云初令最新一集 云初得到谢家掌家权", Remarks: "3:5"},
		{Name: "云初令最新剧情，云初得知楚翊曾向父亲求娶过她", Remarks: "3:30"},
		{Name: "虞书欣云初令", Remarks: "3:39"},
		{Name: "影视剧《云初令》OST", Remarks: "19:9"},
		{Name: "电视剧《云初令》24集大结局 4K"},
		{Name: "2026电视剧《云初令》4K高清 持续更"},
		{Name: "云初令 全集", Remarks: "3:52"},
		{Name: "云初令 预告片"},
		{Name: "云初令 解说"},
		{Name: "云初令 MV"},
	}
	for _, v := range junk {
		if !IsSearchJunkVod(v) {
			t.Fatalf("non-series result not filtered: %+v", v)
		}
	}
	keep := []VodItem{
		{Name: "云初令", Remarks: "更新至24集"},
		{Name: "云初令 全24集"},
		{Name: "云初令(2026)4K高码率"},
		{Name: "云初令 24完结2026][4K+1080]", Remarks: "2026-12-14 09:47:52"},
		{Name: "Y 云初令 (2026)", Remarks: "2026-12-12 13:50:11"},
		{Name: "云初令2", Remarks: "HD"},
	}
	for _, v := range keep {
		if IsSearchJunkVod(v) {
			t.Fatalf("series result wrongly filtered: %+v", v)
		}
	}
}
