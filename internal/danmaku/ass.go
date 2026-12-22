package danmaku

import (
	"fmt"
	"math"
	"strings"
)

const (
	assPlayResX = 1920.0
	assPlayResY = 1080.0
	// User size 14-34 DIP maps to 28-68 ASS units at 1080p.
	assSizeScale   = 2.0
	assLineRatio   = 1.5
	assScrollSec   = 8.0
	assFixedSec    = 4.0
	assMaxPerSec   = 12
	assMinFontSize = 14.0
	assMaxFontSize = 34.0
	assMinArea     = 0.25
	assDefaultArea = 0.75
)

// BuildASS renders the track as an ASS subtitle script. libmpv's libass
// renderer draws it with the video, synchronized and paused by the player.
func BuildASS(tr *Track, fontSize, areaFrac float64) string {
	if fontSize < assMinFontSize {
		fontSize = assMinFontSize
	}
	if fontSize > assMaxFontSize {
		fontSize = assMaxFontSize
	}
	if areaFrac <= 0 {
		areaFrac = assDefaultArea
	}
	if areaFrac < assMinArea {
		areaFrac = assMinArea
	}
	if areaFrac > 1 {
		areaFrac = 1
	}
	fs := fontSize * assSizeScale
	lineH := fs * assLineRatio
	lanes := int((assPlayResY * areaFrac) / lineH)
	if lanes < 1 {
		lanes = 1
	}
	areaBottom := assPlayResY * areaFrac
	gap := fs * 1.2
	centerX := assPlayResX / 2

	var b strings.Builder
	fmt.Fprintf(&b, "[Script Info]\nTitle: MovieGo Danmaku\nScriptType: v4.00+\nPlayResX: %.0f\nPlayResY: %.0f\nScaledBorderAndShadow: yes\nWrapStyle: 2\nCollisions: Normal\n\n", assPlayResX, assPlayResY)
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&b, "Style: Danmaku,sans-serif,%.1f,&H00FFFFFF,&H00FFFFFF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,2.0,1.0,7,0,0,0,1\n\n", fs)
	b.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	type scrollTail struct {
		start float64
		width float64
	}
	scroll := make([]scrollTail, lanes)
	scrollSet := make([]bool, lanes)
	topUntil := make([]float64, lanes)
	bottomUntil := make([]float64, lanes)
	for i := 0; i < lanes; i++ {
		topUntil[i] = -1
		bottomUntil[i] = -1
	}
	bucketSec := -1
	bucketCount := 0
	allow := func(t float64) bool {
		sec := int(t)
		if sec != bucketSec {
			bucketSec = sec
			bucketCount = 0
		}
		if bucketCount >= assMaxPerSec {
			return false
		}
		bucketCount++
		return true
	}
	if tr != nil {
		for i := range tr.Items {
			item := &tr.Items[i]
			if item.Time < 0 {
				continue
			}
			text := escapeASSText(item.Text)
			if text == "" {
				continue
			}
			if !allow(item.Time) {
				continue
			}
			width := assTextWidth(text, fs) + fs*0.5
			switch item.Mode {
			case Scroll:
				lane := -1
				for j := 0; j < lanes; j++ {
					if !scrollSet[j] {
						lane = j
						break
					}
					prev := scroll[j]
					dt := item.Time - prev.start
					prevX := assPlayResX - dt*(assPlayResX+prev.width)/assScrollSec
					prevRight := prevX + prev.width
					if prevRight+gap > assPlayResX {
						continue
					}
					vPrev := (assPlayResX + prev.width) / assScrollSec
					vNew := (assPlayResX + width) / assScrollSec
					if vNew > vPrev {
						prevExit := prevRight / vPrev
						newHeadAtExit := assPlayResX - vNew*prevExit
						if newHeadAtExit < gap {
							continue
						}
					}
					lane = j
					break
				}
				if lane < 0 {
					continue
				}
				scroll[lane] = scrollTail{start: item.Time, width: width}
				scrollSet[lane] = true
				y := float64(lane) * lineH
				startX := assPlayResX
				endX := -width
				writeEvent(&b, assTime(item.Time), assTime(item.Time+assScrollSec),
					fmt.Sprintf("{\\an7\\move(%.0f,%.0f,%.0f,%.0f)%s}%s", startX, y, endX, y, assColor(item.Color), text))
			case Top:
				lane := -1
				for j := 0; j < lanes; j++ {
					if topUntil[j] <= item.Time {
						lane = j
						break
					}
				}
				if lane < 0 {
					continue
				}
				topUntil[lane] = item.Time + assFixedSec
				y := float64(lane) * lineH
				writeEvent(&b, assTime(item.Time), assTime(item.Time+assFixedSec),
					fmt.Sprintf("{\\an8\\pos(%.0f,%.0f)%s}%s", centerX, y, assColor(item.Color), text))
			default:
				lane := -1
				for j := 0; j < lanes; j++ {
					if bottomUntil[j] <= item.Time {
						lane = j
						break
					}
				}
				if lane < 0 {
					continue
				}
				bottomUntil[lane] = item.Time + assFixedSec
				y := areaBottom - float64(lane)*lineH
				writeEvent(&b, assTime(item.Time), assTime(item.Time+assFixedSec),
					fmt.Sprintf("{\\an2\\pos(%.0f,%.0f)%s}%s", centerX, y, assColor(item.Color), text))
			}
		}
	}
	return b.String()
}

func writeEvent(b *strings.Builder, start, end, text string) {
	fmt.Fprintf(b, "Dialogue: 0,%s,%s,Danmaku,,0,0,0,,%s\n", start, end, text)
}

func assTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	cs := int(math.Round(sec * 100))
	h := cs / 360000
	cs %= 360000
	m := cs / 6000
	cs %= 6000
	s := cs / 100
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs%100)
}

func assColor(rgb uint32) string {
	r := (rgb >> 16) & 0xFF
	g := (rgb >> 8) & 0xFF
	b := rgb & 0xFF
	return fmt.Sprintf("\\c&H%02X%02X%02X&", b, g, r)
}

// assTextWidth estimates the rendered width in ASS units for lane planning
// and for moving the whole comment off screen.
func assTextWidth(text string, fs float64) float64 {
	w := 0.0
	for _, r := range text {
		switch {
		case r == ' ' || r == '\t':
			w += fs * 0.3
		case r < 0x2E80:
			w += fs * 0.58
		default:
			w += fs
		}
	}
	if w <= 0 {
		return fs
	}
	return w
}

// escapeASSText keeps comment text from starting ASS override blocks or
// injecting line breaks.
func escapeASSText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '{':
			b.WriteRune('｛')
		case '}':
			b.WriteRune('｝')
		case '\\':
			b.WriteRune('＼')
		case '\n', '\r', '\t':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}
