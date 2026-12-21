package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/moviego"
)

// Shared motion: cards lift and ease their shadows under the pointer, pills
// settle their colors, and numbers count between values. The search page
// keeps its own copies so its transitions stay self-contained.
var (
	cardMotion = &ui.Transition{
		Animation: ui.Snappy,
		Colors:    true, Opacity: true, Radius: true, Shadow: true, Pose: true,
		Position:     true,
		ExitDuration: 140 * time.Millisecond,
	}
	softMotion = &ui.Transition{Animation: ui.Snappy}
	textMotion = ui.ContentTransition{Animation: ui.Snappy}
	numMotion  = ui.ContentTransition{Numeric: true, Animation: ui.Snappy}
)

var fillBoth = s.Of(s.Width(s.Fill), s.Height(s.Fill))

// absFill pins a child over its positioned parent. A box lays its children
// out in a column and shrinks them to fit, so an in-flow Height(Fill) child
// shares the height with every sibling instead of covering the whole box.
var absFill = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))

func posterVisualStyle() style.Attr {
	return s.Of(
		s.Width(s.Fill), s.AspectRatio(2.0/3.0), s.Radius(14), s.Overflow(s.Clip), s.Position(s.Relative),
		s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		s.Cursor(s.CursorPointer),
		ui.Animate(cardMotion),
		s.Hover(
			s.Y(-6), s.Scale(1.03), s.BorderColor(colLineHi),
			s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Color: colShadow}),
		),
	)
}

// parseScore extracts the numeric value of a score or rating-like string.
func parseScore(score string) (float64, bool) {
	v := strings.TrimSpace(score)
	if v == "" {
		return 0, false
	}
	if i := strings.LastIndex(v, " "); i >= 0 {
		v = strings.TrimSpace(v[i+1:])
	}
	v = strings.TrimSuffix(v, "分")
	f, err := strconv.ParseFloat(v, 64)
	return f, err == nil
}

// scoreVisible reports whether a score is a positive number worth showing;
// sites often return "0" or "0.0" for unrated titles.
func scoreVisible(score string) bool {
	f, ok := parseScore(score)
	return ok && f > 0
}

// remarksVisible reports whether a remarks string is worth showing. Some sites
// put the rating in remarks instead of the score field, using "0" or "0.0"
// for unrated titles, which should be hidden just like a zero score.
func remarksVisible(remarks string) bool {
	v := strings.TrimSpace(remarks)
	if v == "" {
		return false
	}
	if f, ok := parseScore(v); ok {
		return f > 0
	}
	return true
}

func posterArt(v moviego.VodItem) {
	if posterAvailable(v.Pic) {
		posterImage(v.Pic, netimage.Options{MaxSide: 520, Placeholder: colCard, Fit: ui.Cover}).Style(s.Of(
			fillBoth, ui.Animate(softMotion), s.Hover(s.Scale(1.06)),
		))
	} else {
		posterFallback()
	}
	if scoreVisible(v.Score) {
		ui.Row().Style(s.Of(
			s.Position(s.Absolute), s.Top(8), s.Right(8), s.Padding(3, 7), s.Radius(7),
			s.Background(ovChip), s.Gap(3), s.Align(s.Center),
		)).Children(func() {
			ui.Icon(icStar).Style(s.Of(s.Width(10), s.Height(10), s.TextColor(ovStar)))
			ui.Text(v.Score).Style(s.Of(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(ovForeground)))
		})
	}
	if remarksVisible(v.Remarks) {
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(64),
			ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: s.RGBA(4, 5, 8, 0.86), Angle: 180}),
		))
		ui.Text(v.Remarks).Style(s.Of(
			s.Position(s.Absolute), s.Left(10), s.Right(10), s.Bottom(8),
			s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(ovForeground), s.MaxLines(1),
		))
	}
}

func posterFallback() {
	ui.Box().Style(s.Of(
		fillBoth, s.Align(s.Center), s.Justify(s.Center),
		ui.GradientFill(ui.LinearGradient{From: colPosterFrom, To: colPosterTo, Angle: 140}),
	)).Children(func() {
		ui.Icon(icFilm).Style(s.Of(s.Width(30), s.Height(30), s.TextColor(colFaint)))
	})
}

func posterCard(v moviego.VodItem, showSite bool, onOpen func()) {
	posterCardWithBadge(v, showSite, "", onOpen)
}

func posterCardWithBadge(v moviego.VodItem, showSite bool, badgeText string, onOpen func()) {
	ui.Column().Style(s.Of(
		s.Gap(8), s.Cursor(s.CursorPointer), s.MinWidth(0),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Exit(s.Opacity(0), s.Scale(0.97)),
	)).OnClick(onOpen).Children(func() {
		ui.Box().Style(posterVisualStyle()).Children(func() {
			posterArt(v)
			if badgeText != "" {
				ui.Text(badgeText).Style(s.Of(
					s.Position(s.Absolute), s.Top(8), s.Left(8), s.Padding(3, 8), s.Radius(999),
					s.Background(ovChip), s.FontSize(10.5), s.FontWeight(s.Semibold),
					s.TextColor(ovForeground), s.NoWrap(true),
				))
			}
		})
		ui.Text(v.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
		if meta := cardMeta(v, showSite); meta != "" {
			ui.Text(meta).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.MaxLines(1)))
		}
	})
}

func cardMeta(v moviego.VodItem, showSite bool) string {
	var parts []string
	if showSite && v.SiteName != "" {
		parts = append(parts, v.SiteName)
	}
	for _, part := range []string{v.Year, v.Area, v.TypeName} {
		if strings.TrimSpace(part) != "" {
			parts = append(parts, strings.TrimSpace(part))
		}
	}
	if scoreVisible(v.Score) {
		parts = append(parts, strings.TrimSpace(v.Score))
	}
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return strings.Join(parts, " · ")
}

func badge(text string, bg, fg style.Color) ui.Element {
	return ui.Text(text).Style(s.Of(
		s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg),
		s.Background(bg), s.Padding(3, 9), s.Radius(999), s.NoWrap(true),
	))
}

func primaryAction(icon *ui.SVG, text string) ui.Element {
	base := s.Of(
		s.Padding(10, 20), s.Radius(999), s.FontWeight(s.Semibold),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: colShadow}),
		ui.Animate(softMotion),
		s.Hover(s.Y(-1), s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: colShadow})),
	)
	if icon == nil {
		return ui.PrimaryButton(text).Style(base)
	}
	return ui.PrimaryButton("").Label(text).Style(s.Of(base,
		s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
	)).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(15), s.Height(15)))
		ui.Text(text).Style(s.NoWrap(true))
	})
}

func ghostAction(icon *ui.SVG, text string) ui.Element {
	base := s.Of(
		s.Padding(9, 18), s.Radius(999), s.FontWeight(s.Medium),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
		ui.Animate(softMotion),
		s.Hover(s.Background(colCard), s.BorderColor(colLineHi), s.Y(-1)),
	)
	if icon == nil {
		return ui.Button(text).Style(s.Of(base, s.Cursor(s.CursorPointer)))
	}
	return ui.Button("").Label(text).Style(s.Of(base,
		s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
	)).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colMuted)))
		ui.Text(text).Style(s.NoWrap(true))
	})
}

func iconButton(icon *ui.SVG, label string, onClick func()) ui.Element {
	return ui.Button("").Label(label).Style(s.Of(
		s.Width(34), s.Height(34), s.Padding(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine), s.Cursor(s.CursorPointer),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		ui.Animate(softMotion),
		s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(colMuted)))
	})
}

func roundIconButton[V ui.SVGValue](icon V, label string, onClick func()) ui.Element {
	return ui.Button("").Label(label).Style(s.Of(
		s.Width(38), s.Height(38), s.Padding(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.Cursor(s.CursorPointer),
		ui.Animate(softMotion),
		s.Hover(s.Background(ovFillHover), s.Scale(1.06)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ovForeground)))
	})
}

// horizontalDrag scrolls a horizontal rail with the mouse: press and drag
// anywhere on the rail; the click that would follow a drag is swallowed.
type horizontalDrag struct {
	scroll   *ui.ScrollState
	active   bool
	dragging bool
	suppress bool
	pressX   float32
	startX   float32
}

func newHorizontalDrag(scroll *ui.ScrollState) *horizontalDrag {
	return &horizontalDrag{scroll: scroll}
}

func (d *horizontalDrag) onPointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		d.active = true
		d.dragging = false
		d.suppress = false
		d.pressX = ev.Window.X
		d.startX = d.scroll.X()
	case ui.PointerMove:
		if !d.active || ev.Button != 0 {
			return
		}
		dx := ev.Window.X - d.pressX
		if !d.dragging {
			if dx > -4 && dx < 4 {
				return
			}
			d.dragging = true
			d.suppress = true
		}
		next := d.startX - dx
		if next < 0 {
			next = 0
		}
		if maxX := d.scroll.MaxX(); next > maxX {
			next = maxX
		}
		d.scroll.ScrollTo(next, 0)
	case ui.PointerRelease, ui.PointerCancel:
		if !d.active {
			return
		}
		d.active = false
		if d.dragging {
			d.suppress = true
		}
		d.dragging = false
	}
}

// bind attaches the drag handler and click guard to one item of the rail.
func (d *horizontalDrag) bind(el ui.Element, onClick func()) ui.Element {
	el = el.OnPointer(d.onPointer)
	if onClick != nil {
		el = el.OnClick(func() {
			if d.suppress {
				d.suppress = false
				return
			}
			onClick()
		})
	}
	return el
}

// rail attaches drag scrolling to the horizontal scroll container itself,
// catching drags that start between its items.
func (d *horizontalDrag) rail(el ui.Element) ui.Element {
	return el.OnPointer(d.onPointer).Scrollbars(false)
}

// selectChip is a filter pill: a raised white pill while picked, a quiet
// label with a soft hover surface otherwise.
func selectChip(label string, active func() bool, drag *horizontalDrag, onClick func()) {
	el := ui.Row().Style(s.Of(
		s.MinHeight(34), s.Padding(0, 15), s.Radius(999), s.BorderWidth(1),
		s.Cursor(s.CursorPointer), s.NoShrink(true), s.Align(s.Center),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active() {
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
	))
	if drag != nil {
		el = drag.bind(el, onClick)
	} else {
		el = el.OnClick(onClick)
	}
	el.Children(func() {
		ui.Text(label).Style(s.Of(
			s.FontSize(13), s.NoWrap(true),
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

// isDarkPalette reports the active palette without needing the app context;
// pages and dialogs use it to pick raised surfaces.
func isDarkPalette() bool {
	return colBg == darkAppPalette.bg
}

// pageHeader draws the page's title block: a small muted status line above a
// large bold title, with optional actions on the right.
func (a *App) pageHeader(title string, subtitle func() string, right func()) {
	ui.Row().Style(s.Of(s.Padding(20, 36, 14, 36), s.Gap(16), s.Align(s.End))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(0))).Children(func() {
			if subtitle != nil {
				ui.Text(subtitle).Style(s.Of(
					s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted), s.MaxLines(1),
				)).ContentTransition(textMotion)
			}
			ui.Text(title).Style(s.Of(
				s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(1), s.LineHeight(1.2),
			))
		})
		if right != nil {
			right()
		}
	})
}

func cardHeader(title, desc string) {
	ui.Column().Style(s.Of(s.Gap(2), s.MinWidth(0))).Children(func() {
		ui.Text(title).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText)))
		if desc != "" {
			ui.Text(desc).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.LineHeight(1.5)))
		}
	})
}

func loadingBlock(label string) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Padding(26, 34), s.Gap(12), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: colShadow}),
			ui.Animate(softMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			ui.Spinner().Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colInk)))
			ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
		})
	})
}

func errorBlock(msg, actionLabel string, action func()) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(480), s.MaxWidth(480), s.Padding(28), s.Gap(12), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: colShadow}),
			ui.Animate(softMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(56), s.Height(56), s.Radius(18), s.Background(colCard),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				ui.Icon(icInfo).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colRed)))
			})
			ui.Text(T("加载失败")).Style(s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(msg).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.LineHeight(1.6), s.TextAlign(s.Center)))
			if action != nil && actionLabel != "" {
				primaryAction(icRefresh, actionLabel).OnClick(action)
			}
		})
	})
}

// emptyBlock is a page's empty state: a quiet, cardless block of text (with
// an optional action) placed directly on the page background.
func emptyBlock(title, desc, actionLabel string, action func()) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.MaxWidth(420), s.Gap(8), s.Align(s.Center),
			ui.Animate(softMotion),
			s.Enter(s.Opacity(0), s.Y(10)),
		)).Children(func() {
			ui.Text(title).Style(s.Of(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText), s.TextAlign(s.Center),
			))
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.FontSize(13), s.TextColor(colMuted), s.LineHeight(1.6), s.TextAlign(s.Center),
				))
			}
			if action != nil && actionLabel != "" {
				ui.Box().Style(s.Of(s.MarginTop(8))).Children(func() {
					primaryAction(nil, actionLabel).OnClick(action)
				})
			}
		})
	})
}

func joinMeta(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func excerpt(text string, maxRunes int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if maxRunes > 0 && len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return text
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
