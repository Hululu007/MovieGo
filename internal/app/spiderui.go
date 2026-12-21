package app

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/moviego"
)

// startSpiderUIPoll starts the long-poll against the bridge's /ui/events.
func (a *App) startSpiderUIPoll() {
	a.spiderUIOnce.Do(func() {
		go a.pollSpiderUI()
	})
}

func (a *App) pollSpiderUI() {
	ctx := a.uiCtx
	if ctx == nil {
		return
	}
	wait := func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
	lastBase := ""
	cursor := int64(-1)
	for {
		if ctx.Err() != nil {
			return
		}
		base := a.bridge.BaseURL()
		if base == "" {
			if lastBase != "" {
				lastBase, cursor = "", -1
				a.postUI(func() { a.clearSpiderDialogs() })
			}
			if !wait(500 * time.Millisecond) {
				return
			}
			continue
		}
		if base != lastBase {
			lastBase, cursor = base, -1
			a.postUI(func() { a.clearSpiderDialogs() })
		}
		res, err := a.bridge.PollUIEvents(ctx, cursor, 25*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if !wait(800 * time.Millisecond) {
				return
			}
			continue
		}
		if res == nil {
			continue
		}
		cursor = res.Cursor
		ev := res
		a.postUI(func() { a.handleSpiderUIEvents(ev) })
	}
}

func (a *App) postUI(fn func()) {
	if a.ctx != nil {
		a.ctx.Post(fn)
	}
}

func (a *App) handleSpiderUIEvents(res *moviego.UIPollResult) {
	for _, ev := range res.Events {
		switch ev.Type {
		case "show", "update":
			if ev.Dialog == nil {
				continue
			}
			d := *ev.Dialog
			if _, exists := a.spiderDialogs[d.ID]; !exists {
				a.spiderOrder = append(a.spiderOrder, d.ID)
			}
			a.spiderDialogs[d.ID] = &d
			a.syncSpiderDialog()
		case "dismiss":
			a.removeSpiderDialog(ev.ID)
		case "reset":
			a.spiderDialogs = map[int]*moviego.UIDialog{}
			a.spiderOrder = a.spiderOrder[:0]
			a.spiderInputs = map[int]map[int]*ui.Signal[string]{}
			for i := range ev.Dialogs {
				d := ev.Dialogs[i]
				a.spiderDialogs[d.ID] = &d
				a.spiderOrder = append(a.spiderOrder, d.ID)
			}
			a.syncSpiderDialog()
		case "toast":
			if text := strings.TrimSpace(ev.Text); text != "" {
				a.toast(text)
			}
		case "clipboard":
			a.writeClipboard(ev.Text)
		case "openUri":
			a.openExternalURI(ev.URI)
		}
	}
}

func (a *App) clearSpiderDialogs() {
	if len(a.spiderDialogs) == 0 && len(a.spiderInputs) == 0 {
		if a.spiderDialog.Peek() != nil {
			a.spiderDialog.Set(nil)
		}
		return
	}
	a.spiderDialogs = map[int]*moviego.UIDialog{}
	a.spiderOrder = a.spiderOrder[:0]
	a.spiderInputs = map[int]map[int]*ui.Signal[string]{}
	a.syncSpiderDialog()
}

func (a *App) syncSpiderDialog() {
	var desired *moviego.UIDialog
	for i := len(a.spiderOrder) - 1; i >= 0; i-- {
		if d, ok := a.spiderDialogs[a.spiderOrder[i]]; ok {
			desired = d
			break
		}
	}
	if desired == nil {
		if a.spiderDialog.Peek() != nil {
			a.spiderDialog.Set(nil)
		}
		return
	}
	if a.spiderDialog.Peek() != desired {
		a.spiderDialog.Set(desired)
	}
}

func (a *App) removeSpiderDialog(id int) {
	delete(a.spiderDialogs, id)
	delete(a.spiderInputs, id)
	for i, oid := range a.spiderOrder {
		if oid == id {
			a.spiderOrder = append(a.spiderOrder[:i], a.spiderOrder[i+1:]...)
			break
		}
	}
	a.syncSpiderDialog()
}

// onSpiderDialogUnmounted runs when a dialog view is removed. A view is also
// removed when an update snapshot or another dialog replaces it, so only a
// dialog whose signal is now empty was closed locally (Esc / outside click);
// replay cancel to the payload in that case.
func (a *App) onSpiderDialogUnmounted(id int) {
	if _, ok := a.spiderDialogs[id]; !ok {
		return
	}
	if a.spiderDialog.Peek() != nil {
		return // replaced by an updated snapshot or another dialog
	}
	delete(a.spiderDialogs, id)
	delete(a.spiderInputs, id)
	for i, oid := range a.spiderOrder {
		if oid == id {
			a.spiderOrder = append(a.spiderOrder[:i], a.spiderOrder[i+1:]...)
			break
		}
	}
	a.sendSpiderInput(id, moviego.UIInput{Type: "cancel"})
	if len(a.spiderDialogs) > 0 {
		a.postUI(a.syncSpiderDialog)
	}
}

func (a *App) ensureSpiderInputs(dialogID int, n *moviego.UINode) {
	if n == nil {
		return
	}
	if n.Kind == "input" {
		a.spiderInputSignal(dialogID, *n)
	}
	for i := range n.Children {
		a.ensureSpiderInputs(dialogID, &n.Children[i])
	}
}

func (a *App) spiderInputSignal(dialogID int, n moviego.UINode) *ui.Signal[string] {
	m := a.spiderInputs[dialogID]
	if m == nil {
		m = map[int]*ui.Signal[string]{}
		a.spiderInputs[dialogID] = m
	}
	sig := m[n.ID]
	if sig == nil {
		sig = ui.NewSignal(n.Text)
		m[n.ID] = sig
	}
	return sig
}

func (a *App) sendSpiderInput(dialogID int, input moviego.UIInput) {
	input.Dialog = dialogID
	if input.Inputs == nil {
		if m := a.spiderInputs[dialogID]; len(m) > 0 {
			inputs := make(map[int]string, len(m))
			for nodeID, sig := range m {
				inputs[nodeID] = sig.Peek()
			}
			input.Inputs = inputs
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		accepted, err := a.bridge.SendUIInput(ctx, input)
		if err == nil && accepted {
			return
		}
		a.postUI(func() { a.removeSpiderDialog(dialogID) })
	}()
}

func (a *App) spiderDialogView() {
	ui.DialogFor(a.spiderDialog, func(d *moviego.UIDialog, panel ui.Element) {
		if d == nil {
			return
		}
		dialogID := d.ID
		ui.OnCleanup(func() { a.onSpiderDialogUnmounted(dialogID) })
		a.ensureSpiderInputs(dialogID, d.Content)
		_ = d

		title := strings.TrimSpace(d.Title)
		if title == "" {
			title = T("站源设置")
		}
		panel.Label(title).Style(s.Of(
			s.Width(560), s.MaxWidth(560), s.Padding(22), s.Gap(14),
			s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colLine), s.Radius(20),
			s.Shadow(s.BoxShadow{Y: 20, Blur: 56, Color: colShadow}),
		))

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText), s.Grow(1), s.MinWidth(0)))
			if d.Cancelable {
				iconButton(icClose, T("关闭"), func() {
					a.sendSpiderInput(dialogID, moviego.UIInput{Type: "cancel"})
				})
			}
		})

		if msg := strings.TrimSpace(d.Message); msg != "" {
			ui.Text(msg).Style(s.Of(s.FontSize(13.5), s.TextColor(colText), s.LineHeight(1.55)))
		}

		if d.Content != nil {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxHeight(520), s.Overflow(s.Scroll))).Children(func() {
				a.spiderNode(dialogID, *d.Content, false, true)
			})
		}

		if d.List != nil {
			a.spiderList(dialogID, d.List)
		}

		if len(d.Buttons) > 0 {
			a.spiderDialogButtons(dialogID, d.Buttons)
		}
	})
}

func (a *App) spiderDialogButtons(dialogID int, buttons []moviego.UIButton) {
	var neutral, neg, pos []moviego.UIButton
	for _, b := range buttons {
		switch b.Which {
		case -3:
			neutral = append(neutral, b)
		case -2:
			neg = append(neg, b)
		default:
			pos = append(pos, b)
		}
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true))).Children(func() {
		for _, b := range neutral {
			a.spiderDialogButton(dialogID, b)
		}
		ui.Box().Style(s.Grow(1))
		for _, b := range neg {
			a.spiderDialogButton(dialogID, b)
		}
		for _, b := range pos {
			a.spiderDialogButton(dialogID, b)
		}
	})
}

func (a *App) spiderDialogButton(dialogID int, b moviego.UIButton) {
	which := b.Which
	var el ui.Element
	if b.Which == -1 {
		el = ui.PrimaryButton(b.Text).Style(s.Of(
			s.Padding(10, 18), s.Radius(999), s.FontWeight(s.Semibold), s.Cursor(s.CursorPointer),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: colShadow}),
			ui.Animate(softMotion),
			s.Hover(s.Y(-1), s.Scale(1.02)),
		))
	} else {
		el = ui.Button(b.Text).Style(s.Of(
			s.Padding(10, 18), s.Radius(999), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
			s.Background(colCard), s.BorderWidth(1), s.BorderColor(colLine), s.TextColor(colText),
			ui.Animate(softMotion),
			s.Hover(s.Background(colRaise), s.BorderColor(colLineHi), s.Y(-1)),
		))
	}
	if !b.Enabled {
		el = el.Disabled(true)
	} else {
		el = el.OnClick(func() {
			w := which
			a.sendSpiderInput(dialogID, moviego.UIInput{Type: "button", Which: &w})
		})
	}
}

func (a *App) spiderList(dialogID int, list *moviego.UIList) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		for i, item := range list.Items {
			idx, text := i, item
			checked := list.IsChecked(i)
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Padding(9, 11), s.Radius(12),
				s.Cursor(s.CursorPointer),
				ui.Animate(softMotion),
				s.Hover(s.Background(colCard), s.X(2)),
			)).OnClick(func() {
				ii := idx
				a.sendSpiderInput(dialogID, moviego.UIInput{Type: "item", Index: &ii})
			}).Children(func() {
				switch list.Mode {
				case "single":
					ui.Box().Style(s.Of(
						s.Width(16), s.Height(16), s.Radius(8), s.NoShrink(true),
						s.BorderWidth(1.5), s.BorderColor(func() s.Color {
							if checked {
								return colInk
							}
							return colMuted
						}()), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						if checked {
							ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(colInk)))
						}
					})
				case "multi":
					ui.Box().Style(s.Of(
						s.Width(16), s.Height(16), s.Radius(4), s.NoShrink(true),
						s.BorderWidth(1.5), s.BorderColor(func() s.Color {
							if checked {
								return colInk
							}
							return colMuted
						}()), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						if checked {
							ui.Icon(icCheck).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(colInk)))
						}
					})
				}
				ui.Text(text).Style(s.Of(s.FontSize(13.5), s.TextColor(colText), s.Grow(1), s.MinWidth(0)))
			})
		}
	})
}

func (a *App) spiderNode(dialogID int, n moviego.UINode, inTap, fill bool) {
	canClick := n.Clickable && n.Enabled && n.Kind != "button" && n.Kind != "input" &&
		n.Kind != "switch" && n.Kind != "check" && n.Kind != "radio" && n.Kind != "select"
	click := func() {
		id := n.ID
		a.sendSpiderInput(dialogID, moviego.UIInput{Type: "click", View: &id})
	}
	switch n.Kind {
	case "text":
		attrs := []s.Attr{s.FontSize(13.5), s.LineHeight(1.55), s.TextColor(colText)}
		if n.Bold {
			attrs = append(attrs, s.FontWeight(s.Bold))
		}
		if canClick {
			attrs = append(attrs, s.TextColor(colInk), s.Cursor(s.CursorPointer))
		}
		el := ui.Text(n.Text).Style(attrs...)
		if canClick {
			el = el.OnClick(click)
		}
	case "button":
		el := ui.Button(n.Text).Style(s.Of(
			s.Padding(7, 14), s.Radius(9), s.FontSize(13), s.Background(colCard), s.TextColor(colText),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(colRaise)),
		))
		if !n.Enabled {
			el = el.Disabled(true)
		} else {
			el = el.OnClick(click)
		}
	case "input":
		sig := a.spiderInputSignal(dialogID, n)
		id := n.ID
		submit := func() {
			a.sendSpiderInput(dialogID, moviego.UIInput{Type: "submit", View: &id})
		}
		if n.Multiline {
			var el ui.Element = ui.TextArea(sig).Placeholder(n.Hint).
				Lines(2, 6).OnSubmit(submit).
				Style(s.Of(
					s.Width(s.Fill), s.MinHeight(60), s.Padding(8, 10), s.Radius(9),
					s.Background(colBg), s.BorderWidth(1), s.BorderColor(colLine),
					s.FontSize(13), s.TextColor(colText),
				)).Label(fmt.Sprintf(T("输入框 %d"), n.ID))
			if !n.Enabled {
				el = el.Disabled(true)
			}
			_ = el
		} else {
			var el ui.Element = ui.TextInput(sig).Placeholder(n.Hint).
				Password(n.Password).OnSubmit(submit).
				Style(s.Of(
					s.Width(s.Fill), s.Height(36), s.Padding(4, 10), s.Radius(9),
					s.Background(colBg), s.BorderWidth(1), s.BorderColor(colLine),
					s.FontSize(13), s.TextColor(colText),
				)).Label(fmt.Sprintf(T("输入框 %d"), n.ID))
			if !n.Enabled {
				el = el.Disabled(true)
			}
			_ = el
		}
	case "switch", "check":
		sig := ui.NewSignal(n.Checked)
		nodeID := n.ID
		ui.Watch(sig.Get, func(v, old bool) {
			if v == old {
				return
			}
			vv := v
			a.sendSpiderInput(dialogID, moviego.UIInput{Type: "check", View: &nodeID, Checked: &vv})
		})
		var el ui.Element
		if n.Kind == "switch" {
			el = ui.Switch(sig, n.Text)
		} else {
			el = ui.Checkbox(sig, n.Text)
		}
		if !n.Enabled {
			el = el.Disabled(true)
		}
		_ = el
	case "radio":
		row := ui.Row().Style(s.Of(
			s.Gap(9), s.Align(s.Center), s.Padding(4, 0), s.Cursor(s.CursorPointer),
		))
		if n.Enabled {
			id := n.ID
			row = row.OnClick(func() {
				v := true
				a.sendSpiderInput(dialogID, moviego.UIInput{Type: "check", View: &id, Checked: &v})
			})
		}
		row.Children(func() {
			ui.Box().Style(s.Of(
				s.Width(16), s.Height(16), s.Radius(8), s.NoShrink(true),
				s.BorderWidth(1.5), s.BorderColor(func() s.Color {
					if n.Checked {
						return colInk
					}
					return colMuted
				}()), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				if n.Checked {
					ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(colInk)))
				}
			})
			ui.Text(n.Text).Style(s.Of(s.FontSize(13.5), s.TextColor(colText), s.Grow(1), s.MinWidth(0)))
		})
	case "select":
		if len(n.Options) == 0 {
			return
		}
		selected := n.Selected
		if selected < 0 || selected >= len(n.Options) {
			selected = 0
		}
		sig := ui.NewSignal(n.Options[selected])
		nodeID := n.ID
		ui.Watch(sig.Get, func(v, old string) {
			if v == old {
				return
			}
			index := -1
			for i, opt := range n.Options {
				if opt == v {
					index = i
					break
				}
			}
			if index >= 0 {
				ii := index
				a.sendSpiderInput(dialogID, moviego.UIInput{Type: "select", View: &nodeID, Index: &ii})
			}
		})
		el := ui.Select(sig, n.Options).Label(fmt.Sprintf(T("选项 %d"), n.ID)).Style(s.Of(s.Width(s.Fill)))
		if !n.Enabled {
			el = el.Disabled(true)
		}
		_ = el
	case "progress":
		val := -1.0
		if !n.Indeterminate && n.Max > 0 {
			val = math.Max(0, math.Min(1, float64(n.Value)/float64(n.Max)))
		}
		ui.ProgressBar(val).Style(s.Of(s.Width(s.Fill), s.Height(6), s.Radius(3)))
	case "image":
		if len(n.PNG) == 0 || n.Width <= 0 || n.Height <= 0 {
			return
		}
		bmp, err := ui.DecodeBitmap(n.PNG)
		if err != nil || bmp == nil {
			return
		}
		w := float32(n.Width)
		if w < 180 {
			w = 180
		}
		if w > 300 {
			w = 300
		}
		h := w * float32(n.Height) / float32(n.Width)
		box := ui.Box().Style(s.Of(
			s.Padding(8), s.Background(s.Hex("#FFFFFF")), s.Radius(9),
			s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill),
		))
		if canClick {
			box = box.Style(s.Of(s.Cursor(s.CursorPointer))).OnClick(click)
		}
		box.Children(func() {
			ui.Image(bmp.Pixelated()).Fit(ui.Contain).Style(s.Of(s.Width(w), s.Height(h)))
		})
	case "grid":
		cols := n.Columns
		if cols < 1 {
			cols = 1
		}
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(10),
		)).Children(func() {
			for _, child := range n.Children {
				cc := child
				a.spiderNode(dialogID, cc, inTap || canClick, true)
			}
		})
	default: // group
		childTap := inTap || canClick
		if n.Axis == "h" {
			attrs := []s.Attr{s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true)}
			if canClick {
				attrs = append(attrs, s.Padding(8, 10), s.Radius(9), s.BorderWidth(1), s.BorderColor(colLine),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(colCard)))
			}
			row := ui.Row().Style(attrs...)
			if canClick {
				row = row.OnClick(click)
			}
			row.Children(func() {
				for _, child := range n.Children {
					cc := child
					a.spiderNode(dialogID, cc, childTap, false)
				}
			})
			return
		}
		attrs := []s.Attr{s.Width(s.Fill), s.Gap(10)}
		if canClick && fill {
			attrs = append(attrs, s.Padding(8, 10), s.Radius(9), s.BorderWidth(1), s.BorderColor(colLine),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(colCard)))
		}
		col := ui.Column().Style(attrs...)
		if canClick {
			col = col.OnClick(click)
		}
		col.Children(func() {
			for _, child := range n.Children {
				cc := child
				a.spiderNode(dialogID, cc, childTap, fill)
			}
		})
	}
}

func (a *App) writeClipboard(text string) {
	if text == "" {
		return
	}
	ok := false
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command(path)
		} else if path, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command(path, "-selection", "clipboard")
		}
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("cmd", "/c", "clip")
	}
	if cmd != nil {
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			ok = true
		}
	}
	if ok {
		a.toast(T("站源已复制内容到剪贴板"))
	} else {
		a.toast(T("站源请求复制：") + text)
	}
}

func (a *App) openExternalURI(uri string) {
	uri = strings.TrimSpace(uri)
	if !strings.HasPrefix(uri, "http://") && !strings.HasPrefix(uri, "https://") {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", uri)
	case "darwin":
		cmd = exec.Command("open", uri)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", uri)
	}
	if cmd != nil {
		_ = cmd.Start()
	}
}
