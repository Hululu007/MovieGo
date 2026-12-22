package app

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	mpv "github.com/arixbit/mygo-player"

	"moviego/internal/moviego"
)

// lineKey identifies one play line within a detail page or playback session.
func lineKey(idx int, src moviego.PlaySource) string {
	return fmt.Sprintf("%d\x00%s", idx, sourceLabel(src))
}

type lineCandidate struct {
	sourceIdx  int
	episodeIdx int
}

// matchEpisodeIndex finds the episode on another line that represents the
// same episode: numbered episodes match by real episode number, while
// unnumbered entries fall back to the same source position.
func matchEpisodeIndex(dst moviego.PlaySource, title string, number, fallbackIdx int) (int, bool) {
	if number > 0 {
		for i, ep := range dst.Episodes {
			p := parseSourceEpisode(ep.Name, title)
			if !p.Extra && p.Number == number {
				return i, true
			}
		}
		return 0, false
	}
	if fallbackIdx >= 0 && fallbackIdx < len(dst.Episodes) {
		return fallbackIdx, true
	}
	return 0, false
}

// planLineCandidates plans backup lines for the same episode in detail order.
// It skips lines already tried, lines without the matching episode, and lines
// whose episode resolves to the very same URL.
func planLineCandidates(sources []moviego.PlaySource, title string, currentSourceIdx, currentEpIdx int, tried map[string]bool, max int) []lineCandidate {
	if max <= 0 || currentSourceIdx < 0 || currentSourceIdx >= len(sources) {
		return nil
	}
	cur := sources[currentSourceIdx]
	if currentEpIdx < 0 || currentEpIdx >= len(cur.Episodes) {
		return nil
	}
	number := 0
	if p := parseSourceEpisode(cur.Episodes[currentEpIdx].Name, title); !p.Extra && p.Number > 0 {
		number = p.Number
	}
	curURL := strings.TrimSpace(cur.Episodes[currentEpIdx].URL)
	var out []lineCandidate
	for i, src := range sources {
		if i == currentSourceIdx || len(src.Episodes) == 0 || tried[lineKey(i, src)] {
			continue
		}
		epIdx, ok := matchEpisodeIndex(src, title, number, currentEpIdx)
		if !ok {
			continue
		}
		if strings.TrimSpace(src.Episodes[epIdx].URL) == curURL {
			continue
		}
		out = append(out, lineCandidate{sourceIdx: i, episodeIdx: epIdx})
		if len(out) >= max {
			break
		}
	}
	return out
}

// defaultSourceIndex prefers the saved source, but skips empty and failed
// lines so opening a detail page does not land on a dead line.
func defaultSourceIndex(sources []moviego.PlaySource, preferred int, failed map[string]bool) int {
	if preferred >= 0 && preferred < len(sources) {
		src := sources[preferred]
		if len(src.Episodes) > 0 && !failed[lineKey(preferred, src)] {
			return preferred
		}
	}
	for i, src := range sources {
		if len(src.Episodes) > 0 && !failed[lineKey(i, src)] {
			return i
		}
	}
	if preferred >= 0 && preferred < len(sources) {
		return preferred
	}
	for i, src := range sources {
		if len(src.Episodes) > 0 {
			return i
		}
	}
	return 0
}

type playbackFailureKind int

const (
	failureUnknown playbackFailureKind = iota
	failureTransient
	failurePermanent
)

var (
	httpFailureStatusRe = regexp.MustCompile(`\b(?:403|404|410|500|502|503|504)\b`)
	expiredPlaybackRe   = regexp.MustCompile(`(?i)\b(?:http(?:/\d(?:\.\d)?)?(?:\s+(?:error|status(?:\s+code)?))?|server\s+returned|status(?:\s+code)?)\s*[:=]?\s*(?:403|410)\b`)
)

// isExpiredPlaybackError reports a signed playback URL that has expired
// (HTTP 403/410), which can be recovered by resolving the same episode again.
func isExpiredPlaybackError(raw string) bool {
	return expiredPlaybackRe.MatchString(raw)
}

// classifyPlaybackFailure mirrors the failure classes used for auto line
// switching: permanent errors switch immediately, transient ones wait briefly
// so playback that recovers on its own is not interrupted.
func classifyPlaybackFailure(raw string) playbackFailureKind {
	text := strings.ToLower(strings.TrimSpace(raw))
	if text == "" {
		return failureUnknown
	}
	for _, marker := range []string{
		"resolve hostname", "does not resolve", "could not resolve",
		"name or service not known", "nodename nor servname",
		"http error", "format not supported", "unsupported format",
		"could not open codec", "unrecognized file format",
		"failed to recognize file format", "invalid data found",
		"failed to open", "could not open", "播放启动超时",
	} {
		if strings.Contains(text, marker) {
			return failurePermanent
		}
	}
	if httpFailureStatusRe.MatchString(text) {
		return failurePermanent
	}
	for _, marker := range []string{
		"timed out", "timeout", "connection refused", "connection reset",
		"network is unreachable", "stream ends prematurely", "ffurl_read",
		"no audio or video data", "no video or audio data",
	} {
		if strings.Contains(text, marker) {
			return failureTransient
		}
	}
	return failureUnknown
}

// markLineFailed records or clears a line's failed marker for the detail
// page. It only changes UI state, never the auto-switch candidate filtering.
func (a *App) markLineFailed(idx int, src moviego.PlaySource, failed bool) {
	cur := a.lineFailed.Peek()
	key := lineKey(idx, src)
	if cur[key] == failed {
		return
	}
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if failed {
		next[key] = true
	} else {
		delete(next, key)
	}
	a.lineFailed.Set(next)
}

// failoverLine marks the current line failed and starts the next untried line
// for the same episode, keeping the playback position.
func (a *App) failoverLine(sess *playSession, resume float64, reason string) bool {
	if sess == nil || sess.IsLive || sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return false
	}
	cur := sess.Sources[sess.SourceIdx]
	a.saveProgress()
	a.markLineFailed(sess.SourceIdx, cur, true)
	candidates := planLineCandidates(sess.Sources, sess.Vod.Name, sess.SourceIdx, sess.EpIdx, a.playTried, 1)
	if len(candidates) == 0 {
		return false
	}
	cand := candidates[0]
	src := sess.Sources[cand.sourceIdx]
	if a.playTried == nil {
		a.playTried = map[string]bool{}
	}
	a.playTried[lineKey(cand.sourceIdx, src)] = true
	if reason == "" {
		reason = T("不可用")
	}
	a.toast(fmt.Sprintf(T("线路「%s」%s，正在尝试「%s」…"), sourceLabel(cur), reason, sourceLabel(src)))
	next := *sess
	next.SourceIdx = cand.sourceIdx
	next.EpIdx = cand.episodeIdx
	next.Resume = resume
	next.LineSwitched = true
	next.Refreshed = false
	next.ResolveRetries = 0
	a.playForce = false
	a.playForceTried = false
	a.player.Set(nil)
	a.playerInfo.Set(&next)
	a.detailSource.Set(cand.sourceIdx)
	a.detailPlayEp.Set(cand.episodeIdx)
	a.startPlayLoad(&next)
	return true
}

// handlePlaybackError decides whether an early playback error should switch
// lines. It reports true when a switch was started or queued so callers do
// not surface the raw error panel.
func (a *App) handlePlaybackError(gen int64, sess *playSession, position float64, raw string) bool {
	if a.playGen.Load() != gen {
		return false
	}
	if a.playErrGen == gen {
		return true
	}
	if sess == nil || sess.IsLive {
		return false
	}
	if sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) || sess.EpIdx < 0 || sess.EpIdx >= len(sess.Sources[sess.SourceIdx].Episodes) {
		return false
	}
	// Signed netdisk links (HTTP 403/410) can be refreshed once on the same
	// line before falling back to another line.
	if !sess.Refreshed && isExpiredPlaybackError(raw) {
		a.playErrGen = gen
		a.toast(T("播放地址已过期，正在刷新播放地址…"))
		return a.refreshCurrentLine(sess, position)
	}
	const earlyWindow = 15.0
	if position >= sess.Resume+earlyWindow {
		return false
	}
	// Before giving up on the line, retry the same address once in force mode:
	// no relay, no read-ahead, no probing and a demuxer taken from the URL.
	if !a.playForce && !a.playForceTried && shouldRetryForce(raw) {
		a.playErrGen = gen
		if a.retryForcePlay(sess, position) {
			a.toast(T("正在尝试强制播放…"))
			return true
		}
		a.playErrGen = 0
	}
	if len(planLineCandidates(sess.Sources, sess.Vod.Name, sess.SourceIdx, sess.EpIdx, a.playTried, 1)) == 0 {
		return false
	}
	a.playErrGen = gen
	if classifyPlaybackFailure(raw) == failurePermanent {
		if a.failoverLine(sess, position, T("不可用")) {
			return true
		}
		a.playErrGen = 0
		return false
	}
	a.playSwitchPending = true
	a.playSwitchGen = gen
	a.playSwitchBase = position
	token := a.playSwitchToken + 1
	a.playSwitchToken = token
	c := a.ctx
	if c == nil {
		return false
	}
	c.After(2*time.Second, func() {
		if token != a.playSwitchToken || !a.playSwitchPending || a.playGen.Load() != gen {
			return
		}
		a.playSwitchPending = false
		if st := a.pStatus.Peek(); st.Position >= a.playSwitchBase+1 {
			a.playErrGen = 0
			return
		}
		if !a.failoverLine(sess, position, T("加载失败")) {
			a.playerErr.Set(T("播放出错：") + raw)
		}
	})
	return true
}

// refreshCurrentLine re-resolves the same episode once to obtain a fresh
// signed address and resumes at the same position.
func (a *App) refreshCurrentLine(sess *playSession, position float64) bool {
	if sess == nil || sess.IsLive || sess.Refreshed {
		return false
	}
	next := *sess
	next.Refreshed = true
	next.LineSwitched = false
	next.Resume = position
	a.playForce = false
	a.playForceTried = false
	a.player.Set(nil)
	a.playerInfo.Set(&next)
	a.startPlayLoad(&next)
	return true
}

// shouldRetryResolve reports whether a failed play lookup is worth repeating
// on the same line: upstream timeouts, dropped connections and empty replies
// are often transient, while "needs a parser" style errors are final.
func shouldRetryResolve(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, marker := range []string{
		"timeout", "timed out", "超时", "未返回播放地址", "connection reset",
		"connection refused", "socket", "eof", "网络", "解析失败", "503", "504", "502",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// shouldRetryForce reports whether a playback error looks like a format,
// probe, decoder or transport problem that a permissive second attempt could
// recover from, rather than a dead link.
func shouldRetryForce(raw string) bool {
	text := strings.ToLower(strings.TrimSpace(raw))
	if text == "" {
		return false
	}
	for _, marker := range []string{
		"recognize file format", "unrecognized", "invalid data", "unsupported",
		"not supported", "format", "codec", "demuxer", "probe", "parse",
		"timed out", "timeout", "connection reset", "premature",
		"no video or audio", "no audio or video", "播放启动超时",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// retryForcePlay reopens the same line and position in force mode.
func (a *App) retryForcePlay(sess *playSession, position float64) bool {
	if sess == nil || sess.IsLive || a.playForceTried {
		return false
	}
	a.playForceTried = true
	a.playForce = true
	next := *sess
	next.Resume = position
	next.LineSwitched = false
	a.player.Set(nil)
	a.playerInfo.Set(&next)
	a.startPlayLoad(&next)
	return true
}

// startStartupWatchdog switches lines when a source neither errors nor starts
// playback within startupTimeout, covering links that hang during loading.
func (a *App) startStartupWatchdog(gen int64, sess *playSession) {
	if sess == nil || sess.IsLive || a.ctx == nil {
		return
	}
	a.ctx.After(15*time.Second, func() {
		if a.playGen.Load() != gen || a.playerErr.Peek() != "" {
			return
		}
		st := a.pStatus.Peek()
		if st.EOF || st.State == mpv.StateEnded {
			return
		}
		if (st.State == mpv.StatePlaying || st.State == mpv.StatePaused || st.Paused) && (st.Duration > 0 || st.Position > 0) {
			return
		}
		if a.handlePlaybackError(gen, sess, st.Position, "播放启动超时") {
			return
		}
		a.playerErr.Set(T("播放启动超时，请重试或切换线路"))
	})
}

// hasBackupLine reports whether another untried line can play the same
// episode, used to offer a manual line switch from the error panel.
func (a *App) hasBackupLine() bool {
	sess := a.playerInfo.Peek()
	if sess == nil || sess.IsLive || sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return false
	}
	return len(planLineCandidates(sess.Sources, sess.Vod.Name, sess.SourceIdx, sess.EpIdx, a.playTried, 1)) > 0
}

// switchLineFromError switches lines manually from the player error panel.
func (a *App) switchLineFromError() {
	sess := a.playerInfo.Peek()
	if sess == nil {
		return
	}
	pos := a.pStatus.Peek().Position
	if pos <= 0 && sess.Resume > 0 {
		pos = sess.Resume
	}
	a.playErrGen = 0
	if !a.failoverLine(sess, pos, T("不可用")) {
		a.toast(T("没有其他可用线路"))
	}
}
