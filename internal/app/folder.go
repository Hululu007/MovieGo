package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

// folderState is the view model of a browsable spider folder
// (vod_tag=folder rows such as multi-cloud aggregate sites).
type folderState struct {
	SiteKey     string
	SiteName    string
	Path        []moviego.VodItem
	Items       []moviego.VodItem
	Loading     bool
	LoadingMore bool
	Error       string
	Page        int
	PageCount   int
	Total       int
}

func (a *App) openFolder(site moviego.Site, folder moviego.VodItem) {
	cur := a.route.Peek()
	if cur != routeFolder {
		a.prevRoute.Set(cur)
	}
	folder.SiteKey = site.Key
	folder.SiteName = site.Name
	a.folderSiteKey = site.Key
	a.folderStack = []moviego.VodItem{folder}
	a.folder.Set(&folderState{
		SiteKey:  site.Key,
		SiteName: site.Name,
		Path:     []moviego.VodItem{folder},
		Loading:  true,
	})
	a.route.Set(routeFolder)
	a.loadFolderPage(folder.ID, 1, true)
}

func (a *App) enterFolder(folder moviego.VodItem) {
	st := a.folder.Peek()
	if st == nil {
		return
	}
	a.folderStack = append(a.folderStack, folder)
	ns := *st
	ns.Path = append([]moviego.VodItem(nil), a.folderStack...)
	ns.Items = nil
	ns.Loading = true
	ns.LoadingMore = false
	ns.Error = ""
	ns.Page = 1
	ns.PageCount = 1
	ns.Total = 0
	a.folder.Set(&ns)
	a.loadFolderPage(folder.ID, 1, true)
}

func (a *App) folderBack() {
	if len(a.folderStack) <= 1 {
		a.folderGen.Add(1)
		a.folderStack = nil
		a.folderSiteKey = ""
		a.folder.Set(nil)
		prev := a.prevRoute.Peek()
		if prev == "" || prev == routeFolder {
			prev = routeHome
		}
		a.route.Set(prev)
		return
	}
	a.folderStack = a.folderStack[:len(a.folderStack)-1]
	top := a.folderStack[len(a.folderStack)-1]
	st := a.folder.Peek()
	if st == nil {
		return
	}
	ns := *st
	ns.Path = append([]moviego.VodItem(nil), a.folderStack...)
	ns.Items = nil
	ns.Loading = true
	ns.LoadingMore = false
	ns.Error = ""
	ns.Page = 1
	ns.PageCount = 1
	ns.Total = 0
	a.folder.Set(&ns)
	a.loadFolderPage(top.ID, 1, true)
}

func (a *App) folderRefresh() {
	st := a.folder.Peek()
	if st == nil || len(st.Path) == 0 {
		return
	}
	a.loadFolderPage(st.Path[len(st.Path)-1].ID, 1, true)
}

func (a *App) folderMore() {
	st := a.folder.Peek()
	if st == nil || st.Loading || st.LoadingMore || len(st.Path) == 0 {
		return
	}
	if st.Page >= st.PageCount {
		return
	}
	a.loadFolderPage(st.Path[len(st.Path)-1].ID, st.Page+1, false)
}

func (a *App) loadFolderPage(tid string, pageNo int, replace bool) {
	st := a.folder.Peek()
	if st == nil {
		return
	}
	site, ok := a.svc.SiteByKey(st.SiteKey)
	if !ok {
		ns := *st
		ns.Loading = false
		ns.LoadingMore = false
		ns.Error = T("找不到该站点，可能配置已切换")
		a.folder.Set(&ns)
		return
	}
	gen := a.folderGen.Add(1)
	ns := *st
	if replace {
		ns.Loading = true
		ns.LoadingMore = false
		ns.Error = ""
		ns.Items = nil
		ns.Page = 1
		ns.PageCount = 1
		ns.Total = 0
	} else {
		ns.LoadingMore = true
		ns.Error = ""
	}
	a.folder.Set(&ns)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		pr, err := a.svc.Category(ctx, site, tid, pageNo)
		c.Post(func() {
			if a.folderGen.Load() != gen {
				return
			}
			cur := a.folder.Peek()
			if cur == nil {
				return
			}
			out := *cur
			out.Loading = false
			out.LoadingMore = false
			if err != nil {
				out.Error = friendlyError(err)
				a.folder.Set(&out)
				return
			}
			out.Error = ""
			out.Page = maxInt(pr.Page, pageNo)
			out.PageCount = maxInt(pr.PageCount, 1)
			if replace {
				out.Items = append([]moviego.VodItem(nil), pr.List...)
			} else {
				out.Items = append(append([]moviego.VodItem(nil), out.Items...), pr.List...)
			}
			out.Total = pr.Total
			if out.Total < len(out.Items) {
				out.Total = len(out.Items)
			}
			a.folder.Set(&out)
		})
	}()
}

func (a *App) folderItemClick(item moviego.VodItem) {
	st := a.folder.Peek()
	if st == nil {
		return
	}
	site, ok := a.svc.SiteByKey(st.SiteKey)
	if !ok {
		a.toast(T("找不到该站点，可能配置已切换"))
		return
	}
	if item.SiteKey == "" {
		item.SiteKey = site.Key
	}
	if item.SiteName == "" {
		item.SiteName = site.Name
	}
	a.openVod(item, false)
}

func (a *App) folderPage() {
	ui.Column().Style(s.Of(fillBoth, s.MinWidth(0), s.PaddingTop(navHeight))).Draw(a.drawSearchAurora).Children(func() {
		ui.Row().Style(s.Of(s.Padding(20, 36, 14, 36), s.Gap(12), s.Align(s.End))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				ui.Text(func() string {
					st := a.folder.Get()
					if st == nil {
						return ""
					}
					n := len(st.Items)
					if st.Total > n {
						return fmt.Sprintf(T("%s · 已显示 %d / 共 %d 项"), st.SiteName, n, st.Total)
					}
					if n == 0 {
						return st.SiteName
					}
					return fmt.Sprintf(T("%s · 共 %d 项"), st.SiteName, n)
				}).Style(s.Of(
					s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colMuted), s.MaxLines(1),
				)).ContentTransition(textMotion)
				ui.Text(func() string {
					st := a.folder.Get()
					if st == nil || len(st.Path) == 0 {
						return T("目录")
					}
					names := make([]string, 0, len(st.Path))
					for _, it := range st.Path {
						if name := strings.TrimSpace(it.Name); name != "" {
							names = append(names, name)
						}
					}
					if len(names) == 0 {
						return T("目录")
					}
					return strings.Join(names, " / ")
				}).Style(s.Of(
					s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(1), s.LineHeight(1.2),
				)).ContentTransition(textMotion)
			})
			iconButton(icRefresh, T("刷新"), a.folderRefresh)
		})

		ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Children(func() {
			ui.DynamicOn(a.folder.Get, func(st *folderState) {
				if st == nil {
					return
				}
				if st.Loading {
					loadingBlock(T("正在加载目录…"))
					return
				}
				if st.Error != "" && len(st.Items) == 0 {
					errorBlock(st.Error, T("重试"), a.folderRefresh)
					return
				}
				ui.ScrollView().Style(s.Of(s.Grow(1), s.Padding(4, 36, 28, 36), s.MinWidth(0))).Scrollbars(false).Children(func() {
					ui.Column().Style(s.Of(s.Gap(18), s.MinWidth(0))).Children(func() {
						if len(st.Items) == 0 {
							emptyBlock(icFolder, T("此目录暂无内容"), T("可返回上一级或刷新重试"), T("刷新"), a.folderRefresh)
						} else {
							ui.Box().Style(s.Of(
								s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(168))), s.Gap(18),
							)).Children(func() {
								for _, item := range st.Items {
									it := item
									posterCard(it, false, func() { a.folderItemClick(it) })
								}
							})
						}
						if st.LoadingMore {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.PaddingY(8))).Children(func() {
								ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
								ui.Text(T("正在加载更多…")).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted)))
							})
						}
						if st.Error != "" && len(st.Items) > 0 {
							ui.Text(st.Error).Style(s.Of(s.FontSize(12.5), s.TextColor(colRed)))
						}
						if !st.LoadingMore && st.Page < st.PageCount {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center), s.PaddingY(8))).Children(func() {
								ghostAction(icDown, T("加载更多")).OnClick(a.folderMore)
							})
						}
					})
				})
			})
		})
	})
}

// runSiteAction triggers a spider action entry from a list item.
func (a *App) runSiteAction(site moviego.Site, action string) {
	action = strings.TrimSpace(action)
	if action == "" {
		return
	}
	if !site.UsesCompanion() {
		a.toast(T("该站点不支持此操作"))
		return
	}
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		raw, err := a.svc.PerformAction(ctx, site, action)
		c.Post(func() {
			if err != nil {
				a.toast(T("站源操作失败：") + friendlyError(err))
				return
			}
			msg, webURL := actionOutcome(raw)
			if webURL != "" {
				a.openExternalURI(webURL)
				a.toast(T("已打开站源配置页面"))
			} else if msg != "" {
				a.toast(msg)
			}
			a.refreshAfterAction()
		})
	}()
}

// actionOutcome extracts the toast message or web configuration URL returned
// by Spider.action.
func actionOutcome(raw string) (msg, webURL string) {
	text := strings.TrimSpace(raw)
	if text == "" || strings.HasPrefix(text, "<") {
		return "", ""
	}
	if strings.HasPrefix(text, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(text), &m); err == nil {
			if web, ok := m["web"].(map[string]any); ok {
				if u, ok := web["url"].(string); ok {
					u = strings.TrimSpace(u)
					if parsed, perr := url.Parse(u); perr == nil && parsed != nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") {
						webURL = u
					}
				}
			}
			for _, key := range []string{"msg", "toast", "message", "error", "errMsg"} {
				if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
					msg = strings.TrimSpace(s)
					break
				}
			}
			return msg, webURL
		}
	}
	r := []rune(text)
	if len(r) > 200 {
		r = r[:200]
	}
	return string(r), ""
}

func (a *App) refreshAfterAction() {
	switch a.route.Peek() {
	case routeFolder:
		a.folderRefresh()
	case routeHome:
		if tid := a.activeCat.Peek(); tid != "" {
			a.loadCategoryPage(tid, 1, true)
			return
		}
		if site, ok := a.svc.SiteByKey(a.siteKey.Peek()); ok {
			a.selectSite(site)
		}
	}
}
