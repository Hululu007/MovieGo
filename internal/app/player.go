package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	mpv "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The player opens as a small rounded card at the point it was clicked
// and grows to fill the window, and shrinks back there when it closes.
const (
	playerEnterScale  = 0.22
	playerEnterRadius = 28
	playerExitScale   = 0.16
	playerExitRadius  = 30
)

var playerMotion = &ui.Transition{
	Animation: ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.EaseOut},
	Colors:    true,
	Opacity:   true,
	Radius:    true,
	Pose:      true,
	// Closing shrinks the player back toward where it was opened, slowly
	// enough to read: a gentle start that gathers speed, like a sheet
	// folding back into the corner it came from.
	ExitDuration: 300 * time.Millisecond,
	ExitEase:     ui.CubicBezier(0.4, 0, 0.2, 1),
}

// capturePlayerOrigin remembers where in the window the player was opened
// from, as fractions of the window, so it can grow out of that point.
func (a *App) capturePlayerOrigin() {
	a.playerOriginX, a.playerOriginY = 0.5, 0.5
	if !a.pointerSeen || a.win == nil {
		return
	}
	b := a.win.Bounds()
	w, h := float32(b.Width), float32(b.Height)
	if w <= 0 || h <= 0 {
		return
	}
	a.playerOriginX = clampOrigin(a.pointerX / w)
	a.playerOriginY = clampOrigin(a.pointerY / h)
}

func clampOrigin(v float32) float32 {
	if v < 0.04 {
		return 0.04
	}
	if v > 0.96 {
		return 0.96
	}
	return v
}

func (a *App) playerView() {
	ui.OnCleanup(func() {
		a.saveProgress()
		if p := a.player.Peek(); p != nil {
			_ = p.Close()
		}
		a.player.Set(nil)
		a.pStatus.Set(playerStatus{})
		a.playerDur.Set(0)
		a.speedBaseBytes, a.speedBaseAt = 0, time.Time{}
		a.clearSeekBusy()
		a.resetPlayerTracks()
		if a.pipMode.Peek() {
			a.exitPip()
		}
		if a.fullscreen.Peek() {
			a.setFullscreen(false)
		}
		a.introOpen.Set(false)
		a.introEnd.Set(0)
		a.aspectOpen.Set(false)
		a.aspect.Set("auto")
		a.clearDanmakuManual()
		a.chromeHideTok++
		a.chromeVisible.Set(true)
		a.persistPlaybackPrefs()
		a.refreshLibrary()
		a.refreshDetailHistory()
		a.detailPlayEp.Set(-1)
	})
	a.startSaveTicker()
	a.startStatsTicker()
	ui.Box().Style(s.Of(
		fillBoth, s.Position(s.Absolute), s.Top(0), s.Left(0), s.ZIndex(10),
		s.Background(inkBlack), s.Overflow(s.Clip),
		s.Origin(a.playerOriginX, a.playerOriginY),
		ui.Animate(playerMotion),
		s.Enter(s.Opacity(0), s.Scale(playerEnterScale), s.Radius(playerEnterRadius)),
		s.Exit(s.Opacity(0), s.Scale(playerExitScale), s.Radius(playerExitRadius)),
	)).OnPointerMove(func(x, y float32) { a.onPlayerPointerMove() }).Children(func() {
		ui.Show(func() bool { return a.player.Get() != nil }, func() {
			if p := a.player.Peek(); p != nil {
				a.playerStage(p)
			}
		})
		ui.Box().Style(s.Of(
			fillBoth, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Cursor(s.CursorPointer),
		)).OnClick(a.togglePlay)
		ui.Show(func() bool {
			if a.pipMode.Get() || !a.danmakuOn.Get() || a.player.Get() == nil || a.playerErr.Get() != "" || a.playerLoading.Get() {
				return false
			}
			tr := a.danmakuTrack.Get()
			return tr != nil && len(tr.Items) > 0
		}, a.danmakuLayer)
		ui.Show(func() bool { return a.pipMode.Get() }, a.pipChrome, a.playerChrome)
	})
}

// pipChrome keeps only the window controls while playing in picture-in-picture.
func (a *App) pipChrome() {
	ui.Column().Style(s.Of(
		fillBoth, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Justify(s.Start),
	)).Children(func() {
		ui.Row().DragWindow().Style(s.Of(
			s.Width(s.Fill), s.Padding(6, 8), s.Gap(4), s.Align(s.Center), s.Justify(s.End),
			ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.55), To: s.Transparent, Angle: 180}),
		)).Children(func() {
			roundIconButton(icBack, T("还原窗口"), a.exitPip)
			roundIconButton(icClose, T("关闭播放器"), a.closePlayer)
		})
	})
}

func (a *App) startSaveTicker() {
	c := a.ctx
	if c == nil {
		return
	}
	c.After(5*time.Second, func() {
		if !a.playerOpen.Peek() {
			return
		}
		a.saveProgress()
		a.startSaveTicker()
	})
}

func (a *App) startStatsTicker() {
	c := a.ctx
	if c == nil {
		return
	}
	c.After(500*time.Millisecond, func() {
		if !a.playerOpen.Peek() {
			return
		}
		p := a.player.Peek()
		if p != nil {
			st := a.pStatus.Peek()
			speed := int64(0)
			if stats, err := p.Stats(); err == nil {
				speed = stats.CacheSpeed
				// mpv reports no cache-speed until its demuxer settles;
				// fall back to how fast the forward cache grows so the
				// loading speed shows from the first bytes.
				now := time.Now()
				if !a.speedBaseAt.IsZero() {
					if dt := now.Sub(a.speedBaseAt).Seconds(); dt >= 0.3 && stats.CacheBytes > a.speedBaseBytes {
						if rate := int64(float64(stats.CacheBytes-a.speedBaseBytes) / dt); rate > speed {
							speed = rate
						}
					}
				}
				a.speedBaseBytes, a.speedBaseAt = stats.CacheBytes, now
			}
			// The upstream meter counts what the source really delivers,
			// including accelerated read-ahead, so it wins over the cache
			// read rate when present.
			if snap := p.Snapshot(); snap.DownloadSpeed > 0 {
				speed = snap.DownloadSpeed
			}
			if speed != st.Speed && !st.Paused && !st.EOF && st.ErrMsg == "" {
				st.Speed = speed
				a.pStatus.Set(st)
			}
		}
		a.startStatsTicker()
	})
}

const playerChromeTimeout = 5 * time.Second

// playerChromeShown reports whether the top and bottom bars should render.
// Outside fullscreen they stay visible; in fullscreen they auto-hide after
// five seconds without pointer movement, pausing, or open menus.
func (a *App) playerChromeShown() bool {
	if !a.fullscreen.Get() || a.pipMode.Get() {
		return true
	}
	return a.chromeVisible.Get()
}

func (a *App) canAutoHideChrome() bool {
	if a.player.Get() == nil || a.playerErr.Peek() != "" || a.playerLoading.Peek() {
		return false
	}
	if a.introOpen.Peek() || a.audioOpen.Peek() || a.subOpen.Peek() || a.aspectOpen.Peek() || a.danmakuOpen.Peek() {
		return false
	}
	st := a.pStatus.Peek()
	if st.Paused {
		return false
	}
	switch st.State {
	case mpv.StatePlaying, mpv.StateBuffering, mpv.StateLoading:
		return true
	}
	return false
}

// showPlayerChrome reveals the bars and restarts the fullscreen auto-hide timer.
func (a *App) showPlayerChrome() {
	if !a.chromeVisible.Peek() {
		a.chromeVisible.Set(true)
	}
	a.restartChromeHide()
}

func (a *App) restartChromeHide() {
	a.chromeHideTok++
	if !a.playerOpen.Peek() || !a.fullscreen.Peek() || a.pipMode.Peek() {
		return
	}
	token := a.chromeHideTok
	c := a.ctx
	if c == nil {
		return
	}
	c.After(playerChromeTimeout, func() {
		if token != a.chromeHideTok || !a.playerOpen.Peek() || !a.fullscreen.Peek() || a.pipMode.Peek() {
			return
		}
		if !a.canAutoHideChrome() {
			return
		}
		if a.chromeVisible.Peek() {
			a.chromeVisible.Set(false)
		}
	})
}

func (a *App) onPlayerPointerMove() {
	if !a.fullscreen.Peek() || a.pipMode.Peek() {
		return
	}
	if !a.chromeVisible.Peek() {
		a.chromeVisible.Set(true)
		a.chromeMoveAt = time.Now()
		a.restartChromeHide()
		return
	}
	if !a.chromeMoveAt.IsZero() && time.Since(a.chromeMoveAt) < 120*time.Millisecond {
		return
	}
	a.chromeMoveAt = time.Now()
	a.restartChromeHide()
}

func (a *App) seekRelative(delta float64) {
	if a.isLivePlayback() {
		return
	}
	if a.playerOpen.Peek() {
		a.showPlayerChrome()
	}
	p := a.player.Peek()
	if p == nil {
		return
	}
	st := a.pStatus.Peek()
	if st.Duration <= 0 {
		if err := p.SeekRelative(time.Duration(delta * float64(time.Second))); err == nil {
			a.beginSeek(st.Position + delta)
		}
		return
	}
	pos := st.Position + delta
	if pos < 0 {
		pos = 0
	}
	if pos > st.Duration {
		pos = st.Duration
	}
	if err := p.Seek(time.Duration(pos * float64(time.Second))); err == nil {
		a.beginSeek(pos)
	}
}

var playerCenterOverlay = s.Of(
	s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
	s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
)

func (a *App) playerChrome() {
	ui.Column().Style(s.Of(
		fillBoth, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Justify(s.End),
	)).Children(func() {
		// Top bar
		ui.Show(func() bool { return a.playerChromeShown() }, func() {
			ui.Row().DragWindow().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 22), s.Gap(12), s.Align(s.Center),
				ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 180}),
				ui.Animate(softMotion),
				s.Enter(s.Opacity(0), s.Y(-10)),
				s.Exit(s.Opacity(0), s.Y(-10)),
			)).Children(func() {
				roundIconButton(icBack, T("返回详情"), a.closePlayer)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(func() string {
						sess := a.playerInfo.Get()
						if sess == nil {
							return ""
						}
						return sess.Vod.Name
					}).Style(s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(inkWhite), s.MaxLines(1)))
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.MinWidth(0))).Children(func() {
						ui.Text(func() string {
							sess := a.playerInfo.Get()
							if sess == nil || sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
								return ""
							}
							src := sess.Sources[sess.SourceIdx]
							label := sourceLabel(src)
							if sess.EpIdx >= 0 && sess.EpIdx < len(src.Episodes) {
								if name := src.Episodes[sess.EpIdx].Name; name != "" {
									return label + " · " + name
								}
							}
							return label
						}).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.MaxLines(1), s.MinWidth(0)))
						ui.Show(func() bool {
							st := a.pStatus.Get()
							return resolutionLabel(st.VideoWidth, st.VideoHeight) != ""
						}, func() {
							ui.Text(func() string {
								st := a.pStatus.Get()
								return resolutionLabel(st.VideoWidth, st.VideoHeight)
							}).Style(s.Of(
								s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.92)),
								s.Background(s.RGBA(255, 255, 255, 0.16)), s.Padding(2, 8), s.Radius(999),
								s.NoWrap(true), s.NoShrink(true),
							))
						})
					})
				})
				ui.Text(func() string {
					sess := a.playerInfo.Get()
					if sess == nil {
						return ""
					}
					return sess.Site.Name
				}).Style(s.Of(
					s.FontSize(11.5), s.TextColor(s.RGBA(255, 255, 255, 0.82)), s.Background(s.RGBA(255, 255, 255, 0.12)),
					s.Padding(4, 10), s.Radius(999), s.MaxLines(1), s.NoWrap(true),
				))
			})
		})

		ui.Box().Style(s.Grow(1))

		// Loading
		ui.Show(func() bool { return a.playerLoading.Get() && a.playerErr.Get() == "" }, func() {
			ui.Column().Style(playerCenterOverlay).Children(func() {
				ui.Row().Style(s.Of(
					s.Padding(14, 22), s.Gap(12), s.Align(s.Center),
					ui.Animate(softMotion),
					s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.96)),
				)).Children(func() {
					ui.Spinner().Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ovForeground)))
					ui.Text(T("正在解析播放地址…")).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.RGBA(255, 255, 255, 0.9))))
				})
			})
		})

		// Error
		ui.Show(func() bool { return a.playerErr.Get() != "" }, func() {
			ui.Column().Style(playerCenterOverlay).Children(func() {
				ui.Column().Style(s.Of(
					s.Width(460), s.MaxWidth(460), s.Padding(26), s.Gap(12), s.Align(s.Center), s.Radius(20),
					s.Background(ovPanel), s.BorderWidth(1), s.BorderColor(ovLine),
					s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.5)}),
					ui.Animate(cardMotion),
					s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.97)),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(52), s.Height(52), s.Radius(16), s.Background(ovFill),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Icon(icInfo).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colRed)))
					})
					ui.Text(T("无法播放")).Style(s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(ovForeground)))
					ui.Text(func() string { return a.playerErr.Get() }).Style(s.Of(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.LineHeight(1.6), s.TextAlign(s.Center)))
					ui.Row().Style(s.Of(s.Gap(10), s.MarginTop(6))).Children(func() {
						ui.Button("").Label(T("重试")).Style(s.Of(
							s.Height(40), s.PaddingX(20), s.Radius(999), s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
							s.Background(ovForeground), s.BorderWidth(0), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.35)}),
							ui.Animate(softMotion),
							s.Hover(s.Background(inkWhite), s.Y(-1), s.Scale(1.03)),
						)).OnClick(a.retryPlay).Children(func() {
							ui.Icon(icRefresh).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(ovInk)))
							ui.Text(T("重试")).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(ovInk), s.NoWrap(true)))
						})
						ui.Show(func() bool { return a.hasBackupLine() }, func() {
							ui.Button(T("切换线路")).Style(s.Of(
								s.Height(40), s.PaddingX(20), s.Radius(999), s.FontSize(13), s.FontWeight(s.Medium),
								s.Cursor(s.CursorPointer), s.Background(s.RGBA(255, 255, 255, 0.12)), s.TextColor(ovForeground),
								s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
								ui.Animate(softMotion),
								s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22)), s.Y(-1)),
							)).OnClick(a.switchLineFromError)
						})
						ui.Button(T("返回详情")).Style(s.Of(
							s.Height(40), s.PaddingX(20), s.Radius(999), s.FontSize(13), s.FontWeight(s.Medium),
							s.Cursor(s.CursorPointer), s.Background(s.RGBA(255, 255, 255, 0.12)), s.TextColor(ovForeground),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
							ui.Animate(softMotion),
							s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22)), s.Y(-1)),
						)).OnClick(a.closePlayer)
					})
				})
			})
		})

		// Buffering
		a.bufferingOverlay()

		// Bottom controls
		ui.Show(func() bool { return a.playerChromeShown() && a.player.Get() != nil && a.playerErr.Get() == "" }, func() {
			ui.Column().Style(s.Of(
				ui.Animate(softMotion),
				s.Enter(s.Opacity(0), s.Y(10)),
				s.Exit(s.Opacity(0), s.Y(10)),
			)).Children(func() {
				if p := a.player.Peek(); p != nil {
					a.playerControls(p)
				}
			})
		})
	})
}

type seekDragState struct {
	dragging bool
	hasPos   bool
	pos      float64
	lastFast time.Time
}

func playerPanelButton(label string, onClick func()) {
	ui.Button(label).Style(s.Of(
		s.Padding(6, 12), s.Radius(999), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true),
		s.Cursor(s.CursorPointer), s.Background(s.RGBA(255, 255, 255, 0.12)), s.TextColor(inkWhite),
		s.BorderWidth(0), ui.Animate(softMotion),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22)), s.Scale(1.03)),
	)).OnClick(onClick)
}

func playerPanelCloseButton(onClick func()) ui.Element {
	return ui.Button("").Label(T("关闭")).Style(s.Of(
		s.Width(28), s.Height(28), s.Padding(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.12)), s.Cursor(s.CursorPointer), s.BorderWidth(0),
		ui.Animate(softMotion),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22)), s.Scale(1.06)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icClose).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(inkWhite)))
	})
}

// volumeSlider paints the volume level in overlay colors so the filled part
// stays visible on the dark player chrome, and the level grows left to right.
func (a *App) volumeSlider() {
	bar := ui.Slider(a.volume, 0, 1).Label(T("音量")).Style(s.Of(
		s.Width(96), s.MinWidth(80), s.BorderWidth(0),
	))
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		const knobW = float32(20)
		const knobH = float32(14)
		v := float32(clamp01(a.volume.Peek()))
		cy := r.Y + r.H/2
		x0 := r.X + knobW/2
		x1 := r.X + r.W - knobW/2
		if x1 < x0 {
			x1 = x0
		}
		kx := x0 + (x1-x0)*v
		pt.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, s.RGBA(255, 255, 255, 0.26), 2)
		if kx > r.X {
			pt.Fill(ui.Rect{X: r.X, Y: cy - 2, W: kx - r.X, H: 4}, inkWhite, 2)
		}
		pt.Fill(ui.Rect{X: kx - knobW/2, Y: cy - knobH/2, W: knobW, H: knobH}, inkWhite, knobH/2)
	})
	ui.Effect(func() {
		a.volume.Get()
		bar.Repaint()
	})
}

func resolutionLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if w >= 3800 || h >= 2100 {
		return "4K"
	}
	switch {
	case h >= 1400:
		return "1440P"
	case h >= 1000:
		return "1080P"
	case h >= 700:
		return "720P"
	case h >= 500:
		return "540P"
	case h >= 400:
		return "480P"
	case h >= 300:
		return "360P"
	default:
		return fmt.Sprintf("%dP", h)
	}
}

var trackLanguageNames = map[string]string{
	"zh": "中文", "zho": "中文", "chi": "中文", "chs": "中文", "cht": "中文", "cn": "中文",
	"cmn": "国语", "mandarin": "国语",
	"yue": "粤语", "cantonese": "粤语",
	"en": "英语", "eng": "英语",
	"ja": "日语", "jp": "日语", "jpn": "日语",
	"ko": "韩语", "kor": "韩语",
	"fr": "法语", "fre": "法语", "fra": "法语",
	"de": "德语", "ger": "德语", "deu": "德语",
	"es": "西班牙语", "spa": "西班牙语",
	"ru": "俄语", "rus": "俄语",
	"it": "意大利语", "ita": "意大利语",
	"pt": "葡萄牙语", "por": "葡萄牙语",
	"th": "泰语", "tha": "泰语",
	"vi": "越南语", "vie": "越南语",
	"ar": "阿拉伯语", "ara": "阿拉伯语",
	"hi": "印地语", "hin": "印地语",
	"id": "印尼语", "ind": "印尼语",
	"ms": "马来语", "may": "马来语", "msa": "马来语",
	"tr": "土耳其语", "tur": "土耳其语",
	"pl": "波兰语", "pol": "波兰语",
	"nl": "荷兰语", "dut": "荷兰语", "nld": "荷兰语",
	"sv": "瑞典语", "swe": "瑞典语",
	"no": "挪威语", "nor": "挪威语",
	"da": "丹麦语", "dan": "丹麦语",
	"fi": "芬兰语", "fin": "芬兰语",
	"el": "希腊语", "ell": "希腊语", "gre": "希腊语",
	"he": "希伯来语", "heb": "希伯来语",
	"cs": "捷克语", "ces": "捷克语", "cze": "捷克语",
	"hu": "匈牙利语", "hun": "匈牙利语",
	"ro": "罗马尼亚语", "rom": "罗马尼亚语", "ron": "罗马尼亚语",
	"uk": "乌克兰语", "ukr": "乌克兰语",
	"ta": "泰米尔语", "tam": "泰米尔语",
	"te": "泰卢固语", "tel": "泰卢固语",
	"tl": "菲律宾语", "fil": "菲律宾语",
}

func trackLanguageName(code string) string {
	raw := strings.TrimSpace(code)
	if raw == "" {
		return ""
	}
	key := strings.ToLower(raw)
	if key == "und" || key == "unknown" || key == "none" {
		return ""
	}
	if name, ok := trackLanguageNames[key]; ok {
		return name
	}
	if i := strings.IndexAny(key, "-_"); i > 0 {
		if name, ok := trackLanguageNames[key[:i]]; ok {
			return name
		}
	}
	return strings.ToUpper(raw)
}

func trackCodecLabel(codec string) string {
	c := strings.ToUpper(strings.TrimSpace(codec))
	switch c {
	case "AC-3":
		return "AC3"
	case "E-AC-3":
		return "EAC3"
	}
	return c
}

func trackChannelLayout(channels int) string {
	switch channels {
	case 1:
		return "单声道"
	case 2:
		return "2.0"
	case 3:
		return "2.1"
	case 4:
		return "4.0"
	case 5:
		return "5.0"
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	}
	if channels > 8 {
		return fmt.Sprintf("%d声道", channels)
	}
	return ""
}

func trackSampleRateLabel(hz int) string {
	if hz <= 0 {
		return ""
	}
	if hz%1000 == 0 {
		return fmt.Sprintf("%dkHz", hz/1000)
	}
	return fmt.Sprintf("%.1fkHz", float64(hz)/1000)
}

func trackDisplayName(tr mpv.Track) string {
	if t := strings.TrimSpace(tr.Title); t != "" {
		return t
	}
	if lang := trackLanguageName(tr.Lang); lang != "" {
		return lang
	}
	if f := strings.TrimSpace(tr.ExternalFilename); f != "" {
		f = strings.ReplaceAll(f, "\\", "/")
		if i := strings.LastIndex(f, "/"); i >= 0 && i+1 < len(f) {
			return f[i+1:]
		}
		return f
	}
	return ""
}

// audioTrackLabels builds unique, human-readable labels from the metadata
// libmpv exposes: title, language name, codec, channel layout, default flag,
// and finally sample rate / track number when several tracks still look
// identical (common for multi-audio WEB-DL files).
func audioTrackLabels(tracks []mpv.Track) []string {
	labels := make([]string, len(tracks))
	for i, tr := range tracks {
		name := trackDisplayName(tr)
		if name == "" {
			name = fmt.Sprintf(T("音轨 %d"), i+1)
		}
		if t := strings.TrimSpace(tr.Title); t != "" {
			if lang := trackLanguageName(tr.Lang); lang != "" && !strings.Contains(t, lang) {
				name += "（" + lang + "）"
			}
		}
		parts := []string{name}
		if c := trackCodecLabel(tr.Codec); c != "" {
			parts = append(parts, c)
		}
		if l := trackChannelLayout(tr.Channels); l != "" {
			parts = append(parts, l)
		}
		labels[i] = strings.Join(parts, " · ")
	}
	counts := map[string]int{}
	for _, label := range labels {
		counts[label]++
	}
	for i := range labels {
		if counts[labels[i]] <= 1 {
			continue
		}
		if rate := trackSampleRateLabel(tracks[i].SampleRate); rate != "" {
			labels[i] += " · " + rate
		}
	}
	counts = map[string]int{}
	for _, label := range labels {
		counts[label]++
	}
	for i := range labels {
		if counts[labels[i]] > 1 {
			labels[i] += fmt.Sprintf(" · #%d", i+1)
		}
	}
	return labels
}

// subTrackLabels mirrors audioTrackLabels so same-language subtitle tracks
// stay distinguishable by codec, forced/default flags and track number.
func subTrackLabels(tracks []mpv.Track) []string {
	labels := make([]string, len(tracks))
	for i, tr := range tracks {
		name := trackDisplayName(tr)
		if name == "" {
			name = fmt.Sprintf(T("字幕 %d"), i+1)
		}
		if t := strings.TrimSpace(tr.Title); t != "" {
			if lang := trackLanguageName(tr.Lang); lang != "" && !strings.Contains(t, lang) {
				name += "（" + lang + "）"
			}
		}
		parts := []string{name}
		if c := trackCodecLabel(tr.Codec); c != "" {
			parts = append(parts, c)
		}
		if tr.Forced {
			parts = append(parts, T("强制"))
		}
		labels[i] = strings.Join(parts, " · ")
	}
	counts := map[string]int{}
	for _, label := range labels {
		counts[label]++
	}
	for i := range labels {
		if counts[labels[i]] > 1 {
			labels[i] += fmt.Sprintf(" · #%d", i+1)
		}
	}
	return labels
}

func playerTrackButton(label string, active bool, onClick func()) {
	bg := s.RGBA(255, 255, 255, 0.12)
	fg := inkWhite
	hover := s.RGBA(255, 255, 255, 0.22)
	if active {
		bg = ovForeground
		fg = ovInk
		hover = inkWhite
	}
	ui.Button(label).Style(s.Of(
		s.Padding(6, 12), s.Radius(999), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true),
		s.Cursor(s.CursorPointer), s.BorderWidth(0), s.Background(bg), s.TextColor(fg),
		ui.Animate(softMotion),
		s.Hover(s.Background(hover), s.Scale(1.03)),
	)).OnClick(onClick)
}

func playerToggleButtonStyle(active func() bool) s.Attr {
	return s.Of(
		s.MinWidth(56), s.Height(34), s.PaddingX(12), s.Radius(999), s.FontSize(12.5), s.FontWeight(s.Medium),
		s.NoWrap(true), s.Cursor(s.CursorPointer), s.TextColor(inkWhite), s.BorderWidth(0),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(s.RGBA(255, 255, 255, 0.24)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.3))))
			}
			return s.Of(s.Background(s.RGBA(255, 255, 255, 0.04)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16)), s.Scale(1.03)))
		}),
	)
}

func trackPanelStyle() s.Attr {
	return s.Of(
		s.AlignSelf(s.Start), s.Gap(8), s.Padding(12, 14), s.Radius(14), s.MaxWidth(760),
		s.Background(s.RGBA(18, 20, 28, 0.94)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		ui.Animate(softMotion),
		s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
	)
}

func (a *App) audioPanel(p *mpv.Player) {
	ui.Column().Style(trackPanelStyle()).Children(func() {
		ui.Text(T("音轨")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.6))))
		// The buttons follow the track list and the current selection.
		ui.Dynamic(func() {
			cur := a.audioTrackID.Get()
			tracks := a.audioTracks.Get()
			labels := audioTrackLabels(tracks)
			ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true), s.Align(s.Center))).Children(func() {
				for i, tr := range tracks {
					track := tr
					playerTrackButton(labels[i], cur == track.ID, func() {
						if p != nil {
							_ = p.SelectAudioTrack(track.ID)
						}
						a.audioOpen.Set(false)
						a.showPlayerChrome()
					})
				}
			})
		})
	})
}

func (a *App) subPanel(p *mpv.Player) {
	ui.Column().Style(trackPanelStyle()).Children(func() {
		ui.Text(T("字幕")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.6))))
		// The buttons follow the subtitle list and the current selection.
		ui.Dynamic(func() {
			cur := a.subTrackID.Get()
			subs := a.subTracks.Get()
			labels := subTrackLabels(subs)
			ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true), s.Align(s.Center))).Children(func() {
				playerTrackButton(T("关闭字幕"), cur == 0, func() {
					if p != nil {
						_ = p.DisableSubtitleTrack()
					}
					a.subOpen.Set(false)
					a.showPlayerChrome()
				})
				for i, tr := range subs {
					track := tr
					playerTrackButton(labels[i], cur == track.ID, func() {
						if p != nil {
							_ = p.SelectSubtitleTrack(track.ID)
						}
						a.subOpen.Set(false)
						a.showPlayerChrome()
					})
				}
			})
		})
	})
}

// playerAspects are the picture shapes offered by the aspect button. "auto"
// keeps the video's own ratio, "fill" crops the edges to fill the window,
// and every other key is passed to mpv as a fixed display ratio.
var playerAspects = []struct {
	key   string
	label string
}{
	{"auto", "自动"},
	{"16:9", "16:9"},
	{"4:3", "4:3"},
	{"21:9", "21:9"},
	{"1:1", "1:1"},
	{"fill", "铺满"},
}

func playerAspectLabel(key string) string {
	for _, opt := range playerAspects {
		if opt.key == key {
			return T(opt.label)
		}
	}
	return T("自动")
}

// applyPlayerAspect applies the selected picture shape to the player.
func applyPlayerAspect(p *mpv.Player, key string) {
	if p == nil {
		return
	}
	switch key {
	case "fill":
		_ = p.SetPropertyString("video-aspect-override", "-1")
		_ = p.SetPanscan(1)
	case "", "auto":
		_ = p.SetPanscan(0)
		_ = p.SetPropertyString("video-aspect-override", "-1")
	default:
		_ = p.SetPanscan(0)
		_ = p.SetPropertyString("video-aspect-override", key)
	}
}

func (a *App) aspectPanel(p *mpv.Player) {
	ui.Column().Style(trackPanelStyle()).Children(func() {
		ui.Text(T("画面比例")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.6))))
		// The highlight follows the current aspect while the panel is open.
		ui.Dynamic(func() {
			cur := a.aspect.Get()
			ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true), s.Align(s.Center))).Children(func() {
				for _, opt := range playerAspects {
					o := opt
					playerTrackButton(T(o.label), cur == o.key, func() {
						a.aspect.Set(o.key)
						applyPlayerAspect(p, o.key)
						a.aspectOpen.Set(false)
						a.showPlayerChrome()
					})
				}
			})
		})
	})
}

func (a *App) playerControls(p *mpv.Player) {
	seekPos := ui.NewSignal(-1.0)
	drag := &seekDragState{}

	timeLabel := s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85)), s.NoWrap(true), s.FontWeight(s.Medium))

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 22, 18, 22), s.Gap(10),
		ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: s.RGBA(0, 0, 0, 0.88), Angle: 180}),
	)).Children(func() {
		ui.Show(func() bool { return a.introOpen.Get() }, func() {
			ui.Row().Style(s.Of(
				s.AlignSelf(s.Start), s.Gap(8), s.Align(s.Center), s.Padding(10, 12), s.Radius(14),
				s.Background(s.RGBA(18, 20, 28, 0.94)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
				ui.Animate(softMotion),
				s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
			)).Children(func() {
				ui.Text(func() string {
					if end := a.introEnd.Get(); end > 0 {
						return fmt.Sprintf(T("片头结束于 %s"), formatClock(end))
					}
					return T("未设置片头")
				}).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.9)), s.NoWrap(true)))
				playerPanelButton(T("设为当前进度"), a.setIntroToCurrent)
				ui.Show(func() bool { return a.introEnd.Get() > 0 }, func() {
					playerPanelButton(T("清除片头"), a.clearIntro)
				})
				playerPanelCloseButton(func() {
					a.introOpen.Set(false)
					a.showPlayerChrome()
				})
			})
		})

		ui.Show(func() bool { return a.audioOpen.Get() && len(a.audioTracks.Get()) > 1 }, func() {
			ui.Dynamic(func() { a.audioPanel(p) })
		})
		ui.Show(func() bool { return a.subOpen.Get() && len(a.subTracks.Get()) > 1 }, func() {
			ui.Dynamic(func() { a.subPanel(p) })
		})
		ui.Show(func() bool { return a.aspectOpen.Get() }, func() {
			ui.Dynamic(func() { a.aspectPanel(p) })
		})
		ui.Show(func() bool { return a.danmakuOpen.Get() }, func() {
			ui.Dynamic(func() { a.danmakuPanel() })
		})

		ui.Show(func() bool { return !a.isLivePlayback() }, func() {
			ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Text(func() string {
					if v := seekPos.Get(); v >= 0 {
						return formatClock(v)
					}
					return formatClock(a.pStatus.Get().Position)
				}).Style(timeLabel)
				a.seekControl(p, seekPos, drag)
				ui.Text(func() string { return formatClock(a.playerDur.Get()) }).Style(timeLabel)
			})
		})

		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Show(func() bool { return !a.isLivePlayback() }, func() {
				roundIconButton(icPrevEp, T("上一集"), func() { a.switchEpisode(-1) })
			})
			ui.Button("").Label(func() string {
				if playerPlaying(a.pStatus.Get()) {
					return T("暂停")
				}
				return T("播放")
			}).Style(s.Of(
				s.Width(48), s.Height(48), s.Padding(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer), s.Background(ovForeground), s.BorderWidth(0),
				s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.4)}),
				ui.Animate(softMotion),
				s.Hover(s.Background(inkWhite), s.Scale(1.06)),
			)).OnClick(a.togglePlay).Children(func() {
				ui.Icon(func() *ui.SVG {
					if playerPlaying(a.pStatus.Get()) {
						return icPause
					}
					return icPlay
				}).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ovInk)))
			})
			ui.Show(func() bool { return !a.isLivePlayback() }, func() {
				roundIconButton(icNextEp, T("下一集"), func() { a.switchEpisode(1) })
				ui.Box().Style(s.Width(6))
			})

			roundIconButton(func() *ui.SVG {
				if a.muted.Get() {
					return icMute
				}
				return icVolume
			}, T("静音"), func() { a.muted.Set(!a.muted.Peek()) })
			a.volumeSlider()

			ui.Box().Style(s.Grow(1))

			ui.Show(func() bool { return !a.isLivePlayback() }, func() {
				ui.Button(T("片头")).Label(T("设置片头")).Style(s.Of(
					s.MinWidth(56), s.Height(34), s.PaddingX(12), s.Radius(999), s.FontSize(12.5), s.FontWeight(s.Medium),
					s.NoWrap(true), s.Cursor(s.CursorPointer), s.TextColor(inkWhite), s.BorderWidth(0),
					ui.Animate(softMotion),
					s.Dynamic(func() s.Attr {
						if a.introEnd.Get() > 0 || a.introOpen.Get() {
							return s.Of(s.Background(s.RGBA(255, 255, 255, 0.24)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.3))))
						}
						return s.Of(s.Background(s.RGBA(255, 255, 255, 0.04)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16)), s.Scale(1.03)))
					}),
				)).OnClick(func() {
					open := !a.introOpen.Peek()
					a.introOpen.Set(open)
					if open {
						a.audioOpen.Set(false)
						a.subOpen.Set(false)
						a.aspectOpen.Set(false)
						a.hideDanmakuPanel()
					}
					a.showPlayerChrome()
				})
			})

			ui.Show(func() bool { return len(a.audioTracks.Get()) > 1 }, func() {
				ui.Button(T("音轨")).Label(T("切换音轨")).
					Style(playerToggleButtonStyle(func() bool { return a.audioOpen.Get() })).
					OnClick(a.toggleAudioPanel)
			})
			ui.Show(func() bool { return len(a.subTracks.Get()) > 1 }, func() {
				ui.Button(T("字幕")).Label(T("切换字幕")).
					Style(playerToggleButtonStyle(func() bool { return a.subOpen.Get() })).
					OnClick(a.toggleSubPanel)
			})
			ui.Show(func() bool { return !a.isLivePlayback() }, func() {
				ui.Button(T("弹幕")).Label(T("弹幕设置与搜索")).
					Style(playerToggleButtonStyle(func() bool { return a.danmakuOpen.Get() || a.danmakuOn.Get() })).
					OnClick(a.toggleDanmakuPanel)
			})

			ui.Button(func() string {
				return strconv.FormatFloat(a.rate.Get(), 'f', -1, 64) + "x"
			}).Label(T("播放速度")).Style(playerToggleButtonStyle(func() bool { return false })).OnClick(a.cycleRate)

			ui.Button(func() string {
				if cur := a.aspect.Get(); cur != "" && cur != "auto" {
					return playerAspectLabel(cur)
				}
				return T("比例")
			}).Label(T("画面比例")).Style(playerToggleButtonStyle(func() bool {
				cur := a.aspect.Get()
				return a.aspectOpen.Get() || (cur != "" && cur != "auto")
			})).OnClick(a.toggleAspectPanel)

			roundIconButton(icPip, T("画中画"), a.togglePip)
			roundIconButton(func() *ui.SVG {
				if a.fullscreen.Get() {
					return icFullOff
				}
				return icFull
			}, T("全屏"), a.toggleFullscreen)
		})
	})
}

// seekControl draws the played portion and buffered ranges and handles
// scrubbing directly: fast keyframe seeks while dragging, exact seek on release.
// bufferingOverlay shows the buffering spinner when mpv waits for data or a
// seek is still landing.
func (a *App) bufferingOverlay() {
	ui.Show(func() bool {
		if a.player.Get() == nil || a.playerErr.Get() != "" || a.playerLoading.Get() {
			return false
		}
		st := a.pStatus.Get()
		if st.ErrMsg != "" {
			return false
		}
		return st.Buffering || st.State == mpv.StateLoading || a.seekBusy.Get()
	}, func() {
		ui.Column().Style(playerCenterOverlay).Children(func() {
			ui.Row().Style(s.Of(
				s.Padding(12, 20), s.Gap(10), s.Align(s.Center),
				ui.Animate(softMotion),
				s.Enter(s.Opacity(0), s.Y(8)),
			)).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ovForeground)))
				ui.Text(func() string {
					st := a.pStatus.Get()
					// Before mpv reads its first byte (connecting, resolving
					// redirects) there is no throughput to report yet; say so
					// instead of showing a misleading 0 B/s.
					if st.Speed <= 0 {
						if st.State == mpv.StateLoading {
							return T("正在连接…")
						}
						return T("缓冲中…")
					}
					return T("缓冲中…") + " · " + formatBytes(st.Speed) + "/s"
				}).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.9)), s.FontWeight(s.Medium)))
			})
		})
	})
}

func (a *App) seekControl(p *mpv.Player, seekPos *ui.Signal[float64], drag *seekDragState) {
	bar := ui.Box().Style(s.Of(
		s.Grow(1), s.MinWidth(120), s.Height(22), s.PaddingX(7), s.Cursor(s.CursorPointer),
	))
	size := bar.Size()
	bar.OnPointer(func(ev ui.PointerEvent) {
		if a.isLivePlayback() {
			return
		}
		dur := a.playerDur.Peek()
		if dur <= 0 {
			return
		}
		setFromX := func(x float32) {
			w := size.Peek().Width
			if w <= 14 {
				return
			}
			frac := float64((x - 7) / (w - 14))
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
			drag.pos = frac * dur
			drag.hasPos = true
			seekPos.Set(drag.pos)
			if p != nil && time.Since(drag.lastFast) >= 90*time.Millisecond {
				drag.lastFast = time.Now()
				if err := p.SeekFast(time.Duration(drag.pos * float64(time.Second))); err == nil {
					a.beginSeek(drag.pos)
				}
			}
			bar.Repaint()
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.showPlayerChrome()
			drag.dragging = true
			drag.hasPos = false
			drag.lastFast = time.Time{}
			setFromX(ev.X)
		case ui.PointerMove:
			if !drag.dragging || ev.Button != 0 {
				return
			}
			a.showPlayerChrome()
			setFromX(ev.X)
		case ui.PointerRelease, ui.PointerCancel:
			if !drag.dragging {
				return
			}
			a.showPlayerChrome()
			drag.dragging = false
			if drag.hasPos && p != nil {
				if err := p.Seek(time.Duration(drag.pos * float64(time.Second))); err == nil {
					a.beginSeek(drag.pos)
				}
			}
			if drag.hasPos {
				target := drag.pos
				if c := a.ctx; c != nil {
					c.After(1500*time.Millisecond, func() {
						if !drag.dragging && absFloat(seekPos.Peek()-target) < 0.01 {
							seekPos.Set(-1)
						}
					})
				}
			}
			drag.hasPos = false
			bar.Repaint()
		}
	})
	ui.Watch(func() float64 { return a.pStatus.Get().Position }, func(v, _ float64) {
		if drag.dragging {
			return
		}
		if cur := seekPos.Peek(); cur >= 0 && absFloat(v-cur) <= 1.0 {
			seekPos.Set(-1)
		}
	})
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		const th = float32(5)
		knob := float32(13)
		x0 := r.X + 7
		w := r.W - 14
		if w <= 0 {
			return
		}
		cy := r.Y + r.H/2
		pt.Fill(ui.Rect{X: x0, Y: cy - th/2, W: w, H: th}, s.RGBA(255, 255, 255, 0.22), th/2)
		dur := a.playerDur.Peek()
		st := a.pStatus.Peek()
		if dur <= 0 {
			return
		}
		for _, cr := range a.pRanges.Peek() {
			sf := float32(clamp01(cr.Start.Seconds() / dur))
			ef := float32(clamp01(cr.End.Seconds() / dur))
			if ef > sf {
				pt.Fill(ui.Rect{X: x0 + w*sf, Y: cy - th/2, W: w * (ef - sf), H: th}, s.RGBA(255, 255, 255, 0.42), th/2)
			}
		}
		pos := st.Position
		if v := seekPos.Peek(); v >= 0 {
			pos = v
			if drag.dragging {
				knob = 15
			}
		}
		frac := float32(clamp01(pos / dur))
		if frac > 0 {
			pt.Fill(ui.Rect{X: x0, Y: cy - th/2, W: w * frac, H: th}, ovForeground, th/2)
		}
		kx := x0 + w*frac
		pt.Fill(ui.Rect{X: kx - knob/2, Y: cy - knob/2, W: knob, H: knob}, inkWhite, knob/2)
	})
	ui.Effect(func() {
		a.playerDur.Get()
		a.pStatus.Get()
		a.pRanges.Get()
		seekPos.Get()
		bar.Repaint()
	})
}
