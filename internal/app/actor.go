package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"moviego/internal/doubanmeta"
	"moviego/internal/store"
	"moviego/internal/tmdb"
)

// castMember is one person of the cast rail, carrying the ids of the
// metadata source it came from so a click can load that person's profile.
type castMember struct {
	DoubanID string
	TMDBID   int
	Name     string
	Role     string
	Portrait string
}

// actorProfile is the person picked from the cast rail.
type actorProfile struct {
	Name     string
	Role     string
	Portrait string
	DoubanID string
	TMDBID   int
}

// actorFact is one labelled fact of an actor profile.
type actorFact struct {
	Label string
	Value string
}

// actorWork is one acting credit of an actor profile.
type actorWork struct {
	Key    string
	Title  string
	Year   string
	Poster string
	Rating string
}

// actorInfo is the loaded profile of the picked actor.
type actorInfo struct {
	LatinName string
	Portrait  string
	Summary   string
	Bio       string
	Facts     []actorFact
	Works     []actorWork
}

// openActor shows the profile dialog for one cast member and loads the
// details from TMDB or Douban in the background.
func (a *App) openActor(m castMember) {
	name := strings.TrimSpace(m.Name)
	if name == "" {
		return
	}
	gen := a.actorGen.Add(1)
	a.actorSel.Set(&actorProfile{
		Name:     name,
		Role:     strings.TrimSpace(m.Role),
		Portrait: strings.TrimSpace(m.Portrait),
		DoubanID: strings.TrimSpace(m.DoubanID),
		TMDBID:   m.TMDBID,
	})
	a.actorData.Set(nil)
	a.actorErr.Set("")
	a.actorBusy.Set(false)
	a.showActor.Set(true)
	source := ""
	if m.TMDBID > 0 && a.tmdb != nil && a.tmdb.Enabled() {
		source = "tmdb"
	} else if strings.TrimSpace(m.DoubanID) != "" && a.meta != nil {
		source = "douban"
	}
	if source == "" || a.ctx == nil {
		return
	}
	a.actorBusy.Set(true)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var info *actorInfo
		var err error
		switch source {
		case "tmdb":
			var pd *tmdb.PersonDetail
			pd, err = a.tmdb.Person(ctx, m.TMDBID)
			if err == nil && pd != nil {
				info = actorInfoFromTMDB(pd)
			}
		case "douban":
			var cd *doubanmeta.Celebrity
			cd, err = a.meta.Celebrity(ctx, m.DoubanID)
			if err == nil && cd != nil {
				info = actorInfoFromDouban(cd)
			}
		}
		c.Post(func() {
			if a.actorGen.Load() != gen {
				return
			}
			a.actorBusy.Set(false)
			if err != nil {
				a.actorErr.Set(T("演员资料暂时不可用"))
				return
			}
			if info != nil {
				a.actorData.Set(info)
			}
		})
	}()
}

// castRole returns the role to show for an actor. TMDB often stores the
// character names of Chinese titles in pinyin or English; when Douban lists
// the same actor's Chinese role, use that, and otherwise drop the foreign
// text in the Chinese interface instead of showing it as the role.
func castRole(name, role string, meta *doubanmeta.Detail) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return ""
	}
	if uiLang == store.LanguageEnglish || hasNonASCIILetter(role) {
		return role
	}
	if zh := doubanRoleFor(name, meta); zh != "" && hasNonASCIILetter(zh) {
		return zh
	}
	return ""
}

// doubanRoleFor looks up the role Douban lists for the actor with this name.
func doubanRoleFor(name string, meta *doubanmeta.Detail) string {
	if meta == nil {
		return ""
	}
	key := normalizeCastName(name)
	if key == "" {
		return ""
	}
	for _, p := range meta.Cast {
		if normalizeCastName(p.Name) == key {
			if role := strings.TrimSpace(p.Role); role != "" {
				return role
			}
		}
	}
	return ""
}

func normalizeCastName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hasNonASCIILetter reports whether s has a letter outside plain ASCII,
// such as a Han, Kana or Hangul character.
func hasNonASCIILetter(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII && unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func actorInfoFromTMDB(p *tmdb.PersonDetail) *actorInfo {
	info := &actorInfo{
		Portrait: p.Profile,
		Bio:      p.Biography,
	}
	if g := genderLabel(p.Gender); g != "" {
		info.Facts = append(info.Facts, actorFact{Label: "性别", Value: g})
	}
	if p.Birthday != "" {
		info.Facts = append(info.Facts, actorFact{Label: "出生日期", Value: p.Birthday})
	}
	if p.Deathday != "" {
		info.Facts = append(info.Facts, actorFact{Label: "逝世日期", Value: p.Deathday})
	}
	if p.PlaceOfBirth != "" {
		info.Facts = append(info.Facts, actorFact{Label: "出生地", Value: p.PlaceOfBirth})
	}
	if d := departmentLabel(p.Department); d != "" {
		info.Facts = append(info.Facts, actorFact{Label: "职业", Value: d})
	}
	if len(p.AlsoKnownAs) > 0 {
		names := p.AlsoKnownAs
		if len(names) > 6 {
			names = names[:6]
		}
		info.Facts = append(info.Facts, actorFact{Label: "别名", Value: strings.Join(names, " / ")})
	}
	for _, w := range p.Works {
		info.Works = append(info.Works, actorWork{
			Key:    fmt.Sprintf("tmdb:%s:%d", w.Kind, w.ID),
			Title:  w.Title,
			Year:   w.Year,
			Poster: w.Poster,
			Rating: ratingText(w.Rating),
		})
	}
	return info
}

func actorInfoFromDouban(c *doubanmeta.Celebrity) *actorInfo {
	info := &actorInfo{
		LatinName: c.LatinName,
		Portrait:  c.Portrait,
		Summary:   c.Summary,
	}
	for _, f := range c.Facts {
		if strings.TrimSpace(f.Label) == "" || strings.TrimSpace(f.Value) == "" {
			continue
		}
		info.Facts = append(info.Facts, actorFact{Label: f.Label, Value: f.Value})
	}
	for i, w := range c.Works {
		key := strings.TrimSpace(w.ID)
		if key == "" {
			key = fmt.Sprintf("%d", i)
		}
		info.Works = append(info.Works, actorWork{
			Key:    "douban:" + key,
			Title:  w.Title,
			Year:   w.Year,
			Poster: w.Poster,
			Rating: ratingText(w.Rating),
		})
	}
	return info
}

func ratingText(v float64) string {
	if v <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f", v)
}

func genderLabel(g int) string {
	switch g {
	case 1:
		return "女"
	case 2:
		return "男"
	}
	return ""
}

func departmentLabel(dept string) string {
	switch strings.ToLower(strings.TrimSpace(dept)) {
	case "acting":
		return "演员"
	case "directing":
		return "导演"
	case "writing":
		return "编剧"
	case "production":
		return "制片"
	case "sound":
		return "音效"
	case "camera":
		return "摄影"
	case "art":
		return "美术"
	case "editing":
		return "剪辑"
	case "lighting":
		return "灯光"
	case "costume & make-up":
		return "服装化妆"
	case "visual effects":
		return "视觉效果"
	case "crew":
		return "剧组"
	case "creator":
		return "创作者"
	}
	return strings.TrimSpace(dept)
}

// actorDialog shows the profile of the actor picked from the cast rail:
// portrait, role, facts, biography and known works.
func (a *App) actorDialog() {
	ui.Dialog(a.showActor, func(panel ui.Element) {
		panel.Label(T("演员资料")).Style(s.Of(
			s.Width(720), s.MaxWidth(760), s.Height(600), s.MaxHeight(660),
			s.Padding(0), s.Gap(0), s.Background(colBg),
			s.BorderWidth(1), s.BorderColor(colLine), s.Radius(20), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: colShadow}),
		))
		sel := a.actorSel.Peek()
		if sel == nil {
			return
		}
		ui.Row().Style(s.Of(s.Padding(18, 22, 12, 26), s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Column().Style(s.Of(s.Gap(3), s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.Text(T("演员资料")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colMuted), s.NoWrap(true)))
				ui.Text(sel.Name).Style(s.Of(
					s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(colText), s.LineHeight(1.2), s.MaxLines(1),
				))
			})
			iconButton(icClose, T("关闭"), func() { a.showActor.Set(false) })
		})
		ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 24, 22, 24))).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Of(s.Gap(18), s.MinWidth(0))).Children(func() {
				ui.Row().Style(s.Of(s.Gap(20), s.Align(s.Start), s.MinWidth(0))).Children(func() {
					ui.Dynamic(func() {
						pic := sel.Portrait
						if info := a.actorData.Get(); info != nil && info.Portrait != "" {
							pic = info.Portrait
						}
						actorPortrait(pic, sel.Name)
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(10))).Children(func() {
						if sel.Role != "" {
							badge(fmt.Sprintf(T("饰 %s"), sel.Role), colWash, colInk)
						}
						ui.Dynamic(func() {
							info := a.actorData.Get()
							if info == nil {
								return
							}
							if info.LatinName != "" {
								ui.Text(info.LatinName).Style(s.Of(
									s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(colMuted),
								))
							}
							if info.Summary != "" {
								ui.Text(info.Summary).Style(s.Of(
									s.FontSize(12.5), s.TextColor(colFaint), s.LineHeight(1.55),
								))
							}
							if len(info.Facts) > 0 {
								ui.Column().Style(s.Of(s.Gap(6), s.MinWidth(0))).Children(func() {
									for _, f := range info.Facts {
										actorFactRow(f)
									}
								})
							}
						})
						ui.Show(a.actorBusy, func() {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
								ui.Spinner().Style(s.Of(s.Width(15), s.Height(15), s.TextColor(colInk)))
								ui.Text(T("正在加载演员资料…")).Style(s.Of(s.FontSize(12.5), s.TextColor(colMuted)))
							})
						})
						ui.Show(func() bool { return a.actorErr.Get() != "" }, func() {
							ui.Text(func() string { return a.actorErr.Get() }).Style(s.Of(
								s.FontSize(12.5), s.TextColor(colRed), s.LineHeight(1.5),
							))
						})
					})
				})
				ui.Dynamic(func() {
					info := a.actorData.Get()
					if info == nil {
						return
					}
					if info.Bio != "" {
						ui.Column().Style(s.Of(s.Gap(8), s.MinWidth(0))).Children(func() {
							ui.Text(T("个人简介")).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colText)))
							ui.Text(info.Bio).Style(s.Of(s.FontSize(13.5), s.TextColor(colMuted), s.LineHeight(1.65)))
						})
					}
					if len(info.Works) > 0 {
						ui.Column().Style(s.Of(s.Gap(10), s.MinWidth(0))).Children(func() {
							ui.Text(T("代表作品")).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colText)))
							ui.Row().Style(s.Of(s.Wrap(true), s.Gap(12), s.MinWidth(0))).Children(func() {
								for _, w := range info.Works {
									a.actorWorkCard(w)
								}
							})
						})
					}
				})
				ui.Show(func() bool {
					return !a.actorBusy.Get() && a.actorErr.Get() == "" && a.actorData.Get() == nil
				}, func() {
					ui.Text(T("暂无更多资料")).Style(s.Of(s.FontSize(13), s.TextColor(colFaint)))
				})
			})
		})
	})
}

func actorPortrait(pic, name string) {
	ui.Box().Style(s.Of(
		s.Width(150), s.Height(200), s.Radius(16), s.Overflow(s.Clip), s.NoShrink(true),
		s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: colShadow}),
		s.Align(s.Center), s.Justify(s.Center), s.Position(s.Relative),
	)).Children(func() {
		if posterAvailable(pic) {
			posterImage(pic, netimage.Options{MaxSide: 420, Placeholder: colCard, Fit: ui.Cover}).Style(fillBoth)
			return
		}
		initial := []rune(strings.TrimSpace(name))
		mark := "?"
		if len(initial) > 0 {
			mark = string(initial[0])
		}
		ui.Text(mark).Style(s.Of(s.FontSize(44), s.FontWeight(s.Bold), s.TextColor(colMuted)))
	})
}

func actorFactRow(f actorFact) {
	ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Start), s.MinWidth(0))).Children(func() {
		ui.Text(T(f.Label)).Style(s.Of(
			s.FontSize(12.5), s.TextColor(colFaint), s.Width(88), s.NoShrink(true),
		))
		ui.Text(T(f.Value)).Style(s.Of(
			s.FontSize(13), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.LineHeight(1.5),
		))
	})
}

// playActorWork closes the actor dialog and searches the title so the user
// can pick a source and watch it.
func (a *App) playActorWork(w actorWork) {
	title := strings.TrimSpace(w.Title)
	if title == "" {
		return
	}
	a.showActor.Set(false)
	a.actorGen.Add(1)
	a.actorBusy.Set(false)
	a.searchByTitle(title)
}

func (a *App) actorWorkCard(w actorWork) {
	ui.Column().Style(s.Of(
		s.Width(96), s.Gap(6), s.NoShrink(true), s.Cursor(s.CursorPointer),
		ui.Animate(softMotion), s.Hover(s.Y(-2), s.Scale(1.03)),
	)).OnClick(func() { a.playActorWork(w) }).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(96), s.Height(144), s.Radius(10), s.Overflow(s.Clip),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}),
			s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
			ui.Animate(softMotion),
			s.Hover(s.BorderColor(colLineHi), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Color: colShadow})),
		)).Children(func() {
			if posterAvailable(w.Poster) {
				posterImage(w.Poster, netimage.Options{MaxSide: 300, Placeholder: colPanel, Fit: ui.Cover}).Style(fillBoth)
			} else {
				ui.Icon(icFilm).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(colFaint)))
			}
		})
		ui.Text(w.Title).Style(s.Of(
			s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.MaxLines(2), s.LineHeight(1.35),
		))
		if meta := joinMeta(w.Year, w.Rating); meta != "" {
			ui.Text(meta).Style(s.Of(s.FontSize(11.5), s.TextColor(colFaint), s.MaxLines(1)))
		}
	})
}
