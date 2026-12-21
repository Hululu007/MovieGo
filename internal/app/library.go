package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/moviego"
	"moviego/internal/store"
)

// minePage shows what belongs to the viewer: watch history and favorites,
// side by side, with the settings and config entries beside them.
func (a *App) minePage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.PaddingTop(navHeight))).Draw(a.drawSearchAurora).Children(func() {
		ui.Row().Style(s.Of(s.Padding(20, 36, 14, 36), s.Gap(12), s.Align(s.End))).Children(func() {
			ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf(T("共 %d 条观看记录"), len(a.history.Get()))
				}).Style(s.Of(
					s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted), s.MaxLines(1),
				)).ContentTransition(textMotion)
				ui.Text(T("我的")).Style(s.Of(
					s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colText), s.LineHeight(1.2),
				))
			})
			ghostAction(icSettings, T("设置")).OnClick(func() { a.openSettings() })
		})

		ui.Row().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Padding(0, 36, 22, 36), s.Gap(20), s.Align(s.Start))).Children(func() {
			// 观看记录（左）
			ui.Column().Style(s.Of(s.Grow(3), s.MinWidth(0), s.MinHeight(0), s.Gap(12))).Children(func() {
				ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Text(T("观看记录")).Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colText)))
					countPill(func() int { return len(a.history.Get()) })
					ui.Box().Style(s.Grow(1))
					ui.Show(func() bool { return len(a.history.Get()) > 0 }, func() {
						ghostAction(icTrash, T("清空历史")).OnClick(a.clearHistory)
					})
				})
				ui.Show(func() bool { return len(a.history.Get()) == 0 }, func() {
					ui.Box().Style(s.Of(s.Grow(1), s.MinHeight(200))).Children(func() {
						emptyBlock(icHistory, T("还没有观看记录"), T("播放过的影片会出现在这里，并记录上次观看的进度"), "", nil)
					})
				})
				ui.Show(func() bool { return len(a.history.Get()) > 0 }, func() {
					ui.ScrollView().Style(s.Of(s.Grow(1), s.Padding(4, 4, 12, 4), s.MinWidth(0), s.MinHeight(0))).Scrollbars(false).Children(func() {
						ui.Column().Style(s.Of(s.Gap(10))).Children(func() {
							ui.For(a.history, func(h store.HistoryItem) string { return store.HistoryKey(h.SiteKey, h.VodID) }, func(h store.HistoryItem) {
								hh := h
								a.historyRow(hh)
							})
						})
					})
				})
			})
			// 我的收藏（右）
			ui.Column().Style(s.Of(s.Grow(2), s.MinWidth(0), s.MinHeight(0), s.Gap(12))).Children(func() {
				ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Text(T("我的收藏")).Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colText)))
					countPill(func() int { return len(a.favs.Get()) })
					ui.Box().Style(s.Grow(1))
				})
				ui.Show(func() bool { return len(a.favs.Get()) == 0 }, func() {
					ui.Box().Style(s.Of(s.Grow(1), s.MinHeight(200))).Children(func() {
						emptyBlock(icHeart, T("还没有收藏"), T("在影片详情页点击「收藏」，就能在这里快速找到"), "", nil)
					})
				})
				ui.Show(func() bool { return len(a.favs.Get()) > 0 }, func() {
					ui.ScrollView().Style(s.Of(s.Grow(1), s.Padding(4, 4, 12, 4), s.MinWidth(0), s.MinHeight(0))).Scrollbars(false).Children(func() {
						ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(164))), s.Gap(18),
						)).Children(func() {
							ui.For(a.favs, func(f store.FavoriteItem) string { return store.HistoryKey(f.SiteKey, f.VodID) }, func(f store.FavoriteItem) {
								ff := f
								a.favCard(ff)
							})
						})
					})
				})
			})
		})
	})
}

// countPill is the small rounded counter next to a section heading.
func countPill(count func() int) {
	ui.Text(func() string { return fmt.Sprintf("%d", count()) }).Style(s.Of(
		s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(colMuted),
		s.Background(colPanel), s.Padding(2, 9), s.Radius(999),
		s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
	)).ContentTransition(numMotion)
}

func (a *App) historyRow(h store.HistoryItem) {
	pct := 0.0
	if h.Duration > 0 {
		pct = h.Position / h.Duration
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	ui.Row().Style(s.Of(
		s.Gap(14), s.Align(s.Center), s.Padding(10, 12), s.Radius(16), s.Background(colPanel),
		s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		s.Cursor(s.CursorPointer),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Hover(s.Y(-2), s.Scale(1.006), s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: colShadow})),
	)).OnClick(func() { a.openDetail(h.SiteKey, h.VodID, true) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(56), s.Height(80), s.Radius(10), s.Overflow(s.Clip), s.NoShrink(true),
			s.Position(s.Relative), s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: colShadow}),
		)).Children(func() {
			if posterAvailable(h.Pic) {
				posterImage(h.Pic, netimage.Options{MaxSide: 240, Placeholder: colCard, Fit: ui.Cover}).Style(s.Of(
					fillBoth, ui.Animate(softMotion), s.Hover(s.Scale(1.06)),
				))
			} else {
				ui.Box().Style(s.Of(fillBoth, s.Align(s.Center), s.Justify(s.Center))).Children(func() {
					ui.Icon(icFilm).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(colFaint)))
				})
			}
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Children(func() {
			ui.Text(h.VodName).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Wrap(true))).Children(func() {
				if h.SiteName != "" {
					searchSiteChip(h.SiteName)
				}
				if h.FlagName != "" {
					searchSiteChip(h.FlagName)
				}
				if h.EpisodeName != "" {
					ui.Text(h.EpisodeName).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colInk), s.MaxLines(1)))
				}
			})
			if h.Duration > 0 {
				ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(200), s.Height(4), s.Radius(999), s.Background(colTrack), s.Overflow(s.Clip),
					)).Children(func() {
						ui.Box().Style(s.Of(
							s.Height(s.Fill), s.Width(s.Percent(float32(pct*100))), s.Radius(999),
							s.Background(colInk),
						))
					})
					ui.Text(fmt.Sprintf(T("看到 %s / %s · %.0f%%"), formatClock(h.Position), formatClock(h.Duration), pct*100)).Style(s.Of(s.FontSize(11.5), s.TextColor(colMuted), s.NoWrap(true)))
				})
			} else if h.Position > 0 {
				ui.Text(T("上次看到 ") + formatClock(h.Position)).Style(s.Of(s.FontSize(11.5), s.TextColor(colMuted)))
			}
		})
		ui.Column().Style(s.Of(s.Align(s.End), s.Gap(8), s.NoShrink(true))).Children(func() {
			ui.Text(formatRelativeTime(h.UpdatedAt)).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.NoWrap(true)))
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
				ui.PrimaryButton(T("继续播放")).Style(s.Of(
					s.Padding(7, 14), s.Radius(999), s.FontSize(12.5), s.FontWeight(s.Semibold), s.Cursor(s.CursorPointer),
					s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: colShadow}),
					ui.Animate(softMotion),
					s.Hover(s.Y(-1), s.Scale(1.03), s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: colShadow})),
				)).OnClick(func() {
					a.openDetail(h.SiteKey, h.VodID, true)
				})
				iconButton(icTrash, T("删除记录"), func() { a.removeHistoryItem(h) })
			})
		})
	})
}

func (a *App) favCard(f store.FavoriteItem) {
	vod := moviego.VodItem{
		ID: f.VodID, Name: f.Name, Pic: f.Pic, Remarks: f.Remarks,
		Year: f.Year, Area: f.Area, TypeName: f.TypeName,
		SiteKey: f.SiteKey, SiteName: f.SiteName,
	}
	ui.Column().Style(s.Of(
		s.Gap(8), s.MinWidth(0),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Exit(s.Opacity(0), s.Scale(0.97)),
	)).Children(func() {
		ui.Box().Style(posterVisualStyle()).OnClick(func() { a.openDetail(f.SiteKey, f.VodID, false) }).Children(func() {
			posterArt(vod)
		})
		ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Start))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(f.Name).Style(s.Of(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
				meta := joinMeta(f.SiteName, f.Year)
				if meta == "" {
					meta = formatRelativeTime(f.SavedAt)
				}
				ui.Text(meta).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.MaxLines(1)))
			})
			iconButton(icTrash, T("取消收藏"), func() { a.removeFavoriteItem(f) })
		})
	})
}
