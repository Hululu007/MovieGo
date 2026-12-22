package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
	"moviego/internal/store"
)

// navHeight is the height of the top navigation bar; pages other than the
// home page start below it, while the home hero shows through it.
const navHeight = 52

// View builds the window's root view once.
func (a *App) View() {
	c := ui.Current()
	a.ctx = c
	c.SetThemes(appLightTheme(), appDarkTheme())
	a.applyThemePreference(c)
	sysLocale := c.Locale()

	ui.Shortcut(0, ui.KeyEscape, func() {
		if !a.playerOpen.Peek() {
			return
		}
		if a.showSitePicker.Peek() || a.showDepot.Peek() {
			return
		}
		if a.danmakuOpen != nil && a.danmakuOpen.Peek() {
			a.hideDanmakuPanel()
			a.showPlayerChrome()
			return
		}
		a.closePlayer()
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.playerOpen.Peek() {
			a.togglePlay()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if a.playerOpen.Peek() {
			a.seekRelative(-10)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if a.playerOpen.Peek() {
			a.seekRelative(10)
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if a.playerOpen.Peek() {
			a.toggleFullscreen()
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if a.playerOpen.Peek() {
			a.muted.Set(!a.muted.Peek())
			a.showPlayerChrome()
		}
	})
	ui.Shortcut(0, ui.KeyD, func() {
		if a.playerOpen.Peek() && !a.isLivePlayback() {
			a.toggleDanmaku()
		}
	})
	ui.Watch(a.autoNext.Get, func(v, prev bool) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoNext = v })
	})
	ui.Watch(a.closeToTray.Get, func(v, prev bool) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.CloseToTray = v })
	})
	ui.Watch(a.language.Get, func(v, prev string) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.Language = v })
	})
	ui.Watch(a.appearance.Get, func(v, prev int) {
		if v == prev {
			return
		}
		a.applyThemePreference(c)
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.Appearance = appearanceValue(v) })
	})
	ui.Watch(a.volumeNorm.Get, func(v, prev bool) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.VolumeNormalize = v })
	})
	ui.Watch(a.cacheLimit.Get, func(v, prev string) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.CacheLimitMB = parseMB(v) })
		a.enforceCacheLimit()
		a.refreshCacheSize()
	})
	ui.Watch(a.autoUpdate.Get, func(v, prev bool) {
		if v == prev {
			return
		}
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoUpdate = v })
		if v {
			a.maybeAutoCheckUpdate()
		}
	})

	ui.DynamicOn(func() bool { return c.Theme().Dark }, func(dark bool) {
		applyPalette(dark)
		if a.win != nil {
			_ = a.win.SetBackgroundColor(paletteFor(dark).windowBg)
		}
		ui.DynamicOn(a.language.Get, func(pref string) {
			setUILanguage(resolveUILanguage(pref, sysLocale))
			ui.Box().Style(s.Of(fillBoth, s.Background(colBg), s.Position(s.Relative))).OnPointerMove(func(x, y float32) {
				// Tracked for the player's opening animation, which grows
				// out of the point it was opened from.
				a.pointerX, a.pointerY, a.pointerSeen = x, y, true
			}).Children(func() {
				a.shell()
				ui.Show(a.playerOpen, func() {
					a.playerView()
				})
				a.sitePickerDialog()
				a.depotDialog()
				a.settingsDialog()
				a.actorDialog()
				a.spiderDialogView()
			})
		})
	})

	a.pollBridge()
	a.startSpiderUIPoll()
	c.Post(a.loadHomeFeeds)
	c.Post(a.ensureHistoryArtworks)
	a.startHeroTimer()
	go func() {
		c.Post(a.ensureBooted)
	}()
}

func (a *App) navigate(route string) {
	if route != routeDetail {
		a.detailGen.Add(1)
		a.detail.Set(nil)
	}
	if route != routeSearch {
		a.searchBackDetail = false
	}
	if route == routeMine {
		a.refreshLibrary()
	}
	if route == routeLive && a.liveState.Peek() == nil {
		a.loadLive()
	}
	a.route.Set(route)
}

func (a *App) shell() {
	ui.Box().Style(s.Of(fillBoth, s.Background(colBg), s.Position(s.Relative))).Children(func() {
		ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.MinHeight(0))).Children(func() {
			ui.DynamicOn(a.route.Get, func(route string) {
				switch route {
				case routeSearch:
					a.searchPage()
				case routeCatalog:
					a.catalogPage()
				case routeMine:
					a.minePage()
				case routeDetail:
					a.detailPage()
				case routeFolder:
					a.folderPage()
				case routeLive:
					a.livePage()
				default:
					a.homePage()
				}
			})
		})
		a.topNav()
	})
}

// navOnHero reports whether the navigation bar sits on a full-bleed hero
// (home or detail), where it is see-through with light text instead of dark
// text on the page background.
func (a *App) navOnHero() bool {
	switch a.route.Get() {
	case routeHome:
		return a.homeScroll.Y() < 24
	case routeDetail:
		d := a.detail.Get()
		y := float32(0)
		if a.detailScroll != nil {
			y = a.detailScroll.Y()
		}
		return d != nil && d.Detail != nil && !d.Loading && !d.Waiting && y < detailHeroHeight-navHeight
	}
	return false
}

// navSolid reports whether the navigation bar needs a solid surface: the
// page scrolls its own content under the bar. A detail page still loading
// or failed has no hero yet, so the bar stays transparent over the page
// backdrop, as it does on the other pages.
func (a *App) navSolid() bool {
	switch a.route.Get() {
	case routeHome:
		return !a.navOnHero()
	case routeDetail:
		d := a.detail.Get()
		if d == nil || d.Detail == nil || d.Loading || d.Waiting {
			return false
		}
		return !a.navOnHero()
	}
	return false
}

func (a *App) topNav() {
	ui.Row().DragWindow().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(navHeight),
		s.PaddingX(16), s.Gap(12), s.Align(s.Center), s.ZIndex(5),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if a.navOnHero() {
				return s.Of(ui.GradientFill(ui.LinearGradient{
					From: s.RGBA(11, 12, 15, 0.76), To: s.Transparent, Angle: 180,
				}))
			}
			// Home and detail scroll content under the bar, so once the hero
			// has scrolled away give it a solid background to keep the tabs
			// readable. Other pages (and a detail page still loading) leave it
			// transparent so the page backdrop runs through without a seam.
			if a.navSolid() {
				return s.Of(s.Background(colBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colLine))
			}
			return s.Of(s.Background(s.Transparent))
		}),
	)).Children(func() {
		ui.Show(func() bool {
			route := a.route.Get()
			return route == routeDetail || route == routeFolder || route == routeSearch
		}, func() {
			a.navIconButton(icBack, T("返回"), a.navBack)
		})
		a.navBrand()
		a.navTabs()
		ui.Box().Style(s.Grow(1))
		a.navUpdateBadge()
		a.navSearch()
		ui.Box().Style(s.Grow(1))
		a.navActions()
	})
}

// navBack leaves the page the navigation bar was opened over.
func (a *App) navBack() {
	switch a.route.Peek() {
	case routeDetail:
		a.detailBack()
	case routeFolder:
		a.folderBack()
	case routeSearch:
		if a.searchBackDetail {
			a.searchBackDetail = false
			if a.detail.Peek() != nil {
				a.navigate(routeDetail)
				return
			}
		}
		prev := a.prevRoute.Peek()
		if prev == "" || prev == routeSearch {
			prev = routeHome
		}
		a.navigate(prev)
	}
}

func (a *App) navBrand() {
	ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() {
		a.navigate(routeHome)
	}).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(24), s.Height(24), s.Radius(7), s.Overflow(s.Clip), s.NoShrink(true),
		)).Children(func() {
			if logo := brandLogoImage(); logo != nil {
				ui.Image(func() ui.ImageSource { return logo }).Fit(ui.Cover).Style(fillBoth)
			} else {
				ui.Box().Style(s.Of(fillBoth, s.Align(s.Center), s.Justify(s.Center), s.Background(colAccent))).Children(func() {
					ui.Icon(icPlay).Style(s.Of(s.Width(10), s.Height(10), s.TextColor(colOnAccent)))
				})
			}
		})
		ui.Text("MovieGo").Style(s.Of(
			s.FontSize(15), s.FontWeight(s.Semibold), s.NoWrap(true),
			s.TextColor(func() style.Color {
				if a.navOnHero() {
					return ovForeground
				}
				return colText
			}),
		))
	})
}

func (a *App) navTabs() {
	ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center), s.Height(s.Fill))).Children(func() {
		a.navTab(T("首页"), routeHome)
		a.navTab(T("片库"), routeCatalog)
		a.navTab(T("直播"), routeLive)
		a.navTab(T("我的"), routeMine)
	})
}

// navHoverLayer is the plain highlight behind a nav item, the same rounded
// rect the window buttons light up with: it appears as soon as the pointer
// enters, with no transition. It is pinned over the item, so the item itself
// needs Position(Relative) and Group().
func (a *App) navHoverLayer(radius float32) style.Attr {
	return s.Of(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
		s.Radius(radius),
		s.Opacity(0),
		s.GroupHover(s.Opacity(1)),
		s.Background(func() style.Color {
			if a.navOnHero() {
				return ovFillHover
			}
			return colRaise
		}),
	)
}

func (a *App) navTab(label, target string) {
	active := func() bool {
		route := a.route.Get()
		if route == routeDetail || route == routeFolder {
			route = a.prevRoute.Get()
		}
		return route == target
	}
	ui.Column().Style(s.Of(
		s.Position(s.Relative),
		s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center),
		s.PaddingX(12), s.Cursor(s.CursorPointer),
	)).Group().OnClick(func() { a.navigate(target) }).Children(func() {
		ui.Box().Style(s.Of(s.Position(s.Relative))).Children(func() {
			ui.Box().Style(s.Of(a.navHoverLayer(8), s.Top(-9), s.Bottom(-9), s.Left(-10), s.Right(-10)))
			ui.Text(label).Style(s.Of(
				s.FontSize(14), s.NoWrap(true),
				s.FontWeight(func() style.Weight {
					if active() {
						return style.Semibold
					}
					return style.Medium
				}),
				s.TextColor(func() style.Color {
					if a.navOnHero() {
						return ovForeground
					}
					if active() {
						return colText
					}
					return colMuted
				}),
				s.Dynamic(func() s.Attr {
					if a.navOnHero() {
						return s.Of(s.GroupHover(s.TextColor(ovForeground)))
					}
					return s.Of(s.GroupHover(s.TextColor(colText)))
				}),
			))
		})
		ui.Box().Style(s.Of(
			s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(10),
			s.Width(20), s.Height(3), s.Radius(999),
			ui.Animate(softMotion),
			s.Background(func() style.Color {
				if !active() {
					return s.Transparent
				}
				if a.navOnHero() {
					return ovForeground
				}
				return colInk
			}),
		))
	})
}

func (a *App) navSearch() {
	row := ui.Row().Style(s.Of(
		s.Width(420), s.MaxWidth(420), s.Height(34), s.Radius(999), s.BorderWidth(1),
		s.Align(s.Center),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if a.navOnHero() {
				return s.Of(s.Background(ovFill), s.BorderColor(ovLine), s.Hover(s.Background(ovFillHover)))
			}
			if a.showSearchPanel.Get() {
				return s.Of(s.Background(colPanel), s.BorderColor(colLineHi))
			}
			return s.Of(s.Background(colPanel), s.BorderColor(colLine), s.Hover(s.BorderColor(colLineHi)))
		}),
	)).OnClick(func() {
		a.showSearchPanel.Set(true)
	}).Children(func() {
		// SearchField draws its own magnifier at the start and pads for it.
		field := ui.SearchField(a.query).
			Placeholder(T("搜索全网影片…")).
			OnSubmit(func() {
				a.showSearchPanel.Set(false)
				a.searchFromNav()
			}).
			Label(T("搜索影片")).
			Style(s.Of(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.Background(s.Transparent), s.BorderWidth(0),
				s.FontSize(13), s.Padding(0, 26, 0, 28),
				s.TextColor(func() style.Color {
					if a.navOnHero() {
						return ovForeground
					}
					return colText
				}),
				// The hero backdrop is dark, so keep the placeholder light
				// while the bar floats over it.
				s.PlaceholderColor(func() style.Color {
					if a.navOnHero() {
						return s.RGBA(255, 255, 255, 0.82)
					}
					return colMuted
				}),
			))
		field.OnFocus(func(focused bool) {
			if focused {
				a.showSearchPanel.Set(true)
			}
		})
		field.OnClick(func() {
			a.showSearchPanel.Set(true)
		})
	})
	ui.PopoverBase(row, a.showSearchPanel, func(panel ui.Element) {
		a.searchDropdown(panel)
	}, ui.Placement{Side: ui.SideBottom, Offset: 6, MatchWidth: true})
}

func (a *App) navActions() {
	ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
		a.navIconButton(func() *ui.SVG {
			if a.isDark() {
				return icSun
			}
			return icMoon
		}, T("切换外观"), func() { a.toggleAppearance() })
		a.navIconButton(icSettings, T("设置"), func() { a.openSettings() })
		a.navWindowButtons()
	})
}

// navUpdateBadge shows that a newer version was found, next to the search
// box in the top bar. Clicking it opens the update section of the settings.
func (a *App) navUpdateBadge() {
	visible := func() bool {
		if a.updateAvail.Get() == "" {
			return false
		}
		switch a.updateState.Get() {
		case "available", "downloading", "installing", "installError":
			return true
		}
		return false
	}
	ui.Show(visible, func() {
		ver := a.updateAvail.Get()
		label := fmt.Sprintf(T("发现新版本 %s"), ver)
		ui.Button("").Label(label).Style(s.Of(
			s.Height(30), s.Padding(0, 12), s.Radius(999), s.BorderWidth(1),
			s.Gap(7), s.Align(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer),
			ui.Animate(softMotion),
			s.Dynamic(func() s.Attr {
				if a.navOnHero() {
					return s.Of(
						s.Background(ovFill), s.BorderColor(ovLine),
						s.Hover(s.Background(ovFillHover)),
					)
				}
				return s.Of(
					s.Background(colPanel), s.BorderColor(colLine),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
					s.Hover(s.Background(colRaise), s.BorderColor(colLineHi)),
				)
			}),
		)).OnClick(func() {
			a.openSettings(settingsTabUpdate)
		}).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(7), s.Height(7), s.Radius(999), s.Background(colGreen), s.NoShrink(true),
			))
			ui.Text(label).Style(s.Of(
				s.FontSize(12.5), s.FontWeight(s.Medium), s.NoWrap(true),
				s.TextColor(func() style.Color {
					if a.navOnHero() {
						return ovForeground
					}
					return colText
				}),
			))
			ui.Icon(icDown).Style(s.Of(
				s.Width(13), s.Height(13),
				s.TextColor(func() style.Color {
					if a.navOnHero() {
						return ovForeground
					}
					return colMuted
				}),
			))
		})
	})
}

// navWindowButtons draws the minimize, maximize and close buttons of the
// hidden title bar, in the same row as the navigation.
func (a *App) navWindowButtons() {
	ui.Box().Style(s.Of(s.Width(1), s.Height(20), s.MarginX(6), s.Background(func() style.Color {
		if a.navOnHero() {
			return ovLine
		}
		return colLine
	})))
	min := ui.Button("").Label(T("最小化")).Style(s.Of(
		s.Width(34), s.Height(32), s.Padding(0), s.Radius(8), s.BorderWidth(0),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		a.navWinButtonStyle(),
	)).OnClick(func() {
		a.minimizeToTray()
	})
	min.Children(func() {
		a.navWinIcon(icWinMin)
	})
	max := ui.Button("").Label(T("最大化")).MaximizeButton().Style(s.Of(
		s.Width(34), s.Height(32), s.Padding(0), s.Radius(8), s.BorderWidth(0),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		a.navWinButtonStyle(),
	)).OnClick(func() {
		if a.win != nil {
			a.win.ToggleMaximize()
		}
	})
	max.Children(func() {
		a.navWinIcon(icWinMax)
	})
	close := ui.Button("").Label(T("关闭")).Style(s.Of(
		s.Width(34), s.Height(32), s.Padding(0), s.Radius(8), s.BorderWidth(0),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			bg := s.Background(s.Transparent)
			if a.navOnHero() {
				bg = s.Background(s.Transparent)
			}
			return s.Of(bg, s.Hover(s.Background(s.RGBA(232, 60, 60, 0.92))))
		}),
	)).OnClick(func() {
		if a.win != nil {
			a.win.Close()
		}
	})
	close.Children(func() {
		ui.Icon(icClose).Style(s.Of(
			s.Width(16), s.Height(16), s.Hover(s.TextColor(s.Hex("#FFFFFF"))),
			s.TextColor(func() style.Color {
				if a.navOnHero() {
					return ovForeground
				}
				return colMuted
			}),
		))
	})
}

func (a *App) navWinButtonStyle() style.Attr {
	return s.Dynamic(func() s.Attr {
		if a.navOnHero() {
			return s.Of(s.BorderWidth(0), s.Background(s.Transparent), s.Hover(s.Background(ovFillHover)))
		}
		return s.Of(s.BorderWidth(0), s.Background(s.Transparent), s.Hover(s.Background(colRaise)))
	})
}

func (a *App) navWinIcon(icon *ui.SVG) {
	ui.Icon(icon).Style(s.Of(
		s.Width(16), s.Height(16),
		s.TextColor(func() style.Color {
			if a.navOnHero() {
				return ovForeground
			}
			return colMuted
		}),
	))
}

func (a *App) navIconButton[V ui.SVGValue](icon V, label string, onClick func()) {
	ui.Button("").Label(label).Style(s.Of(
		s.Width(36), s.Height(36), s.Padding(0), s.Radius(8), s.BorderWidth(0),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		a.navWinButtonStyle(),
	)).Group().OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Of(
			s.Width(18), s.Height(18),
			s.TextColor(func() style.Color {
				if a.navOnHero() {
					return ovForeground
				}
				return colMuted
			}),
			s.Dynamic(func() s.Attr {
				if a.navOnHero() {
					return s.Of(s.GroupHover(s.TextColor(ovForeground)))
				}
				return s.Of(s.GroupHover(s.TextColor(colText)))
			}),
		))
	})
}

func (a *App) isDark() bool {
	return a.ctx != nil && a.ctx.Theme().Dark
}

// toggleAppearance switches between the light and the dark theme.
func (a *App) toggleAppearance() {
	if a.isDark() {
		a.appearance.Set(1)
		return
	}
	a.appearance.Set(2)
}

// searchFromNav runs the query typed in the navigation bar and shows the
// results page.
func (a *App) searchFromNav() {
	a.showSearchPanel.Set(false)
	if cur := a.route.Peek(); cur != routeSearch {
		if cur == routeDetail {
			a.searchBackDetail = true
		} else {
			a.prevRoute.Set(cur)
			a.searchBackDetail = false
		}
		a.route.Set(routeSearch)
	}
	a.runSearch()
}

func (a *App) sitePickerDialog() {
	ui.Dialog(a.showSitePicker, func(panel ui.Element) {
		panel.Label(T("选择站点")).Style(s.Of(
			s.Width(560), s.MaxWidth(560), s.Padding(20), s.Gap(14),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine), s.Radius(20),
			s.Shadow(s.BoxShadow{Y: 20, Blur: 56, Color: colShadow}),
		))
		ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(3))).Children(func() {
				ui.Text(T("选择站点")).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
				ui.Text(func() string {
					keyword := strings.ToLower(strings.TrimSpace(a.siteFilter.Get()))
					total := len(a.sites.Get())
					if keyword == "" {
						return fmt.Sprintf(T("共 %d 个可用站点"), total)
					}
					n := 0
					for _, site := range a.sites.Get() {
						if strings.Contains(strings.ToLower(site.Name), keyword) || strings.Contains(strings.ToLower(site.Key), keyword) {
							n++
						}
					}
					return fmt.Sprintf(T("匹配 %d / %d 个站点"), n, total)
				}).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted))).ContentTransition(textMotion)
			})
			iconButton(icClose, T("关闭"), func() { a.showSitePicker.Set(false) })
		})
		ui.TextInput(a.siteFilter).Placeholder(T("输入站点名称或关键字筛选…")).Label(T("筛选站点")).Style(s.Of(
			s.Width(s.Fill), s.Height(38), s.Radius(12), s.Background(colBg),
			s.BorderWidth(1), s.BorderColor(colLine), s.FontSize(13),
		))

		filtered := ui.NewMemoFunc(func() []moviego.Site {
			keyword := strings.ToLower(strings.TrimSpace(a.siteFilter.Get()))
			all := a.sites.Get()
			if keyword == "" {
				return all
			}
			var out []moviego.Site
			for _, site := range all {
				if strings.Contains(strings.ToLower(site.Name), keyword) || strings.Contains(strings.ToLower(site.Key), keyword) {
					out = append(out, site)
				}
			}
			return out
		}, nil)

		ui.ScrollView().Style(s.Of(s.Height(336), s.Gap(6), s.PaddingRight(4))).Scrollbars(false).Children(func() {
			ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
				ui.Column().Style(s.Of(s.Padding(30), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					ui.Icon(icSearch).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(colFaint)))
					ui.Text(T("没有匹配的站点")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
				})
			})
			ui.Column().Style(s.Of(s.Gap(6))).Children(func() {
				ui.For(filtered, func(site moviego.Site) string { return site.Key }, func(site moviego.Site) {
					a.sitePickerRow(site)
				})
			})
		})

		ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(7))).Children(func() {
			ui.Icon(icInfo).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(colFaint)))
			ui.Text(T("仅显示本客户端支持的站点")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
		})
	})
}

func (a *App) sitePickerRow(site moviego.Site) {
	active := a.siteKey.Peek() == site.Key
	ui.Row().Style(s.Of(
		s.Gap(12), s.Align(s.Center), s.Padding(10, 12), s.Radius(14), s.BorderWidth(1),
		s.Cursor(s.CursorPointer),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active {
				return s.Of(
					s.Background(colWash), s.BorderColor(colSelect),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
					s.Hover(s.Background(colWash)),
				)
			}
			return s.Of(
				s.Background(s.Transparent), s.BorderColor(s.Transparent),
				s.Hover(s.Background(colBg), s.BorderColor(colLine)),
			)
		}),
	)).OnClick(func() { a.pickSite(site) }).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2), s.MinWidth(0))).Children(func() {
			ui.Text(site.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
			ui.Text(site.Key).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.MaxLines(1)))
		})
		if site.SupportsSearch() {
			badge(T("可搜索"), colWash, colGreen)
		}
		if active {
			ui.Icon(icCheck).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(colInk)))
		}
	})
}

func (a *App) depotDialog() {
	ui.Dialog(a.showDepot, func(panel ui.Element) {
		panel.Label(T("选择仓库")).Style(s.Of(
			s.Width(660), s.MaxWidth(660), s.Padding(22), s.Gap(14),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine), s.Radius(20),
			s.Shadow(s.BoxShadow{Y: 20, Blur: 56, Color: colShadow}),
		))
		ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(3))).Children(func() {
				ui.Text(T("选择仓库")).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText)))
				ui.Text(T("这是一个多仓配置，请选择要导入的仓库")).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted)))
			})
			iconButton(icClose, T("关闭"), a.closeDepot)
		})
		ui.Show(a.depotBusy, func() {
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
				ui.Text(T("正在加载仓库配置…")).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted)))
			})
		})
		ui.Show(func() bool { return a.depotError.Get() != "" }, func() {
			ui.Text(func() string { return a.depotError.Get() }).Style(s.Of(s.FontSize(12.5), s.TextColor(colRed), s.LineHeight(1.5)))
		})
		ui.ScrollView().Style(s.Of(s.Height(360), s.Gap(6), s.PaddingRight(4))).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Of(s.Gap(8))).Children(func() {
				ui.For(a.depotEntries, func(e moviego.DepotEntry) string { return e.URL }, func(e moviego.DepotEntry) {
					entry := e
					ui.Column().Style(s.Of(
						s.Padding(12, 14), s.Gap(4), s.Radius(14), s.Background(colBg),
						s.BorderWidth(1), s.BorderColor(colLine), s.Cursor(s.CursorPointer),
						ui.Animate(cardMotion),
						s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
						s.Hover(s.Y(-2), s.Scale(1.006), s.Background(colPanel), s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: colShadow})),
					)).OnClick(func() { a.chooseDepot(entry) }).Children(func() {
						ui.Row().Style(s.Of(s.Gap(9), s.Align(s.Center))).Children(func() {
							ui.Box().Style(s.Of(
								s.Width(28), s.Height(28), s.Radius(9), s.Background(colWash),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							)).Children(func() {
								ui.Icon(icFolder).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colInk)))
							})
							ui.Text(entry.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
						})
						if entry.Note != "" {
							ui.Text(entry.Note).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.MaxLines(2)))
						}
						ui.Text(entry.URL).Style(s.Of(s.FontSize(11), s.TextColor(colFaint), s.MaxLines(1)))
					})
				})
			})
		})
		ui.Row().Style(s.Of(s.Justify(s.End))).Children(func() {
			ghostAction(nil, T("取消")).OnClick(a.closeDepot)
		})
	})
}
