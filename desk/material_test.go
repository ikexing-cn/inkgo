package desk

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/engine"
	talkmod "writer/modules/ai/talk"
	"writer/workspace"
)

// materialSpy records the provider snapshots at the frame boundary.
type materialSpy struct {
	capturedStream
	tools       [][]modules.AITool
	talks, pens []backend.Material
	predictions int
}

func (s *materialSpy) Build(st *workspace.Store, m backend.Material, tools []modules.AITool, b *engine.Writing, progress func(talkmod.Progress), step func(workspace.Event)) (talkmod.Talk, error) {
	s.talks = append(s.talks, m)
	s.tools = append(s.tools, tools)
	return s.capturedStream.Build(st, m, tools, b, progress, step)
}

func (s *materialSpy) Pen(_ *workspace.Store, m backend.Material) (backend.Pen, error) {
	s.pens = append(s.pens, m)
	return materialPen{s}, nil
}

type materialPen struct{ spy *materialSpy }

func (p materialPen) Name() string { return "fake" }

func (p materialPen) Effort() string { return "" }

func (p materialPen) Predict(context.Context, backend.Scene) (string, error) {
	p.spy.predictions++
	return "句子。", nil
}

func (p materialPen) Check(context.Context, string) (workspace.Check, error) {
	return workspace.Check{}, nil
}

func TestNextTalkPredictionAndPreloadFollowGlobalAndBookMaterialSwitches(t *testing.T) {
	for _, tc := range []struct {
		name      string
		id        string
		bookScope bool
	}{
		{"lore/global", "lore", false},
		{"outline/global", "outline", false},
		{"story/book", "story", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := marginFixture(t, true)
			spy := &materialSpy{capturedStream: capturedStream{Backend: aiViewOf(a).Backend()}}
			aiViewOf(a).SetBackend(spy)
			talkOf(a).Build = spy.Build
			predictOf(a).Invalidate()
			for _, on := range []bool{true, false, true} {
				a.setExtension(tc.id, on, tc.bookScope)
				tt.Frame()
				var want = backend.Material{Setting: true, Outline: true}
				switch tc.id {
				case "lore":
					want.Setting = on
				case "outline":
					want.Outline = on
				case "story":
					want.Setting, want.Outline = on, on
				}
				stillTester(func(c *ui.Context) {
					if _, err := talkOf(a).Talk(c); err != nil {
						t.Fatal(err)
					}
					draftOf(a).DraftNote()
				}, 64, 64)
				snapshot := spy.tools[len(spy.tools)-1]
				for _, name := range []string{"look_up_setting", "note_setting", "read_outline"} {
					present := false
					for _, tool := range snapshot {
						present = present || tool.Name == name
					}
					expected := want.Setting
					if name == "read_outline" {
						expected = want.Outline
					}
					if present != expected {
						t.Fatalf("%s present=%v want=%v", name, present, expected)
					}
				}
				if spy.talks[len(spy.talks)-1] != want || spy.pens[len(spy.pens)-1] != want {
					t.Fatal(want, spy.talks, spy.pens)
				}
				if _, err := predictOf(a).Predict(context.Background(), a.write.node, "正文"); err != nil {
					t.Fatal(err)
				}
				if tc.id == "lore" || tc.id == "story" {
					talkOf(a).SourceOpen = false
					talkOf(a).OpenSource(workspace.Event{ID: "message", Text: "讨论里的文字"}, 0, 0)
					if talkOf(a).SourceOpen != on {
						t.Fatal("extract entry", on)
					}
					talkOf(a).SourceOpen = false
				}
			}
		})
	}
}
