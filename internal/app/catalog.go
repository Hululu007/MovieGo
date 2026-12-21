package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

// catalogPage is the library: the active site's categories, filters and
// posters, the content the home page used to show.
func (a *App) catalogPage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.PaddingTop(navHeight))).Draw(a.drawSearchAurora).Children(func() {
		ui.Row().Style(s.Of(s.Padding(20, 36, 14, 36), s.Gap(12), s.Align(s.End))).Children(func() {
			ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.Text(func() string {
					name := a.configName.Get()
					if name == "" {
						return T("导入一个 TVBox 配置，开始探索海量影视")
					}
					return fmt.Sprintf(T("%s · %d 个可用站点"), name, len(a.sites.Get()))
				}).Style(s.Of(
					s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted), s.MaxLines(1),
				)).ContentTransition(textMotion)
				ui.Text(T("片库")).Style(s.Of(
					s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colText), s.LineHeight(1.2),
				))
			})
			ui.Show(func() bool { return len(a.sites.Get()) > 0 }, func() {
				a.siteSwitchButton()
			})
			iconButton(icRefresh, T("刷新"), func() { a.refreshHome() })
		})

		ui.Show(func() bool { return a.configName.Get() != "" && len(a.cats.Get()) > 0 }, func() {
			scroll := ui.NewScrollState()
			drag := newHorizontalDrag(scroll)
			ui.Row().TrackScroll(scroll).Style(s.Of(s.Overflow(s.ScrollX), s.Padding(4, 36, 10, 36), s.Gap(8), s.Align(s.Center))).OnPointer(drag.onPointer).Scrollbars(false).Children(func() {
				selectChip(T("推荐"), func() bool { return a.activeCat.Get() == "" }, drag, func() {
					a.selectCategory(moviego.Category{})
				})
				ui.For(a.cats, func(c moviego.Category) string { return c.ID + "|" + c.Name }, func(c moviego.Category) {
					cat := c
					selectChip(cat.Name, func() bool { return a.activeCat.Get() == cat.ID }, drag, func() {
						a.selectCategory(cat)
					})
				})
			})
			a.catalogFilterBar()
		})

		ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Children(func() {
			ui.Show(func() bool {
				return a.configName.Get() == "" && !a.homeLoading.Get() && !a.configBusy.Get() && a.homeError.Get() == ""
			}, func() {
				a.welcomeView()
			})
			ui.Show(func() bool {
				return a.configName.Get() == "" && !a.homeLoading.Get() && a.homeError.Get() != ""
			}, func() {
				errorBlock(a.homeError.Peek(), T("配置源"), a.openConfigManagement)
			})
			ui.Show(func() bool {
				return a.configName.Get() != "" && a.homeLoading.Get() && len(a.cards.Get()) == 0
			}, func() {
				catLoadingBlock(catHomeGIF, T("正在加载首页内容…"))
			})
			ui.Show(func() bool {
				return a.configName.Get() != "" && !a.homeLoading.Get() && a.homeError.Get() != "" && len(a.cards.Get()) == 0
			}, func() {
				errorBlock(a.homeError.Peek(), T("重试"), a.refreshHome)
			})
			ui.Show(func() bool {
				return a.configName.Get() != "" && !a.homeLoading.Get() && a.homeError.Get() == ""
			}, func() {
				a.catalogContent()
			})
		})
	})
}

// siteSwitchButton opens the site picker.
func (a *App) siteSwitchButton() {
	ui.Button("").Label(T("切换站点")).Style(s.Of(
		s.Height(36), s.Padding(0, 14), s.Radius(999), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
		ui.Animate(softMotion),
		s.Hover(s.Background(colCard), s.BorderColor(colLineHi), s.Y(-1)),
	)).OnClick(func() {
		a.siteFilter.Set("")
		a.showSitePicker.Set(true)
	}).Children(func() {
		ui.Text(func() string {
			if n := a.siteName.Get(); n != "" {
				return n
			}
			return T("选择站点")
		}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.MaxLines(1), s.MaxWidth(170)))
		ui.Icon(icDown).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colFaint)))
	})
}

func (a *App) catalogContent() {
	ui.ScrollView().Style(s.Of(s.Grow(1), s.Padding(4, 36, 28, 36), s.MinWidth(0))).Scrollbars(false).Children(func() {
		ui.Column().Style(s.Of(s.Gap(18), s.MinWidth(0))).Children(func() {
			ui.Show(func() bool { return len(a.cards.Get()) > 0 }, func() {
				a.gridHeader()
			})
			ui.Show(func() bool { return len(a.cards.Get()) > 0 }, func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(168))), s.Gap(18),
				)).Children(func() {
					ui.For(a.cards, func(c card) string { return c.Key }, func(c card) {
						cc := c
						posterCard(cc.Vod, false, func() { a.openVod(cc.Vod, false) })
					})
				})
			})
			ui.Show(func() bool {
				return len(a.cards.Get()) == 0 && !a.homeLoading.Get() && a.homeError.Get() == ""
			}, func() {
				emptyBlock(icFilm, T("这里还没有内容"), T("换一个分类或站点再试试"), T("刷新"), a.refreshHome)
			})
			ui.Show(func() bool { return a.activeCat.Get() != "" && len(a.cards.Get()) > 0 }, func() {
				a.moreBlock()
			})
		})
	})
}

func (a *App) gridHeader() {
	ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
		ui.Text(func() string {
			if name := a.activeCatName.Get(); name != "" {
				return name
			}
			return T("为你推荐")
		}).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
		ui.Text(func() string {
			n := len(a.cards.Get())
			if total := a.total.Get(); total > n {
				return fmt.Sprintf(T("已显示 %d / 共 %d 部"), n, total)
			}
			return fmt.Sprintf(T("共 %d 部"), n)
		}).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint))).ContentTransition(numMotion)
		ui.Box().Style(s.Grow(1))
		ui.Text(func() string {
			p, pc := a.page.Get(), a.pageCount.Get()
			if pc > 1 {
				return fmt.Sprintf(T("第 %d / %d 页"), p, pc)
			}
			return ""
		}).Style(s.Of(s.FontSize(12.5), s.TextColor(colFaint))).ContentTransition(numMotion)
	})
}

func (a *App) moreBlock() {
	ui.Column().Style(s.Of(s.Align(s.Center), s.Gap(10), s.PaddingY(8))).Children(func() {
		ui.Show(func() bool { return a.moreError.Get() != "" }, func() {
			ui.Text(func() string { return a.moreError.Get() }).Style(s.Of(s.FontSize(12.5), s.TextColor(colRed)))
		})
		ui.Show(func() bool { return a.loadingMore.Get() }, func() {
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
				ui.Text(T("正在加载更多…")).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted)))
			})
		})
		ui.Show(func() bool {
			return !a.loadingMore.Get() && (a.page.Get() < a.pageCount.Get() || a.moreError.Get() != "")
		}, func() {
			ghostAction(icDown, T("加载更多")).OnClick(func() { a.homeMore() })
		})
		ui.Show(func() bool {
			return !a.loadingMore.Get() && a.moreError.Get() == "" && a.page.Get() >= a.pageCount.Get()
		}, func() {
			ui.Text(T("已加载全部内容")).Style(s.Of(s.FontSize(12), s.TextColor(colFaint)))
		})
	})
}

func (a *App) welcomeView() {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(32))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(520), s.MaxWidth(520), s.Padding(32, 30, 30, 30), s.Gap(12), s.Align(s.Center), s.Radius(20),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: colShadow}),
			ui.Animate(softMotion),
			s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(60), s.Height(60), s.Radius(18), s.Align(s.Center), s.Justify(s.Center),
				s.Background(colWash),
			)).Draw(a.drawSearchOrb).Children(func() {
				ui.Icon(icPlay).Style(s.Of(s.Width(26), s.Height(26), s.TextColor(colInk)))
			})
			ui.Text(T("欢迎使用 MovieGo")).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
			ui.Text(T("导入一个 TVBox 配置即可开始。支持远程链接、本地文件、Base64、图片隐写与加密配置，多仓配置会提示选择仓库。")).Style(s.Of(
				s.FontSize(13.5), s.TextColor(colMuted), s.LineHeight(1.7), s.TextAlign(s.Center),
			))
			primaryAction(icLink, T("导入配置")).OnClick(a.openConfigManagement)
			ui.Text(T("配置、观看记录与收藏只保存在本机")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
		})
	})
}
