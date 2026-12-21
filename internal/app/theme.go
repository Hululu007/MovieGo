package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appPalette carries the semantic colors of the interface: page, panels and
// cards (bg, s1..s3), lines, text (t1..t3), the accent of primary controls,
// the ink of links and selections, and the status colors. The overlay colors
// below never change with the theme: they sit on posters and video.
type appPalette struct {
	dark bool

	bg, panel, card, raise     style.Color
	pop, line, lineStrong, ctl style.Color
	t1, t2, t3                 style.Color

	accent, accentHover, onAccent style.Color
	ink, wash, selectLine         style.Color

	danger, dangerFill, onDanger style.Color
	success, warning, live       style.Color
	scrim, shadow                style.Color
	posterFrom, posterTo         style.Color
	noticeBg, noticeLine         style.Color

	windowBg string
}

var darkAppPalette = appPalette{
	dark:       true,
	bg:         style.Hex("#0B0C0F"),
	panel:      style.Hex("#121419"),
	card:       style.Hex("#191C22"),
	raise:      style.Hex("#22262E"),
	pop:        style.Hex("#191C22"),
	line:       style.Hex("#23272F"),
	lineStrong: style.Hex("#343A45"),
	ctl:        style.Hex("#6B7482"),
	t1:         style.Hex("#F2F4F7"),
	t2:         style.Hex("#B4BCC8"),
	t3:         style.Hex("#8791A0"),

	accent:      style.Hex("#F2F4F7"),
	accentHover: style.Hex("#FFFFFF"),
	onAccent:    style.Hex("#0B0C0F"),
	ink:         style.Hex("#9EC1FF"),
	wash:        style.Hex("#18263D"),
	selectLine:  style.Hex("#627BA8"),

	danger:     style.Hex("#FF7B7B"),
	dangerFill: style.Hex("#D43C3C"),
	onDanger:   style.Hex("#FFFFFF"),
	success:    style.Hex("#5FD39A"),
	warning:    style.Hex("#F2C14E"),
	live:       style.Hex("#D92D2D"),
	scrim:      style.RGBA(4, 5, 8, 0.72),
	shadow:     style.RGBA(3, 6, 14, 0.51),

	posterFrom: style.Hex("#22262E"),
	posterTo:   style.Hex("#191C22"),
	noticeBg:   style.Hex("#2C2920"),
	noticeLine: style.Hex("#756133"),

	windowBg: "#0B0C0F",
}

var lightAppPalette = appPalette{
	dark:       false,
	bg:         style.Hex("#F4F5F7"),
	panel:      style.Hex("#FFFFFF"),
	card:       style.Hex("#ECEEF2"),
	raise:      style.Hex("#E3E6EC"),
	pop:        style.Hex("#FFFFFF"),
	line:       style.Hex("#E1E4EA"),
	lineStrong: style.Hex("#C9CED8"),
	ctl:        style.Hex("#7A8494"),
	t1:         style.Hex("#14171C"),
	t2:         style.Hex("#454D5A"),
	t3:         style.Hex("#5A6372"),

	accent:      style.Hex("#14171C"),
	accentHover: style.Hex("#2B313B"),
	onAccent:    style.Hex("#FFFFFF"),
	ink:         style.Hex("#1F5FD1"),
	wash:        style.Hex("#DFEAFF"),
	selectLine:  style.Hex("#759EE6"),

	danger:     style.Hex("#C0282D"),
	dangerFill: style.Hex("#C9302F"),
	onDanger:   style.Hex("#FFFFFF"),
	success:    style.Hex("#136C41"),
	warning:    style.Hex("#855600"),
	live:       style.Hex("#D92D2D"),
	scrim:      style.RGBA(20, 24, 32, 0.48),
	shadow:     style.RGBA(22, 32, 54, 0.14),

	posterFrom: style.Hex("#E3E6EC"),
	posterTo:   style.Hex("#ECEEF2"),
	noticeBg:   style.Hex("#F5F2EB"),
	noticeLine: style.Hex("#C2AA7F"),

	windowBg: "#F4F5F7",
}

// Palette colors, updated by applyPalette as the active theme changes.
var (
	colBg         = lightAppPalette.bg
	colPanel      = lightAppPalette.panel
	colCard       = lightAppPalette.card
	colRaise      = lightAppPalette.raise
	colPop        = lightAppPalette.pop
	colLine       = lightAppPalette.line
	colLineHi     = lightAppPalette.lineStrong
	colCtl        = lightAppPalette.ctl
	colText       = lightAppPalette.t1
	colMuted      = lightAppPalette.t2
	colFaint      = lightAppPalette.t3
	colAccent     = lightAppPalette.accent
	colAccentHi   = lightAppPalette.accentHover
	colOnAccent   = lightAppPalette.onAccent
	colInk        = lightAppPalette.ink
	colWash       = lightAppPalette.wash
	colSelect     = lightAppPalette.selectLine
	colRed        = lightAppPalette.danger
	colRedFill    = lightAppPalette.dangerFill
	colGreen      = lightAppPalette.success
	colAmber      = lightAppPalette.warning
	colLive       = lightAppPalette.live
	colScrim      = lightAppPalette.scrim
	colShadow     = lightAppPalette.shadow
	colPosterFrom = lightAppPalette.posterFrom
	colPosterTo   = lightAppPalette.posterTo
	colNoticeBg   = lightAppPalette.noticeBg
	colNoticeLine = lightAppPalette.noticeLine

	// Names the older widgets still read.
	colSidebar   = lightAppPalette.panel
	colCardHi    = lightAppPalette.card
	colCardDeep  = lightAppPalette.card
	colBorder    = lightAppPalette.line
	colBorderHi  = lightAppPalette.lineStrong
	colTint      = lightAppPalette.card
	colTintHi    = lightAppPalette.raise
	colHover     = lightAppPalette.card
	colHoverHi   = lightAppPalette.raise
	colOnTint    = lightAppPalette.t2
	colTrack     = lightAppPalette.line
	colHeroFrom  = lightAppPalette.card
	colHeroTo    = lightAppPalette.bg
	colHeroPlace = lightAppPalette.raise
)

// Colors laid over posters, stills and video; they do not follow the theme.
var (
	ovForeground = style.Hex("#F2F4F7")
	ovInk        = style.Hex("#0B0C0F")
	ovFill       = style.RGBA(255, 255, 255, 0.12)
	ovFillHover  = style.RGBA(255, 255, 255, 0.22)
	ovLine       = style.RGBA(255, 255, 255, 0.28)
	ovTrack      = style.RGBA(255, 255, 255, 0.22)
	ovBuffer     = style.RGBA(255, 255, 255, 0.42)
	ovChip       = style.RGBA(8, 10, 14, 0.68)
	ovPanel      = style.RGBA(14, 16, 21, 0.94)
	ovStar       = style.Hex("#F2C14E")
	ovScrim      = style.RGBA(4, 5, 8, 0.72)

	inkWhite = style.RGB(255, 255, 255)
	inkBlack = style.RGB(0, 0, 0)
)

func paletteFor(dark bool) appPalette {
	if dark {
		return darkAppPalette
	}
	return lightAppPalette
}

func applyPalette(dark bool) {
	p := paletteFor(dark)
	colBg = p.bg
	colPanel = p.panel
	colCard = p.card
	colRaise = p.raise
	colPop = p.pop
	colLine = p.line
	colLineHi = p.lineStrong
	colCtl = p.ctl
	colText = p.t1
	colMuted = p.t2
	colFaint = p.t3
	colAccent = p.accent
	colAccentHi = p.accentHover
	colOnAccent = p.onAccent
	colInk = p.ink
	colWash = p.wash
	colSelect = p.selectLine
	colRed = p.danger
	colRedFill = p.dangerFill
	colGreen = p.success
	colAmber = p.warning
	colLive = p.live
	colScrim = p.scrim
	colShadow = p.shadow
	colPosterFrom = p.posterFrom
	colPosterTo = p.posterTo
	colNoticeBg = p.noticeBg
	colNoticeLine = p.noticeLine

	colSidebar = p.panel
	colCardHi = p.card
	colCardDeep = p.card
	colBorder = p.line
	colBorderHi = p.lineStrong
	colTint = p.card
	colTintHi = p.raise
	colHover = p.card
	colHoverHi = p.raise
	colOnTint = p.t2
	colTrack = p.line
	colHeroFrom = p.card
	colHeroTo = p.bg
	colHeroPlace = p.raise
}

func appThemeWith(p appPalette) *ui.Theme {
	var t ui.Theme
	if p.dark {
		t = *ui.DarkTheme()
	} else {
		t = *ui.LightTheme()
	}
	t.Background = p.bg
	t.Surface = p.panel
	t.SurfaceHover = p.card
	t.SurfacePressed = p.raise
	t.Border = p.line
	t.BorderStrong = p.lineStrong
	t.Text = p.t1
	t.TextMuted = p.t2
	t.Accent = p.accent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accent
	t.AccentText = p.onAccent
	t.InactiveAccent = p.ctl
	t.Danger = p.danger
	t.Warning = p.warning
	t.Success = p.success
	t.Selection = p.wash
	t.Focus = p.ink
	t.Scrollbar = p.line
	t.ScrollbarWidth = 8
	t.Radius = 10
	t.FontSize = 14
	t.Spacing = 4
	t.DisabledOpacity = 0.45
	return &t
}

func appLightTheme() *ui.Theme { return appThemeWith(lightAppPalette) }
func appDarkTheme() *ui.Theme  { return appThemeWith(darkAppPalette) }
