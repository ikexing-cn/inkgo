package editor

import (
	"slices"
	"testing"
)

func TestOverlapOrderSelectionBlocksFindMarksPatterns(t *testing.T) {
	e := New(NewDoc("abcdefgh"), Options{})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "abcdefgh", Style: DecoUnderlineDashed, HoverOnly: true}})
	e.SetDecorations("marks", []Decoration{
		{ID: "fore", Start: 0, End: 8, Style: DecoUnderlineDotted, Exclusive: true},
		{ID: "check", Start: 0, End: 8, Style: DecoUnderlineDashed, Exclusive: true},
		{ID: "ai", Start: 0, End: 8, Style: DecoUnderlineSolid, Exclusive: true},
	})
	if got := e.resolvedDecorations(); len(got) != 1 || got[0].ID != "fore" {
		t.Fatal(got)
	}
	if len(e.patternRanges()) != 0 {
		t.Fatal("patterns overlapped marks")
	}
	e.SetDecorations("marks", []Decoration{
		{ID: "check", Start: 0, End: 8, Style: DecoUnderlineDashed, Exclusive: true},
		{ID: "ai", Start: 0, End: 8, Style: DecoUnderlineSolid, Exclusive: true},
	})
	if e.resolvedDecorations()[0].ID != "check" {
		t.Fatal("check order")
	}
	e.SetDecorations("marks", []Decoration{
		{ID: "ai", Start: 0, End: 8, Style: DecoUnderlineSolid, Exclusive: true},
	})
	if e.resolvedDecorations()[0].ID != "ai" {
		t.Fatal("AI order")
	}
	e.SetDecorations("marks", nil)
	if len(e.patternRanges()) != 1 {
		t.Fatal("patterns absent")
	}
	for _, kind := range []string{"find", "block", "selection"} {
		e.SetDecorations("marks", []Decoration{{ID: "fore", Start: 0, End: 8, Style: DecoUnderlineDotted, Exclusive: true}})
		switch kind {
		case "find":
			e.SetDecorations("find", []Decoration{{ID: "hit", Start: 0, End: 8, Style: DecoHighlight, Layer: 10, Exclusive: true}})
		case "block":
			e.SetDecorations("find", nil)
			e.SetInlineBlocks([]InlineBlock{{ID: "b", Start: 0, End: 8}}, 0)
		case "selection":
			e.SetInlineBlocks(nil, 0)
			e.Select(0, 8)
		}
		if len(e.decoLayers().belowSel) != 0 || len(e.patternRanges()) != 0 {
			t.Fatal(kind)
		}
	}
}

func TestEmptyDecorationsNeverDrawStoredDocumentRanges(t *testing.T) {
	e := New(NewDoc("abc"), Options{})
	e.Doc.LoadRanges([]Range{{Kind: "foreshadow", Start: 0, End: 2}})
	before := e.Doc.Ranges()
	e.SetDecorations("marks", nil)
	if len(e.resolvedDecorations()) != 0 || !slices.EqualFunc(before, e.Doc.Ranges(), func(a, b Range) bool { return a.ID == b.ID && a.Start == b.Start && a.End == b.End }) {
		t.Fatal("display changed storage or retained decorations")
	}
}

func TestPartialSelectionDropsWholeMarkAndPatternYieldsToMark(t *testing.T) {
	e := New(NewDoc("abcdefghij"), Options{})
	e.SetDecorations("marks", []Decoration{{ID: "check", Start: 0, End: 8, Style: DecoUnderlineDashed, Exclusive: true}})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "cdef", Style: DecoUnderlineDashed, HoverOnly: true}})
	if len(e.patternRanges()) != 0 {
		t.Fatal("pattern under mark survived")
	}
	e.Select(1, 2)
	if len(e.resolvedDecorations()) != 0 {
		t.Fatal("part of overlapping mark survived")
	}
	if got := e.patternRanges(); len(got) != 1 {
		t.Fatal("dropped mark still hid pattern", got)
	}
}

func TestDecoLayersWholeSpanPriority(t *testing.T) {
	e := New(NewDoc("abcdefghijklmnop"), Options{})
	e.SetInlineBlocks([]InlineBlock{{ID: "swap", Start: 0, End: 4, Text: "new"}}, 0)
	e.Select(2, 6)
	e.SetDecorations("find", []Decoration{
		{ID: "h1", Start: 5, End: 8, Style: DecoHighlight, Layer: 10, Exclusive: true},
		{ID: "h2", Start: 7, End: 10, Style: DecoHighlight, Layer: 10, Exclusive: true},
	})
	e.SetDecorations("marks", []Decoration{
		{ID: "ai", Start: 4, End: 5, Style: DecoUnderlineSolid, Exclusive: true},
		{ID: "check", Start: 9, End: 12, Style: DecoUnderlineDashed, Exclusive: true},
		{ID: "fore", Start: 10, End: 14, Style: DecoUnderlineDotted, Exclusive: true},
	})
	layers := e.decoLayers()
	if !layers.selection || len(layers.blocks) != 1 || len(layers.aboveSel) != 1 || layers.aboveSel[0].Start != 5 || len(layers.belowSel) != 1 || layers.belowSel[0].ID != "check" {
		t.Fatalf("%+v", layers)
	}
	e.SetSelectionPriority(true)
	layers = e.decoLayers()
	if !layers.selectionPriority || !layers.selection || len(layers.blocks) != 0 || len(layers.aboveSel) != 1 || layers.aboveSel[0].Start != 7 || len(layers.belowSel) != 1 || layers.belowSel[0].ID != "fore" {
		t.Fatalf("%+v", layers)
	}
}

func TestHiddenEarlierPatternDoesNotSuppressLaterPattern(t *testing.T) {
	e := New(NewDoc("abcdef"), Options{})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "abcd"}, {Pattern: "cdef"}})
	e.Select(0, 1)
	if got := e.patternRanges(); len(got) != 1 || got[0].rule != 1 {
		t.Fatal(got)
	}
}

func TestSelectionPriorityDropsInlineBlockAndRestoresItOnClear(t *testing.T) {
	e := New(NewDoc("abcdefgh"), Options{})
	e.width = 300
	e.SetInlineBlocks([]InlineBlock{{ID: "swap", Start: 0, End: 4, Text: "NEW"}}, 0)
	e.Select(2, 3)
	e.SetSelectionPriority(true)
	e.ensureLayout()
	if string(e.lay.disp) != "abcdefgh" {
		t.Fatalf("hidden block text remains: %q", string(e.lay.disp))
	}
	e.SetSelectionPriority(false)
	e.ensureLayout()
	if !slices.Contains(e.lay.disp, 'N') {
		t.Fatal("clearing selection priority did not restore inline block")
	}
	if !e.decoLayers().selection {
		t.Fatal("live selection disappeared over block")
	}
}

func TestSelectedCurrentFindHitKeepsStrongFindLayer(t *testing.T) {
	e := New(NewDoc("one two one"), Options{})
	e.SetDecorations("find", []Decoration{
		{ID: "f0", Start: 0, End: 3, Style: DecoHighlight, Layer: 10, Exclusive: true},
		{ID: "f1", Start: 8, End: 11, Style: DecoHighlight, Layer: 10, Exclusive: true},
	})
	e.Select(8, 11)
	layers := e.decoLayers()
	if !layers.selection || len(layers.aboveSel) != 2 || layers.aboveSel[1].Start != 8 {
		t.Fatalf("selected current hit lost find layer: %+v", layers)
	}
}

func TestLiveSelectionOverInlineBlockIsPainted(t *testing.T) {
	e := New(NewDoc("abcdefgh"), Options{})
	e.SetInlineBlocks([]InlineBlock{{ID: "swap", Start: 0, End: 4, Text: "NEW"}}, 0)
	e.Select(2, 6)
	layers := e.decoLayers()
	if !layers.selection || len(layers.blocks) != 1 {
		t.Fatalf("selection or block suppressed: %+v", layers)
	}
}

func TestDecoCacheTracksSelectionFindMarksPatternsAndText(t *testing.T) {
	e := New(NewDoc("Mara rain"), Options{})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "Mara"}})
	if len(e.patternRanges()) != 1 {
		t.Fatal("initial pattern missing")
	}
	e.SetDecorations("find", []Decoration{{Start: 0, End: 4, Style: DecoHighlight, Layer: 10, Exclusive: true}})
	if len(e.patternRanges()) != 0 {
		t.Fatal("find did not invalidate patterns")
	}
	e.SetDecorations("find", nil)
	if len(e.patternRanges()) != 1 {
		t.Fatal("clearing find left stale patterns")
	}
	e.SetDecorations("marks", []Decoration{{Start: 0, End: 4, Style: DecoUnderlineSolid, Exclusive: true}})
	if len(e.patternRanges()) != 0 {
		t.Fatal("mark did not invalidate patterns")
	}
	e.SetDecorations("marks", nil)
	e.Select(1, 2)
	if len(e.patternRanges()) != 0 {
		t.Fatal("selection did not invalidate patterns")
	}
	e.Select(5, 5)
	if len(e.patternRanges()) != 1 {
		t.Fatal("caret left stale pattern visibility")
	}
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "rain"}})
	if got := e.patternRanges(); len(got) != 1 || got[0].a != 5 {
		t.Fatal(got)
	}
	e.Replace(5, 9, "snow")
	if len(e.patternRanges()) != 0 {
		t.Fatal("text edit left stale pattern")
	}
}

func TestSpanIndexKeepsSameWholeSpansAsFirstOverlapRule(t *testing.T) {
	index := newSpanIndex(80)
	var kept [][2]int
	for i := 0; i < 300; i++ {
		a := (i * 37) % 80
		b := min(80, a+1+(i*19)%17)
		want := !slices.ContainsFunc(kept, func(r [2]int) bool { return r[0] < b && a < r[1] })
		if got := index.keep(a, b); got != want {
			t.Fatalf("[%d,%d): got %v, want %v", a, b, got, want)
		}
		if want {
			kept = append(kept, [2]int{a, b})
		}
	}
}
