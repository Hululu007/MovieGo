package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/moviego"
)

const livePageSize = 120

// liveViewState is what the live page renders.
type liveViewState struct {
	Channels []moviego.LiveChannel
	Groups   []string
	Group    string
	Loading  bool
	Error    string
}

func (a *App) livePage() {
	installPosterClient()
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.PaddingTop(navHeight))).Draw(a.drawSearchAurora).Children(func() {
		a.liveHeader()
		a.liveBody()
	})
}

func (a *App) liveHeader() {
	a.pageHeader(T("直播"), func() string {
		st := a.liveState.Get()
		if st == nil {
			return T("从配置的直播源加载频道")
		}
		if st.Loading {
			return T("正在加载直播频道…")
		}
		if len(st.Channels) == 0 {
			if st.Error != "" {
				return T("直播源加载失败")
			}
			return T("还没有可用的直播频道")
		}
		return fmt.Sprintf(T("共 %d 个频道 · %d 个分组"), len(st.Channels), len(st.Groups))
	}, func() {
		ui.Show(func() bool {
			st := a.liveState.Get()
			return st != nil && !st.Loading
		}, func() {
			ghostAction(icRefresh, T("刷新")).OnClick(a.loadLive)
		})
	})
}

func (a *App) liveBody() {
	ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Children(func() {
		ui.Show(func() bool {
			st := a.liveState.Get()
			return st == nil || (st.Loading && len(st.Channels) == 0)
		}, func() {
			catLoadingBlock(catHomeGIF, T("正在加载直播频道…"))
		})
		ui.Show(func() bool {
			st := a.liveState.Get()
			return st != nil && !st.Loading && len(st.Channels) == 0 && st.Error != ""
		}, func() {
			// The message follows the error as it changes between retries.
			ui.Dynamic(func() {
				msg := ""
				if st := a.liveState.Get(); st != nil {
					msg = st.Error
				}
				errorBlock(msg, T("重试"), a.loadLive)
			})
		})
		ui.Show(func() bool {
			st := a.liveState.Get()
			return st != nil && !st.Loading && len(st.Channels) == 0 && st.Error == ""
		}, func() {
			emptyBlock(T("还没有直播频道"), T("在配置中添加 lives 直播源"), "", nil)
		})
		ui.Show(func() bool {
			st := a.liveState.Get()
			return st != nil && len(st.Channels) > 0
		}, func() {
			a.liveContent()
		})
	})
}

func (a *App) liveContent() {
	ui.Dynamic(func() {
		st := a.liveState.Get()
		if st == nil || len(st.Channels) == 0 {
			return
		}
		query := strings.ToLower(strings.TrimSpace(a.liveQuery.Get()))
		counts := map[string]int{}
		lines := map[string]int{}
		for _, ch := range st.Channels {
			counts[ch.Group]++
			lines[ch.Group+"\x00"+ch.Name]++
		}
		var filtered []moviego.LiveChannel
		for _, ch := range st.Channels {
			if st.Group != "" && ch.Group != st.Group {
				continue
			}
			if query != "" &&
				!strings.Contains(strings.ToLower(ch.Name), query) &&
				!strings.Contains(strings.ToLower(ch.Group), query) {
				continue
			}
			filtered = append(filtered, ch)
		}
		ui.Row().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Align(s.Start), s.Padding(0, 36, 0, 36), s.Gap(20))).Children(func() {
			a.liveGroupSidebar(st, counts)
			ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Gap(12))).Children(func() {
				ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10))).Children(func() {
					ui.Box().Style(s.Grow(1))
					ui.SearchField(a.liveQuery).
						Placeholder(T("搜索频道")).
						Label(T("搜索频道")).
						Style(s.Of(
							s.Width(300), s.MaxWidth(300), s.Height(36), s.NoShrink(true),
							s.Radius(999), s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
							s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
							s.FontSize(13), s.Padding(0, 26, 0, 28),
							ui.Animate(softMotion),
							s.Hover(s.BorderColor(colLineHi)),
						))
				})
				if len(filtered) == 0 {
					ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0))).Children(func() {
						emptyBlock(T("没有匹配的频道"), T("换个分组或关键词再试试"), "", nil)
					})
				} else {
					total := len(filtered)
					// The shown window follows the limit as the viewer loads more pages.
					ui.Dynamic(func() {
						limit := a.liveLimit.Get()
						if limit <= 0 || limit > total {
							limit = total
						}
						shown := filtered[:limit]
						ui.ScrollView().Style(s.Of(s.Grow(1), s.Padding(0, 4, 24, 0), s.MinWidth(0))).Scrollbars(false).Children(func() {
							ui.Column().Style(s.Of(s.Gap(14), s.MinWidth(0))).Children(func() {
								ui.Box().Style(s.Of(
									s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(300))), s.Gap(12),
								)).Children(func() {
									for _, ch := range shown {
										c := ch
										n := lines[c.Group+"\x00"+c.Name]
										if n < 1 {
											n = 1
										}
										a.liveChannelCard(c, n)
									}
								})
								if len(shown) < total {
									ui.Row().Style(s.Of(s.Justify(s.Center), s.PaddingY(6))).Children(func() {
										ghostAction(nil, fmt.Sprintf(T("加载更多频道（已显示 %d / %d）"), len(shown), total)).OnClick(func() {
											a.liveLimit.Set(limit + livePageSize)
										})
									})
								}
							})
						})
					})
				}
			})
		})
	})
}

// liveGroupSidebar lists all channels and every group with its channel count.
func (a *App) liveGroupSidebar(st *liveViewState, counts map[string]int) {
	ui.Column().Style(s.Of(
		s.Width(200), s.Height(s.Fill), s.NoShrink(true), s.MinHeight(0), s.Padding(2, 0, 0, 0), s.Gap(4),
	)).Children(func() {
		ui.Text(T("频道分组")).Style(s.Of(
			s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colFaint),
			s.Padding(4, 10, 8, 10), s.LetterSpacing(0.6),
		))
		ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0))).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Of(s.Gap(4), s.MinWidth(0))).Children(func() {
				liveGroupItem(T("全部频道"), len(st.Channels), st.Group == "", func() { a.setLiveGroup("") })
				for _, group := range st.Groups {
					g := group
					liveGroupItem(g, counts[g], st.Group == g, func() { a.setLiveGroup(g) })
				}
			})
		})
	})
}

func liveGroupItem(label string, count int, active bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(38), s.Padding(0, 12), s.Radius(12), s.Gap(8),
		s.Align(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.BorderWidth(1),
		ui.Animate(softMotion),
		s.Dynamic(func() s.Attr {
			if active {
				bg := colPanel
				if isDarkPalette() {
					bg = colCard
				}
				return s.Of(
					s.Background(bg), s.BorderColor(colLine),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: colShadow}),
					s.Hover(s.Background(bg)),
				)
			}
			return s.Of(
				s.Background(s.Transparent), s.BorderColor(s.Transparent),
				s.Hover(s.Background(colPanel), s.BorderColor(colLine)),
			)
		}),
	)).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.MaxLines(1),
			ui.Animate(softMotion),
			s.FontWeight(func() s.Weight {
				if active {
					return s.Semibold
				}
				return s.Medium
			}),
			s.TextColor(func() s.Color {
				if active {
					return colText
				}
				return colMuted
			}),
		))
		ui.Text(fmt.Sprintf("%d", count)).Style(s.Of(
			s.FontSize(12), s.NoShrink(true),
			ui.Animate(softMotion),
			s.TextColor(func() s.Color {
				if active {
					return colInk
				}
				return colFaint
			}),
		)).ContentTransition(numMotion)
	})
}

func (a *App) liveChannelCard(ch moviego.LiveChannel, lines int) {
	ui.Row().Style(s.Of(
		s.Padding(10, 12), s.Gap(12), s.Align(s.Center), s.Radius(16), s.MinWidth(0),
		s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
		s.Cursor(s.CursorPointer),
		ui.Animate(cardMotion),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.98)),
		s.Hover(s.Y(-2), s.Scale(1.008), s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: colShadow})),
	)).OnClick(func() { a.playLive(ch) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Position(s.Relative),
			s.Align(s.Center), s.Justify(s.Center),
			ui.Animate(softMotion), s.Hover(s.Scale(1.06)),
		)).Children(func() {
			logo := liveLogoSource(ch)
			if logo == "" {
				liveChannelIcon()
				return
			}
			src := netimage.Load(logo, netimage.Options{MaxSide: 160})
			ui.Show(func() bool { return src.Get() == nil }, func() {
				liveChannelIcon()
			})
			ui.Show(func() bool { return src.Get() != nil }, func() {
				ui.Image(func() ui.ImageSource { return src.Get() }).Fit(ui.ScaleDown).Style(absFill)
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(ch.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MaxLines(1)))
			ui.Text(fmt.Sprintf(T("%s · %d 条线路"), ch.Group, lines)).Style(s.Of(s.FontSize(12), s.TextColor(colFaint), s.MaxLines(1)))
		})
	})
}

// liveChannelIcon is the fallback tile when a channel has no logo, so the
// card still reads as something to play instead of showing clipped text.
func liveChannelIcon() {
	ui.Box().Style(s.Of(
		s.Width(40), s.Height(40), s.Radius(12), s.NoShrink(true),
		s.Background(colWash), s.Align(s.Center), s.Justify(s.Center),
	)).Children(func() {
		ui.Icon(icPlay).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(colInk)))
	})
}

// liveLogoMirror serves the fanmingming channel logo set from GitHub, which
// stays reachable where the project's own domains can be DNS-polluted.
const liveLogoMirror = "https://raw.githubusercontent.com/fanmingming/live/main/"

// liveLogoSource picks a channel logo: the playlist's own logo when present,
// else the shared channel logo mirror keyed by channel name. Logos pointing
// at the fanmingming domains are rewritten to the GitHub copy of the same file.
func liveLogoSource(ch moviego.LiveChannel) string {
	name := strings.TrimSpace(ch.Name)
	if logo := strings.TrimSpace(ch.Logo); logo != "" {
		if u, err := url.Parse(logo); err == nil {
			switch strings.ToLower(u.Hostname()) {
			case "live.fanmingming.com", "live.fanmingming.cn":
				if p := u.EscapedPath(); strings.HasPrefix(p, "/tv/") {
					return liveLogoMirror + strings.TrimPrefix(p, "/")
				}
				return liveMirrorLogo(name)
			}
		}
		return logo
	}
	return liveMirrorLogo(name)
}

func liveMirrorLogo(name string) string {
	if name == "" {
		return ""
	}
	return liveLogoMirror + "tv/" + url.PathEscape(name) + ".png"
}

func (a *App) loadLive() {
	gen := a.liveGen.Add(1)
	settings := a.store.Settings()
	var sources []moviego.LiveSource
	if custom := strings.TrimSpace(settings.LiveSource); custom != "" {
		sources = []moviego.LiveSource{{Name: T("自定义直播源"), URL: custom}}
	} else if cfg := a.svc.Config(); cfg != nil && len(cfg.Lives) > 0 {
		sources = cfg.Lives
	}
	prev := a.liveState.Peek()
	group := ""
	if prev != nil {
		group = prev.Group
	}
	if len(sources) == 0 {
		a.liveState.Set(&liveViewState{Group: group})
		return
	}
	c := a.ctx
	if c == nil {
		return
	}
	a.liveLimit.Set(livePageSize)
	a.liveState.Set(&liveViewState{Group: group, Loading: true})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		defer cancel()
		channels, errs := moviego.LoadLiveChannels(ctx, a.loader, sources)
		c.Post(func() {
			if a.liveGen.Load() != gen {
				return
			}
			st := &liveViewState{Channels: channels, Group: group}
			seen := map[string]bool{}
			for _, ch := range channels {
				if !seen[ch.Group] {
					seen[ch.Group] = true
					st.Groups = append(st.Groups, ch.Group)
				}
			}
			if group != "" && !seen[group] {
				st.Group = ""
			}
			if len(channels) == 0 && len(errs) > 0 {
				msgs := make([]string, 0, len(errs))
				for _, e := range errs {
					msgs = append(msgs, friendlyError(e))
				}
				st.Error = strings.Join(msgs, "；")
			}
			a.liveState.Set(st)
		})
	}()
}

func (a *App) setLiveGroup(group string) {
	cur := a.liveState.Peek()
	if cur == nil {
		return
	}
	next := *cur
	next.Group = group
	a.liveLimit.Set(livePageSize)
	a.liveState.Set(&next)
}

func (a *App) playLive(ch moviego.LiveChannel) {
	if strings.TrimSpace(ch.URL) == "" {
		return
	}
	a.saveProgress()
	a.playGen.Add(1)
	a.player.Set(nil)
	a.pStatus.Set(playerStatus{})
	a.playerDur.Set(0)
	group := strings.TrimSpace(ch.Group)
	if group == "" {
		group = T("直播")
	}
	sess := &playSession{
		IsLive:     true,
		Site:       moviego.Site{Key: "live", Name: T("直播")},
		Vod:        moviego.VodItem{ID: "live:" + ch.Name, Name: ch.Name, Remarks: group, SiteKey: "live", SiteName: T("直播")},
		Sources:    []moviego.PlaySource{{Flag: "live", FlagName: group, Episodes: []moviego.Episode{{Name: ch.Name, URL: ch.URL}}}},
		LiveURL:    ch.URL,
		LiveHeader: ch.Header,
	}
	a.playerInfo.Set(sess)
	if !a.playerOpen.Peek() {
		a.capturePlayerOrigin()
		a.playerOpen.Set(true)
	}
	a.startPlayLoad(sess)
}

func (a *App) isLivePlayback() bool {
	sess := a.playerInfo.Peek()
	return sess != nil && sess.IsLive
}

func mergeHeaderMaps(layers ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, layer := range layers {
		for k, v := range layer {
			if strings.TrimSpace(v) == "" {
				continue
			}
			for existing := range out {
				if strings.EqualFold(existing, k) && existing != k {
					delete(out, existing)
				}
			}
			out[k] = strings.TrimSpace(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
