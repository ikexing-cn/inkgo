package marks

import (
	"testing"

	"writer/editor"
	"writer/modules"
)

func TestSourcesKeepRegistrationOrderAndUnregister(t *testing.T) {
	lib := New(nil)
	unreg := lib.Register("annotations", modules.MarginSource{
		Notes: func(chapter, text string) []modules.MarginItem {
			return []modules.MarginItem{
				{Start: 2, End: 3, Look: "ai"},
				{Start: 2, End: 3, Look: "check"},
				{Start: 2, End: 3, Look: "foreshadow"},
			}
		},
	})

	decos := lib.Decorations()
	got := decos.Marks("chapter", "a\nbc")
	if len(got) != 3 || got[0].Style != editor.DecoUnderlineSolid || got[1].Style != editor.DecoUnderlineDashed || got[2].Style != editor.DecoUnderlineDotted {
		t.Fatal(got)
	}
	items := lib.Items("chapter", "a\nbc")
	if items[0].Paragraph != 1 || items[0].Character != 0 {
		t.Fatal(items)
	}

	unreg()
	unreg() // idempotent
	if got := decos.Marks("chapter", "a\nbc"); len(got) != 0 {
		t.Fatal("editor output survived unregister", got)
	}
}

func TestSourceCacheSteadyFramesBuildNothingAndKeyAndUnregisterRebuildOnce(t *testing.T) {
	lib := New(nil)
	version, calls := 0, 0
	var unreg func()
	register := func() {
		unreg = lib.Register("notes", modules.MarginSource{
			Key: func() any { return version },
			Notes: func(string, string) []modules.MarginItem {
				calls++
				return []modules.MarginItem{{Start: 3, End: 4, Look: "foreshadow"}}
			},
		})
	}
	register()
	lib.Items("chapter", "雨\n林晚")
	steady := func() {
		t.Helper()
		before, sourceCalls := lib.builds, calls
		for range 10 {
			lib.Revision()
			lib.Items("chapter", "雨\n林晚")
		}
		if lib.builds != before || calls != sourceCalls {
			t.Fatal("steady frames rebuilt sources", lib.builds-before, calls-sourceCalls)
		}
	}
	steady()
	for _, change := range []func(){
		func() { version++ },
		func() { unreg() },
		func() { register() },
	} {
		before := lib.builds
		change()
		lib.Items("chapter", "雨\n林晚")
		if lib.builds != before+1 {
			t.Fatal("change must rebuild once", lib.builds-before)
		}
		steady()
	}
}

func TestSourcePositionsUseRuneOffsetsAcrossParagraphsAndClampToText(t *testing.T) {
	lib := New(nil)
	lib.Register("positions", modules.MarginSource{
		Notes: func(string, string) []modules.MarginItem {
			var out []modules.MarginItem
			for _, start := range []int{-1, 0, 1, 2, 3, 4, 5, 99} {
				out = append(out, modules.MarginItem{Start: start})
			}
			return out
		},
	})
	items := lib.Items("chapter", "雨\n林晚\n")
	for i, want := range [][2]int{{0, 0}, {0, 0}, {0, 1}, {1, 0}, {1, 1}, {1, 2}, {2, 0}, {2, 0}} {
		if got := [2]int{items[i].Paragraph, items[i].Character}; got != want {
			t.Fatal(i, got, want)
		}
	}
}

func TestMarginSourceRegistrationOrderOverridesMarkKind(t *testing.T) {
	lib := New(nil)
	for _, src := range []struct{ id, look string }{{"first", "ai"}, {"second", "foreshadow"}} {
		look := src.look
		lib.Register(src.id, modules.MarginSource{
			Notes: func(string, string) []modules.MarginItem {
				return []modules.MarginItem{{Start: 0, End: 4, Look: look}}
			},
		})
	}
	got := lib.Decorations().Marks("chapter", "text")
	if len(got) != 2 || got[0].Style != editor.DecoUnderlineSolid || got[1].Style != editor.DecoUnderlineDotted {
		t.Fatal(got)
	}
}

func TestMarginSourcesIsolatePanicsInNotesOpenAndAction(t *testing.T) {
	var stages []string
	lib := New(func(id, stage string, _ any) {
		stages = append(stages, id+":"+stage)
	})
	lib.Register("bad-notes", modules.MarginSource{
		Notes: func(string, string) []modules.MarginItem { panic("boom") },
	})
	lib.Register("good", modules.MarginSource{
		Notes: func(string, string) []modules.MarginItem {
			return []modules.MarginItem{{
				ID:      "g1",
				Start:   0,
				End:     1,
				Look:    "check",
				Open:    func() { panic("open boom") },
				Actions: []modules.MarginAction{{Label: "act", Run: func() { panic("act boom") }}},
			}}
		},
	})
	items := lib.Items("c", "hello")
	if len(items) != 1 || items[0].ID != "g1" {
		t.Fatalf("unexpected items: %+v", items)
	}
	items[0].Open()
	items[0].Actions[0].Run()
	if len(stages) != 3 || stages[0] != "bad-notes:notes" || stages[1] != "good:open" || stages[2] != "good:action" {
		t.Fatalf("unexpected panic isolation stages: %+v", stages)
	}
}
