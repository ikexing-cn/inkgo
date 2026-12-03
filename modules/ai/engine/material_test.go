package engine

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"writer/modules/ai/backend"
	"writer/modules/ai/model"
	"writer/workspace"
)

func materialRequest(t *testing.T, e *Engine, session string, words workspace.Event) (model.Request, Turn) {
	t.Helper()
	e.Tools = materialTools(e.Material)
	f := &fake{replies: []string{"好。"}}
	e.Talk = backend.Handle{Model: backend.Model(limits), Completer: f}
	turn, err := e.Say(context.Background(), session, words)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatal(len(f.calls))
	}
	return f.calls[0], turn
}

func hasTool(r model.Request, name string) bool {
	return slices.ContainsFunc(r.Tools, func(t model.Tool) bool { return t.Name == name })
}

func TestAbsentSettingSendsNeitherSettingNorItsToolsAndRules(t *testing.T) {
	e, session := setup(t)
	revise(t, e, workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "不可透露的设定"})
	e.Material.Setting = false
	e.Tools = materialTools(e.Material)
	r, turn := materialRequest(t, e, session, workspace.Event{Text: "你好"})
	for _, forbidden := range []string{toolLookUp, toolNote, "记设定", "设定正文（", "不可透露的设定", "下面是这部作品的设定文档"} {
		if hasTool(r, forbidden) || strings.Contains(r.System, forbidden) {
			t.Fatal(forbidden)
		}
	}
	if turn.Reply.Sent.Part(workspace.PartSetting) != 0 || turn.Reply.Sent.Part(workspace.PartIndex) != 0 {
		t.Fatal(turn.Reply.Sent)
	}
}

func TestEmptySettingStillSendsSettingAndBothToolsUnlikeAbsentSetting(t *testing.T) {
	e, session := setup(t)
	r, _ := materialRequest(t, e, session, workspace.Event{Text: "你好"})
	for _, name := range []string{toolLookUp, toolNote} {
		if !hasTool(r, name) || !strings.Contains(r.System, name) {
			t.Fatal(name)
		}
	}
	if !strings.Contains(r.System, "设定文档还是空的。") {
		t.Fatal(r.System)
	}
	e.Material.Setting = false
	e.Tools = materialTools(e.Material)
	other, _ := e.Store.NewSession()
	off, _ := materialRequest(t, e, other, workspace.Event{Text: "你好"})
	if reflect.DeepEqual(r, off) {
		t.Fatal("empty and absent requests match")
	}
}

func TestAbsentOutlineOmitsToolsBesideAndFixedContextWhileEmptyOutlineStaysPresent(t *testing.T) {
	for _, origin := range []string{"", workspace.AIDraft, workspace.AIRewrite} {
		t.Run(origin, func(t *testing.T) {
			e, session := setup(t)
			_, _, two, _ := shelf(t, e)
			writePlan(t, e.Store, workspace.Plan{Cards: []workspace.Card{{Title: "不该看见卡片", Chapter: two}}})
			e.Material.Outline = false
			e.Tools = materialTools(e.Material)
			e.Beside = &Writing{Title: "第二章", Outline: "不该看见章纲", VolumeOutline: "不该看见卷纲"}
			off, turn := materialRequest(t, e, session, workspace.Event{Origin: origin, Chapter: two, Text: "你好"})
			if hasTool(off, toolReadOutline) {
				t.Fatal("outline tool")
			}
			text := off.System + off.Messages[len(off.Messages)-1].Content
			for _, forbidden := range []string{toolReadOutline, "章纲", "卷纲", "本章的卡片", "不该看见"} {
				if strings.Contains(text, forbidden) {
					t.Fatal(forbidden, text)
				}
			}
			for _, part := range []string{workspace.PartOutline, workspace.PartOutlines, workspace.PartCards} {
				if turn.Reply.Sent.Part(part) != 0 {
					t.Fatal(part)
				}
			}
			if origin != "" {
				offLoad, err := Preloaded(e.Store, e.Material, origin, two)
				if err != nil {
					t.Fatal(err)
				}
				e.Material.Outline = true
				onLoad, err := Preloaded(e.Store, e.Material, origin, two)
				if err != nil {
					t.Fatal(err)
				}
				if offLoad.Cards != 0 || offLoad.Tokens >= onLoad.Tokens || onLoad.Cards != 1 {
					t.Fatal(offLoad, onLoad)
				}
			}
		})
	}
	e, session := setup(t)
	chapter, _ := e.Store.NewChapter("", "空章", false)
	r, _ := materialRequest(t, e, session, workspace.Event{Origin: workspace.AIDraft, Chapter: chapter, Text: "你好"})
	if !hasTool(r, toolReadOutline) || !strings.Contains(r.System, "（这一章没有章纲）") {
		t.Fatal(r)
	}
}

func TestUnadvertisedToolsFailWithoutChangingSettingAndHistoryReplaysOnlyText(t *testing.T) {
	e, session := setup(t)
	e.Material = backend.Material{}
	e.Tools = nil
	before := setting(t, e)
	f := &fake{steps: []model.Reply{{Calls: []model.Call{
		call("note", toolNote, map[string]any{"op": "add", "place": "body", "category": "人物", "text": "秘密", "sources": []string{"秘密"}}),
		call("look", toolLookUp, map[string]any{"query": "秘密"}),
		call("outline", toolReadOutline, map[string]any{}),
		call("unknown", "nonexistent", map[string]any{}),
	}}, {Text: "好。"}, {Text: "继续。"}}}
	e.Talk = backend.Handle{Model: backend.Model(limits), Completer: f}
	if _, err := e.Say(context.Background(), session, workspace.Event{Text: "秘密"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, setting(t, e)) {
		t.Fatal("setting changed")
	}
	failures := 0
	for _, m := range f.calls[1].Messages {
		if m.Role == "tool" {
			if !strings.Contains(m.Content, "没有叫") {
				t.Fatal(m)
			}
			failures++
		}
	}
	events, err := e.Store.Events(session)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if ev.Role == workspace.RoleResult && !ev.Failed {
			t.Fatal(ev)
		}
	}
	if failures != 4 {
		t.Fatalf("failures = %d", failures)
	}
}
