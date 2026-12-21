package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

// catalogFilterRow is one filter group of a category: its options always start
// with a default option that sends nothing to the site.
type catalogFilterRow struct {
	Filter  moviego.Filter
	Options []moviego.FilterValue
	Default int
}

// catalogFilterDefaultOption reports whether an option is the site's own
// default: an empty value or a name such as 全部 / 不限.
func catalogFilterDefaultOption(v moviego.FilterValue) bool {
	if strings.TrimSpace(v.Value) == "" {
		return true
	}
	switch strings.TrimSpace(v.Name) {
	case "全部", "不限":
		return true
	}
	return false
}

// catalogIsSortFilter reports whether a group is a sort group; its default
// option is called 默认 rather than 全部.
func catalogIsSortFilter(f moviego.Filter) bool {
	key := strings.ToLower(strings.TrimSpace(f.Key))
	return key == "order" || key == "sort" || key == "by" || strings.Contains(f.Name, "排序")
}

func buildCatalogFilterRows(filters []moviego.Filter) []catalogFilterRow {
	rows := make([]catalogFilterRow, 0, len(filters))
	for _, f := range filters {
		if len(f.Values) == 0 {
			continue
		}
		if catalogFilterDefaultOption(f.Values[0]) {
			rows = append(rows, catalogFilterRow{Filter: f, Options: f.Values, Default: 0})
			continue
		}
		label := T("全部")
		if catalogIsSortFilter(f) {
			label = T("默认")
		}
		opts := make([]moviego.FilterValue, 0, len(f.Values)+1)
		opts = append(opts, moviego.FilterValue{Name: label, Value: ""})
		opts = append(opts, f.Values...)
		rows = append(rows, catalogFilterRow{Filter: f, Options: opts, Default: 0})
	}
	return rows
}

func (row catalogFilterRow) selectedIndex(sel map[string]string) int {
	value, ok := sel[row.Filter.Key]
	if !ok || value == "" {
		return row.Default
	}
	for i, opt := range row.Options {
		if i != row.Default && opt.Value == value {
			return i
		}
	}
	return row.Default
}

// catalogFilterCount counts the filter groups that carry a selection.
func (a *App) catalogFilterCount() int {
	rows := buildCatalogFilterRows(a.filters.Get())
	sel := a.filterSel.Get()
	n := 0
	for _, row := range rows {
		if row.selectedIndex(sel) != row.Default {
			n++
		}
	}
	return n
}

// catalogFilterBar lays out one row per filter group; the first row carries
// the selection summary and 清除筛选. The bar is always visible when the
// active category declares filter groups.
func (a *App) catalogFilterBar() {
	ui.Dynamic(func() {
		rows := buildCatalogFilterRows(a.filters.Get())
		if len(rows) == 0 || a.activeCat.Get() == "" {
			return
		}
		sel := a.filterSel.Get()
		count := 0
		for _, row := range rows {
			if row.selectedIndex(sel) != row.Default {
				count++
			}
		}
		ui.Column().Style(s.Of(s.Padding(0, 36, 12, 36), s.Gap(8), s.MinWidth(0))).Children(func() {
			for i, row := range rows {
				r := row
				first := i == 0
				scroll := ui.NewScrollState()
				drag := newHorizontalDrag(scroll)
				ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center), s.MinWidth(0))).Children(func() {
					ui.Text(r.Filter.Name).Style(s.Of(
						s.FontSize(12.5), s.TextColor(colFaint), s.NoWrap(true), s.Width(44), s.NoShrink(true),
					))
					ui.Row().TrackScroll(scroll).Style(s.Of(
						s.Overflow(s.ScrollX), s.Gap(6), s.Align(s.Center), s.Grow(1), s.MinWidth(0),
					)).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
						cur := r.selectedIndex(sel)
						for idx, opt := range r.Options {
							ii := idx
							filterOptionChip(opt.Name, cur == ii, drag, func() { a.selectCatalogFilter(r, ii) })
						}
					})
					if first {
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.NoShrink(true))).Children(func() {
							label := T("未筛选")
							if count > 0 {
								label = fmt.Sprintf(T("已选 %d 项"), count)
							}
							ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(colFaint), s.NoWrap(true))).ContentTransition(numMotion)
							ui.Show(func() bool { return count > 0 }, func() {
								ui.Row().Style(s.Of(
									s.Padding(5, 9), s.Radius(999), s.Gap(4), s.Align(s.Center),
									s.Cursor(s.CursorPointer), s.Background(colPanel),
									s.BorderWidth(1), s.BorderColor(colLine),
									s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
									ui.Animate(softMotion),
									s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
								)).OnClick(a.clearCatalogFilters).Children(func() {
									ui.Icon(icClose).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(colMuted)))
									ui.Text(T("清除筛选")).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.NoWrap(true)))
								})
							})
						})
					}
				})
			}
		})
	})
}

func filterOptionChip(label string, active bool, drag *horizontalDrag, onClick func()) {
	el := ui.Row().Style(s.Of(
		s.MinHeight(32), s.PaddingX(13), s.Radius(999), s.Align(s.Center), s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active {
				bg := colPanel
				if isDarkPalette() {
					bg = colCard
				}
				return s.Of(
					s.Background(bg), s.BorderWidth(1), s.BorderColor(colLine),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
					s.Hover(s.Background(bg)),
				)
			}
			return s.Of(
				s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent),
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
			s.FontSize(12.5), s.NoWrap(true),
			ui.Animate(softMotion),
			s.FontWeight(func() style.Weight {
				if active {
					return style.Semibold
				}
				return style.Medium
			}),
			s.TextColor(func() style.Color {
				if active {
					return colText
				}
				return colMuted
			}),
		))
	})
}
