package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/store"
)

// searchDropdown is the panel that drops from the navigation search field:
// hot titles and search history while the field is empty, and a quick search
// row while it holds a query.
func (a *App) searchDropdown(panel ui.Element) {
	panel.Style(s.Of(
		s.Padding(0), s.MinWidth(0), s.Background(colPop),
		s.BorderWidth(1), s.BorderColor(colLine), s.Radius(16),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 40, Color: colShadow}),
		s.Overflow(s.Clip),
		ui.Animate(softMotion),
	))
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(0), s.MinWidth(0))).Children(func() {
		ui.Dynamic(func() {
			q := strings.TrimSpace(a.query.Get())
			if q != "" {
				a.searchQuickRow(q)
				return
			}
			a.searchHotSection()
			a.searchHistorySection()
		})
	})
}

// searchQuickRow offers a one-click search for the text typed in the field.
func (a *App) searchQuickRow(q string) {
	ui.Column().Style(s.Of(s.Padding(14), s.Gap(10), s.MinWidth(0))).Children(func() {
		ui.Text(T("搜索")).Style(s.Of(
			s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colFaint), s.LetterSpacing(0.6),
		))
		ui.Row().Style(s.Of(
			s.MinHeight(44), s.Padding(0, 12), s.Radius(12), s.Gap(9), s.Align(s.Center),
			s.Background(colBg), s.BorderWidth(1), s.BorderColor(s.Transparent),
			ui.Animate(softMotion),
			s.Hover(s.Background(colCard), s.BorderColor(colLine)),
			s.Cursor(s.CursorPointer),
		)).OnClick(func() { a.searchTerm(q) }).Children(func() {
			ui.Icon(icSearch).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colMuted)))
			ui.Text(fmt.Sprintf(T("搜索 “%s”"), q)).Style(s.Of(
				s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.MaxLines(1),
			))
			ui.Text("Enter").Style(s.Of(
				s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(colFaint),
				s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
				s.Padding(2, 7), s.Radius(6), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow}),
			))
		})
	})
}

// hotSearchTitles returns the hot search titles, falling back to the home
// rails while the hot list is not loaded yet.
func (a *App) hotSearchTitles() []string {
	seen := map[string]bool{}
	var out []string
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if titles := a.hotSearch.Get(); len(titles) > 0 {
		for _, t := range titles {
			add(t)
		}
		return out
	}
	for _, it := range a.hotTV.Get() {
		add(it.Title)
	}
	for _, it := range a.hotMovies.Get() {
		add(it.Title)
	}
	return out
}

func (a *App) searchHotSection() {
	ui.Column().Style(s.Of(s.Padding(14, 14, 14, 10), s.Gap(8), s.MinWidth(0))).Children(func() {
		ui.Text(T("热搜")).Style(s.Of(
			s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colFaint),
			s.Padding(0, 2), s.LetterSpacing(0.6),
		))
		ui.Dynamic(func() {
			all := a.hotSearchTitles()
			if len(all) == 0 {
				ui.Text(T("暂无热搜")).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint), s.PaddingY(6)))
				return
			}
			limit := a.hotCount.Get()
			if limit <= 0 {
				limit = 10
			}
			if limit > len(all) {
				limit = len(all)
			}
			shown := all[:limit]
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(6), s.GapY(2),
			)).Children(func() {
				for i, term := range shown {
					a.hotSearchItem(i+1, term)
				}
			})
			ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.End))).Children(func() {
				if len(shown) >= len(all) {
					ui.Text(T("已显示全部热搜")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
				} else {
					ui.Row().Style(s.Of(
						s.Padding(5, 12), s.Radius(999), s.Cursor(s.CursorPointer),
						ui.Animate(softMotion),
						s.Hover(s.Background(colBg)),
					)).OnClick(func() {
						a.hotCount.Set(a.hotCount.Peek() + 10)
					}).Children(func() {
						ui.Text(T("更多")).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted)))
					})
				}
			})
		})
	})
}

func (a *App) hotSearchItem(rank int, term string) {
	rankColor := colFaint
	switch rank {
	case 1:
		rankColor = style.Hex("#E24C4B")
	case 2:
		rankColor = style.Hex("#E87E36")
	case 3:
		rankColor = style.Hex("#BA8D28")
	}
	ui.Row().Style(s.Of(
		s.Padding(6, 8), s.Radius(10), s.Gap(2), s.Align(s.Center),
		ui.Animate(softMotion),
		s.Hover(s.Background(colBg), s.X(2)), s.Cursor(s.CursorPointer), s.MinWidth(0),
	)).OnClick(func() { a.searchTerm(term) }).Children(func() {
		ui.Text(strconv.Itoa(rank)).Style(s.Of(
			s.Width(24), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(rankColor), s.NoWrap(true),
		))
		ui.Text(term).Style(s.Of(
			s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.MaxLines(1),
		))
	})
}

func (a *App) searchHistorySection() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 6, 14, 14), s.Gap(10), s.MinWidth(0),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(colLine),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Align(s.Center))).Children(func() {
			ui.Text(T("搜索历史")).Style(s.Of(
				s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colFaint), s.Grow(1), s.LetterSpacing(0.6),
			))
			ui.Dynamic(func() {
				if len(a.searchHistory.Get()) == 0 {
					return
				}
				ui.Row().Style(s.Of(
					s.Padding(4, 9), s.Radius(999), s.Cursor(s.CursorPointer),
					ui.Animate(softMotion),
					s.Hover(s.Background(colBg)),
				)).OnClick(a.clearSearchHistory).Children(func() {
					ui.Text(T("清空历史")).Style(s.Of(s.FontSize(12), s.TextColor(colMuted)))
				})
			})
		})
		ui.Dynamic(func() {
			hist := a.searchHistory.Get()
			if len(hist) == 0 {
				ui.Text(T("暂无搜索历史")).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint), s.PaddingY(4)))
				return
			}
			ui.Row().Style(s.Of(s.Wrap(true), s.Gap(8), s.MinWidth(0))).Children(func() {
				for _, term := range hist {
					h := term
					ui.Row().Style(s.Of(
						s.MinHeight(30), s.Padding(0, 4, 0, 11), s.Radius(999),
						s.Background(colBg), s.BorderWidth(1), s.BorderColor(colLine),
						s.Gap(4), s.Align(s.Center), s.NoShrink(true),
						ui.Animate(softMotion),
						s.Hover(s.Background(colCard), s.BorderColor(colLineHi)),
					)).Children(func() {
						ui.Row().Style(s.Of(
							s.Padding(0, 5), s.Align(s.Center), s.Cursor(s.CursorPointer),
						)).OnClick(func() { a.searchTerm(h) }).Children(func() {
							ui.Text(h).Style(s.Of(
								s.FontSize(12.5), s.TextColor(colText), s.MaxLines(1), s.MaxWidth(220),
							))
						})
						ui.Row().Style(s.Of(
							s.Width(20), s.Height(20), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							ui.Animate(softMotion),
							s.Hover(s.Background(colLine)),
						)).OnClick(func() { a.removeSearchHistory(h) }).Children(func() {
							ui.Icon(icClose).Style(s.Of(s.Width(11), s.Height(11), s.TextColor(colMuted)))
						})
					})
				}
			})
		})
	})
}

// searchTerm puts a hot title or a history entry into the field and searches.
func (a *App) searchTerm(term string) {
	term = strings.TrimSpace(term)
	if term == "" {
		return
	}
	a.query.Set(term)
	a.showSearchPanel.Set(false)
	a.searchFromNav()
}

// addSearchHistory keeps the newest ten distinct search terms.
func (a *App) addSearchHistory(term string) {
	term = strings.TrimSpace(term)
	if term == "" {
		return
	}
	next := []string{term}
	for _, h := range a.searchHistory.Peek() {
		if h != term && len(next) < 10 {
			next = append(next, h)
		}
	}
	a.searchHistory.Set(next)
	_ = a.store.UpdateSettings(func(st *store.Settings) { st.SearchHistory = next })
}

func (a *App) removeSearchHistory(term string) {
	cur := a.searchHistory.Peek()
	next := make([]string, 0, len(cur))
	for _, h := range cur {
		if h != term {
			next = append(next, h)
		}
	}
	if len(next) == len(cur) {
		return
	}
	a.searchHistory.Set(next)
	_ = a.store.UpdateSettings(func(st *store.Settings) { st.SearchHistory = next })
}

func (a *App) clearSearchHistory() {
	if len(a.searchHistory.Peek()) == 0 {
		return
	}
	a.searchHistory.Set(nil)
	_ = a.store.UpdateSettings(func(st *store.Settings) { st.SearchHistory = nil })
}
