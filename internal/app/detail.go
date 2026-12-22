package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
	detailHeroHeight   = 540
	detailTabHeight    = 41
	detailSectionCount = 4
	episodeCardWidth   = 200
)

func detailTabLabels() []string {
	return []string{T("选集"), T("演职员"), T("短评"), T("相似推荐")}
}

func (a *App) detailPage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0))).Draw(a.drawSearchAurora).Children(func() {
		ui.Show(func() bool {
			d := a.detail.Get()
			return d != nil && (d.Loading || (d.Waiting && d.Detail != nil))
		}, func() {
			catLoadingBlock(catDetailGIF, T("正在加载影片详情…"))
		})
		ui.Show(func() bool {
			d := a.detail.Get()
			return d != nil && !d.Loading && !d.Waiting && d.Error != "" && d.Detail == nil
		}, func() {
			msg := T("加载失败")
			if d := a.detail.Peek(); d != nil && d.Error != "" {
				msg = d.Error
			}
			errorBlock(msg, T("重试"), a.retryDetail)
		})
		ui.Show(func() bool {
			d := a.detail.Get()
			return d != nil && !d.Loading && !d.Waiting && d.Detail != nil
		}, func() {
			if d := a.detail.Peek(); d != nil && d.Detail != nil {
				a.detailBody(d)
			}
		})
	})
}

func (a *App) detailBody(d *detailState) {
	ui.ScrollView().TrackScroll(a.detailScroll).Style(s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))).Scrollbars(false).Children(func() {
		ui.Column().Style(s.Of(s.MinWidth(0))).Children(func() {
			a.detailHero(d)
			// The tab bar spans the full width so its stuck background meets
			// the window edges; the sections below keep the rail gutter.
			a.detailTabBar()
			ui.Column().Style(s.Of(
				s.Padding(0, railGutter, 48, railGutter), s.MinWidth(0),
			)).Children(func() {
				a.detailSection(0, func() { a.episodesTab(d) })
				a.detailSection(1, func() { a.castTab(d) })
				a.detailSection(2, func() { a.commentsTab() })
				a.detailSection(3, func() { a.recommendationsTab(d) })
			})
		})
	})
}

// detailSection renders one anchored block of the continuous detail page and
// remembers its measured height so the tab bar can follow scrolling and
// scroll to it on click.
func (a *App) detailSection(idx int, body func()) {
	el := ui.Column().Style(s.Of(s.MinWidth(0))).Children(body)
	if idx >= 0 && idx < len(a.detailSectionSizes) {
		a.detailSectionSizes[idx] = el.Size()
	}
}

func (a *App) detailSectionOffsets() [detailSectionCount]float32 {
	var off [detailSectionCount]float32
	y := float32(detailHeroHeight + detailTabHeight)
	for i := range off {
		off[i] = y
		if r := a.detailSectionSizes[i]; r != nil {
			if sz := r.Get(); sz.Height > 0 {
				y += sz.Height
			}
		}
	}
	return off
}

// detailActiveSection is the tab whose section has scrolled under the
// sticky tab bar.
func (a *App) detailActiveSection() int {
	if a.detailScroll == nil {
		return 0
	}
	offs := a.detailSectionOffsets()
	y := a.detailScroll.Y() + navHeight + detailTabHeight + 8
	active := 0
	for i, top := range offs {
		if top > 0 && top <= y {
			active = i
		}
	}
	if maxY := a.detailScroll.MaxY(); maxY > 0 && a.detailScroll.Y() >= maxY-1 {
		for i := len(a.detailSectionSizes) - 1; i >= 0; i-- {
			if r := a.detailSectionSizes[i]; r != nil && r.Get().Height > 0 {
				return i
			}
		}
	}
	return active
}

// scrollToDetailSection smooth-scrolls the page until section idx sits just
// below the sticky tab bar.
func (a *App) scrollToDetailSection(idx int) {
	if a.detailScroll == nil || idx < 0 || idx >= len(a.detailSectionSizes) {
		return
	}
	offs := a.detailSectionOffsets()
	target := offs[idx] - float32(navHeight+detailTabHeight)
	if target < 0 {
		target = 0
	}
	if maxY := a.detailScroll.MaxY(); maxY > 0 && target > maxY {
		target = maxY
	}
	if a.detailScroll.Y() == target {
		return
	}
	a.detailScroll.ScrollTo(0, target, ui.Smooth)
}

// --- hero -------------------------------------------------------------------

func (a *App) detailHero(d *detailState) {
	item := d.Detail.Item
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(detailHeroHeight), s.Overflow(s.Clip),
		s.Position(s.Relative), s.Background(ovInk),
	)).Children(func() {
		ui.Dynamic(func() {
			art := a.detailBackdrop.Get()
			if art == "" && posterAvailable(item.Pic) {
				art = item.Pic
			}
			if art != "" {
				posterImage(art, netimage.Options{MaxSide: 2400, Placeholder: ovInk, Fit: ui.Cover}).Style(absFill)
			}
		})
		// TMDB backdrops stay clean and bright like the reference client; the
		// dark scrims are kept only for poster fallbacks that need legibility.
		if d.TMDB == nil || d.TMDB.Backdrop == "" {
			heroScrims()
		}

		// Small poster card pinned to the bottom-right of the hero.
		ui.Column().Style(s.Of(
			s.Position(s.Absolute), s.Left(railGutter), s.Right(railGutter), s.Bottom(24), s.Gap(8), s.ZIndex(2),
			ui.Animate(cardMotion),
			s.Enter(s.Opacity(0), s.Y(16)),
		)).Children(func() {
			ui.Dynamic(func() {
				logo := ""
				if cur := a.detail.Get(); cur != nil && cur.TMDB != nil {
					logo = cur.TMDB.Logo
				}
				if logo != "" && posterAvailable(logo) {
					posterLogo(logo, 500).Style(s.Of(s.Height(92), s.Width(360), s.AlignSelf(s.Start)))
					return
				}
				ui.Text(item.Name).Style(s.Of(
					s.FontSize(46), s.FontWeight(s.Bold), s.TextColor(ovForeground),
					s.MaxLines(2), s.LineHeight(1.15),
					ui.TextShadow(0, 2, 10, s.RGBA(11, 12, 15, 0.72)),
				))
			})

			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true))).Children(func() {
				facts := []string{item.Year, item.Area, item.TypeName, item.Lang}
				for _, fact := range facts {
					fact = strings.TrimSpace(fact)
					if fact == "" {
						continue
					}
					ui.Text(fact).Style(s.Of(
						s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(ovForeground), s.NoWrap(true),
						ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
					))
					ui.Box().Style(s.Of(s.Width(3), s.Height(3), s.Radius(2), s.Background(s.RGBA(255, 255, 255, 0.45))))
				}
				if remarksVisible(item.Remarks) {
					ui.Row().Style(s.Of(
						s.Height(24), s.PaddingX(9), s.Radius(999), s.Background(ovChip),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					)).Children(func() {
						ui.Text(item.Remarks).Style(s.Of(
							s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(ovForeground),
							s.NoWrap(true), s.LineHeight(1), s.Y(-1.5),
						))
					})
				}
			})

			if score := detailHeroScore(d); score != "" {
				ui.Row().Style(s.Of(
					s.Padding(4, 8), s.Radius(999), s.Background(ovStar), s.Gap(4),
					s.Align(s.Center), s.NoShrink(true), s.AlignSelf(s.Start),
				)).Children(func() {
					ui.Icon(icStar).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(ovInk)))
					ui.Text(T("评分")).Style(s.Of(s.FontSize(12), s.TextColor(ovInk)))
					ui.Text(score).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(ovInk)))
				})
			}

			content := detailSynopsis(d)
			if content == "" {
				content = T("暂无详细简介。")
			}
			// Hide the expand button when the synopsis already fits in full.
			showToggle := !detailSynopsisFits(content, detailSynopsisButtonWidth())
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.End), s.MaxWidth(520))).Children(func() {
				ui.Text(content).Style(s.Of(
					s.FontSize(14), s.TextColor(ovForeground), s.LineHeight(1.55),
					s.Grow(1), s.MinWidth(0),
					ui.TextShadow(0, 2, 8, s.RGBA(11, 12, 15, 0.72)),
					s.Dynamic(func() s.Attr {
						if a.detailExpanded.Get() {
							return s.Of(s.MaxLines(12))
						}
						return s.Of(s.MaxLines(2))
					}),
				))
				ui.Show(func() bool { return showToggle || a.detailExpanded.Get() }, func() {
					ui.Button("").Label(T("展开")).Style(s.Of(
						s.MinWidth(32), s.Height(32), s.PaddingX(12), s.Radius(999), s.Background(ovChip),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
						ui.Animate(softMotion),
						s.Hover(s.Background(ovFillHover), s.Scale(1.04)),
					)).OnClick(func() { a.detailExpanded.Set(!a.detailExpanded.Peek()) }).Children(func() {
						ui.Text(func() string {
							if a.detailExpanded.Get() {
								return T("收起")
							}
							return T("展开")
						}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(ovForeground), s.NoWrap(true)))
					})
				})
			})

			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.MarginTop(4))).Children(func() {
				a.detailPlayButton()
				a.detailRoundButton(func() *ui.SVG {
					if a.isFavorite(d.Site.Key, item.ID) {
						return icHeartOn
					}
					return icHeart
				}, T("收藏影片"), a.toggleFavorite)
			})
		})
	})
}

func (a *App) detailPlayButton() {
	label := func() string {
		h := a.detailHistory.Get()
		if h != nil && h.Duration > 0 && h.Position > 8 {
			if h.EpisodeName != "" {
				return T("继续播放 · ") + h.EpisodeName
			}
			return T("继续播放")
		}
		return T("播放")
	}
	ui.Button("").Label(label).Style(s.Of(
		s.MinHeight(46), s.PaddingX(26), s.Radius(999), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(ovForeground), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.35)}),
		ui.Animate(softMotion),
		s.Hover(s.Background(inkWhite), s.Y(-2), s.Scale(1.02)),
	)).OnClick(func() { a.playSelected(true) }).Children(func() {
		ui.Icon(icPlay).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ovInk)))
		ui.Text(label).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(ovInk), s.NoWrap(true)))
	})
}

func (a *App) detailRoundButton[V ui.SVGValue](icon V, label string, onClick func()) {
	ui.Button("").Label(label).Style(s.Of(
		s.Width(46), s.Height(46), s.Padding(0), s.Radius(999),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(ovFill), s.BorderWidth(1), s.BorderColor(ovLine),
		ui.Animate(softMotion),
		s.Hover(s.Background(ovFillHover), s.Scale(1.06)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ovForeground)))
	})
}

// isPlaceholderSynopsis reports site intros that carry no real synopsis, so
// metadata from TMDB or Douban can replace them.
func isPlaceholderSynopsis(s string) bool {
	v := strings.TrimSpace(s)
	if v == "" {
		return true
	}
	v = strings.Trim(v, "。.!！…-—_ ")
	switch strings.ToLower(v) {
	case "内详", "详情", "暂无", "暂无简介", "暂无详细简介", "无", "无简介", "n/a", "null", "none":
		return true
	}
	return false
}

// detailSynopsis picks the synopsis like the reference client: TMDB overview
// first, then Douban, then the site's own text when it is not a placeholder.
func detailSynopsis(d *detailState) string {
	if d == nil || d.Detail == nil {
		return ""
	}
	if d.TMDB != nil {
		if v := strings.TrimSpace(d.TMDB.Overview); v != "" && !isPlaceholderSynopsis(v) {
			return v
		}
	}
	if d.Meta != nil {
		if v := strings.TrimSpace(d.Meta.Overview); v != "" && !isPlaceholderSynopsis(v) {
			return v
		}
	}
	content := strings.TrimSpace(d.Detail.Content)
	if content == "" {
		content = strings.TrimSpace(d.Detail.Item.Content)
	}
	if content == "" {
		content = strings.TrimSpace(d.Vod.Content)
	}
	if isPlaceholderSynopsis(content) {
		return ""
	}
	return content
}

// detailSynopsisButtonWidth is the width the expand/collapse button takes
// beside the synopsis: its label plus horizontal padding, never under 32 DIPs.
func detailSynopsisButtonWidth() float32 {
	styleAttr := s.Of(s.FontSize(13), s.FontWeight(s.Medium))
	w := ui.ShapeText(T("展开"), styleAttr, 0).Width
	if cw := ui.ShapeText(T("收起"), styleAttr, 0).Width; cw > w {
		w = cw
	}
	w += 24
	if w < 32 {
		w = 32
	}
	return w
}

// detailSynopsisFits reports whether content shows fully in the two collapsed
// lines beside the expand button, so the button can be hidden.
func detailSynopsisFits(content string, buttonWidth float32) bool {
	if strings.TrimSpace(content) == "" {
		return true
	}
	width := float32(520) - 8 - buttonWidth
	if width < 80 {
		width = 80
	}
	layout := ui.ShapeText(content, s.Of(s.FontSize(14), s.LineHeight(1.55), s.MaxLines(2)), width)
	return !layout.Truncated
}

// detailHeroScore picks the score shown in the hero: the item's own score
// first, then the TMDB or Douban rating when the source had none.
func detailHeroScore(d *detailState) string {
	if d == nil {
		return ""
	}
	item := d.Vod
	if d.Detail != nil {
		item = d.Detail.Item
	}
	if score := detailScore(item); score != "" {
		return score
	}
	if d.TMDB != nil && d.TMDB.Rating > 0 {
		return fmt.Sprintf("%.1f", d.TMDB.Rating)
	}
	if d.Meta != nil && d.Meta.HasRating && d.Meta.Rating > 0 {
		return fmt.Sprintf("%.1f", d.Meta.Rating)
	}
	return ""
}

// detailScore is the numeric score of a title, without the source prefix.
func detailScore(item moviego.VodItem) string {
	v := strings.TrimSpace(item.Score)
	if v == "" {
		return ""
	}
	if i := strings.LastIndex(v, " "); i >= 0 {
		v = strings.TrimSpace(v[i+1:])
	}
	if f, err := strconv.ParseFloat(v, 64); err != nil || f <= 0 {
		return ""
	}
	return v
}

// episodeTitle drops a title that only repeats the episode number, so the
// card shows the number once.
func episodeTitle(name string, number int) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	for _, same := range []string{
		fmt.Sprintf(T("第 %d 集"), number),
		fmt.Sprintf("第%d集", number),
		fmt.Sprintf("EP%d", number),
		fmt.Sprintf("EP %d", number),
	} {
		if strings.EqualFold(trimmed, same) {
			return ""
		}
	}
	return trimmed
}

// --- tabs -------------------------------------------------------------------

// detailTabStuck reports whether the tab bar has reached the nav bar and is
// covering the scrolling sections. Only then does it need a solid surface;
// while it sits under the hero it stays transparent so the page backdrop runs
// through without a seam.
func (a *App) detailTabStuck() bool {
	if a.detailScroll == nil {
		return false
	}
	return a.detailScroll.Y() >= detailHeroHeight-navHeight
}

func (a *App) detailTabBar() {
	ui.Row().Style(s.Of(
		s.Position(s.Sticky), s.Top(navHeight), s.ZIndex(4),
		s.Gap(6), s.Align(s.Center), s.Height(detailTabHeight),
		s.PaddingX(railGutter),
		s.Dynamic(func() s.Attr {
			if a.detailTabStuck() {
				return s.Of(s.Background(colBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colLine))
			}
			return s.Of(s.Background(s.Transparent), s.BorderWidth(0))
		}),
	)).Children(func() {
		ui.Dynamic(func() {
			current := a.detailActiveSection()
			for i, label := range detailTabLabels() {
				idx := i
				open := current == idx
				ui.Row().Style(s.Of(
					s.Height(32), s.PaddingX(14), s.Radius(999), s.Align(s.Center),
					s.Cursor(s.CursorPointer), s.BorderWidth(1),
					ui.Animate(softMotion),
					s.Dynamic(func() s.Attr {
						if open {
							bg := colPanel
							if isDarkPalette() {
								bg = colCard
							}
							return s.Of(
								s.Background(bg), s.BorderColor(colLine),
								s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
								s.Hover(s.Background(bg)),
							)
						}
						return s.Of(
							s.Background(s.Transparent), s.BorderColor(s.Transparent),
							s.Hover(s.Background(colPanel), s.BorderColor(colLine)),
						)
					}),
				)).OnClick(func() { a.scrollToDetailSection(idx) }).Children(func() {
					ui.Text(label).Style(s.Of(
						s.FontSize(13.5), s.NoWrap(true),
						ui.Animate(softMotion),
						s.FontWeight(func() style.Weight {
							if open {
								return style.Semibold
							}
							return style.Medium
						}),
						s.TextColor(func() style.Color {
							if open {
								return colText
							}
							return colMuted
						}),
					))
				})
			}
		})
	})
}

func sectionHeading(title, caption string) {
	ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center), s.MinHeight(32), s.PaddingBottom(12))).Children(func() {
		ui.Text(title).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
		if caption != "" {
			ui.Text(caption).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint)))
		}
	})
}

// episodesTab is the source picker and the episode rail.
func (a *App) episodesTab(d *detailState) {
	det := d.Detail
	srcScroll := ui.NewScrollState()
	srcDrag := newHorizontalDrag(srcScroll)
	ui.Column().Style(s.Of(s.Gap(8), s.PaddingTop(20), s.MinWidth(0))).Children(func() {
		if len(det.Sources) == 0 {
			ui.Text(T("该影片暂无可播放线路")).Style(s.Of(s.FontSize(14), s.TextColor(colAmber)))
			return
		}
		ui.Row().Style(s.Of(s.Gap(16), s.Align(s.Center), s.MinWidth(0))).Children(func() {
			ui.Text(T("线路")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.NoShrink(true)))
			ui.Row().TrackScroll(srcScroll).Style(s.Of(s.Overflow(s.ScrollX), s.Gap(8), s.MinWidth(0))).OnPointer(srcDrag.onPointer).Scrollbars(false).Children(func() {
				for i, src := range det.Sources {
					idx := i
					active := func() bool { return a.detailSource.Get() == idx }
					failed := func() bool { return a.lineFailed.Get()[lineKey(idx, src)] }
					chip := ui.Row().Style(s.Of(
						s.MinHeight(36), s.Padding(4, 13), s.Radius(999), s.BorderWidth(1), s.Gap(5),
						s.Align(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer),
						ui.Animate(softMotion),
						s.Dynamic(func() s.Attr {
							bg := colPanel
							if isDarkPalette() {
								bg = colCard
							}
							if active() {
								if failed() {
									return s.Of(s.Background(colWash), s.BorderColor(colRed))
								}
								return s.Of(
									s.Background(bg), s.BorderColor(colLine),
									s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
									s.Hover(s.Background(bg)),
								)
							}
							if failed() {
								return s.Of(s.Background(s.Transparent), s.BorderColor(colRed), s.Hover(s.Background(bg)))
							}
							return s.Of(
								s.Background(s.Transparent), s.BorderColor(s.Transparent),
								s.Hover(s.Background(bg), s.BorderColor(colLine)),
							)
						}),
					))
					srcDrag.bind(chip, func() { a.detailSelectSource(idx) }).Children(func() {
						ui.Show(func() bool { return failed() }, func() {
							ui.Icon(icInfo).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colRed)))
						})
						ui.Show(func() bool { return active() && !failed() }, func() {
							ui.Icon(icCheck).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
						})
						ui.Text(sourceLabel(src)).Style(s.Of(
							s.FontSize(13), s.NoWrap(true), s.MaxWidth(180),
							ui.Animate(softMotion),
							s.FontWeight(func() style.Weight {
								if active() {
									return style.Semibold
								}
								return style.Medium
							}),
							s.TextColor(func() style.Color {
								if failed() {
									return colRed
								}
								if active() {
									return colText
								}
								return colMuted
							}),
						))
					})
				}
			})
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				si := a.detailSource.Get()
				if si < 0 || si >= len(det.Sources) {
					return ""
				}
				preferred := -1
				if h := a.detailHistory.Get(); h != nil && h.SourceIndex == si {
					preferred = h.EpisodeIndex
				}
				order := episodeOrder(det.Sources[si].Episodes, det.Item.Name, preferred, false)
				return fmt.Sprintf(T("共 %d 集"), len(order))
			}).Style(s.Of(s.FontSize(14), s.TextColor(colText), s.NoWrap(true)))
			ui.Row().Style(s.Of(
				s.Padding(3), s.Radius(999), s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine), s.Gap(2),
			)).Children(func() {
				a.orderChip(T("正序"), false)
				a.orderChip(T("倒序"), true)
			})
		})

		ui.DynamicOn(a.detailSource.Get, func(si int) {
			if si < 0 || si >= len(det.Sources) {
				return
			}
			eps := det.Sources[si].Episodes
			scroll := ui.NewScrollState()
			drag := newHorizontalDrag(scroll)
			ui.Dynamic(func() {
				preferred := -1
				if h := a.detailHistory.Get(); h != nil && h.SourceIndex == si {
					preferred = h.EpisodeIndex
				}
				order := episodeOrder(eps, det.Item.Name, preferred, a.episodeDesc.Get())
				ui.Row().TrackScroll(scroll).Style(s.Of(
					s.Overflow(s.ScrollX), s.Gap(12), s.PaddingY(4), s.MinWidth(0),
				)).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
					for _, j := range order {
						epIdx := j
						epNum := episodeDisplayNumber(eps[epIdx].Name, det.Item.Name, epIdx)
						active := func() bool { return a.detailPlayEp.Get() == epIdx }
						card := ui.Box().Style(s.Of(
							s.Width(episodeCardWidth), s.NoShrink(true), s.Height(124),
							s.Radius(12), s.Overflow(s.Clip), s.Position(s.Relative),
							s.Background(colCard), s.BorderWidth(1), s.Cursor(s.CursorPointer),
							ui.Animate(cardMotion),
							s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
							s.Hover(s.Y(-3), s.Scale(1.02), s.Shadow(s.BoxShadow{Y: 10, Blur: 26, Color: colShadow})),
							s.Dynamic(func() s.Attr {
								if active() {
									return s.Of(s.BorderColor(colInk), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: colShadow}))
								}
								return s.Of(s.BorderColor(colLine), s.Hover(s.BorderColor(colLineHi)))
							}),
						))
						drag.bind(card, func() { a.playEpisode(d, si, epIdx, true) }).Children(func() {
							ui.Dynamic(func() {
								art := ""
								if cur := a.detail.Get(); cur != nil {
									if _, ep, ok := sourceEpisodeMatch(cur.TMDB, eps[epIdx].Name, det.Item.Name, epIdx); ok && ep.Still != "" {
										art = ep.Still
									}
								}
								if art == "" {
									art = a.detailBackdrop.Get()
								}
								if art == "" {
									art = det.Item.Pic
								}
								if art == "" {
									art = d.Vod.Pic
								}
								if posterAvailable(art) {
									posterImage(art, netimage.Options{MaxSide: 520, Placeholder: colCard, Fit: ui.Cover}).Style(absFill)
								}
							})
							ui.Box().Style(s.Of(
								s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(72),
								ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: s.RGBA(8, 10, 14, 0.88), Angle: 180}),
							))
							ui.Column().Style(s.Of(
								s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(10), s.Gap(4),
							)).Children(func() {
								ui.Text(fmt.Sprintf(T("第 %d 集"), epNum)).Style(s.Of(
									s.FontSize(13), s.NoWrap(true), s.MaxWidth(84),
									s.TextColor(s.RGBA(255, 255, 255, 0.78)),
								))
								ui.Dynamic(func() {
									title := episodeTitle(eps[epIdx].Name, epNum)
									if cur := a.detail.Get(); cur != nil {
										if _, ep, ok := sourceEpisodeMatch(cur.TMDB, eps[epIdx].Name, det.Item.Name, epIdx); ok && ep.Name != "" {
											title = ep.Name
										}
									}
									if title != "" {
										ui.Text(title).Style(s.Of(
											s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(style.Hex("#FFFFFF")), s.MaxLines(1),
										))
									}
								})
							})
						})
					}
				})
			})
		})
	})
}

func (a *App) orderChip(label string, desc bool) {
	active := func() bool { return a.episodeDesc.Get() == desc }
	ui.Row().Style(s.Of(
		s.MinWidth(40), s.Height(28), s.PaddingX(12), s.Radius(999), s.Cursor(s.CursorPointer), s.Align(s.Center),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active() {
				bg := colPanel
				if isDarkPalette() {
					bg = colRaise
				}
				return s.Of(s.Background(bg), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}))
			}
			return s.Of(s.Background(s.Transparent), s.Hover(s.Background(colRaise)))
		}),
	)).OnClick(func() { a.episodeDesc.Set(desc) }).Children(func() {
		ui.Text(label).Style(s.Of(
			s.FontSize(12.5), s.NoWrap(true),
			ui.Animate(softMotion),
			s.FontWeight(func() style.Weight {
				if active() {
					return style.Semibold
				}
				return style.Medium
			}),
			s.TextColor(func() style.Color {
				if active() {
					return colText
				}
				return colMuted
			}),
		))
	})
}

// otherSitesTab lists the same title on the other configured sites.
func (a *App) otherSitesTab() {
	ui.Column().Style(s.Of(s.Gap(12), s.PaddingTop(20), s.MinWidth(0))).Children(func() {
		sectionHeading(T("其他站点"), T("同一部影片在其他站源的候选"))
		ui.Show(a.otherLoading, func() {
			ui.Text(T("正在查找其他站点…")).Style(s.Of(s.FontSize(14), s.TextColor(colMuted)))
		})
		ui.Show(func() bool { return a.otherError.Get() != "" }, func() {
			ui.Text(func() string { return a.otherError.Get() }).Style(s.Of(s.FontSize(14), s.TextColor(colRed)))
		})
		ui.Show(func() bool {
			return !a.otherLoading.Get() && a.otherError.Get() == "" && len(a.otherSites.Get()) == 0
		}, func() {
			ui.Text(T("未找到同片候选")).Style(s.Of(s.FontSize(14), s.TextColor(colMuted)))
		})
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(280))), s.Gap(12),
		)).Children(func() {
			ui.For(a.otherSites, func(v moviego.VodItem) string { return v.SiteKey + "|" + v.ID }, func(v moviego.VodItem) {
				vv := v
				a.otherSiteCard(vv)
			})
		})
	})
}

func (a *App) otherSiteCard(v moviego.VodItem) {
	ui.Column().Style(s.Of(
		s.Padding(14, 16), s.Gap(5), s.Radius(16),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Hover(s.Y(-2), s.Scale(1.008), s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: colShadow})),
	)).Children(func() {
		ui.Text(v.SiteName).Style(s.Of(
			s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(2),
		))
		remarks := v.Remarks
		if !remarksVisible(remarks) {
			remarks = ""
		}
		ui.Text(joinMeta(v.Name, v.Year, v.Actor, remarks)).Style(s.Of(
			s.FontSize(13), s.TextColor(colMuted), s.MaxLines(2), s.LineHeight(1.55),
		))
		ui.Row().Style(s.Of(s.MarginTop(6))).Children(func() {
			ui.Button("").Label(T("换到此站")).Style(s.Of(
				s.Height(34), s.PaddingX(16), s.Radius(999), s.Align(s.Center), s.Cursor(s.CursorPointer),
				s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine), s.TextColor(colText),
				ui.Animate(softMotion),
				s.Hover(s.Background(colRaise), s.BorderColor(colLineHi), s.Scale(1.03)),
			)).OnClick(func() { a.openVod(v, false) }).Children(func() {
				ui.Text(T("换到此站")).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.NoWrap(true)))
			})
		})
	})
}

// castTab shows the credits, with the Douban portraits when they are known.
func (a *App) castTab(d *detailState) {
	item := d.Detail.Item
	ui.Column().Style(s.Of(s.Gap(12), s.PaddingTop(20), s.MinWidth(0))).Children(func() {
		sectionHeading(T("演职员"), "")
		ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
			if dir := joinMeta(item.Director); dir != "" {
				ui.Text(T("导演：") + dir).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
			}
			if actor := joinMeta(item.Actor); actor != "" {
				ui.Text(T("主演：") + actor).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.LineHeight(1.6)))
			}
		})
		ui.Dynamic(func() {
			cur := a.detail.Get()
			if cur == nil {
				cur = d
			}
			if cur.TMDB != nil && len(cur.TMDB.Cast) > 0 {
				castSection(tmdbCast(cur.TMDB.Cast, cur.Meta), a.openActor)
			} else if cur.Meta != nil && len(cur.Meta.Cast) > 0 {
				castSection(doubanCast(cur.Meta.Cast), a.openActor)
			}
		})
	})
}

func tmdbCast(rows []tmdb.Person, meta *doubanmeta.Detail) []castMember {
	out := make([]castMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, castMember{
			TMDBID:   row.ID,
			Name:     row.Name,
			Role:     castRole(row.Name, row.Role, meta),
			Portrait: row.Portrait,
		})
	}
	return out
}

func doubanCast(rows []doubanmeta.Person) []castMember {
	out := make([]castMember, 0, len(rows))
	for _, row := range rows {
		role := strings.TrimSpace(row.Role)
		if uiLang != store.LanguageEnglish && role != "" && !hasNonASCIILetter(role) {
			role = ""
		}
		out = append(out, castMember{DoubanID: row.ID, Name: row.Name, Role: role, Portrait: row.Portrait})
	}
	return out
}

// recommendationsTab shows similar titles from TMDB, falling back to
// Douban's recommendation list when TMDB is unavailable. Its cards match the
// library cards: they turn over under the pointer with the synopsis.
func (a *App) recommendationsTab(d *detailState) {
	ui.Column().Style(s.Of(s.PaddingTop(20), s.MinWidth(0))).Children(func() {
		sectionHeading(T("相似推荐"), "")
		ui.Dynamic(func() {
			cur := a.detail.Get()
			if cur == nil {
				cur = d
			}
			if len(cur.Recs) == 0 {
				ui.Text(T("暂无相似推荐")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.PaddingTop(8)))
				return
			}
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(168))), s.Gap(18),
				s.PaddingTop(4), s.PaddingBottom(12), s.MinWidth(0),
			)).Children(func() {
				for _, rec := range cur.Recs {
					r := rec
					v := moviego.VodItem{
						Name:    r.Title,
						Year:    r.Year,
						Pic:     r.Poster,
						Content: strings.TrimSpace(r.Overview),
					}
					if r.VoteAverage > 0 {
						v.Score = fmt.Sprintf("%.1f", r.VoteAverage)
					}
					a.posterCard(v, false, func() { a.searchByTitle(r.Title) })
				}
			})
		})
	})
}

// castSection renders the cast rail: portraits, names and roles. Clicking a
// member opens that person's profile.
func castSection(cast []castMember, onPick func(castMember)) {
	shown := cast
	if len(shown) > 24 {
		shown = shown[:24]
	}
	scroll := ui.NewScrollState()
	drag := newHorizontalDrag(scroll)
	ui.Row().TrackScroll(scroll).Style(s.Of(s.Overflow(s.ScrollX), s.Gap(14), s.PaddingY(4), s.MinWidth(0))).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
		for _, member := range shown {
			p := member
			item := ui.Column().Style(s.Of(
				s.Width(72), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Cursor(s.CursorPointer),
				ui.Animate(cardMotion), s.Hover(s.Y(-3), s.Scale(1.03)),
			))
			drag.bind(item, func() {
				if onPick != nil {
					onPick(p)
				}
			}).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(64), s.Height(64), s.Radius(999), s.Overflow(s.Clip),
					s.Background(colRaise), s.Align(s.Center), s.Justify(s.Center),
					s.BorderWidth(1), s.BorderColor(colLine),
					s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: colShadow}),
					s.Hover(s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Color: colShadow})),
				)).Children(func() {
					if posterAvailable(p.Portrait) {
						posterImage(p.Portrait, netimage.Options{MaxSide: 200, Placeholder: colRaise, Fit: ui.Cover}).Style(fillBoth)
					} else {
						initial := []rune(p.Name)
						mark := "?"
						if len(initial) > 0 {
							mark = string(initial[0])
						}
						ui.Text(mark).Style(s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colMuted)))
					}
				})
				ui.Text(p.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.MaxLines(1)))
				if p.Role != "" {
					ui.Text(p.Role).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.MaxLines(1)))
				}
			})
		}
	})
}

// commentsTab lists the hottest Douban short reviews.
func (a *App) commentsTab() {
	ui.Column().Style(s.Of(s.PaddingTop(20), s.MinWidth(0))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center), s.PaddingBottom(12))).Children(func() {
			ui.Text(T("影片评论")).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
			ui.Text(T("豆瓣 · 热门短评")).Style(s.Of(
				s.Padding(4, 12), s.Radius(999),
				s.Background(s.RGBA(19, 108, 65, 0.20)), s.BorderWidth(1), s.BorderColor(s.RGBA(19, 108, 65, 0.35)),
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colGreen), s.NoWrap(true),
			))
		})
		ui.Show(a.commentsBusy, func() {
			ui.Text(T("正在加载豆瓣短评…")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
		})
		ui.Show(func() bool { return a.commentsError.Get() != "" }, func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Text(func() string { return a.commentsError.Get() }).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
				iconButton(icRefresh, T("重试豆瓣短评"), func() {
					if d := a.detail.Peek(); d != nil {
						a.loadComments(d.Meta)
					}
				})
			})
		})
		ui.Show(func() bool {
			return !a.commentsBusy.Get() && a.commentsError.Get() == "" && len(a.comments.Get()) == 0
		}, func() {
			ui.Text(T("暂无可显示的豆瓣短评")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
		})
		ui.Column().Style(s.Of(s.MaxWidth(860), s.Gap(10))).Children(func() {
			ui.For(a.comments, func(c doubanmeta.Comment) string { return c.ID + "|" + c.Author }, func(c doubanmeta.Comment) {
				a.commentRow(c)
			})
		})
	})
}

func (a *App) commentRow(c doubanmeta.Comment) {
	ui.Column().Style(s.Of(
		s.Padding(14, 16), s.Gap(6), s.Radius(14),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(8)),
		s.Hover(s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: colShadow})),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center), s.Wrap(true))).Children(func() {
			ui.Text(c.Author).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
			ui.Row().Style(s.Of(s.Gap(2), s.Align(s.Center))).Children(func() {
				for i := 1; i <= 5; i++ {
					star := i
					ui.Icon(func() *ui.SVG {
						if star <= c.Stars {
							return icStar
						}
						return icStarOutline
					}).Style(s.Of(
						s.Width(14), s.Height(14),
						s.TextColor(func() style.Color {
							if star <= c.Stars {
								return colAmber
							}
							return colFaint
						}),
					))
				}
			})
			if c.Votes > 0 {
				ui.Text(fmt.Sprintf(T("%d 人觉得有用"), c.Votes)).Style(s.Of(s.FontSize(12), s.TextColor(colFaint), s.NoWrap(true)))
			}
		})
		ui.Text(c.Text).Style(s.Of(s.FontSize(14), s.TextColor(colMuted), s.LineHeight(1.6)))
	})
}

// --- data -------------------------------------------------------------------

// loadOtherSites searches the other configured sites for the same title.
func (a *App) loadOtherSites(title string) {
	q := strings.TrimSpace(doubanmeta.SearchKeyword(title))
	if q == "" || a.svc.Config() == nil {
		return
	}
	curKey := a.siteKey.Peek()
	var targets []moviego.Site
	for _, site := range a.sites.Peek() {
		if site.Key == curKey || !site.SupportsSearch() {
			continue
		}
		targets = append(targets, site)
	}
	gen := a.otherGen.Add(1)
	a.otherSites.Set(nil)
	a.otherError.Set("")
	if len(targets) == 0 {
		a.otherLoading.Set(false)
		return
	}
	c := a.ctx
	if c == nil {
		a.otherLoading.Set(false)
		return
	}
	a.otherLoading.Set(true)
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, site := range targets {
		wg.Add(1)
		go func(site moviego.Site) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if a.otherGen.Load() != gen {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			pr, err := a.svc.Search(ctx, site, q, 1)
			cancel()
			if err != nil || pr == nil {
				return
			}
			var kept []moviego.VodItem
			for _, v := range moviego.RankSearchItems(pr.List, q) {
				if moviego.IsSearchJunkVod(v) {
					continue
				}
				if v.SiteKey == "" {
					v.SiteKey = site.Key
				}
				if v.SiteName == "" {
					v.SiteName = site.Name
				}
				if moviego.SearchRank(v.Name, q) > 3 {
					continue
				}
				kept = append(kept, v)
				if len(kept) >= 3 {
					break
				}
			}
			if len(kept) == 0 {
				return
			}
			c.Post(func() {
				if a.otherGen.Load() != gen {
					return
				}
				next := append([]moviego.VodItem(nil), a.otherSites.Peek()...)
				next = append(next, kept...)
				a.otherSites.Set(next)
			})
		}(site)
	}
	go func() {
		wg.Wait()
		c.Post(func() {
			if a.otherGen.Load() != gen {
				return
			}
			a.otherLoading.Set(false)
		})
	}()
}

// loadComments fetches the hot Douban reviews of the title.
func (a *App) loadComments(meta *doubanmeta.Detail) {
	if meta == nil || meta.ID == "" || a.meta == nil {
		return
	}
	kind := meta.Kind
	if kind == "" {
		kind = "movie"
	}
	gen := a.commentsGen.Add(1)
	a.comments.Set(nil)
	a.commentsError.Set("")
	a.commentsBusy.Set(true)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rows, err := a.meta.HotComments(ctx, kind, meta.ID, 5)
		c.Post(func() {
			if a.commentsGen.Load() != gen {
				return
			}
			a.commentsBusy.Set(false)
			if err != nil {
				a.commentsError.Set(T("豆瓣短评暂时不可用"))
				return
			}
			a.comments.Set(rows)
		})
	}()
}

// loadDetailBackdrop fetches a wide still for the detail hero.
func (a *App) loadDetailBackdrop(meta *doubanmeta.Detail) {
	if meta == nil || meta.ID == "" || a.meta == nil {
		return
	}
	gen := a.detailGen.Load()
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		still := a.meta.Still(ctx, meta.ID)
		if still == "" {
			return
		}
		c.Post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			if cur := a.detail.Peek(); cur != nil && cur.TMDB != nil && cur.TMDB.Backdrop != "" {
				return
			}
			a.detailBackdrop.Set(still)
		})
	}()
}

// finishDetailGate releases the loading GIF shown while TMDB and its artwork
// are on the way.
func (a *App) finishDetailGate(gen int64) {
	if a.detailGen.Load() != gen {
		return
	}
	cur := a.detail.Peek()
	if cur == nil || cur.Detail == nil || !cur.Waiting {
		return
	}
	nd := *cur
	nd.Waiting = false
	a.detail.Set(&nd)
}

// loadDetailTMDB fetches high resolution artwork, episode stills, cast and
// similar titles from TMDB. When the key is missing it quietly does nothing
// and the Douban fallbacks stay in place.
func (a *App) loadDetailTMDB(gen int64, item moviego.VodItem) {
	if a.tmdb == nil || !a.tmdb.Enabled() || a.ctx == nil {
		return
	}
	c := a.ctx
	q := tmdb.Query{Title: item.Name, Year: item.Year, TypeName: item.TypeName}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		td, err := a.tmdb.Lookup(ctx, q)
		if err != nil || td == nil {
			c.Post(func() { a.finishDetailGate(gen) })
			return
		}
		waitTMDBArtwork(ctx, td)
		c.Post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			cur := a.detail.Peek()
			if cur == nil || cur.Detail == nil || cur.Vod.ID != item.ID {
				return
			}
			nd := *cur
			nd.TMDB = td
			nd.Waiting = false
			if len(td.Recommendations) > 0 {
				nd.Recs = td.Recommendations
			}
			if td.Overview != "" || td.Year != "" {
				det := *cur.Detail
				it := det.Item
				changed := false
				if isPlaceholderSynopsis(det.Content) && isPlaceholderSynopsis(it.Content) && td.Overview != "" {
					det.Content = td.Overview
					it.Content = td.Overview
					changed = true
				}
				if strings.TrimSpace(it.Year) == "" && td.Year != "" {
					it.Year = td.Year
					changed = true
				}
				if changed {
					det.Item = it
					nd.Vod = it
					nd.Detail = &det
				}
			}
			a.detail.Set(&nd)
			if td.Backdrop != "" {
				a.detailBackdrop.Set(td.Backdrop)
			}
		})
	}()
}

// waitTMDBArtwork preloads every TMDB picture (backdrop, episode stills, cast
// portraits and recommendation posters) until they are all cached or ctx is
// done.
func waitTMDBArtwork(ctx context.Context, td *tmdb.Detail) {
	if td == nil {
		return
	}
	seen := map[string]bool{}
	var urls []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	add(td.Backdrop)
	add(td.Logo)
	for _, ep := range td.Episodes {
		add(ep.Still)
	}
	for _, p := range td.Cast {
		add(p.Portrait)
	}
	for _, r := range td.Recommendations {
		add(r.Poster)
	}
	if len(urls) == 0 {
		return
	}
	netimage.Preload(urls...)
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		done := true
		for _, u := range urls {
			if !netimageCached(u) {
				done = false
				break
			}
		}
		if done {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func netimageCached(rawURL string) bool {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return true
	}
	sum := sha256.Sum256([]byte(rawURL))
	p := filepath.Join(dir, "mygo-netimage", hex.EncodeToString(sum[:]))
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// loadDoubanRecommendations fills the similar rail from Douban when TMDB
// has no recommendations to show.
func (a *App) loadDoubanRecommendations(gen int64, meta *doubanmeta.Detail) {
	if meta == nil || meta.ID == "" || a.meta == nil || a.ctx == nil {
		return
	}
	kind := meta.Kind
	if kind == "" {
		kind = "movie"
	}
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rows, err := a.meta.Recommendations(ctx, kind, meta.ID, 12)
		if err != nil || len(rows) == 0 {
			return
		}
		recs := make([]tmdb.Recommendation, 0, len(rows))
		for _, row := range rows {
			if row.Title == "" {
				continue
			}
			rec := tmdb.Recommendation{Title: row.Title, Year: row.Year, Poster: row.Cover}
			if row.HasRating {
				rec.VoteAverage = row.Rating
			}
			recs = append(recs, rec)
		}
		if len(recs) == 0 {
			return
		}
		c.Post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			cur := a.detail.Peek()
			if cur == nil || cur.Detail == nil {
				return
			}
			if cur.TMDB != nil && len(cur.TMDB.Recommendations) > 0 {
				return
			}
			nd := *cur
			nd.Recs = recs
			a.detail.Set(&nd)
		})
	}()
}
