package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/tmdb"
)

func renderDetailWithSynopsis(t *testing.T, content string) (*App, *ui.Tester) {
	t.Helper()
	a := demoApp(t)
	a.route.Set(routeDetail)
	d := demoDetail()
	d.Detail.Content = content
	d.Detail.Item.Content = content
	d.Vod.Content = content
	d.Vod = d.Detail.Item
	a.detail.Set(d)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

func TestDetailSynopsisHidesExpandWhenItFits(t *testing.T) {
	_, tt := renderDetailWithSynopsis(t, "一支深空探测队在星海彼岸发现失落的文明遗迹。")
	if !tt.HasText("一支深空探测队在星海彼岸发现失落的文明遗迹。") {
		t.Fatalf("synopsis not rendered: %v", tt.Texts())
	}
	if tt.HasText("展开") {
		t.Fatalf("expand button shown for a synopsis that fits: %v", tt.Texts())
	}
}

func TestDetailSynopsisShowsExpandWhenTruncated(t *testing.T) {
	long := strings.Repeat("一支深空探测队在星海彼岸发现失落的文明遗迹，随着调查深入，成员们逐渐意识到这趟旅程从一开始就写好了结局。", 6)
	_, tt := renderDetailWithSynopsis(t, long)
	if !tt.HasText("展开") {
		t.Fatalf("expand button missing for a long synopsis: %v", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("收起") {
		t.Fatalf("collapse button missing after expanding: %v", tt.Texts())
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	if !tt.HasText("展开") {
		t.Fatalf("expand button missing after collapsing: %v", tt.Texts())
	}
}

func TestDetailHeroShowsTMDBRatingWhenSourceHasNone(t *testing.T) {
	a := demoApp(t)
	a.route.Set(routeDetail)
	d := demoDetail()
	d.Detail.Item.Score = ""
	d.Vod = d.Detail.Item
	d.TMDB = &tmdb.Detail{Rating: 7.7}
	a.detail.Set(d)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("评分") || !tt.HasText("7.7") {
		t.Fatalf("hero rating missing: %v", tt.Texts())
	}
}

func TestPosterLogoAlignsLeft(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 200; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	out := ui.Render(func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(255, 255, 255, 255)))).Children(func() {
			posterLogo(dataURL, 500).Style(s.Of(s.Width(360), s.Height(76)))
		})
	}, 360, 76, 1)
	r, g, b, _ := out.At(4, 38).RGBA()
	if !(r > 128 && g < 64 && b < 64) {
		t.Fatalf("left edge = (%d,%d,%d), want red logo at left edge", r>>8, g>>8, b>>8)
	}
	r, g, b, _ = out.At(250, 38).RGBA()
	if !(r > 200 && g > 200 && b > 200) {
		t.Fatalf("unused width = (%d,%d,%d), want transparent", r>>8, g>>8, b>>8)
	}
}

func TestPosterContainShowsWholeLogo(t *testing.T) {
	// Four color bands, 400x20: red, green, blue, yellow.
	img := image.NewRGBA(image.Rect(0, 0, 400, 20))
	bands := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}}
	for y := 0; y < 20; y++ {
		for x := 0; x < 400; x++ {
			img.SetRGBA(x, y, bands[x/100])
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())

	// Wide logos use ui.ScaleDown: the whole 4:1 image fits in 360x76,
	// leaving red at the left edge and yellow at the right edge. With Cover
	// (what ui.Contain falls back to in netimage) only the middle shows.
	out := ui.Render(func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(255, 255, 255, 255)))).Children(func() {
			posterImage(dataURL, netimage.Options{MaxSide: 500, Placeholder: s.Transparent, Fit: ui.ScaleDown}).
				Style(s.Of(s.Width(360), s.Height(76)))
		})
	}, 360, 76, 1)
	r, g, b, _ := out.At(4, 38).RGBA()
	if !(r > g && r > b) {
		t.Fatalf("left edge = (%d,%d,%d), want red (whole logo visible)", r>>8, g>>8, b>>8)
	}
	r, g, b, _ = out.At(355, 38).RGBA()
	if !(r > 128 && g > 128 && b < 64) {
		t.Fatalf("right edge = (%d,%d,%d), want yellow (whole logo visible)", r>>8, g>>8, b>>8)
	}
}
