package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

func TestWithBrowserHeaderFallbacks(t *testing.T) {
	headers := withBrowserHeaderFallbacks(nil, "https://media.example.com/video.m3u8")
	if headers["User-Agent"] != playbackUserAgent || headers["Referer"] != "https://media.example.com/" {
		t.Fatalf("headers = %+v", headers)
	}
	// Existing headers are never overwritten.
	custom := withBrowserHeaderFallbacks(map[string]string{"user-agent": "Custom", "referer": "https://ref/"}, "https://media.example.com/v.m3u8")
	if custom["user-agent"] != "Custom" || len(custom) != 2 {
		t.Fatalf("custom = %+v", custom)
	}
	// Local netdisk proxies stay untouched.
	local := withBrowserHeaderFallbacks(nil, "http://127.0.0.1:9978/proxy?url=x")
	if len(local) != 0 {
		t.Fatalf("local = %+v", local)
	}
}

func TestHandleSpiderUIEvents(t *testing.T) {
	a := demoApp(t)
	a.handleSpiderUIEvents(&moviego.UIPollResult{Events: []moviego.UIEvent{{
		Type:   "show",
		Dialog: &moviego.UIDialog{ID: 1, Title: "扫码登录", Content: &moviego.UINode{ID: 2, Kind: "input", Text: "v"}},
	}}})
	if a.spiderDialog.Peek() == nil || a.spiderDialog.Peek().ID != 1 {
		t.Fatalf("dialog = %+v", a.spiderDialog.Peek())
	}
	a.handleSpiderUIEvents(&moviego.UIPollResult{Events: []moviego.UIEvent{{Type: "dismiss", ID: 1}}})
	if a.spiderDialog.Peek() != nil {
		t.Fatalf("dialog after dismiss = %+v", a.spiderDialog.Peek())
	}
	a.handleSpiderUIEvents(&moviego.UIPollResult{Events: []moviego.UIEvent{{
		Type:    "reset",
		Dialogs: []moviego.UIDialog{{ID: 5, Title: "A"}, {ID: 6, Title: "B"}},
	}}})
	if a.spiderDialog.Peek() == nil || a.spiderDialog.Peek().ID != 6 {
		t.Fatalf("top dialog after reset = %+v", a.spiderDialog.Peek())
	}
	a.clearSpiderDialogs()
	if a.spiderDialog.Peek() != nil {
		t.Fatalf("dialog after clear = %+v", a.spiderDialog.Peek())
	}
}

func TestSpiderDialogRenders(t *testing.T) {
	a := demoApp(t)
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	a.handleSpiderUIEvents(&moviego.UIPollResult{Events: []moviego.UIEvent{{
		Type: "show",
		Dialog: &moviego.UIDialog{
			ID: 1, Title: "网盘登录", Message: "请使用夸克APP扫码登录", Cancelable: true,
			Content: &moviego.UINode{ID: 10, Kind: "group", Axis: "v", Enabled: true, Children: []moviego.UINode{
				{ID: 11, Kind: "image", Enabled: true, PNG: pngBuf.Bytes(), Width: 180, Height: 180},
				{ID: 12, Kind: "input", Enabled: true, Hint: "输入 Cookie"},
			}},
			Buttons: []moviego.UIButton{{Which: -2, Text: "取消", Enabled: true}, {Which: -1, Text: "确定", Enabled: true}},
		},
	}}})
	tt := ui.NewTester(func() { a.View() }, 1280, 860)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("网盘登录") || !tt.HasText("请使用夸克APP扫码登录") || !tt.HasText("取消") || !tt.HasText("确定") {
		t.Fatalf("dialog content missing: %v", tt.Texts())
	}
}

func TestPlaybackRequestHeaders(t *testing.T) {
	if got := playbackRequestHeaders(nil, "http://tvcdn.example.com/live/playlist.m3u8", true); len(got) != 0 {
		t.Fatalf("live headers gained fallbacks: %v", got)
	}
	live := playbackRequestHeaders(map[string]string{"User-Agent": "CustomUA"}, "http://tvcdn.example.com/live.m3u8", true)
	if live["User-Agent"] != "CustomUA" || live["Referer"] != "" {
		t.Fatalf("live headers changed: %v", live)
	}
	vod := playbackRequestHeaders(nil, "https://media.example.com/video.m3u8", false)
	if vod["User-Agent"] == "" || vod["Referer"] == "" {
		t.Fatalf("vod fallbacks missing: %v", vod)
	}
}
