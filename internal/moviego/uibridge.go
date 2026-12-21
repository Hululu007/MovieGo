package moviego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// UIDialog is one payload dialog snapshot from the bridge's /ui/events.
type UIDialog struct {
	ID         int
	Title      string
	Message    string
	Cancelable bool
	Content    *UINode
	Buttons    []UIButton
	List       *UIList
}

// UINode is one node of a payload dialog's content tree.
type UINode struct {
	ID            int
	Kind          string
	Enabled       bool
	Clickable     bool
	Text          string
	Hint          string
	Password      bool
	Multiline     bool
	Bold          bool
	Checked       bool
	Axis          string
	Scroll        bool
	Columns       int
	Children      []UINode
	PNG           []byte
	Width, Height int
	Options       []string
	Selected      int
	Indeterminate bool
	Max           int
	Value         int
}

// UIButton is one AlertDialog button; Which matches Android's
// BUTTON_POSITIVE(-1), BUTTON_NEGATIVE(-2), BUTTON_NEUTRAL(-3).
type UIButton struct {
	Which   int
	Text    string
	Enabled bool
}

// UIList is an AlertDialog items list.
type UIList struct {
	Mode         string
	Items        []string
	CheckedIndex int
	CheckedFlags []bool
}

// IsChecked reports whether list item index is checked.
func (l *UIList) IsChecked(index int) bool {
	if l == nil || index < 0 {
		return false
	}
	if l.Mode == "multi" {
		return index < len(l.CheckedFlags) && l.CheckedFlags[index]
	}
	return l.Mode == "single" && index == l.CheckedIndex
}

// UIEvent is one desktop-bound event from the bridge.
type UIEvent struct {
	Type    string // show, update, dismiss, reset, toast, openUri, clipboard
	Dialog  *UIDialog
	ID      int
	Text    string
	URI     string
	Mime    string
	Dialogs []UIDialog
}

// UIPollResult is one /ui/events long-poll response.
type UIPollResult struct {
	Cursor int64
	Reset  bool
	Events []UIEvent
}

// UIInput is one user action replayed to the payload via /ui/input.
type UIInput struct {
	Dialog  int
	Type    string
	Which   *int
	Index   *int
	View    *int
	Checked *bool
	Inputs  map[int]string
}

type rawUIPoll struct {
	Cursor int64        `json:"cursor"`
	Reset  bool         `json:"reset"`
	Events []rawUIEvent `json:"events"`
}

type rawUIEvent struct {
	Type   string       `json:"type"`
	Dialog *rawUIDialog `json:"dialog"`
	ID     int          `json:"id"`
	Text   string       `json:"text"`
	URI    string       `json:"uri"`
	Mime   string       `json:"mime"`
}

type rawUIDialog struct {
	ID         int           `json:"id"`
	Title      string        `json:"title"`
	Message    string        `json:"message"`
	Cancelable *bool         `json:"cancelable"`
	Content    *rawUINode    `json:"content"`
	Buttons    []rawUIButton `json:"buttons"`
	List       *rawUIList    `json:"list"`
}

type rawUIButton struct {
	Which   int    `json:"which"`
	Text    string `json:"text"`
	Enabled *bool  `json:"enabled"`
}

type rawUIList struct {
	Mode    string          `json:"mode"`
	Items   []string        `json:"items"`
	Checked json.RawMessage `json:"checked"`
}

type rawUINode struct {
	ID            int         `json:"id"`
	Kind          string      `json:"kind"`
	Enabled       *bool       `json:"enabled"`
	Clickable     bool        `json:"clickable"`
	Text          string      `json:"text"`
	Hint          string      `json:"hint"`
	Password      bool        `json:"password"`
	Multiline     bool        `json:"multiline"`
	Bold          bool        `json:"bold"`
	Checked       bool        `json:"checked"`
	Axis          string      `json:"axis"`
	Scroll        bool        `json:"scroll"`
	Columns       int         `json:"columns"`
	Children      []rawUINode `json:"children"`
	PNG           string      `json:"png"`
	Width         int         `json:"width"`
	Height        int         `json:"height"`
	Options       []string    `json:"options"`
	Selected      *int        `json:"selected"`
	Indeterminate *bool       `json:"indeterminate"`
	Max           *int        `json:"max"`
	Value         int         `json:"value"`
}

// PollUIEvents long-polls /ui/events for payload dialogs and toasts.
func (b *Bridge) PollUIEvents(ctx context.Context, after int64, wait time.Duration) (*UIPollResult, error) {
	base := b.BaseURL()
	if base == "" {
		return nil, errors.New("桥接服务未运行")
	}
	if wait <= 0 {
		wait = 25 * time.Second
	}
	q := url.Values{}
	q.Set("after", strconv.FormatInt(after, 10))
	q.Set("wait", strconv.FormatInt(wait.Milliseconds(), 10))
	reqCtx, cancel := context.WithTimeout(ctx, wait+10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/ui/events?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ui events: HTTP %d", resp.StatusCode)
	}
	var raw rawUIPoll
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	return convertUIPoll(&raw), nil
}

// SendUIInput replays one user action to the payload.
func (b *Bridge) SendUIInput(ctx context.Context, input UIInput) (bool, error) {
	base := b.BaseURL()
	if base == "" {
		return false, errors.New("桥接服务未运行")
	}
	payload, err := json.Marshal(input.body())
	if err != nil {
		return false, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/ui/input", bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return false, err
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("ui input: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Accepted bool `json:"accepted"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return false, err
	}
	return out.Accepted, nil
}

func (in UIInput) body() map[string]any {
	body := map[string]any{"dialog": in.Dialog, "type": in.Type}
	if in.Which != nil {
		body["which"] = *in.Which
	}
	if in.Index != nil {
		body["index"] = *in.Index
	}
	if in.View != nil {
		body["view"] = *in.View
	}
	if in.Checked != nil {
		body["checked"] = *in.Checked
	}
	if len(in.Inputs) > 0 {
		inputs := make(map[string]string, len(in.Inputs))
		for k, v := range in.Inputs {
			inputs[strconv.Itoa(k)] = v
		}
		body["inputs"] = inputs
	}
	return body
}

func convertUIPoll(raw *rawUIPoll) *UIPollResult {
	res := &UIPollResult{Cursor: raw.Cursor, Reset: raw.Reset}
	var resetDialogs []UIDialog
	var events []UIEvent
	for _, re := range raw.Events {
		switch re.Type {
		case "show", "update":
			d := convertUIDialog(re.Dialog)
			if d == nil {
				continue
			}
			if raw.Reset {
				resetDialogs = append(resetDialogs, *d)
			} else {
				events = append(events, UIEvent{Type: re.Type, Dialog: d})
			}
		case "dismiss":
			if !raw.Reset {
				events = append(events, UIEvent{Type: "dismiss", ID: re.ID})
			}
		case "toast":
			if text := strings.TrimSpace(re.Text); text != "" {
				events = append(events, UIEvent{Type: "toast", Text: text})
			}
		case "openUri":
			if uri := strings.TrimSpace(re.URI); uri != "" {
				events = append(events, UIEvent{Type: "openUri", URI: uri, Mime: re.Mime})
			}
		case "clipboard":
			events = append(events, UIEvent{Type: "clipboard", Text: re.Text})
		}
	}
	if raw.Reset {
		res.Events = append([]UIEvent{{Type: "reset", Dialogs: resetDialogs}}, events...)
	} else {
		res.Events = events
	}
	return res
}

func convertUIDialog(raw *rawUIDialog) *UIDialog {
	if raw == nil || raw.ID < 0 {
		return nil
	}
	d := &UIDialog{
		ID:         raw.ID,
		Title:      raw.Title,
		Message:    raw.Message,
		Cancelable: true,
		Content:    convertUINode(raw.Content),
	}
	if raw.Cancelable != nil {
		d.Cancelable = *raw.Cancelable
	}
	for _, b := range raw.Buttons {
		if strings.TrimSpace(b.Text) == "" {
			continue
		}
		enabled := true
		if b.Enabled != nil {
			enabled = *b.Enabled
		}
		d.Buttons = append(d.Buttons, UIButton{Which: b.Which, Text: b.Text, Enabled: enabled})
	}
	if raw.List != nil && len(raw.List.Items) > 0 {
		l := &UIList{Mode: raw.List.Mode, Items: raw.List.Items, CheckedIndex: -1}
		if l.Mode == "" {
			l.Mode = "list"
		}
		l.CheckedIndex, l.CheckedFlags = parseUIChecked(raw.List.Checked)
		d.List = l
	}
	return d
}

func parseUIChecked(raw json.RawMessage) (int, []bool) {
	if len(raw) == 0 {
		return -1, nil
	}
	var idx int
	if json.Unmarshal(raw, &idx) == nil {
		return idx, nil
	}
	var flags []bool
	if json.Unmarshal(raw, &flags) == nil {
		return -1, flags
	}
	var ints []int
	if json.Unmarshal(raw, &ints) == nil {
		out := make([]bool, len(ints))
		for i, v := range ints {
			out[i] = v != 0
		}
		return -1, out
	}
	return -1, nil
}

func convertUINode(raw *rawUINode) *UINode {
	if raw == nil || raw.ID < 0 {
		return nil
	}
	n := &UINode{
		ID:            raw.ID,
		Kind:          raw.Kind,
		Enabled:       true,
		Clickable:     raw.Clickable,
		Text:          raw.Text,
		Hint:          raw.Hint,
		Password:      raw.Password,
		Multiline:     raw.Multiline,
		Bold:          raw.Bold,
		Checked:       raw.Checked,
		Axis:          raw.Axis,
		Scroll:        raw.Scroll,
		Columns:       raw.Columns,
		Width:         raw.Width,
		Height:        raw.Height,
		Options:       raw.Options,
		Selected:      -1,
		Indeterminate: true,
		Max:           100,
		Value:         raw.Value,
	}
	if raw.Enabled != nil {
		n.Enabled = *raw.Enabled
	}
	if n.Axis == "" {
		n.Axis = "v"
	}
	if n.Columns < 1 {
		n.Columns = 1
	} else if n.Columns > 12 {
		n.Columns = 12
	}
	if raw.Selected != nil {
		n.Selected = *raw.Selected
	}
	if raw.Indeterminate != nil {
		n.Indeterminate = *raw.Indeterminate
	}
	if raw.Max != nil {
		n.Max = *raw.Max
	}
	if raw.PNG != "" {
		if decoded, err := base64.StdEncoding.DecodeString(raw.PNG); err == nil {
			n.PNG = decoded
		}
	}
	for i := range raw.Children {
		if c := convertUINode(&raw.Children[i]); c != nil {
			n.Children = append(n.Children, *c)
		}
	}
	return n
}
