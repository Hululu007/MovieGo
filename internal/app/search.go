package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// searchSource counts the results one site returned.
type searchSource struct {
	Key   string
	Label string
	Count int
}

// Search page motion: results and filters ease between colors and shadows,
// lift under the pointer, and settle into place as each site answers.
var (
	searchCardMotion = &ui.Transition{
		Animation: ui.Snappy,
		Colors:    true, Opacity: true, Radius: true, Shadow: true, Pose: true,
		Position:     true,
		ExitDuration: 140 * time.Millisecond,
	}
	searchSoftMotion = &ui.Transition{Animation: ui.Snappy}
	searchTextMotion = ui.ContentTransition{Animation: ui.Snappy}
	searchNumMotion  = ui.ContentTransition{Numeric: true, Animation: ui.Snappy}
)

func (a *App) searchPage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.PaddingTop(navHeight))).Draw(a.drawSearchAurora).Children(func() {
		a.searchHeader()
		ui.Row().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Children(func() {
			a.searchSidebar()
			ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0))).Children(func() {
				ui.Show(func() bool { return a.searchState.Get() == "idle" }, func() {
					a.searchHint()
				})
				ui.Show(func() bool {
					return a.searchState.Get() == "loading" && len(a.searchCards.Get()) == 0
				}, func() {
					catLoadingBlock(catSearchGIF, T("正在搜索各站点，请稍候…"))
				})
				ui.Show(func() bool { return a.searchState.Get() == "empty" }, func() {
					a.searchEmpty()
				})
				ui.Show(func() bool { return len(a.searchCards.Get()) > 0 }, func() {
					a.searchResults()
				})
			})
		})
		a.searchStoppedBar()
	})
}

func (a *App) searchHeader() {
	// The bar eases toward the latest ratio instead of jumping per site.
	ratio := ui.AnimateTo(func() float32 {
		total := a.searchTotal.Get()
		if total <= 0 {
			return 0
		}
		return float32(a.searchDone.Get()) / float32(total)
	}, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
	ui.Row().Style(s.Of(s.Padding(20, 36, 14, 36), s.Gap(16), s.Align(s.End))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Show(func() bool { return strings.TrimSpace(a.searchSummary.Get()) != "" }, func() {
				ui.Text(func() string { return a.searchSummary.Get() }).Style(s.Of(
					s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted), s.MaxLines(1),
				)).ContentTransition(searchTextMotion)
			})
			ui.Text(func() string {
				q := strings.TrimSpace(a.query.Get())
				if q == "" {
					return T("搜索")
				}
				return fmt.Sprintf(T("“%s” 的搜索结果"), q)
			}).Style(s.Of(
				s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(2), s.LineHeight(1.2),
			)).ContentTransition(searchTextMotion)
		})
		ui.Show(func() bool { return a.searchState.Get() == "loading" }, func() {
			ui.Row().Style(s.Of(
				s.Gap(10), s.Align(s.Center), s.MinHeight(38), s.Padding(5, 14, 5, 14), s.Radius(999),
				s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
				ui.Animate(searchSoftMotion),
				s.Enter(s.Opacity(0), s.Y(6)),
				s.Exit(s.Opacity(0), s.Y(6)),
			)).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colInk)))
				ui.Text(func() string {
					total := a.searchTotal.Get()
					if total <= 0 {
						return T("搜索中…")
					}
					return fmt.Sprintf(T("搜索中 %d/%d"), a.searchDone.Get(), total)
				}).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.NoWrap(true))).ContentTransition(searchNumMotion)
				ui.ProgressBar(func() float64 { return float64(ratio.Get()) }).Style(s.Of(
					s.Width(150), s.Height(5), s.Radius(999), s.Background(colCard), s.TextColor(colInk),
				))
				ui.Button("").Label(T("停止")).Style(s.Of(
					s.Height(28), s.PaddingX(11), s.Radius(999), s.Align(s.Center), s.Cursor(s.CursorPointer),
					s.Background(colCard), s.BorderWidth(0), s.TextColor(colText),
					ui.Animate(searchSoftMotion),
					s.Hover(s.Background(colRaise)),
				)).OnClick(a.stopSearch).Children(func() {
					ui.Text(T("停止")).Style(s.Of(
						s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.NoWrap(true),
					))
				})
			})
		})
	})
}

// searchSidebar is the left column listing the source filters. It appears
// only once there is something to filter.
func (a *App) searchSidebar() {
	ui.Show(func() bool { return len(a.searchCards.Get()) > 0 }, func() {
		ui.Column().Style(s.Of(
			s.Width(240), s.Height(s.Fill), s.MinHeight(0), s.Padding(2, 12, 16, 36), s.Gap(4),
			ui.Animate(searchSoftMotion),
			s.Enter(s.Opacity(0), s.X(-10)),
			s.Exit(s.Opacity(0), s.X(-10)),
		)).Children(func() {
			ui.Text(T("站点筛选")).Style(s.Of(
				s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colFaint),
				s.Padding(4, 10, 8, 10), s.LetterSpacing(0.6),
			))
			ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Scrollbars(false).Children(func() {
				ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
					ui.Dynamic(func() {
						cards := a.searchCards.Get()
						a.searchFilterItem(T("全部"), "", len(cards))
						for _, src := range a.searchSourceCounts(cards) {
							a.searchFilterItem(src.Label, src.Key, src.Count)
						}
					})
				})
			})
		})
	})
}

// searchSourceCounts counts, over every source of every result, how many
// titles each site returned.
func (a *App) searchSourceCounts(cards []card) []searchSource {
	kinds := map[string]string{}
	for _, site := range a.sites.Get() {
		kinds[site.Key] = siteKindLabel(site.Kind())
	}
	counts := map[string]*searchSource{}
	var order []string
	for _, c := range cards {
		src := c.Vod
		key := src.SiteKey
		if key == "" {
			continue
		}
		entry := counts[key]
		if entry == nil {
			label := src.SiteName
			if kind := kinds[key]; kind != "" {
				label = label + "|" + kind
			}
			entry = &searchSource{Key: key, Label: label}
			counts[key] = entry
			order = append(order, key)
		}
		entry.Count++
	}
	out := make([]searchSource, 0, len(order))
	for _, key := range order {
		out = append(out, *counts[key])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func (a *App) searchFilterItem(label, key string, count int) {
	active := func() bool { return a.searchFilter.Get() == key }
	ui.Row().Style(s.Of(
		s.Gap(8), s.Align(s.Center), s.Padding(9, 12), s.Radius(11),
		s.BorderWidth(1), s.MinWidth(0), s.Cursor(s.CursorPointer),
		ui.Animate(searchSoftMotion),
		s.Dynamic(func() s.Attr {
			if active() {
				bg := colPanel
				if a.isDark() {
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
	)).OnClick(func() { a.searchFilter.Set(key) }).Children(func() {
		ui.Text(label).Style(s.Of(
			s.FontSize(13), s.MaxLines(1), s.Grow(1), s.MinWidth(0),
			ui.Animate(searchSoftMotion),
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
		ui.Text(strconv.Itoa(count)).Style(s.Of(
			s.FontSize(12), s.FontWeight(s.Medium), s.NoShrink(true),
			ui.Animate(searchSoftMotion),
			s.TextColor(func() style.Color {
				if active() {
					return colInk
				}
				return colFaint
			}),
		)).ContentTransition(searchNumMotion)
	})
}

// searchResults lists the results in two columns; a picked source shows
// that site's entry of every title it holds.
func (a *App) searchResults() {
	filtered := ui.NewMemoFunc(func() []card {
		cards := a.searchCards.Get()
		key := a.searchFilter.Get()
		if key == "" {
			return cards
		}
		var out []card
		for _, c := range cards {
			if c.Vod.SiteKey == key {
				out = append(out, c)
			}
		}
		return out
	}, nil)

	ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 24, 28, 16), s.MinWidth(0))).Scrollbars(false).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(14), s.GapY(12),
		)).Children(func() {
			ui.For(filtered, func(c card) string { return c.Key }, func(c card) {
				a.searchResultCard(c)
			})
		})
	})
}

func (a *App) searchResultCard(c card) {
	v := c.Vod
	cc := c
	hovered := ui.NewSignal(false)
	ui.Row().Style(s.Of(
		s.Padding(10, 12, 12, 10), s.Gap(14), s.Align(s.Center), s.Radius(16), s.MinWidth(0),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		s.Cursor(s.CursorPointer),
		s.Hover(
			s.Y(-2), s.Scale(1.008),
			s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: colShadow}),
		),
		ui.Animate(searchCardMotion),
		s.Enter(s.Opacity(0), s.Y(12), s.Scale(0.98)),
		s.Exit(s.Opacity(0), s.Scale(0.97)),
	)).OnHover(hovered.Set).OnClick(func() { a.openSearchResult(cc) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(64), s.Height(96), s.Radius(10), s.Overflow(s.Clip), s.NoShrink(true),
			s.Background(colRaise), s.Position(s.Relative),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: colShadow}),
		)).Children(func() {
			ui.Box().Style(s.Of(
				fillBoth,
				ui.Animate(searchSoftMotion),
				s.Dynamic(func() s.Attr {
					if hovered.Get() {
						return s.Of(s.Scale(1.06))
					}
					return s.Of(s.Scale(1))
				}),
			)).Children(func() {
				if posterAvailable(v.Pic) {
					posterImage(v.Pic, netimage.Options{MaxSide: 260, Placeholder: colRaise, Fit: ui.Cover}).Style(fillBoth)
				} else {
					posterFallback()
				}
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(5))).Children(func() {
			ui.RichText(func() {
				highlightTitle(v.Name, a.query.Peek())
			}).Style(s.Of(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1), s.LineHeight(1.25),
			))
			if meta := joinMeta(v.Year, v.TypeName, v.Area); meta != "" {
				ui.Text(meta).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint), s.MaxLines(1)))
			}
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.MinWidth(0), s.MarginTop(2))).Children(func() {
				if v.SiteName != "" {
					searchSiteChip(v.SiteName)
				}
				if v.Remarks != "" {
					ui.Text(v.Remarks).Style(s.Of(
						s.FontSize(12.5), s.TextColor(colMuted), s.MaxLines(1), s.Grow(1), s.MinWidth(0),
					))
				}
			})
		})
		ui.Box().Style(s.Of(
			s.Width(30), s.Height(30), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			ui.Animate(searchSoftMotion),
			s.Dynamic(func() s.Attr {
				if hovered.Get() {
					return s.Of(s.Background(colCard), s.X(2))
				}
				return s.Of(s.Background(s.Transparent), s.X(0))
			}),
		)).Children(func() {
			ui.Icon(icNext).Style(s.Of(
				s.Width(16), s.Height(16),
				ui.Animate(searchSoftMotion),
				s.TextColor(func() style.Color {
					if hovered.Get() {
						return colInk
					}
					return colFaint
				}),
			))
		})
	})
}

// searchSiteChip is the small source tag on a result card.
func searchSiteChip(name string) {
	ui.Row().Style(s.Of(
		s.MinHeight(22), s.PaddingX(9), s.Radius(7), s.Align(s.Center),
		s.Background(colCard), s.NoShrink(true),
	)).Children(func() {
		ui.Text(name).Style(s.Of(
			s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colMuted), s.NoWrap(true),
		))
	})
}

// highlightTitle writes name as runs, the parts that match the query in the
// ink color.
func highlightTitle(name, query string) {
	q := strings.TrimSpace(query)
	if q == "" {
		ui.Text(name)
		return
	}
	rest := name
	for {
		i := indexFold(rest, q)
		if i < 0 {
			break
		}
		if i > 0 {
			ui.Text(rest[:i])
		}
		ui.Text(rest[i : i+len(q)]).Style(s.Of(s.TextColor(colInk)))
		rest = rest[i+len(q):]
	}
	if rest != "" {
		ui.Text(rest)
	}
}

// indexFold finds query in s, ignoring case, at a byte offset that is valid
// for both strings; it returns -1 when the lengths of the folded strings
// differ, so a title is left plain rather than cut wrongly.
func indexFold(s, query string) int {
	lower, lowerQuery := strings.ToLower(s), strings.ToLower(query)
	if len(lower) != len(s) || len(lowerQuery) != len(query) {
		return -1
	}
	return strings.Index(lower, lowerQuery)
}

// searchStoppedBar tells that the search was stopped and offers to run it again.
func (a *App) searchStoppedBar() {
	ui.Show(func() bool { return a.searchState.Get() == "stopped" }, func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Padding(6, 24, 14, 24), s.Align(s.Center),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Grow(1), s.MinHeight(46), s.Padding(6, 14, 6, 14), s.Gap(10), s.Align(s.Center), s.Radius(14),
				s.Background(colNoticeBg), s.BorderWidth(1), s.BorderColor(colNoticeLine),
				ui.Animate(searchSoftMotion),
				s.Enter(s.Opacity(0), s.Y(8)),
				s.Exit(s.Opacity(0), s.Y(8)),
			)).Children(func() {
				ui.Icon(icInfo).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(colAmber)))
				ui.Text(func() string { return a.searchSummary.Get() }).Style(s.Of(
					s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.Grow(1), s.MaxLines(3),
				)).ContentTransition(searchTextMotion)
				ui.Button("").Label(T("重试")).Style(s.Of(
					s.Height(32), s.PaddingX(14), s.Radius(999), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer),
					s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colNoticeLine),
					ui.Animate(searchSoftMotion),
					s.Hover(s.Background(colCard)),
				)).OnClick(a.runSearch).Children(func() {
					ui.Icon(icRefresh).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
					ui.Text(T("重试")).Style(s.Of(
						s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.NoWrap(true),
					))
				})
			})
		})
	})
}

func (a *App) searchEmpty() {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(460), s.MaxWidth(460), s.Padding(30, 28, 30, 28), s.Gap(10), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: colShadow}),
			ui.Animate(searchSoftMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(56), s.Height(56), s.Radius(18), s.Background(colCard),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				ui.Icon(icSearch).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colFaint)))
			})
			ui.Text(T("没有找到相关影片")).Style(s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(T("换个关键词，或切换到「全部站点」再试一次")).Style(s.Of(
				s.FontSize(13), s.TextColor(colMuted), s.LineHeight(1.6), s.TextAlign(s.Center),
			))
		})
	})
}

func (a *App) searchHint() {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(40))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(520), s.MaxWidth(520), s.Padding(32, 30, 30, 30), s.Gap(12), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: colShadow}),
			ui.Animate(searchSoftMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(60), s.Height(60), s.Radius(18), s.Background(colWash),
				s.Align(s.Center), s.Justify(s.Center),
			)).Draw(a.drawSearchOrb).Children(func() {
				ui.Icon(icSearch).Style(s.Of(s.Width(26), s.Height(26), s.TextColor(colInk)))
			})
			ui.Text(T("搜索影片")).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
			ui.Text(T("支持在全部站点或当前站点中搜索。全部站点模式会并行查询，结果会边搜边显示。")).Style(s.Of(
				s.FontSize(13.5), s.TextColor(colMuted), s.LineHeight(1.7), s.TextAlign(s.Center),
			))
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.Justify(s.Center), s.MarginTop(4))).Children(func() {
				for _, tip := range []string{T("片名关键词"), T("演员姓名"), T("导演姓名")} {
					ui.Text(tip).Style(s.Of(
						s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colMuted),
						s.Background(colCard), s.Padding(6, 12), s.Radius(999), s.NoWrap(true),
						ui.Animate(searchSoftMotion),
						s.Hover(s.Background(colRaise), s.TextColor(colText)),
					))
				}
			})
		})
	})
}
