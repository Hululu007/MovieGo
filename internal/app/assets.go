package app

import (
	"embed"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/logo.png assets/tray.png assets/loading/*.gif
var appAssets embed.FS

// TrayIconPNG returns the app icon used by the system tray.
func TrayIconPNG() []byte {
	data, _ := appAssets.ReadFile("assets/tray.png")
	return data
}

// The three loading cats, each used where a different wait happens:
// the detail page, the search page and the home feed.
const (
	catHomeGIF   = "assets/loading/cat-home.gif"
	catSearchGIF = "assets/loading/cat-search.gif"
	catDetailGIF = "assets/loading/cat-detail.gif"
)

var brandLogo struct {
	once sync.Once
	img  ui.ImageSource
}

// brandLogoImage returns the app icon for the navigation bar.
func brandLogoImage() ui.ImageSource {
	brandLogo.once.Do(func() {
		data, err := appAssets.ReadFile("assets/logo.png")
		if err != nil {
			return
		}
		if bmp, err := ui.DecodeBitmapScaled(data, 128); err == nil {
			brandLogo.img = bmp
		}
	})
	return brandLogo.img
}

var catPlayers struct {
	mu sync.Mutex
	m  map[string]*ui.VideoPlayer
}

// catPlayer returns the looping player of one cat animation, made once.
func catPlayer(name string) *ui.VideoPlayer {
	catPlayers.mu.Lock()
	defer catPlayers.mu.Unlock()
	if p := catPlayers.m[name]; p != nil {
		return p
	}
	data, err := appAssets.ReadFile(name)
	if err != nil {
		return nil
	}
	dec, err := ui.NewGIFDecoder(data)
	if err != nil {
		return nil
	}
	p, err := ui.NewVideoPlayer(dec)
	if err != nil {
		return nil
	}
	p.SetLoop(true)
	if catPlayers.m == nil {
		catPlayers.m = map[string]*ui.VideoPlayer{}
	}
	catPlayers.m[name] = p
	return p
}

// catLoader shows one of the looping cat animations at size DIPs square, or
// a spinner when it cannot be shown.
func catLoader(name string, size float32) {
	if p := catPlayer(name); p != nil {
		ui.Video(p).Fit(ui.Contain).Style(s.Of(s.Width(size), s.Height(size)))
		return
	}
	ui.Spinner().Style(s.Of(s.Width(26), s.Height(26), s.TextColor(colInk)))
}

// catLoadingBlock is a page's loading state: a cat animation over its label
// inside the same soft card the empty and error states use.
func catLoadingBlock(name, label string) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Padding(26, 38, 28, 38), s.Gap(10), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: colShadow}),
			ui.Animate(softMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			catLoader(name, 104)
			ui.Text(label).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colMuted)))
		})
	})
}
