package app

import (
	"strings"
	"testing"

	mpv "github.com/arixbit/mygo-player"
)

func TestAudioTrackLabelsDescribeAndDistinguishTracks(t *testing.T) {
	tracks := []mpv.Track{
		{ID: 1, Type: mpv.TrackAudio, Lang: "chi", Codec: "aac", Channels: 2, SampleRate: 48000, Default: true},
		{ID: 2, Type: mpv.TrackAudio, Lang: "chi", Codec: "aac", Channels: 6, SampleRate: 48000},
		{ID: 3, Type: mpv.TrackAudio, Codec: "aac", Channels: 2, SampleRate: 48000},
		{ID: 4, Type: mpv.TrackAudio, Title: "评论音轨", Lang: "eng", Codec: "eac3", Channels: 2},
	}
	labels := audioTrackLabels(tracks)
	if labels[0] != "中文 · AAC · 2.0" {
		t.Fatalf("track 1 label = %q", labels[0])
	}
	if labels[1] != "中文 · AAC · 5.1" {
		t.Fatalf("track 2 label = %q", labels[1])
	}
	if labels[2] != "音轨 3 · AAC · 2.0" {
		t.Fatalf("unnamed track label = %q", labels[2])
	}
	if !strings.Contains(labels[3], "评论音轨") || !strings.Contains(labels[3], "英语") || !strings.Contains(labels[3], "EAC3") {
		t.Fatalf("titled track label = %q", labels[3])
	}
	seen := map[string]bool{}
	for _, label := range labels {
		if seen[label] {
			t.Fatalf("duplicate audio label %q in %v", label, labels)
		}
		seen[label] = true
	}
}

func TestAudioTrackLabelsBreakIdenticalMetadata(t *testing.T) {
	tracks := []mpv.Track{
		{ID: 1, Type: mpv.TrackAudio, Lang: "chi", Codec: "aac", Channels: 2, SampleRate: 48000},
		{ID: 2, Type: mpv.TrackAudio, Lang: "chi", Codec: "aac", Channels: 2, SampleRate: 48000},
	}
	labels := audioTrackLabels(tracks)
	if labels[0] == labels[1] {
		t.Fatalf("identical metadata produced identical labels: %v", labels)
	}
	if !strings.Contains(labels[0], "48kHz") || !strings.HasSuffix(labels[0], "#1") || !strings.HasSuffix(labels[1], "#2") {
		t.Fatalf("labels = %v, want sample rate and track number suffixes", labels)
	}
}

func TestSubTrackLabelsDescribeAndDistinguishTracks(t *testing.T) {
	subs := []mpv.Track{
		{ID: 1, Type: mpv.TrackSub, Lang: "chi", Codec: "ass", Default: true},
		{ID: 2, Type: mpv.TrackSub, Lang: "chi", Codec: "ass", Forced: true},
		{ID: 3, Type: mpv.TrackSub, Lang: "eng", Codec: "srt", Forced: true},
		{ID: 4, Type: mpv.TrackSub, Lang: "jpn", Codec: "ass"},
		{ID: 5, Type: mpv.TrackSub, Lang: "jpn", Codec: "ass"},
	}
	labels := subTrackLabels(subs)
	if labels[0] != "中文 · ASS" || labels[1] != "中文 · ASS · 强制" || labels[2] != "英语 · SRT · 强制" {
		t.Fatalf("sub labels = %v", labels)
	}
	if labels[3] != "日语 · ASS · #4" || labels[4] != "日语 · ASS · #5" {
		t.Fatalf("duplicate sub labels = %v", labels[3:])
	}
}

func TestPlayerChromeShownOnlyAutoHidesInFullscreen(t *testing.T) {
	a := demoApp(t)
	a.playerOpen.Set(true)
	if !a.playerChromeShown() {
		t.Fatal("player chrome should show outside fullscreen")
	}
	a.fullscreen.Set(true)
	a.chromeVisible.Set(false)
	if a.playerChromeShown() {
		t.Fatal("player chrome should stay hidden in fullscreen when chromeVisible is false")
	}
	a.chromeVisible.Set(true)
	if !a.playerChromeShown() {
		t.Fatal("player chrome should show in fullscreen when chromeVisible is true")
	}
	a.pipMode.Set(true)
	a.chromeVisible.Set(false)
	if !a.playerChromeShown() {
		t.Fatal("player chrome should show in picture-in-picture")
	}
}

func TestTrackLanguageName(t *testing.T) {
	cases := map[string]string{
		"chi": "中文", "zho": "中文", "zh-CN": "中文", "yue": "粤语", "cmn": "国语",
		"eng": "英语", "jpn": "日语", "und": "", "": "", "xyz": "XYZ",
	}
	for code, want := range cases {
		if got := trackLanguageName(code); got != want {
			t.Errorf("trackLanguageName(%q) = %q, want %q", code, got, want)
		}
	}
}
