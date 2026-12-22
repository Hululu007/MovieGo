package app

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	mpv "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/danmaku"
	"moviego/internal/store"
)

const (
	danmakuScrollSec       = 8.0
	danmakuFixedSec        = 4.0
	danmakuMaxPerSec       = 12
	danmakuGap             = 24
	danmakuLineHeightRatio = 1.5
)

var (
	// One offset shadow pass behind the text keeps it readable without the
	// cost of a full multi-pass outline. Both passes are baked into a
	// comment's canvas once, not drawn every frame.
	danmakuShadowOffset = [2]float32{1.2, 1.2}

	// danmakuBakePad is DIPs of transparent padding around a baked
	// comment, so the shadow pass and glyph antialiasing are not clipped.
	danmakuBakePad = 2
	// danmakuBakeMax bounds the baked-canvas cache; the oldest entry is
	// dropped beyond it, so textures stay bounded on long episodes.
	danmakuBakeMax = 160
)

func clampDanmakuSize(v float64) float64 {
	if v < store.MinDanmakuSize {
		return store.MinDanmakuSize
	}
	if v > store.MaxDanmakuSize {
		return store.MaxDanmakuSize
	}
	return v
}

func clampDanmakuArea(v float64) float64 {
	if v < store.MinDanmakuArea {
		return store.MinDanmakuArea
	}
	if v > 1 {
		return 1
	}
	return v
}

func danmakuQueryFor(sess *playSession) (danmaku.Query, bool) {
	if sess == nil || sess.IsLive {
		return danmaku.Query{}, false
	}
	name := strings.TrimSpace(sess.Vod.Name)
	if name == "" {
		return danmaku.Query{}, false
	}
	if sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return danmaku.Query{}, false
	}
	src := sess.Sources[sess.SourceIdx]
	if sess.EpIdx < 0 || sess.EpIdx >= len(src.Episodes) {
		return danmaku.Query{}, false
	}
	q := danmaku.Query{Name: name, Year: sess.Vod.Year}
	epName := src.Episodes[sess.EpIdx].Name
	isMovie := isMovieType(sess.Vod.TypeName)
	epNum, hasEp := danmaku.ParseEpisodeNumber(epName)
	if !isMovie && !hasEp {
		// A single item named like "HD"/"正片" is a movie; anything else
		// without an episode number is skipped rather than guessed.
		if len(src.Episodes) == 1 {
			isMovie = true
		} else {
			return danmaku.Query{}, false
		}
	}
	if isMovie {
		q.IsMovie = true
		q.Episode = epName
		return q, true
	}
	q.Episode = epName
	q.EpisodeNumber = epNum
	q.SearchEpisode = "第" + strconv.Itoa(epNum) + "集"
	return q, true
}

func isMovieType(typeName string) bool {
	return strings.Contains(typeName, "电影") || strings.Contains(typeName, "片")
}

func danmakuSessionKey(q danmaku.Query) string {
	return q.Name + "|" + q.Year + "|" + strconv.Itoa(q.EpisodeNumber)
}

// loadDanmaku starts fetching comments for sess when the 弹幕 toggle is on.
// A cached track is reused for the same episode; a manual pick overrides
// the automatic match for that episode; live playback clears it.
func (a *App) loadDanmaku(sess *playSession) {
	if a.danmakuOn == nil {
		return
	}
	q, ok := danmakuQueryFor(sess)
	if !ok {
		// Automatic matching cannot resolve this episode, but a candidate
		// picked by hand in the search panel can still be loaded.
		fallback, _ := a.danmakuSearchQuery()
		if sess == nil || sess.IsLive || strings.TrimSpace(fallback.Name) == "" ||
			a.danmakuManualKey != danmakuSessionKey(fallback) ||
			strings.TrimSpace(a.danmakuManualCandidate.URL) == "" {
			a.resetDanmaku()
			return
		}
		q = fallback
	}
	key := danmakuSessionKey(q)
	if a.danmakuKey != key {
		a.danmakuKey = key
		a.danmakuTrack.Set(nil)
		a.danmakuLoading = false
		a.danmakuView.reset()
	}
	if !a.danmakuOn.Peek() || a.danmakuLoading {
		return
	}
	manual := a.danmakuManualKey == key && strings.TrimSpace(a.danmakuManualCandidate.URL) != ""
	cand := a.danmakuManualCandidate
	if manual {
		if tr := a.danmakuTrack.Peek(); tr != nil && tr.Candidate.URL == strings.TrimSpace(cand.URL) {
			return
		}
	} else if a.danmakuTrack.Peek() != nil {
		return
	}
	gen := a.danmakuGen.Add(1)
	a.startDanmakuFetch(q, manual, cand, gen)
}

// startDanmakuFetch downloads and installs one danmaku track. gen must be
// the current danmakuGen value so a newer request (or a reset) can cancel
// this one without it touching the loading state of the newer request.
func (a *App) startDanmakuFetch(q danmaku.Query, manual bool, cand danmaku.Candidate, gen int64) {
	c := a.ctx
	if c == nil || a.danmu == nil || a.uiCtx == nil || a.uiCtx.Err() != nil {
		if a.danmakuGen.Load() == gen {
			a.danmakuLoading = false
			a.setDanmakuFailed(false)
		}
		return
	}
	a.cancelDanmakuFetch()
	ctx, cancel := context.WithTimeout(a.uiCtx, 120*time.Second)
	a.danmakuCancel = cancel
	a.setDanmakuFailed(false)
	a.danmakuLoading = true
	go func() {
		defer cancel()
		var track *danmaku.Track
		var err error
		if manual {
			track, err = a.danmu.LoadCandidate(ctx, cand)
		} else {
			track, err = a.danmu.Load(ctx, q)
		}
		c.Post(func() {
			if a.danmakuGen.Load() != gen {
				return
			}
			a.danmakuLoading = false
			a.danmakuCancel = nil
			if err != nil {
				if manual {
					a.setDanmakuFailed(true)
					a.toast(T("弹幕加载失败"))
					return
				}
				if errors.Is(err, danmaku.ErrNotFound) {
					return
				}
				a.danmakuKey = ""
				a.setDanmakuFailed(true)
				a.toast(T("弹幕加载失败"))
				return
			}
			a.setDanmakuFailed(false)
			a.danmakuTrack.Set(track)
			if manual {
				a.toast(T("弹幕已切换"))
			}
		})
	}()
}

func (a *App) cancelDanmakuFetch() {
	if a.danmakuCancel != nil {
		a.danmakuCancel()
		a.danmakuCancel = nil
	}
}

func (a *App) setDanmakuFailed(failed bool) {
	if a.danmakuFailed != nil {
		a.danmakuFailed.Set(failed)
	}
}

func (a *App) retryDanmaku() {
	if a.danmakuOn == nil {
		return
	}
	if !a.danmakuOn.Peek() {
		a.danmakuOn.Set(true)
		if a.store != nil {
			_ = a.store.UpdateSettings(func(st *store.Settings) { st.Danmaku = true })
		}
	}
	a.cancelDanmakuFetch()
	a.danmakuLoading = false
	a.setDanmakuFailed(false)
	a.loadDanmaku(a.playerInfo.Peek())
	a.showPlayerChrome()
}

func (a *App) clearDanmakuManual() {
	a.danmakuManualKey = ""
	a.danmakuManualCandidate = danmaku.Candidate{}
}

// resetDanmaku drops the current track and invalidates in-flight fetches.
func (a *App) resetDanmaku() {
	a.cancelDanmakuFetch()
	a.danmakuGen.Add(1)
	a.danmakuKey = ""
	a.danmakuLoading = false
	a.setDanmakuFailed(false)
	if a.danmakuTrack != nil {
		a.danmakuTrack.Set(nil)
	}
	a.danmakuView.reset()
}

// toggleDanmaku flips the 弹幕 switch, saves it, and loads comments on demand.
func (a *App) toggleDanmaku() {
	if a.danmakuOn == nil {
		return
	}
	on := !a.danmakuOn.Peek()
	a.danmakuOn.Set(on)
	if a.store != nil {
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.Danmaku = on })
	}
	if on {
		a.loadDanmaku(a.playerInfo.Peek())
		a.toast(T("弹幕已开启"))
	} else {
		a.cancelDanmakuFetch()
		a.danmakuGen.Add(1)
		a.danmakuLoading = false
		a.toast(T("弹幕已关闭"))
	}
	a.showPlayerChrome()
}

// danmakuLayer paints the scrolling comments over the video, below the
// player chrome and above the click-to-pause layer. It passes input through.
func (a *App) danmakuLayer() {
	box := ui.Box().PassThrough(true).Style(s.Of(
		fillBoth, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Overflow(s.Clip),
	)).Draw(func(pt *ui.Painter, r ui.Rect) {
		a.drawDanmaku(pt, r)
	})
	var (
		lastTrack  *danmaku.Track
		lastOn     bool
		lastRate   float64
		lastSize   float64
		lastArea   float64
		lastBusy   bool
		lastState  mpv.State
		lastPaused bool
		lastBuffer bool
		lastErr    string
		first      = true
	)
	ui.Effect(func() {
		st := a.pStatus.Get()
		track := a.danmakuTrack.Get()
		on := a.danmakuOn.Get()
		rate := a.rate.Get()
		size := a.danmakuSize.Get()
		area := a.danmakuArea.Get()
		busy := a.seekBusy.Get()
		playing := track != nil && on && st.State == mpv.StatePlaying && !st.Paused && !st.Buffering && !busy
		// While playing, the Draw callback requests its own frames, so
		// position updates alone need no repaint here.
		if !first && playing && lastTrack == track && lastOn == on && lastRate == rate &&
			lastSize == size && lastArea == area &&
			!lastBusy && !lastPaused && !lastBuffer && lastState == mpv.StatePlaying && lastErr == st.ErrMsg {
			return
		}
		first = false
		lastTrack, lastOn, lastRate, lastSize, lastArea, lastBusy = track, on, rate, size, area, busy
		lastState, lastPaused, lastBuffer, lastErr = st.State, st.Paused, st.Buffering, st.ErrMsg
		box.Repaint()
	})
}

// --- overlay layout and paint ----------------------------------------------

type danmakuPlaced struct {
	item   *danmaku.Item
	layout *ui.TextLayout
	lane   int
	width  float32
}

type danmakuLayout struct {
	items       []*danmaku.Item
	width       float32
	height      float32
	fontSize    float32
	lineHeight  float32
	areaFrac    float32
	textStyle   s.Attr
	lanes       int
	cursor      int
	lastTime    float64
	hasLast     bool
	active      []*danmakuPlaced
	scrollTail  []*danmakuPlaced
	topUntil    []float64
	bottomUntil []float64
	bucketSec   int
	bucketCount int
}

type danmakuOverlay struct {
	track      *danmaku.Track
	layout     danmakuLayout
	enginePos  float64
	anchorPos  float64
	anchorAt   time.Time
	hasAnchor  bool
	wasPlaying bool
	// bakes holds each comment rendered once into a Canvas, shadow and
	// text included, at the window's device scale; a frame shows those
	// bitmaps instead of drawing glyphs again. bakeOrder evicts the
	// oldest when bakes outgrows danmakuBakeMax.
	bakes      map[string]*danmakuBake
	bakeOrder  []string
	bakedSize  float32
	bakedScale float32
}

// danmakuBake is a comment's canvas and its size, in canvas pixels.
type danmakuBake struct {
	cv *ui.Canvas
	w  int
	h  int
}

func (ov *danmakuOverlay) reset() {
	ov.track = nil
	ov.layout.reset()
	ov.enginePos = 0
	ov.anchorPos = 0
	ov.anchorAt = time.Time{}
	ov.hasAnchor = false
	ov.wasPlaying = false
	ov.bakes = nil
	ov.bakeOrder = nil
	ov.bakedSize = 0
	ov.bakedScale = 0
}

func (l *danmakuLayout) hasScrollActive() bool {
	for _, p := range l.active {
		if p.item.Mode == danmaku.Scroll {
			return true
		}
	}
	return false
}

// nextEvent returns how long until the next comment starts or a fixed
// comment leaves, for scheduling repaints while nothing scrolls.
func (l *danmakuLayout) nextEvent(t float64) (time.Duration, bool) {
	next := 0.0
	hasNext := false
	consider := func(at float64) {
		if at > t && (!hasNext || at < next) {
			next = at
			hasNext = true
		}
	}
	for _, p := range l.active {
		if p.item.Mode != danmaku.Scroll {
			consider(p.item.Time + danmakuFixedSec)
		}
	}
	if l.cursor < len(l.items) {
		consider(l.items[l.cursor].Time)
	}
	if !hasNext {
		return 0, false
	}
	return time.Duration((next - t) * float64(time.Second)), true
}

func (l *danmakuLayout) reset() {
	l.items = nil
	l.width, l.height = 0, 0
	l.fontSize, l.lineHeight, l.areaFrac = 0, 0, 0
	l.lanes = 0
	l.cursor = 0
	l.lastTime = 0
	l.hasLast = false
	l.active = l.active[:0]
	l.scrollTail = nil
	l.topUntil = nil
	l.bottomUntil = nil
	l.bucketSec = -1
	l.bucketCount = 0
}

func (l *danmakuLayout) setTrack(tr *danmaku.Track) {
	l.reset()
	if tr == nil || len(tr.Items) == 0 {
		return
	}
	l.items = make([]*danmaku.Item, len(tr.Items))
	for i := range tr.Items {
		l.items[i] = &tr.Items[i]
	}
	l.bucketSec = -1
}

// configure updates the lane count, font size and display area for a new
// video size or style and reports whether the layout changed.
func (l *danmakuLayout) configure(width, height, fontSize, areaFrac float32) bool {
	if fontSize <= 0 {
		fontSize = float32(store.DefaultDanmakuSize)
	}
	if areaFrac <= 0 || areaFrac > 1 {
		areaFrac = float32(store.DefaultDanmakuArea)
	}
	if width == l.width && height == l.height && l.lanes > 0 &&
		fontSize == l.fontSize && areaFrac == l.areaFrac {
		return false
	}
	l.width, l.height = width, height
	l.fontSize = fontSize
	l.areaFrac = areaFrac
	l.lineHeight = fontSize * danmakuLineHeightRatio
	l.textStyle = s.Of(s.FontSize(fontSize), s.FontWeight(s.Medium), s.NoWrap(true))
	lanes := int((height * areaFrac) / l.lineHeight)
	if lanes < 1 {
		lanes = 1
	}
	l.lanes = lanes
	l.active = l.active[:0]
	l.scrollTail = make([]*danmakuPlaced, lanes)
	l.topUntil = make([]float64, lanes)
	l.bottomUntil = make([]float64, lanes)
	for i := 0; i < lanes; i++ {
		l.topUntil[i] = -1
		l.bottomUntil[i] = -1
	}
	return true
}

func (l *danmakuLayout) seek(t float64) {
	l.active = l.active[:0]
	for i := range l.scrollTail {
		l.scrollTail[i] = nil
	}
	for i := range l.topUntil {
		l.topUntil[i] = -1
		l.bottomUntil[i] = -1
	}
	l.bucketSec = -1
	l.bucketCount = 0
	lo, hi := 0, len(l.items)
	for lo < hi {
		mid := (lo + hi) / 2
		if l.items[mid].Time < t {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	l.cursor = lo
	l.lastTime = t
	l.hasLast = true
}

// rebuild restores comments near t after a size or display-area change,
// so settings apply to comments already on screen.
func (l *danmakuLayout) rebuild(t float64) {
	start := t - danmakuScrollSec
	l.active = l.active[:0]
	for i := range l.scrollTail {
		l.scrollTail[i] = nil
	}
	for i := range l.topUntil {
		l.topUntil[i] = -1
		l.bottomUntil[i] = -1
	}
	l.bucketSec = -1
	l.bucketCount = 0
	lo, hi := 0, len(l.items)
	for lo < hi {
		mid := (lo + hi) / 2
		if l.items[mid].Time < start {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	l.cursor = lo
	l.lastTime = t
	l.hasLast = true
	l.advance(t)
}

func (l *danmakuLayout) advance(t float64) {
	if len(l.items) == 0 {
		l.active = l.active[:0]
		return
	}
	if !l.hasLast || t < l.lastTime-0.25 || t-l.lastTime > 0.25 {
		l.seek(t)
	}
	l.lastTime = t
	for l.cursor < len(l.items) && l.items[l.cursor].Time <= t {
		l.place(l.items[l.cursor], t)
		l.cursor++
	}
	keep := l.active[:0]
	for _, p := range l.active {
		age := t - p.item.Time
		if p.item.Mode == danmaku.Scroll && age > danmakuScrollSec {
			continue
		}
		if p.item.Mode != danmaku.Scroll && age > danmakuFixedSec {
			continue
		}
		keep = append(keep, p)
	}
	l.active = keep
}

func (l *danmakuLayout) place(item *danmaku.Item, now float64) {
	sec := int(item.Time)
	if sec != l.bucketSec {
		l.bucketSec = sec
		l.bucketCount = 0
	}
	if l.bucketCount >= danmakuMaxPerSec {
		return
	}
	tl := ui.ShapeText(item.Text, l.textStyle, 0)
	if tl == nil || tl.Width <= 0 {
		return
	}
	width := tl.Width
	if item.Mode == danmaku.Scroll {
		lane := l.scrollLane(item, width, now)
		if lane < 0 {
			return
		}
		p := &danmakuPlaced{item: item, layout: tl, lane: lane, width: width}
		l.scrollTail[lane] = p
		l.active = append(l.active, p)
		l.bucketCount++
		return
	}
	until := l.topUntil
	if item.Mode == danmaku.Bottom {
		until = l.bottomUntil
	}
	for i := range until {
		if until[i] <= item.Time {
			until[i] = item.Time + danmakuFixedSec
			l.active = append(l.active, &danmakuPlaced{item: item, layout: tl, lane: i, width: width})
			l.bucketCount++
			return
		}
	}
}

func (l *danmakuLayout) speed(w float32) float32 {
	return (l.width + w) / danmakuScrollSec
}

func (l *danmakuLayout) scrollX(p *danmakuPlaced, t float64) float32 {
	return l.width - float32(t-p.item.Time)*l.speed(p.width)
}

func (l *danmakuLayout) scrollLane(item *danmaku.Item, width float32, now float64) int {
	for lane := 0; lane < len(l.scrollTail); lane++ {
		prev := l.scrollTail[lane]
		if prev == nil {
			return lane
		}
		prevRight := l.scrollX(prev, now) + prev.width
		if prevRight+danmakuGap > l.width {
			continue
		}
		vPrev := l.speed(prev.width)
		vNew := l.speed(width)
		if vNew > vPrev {
			prevExit := (l.scrollX(prev, now) + prev.width) / vPrev
			newHeadAtExit := l.width - vNew*prevExit
			if newHeadAtExit < danmakuGap {
				continue
			}
		}
		return lane
	}
	return -1
}

// bakeDanmakuKey identifies a baked comment: same text, color, font size
// and device scale draw identically.
func bakeDanmakuKey(text string, color uint32, size, q float32) string {
	return strconv.FormatUint(uint64(color), 36) + "|" +
		strconv.FormatFloat(float64(size), 'f', 2, 32) + "|" +
		strconv.FormatFloat(float64(q), 'f', 2, 32) + "|" + text
}

// bakeDanmaku returns the comment's canvas, drawing it into one the
// first time it shows: text shaped at q times the font size rasterizes
// at the window's device pixels, and the shadow pass is included. The
// canvas is shown by drawDanmaku for the price of an image.
func (a *App) bakeDanmaku(p *ui.Painter, placed *danmakuPlaced, size, q float32) *danmakuBake {
	ov := &a.danmakuView
	if q <= 0 {
		q = 1
	}
	if ov.bakedSize != size || math.Abs(float64(ov.bakedScale-q)) > 0.01 {
		// A style or window-scale change makes every bake stale.
		ov.bakes = nil
		ov.bakeOrder = nil
		ov.bakedSize = size
		ov.bakedScale = q
	}
	key := bakeDanmakuKey(placed.item.Text, placed.item.Color, size, q)
	if b, ok := ov.bakes[key]; ok {
		return b
	}
	// Shaping at the baked size keeps glyphs hinted on the canvas's own
	// pixel grid, without a transform.
	tl := ui.ShapeText(placed.item.Text, s.Of(
		s.FontSize(size*q), s.FontWeight(s.Medium), s.NoWrap(true)), 0)
	if tl == nil || tl.Width <= 0 {
		return nil
	}
	pad := float32(danmakuBakePad) * q
	w := int(math.Ceil(float64(tl.Width))) + 2*int(pad)
	h := int(math.Ceil(float64(tl.Height))) + 2*int(pad)
	cv := ui.NewCanvas(w, h)
	cv.Draw(p, func(cp *ui.Painter) {
		x, y := pad, pad
		cp.Text(tl, x+danmakuShadowOffset[0]*q, y+danmakuShadowOffset[1]*q, s.RGBA(0, 0, 0, 0.8))
		c := placed.item.Color
		cp.Text(tl, x, y, s.RGBA(uint8(c>>16), uint8(c>>8), uint8(c), 1))
	})
	b := &danmakuBake{cv: cv, w: w, h: h}
	if ov.bakes == nil {
		ov.bakes = make(map[string]*danmakuBake)
	}
	if _, dup := ov.bakes[key]; !dup {
		ov.bakeOrder = append(ov.bakeOrder, key)
		if len(ov.bakeOrder) > danmakuBakeMax {
			delete(ov.bakes, ov.bakeOrder[0])
			ov.bakeOrder = ov.bakeOrder[1:]
		}
	}
	ov.bakes[key] = b
	return b
}

func (a *App) drawDanmaku(pt *ui.Painter, r ui.Rect) {
	track := a.danmakuTrack.Peek()
	if track == nil || len(track.Items) == 0 || r.W <= 0 || r.H <= 0 || !a.danmakuOn.Peek() {
		return
	}
	ov := &a.danmakuView
	if ov.track != track {
		ov.track = track
		ov.layout.setTrack(track)
		ov.hasAnchor = false
	}
	fontSize := float32(clampDanmakuSize(a.danmakuSize.Peek()))
	areaFrac := float32(clampDanmakuArea(a.danmakuArea.Peek()))
	resized := ov.layout.configure(r.W, r.H, fontSize, areaFrac)
	st := a.pStatus.Peek()
	now := pt.Now()
	rate := a.rate.Peek()
	if rate <= 0 {
		rate = 1
	}
	playing := st.State == mpv.StatePlaying && !st.Paused && !st.Buffering && !a.seekBusy.Peek()
	pos := st.Position
	if playing && !ov.wasPlaying {
		// Keep the frozen comments moving instead of clearing them on resume.
		ov.anchorPos = pos
		ov.anchorAt = now
	}
	ov.wasPlaying = playing
	if !ov.hasAnchor {
		ov.hasAnchor = true
		ov.enginePos = pos
		ov.anchorPos = pos
		ov.anchorAt = now
		ov.layout.seek(pos)
		resized = false
	}
	if pos != ov.enginePos {
		if playing {
			// time-pos reaches the UI throttled to 10 Hz, so it lags what
			// is playing by up to that interval. Re-anchoring the
			// extrapolated clock to every update drags the comments back
			// and shows as stutter: keep extrapolating, and re-anchor only
			// when the gap says playback really moved, a seek or a stall.
			predicted := ov.anchorPos + now.Sub(ov.anchorAt).Seconds()*rate
			if pos < predicted-0.5 || pos > predicted+0.75 {
				ov.anchorPos, ov.anchorAt = pos, now
				ov.layout.seek(pos)
				resized = false
			}
		} else if absFloat(pos-ov.enginePos) > 0.1 {
			ov.anchorPos, ov.anchorAt = pos, now
			ov.layout.seek(pos)
			resized = false
		}
		ov.enginePos = pos
	}
	t := pos
	if playing {
		t = ov.anchorPos + now.Sub(ov.anchorAt).Seconds()*rate
	} else if ov.layout.hasLast {
		// Hold the frame still while paused or buffering.
		t = ov.layout.lastTime
	}
	if t < 0 {
		t = 0
	}
	if resized {
		ov.layout.rebuild(t)
	} else {
		ov.layout.advance(t)
	}

	lineHeight := ov.layout.lineHeight
	areaBottom := r.H * ov.layout.areaFrac
	scale := pt.Scale()
	if scale <= 0 {
		scale = 1
	}
	for _, placed := range ov.layout.active {
		tl := placed.layout
		if tl == nil || tl.Width <= 0 {
			continue
		}
		var tx, top float32
		switch placed.item.Mode {
		case danmaku.Scroll:
			tx = ov.layout.scrollX(placed, t)
			if tx > r.W || tx+tl.Width < 0 {
				continue
			}
			top = float32(placed.lane) * lineHeight
		case danmaku.Top:
			tx = (r.W - tl.Width) / 2
			top = float32(placed.lane) * lineHeight
		default:
			tx = (r.W - tl.Width) / 2
			top = areaBottom - float32(placed.lane+1)*lineHeight
		}
		x := r.X + tx
		y := r.Y + top + (lineHeight-tl.Height)/2
		b := a.bakeDanmaku(pt, placed, fontSize, scale)
		if b == nil {
			continue
		}
		// The canvas holds the comment at scale pixels a DIP, with
		// danmakuBakePad DIPs of padding around the shadowed text.
		pad := float32(danmakuBakePad)
		pt.ImageRegion(b.cv.Bitmap(), ui.Rect{}, ui.Rect{
			X: x - pad, Y: y - pad,
			W: float32(b.w) / scale, H: float32(b.h) / scale,
		})
	}
	if playing {
		if ov.layout.hasScrollActive() {
			// Every display refresh, not a timer-paced rate: the timer's
			// jitter shows as stutter, and canvases make each frame cheap.
			pt.AnimationFrame()
		} else if d, ok := ov.layout.nextEvent(t); ok {
			if d < time.Second/60 {
				d = time.Second / 60
			}
			if d > time.Second {
				d = time.Second
			}
			pt.RepaintAfter(d)
		}
	}
}
