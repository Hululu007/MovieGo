package moviego

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestConvertUIPollDialogsAndReset(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("fake-png"))
	rawJSON := `{
		"cursor": 7,
		"reset": false,
		"events": [
			{"type":"show","dialog":{"id":1,"title":"夸克网盘登录","message":"请使用夸克APP扫码","cancelable":true,
				"content":{"id":10,"kind":"group","axis":"v","children":[
					{"id":11,"kind":"image","png":"` + png + `","width":180,"height":180},
					{"id":12,"kind":"input","text":"abc","hint":"输入 Cookie","password":true}
				]},
				"buttons":[{"which":-2,"text":"取消","enabled":true},{"which":-1,"text":"确定","enabled":false}],
				"list":{"mode":"multi","items":["夸克","UC"],"checked":[true,false]}
			}},
			{"type":"toast","text":"请扫码"},
			{"type":"update","dialog":{"id":1,"title":"更新"}},
			{"type":"dismiss","id":1}
		]
	}`
	var raw rawUIPoll
	if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
		t.Fatal(err)
	}
	res := convertUIPoll(&raw)
	if res.Cursor != 7 || res.Reset {
		t.Fatalf("cursor=%d reset=%v", res.Cursor, res.Reset)
	}
	if len(res.Events) != 4 {
		t.Fatalf("events = %+v", res.Events)
	}
	show := res.Events[0]
	if show.Type != "show" || show.Dialog == nil || show.Dialog.ID != 1 || show.Dialog.Title != "夸克网盘登录" {
		t.Fatalf("show = %+v", show)
	}
	if show.Dialog.Content == nil || len(show.Dialog.Content.Children) != 2 {
		t.Fatalf("content = %+v", show.Dialog.Content)
	}
	img := show.Dialog.Content.Children[0]
	if img.Kind != "image" || string(img.PNG) != "fake-png" || img.Width != 180 || img.Height != 180 {
		t.Fatalf("image = %+v", img)
	}
	inp := show.Dialog.Content.Children[1]
	if inp.Kind != "input" || inp.Text != "abc" || !inp.Password || !inp.Enabled {
		t.Fatalf("input = %+v", inp)
	}
	if len(show.Dialog.Buttons) != 2 || show.Dialog.Buttons[1].Enabled {
		t.Fatalf("buttons = %+v", show.Dialog.Buttons)
	}
	if show.Dialog.List == nil || show.Dialog.List.Mode != "multi" || !show.Dialog.List.IsChecked(0) || show.Dialog.List.IsChecked(1) {
		t.Fatalf("list = %+v", show.Dialog.List)
	}
	if res.Events[1].Type != "toast" || res.Events[1].Text != "请扫码" || res.Events[2].Type != "update" || res.Events[3].Type != "dismiss" {
		t.Fatalf("events = %+v", res.Events)
	}

	resetJSON := `{"cursor":9,"reset":true,"events":[
		{"type":"show","dialog":{"id":2,"title":"A"}},
		{"type":"show","dialog":{"id":3,"title":"B"}},
		{"type":"dismiss","id":99}
	]}`
	raw = rawUIPoll{}
	if err := json.Unmarshal([]byte(resetJSON), &raw); err != nil {
		t.Fatal(err)
	}
	res = convertUIPoll(&raw)
	if len(res.Events) != 1 || res.Events[0].Type != "reset" || len(res.Events[0].Dialogs) != 2 {
		t.Fatalf("reset events = %+v", res.Events)
	}
}

func TestUIInputBody(t *testing.T) {
	which := -1
	view := 42
	input := UIInput{Dialog: 3, Type: "button", Which: &which, View: &view, Inputs: map[int]string{7: "cookie"}}
	body := input.body()
	if body["dialog"] != 3 || body["type"] != "button" || body["which"] != -1 || body["view"] != 42 {
		t.Fatalf("body = %#v", body)
	}
	inputs, ok := body["inputs"].(map[string]string)
	if !ok || inputs["7"] != "cookie" {
		t.Fatalf("inputs = %#v", body["inputs"])
	}
}
