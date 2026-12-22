package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/doubanmeta"
	"moviego/internal/moviego"
	"moviego/internal/store"
	"moviego/internal/tmdb"
)

const (
	heroHeight   = 620
	heroInterval = 8 * time.Second
	railGutter   = 48
	railGap      = 16
	// railCardWidth and resumeCardWidth are the widths the rails aim at; the
	// reference divides the rail into whole columns of about these widths.
	railCardWidth   = 156
	resumeCardWidth = 224
)

// homePage is the landing page: the Douban billboard behind a full-bleed
// hero, then what the viewer was watching and what is hot.
func (a *App) homePage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0))).Draw(a.drawSearchAurora).Children(func() {
		ui.ScrollView().TrackScroll(a.homeScroll).Style(s.Of(fillBoth, s.MinWidth(0))).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Of(s.MinWidth(0))).Children(func() {
				a.hero()
				ui.Column().Style(s.Of(s.Padding(30, railGutter, 48, railGutter), s.Gap(30), s.MinWidth(0))).Children(func() {
					a.continueSection()
					a.feedSection(T("热播电影"), a.hotMovies, []string{"电影"})
					a.feedSection(T("热播剧集"), a.hotTV, []string{"电视剧", "连续剧", "剧集"})
					a.feedSection(T("热播综艺"), a.hotShows, []string{"综艺"})
					a.feedSection(T("热播动漫"), a.hotAnime, []string{"动漫", "动画", "番剧"})
				})
			})
		})
	})
}

// --- hero -------------------------------------------------------------------

func (a *App) hero() {
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(heroHeight), s.Overflow(s.Clip),
		s.Position(s.Relative), s.Background(ovInk),
	)).Children(func() {
		ui.Show(func() bool { return len(a.heroItems.Get()) > 0 }, func() {
			ui.DynamicOn(a.heroIndex.Get, func(i int) { a.heroSlide(i) })
		})
		ui.Show(func() bool { return len(a.heroItems.Get()) == 0 }, func() {
			a.heroPlaceholder()
		})
	})
}

func (a *App) heroSlide(i int) {
	// The DynamicOn callback is untracked by design: the items were already
	// on screen when the index changed, and the Show binding handles the
	// empty-to-filled transition.
	items := a.heroItems.Peek()
	if len(items) == 0 {
		return
	}
	if i < 0 || i >= len(items) {
		i = 0
	}
	item := items[i]

	ui.Box().Style(s.Of(
		absFill, s.Position(s.Absolute), s.Overflow(s.Clip),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Scale(1.03)),
	)).Children(func() {
		a.heroSlideBody(items, i, item)
	})
}

func (a *App) heroSlideBody(items []doubanmeta.Subject, i int, item doubanmeta.Subject) {
	// The artwork follows the TMDB backdrop and the Douban still as they
	// stream in for this slide. Key the rebuild on the artwork itself so
	// updates for other slides in the shared maps do not remake this image.
	// Do not put an enter/scale animation here: each artwork update would
	// replay it and make the hero pulse several times during startup. The
	// slide container already animates when the slide changes.
	ui.DynamicOn(func() string {
		art := a.heroTMDB.Get()[item.ID]
		if art == "" {
			art = a.heroStills.Get()[item.ID]
		}
		if art == "" {
			art = doubanmeta.HighResPoster(item.Cover)
		}
		return art
	}, func(art string) {
		if art != "" {
			posterImage(art, netimage.Options{MaxSide: 2400, Placeholder: ovInk, Fit: ui.Cover}).Style(s.Of(
				absFill,
			))
		} else {
			heroScrims()
		}
	})

	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Left(railGutter), s.Bottom(52), s.Width(600), s.MaxWidth(600), s.Gap(10),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(16)),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Text(T("今日焦点")).Style(s.Of(
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(style.Hex("#9EC1FF")),
				s.LetterSpacing(1.7),
				ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
			))
			ui.Text(T("来自 豆瓣热播")).Style(s.Of(
				s.FontSize(12), s.TextColor(style.Hex("#C9D1DC")), s.MaxLines(1),
				ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
			))
		})
		ui.Text(item.Title).Style(s.Of(
			s.FontSize(40), s.FontWeight(s.Bold), s.TextColor(ovForeground),
			s.MaxLines(1), s.LineHeight(1.15),
			ui.TextShadow(0, 2, 10, s.RGBA(11, 12, 15, 0.72)),
		))
		// The facts, rating and synopsis follow the Douban detail and the
		// intro as they stream in for this slide.
		ui.Dynamic(func() {
			detail := a.heroDetails.Get()[item.ID]
			if facts := heroFacts(item, detail); len(facts) > 0 {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true))).Children(func() {
					for fi, fact := range facts {
						if fi > 0 {
							ui.Box().Style(s.Of(
								s.Width(3), s.Height(3), s.Radius(2), s.Background(s.RGBA(255, 255, 255, 0.55)),
							))
						}
						ui.Text(fact).Style(s.Of(
							s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(style.Hex("#E6EBF2")), s.NoWrap(true),
							ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
						))
					}
				})
			}
			if score, ok := heroRating(item, detail); ok {
				ui.Row().Style(s.Of(
					s.Padding(4, 9), s.Radius(999), s.Background(ovStar), s.Gap(4),
					s.Align(s.Center), s.NoShrink(true), s.AlignSelf(s.Start),
				)).Children(func() {
					ui.Icon(icStar).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(ovInk)))
					ui.Text(T("评分")).Style(s.Of(s.FontSize(12), s.TextColor(ovInk)))
					ui.Text(fmt.Sprintf("%.1f", score)).Style(s.Of(
						s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(ovInk),
					))
				})
			}
			intro := ""
			if detail != nil {
				intro = detail.Overview
			}
			if intro == "" {
				intro = a.heroIntros.Get()[item.ID]
			}
			if intro != "" {
				ui.Text(intro).Style(s.Of(
					s.FontSize(14), s.TextColor(style.Hex("#DDE3EC")),
					s.MaxLines(2), s.LineHeight(1.6), s.MaxWidth(580),
					ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
				))
			}
		})
		ui.Row().Style(s.Of(s.MarginTop(4))).Children(func() {
			a.heroSearchButton(item.Title)
		})
	})

	ui.Row().Style(s.Of(
		s.Position(s.Absolute), s.Right(railGutter), s.Bottom(56), s.Gap(8), s.Align(s.Center),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
			for idx := range items {
				at := idx
				ui.Box().Style(s.Of(
					s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					ui.Animate(softMotion),
					s.Width(func() s.Length {
						if a.heroIndex.Get() == at {
							return 56
						}
						return 28
					}),
				)).OnClick(func() { a.heroIndex.Set(at) }).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Height(4), s.Radius(999),
						ui.Animate(softMotion),
						s.Background(func() s.Color {
							if a.heroIndex.Get() == at {
								return ovForeground
							}
							return ovTrack
						}),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.5))),
					))
				})
			}
		})
		ui.Text(fmt.Sprintf("%d / %d", i+1, len(items))).Style(s.Of(
			s.FontSize(12), s.TextColor(style.Hex("#D5DCE6")), s.NoWrap(true),
			ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
		))
	})
}

// heroScrims darkens the artwork so the copy and the navigation stay legible,
// then melts the bottom of the hero into the page.
func heroScrims() {
	ui.Box().Style(s.Of(absFill, ui.GradientFill(ui.LinearGradient{
		From: s.RGBA(11, 12, 15, 0.68), To: s.Transparent, Angle: 90, Start: 0, End: 0.6,
	})))
	ui.Box().Style(s.Of(absFill, ui.GradientFill(ui.LinearGradient{
		From: s.RGBA(11, 12, 15, 0.76), To: s.Transparent, Angle: 180, Start: 0, End: 0.19,
	})))
	ui.Box().Style(s.Of(absFill, ui.GradientFill(ui.LinearGradient{
		From: s.Transparent, To: style.Hex("#0B0C0F"), Angle: 180, Start: 0.44, End: 0.96,
	})))
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(20),
		ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: colBg, Angle: 180}),
	))
}

func heroMeta(item doubanmeta.Subject) string {
	if item.Note != "" {
		return item.Note
	}
	return item.Year
}

// heroRating prefers the full Douban detail score over the collection summary.
func heroRating(item doubanmeta.Subject, detail *doubanmeta.Detail) (float64, bool) {
	if detail != nil && detail.HasRating && detail.Rating > 0 {
		return detail.Rating, true
	}
	if item.HasRating && item.Rating > 0 {
		return item.Rating, true
	}
	return 0, false
}

// heroFacts lists year, country, genres and language like the detail page.
func heroFacts(item doubanmeta.Subject, detail *doubanmeta.Detail) []string {
	if detail != nil {
		var facts []string
		add := func(v string) {
			if v = strings.TrimSpace(v); v != "" {
				facts = append(facts, v)
			}
		}
		year := detail.Year
		if year == "" {
			year = item.Year
		}
		add(year)
		add(strings.Join(detail.Countries, " / "))
		add(strings.Join(detail.Genres, " · "))
		add(strings.Join(detail.Languages, " / "))
		if len(facts) > 0 {
			return facts
		}
	}
	if meta := heroMeta(item); meta != "" {
		return []string{meta}
	}
	return nil
}

func (a *App) heroSearchButton(title string) {
	ui.Button("").Label(T("搜索片源")).Style(s.Of(
		s.Height(46), s.PaddingX(26), s.Radius(999), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(ovForeground), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.35)}),
		ui.Animate(softMotion),
		s.Hover(s.Background(inkWhite), s.Y(-2), s.Scale(1.02)),
	)).OnClick(func() { a.searchByTitle(title) }).Children(func() {
		ui.Icon(icSearch).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ovInk)))
		ui.Text(T("搜索片源")).Style(s.Of(
			s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(ovInk), s.NoWrap(true),
		))
	})
}

// heroPlaceholder is the hero before the billboard arrives, and the welcome
// screen while no config is imported.
func (a *App) heroPlaceholder() {
	ui.Box().Style(s.Of(absFill, ui.GradientFill(ui.LinearGradient{
		From: style.Hex("#121419"), To: style.Hex("#2C313B"), Angle: 45,
	})))
	heroScrims()
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Left(railGutter), s.Bottom(56), s.Width(560), s.MaxWidth(560), s.Gap(12),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(16)),
	)).Children(func() {
		ui.Text(T("今日焦点")).Style(s.Of(
			s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(style.Hex("#9EC1FF")), s.LetterSpacing(1.7),
		))
		ui.Text(T("欢迎使用 MovieGo")).Style(s.Of(
			s.FontSize(40), s.FontWeight(s.Bold), s.TextColor(ovForeground), s.MaxLines(1),
		))
		ui.Text(T("导入一个 TVBox 配置即可开始。支持远程链接、本地文件、Base64、图片隐写与加密配置，多仓配置会提示选择仓库。")).Style(s.Of(
			s.FontSize(14), s.TextColor(style.Hex("#B4BCC8")), s.LineHeight(1.6), s.MaxLines(2),
		))
		ui.Row().Style(s.Of(s.MarginTop(8))).Children(func() {
			ui.Button("").Label(T("导入配置")).Style(s.Of(
				s.Height(46), s.PaddingX(26), s.Radius(999), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
				s.Background(ovForeground), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.35)}),
				ui.Animate(softMotion),
				s.Hover(s.Background(inkWhite), s.Y(-2), s.Scale(1.02)),
			)).OnClick(a.openConfigManagement).Children(func() {
				ui.Icon(icLink).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ovInk)))
				ui.Text(T("导入配置")).Style(s.Of(
					s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(ovInk), s.NoWrap(true),
				))
			})
		})
	})
}

// --- sections ---------------------------------------------------------------

func (a *App) continueSection() {
	scroll := ui.NewScrollState()
	drag := newHorizontalDrag(scroll)
	ui.Column().Style(s.Of(s.Gap(4), s.MinWidth(0))).Children(func() {
		sectionHeader(T("继续观看"), T("查看全部"), func() {
			a.navigate(routeMine)
		})
		ui.Show(func() bool { return len(a.history.Get()) == 0 }, func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.PaddingY(12))).Children(func() {
				ui.Icon(icHistory).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(colFaint)))
				ui.Text(T("暂无可继续观看的影片")).Style(s.Of(s.FontSize(14), s.TextColor(colMuted)))
			})
		})
		ui.Show(func() bool { return len(a.history.Get()) > 0 }, func() {
			ui.Row().TrackScroll(scroll).Style(s.Of(s.Overflow(s.ScrollX), s.Gap(railGap), s.PaddingY(8), s.MinWidth(0))).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
				ui.Dynamic(func() {
					items := a.history.Get()
					if len(items) > 12 {
						items = items[:12]
					}
					for _, h := range items {
						a.continueCard(h, drag)
					}
				})
			})
		})
	})
}

// continueCard is a 16:9 card of a title the viewer left part-way.
func (a *App) continueCard(h store.HistoryItem, drag *horizontalDrag) {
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
	card := ui.Column().Style(s.Of(
		s.Width(resumeCardWidth), s.NoShrink(true), s.Gap(8), s.Cursor(s.CursorPointer),
		// Scale from the left edge so the title of the first card in the rail
		// does not poke past the section's left margin on hover.
		s.Origin(0, 0.5),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Hover(s.Y(-6), s.Scale(1.03)),
	))
	drag.bind(card, func() { a.openDetail(h.SiteKey, h.VodID, true) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.AspectRatio(16.0/9.0), s.Radius(12), s.Overflow(s.Clip),
			s.Position(s.Relative), s.Background(colCard),
			s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: colShadow}),
			s.Hover(s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Color: colShadow})),
		)).Children(func() {
			ui.Dynamic(func() {
				art := a.historyArtwork(h)
				if art == "" {
					art = h.Pic
				}
				if posterAvailable(art) {
					posterImage(art, netimage.Options{MaxSide: 640, Placeholder: colCard, Fit: ui.Cover}).Style(s.Of(
						absFill, ui.Animate(softMotion), s.Hover(s.Scale(1.05)),
					))
				}
			})
			if h.Duration > 0 {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(4), s.Background(ovTrack),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Height(s.Fill), s.Width(s.Percent(float32(pct*100))), s.Radius(999), s.Background(colInk),
					))
				})
			}
		})
		ui.Text(h.VodName).Style(s.Of(
			s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1),
		))
		ui.Text(continueMeta(h)).Style(s.Of(s.FontSize(12), s.TextColor(colFaint), s.MaxLines(1)))
	})
}

// continueMeta is the line under a resume card: the episode, and how much of
// it is left.
func continueMeta(h store.HistoryItem) string {
	parts := make([]string, 0, 2)
	if h.EpisodeName != "" {
		parts = append(parts, h.EpisodeName)
	}
	switch {
	case h.Duration <= 0 && h.Position <= 0:
		parts = append(parts, T("未开始"))
	case h.Duration > 0:
		left := h.Duration - h.Position
		if left < 60 {
			parts = append(parts, T("即将看完"))
		} else {
			parts = append(parts, fmt.Sprintf(T("剩 %d 分钟"), int(left/60)))
		}
	default:
		parts = append(parts, T("已看 ")+formatClock(h.Position))
	}
	return joinMeta(parts...)
}

// feedSection is one rail of Douban subjects that the pointer drags sideways.
func (a *App) feedSection(title string, items *ui.Signal[[]doubanmeta.Subject], categoryKeywords []string) {
	scroll := ui.NewScrollState()
	drag := newHorizontalDrag(scroll)
	ui.Column().Style(s.Of(s.Gap(4), s.MinWidth(0))).Children(func() {
		sectionHeader(title, T("查看全部"), func() { a.openHotCategory(categoryKeywords) })
		ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
			ui.Show(a.feedsLoading, func() {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.PaddingY(4))).Children(func() {
					catLoader(catHomeGIF, 40)
					ui.Text(T("正在加载…")).Style(s.Of(s.FontSize(14), s.TextColor(colMuted)))
				})
			}, func() {
				ui.Text(T("暂无内容")).Style(s.Of(s.FontSize(14), s.TextColor(colMuted), s.PaddingY(12)))
			})
		})
		ui.Show(func() bool { return len(items.Get()) > 0 }, func() {
			ui.Row().TrackScroll(scroll).Style(s.Of(s.Overflow(s.ScrollX), s.Gap(railGap), s.PaddingY(8), s.MinWidth(0))).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
				ui.For(items, func(item doubanmeta.Subject) string { return item.ID + "|" + item.Title }, func(item doubanmeta.Subject) {
					a.subjectCard(item, drag)
				})
			})
		})
	})
}

func (a *App) subjectCard(item doubanmeta.Subject, drag *horizontalDrag) {
	title := item.Title
	meta := item.Note
	if meta == "" {
		meta = item.Year
	}
	flipped := ui.NewSignal(false)
	card := ui.Column().Style(s.Of(
		s.Width(railCardWidth), s.NoShrink(true), s.Gap(8), s.Cursor(s.CursorPointer),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
	)).OnHover(func(in bool) {
		flipped.Set(in)
		if in {
			a.loadCardIntro(item.ID, func(ctx context.Context) string {
				return a.metaIntroByTitle(ctx, title, item.Year, "")
			})
		}
	})
	drag.bind(card, func() { a.searchByTitle(title) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.AspectRatio(5.0/8.0), s.Radius(12), s.Overflow(s.Clip),
			s.Position(s.Relative),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: colShadow}),
			s.Hover(s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Color: colShadow})),
			ui.Animate(flipMotion),
		)).Children(func() {
			flipFaces(12, flipped,
				func() {
					posterImage(doubanmeta.HighResPoster(item.Cover), netimage.Options{
						MaxSide: 420, Placeholder: colCard, Fit: ui.Cover,
					}).Style(absFill)
					if item.HasRating && item.Rating > 0 {
						ratingChip(fmt.Sprintf("%.1f", item.Rating))
					}
				},
				func() { a.subjectSynopsisFace(item, meta) },
			)
		})
		ui.Text(item.Title).Style(s.Of(
			s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1),
		))
		if meta != "" {
			ui.Text(meta).Style(s.Of(s.FontSize(12), s.TextColor(colFaint), s.MaxLines(1)))
		}
	})
}

// subjectSynopsisFace is the back of a rail card: its title, meta line and
// the Douban synopsis loaded when the card first turns.
func (a *App) subjectSynopsisFace(item doubanmeta.Subject, meta string) {
	synopsisFace(item.Title, meta, func() string {
		intro, ok := a.cardIntros.Get()[item.ID]
		if !ok {
			return T("正在加载简介…")
		}
		if intro == "" {
			return T("暂无简介")
		}
		return intro
	})
}

// ratingChip is the score badge in the corner of a poster.
func ratingChip(score string) {
	ui.Row().Style(s.Of(
		s.Position(s.Absolute), s.Top(8), s.Right(8), s.Padding(3, 8), s.Radius(999),
		s.Background(ovChip), s.Gap(3), s.Align(s.Center),
	)).Children(func() {
		ui.Icon(icStar).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(ovStar)))
		ui.Text(score).Style(s.Of(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(ovForeground), s.NoWrap(true)))
	})
}

func sectionHeader(title, more string, onMore func()) {
	ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(12))).Children(func() {
		ui.Text(title).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(1)))
		ui.Box().Style(s.Grow(1))
		if more != "" && onMore != nil {
			ui.Row().Style(s.Of(
				s.Gap(2), s.Align(s.Center), s.Cursor(s.CursorPointer),
				s.Padding(6, 12, 6, 10), s.Radius(999),
				ui.Animate(softMotion),
				s.Hover(s.Background(colPanel), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow})),
			)).OnClick(onMore).Children(func() {
				ui.Text(more).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colMuted)))
				ui.Icon(icNext).Style(s.Of(
					s.Width(15), s.Height(15), s.TextColor(colMuted),
					ui.Animate(softMotion), s.Hover(s.X(2), s.TextColor(colInk)),
				))
			})
		}
	})
}

// --- data -------------------------------------------------------------------

// historyArtKey identifies the artwork of one history entry.
func historyArtKey(h store.HistoryItem) string {
	return h.SiteKey + "\x00" + h.VodID + "\x00" + fmt.Sprintf("%d", h.EpisodeIndex)
}

// historyArtwork returns the TMDB still cached for a history entry.
func (a *App) historyArtwork(h store.HistoryItem) string {
	m := a.historyArt.Get()
	if m == nil {
		return ""
	}
	return m[historyArtKey(h)]
}

// ensureHistoryArtworks asks TMDB for the episode still of every history
// entry that does not have one yet.
func (a *App) ensureHistoryArtworks() {
	if a.tmdb == nil || !a.tmdb.Enabled() || a.ctx == nil {
		return
	}
	items := a.history.Peek()
	if len(items) == 0 {
		return
	}
	known := a.historyArt.Peek()
	for _, h := range items {
		if strings.TrimSpace(h.VodName) == "" {
			continue
		}
		key := historyArtKey(h)
		if _, ok := known[key]; ok || a.historyArtBusy[key] {
			continue
		}
		a.historyArtBusy[key] = true
		item := h
		go a.loadHistoryArtwork(key, item)
	}
}

func (a *App) loadHistoryArtwork(key string, h store.HistoryItem) {
	c := a.ctx
	if c == nil {
		return
	}
	art := ""
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	td, err := a.tmdb.Lookup(ctx, tmdb.Query{Title: h.VodName})
	cancel()
	if err == nil && td != nil {
		if len(td.Episodes) > 0 {
			number, _, _ := sourceEpisodeMatch(td, h.EpisodeName, h.VodName, h.EpisodeIndex)
			if ep, ok := td.Episodes[number]; ok && ep.Still != "" {
				art = ep.Still
			}
		}
		if art == "" {
			art = td.Backdrop
		}
	}
	c.Post(func() {
		delete(a.historyArtBusy, key)
		a.historyArt.Update(func(m map[string]string) map[string]string {
			next := make(map[string]string, len(m)+1)
			for k, v := range m {
				next[k] = v
			}
			next[key] = art
			return next
		})
	})
}

// openHotCategory jumps to the catalog at the category matching a home rail.
func (a *App) openHotCategory(keywords []string) {
	a.navigate(routeCatalog)
	if cat, ok := matchCatalogCategory(a.cats.Peek(), keywords); ok {
		a.selectCategory(cat)
	}
}

func matchCatalogCategory(cats []moviego.Category, keywords []string) (moviego.Category, bool) {
	for _, kw := range keywords {
		for _, c := range cats {
			if strings.TrimSpace(c.Name) == kw {
				return c, true
			}
		}
	}
	for _, kw := range keywords {
		for _, c := range cats {
			name := strings.TrimSpace(c.Name)
			if name == "" || strings.Contains(name, "解说") {
				continue
			}
			if strings.Contains(name, kw) {
				return c, true
			}
		}
	}
	return moviego.Category{}, false
}

// loadHomeFeeds fills the home page from Douban: the billboard behind the
// hero and the hot movie, series, variety and anime rails.
func (a *App) loadHomeFeeds() {
	a.feedsOnce.Do(func() {
		c := a.ctx
		if c == nil || a.meta == nil {
			return
		}
		a.feedsLoading.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			var hero, movies, series, shows, anime, domestic []doubanmeta.Subject
			var wg sync.WaitGroup
			load := func(name string, count int, dst *[]doubanmeta.Subject) {
				defer wg.Done()
				items, _, err := a.meta.Collection(ctx, name, 0, count)
				if err != nil {
					return
				}
				*dst = items
			}
			wg.Add(6)
			go load(doubanmeta.CollectionMovieShowing, 10, &hero)
			go load(doubanmeta.CollectionMovieHot, 24, &movies)
			go load(doubanmeta.CollectionTVHot, 24, &series)
			go load(doubanmeta.CollectionShowHot, 24, &shows)
			go load(doubanmeta.CollectionTVAnimation, 24, &anime)
			go load(doubanmeta.CollectionTVDomestic, 24, &domestic)
			wg.Wait()
			c.Post(func() {
				a.heroItems.Set(hero)
				a.hotMovies.Set(movies)
				a.hotTV.Set(series)
				a.hotShows.Set(shows)
				a.hotAnime.Set(anime)
				var titles []string
				seen := map[string]bool{}
				for _, it := range domestic {
					t := strings.TrimSpace(it.Title)
					if t != "" && !seen[t] {
						seen[t] = true
						titles = append(titles, t)
					}
				}
				a.hotSearch.Set(titles)
				a.heroIndex.Set(0)
				a.feedsLoading.Set(false)
			})

			sem := make(chan struct{}, 4)
			for _, item := range hero {
				it := item
				wg.Add(1)
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					still := a.meta.Still(ctx, it.ID)
					detail := a.meta.DetailByID(ctx, it.ID)
					intro := ""
					if detail != nil {
						intro = detail.Overview
					}
					var backdrop, tmdbOverview string
					if a.tmdb != nil && a.tmdb.Enabled() {
						tctx, tcancel := context.WithTimeout(ctx, 12*time.Second)
						td, err := a.tmdb.Lookup(tctx, tmdb.Query{Title: it.Title, Year: it.Year})
						tcancel()
						if err == nil && td != nil {
							backdrop = td.Backdrop
							tmdbOverview = strings.TrimSpace(td.Overview)
						}
					}
					if intro == "" {
						intro = tmdbOverview
					}
					if still == "" && detail == nil && intro == "" && backdrop == "" {
						return
					}
					c.Post(func() {
						if detail != nil {
							a.heroDetails.Update(func(m map[string]*doubanmeta.Detail) map[string]*doubanmeta.Detail {
								next := make(map[string]*doubanmeta.Detail, len(m)+1)
								for k, v := range m {
									next[k] = v
								}
								next[it.ID] = detail
								return next
							})
						}
						if backdrop != "" {
							a.heroTMDB.Update(func(m map[string]string) map[string]string {
								next := make(map[string]string, len(m)+1)
								for k, v := range m {
									next[k] = v
								}
								next[it.ID] = backdrop
								return next
							})
						}
						if still != "" {
							a.heroStills.Update(func(m map[string]string) map[string]string {
								next := make(map[string]string, len(m)+1)
								for k, v := range m {
									next[k] = v
								}
								next[it.ID] = still
								return next
							})
						}
						if intro != "" {
							a.heroIntros.Update(func(m map[string]string) map[string]string {
								next := make(map[string]string, len(m)+1)
								for k, v := range m {
									next[k] = v
								}
								next[it.ID] = intro
								return next
							})
						}
					})
				}()
			}
			wg.Wait()
		}()
	})
}

// startHeroTimer advances the hero while the home page shows it.
func (a *App) startHeroTimer() {
	c := a.ctx
	if c == nil {
		return
	}
	c.After(heroInterval, func() {
		if a.route.Peek() == routeHome && !a.heroPaused.Peek() && !a.playerOpen.Peek() {
			if n := len(a.heroItems.Peek()); n > 1 {
				a.heroIndex.Set((a.heroIndex.Peek() + 1) % n)
			}
		}
		a.startHeroTimer()
	})
}
