package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/store"
)

// settingsTabConfig is the 配置源与桥接 section of the settings dialog.
const settingsTabConfig = 5

var settingsTabIcons = []*ui.SVG{icSettings, icPlay, icFolder, icSparkles, icRefresh, icLink}

func settingsTabTitle(tab int) string {
	switch tab {
	case 0:
		return T("通用")
	case 1:
		return T("播放")
	case 2:
		return T("缓存")
	case 3:
		return T("实验性功能")
	case 4:
		return T("更新")
	case 5:
		return T("配置源与桥接")
	}
	return T("设置")
}

func settingsTabItems() []string {
	return []string{T("通用"), T("播放"), T("缓存"), T("实验性功能"), T("更新"), T("配置源与桥接")}
}

func settingsGroup(children func()) {
	ui.Column().Style(s.Of(
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Radius(14), s.Overflow(s.Clip), s.Width(s.Fill),
	)).Children(children)
}

func settingsRow(title string, desc func() string, right func()) {
	ui.Row().Style(s.Of(s.Padding(14, 16), s.Gap(16), s.Align(s.Center), s.MinWidth(0))).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(colText)))
			if desc != nil {
				ui.Text(desc).Style(s.Of(s.FontSize(12), s.TextColor(colMuted), s.LineHeight(1.5)))
			}
		})
		if right != nil {
			right()
		}
	})
}

func settingsStaticRow(title, desc string, right func()) {
	if desc == "" {
		settingsRow(title, nil, right)
		return
	}
	settingsRow(title, func() string { return desc }, right)
}

func settingsDivider() {
	ui.Box().Style(s.Of(s.Height(1), s.Width(s.Fill), s.Background(colLine)))
}

func (a *App) settingsDialog() {
	ui.Dialog(a.showSettings, func(panel ui.Element) {
		panel.Label(T("设置")).Style(s.Of(
			s.Width(840), s.Height(580), s.MaxWidth(900), s.MaxHeight(660),
			s.Padding(0), s.Gap(0), s.Background(colBg),
			s.BorderWidth(1), s.BorderColor(colLine), s.Radius(16), s.Overflow(s.Clip),
		))
		ui.Row().Style(s.Of(fillBoth, s.MinWidth(0), s.MinHeight(0))).Children(func() {
			a.settingsNav()
			ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))).Children(func() {
				ui.Row().Style(s.Of(s.Padding(18, 18, 10, 24), s.Align(s.Center), s.Gap(10))).Children(func() {
					ui.Text(func() string { return settingsTabTitle(a.settingsTab.Get()) }).Style(s.Of(
						s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText),
					))
					ui.Box().Style(s.Grow(1))
					iconButton(icClose, T("关闭"), a.closeSettings)
				})
				ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 24, 22, 24))).Scrollbars(false).Children(func() {
					ui.DynamicOn(a.settingsTab.Get, func(tab int) {
						switch tab {
						case 1:
							a.settingsPlaybackPane()
						case 2:
							a.settingsCachePane()
						case 3:
							a.settingsExperimentalPane()
						case 4:
							a.settingsUpdatePane()
						case 5:
							a.settingsConfigPane()
						default:
							a.settingsGeneralPane()
						}
					})
				})
			})
		})
	})
}

func (a *App) settingsNav() {
	ui.Column().Style(s.Of(
		s.Width(196), s.Height(s.Fill), s.Background(colPanel),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(colLine),
		s.Padding(14, 12, 14, 12), s.Gap(4),
	)).Children(func() {
		ui.Text(T("设置")).Style(s.Of(
			s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colText),
			s.Padding(4, 10, 12, 10),
		))
		items := settingsTabItems()
		for i := 0; i < len(items)-1; i++ {
			a.settingsNavItem(i, items[i], settingsTabIcons[i])
		}
		ui.Box().Style(s.Grow(1))
		ui.Box().Style(s.Of(s.Height(1), s.Width(s.Fill), s.Background(colLine), s.MarginTop(8)))
		last := len(items) - 1
		a.settingsNavItem(last, items[last], settingsTabIcons[last])
	})
}

func (a *App) settingsNavItem(tab int, label string, icon *ui.SVG) {
	active := func() bool {
		return a.settingsTab.Get() == tab
	}
	ui.Row().Style(s.Of(
		s.Gap(10), s.Align(s.Center), s.Padding(8, 10), s.Radius(9), s.Cursor(s.CursorPointer),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(
					s.Background(colWash),
					s.BorderColor(colWash),
					s.Hover(s.Background(colWash)),
				)
			}
			return s.Of(
				s.Background(s.Transparent),
				s.BorderColor(s.Transparent),
				s.Hover(s.Background(colCard)),
			)
		}),
	)).OnClick(func() {
		a.selectSettingsTab(tab)
	}).Children(func() {
		ui.Icon(icon).Style(s.Of(
			s.Width(16), s.Height(16),
			s.TextColor(func() s.Color {
				if active() {
					return colInk
				}
				return colMuted
			}),
		))
		ui.Text(label).Style(s.Of(
			s.FontSize(13.5), s.FontWeight(s.Medium),
			s.TextColor(func() s.Color {
				if active() {
					return colText
				}
				return colMuted
			}),
		))
	})
}

func (a *App) settingsGeneralPane() {
	ui.Column().Style(s.Of(s.Gap(14), s.Width(s.Fill), s.MaxWidth(640), s.MinWidth(0))).Children(func() {
		settingsGroup(func() {
			settingsStaticRow(T("语言"), T("选择界面显示语言"), func() {
				ui.SelectNamed(a.language, []string{store.LanguageSystem, store.LanguageEnglish, store.LanguageChinese}, func(v string) string {
					switch v {
					case store.LanguageEnglish:
						return "English"
					case store.LanguageChinese:
						return T("中文")
					default:
						return T("跟随系统")
					}
				}).Label(T("语言")).Style(s.Of(s.Width(168)))
			})
			settingsDivider()
			settingsStaticRow(T("外观"), T("选择应用的外观，跟随系统会随桌面主题变化"), func() {
				ui.Segmented(a.appearance, T("跟随系统"), T("浅色"), T("深色")).Label(T("外观"))
			})
			settingsDivider()
			settingsStaticRow(T("关闭按钮最小化到托盘"), T("关闭窗口时隐藏到系统托盘，而不是直接退出应用；可从托盘菜单退出"), func() {
				ui.Switch(a.closeToTray, "")
			})
		})
		ui.Text(T("设置会自动保存。")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
	})
}

func (a *App) settingsPlaybackPane() {
	ui.Column().Style(s.Of(s.Gap(14), s.Width(s.Fill), s.MaxWidth(640), s.MinWidth(0))).Children(func() {
		settingsGroup(func() {
			settingsStaticRow(T("音量均衡"), T("自动平衡播放音量，减少音量忽大忽小"), func() {
				ui.Switch(a.volumeNorm, "")
			})
			settingsDivider()
			settingsStaticRow(T("播放结束后自动播放下一集"), T("关闭后，当前剧集播放结束即停止；直播播放不受此开关影响。"), func() {
				ui.Switch(a.autoNext, "")
			})
		})
		ui.Text(T("播放设置会自动保存，并在之后的播放中生效。")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
	})
}

func (a *App) settingsCachePane() {
	ui.Column().Style(s.Of(s.Gap(14), s.Width(s.Fill), s.MaxWidth(640), s.MinWidth(0))).Children(func() {
		settingsGroup(func() {
			settingsStaticRow(T("本地缓存上限"), T("海报与图片缓存超过上限时，会自动清理较旧的文件"), func() {
				ui.SelectNamed(a.cacheLimit, cacheLimitOptions(), cacheLimitLabel).
					Label(T("本地缓存上限")).Style(s.Of(s.Width(148)))
			})
			settingsDivider()
			settingsRow(T("当前缓存"), func() string {
				return fmt.Sprintf(T("当前占用 %s"), formatBytes(a.cacheBytes.Get()))
			}, func() {
				ghostAction(icTrash, T("清除缓存")).OnClick(a.clearAppCaches)
			})
		})
		ui.Column().Style(s.Of(s.Gap(3))).Children(func() {
			ui.Text(T("缓存位置")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
			ui.Text(a.cacheDir).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.LineHeight(1.5)))
		})
	})
}

func (a *App) settingsExperimentalPane() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MinHeight(370), s.Align(s.Center), s.Justify(s.Center), s.Gap(10),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(48), s.Height(48), s.Radius(14), s.Background(colCard),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ui.Icon(icSparkles).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(colInk)))
		})
		ui.Text(T("实验性功能")).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText)))
		ui.Text(T("这里暂时没有可用的实验性功能，后续版本会逐步开放。")).Style(s.Of(
			s.FontSize(12.5), s.TextColor(colMuted), s.TextAlign(s.Center),
		))
	})
}

func (a *App) settingsUpdatePane() {
	ui.Column().Style(s.Of(s.Gap(14), s.Width(s.Fill), s.MaxWidth(640), s.MinWidth(0))).Children(func() {
		settingsGroup(func() {
			settingsStaticRow(T("自动下载并安装"), T("发现新版本后自动下载并安装，重启应用后生效"), func() {
				ui.Switch(a.autoUpdate, "")
			})
			settingsDivider()
			settingsRow(T("当前版本"), func() string {
				return "v" + currentAppVersion()
			}, func() {
				ui.Button("").Label(T("检查更新")).Disabled(func() bool { return a.updateBusy.Get() }).Style(s.Of(
					s.Padding(8, 14), s.Radius(10), s.FontWeight(s.Medium), s.Gap(7),
					s.Align(s.Center), s.Cursor(s.CursorPointer),
				)).OnClick(func() { a.checkForUpdates(false) }).Children(func() {
					ui.Show(a.updateBusy, func() {
						ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colInk)))
					}, func() {
						ui.Icon(icRefresh).Style(s.Of(s.Width(14), s.Height(14)))
					})
					ui.Text(func() string {
						if a.updateBusy.Get() {
							return T("检查中…")
						}
						return T("检查更新")
					}).Style(s.NoWrap(true))
				})
			})
		})
		ui.Show(func() bool { return a.updateState.Get() != "idle" && a.updateState.Get() != "" }, func() {
			ui.Column().Style(s.Of(
				s.Padding(12, 14), s.Gap(10), s.Radius(12), s.Background(colPanel),
				s.BorderWidth(1), s.BorderColor(colLine), s.Width(s.Fill),
			)).Children(func() {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
					ui.Icon(icInfo).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
					ui.Text(func() string {
						return updateStatusText(a.updateState.Get(), a.updateDetail.Get(), a.updateProgress.Get())
					}).Style(s.Of(s.FontSize(12.5), s.TextColor(colText), s.LineHeight(1.5), s.Grow(1)))
				})
				ui.Show(func() bool {
					return (a.updateState.Get() == "available" || a.updateState.Get() == "error") &&
						a.updateAvail.Get() != "" && !a.updateBusy.Get()
				}, func() {
					ui.Row().Style(s.Of(s.Align(s.Center))).Children(func() {
						primaryAction(icDown, T("下载并安装")).OnClick(a.installPendingUpdate)
					})
				})
			})
		})
		ui.Text(T("检查更新会连接内置更新服务；自动更新开启时，发现新版本会自动下载并安装。")).Style(s.Of(
			s.FontSize(11.5), s.TextColor(colFaint), s.LineHeight(1.5),
		))
	})
}
