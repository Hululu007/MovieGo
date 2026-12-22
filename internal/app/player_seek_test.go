package app

import (
	"testing"

	mpv "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSeekBufferingIndicatorSettles(t *testing.T) {
	a := demoApp(t)
	a.beginSeek(120)
	if !a.seekBusy.Peek() {
		t.Fatal("beginSeek did not mark seek busy")
	}
	a.settleSeek(playerStatus{State: mpv.StatePlaying, Position: 30})
	if !a.seekBusy.Peek() {
		t.Fatal("seek cleared before reaching target")
	}
	a.settleSeek(playerStatus{State: mpv.StateBuffering, Buffering: true, Position: 120})
	if !a.seekBusy.Peek() {
		t.Fatal("seek cleared while video was still buffering")
	}
	a.settleSeek(playerStatus{State: mpv.StatePlaying, Position: 120.4})
	if a.seekBusy.Peek() {
		t.Fatal("seek stayed busy after reaching target")
	}
	a.beginSeek(90)
	a.settleSeek(playerStatus{State: mpv.StatePaused, Position: 90.2})
	if a.seekBusy.Peek() {
		t.Fatal("paused seek did not settle at target")
	}
	a.beginSeek(50)
	a.settleSeek(playerStatus{State: mpv.StatePlaying, Position: 10, ErrMsg: "boom"})
	if a.seekBusy.Peek() {
		t.Fatal("seek stayed busy after a player error")
	}
}

func TestSeekShowsBufferingOverlay(t *testing.T) {
	a := demoApp(t)
	// The overlay only checks that a player is attached; it never calls it.
	a.player.Set(&mpv.Player{})
	a.seekBusy.Set(true)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			a.bufferingOverlay()
		})
	}, 640, 360)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("缓冲中…") {
		t.Fatalf("seek buffering overlay not shown: %v", tt.Texts())
	}
	a.seekBusy.Set(false)
	tt.Frame()
	if tt.HasText("缓冲中…") {
		t.Fatalf("buffering overlay stayed after seek settled: %v", tt.Texts())
	}
}
