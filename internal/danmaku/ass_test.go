package danmaku

import (
	"strings"
	"testing"
)

func TestBuildASSWritesEvents(t *testing.T) {
	tr := &Track{Items: []Item{
		{Time: 1.5, Text: "测试{弹幕}\\", Mode: Scroll, Color: 0xFF0000},
		{Time: 2, Text: "顶部", Mode: Top, Color: 0xFFFFFF},
		{Time: 3, Text: "底部\n换行", Mode: Bottom, Color: 0x00FF00},
	}}
	out := BuildASS(tr, 20, 0.75)
	for _, want := range []string{
		"PlayResX: 1920",
		"PlayResY: 1080",
		"Style: Danmaku,sans-serif,40.0",
		"Dialogue: 0,0:00:01.50,0:00:09.50,Danmaku,,0,0,0,,{\\an7\\move(1920,0,",
		"\\c&H0000FF&",
		"｛弹幕｝＼",
		"Dialogue: 0,0:00:02.00,0:00:06.00,Danmaku,,0,0,0,,{\\an8\\pos(960,0)",
		"Dialogue: 0,0:00:03.00,0:00:07.00,Danmaku,,0,0,0,,{\\an2\\pos(960,810)",
		"底部 换行",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("ASS missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "{弹幕}") || strings.Contains(out, "底部\n换行") {
		t.Fatalf("ASS text was not escaped:\n%s", out)
	}
}

func TestBuildASSAreaAndRate(t *testing.T) {
	out := BuildASS(&Track{Items: []Item{{Time: 1, Text: "底部", Mode: Bottom, Color: 0xFFFFFF}}}, 20, 0.25)
	if !strings.Contains(out, "{\\an2\\pos(960,270)") {
		t.Fatalf("display area 25%% did not move bottom comments to 270:\n%s", out)
	}
	items := make([]Item, 0, 20)
	for i := 0; i < 20; i++ {
		items = append(items, Item{Time: 2, Text: "同一秒弹幕", Mode: Scroll, Color: 0xFFFFFF})
	}
	out = BuildASS(&Track{Items: items}, 14, 1.0)
	if n := strings.Count(out, "Dialogue:"); n != 12 {
		t.Fatalf("events = %d, want 12 rate-limited scroll comments", n)
	}
}
