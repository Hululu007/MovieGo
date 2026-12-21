package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/store"
)

func cardStyle() style.Attr {
	return s.Of(
		s.Padding(22), s.Gap(14), s.Radius(18), s.Background(colPanel),
		s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
	)
}

// settingsConfigPane is the 配置源与桥接 section inside the settings dialog.
func (a *App) settingsConfigPane() {
	ui.Column().Style(s.Of(s.Gap(14), s.Width(s.Fill), s.MinWidth(0))).Children(func() {
		a.settingsConfigCard()
		a.settingsDataCard()
	})
}

func (a *App) settingsConfigCard() {
	ui.Column().Style(cardStyle()).Children(func() {
		cardHeader(icLink, T("导入配置"), T("支持远程链接、本地文件、Base64、图片隐写与加密配置，多仓配置会提示选择仓库"))
		ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center), s.Wrap(true))).Children(func() {
			ui.TextInput(a.configInput).
				Placeholder(T("https://… 配置地址，或本地配置文件路径")).
				OnSubmit(a.importFromInput).
				Label(T("配置地址")).
				Style(s.Of(s.Grow(1), s.MinWidth(240)))
			primaryAction(icLink, T("导入配置")).Disabled(func() bool { return a.configBusy.Get() }).OnClick(a.importFromInput)
			ghostAction(icFolder, T("本地文件")).Disabled(func() bool { return a.configBusy.Get() }).OnClick(a.pickConfigFile)
		})
		ui.Show(func() bool { return a.configBusy.Get() }, func() {
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
				ui.Text(T("正在下载并解析配置…")).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted)))
			})
		})
		ui.Show(func() bool { return a.configError.Get() != "" }, func() {
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(7))).Children(func() {
				ui.Icon(icInfo).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colRed)))
				ui.Text(func() string { return a.configError.Get() }).Style(s.Of(s.FontSize(12.5), s.TextColor(colRed), s.LineHeight(1.5)))
			})
		})
		ui.Box().Style(s.Of(s.Height(1), s.Width(s.Fill), s.Background(colLine)))
		a.settingsSavedSection()
	})
}

func (a *App) settingsSavedSection() {
	ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
		ui.Icon(icFolder).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colMuted)))
		ui.Text(T("已保存的配置")).Style(s.Of(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(colText)))
		ui.Text(T("点击「启用」即可切换，配置内容同时缓存到本地")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
	})
	ui.Show(func() bool { return len(a.configs.Get()) == 0 }, func() {
		ui.Text(T("还没有保存的配置，先在上方导入一个吧。")).Style(s.Of(s.FontSize(13), s.TextColor(colMuted)))
	})
	ui.Column().Style(s.Of(s.Gap(8))).Children(func() {
		ui.For(a.configs, func(c store.SavedConfig) string { return c.ID }, func(c store.SavedConfig) {
			cc := c
			a.savedConfigRow(cc)
		})
	})
}

func (a *App) savedConfigRow(c store.SavedConfig) {
	active := func() bool { return a.activeConfigLoc.Get() == c.Location }
	kindLabel := T("远程")
	if c.Kind == "file" {
		kindLabel = T("本地")
	}
	ui.Row().Style(s.Of(
		s.Padding(11, 13), s.Radius(14), s.BorderWidth(1), s.Gap(10), s.Align(s.Center),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(
					s.Background(colWash), s.BorderColor(colSelect),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
				)
			}
			return s.Of(s.Background(colBg), s.BorderColor(colLine), s.Hover(s.Background(colCard), s.BorderColor(colLineHi)))
		}),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Row().Style(s.Of(s.Gap(7), s.Align(s.Center))).Children(func() {
				ui.Text(c.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
				ui.Show(active, func() {
					badge(T("当前使用"), colWash, colGreen)
				})
				badge(kindLabel, colCard, colMuted)
			})
			ui.Text(c.Location).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.MaxLines(1)))
			ui.Text(T("保存于 ") + formatRelativeTime(c.SavedAt)).Style(s.Of(s.FontSize(11), s.TextColor(colFaint)))
		})
		ui.Show(func() bool { return !active() }, func() {
			ui.Button(T("启用")).Style(s.Of(
				s.MinWidth(60), s.Height(32), s.PaddingX(14), s.Radius(999),
				s.FontSize(12.5), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
				s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
				ui.Animate(softMotion),
				s.Hover(s.Background(colRaise), s.BorderColor(colLineHi), s.Y(-1)),
			)).OnClick(func() { a.activateSaved(c) })
		})
		iconButton(icTrash, T("删除配置"), func() { a.removeSaved(c) })
	})
}

func (a *App) settingsDataCard() {
	ui.Column().Style(cardStyle()).Children(func() {
		cardHeader(icInfo, T("数据与存储"), T("配置、历史与收藏只保存在本机"))
		ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
			ui.Text(T("数据目录")).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint)))
			ui.Text(a.store.Dir()).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted), s.LineHeight(1.5)))
		})
		ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center), s.Wrap(true))).Children(func() {
			ghostAction(icTrash, T("清空观看历史")).OnClick(a.clearHistory)
			ghostAction(icRefresh, T("重新加载当前配置")).OnClick(func() {
				if loc := a.activeConfigLoc.Peek(); loc != "" {
					a.importLocation(loc, kindOfLocation(loc), a.configName.Peek())
				}
			})
		})
	})
}

func (a *App) pickConfigFile() {
	c := a.ctx
	if c == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  T("选择配置文件"),
			Filters: []mygo.FileFilter{
				{Name: T("配置文件"), Extensions: []string{"json", "txt", "xml", "conf"}},
				{Name: T("所有文件"), Extensions: []string{"*"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		p := paths[0]
		c.Post(func() {
			a.configInput.Set(p)
			a.importLocation(p, "file", labelFromLocation(p))
		})
	}()
}
