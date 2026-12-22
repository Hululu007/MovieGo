package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mpv "github.com/arixbit/mygo-player"

	"moviego/internal/danmaku"
	"moviego/internal/store"
)

const danmakuASSFilePrefix = "moviego-danmaku-"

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
		a.clearDanmakuSubtitle()
	}
	if a.danmakuLoading || a.danmakuTrack.Peek() != nil {
		return
	}
	if !a.danmakuOn.Peek() {
		return
	}
	c := a.ctx
	if c == nil || a.danmu == nil {
		return
	}
	if a.uiCtx.Err() != nil {
		return
	}
	manual := a.danmakuManualKey == key && strings.TrimSpace(a.danmakuManualCandidate.URL) != ""
	cand := a.danmakuManualCandidate
	gen := a.danmakuGen.Add(1)
	a.danmakuLoading = true
	go func() {
		ctx, cancel := context.WithTimeout(a.uiCtx, 90*time.Second)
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
			if err != nil {
				if manual {
					a.danmakuManualKey = ""
					a.danmakuManualCandidate = danmaku.Candidate{}
					a.toast(T("弹幕加载失败"))
					return
				}
				// Keep the key so toggling again or reloading retries, but
				// fail quietly: many titles simply have no danmaku source.
				if !errors.Is(err, danmaku.ErrNotFound) {
					a.danmakuKey = ""
				}
				return
			}
			a.danmakuTrack.Set(track)
			a.syncDanmakuSubtitle()
		})
	}()
}

func (a *App) clearDanmakuManual() {
	a.danmakuManualKey = ""
	a.danmakuManualCandidate = danmaku.Candidate{}
}

// resetDanmaku drops the current track and invalidates in-flight fetches.
func (a *App) resetDanmaku() {
	a.danmakuGen.Add(1)
	a.danmakuKey = ""
	a.danmakuLoading = false
	if a.danmakuTrack != nil {
		a.danmakuTrack.Set(nil)
	}
	a.clearDanmakuSubtitle()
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
		a.syncDanmakuSubtitle()
		a.toast(T("弹幕已开启"))
	} else {
		if p := a.player.Peek(); p != nil && a.danmakuSubID != 0 {
			_ = p.SetSecondarySubtitleVisible(false)
		}
		a.toast(T("弹幕已关闭"))
	}
	a.showPlayerChrome()
}

func danmakuIsSubtitleTrack(tr mpv.Track) bool {
	if tr.Type != mpv.TrackSub {
		return false
	}
	return strings.HasPrefix(filepath.Base(tr.ExternalFilename), danmakuASSFilePrefix)
}

// clearDanmakuSubtitle drops the applied ASS track state and its temp files.
func (a *App) clearDanmakuSubtitle() {
	if p := a.player.Peek(); p != nil && a.danmakuSubID != 0 {
		_ = p.DisableSecondarySubtitleTrack()
	}
	a.danmakuSubID = 0
	a.danmakuSubTrack = nil
	a.danmakuSubSize = 0
	a.danmakuSubArea = 0
	for _, f := range a.danmakuSubFiles {
		_ = os.Remove(f)
	}
	a.danmakuSubFiles = nil
}

// syncDanmakuSubtitle makes the player's secondary ASS subtitle match the
// current danmaku state, track and style.
func (a *App) syncDanmakuSubtitle() {
	if a.danmakuOn == nil || a.danmakuSize == nil || a.danmakuArea == nil {
		return
	}
	p := a.player.Peek()
	if p == nil {
		return
	}
	snap := p.Snapshot()
	if snap.State == mpv.StateIdle || snap.State == mpv.StateLoading {
		return
	}
	if !a.danmakuOn.Peek() {
		if a.danmakuSubID != 0 {
			_ = p.SetSecondarySubtitleVisible(false)
		}
		return
	}
	tr := a.danmakuTrack.Peek()
	if tr == nil || len(tr.Items) == 0 || a.playerErr.Peek() != "" {
		return
	}
	size := clampDanmakuSize(a.danmakuSize.Peek())
	area := clampDanmakuArea(a.danmakuArea.Peek())
	if a.danmakuSubID != 0 && a.danmakuSubTrack == tr && a.danmakuSubSize == size && a.danmakuSubArea == area {
		if snap.SecondarySubTrackID == a.danmakuSubID && snap.SecondarySubVisible {
			return
		}
		if snap.SecondarySubTrackID == a.danmakuSubID {
			_ = p.SetSecondarySubtitleVisible(true)
		} else {
			_ = p.SelectSecondarySubtitleTrack(a.danmakuSubID)
		}
		return
	}
	a.applyDanmakuSubtitle(p, tr, size, area)
}

// applyDanmakuSubtitle writes a new ASS script and selects it as the secondary
// subtitle track, so libmpv/libass draws the comments with the video.
func (a *App) applyDanmakuSubtitle(p *mpv.Player, tr *danmaku.Track, size, area float64) {
	content := danmaku.BuildASS(tr, size, area)
	f, err := os.CreateTemp("", danmakuASSFilePrefix+"*.ass")
	if err != nil {
		return
	}
	name := f.Name()
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		_ = os.Remove(name)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	beforeSnap := p.Snapshot()
	before := map[int64]bool{}
	for _, t := range p.SubtitleTracks() {
		before[t.ID] = true
	}
	if err := p.AddSubtitleFile(name, mpv.SubtitleCached); err != nil {
		_ = os.Remove(name)
		return
	}
	// Never let the danmaku track become the primary subtitle.
	if p.Snapshot().SubTrackID != beforeSnap.SubTrackID {
		if beforeSnap.SubTrackID != 0 {
			_ = p.SelectSubtitleTrack(beforeSnap.SubTrackID)
		} else {
			_ = p.DisableSubtitleTrack()
		}
	}
	id := int64(0)
	for _, t := range p.SubtitleTracks() {
		if !before[t.ID] && danmakuIsSubtitleTrack(t) {
			id = t.ID
			break
		}
	}
	if id == 0 {
		for _, t := range p.SubtitleTracks() {
			if !before[t.ID] && t.Type == mpv.TrackSub {
				id = t.ID
				break
			}
		}
	}
	if id == 0 {
		_ = os.Remove(name)
		return
	}
	if err := p.SelectSecondarySubtitleTrack(id); err != nil {
		_ = os.Remove(name)
		return
	}
	for _, old := range a.danmakuSubFiles {
		_ = os.Remove(old)
	}
	a.danmakuSubFiles = []string{name}
	a.danmakuSubID = id
	a.danmakuSubTrack = tr
	a.danmakuSubSize = size
	a.danmakuSubArea = area
}

// scheduleDanmakuStyleApply regenerates the ASS track shortly after a size or
// display-area slider stops moving.
func (a *App) scheduleDanmakuStyleApply() {
	if a.danmakuStyleCancel != nil {
		a.danmakuStyleCancel()
		a.danmakuStyleCancel = nil
	}
	if a.ctx == nil || a.danmakuTrack == nil || a.danmakuTrack.Peek() == nil {
		return
	}
	a.danmakuStyleCancel = a.ctx.After(220*time.Millisecond, func() {
		a.danmakuStyleCancel = nil
		a.syncDanmakuSubtitle()
	})
}
