package app

import (
	mpv "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"

	"moviego/internal/store"
)

const volumeNormalizationFilter = "dynaudnorm=f=250:g=5:m=10"

func audioNormalizationFilter(on bool) string {
	if on {
		return volumeNormalizationFilter
	}
	return ""
}

func applyVolumeNormalization(p *mpv.Player, on bool) {
	if p == nil {
		return
	}
	_ = p.SetPropertyString("af", audioNormalizationFilter(on))
}

func appearanceIndex(value string) int {
	switch value {
	case store.AppearanceLight:
		return 1
	case store.AppearanceDark:
		return 2
	default:
		return 0
	}
}

func appearanceValue(index int) string {
	switch index {
	case 1:
		return store.AppearanceLight
	case 2:
		return store.AppearanceDark
	default:
		return store.AppearanceSystem
	}
}

// applyThemePreference tells the window which theme to use: system follows
// the desktop, while light and dark pin our custom themes.
func (a *App) applyThemePreference(c *ui.Context) {
	if c == nil {
		return
	}
	c.SetThemes(appLightTheme(), appDarkTheme())
	switch a.appearance.Peek() {
	case 1:
		c.SetTheme(appLightTheme())
	case 2:
		c.SetTheme(appDarkTheme())
	default:
		c.SetTheme(nil)
	}
}

func (a *App) openSettings(tab ...int) {
	if len(tab) > 0 {
		a.settingsTab.Set(tab[0])
	}
	a.refreshCacheSize()
	a.showSettings.Set(true)
}

func (a *App) closeSettings() {
	a.showSettings.Set(false)
}

func (a *App) selectSettingsTab(tab int) {
	a.settingsTab.Set(tab)
	if tab == 2 {
		a.refreshCacheSize()
	}
}

// openConfigManagement opens the settings dialog on the 配置源与桥接 section.
func (a *App) openConfigManagement() {
	a.configError.Set("")
	a.refreshConfigs()
	a.openSettings(settingsTabConfig)
}

func siteKindLabel(kind string) string {
	switch kind {
	case "脚本":
		return T("脚本")
	case "JSON", "XML", "CMS":
		return kind
	}
	return kind
}

func applyDoubanKindLabel(label string) string {
	if label == "电影" {
		return T("电影")
	}
	if label == "剧集" {
		return T("剧集")
	}
	return label
}
