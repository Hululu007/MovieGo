package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The search page's ambient light is drawn by shaders written in Go's
// syntax, on the window's GPU renderer (Direct3D 11, Metal, OpenGL or
// Vulkan). The aurora drifts behind the page at a barely-there strength so
// results stay the focus; the orb glows inside the hint's search badge.
var (
	searchAurora = shader.MustCompile(`package main

var Time float
var TintA vec4
var TintB vec4
var Strength float

func glow(uv vec2, center vec2, radius float, aspect float) float {
	d := vec2((uv.x - center.x) * aspect, uv.y - center.y)
	return exp(-dot(d, d) / (radius * radius))
}

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	w := max(sz.x, 1.0)
	h := max(sz.y, 1.0)
	uv := vec2(pos.x / w, pos.y / h)
	aspect := w / h
	t := Time
	c1 := vec2(0.86 + 0.10*sin(t*0.21), 0.12 + 0.10*cos(t*0.17))
	c2 := vec2(0.12 + 0.11*cos(t*0.16+1.7), 0.86 + 0.10*sin(t*0.19+0.8))
	c3 := vec2(0.52 + 0.16*sin(t*0.12+2.4), 0.48 + 0.16*cos(t*0.14+0.3))
	a1 := clamp(glow(uv, c1, 0.46, aspect), 0.0, 1.0) * 0.60 * Strength
	a2 := clamp(glow(uv, c2, 0.40, aspect), 0.0, 1.0) * 0.46 * Strength
	a3 := clamp(glow(uv, c3, 0.32, aspect), 0.0, 1.0) * 0.26 * Strength
	total := a1 + a2 + a3
	alpha := clamp(total, 0.0, 1.0)
	rgb := (TintA.rgb*(a1+a3) + TintB.rgb*a2) / max(total, 0.0001)
	return vec4(rgb*alpha, alpha)
}
`)

	searchOrb = shader.MustCompile(`package main

var Time float
var TintA vec4
var TintB vec4

func Fragment(dst vec4, pos vec2) vec4 {
	sz := max(rectSize(), vec2(1.0))
	m := min(sz.x, sz.y)
	uv := (pos - sz*0.5) / m
	r := length(uv)
	ang := atan2(uv.y, uv.x)
	swirl := 0.5 + 0.5*sin(ang*2.0 + r*10.0 - Time*1.2)
	blend := clamp(swirl*0.8 + (0.45-r)*0.7, 0.0, 1.0)
	rgb := mix(TintA.rgb, TintB.rgb, blend)
	fade := 1.0 - smoothstep(0.22, 0.5, r)
	core := exp(-r*r*9.0)
	alpha := fade * (0.55 + 0.35*core)
	return vec4(rgb*alpha, alpha)
}
`)

	searchAuroraTime  = searchAurora.Uniform("Time")
	searchAuroraA     = searchAurora.Uniform("TintA")
	searchAuroraB     = searchAurora.Uniform("TintB")
	searchAuroraPower = searchAurora.Uniform("Strength")
	searchAuroraVals  = searchAurora.NewValues()

	searchOrbTime = searchOrb.Uniform("Time")
	searchOrbA    = searchOrb.Uniform("TintA")
	searchOrbB    = searchOrb.Uniform("TintB")
	searchOrbVals = searchOrb.NewValues()

	// searchShaderEpoch keeps the time handed to the shaders small, so
	// their float32 sines stay smooth.
	searchShaderEpoch = time.Now()
)

// searchAuroraColors picks the ambient tints and strength for the active
// theme: soft washes on the light page, deeper glows on the dark one.
func (a *App) searchAuroraColors() (tintA, tintB style.Color, strength float32) {
	if a.isDark() {
		return style.Hex("#3B6FE6"), style.Hex("#7C5CF2"), 0.55
	}
	return style.Hex("#7EA8FF"), style.Hex("#B9A8FF"), 0.50
}

// drawSearchAurora paints the slow drifting light behind the search page.
func (a *App) drawSearchAurora(p *ui.Painter, r ui.Rect) {
	tintA, tintB, strength := a.searchAuroraColors()
	if !p.Accelerated() {
		a.paintAuroraFallback(p, r, tintA, tintB, strength)
		return
	}
	t := float32(0)
	if !p.ReduceMotion() {
		p.AnimationFrameRate(30)
		t = float32(p.Now().Sub(searchShaderEpoch).Seconds())
	}
	searchAuroraVals.
		Float(searchAuroraTime, t).
		Color(searchAuroraA, tintA).
		Color(searchAuroraB, tintB).
		Float(searchAuroraPower, strength)
	searchAurora.Draw(p, r, shader.Options{Values: searchAuroraVals})
}

// paintAuroraFallback draws two still radial glows where the window has no
// GPU renderer (CPU painting, preview renders).
func (a *App) paintAuroraFallback(p *ui.Painter, r ui.Rect, tintA, tintB style.Color, strength float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	alphaA, alphaB := float32(0.26), float32(0.20)
	if a.isDark() {
		alphaA, alphaB = 0.34, 0.28
	}
	a.paintSoftBlob(p, r, 0.86, 0.12, r.W*0.62, tintA, alphaA*strength)
	a.paintSoftBlob(p, r, 0.12, 0.86, r.W*0.55, tintB, alphaB*strength)
}

func (a *App) paintSoftBlob(p *ui.Painter, r ui.Rect, cx, cy, radius float32, tint style.Color, alpha float32) {
	if alpha <= 0 || radius <= 0 {
		return
	}
	g := ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: tint.Alpha(alpha), At: 0},
			{Color: tint.Alpha(0), At: 1},
		},
		Center: ui.Point{X: cx, Y: cy},
		Radius: radius,
	}
	p.FillRadialGradient(r, g, 0)
}

// drawSearchOrb paints the moving glow inside the hint's search badge.
func (a *App) drawSearchOrb(p *ui.Painter, r ui.Rect) {
	if !p.Accelerated() {
		return
	}
	tintA, tintB := style.Hex("#3B82F6"), style.Hex("#22D3EE")
	if a.isDark() {
		tintA, tintB = style.Hex("#4C8DFF"), style.Hex("#2DD4BF")
	}
	t := float32(0)
	if !p.ReduceMotion() {
		p.AnimationFrameRate(30)
		t = float32(p.Now().Sub(searchShaderEpoch).Seconds())
	}
	searchOrbVals.
		Float(searchOrbTime, t).
		Color(searchOrbA, tintA).
		Color(searchOrbB, tintB)
	searchOrb.Draw(p, r, shader.Options{Values: searchOrbVals, Radius: 18})
}
