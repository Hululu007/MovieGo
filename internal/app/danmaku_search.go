package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/danmaku"
	"moviego/internal/store"
)

// toggleDanmakuPanel opens or closes the panel behind the 弹幕 button. The
// panel holds the on/off switch and the danmaku search.
func (a *App) toggleDanmakuPanel() {
	if a.danmakuOpen.Peek() {
		a.hideDanmakuPanel()
		a.showPlayerChrome()
		return
	}
	a.danmakuOpen.Set(true)
	a.audioOpen.Set(false)
	a.subOpen.Set(false)
	a.introOpen.Set(false)
	a.aspectOpen.Set(false)
	a.prepareDanmakuSearch()
	a.showPlayerChrome()
}

func (a *App) hideDanmakuPanel() {
	a.cancelDanmakuSearch()
	a.danmakuSearchGen.Add(1)
	if a.danmakuOpen != nil && a.danmakuOpen.Peek() {
		a.persistDanmakuStyle()
		a.danmakuOpen.Set(false)
	}
}

func (a *App) cancelDanmakuSearch() {
	if a.danmakuSearchCancel != nil {
		a.danmakuSearchCancel()
		a.danmakuSearchCancel = nil
	}
}

func (a *App) persistDanmakuStyle() {
	if a.store == nil || a.danmakuSize == nil || a.danmakuArea == nil {
		return
	}
	size := clampDanmakuSize(a.danmakuSize.Peek())
	area := clampDanmakuArea(a.danmakuArea.Peek())
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		st.DanmakuSize = size
		st.DanmakuArea = area
	})
}

// prepareDanmakuSearch fills the search box with the current title when the
// playing item changes and runs the first search automatically.
func (a *App) prepareDanmakuSearch() {
	sess := a.playerInfo.Peek()
	title := ""
	if sess != nil {
		title = strings.TrimSpace(sess.Vod.Name)
	}
	q, ok := a.danmakuSearchQuery()
	key := ""
	if sess != nil && !sess.IsLive {
		if ok {
			key = danmakuSessionKey(q)
		} else if title != "" {
			key = "raw|" + title
		}
	}
	if key != a.danmakuSearchKey {
		a.danmakuSearchKey = key
		a.danmakuCandidates.Set(nil)
		a.danmakuSearching.Set(false)
		a.danmakuSearched.Set(false)
		a.danmakuSearchErr.Set("")
		a.danmakuOnlyEp.Set(ok && !q.IsMovie && q.EpisodeNumber > 0)
		a.danmakuKeyword.Set(danmakuSearchKeyword(title))
	}
	if !a.danmakuSearching.Peek() && !a.danmakuSearched.Peek() &&
		a.danmakuSearchErr.Peek() == "" && strings.TrimSpace(a.danmakuKeyword.Peek()) != "" {
		a.startDanmakuSearch()
	}
}

func danmakuSearchKeyword(name string) string {
	raw := strings.TrimSpace(name)
	if raw == "" {
		return ""
	}
	s := raw
	for _, pair := range [][2]string{{"[", "]"}, {"【", "】"}, {"(", ")"}, {"（", "）"}} {
		for {
			i := strings.Index(s, pair[0])
			if i < 0 {
				break
			}
			rest := s[i+len(pair[0]):]
			j := strings.Index(rest, pair[1])
			if j < 0 {
				break
			}
			s = strings.TrimSpace(s[:i] + " " + rest[j+len(pair[1]):])
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return raw
	}
	return s
}

func (a *App) danmakuSearchQuery() (danmaku.Query, bool) {
	sess := a.playerInfo.Peek()
	if sess == nil || sess.IsLive {
		return danmaku.Query{}, false
	}
	if q, ok := danmakuQueryFor(sess); ok {
		return q, true
	}
	q := danmaku.Query{Name: strings.TrimSpace(sess.Vod.Name), Year: sess.Vod.Year}
	if isMovieType(sess.Vod.TypeName) {
		q.IsMovie = true
	}
	return q, false
}

func (a *App) startDanmakuSearch() {
	keyword := strings.TrimSpace(a.danmakuKeyword.Peek())
	a.danmakuSearchErr.Set("")
	if keyword == "" {
		a.danmakuSearching.Set(false)
		a.danmakuSearched.Set(false)
		a.danmakuSearchErr.Set(T("请输入片名"))
		return
	}
	c := a.ctx
	if c == nil || a.danmu == nil || a.uiCtx.Err() != nil {
		return
	}
	a.cancelDanmakuSearch()
	gen := a.danmakuSearchGen.Add(1)
	a.danmakuSearching.Set(true)
	a.danmakuSearched.Set(false)
	a.danmakuCandidates.Set(nil)
	ctx, cancel := context.WithTimeout(a.uiCtx, 45*time.Second)
	a.danmakuSearchCancel = cancel
	go func() {
		defer cancel()
		cands, err := a.danmu.Search(ctx, danmaku.Query{Name: keyword})
		c.Post(func() {
			if a.danmakuSearchGen.Load() != gen {
				return
			}
			a.danmakuSearchCancel = nil
			a.danmakuSearching.Set(false)
			if err != nil {
				a.danmakuSearchErr.Set(T("搜索弹幕失败，请稍后重试"))
				return
			}
			a.danmakuCandidates.Set(cands)
			a.danmakuSearched.Set(true)
		})
	}()
}

// useDanmakuCandidate binds a search result to the current episode and loads
// its comments immediately.
func (a *App) useDanmakuCandidate(c danmaku.Candidate) {
	q, _ := a.danmakuSearchQuery()
	if a.danmu == nil || strings.TrimSpace(q.Name) == "" || strings.TrimSpace(c.URL) == "" {
		return
	}
	key := danmakuSessionKey(q)
	if !a.danmakuOn.Peek() {
		a.danmakuOn.Set(true)
		if a.store != nil {
			_ = a.store.UpdateSettings(func(st *store.Settings) { st.Danmaku = true })
		}
	}
	// Update the manual selection and start the fetch before closing the
	// panel, so changing the panel state cannot swallow the switch.
	a.danmakuManualKey = key
	a.danmakuManualCandidate = c
	a.danmakuKey = key
	a.setDanmakuFailed(false)
	a.cancelDanmakuFetch()
	gen := a.danmakuGen.Add(1)
	a.danmakuLoading = false
	already := false
	if tr := a.danmakuTrack.Peek(); tr != nil && tr.Candidate.URL == strings.TrimSpace(c.URL) {
		already = true
	}
	if !already {
		a.startDanmakuFetch(q, true, c, gen)
		if a.danmakuLoading {
			a.toast(T("正在加载弹幕…"))
		}
	}
	a.hideDanmakuPanel()
	a.showPlayerChrome()
}

// danmakuSearchResults filters and orders candidates for display. Matching
// episode candidates come first; "only current episode" keeps just those.
func danmakuSearchResults(cands []danmaku.Candidate, q danmaku.Query, only bool) (infos []danmaku.CandidateInfo, total, matching int, filterHidesAll bool) {
	total = len(cands)
	if total == 0 {
		return nil, 0, 0, false
	}
	matches := make([]danmaku.CandidateInfo, 0, len(cands))
	rest := make([]danmaku.CandidateInfo, 0, len(cands))
	for _, c := range cands {
		info := danmaku.DescribeCandidate(c)
		if q.EpisodeNumber > 0 && info.HasEpisode && info.Episode == q.EpisodeNumber {
			matching++
			matches = append(matches, info)
		} else {
			rest = append(rest, info)
		}
	}
	filter := only && q.EpisodeNumber > 0
	if filter {
		infos = matches
		filterHidesAll = matching == 0
		return infos, total, matching, filterHidesAll
	}
	infos = append(matches, rest...)
	return infos, total, matching, false
}

func (a *App) danmakuPanel() {
	ui.Column().Style(s.Of(
		s.AlignSelf(s.Start), s.Width(460), s.MaxWidth(460), s.Gap(6), s.Padding(10, 12), s.Radius(12),
		s.Background(s.RGBA(18, 20, 28, 0.96)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		ui.Animate(softMotion),
		s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Text(T("弹幕")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.6))))
			ui.Text(func() string { return a.danmakuCurrentLabel() }).Style(s.Of(
				s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.5)), s.MaxLines(1), s.MinWidth(0),
			))
			ui.Box().Style(s.Grow(1))
			ui.Show(func() bool {
				return a.danmakuFailed != nil && a.danmakuFailed.Get()
			}, func() {
				ui.Button(T("重试")).Label(T("重新加载弹幕")).Style(danmakuPillStyle(func() bool { return false })).
					OnClick(a.retryDanmaku)
			})
			ui.Button(func() string {
				if a.danmakuOn.Get() {
					return T("弹幕已开启")
				}
				return T("弹幕已关闭")
			}).Label(T("开关弹幕")).Style(danmakuPillStyle(func() bool { return a.danmakuOn.Get() })).
				OnClick(a.toggleDanmaku)
			playerPanelCloseButton(func() {
				a.hideDanmakuPanel()
				a.showPlayerChrome()
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.TextInput(a.danmakuKeyword).
				Placeholder(T("输入片名搜索弹幕…")).
				OnSubmit(a.startDanmakuSearch).
				Label(T("搜索弹幕")).
				Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Height(34), s.Radius(9), s.PaddingX(10),
					s.Background(s.RGBA(255, 255, 255, 0.08)), s.BorderWidth(1),
					s.BorderColor(s.RGBA(255, 255, 255, 0.16)), s.TextColor(inkWhite),
					s.PlaceholderColor(s.RGBA(255, 255, 255, 0.4)), s.FontSize(13),
				))
			ui.Show(func() bool {
				q, _ := a.danmakuSearchQuery()
				return q.EpisodeNumber > 0
			}, func() {
				ui.Button(func() string {
					q, _ := a.danmakuSearchQuery()
					return fmt.Sprintf(T("仅第 %d 集"), q.EpisodeNumber)
				}).Label(T("只看当前集")).Style(danmakuPillStyle(func() bool { return a.danmakuOnlyEp.Get() })).
					OnClick(func() {
						a.danmakuOnlyEp.Set(!a.danmakuOnlyEp.Peek())
						a.showPlayerChrome()
					})
			})
			ui.Button(T("搜索")).Label(T("搜索弹幕")).OnClick(a.startDanmakuSearch).Style(s.Of(
				s.Height(34), s.PaddingX(14), s.Radius(9), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.NoWrap(true), s.Cursor(s.CursorPointer), s.BorderWidth(0),
				s.Background(inkWhite), s.TextColor(ovInk), ui.Animate(softMotion),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.86))),
			))
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
			a.danmakuSettingRow(T("弹幕大小"), a.danmakuSize, store.MinDanmakuSize, store.MaxDanmakuSize, func(v float64) string {
				return fmt.Sprintf("%.0f", v)
			})
			a.danmakuSettingRow(T("显示区域"), a.danmakuArea, store.MinDanmakuArea, 1, func(v float64) string {
				return fmt.Sprintf("%.0f%%", v*100)
			})
		})
		ui.Dynamic(func() { a.danmakuSearchBody() })
	})
}

func (a *App) danmakuSettingRow(name string, sig *ui.Signal[float64], lo, hi float64, format func(float64) string) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
		ui.Text(name).Style(s.Of(
			s.MinWidth(52), s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.65)), s.NoWrap(true),
		))
		bar := ui.Slider(sig, lo, hi).Label(name).Style(s.Of(s.Grow(1), s.MinWidth(80), s.BorderWidth(0)))
		bar.Draw(func(pt *ui.Painter, r ui.Rect) {
			const knobW = float32(20)
			const knobH = float32(14)
			f := float32((sig.Peek() - lo) / (hi - lo))
			if f < 0 {
				f = 0
			}
			if f > 1 {
				f = 1
			}
			cy := r.Y + r.H/2
			x0 := r.X + knobW/2
			x1 := r.X + r.W - knobW/2
			if x1 < x0 {
				x1 = x0
			}
			kx := x0 + (x1-x0)*f
			pt.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, s.RGBA(255, 255, 255, 0.26), 2)
			if kx > r.X {
				pt.Fill(ui.Rect{X: r.X, Y: cy - 2, W: kx - r.X, H: 4}, inkWhite, 2)
			}
			pt.Fill(ui.Rect{X: kx - knobW/2, Y: cy - knobH/2, W: knobW, H: knobH}, inkWhite, knobH/2)
		})
		ui.Effect(func() {
			sig.Get()
			bar.Repaint()
		})
		ui.Text(func() string {
			return format(sig.Get())
		}).Style(s.Of(
			s.Width(34), s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85)),
			s.NoWrap(true), s.TextAlign(s.End),
		))
	})
}

func (a *App) danmakuCurrentLabel() string {
	sess := a.playerInfo.Peek()
	if sess == nil {
		return ""
	}
	title := strings.TrimSpace(sess.Vod.Name)
	if title == "" {
		return ""
	}
	if q, ok := danmakuQueryFor(sess); ok && !q.IsMovie && q.EpisodeNumber > 0 {
		return fmt.Sprintf(T("当前：%s · 第 %d 集"), title, q.EpisodeNumber)
	}
	return fmt.Sprintf(T("当前：%s"), title)
}

func danmakuPillStyle(active func() bool) s.Attr {
	return s.Of(
		s.Height(30), s.PaddingX(11), s.Radius(999), s.FontSize(12), s.FontWeight(s.Medium),
		s.NoWrap(true), s.Cursor(s.CursorPointer), s.BorderWidth(0), s.TextColor(inkWhite), ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(s.RGBA(255, 255, 255, 0.24)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.3))))
			}
			return s.Of(
				s.Background(s.RGBA(255, 255, 255, 0.06)), s.TextColor(s.RGBA(255, 255, 255, 0.75)),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))),
			)
		}),
	)
}

func (a *App) danmakuSearchBody() {
	if a.danmakuSearching.Get() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 2))).Children(func() {
			ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(ovForeground)))
			ui.Text(T("正在搜索弹幕…")).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.7))))
		})
		return
	}
	if msg := a.danmakuSearchErr.Get(); msg != "" {
		ui.Text(msg).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 179, 138, 0.95)), s.LineHeight(1.5)))
		return
	}
	if !a.danmakuSearched.Get() {
		ui.Text(T("输入片名搜索弹幕，选择一条候选即可切换弹幕来源")).Style(s.Of(
			s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.55)), s.LineHeight(1.5),
		))
		return
	}
	q, _ := a.danmakuSearchQuery()
	keyword := strings.TrimSpace(a.danmakuKeyword.Get())
	cands := a.danmakuCandidates.Get()
	infos, total, _, filterHidesAll := danmakuSearchResults(cands, q, a.danmakuOnlyEp.Get())
	if total == 0 {
		ui.Text(fmt.Sprintf(T("没有找到「%s」的弹幕，换个片名再试"), keyword)).Style(s.Of(
			s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.55)), s.LineHeight(1.5),
		))
		return
	}
	if len(infos) == 0 && filterHidesAll {
		ui.Text(fmt.Sprintf(T("「%s」没有第 %d 集的候选，可以关闭“仅第 %d 集”查看全部"), keyword, q.EpisodeNumber, q.EpisodeNumber)).Style(s.Of(
			s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.55)), s.LineHeight(1.5),
		))
		return
	}
	if len(infos) == 0 {
		ui.Text(T("没有可显示的候选")).Style(s.Of(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.55))))
		return
	}
	currentURL := ""
	if tr := a.danmakuTrack.Get(); tr != nil {
		currentURL = tr.Candidate.URL
	}
	bodyH := float32(len(infos)) * 56
	if bodyH > 168 {
		bodyH = 168
	}
	if bodyH < 52 {
		bodyH = 52
	}
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(bodyH), s.MinHeight(0), s.PaddingRight(4))).Scrollbars(false).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			for _, info := range infos {
				entry := info
				a.danmakuCandidateRow(entry, currentURL != "" && currentURL == entry.Candidate.URL)
			}
		})
	})
}

func (a *App) danmakuCandidateRow(info danmaku.CandidateInfo, current bool) {
	detail := make([]string, 0, 4)
	if current {
		detail = append(detail, T("当前使用"))
	}
	if info.Source != "" {
		detail = append(detail, info.Source)
	}
	if info.Platform != "" {
		detail = append(detail, info.Platform)
	}
	if info.ID != "" {
		detail = append(detail, "#"+info.ID)
	}
	bg := s.Transparent
	if current {
		bg = s.RGBA(255, 255, 255, 0.08)
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 8), s.Radius(10), s.Background(bg),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))).Children(func() {
				ui.Text(func() string {
					if info.Year != "" {
						return info.Title + " (" + info.Year + ")"
					}
					return info.Title
				}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(inkWhite), s.MaxLines(1), s.MinWidth(0)))
				if info.HasEpisode {
					ui.Text(fmt.Sprintf(T("第 %d 集"), info.Episode)).Style(s.Of(
						s.FontSize(11), s.TextColor(inkWhite), s.Background(s.RGBA(255, 255, 255, 0.16)),
						s.Padding(1, 6), s.Radius(999), s.NoWrap(true), s.NoShrink(true),
					))
				}
			})
			if len(detail) > 0 {
				ui.Text(strings.Join(detail, " · ")).Style(s.Of(
					s.FontSize(11.5), s.TextColor(s.RGBA(255, 255, 255, 0.55)), s.MaxLines(1), s.MinWidth(0),
				))
			}
		})
		ui.Button(T("使用")).Label(T("使用这组弹幕")).Style(s.Of(
			s.Height(28), s.PaddingX(12), s.Radius(999), s.FontSize(12), s.FontWeight(s.Medium),
			s.NoWrap(true), s.Cursor(s.CursorPointer), s.BorderWidth(0), s.Background(s.RGBA(255, 255, 255, 0.14)),
			s.TextColor(inkWhite), ui.Animate(softMotion), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.24))),
		)).OnClick(func() { a.useDanmakuCandidate(info.Candidate) })
	})
}
