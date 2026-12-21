package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/moviego"
)

var fillBoth = s.Of(s.Width(s.Fill), s.Height(s.Fill))

// absFill pins a child over its positioned parent. A box lays its children
// out in a column and shrinks them to fit, so an in-flow Height(Fill) child
// shares the height with every sibling instead of covering the whole box.
var absFill = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))

func posterVisualStyle() style.Attr {
	return s.Of(
		s.Width(s.Fill), s.AspectRatio(2.0/3.0), s.Radius(12), s.Overflow(s.Clip), s.Position(s.Relative),
		s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: colShadow})),
	)
}

// scoreVisible reports whether a score is a positive number worth showing;
// sites often return "0" or "0.0" for unrated titles.
func scoreVisible(score string) bool {
	v := strings.TrimSpace(score)
	if v == "" {
		return false
	}
	if i := strings.LastIndex(v, " "); i >= 0 {
		v = strings.TrimSpace(v[i+1:])
	}
	v = strings.TrimSuffix(v, "分")
	f, err := strconv.ParseFloat(v, 64)
	return err == nil && f > 0
}

func posterArt(v moviego.VodItem) {
	if posterAvailable(v.Pic) {
		posterImage(v.Pic, netimage.Options{MaxSide: 420, Placeholder: colCard, Fit: ui.Cover}).Style(fillBoth)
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
	if v.Remarks != "" {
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
	ui.Column().Style(s.Of(s.Gap(8), s.Cursor(s.CursorPointer), s.MinWidth(0))).OnClick(onOpen).Children(func() {
		ui.Box().Style(posterVisualStyle()).Children(func() {
			posterArt(v)
			if badgeText != "" {
				ui.Text(badgeText).Style(s.Of(
					s.Position(s.Absolute), s.Top(8), s.Left(8), s.Padding(3, 7), s.Radius(7),
					s.Background(ovChip), s.FontSize(10.5), s.FontWeight(s.Semibold),
					s.TextColor(ovForeground), s.NoWrap(true),
				))
			}
		})
		ui.Text(v.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(colText), s.MaxLines(1)))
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
		s.Background(bg), s.Padding(3, 8), s.Radius(6), s.NoWrap(true),
	))
}

func primaryAction(icon *ui.SVG, text string) ui.Element {
	if icon == nil {
		return ui.PrimaryButton(text).Style(s.Of(s.Padding(9, 18), s.Radius(10), s.FontWeight(s.Semibold)))
	}
	return ui.PrimaryButton("").Label(text).Style(s.Of(
		s.Padding(9, 18), s.Radius(10), s.FontWeight(s.Semibold), s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
	)).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(15), s.Height(15)))
		ui.Text(text).Style(s.NoWrap(true))
	})
}

func ghostAction(icon *ui.SVG, text string) ui.Element {
	if icon == nil {
		return ui.Button(text).Style(s.Of(
			s.Padding(9, 18), s.Radius(10), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
		))
	}
	return ui.Button("").Label(text).Style(s.Of(
		s.Padding(9, 18), s.Radius(10), s.FontWeight(s.Medium), s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
	)).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colMuted)))
		ui.Text(text).Style(s.NoWrap(true))
	})
}

func iconButton(icon *ui.SVG, label string, onClick func()) ui.Element {
	return ui.Button("").Label(label).Style(s.Of(
		s.Width(34), s.Height(34), s.Padding(0), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(colMuted)))
	})
}

func roundIconButton[V ui.SVGValue](icon V, label string, onClick func()) ui.Element {
	return ui.Button("").Label(label).Style(s.Of(
		s.Width(38), s.Height(38), s.Padding(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ovFillHover)),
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

// selectChip is a filter pill: washed in the ink color while it is picked.
func selectChip(label string, active func() bool, drag *horizontalDrag, onClick func()) {
	el := ui.Row().Style(s.Of(
		s.Padding(7, 14), s.Radius(999), s.BorderWidth(1), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(colWash), s.BorderColor(colWash))
			}
			return s.Of(s.Background(colPanel), s.BorderColor(colLine), s.Hover(s.Background(colCard), s.BorderColor(colLineHi)))
		}),
	))
	if drag != nil {
		el = drag.bind(el, onClick)
	} else {
		el = el.OnClick(onClick)
	}
	el.Children(func() {
		ui.Text(label).Style(s.Of(
			s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true),
			s.TextColor(func() style.Color {
				if active() {
					return colInk
				}
				return colMuted
			}),
		))
	})
}

func (a *App) pageHeader(title string, subtitle func() string, right func()) {
	ui.Row().Style(s.Of(s.Padding(22, 28, 14, 28), s.Gap(14), s.Align(s.Center))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(3), s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(colText)))
			if subtitle != nil {
				ui.Text(subtitle).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.MaxLines(1)))
			}
		})
		if right != nil {
			right()
		}
	})
}

func cardHeader(icon *ui.SVG, title, desc string) {
	ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(34), s.Height(34), s.Radius(10), s.Background(colCard),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ui.Icon(icon).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(colInk)))
		})
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText)))
			if desc != "" {
				ui.Text(desc).Style(s.Of(s.FontSize(12), s.TextColor(colMuted)))
			}
		})
	})
}

func loadingBlock(label string) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(14), s.Padding(40))).Children(func() {
		ui.Spinner().Style(s.Of(s.Width(26), s.Height(26), s.TextColor(colInk)))
		ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
	})
}

func errorBlock(msg, actionLabel string, action func()) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(480), s.MaxWidth(480), s.Padding(26), s.Gap(12), s.Align(s.Center), s.Radius(18),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(46), s.Height(46), s.Radius(14), s.Background(colCard),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				ui.Icon(icInfo).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(colRed)))
			})
			ui.Text(T("加载失败")).Style(s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(msg).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.LineHeight(1.6), s.TextAlign(s.Center)))
			if action != nil && actionLabel != "" {
				primaryAction(icRefresh, actionLabel).OnClick(action)
			}
		})
	})
}

func emptyBlock(icon *ui.SVG, title, desc, actionLabel string, action func()) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(40))).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(56), s.Height(56), s.Radius(18), s.Background(colPanel),
			s.BorderWidth(1), s.BorderColor(colLine), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ui.Icon(icon).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colFaint)))
		})
		ui.Text(title).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText)))
		if desc != "" {
			ui.Text(desc).Style(s.Of(s.FontSize(13), s.TextColor(colMuted), s.TextAlign(s.Center)))
		}
		if action != nil && actionLabel != "" {
			primaryAction(nil, actionLabel).OnClick(action)
		}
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
