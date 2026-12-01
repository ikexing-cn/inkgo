package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPatternsYieldToHigherPriorityDecorations(t *testing.T) {
	e := New(NewDoc("林晚 林晚 林晚 林晚 林晚 林晚"), Options{})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "林晚", Style: DecoUnderlineDashed, HoverOnly: true, OnClick: func() {}}})
	e.Doc.LoadRanges([]Range{{Kind: "foreshadow", Start: 0, End: 2}, {Kind: "ai", Start: 3, End: 5}})
	e.SetDecorations("find", []Decoration{{Start: 6, End: 8, Style: DecoHighlight, Layer: 10, Exclusive: true}})
	e.SetDecorations("extra", []Decoration{{Start: 9, End: 11, Style: DecoUnderlineDashed, Exclusive: true}})
	e.SetInlineBlocks([]InlineBlock{{ID: "prop", Start: 12, End: 14}}, 0)
	supplyTestDecorations(e)
	if spans := e.patternRanges(); len(spans) != 1 || spans[0].a != 15 {
		t.Fatal(spans)
	}
	e.Select(15, 17)
	if len(e.patternRanges()) != 0 {
		t.Fatal("selection did not win")
	}
	e.Select(0, 0)
	e.SetGhostDisabled(true)
	supplyTestDecorations(e)
	if len(e.patternRanges()) != 2 {
		t.Fatal("suppressed AI decoration still hid patterns")
	}
	if len(e.Doc.Ranges()) != 2 {
		t.Fatal("pattern decorations entered document ranges")
	}
}

func TestPatternDecorationsFollowEditedProse(t *testing.T) {
	e := New(NewDoc("林晚推门，晚晚回头。"), Options{})
	opened := ""
	e.SetPatternDecorations([]PatternDecoration{
		{Pattern: "林晚", Style: DecoUnderlineDashed, HoverOnly: true, Tooltip: "See entry", Cursor: ui.CursorPointer, OnClick: func() { opened = "entry" }},
		{Pattern: "晚晚", Style: DecoUnderlineDashed, HoverOnly: true, Tooltip: "See entry", Cursor: ui.CursorPointer, OnClick: func() { opened = "entry" }},
	})
	tt := newTester(e)
	if len(e.patternRanges()) != 2 {
		t.Fatal(e.patternRanges())
	}
	r, ok := e.RangeBox(0, 2)
	if !ok {
		t.Fatal("not visible")
	}
	caret := e.Caret()
	tt.Move(r.X+e.FontSize()/2, r.Y+r.H/2)
	if tt.Cursor() != ui.CursorPointer {
		t.Fatal("no pattern pointer")
	}
	tt.ClickAt(r.X+e.FontSize()/2, r.Y+r.H/2)
	if opened != "entry" || e.Caret() != caret {
		t.Fatal(opened, e.Caret())
	}
	tt.Type("雨")
	if e.Doc.String() != "雨林晚推门，晚晚回头。" || len(e.Doc.Ranges()) != 0 {
		t.Fatal(e.Doc.String(), e.Doc.Ranges())
	}
	supplyTestDecorations(e)
	if spans := e.patternRanges(); len(spans) != 2 || spans[0].a != 1 {
		t.Fatal(spans)
	}
	e.SetPatternDecorations(nil)
	opened = ""
	tt.Frame()
	tt.ClickAt(r.X+e.FontSize(), r.Y+r.H/2)
	if opened != "" {
		t.Fatal("cleared pattern opened")
	}
}

func TestPatternsKeepInputPriority(t *testing.T) {
	e := New(NewDoc("甲乙丙甲乙丙甲乙"), Options{})
	e.SetPatternDecorations([]PatternDecoration{
		{Pattern: "乙丙"},
		{Pattern: "甲乙"},
		{Pattern: "乙"},
	})
	want := []patternSpan{{1, 3, 0}, {4, 6, 0}, {6, 8, 1}}
	if got := e.patternRanges(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
