package editor

import (
	"image"
	"strings"
	"testing"
)

func TestRangeBoxIncludesTheMarginOutsideTheViewport(t *testing.T) {
	e := New(NewDoc(strings.Repeat("雨落在门前。\n", 100)), Options{})
	if _, ok := e.RangeBoxUnclipped(0, 2); ok {
		t.Fatal("geometry before paint")
	}
	tt := newTester(e)
	below, ok := e.RangeBoxUnclipped(630, 634)
	if !ok || below.Y <= e.Height() {
		t.Fatal("missing offscreen range", below, ok)
	}
	if _, ok := e.RangeBox(630, 634); ok {
		t.Fatal("RangeBox must retain its visible-only contract")
	}
	first, _ := e.RangeBoxUnclipped(0, 2)
	e.scrollY = 500
	e.reveal = false
	tt.Frame()
	above, ok := e.RangeBoxUnclipped(0, 2)
	if !ok || above.Y != first.Y-500 || above.Y >= 0 {
		t.Fatal("offscreen geometry must follow scrolling", first, above)
	}
	if _, ok := e.RangeBox(0, 2); ok {
		t.Fatal("offscreen range is visible")
	}
}

func TestOverlayShadeAndDecorationHoverAreDisplayOnly(t *testing.T) {
	e := New(NewDoc("林晚推开门，旧钥匙掉了出来。\n"+strings.Repeat("她没有回头。", 25)), Options{})
	e.SetDecorations("extra", []Decoration{{ID: "check-0", Start: 0, End: 2, Style: DecoUnderlineDashed, Exclusive: true, Hoverable: true}})
	e.AddRange(Range{Kind: "foreshadow", Start: 6, End: 9})
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "回头", Style: DecoUnderlineDashed, HoverOnly: true}})
	tt := newTester(e)
	tt.Move(590, 390)
	version, ranges := e.Doc.Version(), e.Doc.Ranges()
	base := tt.Image()
	e.SetDecorations("shade", []Decoration{{Start: 0, End: 2, Style: DecoShade}})
	tt.Frame()
	r, _ := e.RangeBox(0, 2)
	if !nameLineChanged(base, tt.Image(), image.Rect(int(r.X), int(r.Y), int(r.X+e.FontSize()*2), int(r.Y+r.H))) {
		t.Fatal("shade decoration has no background")
	}
	for _, span := range [][2]int{{0, 2}, {6, 9}} {
		r, _ := e.RangeBox(span[0], span[1])
		tt.Move(r.X+2, r.Y+r.H/2)
		d, ok := e.HoveredDecoration()
		if !ok || d.Start != span[0] || d.End != span[1] {
			t.Fatal("decoration glyph hover", d, ok, span)
		}
	}
	tt.Move(e.Width()-20, r.Y+r.H/2)
	if _, ok := e.HoveredDecoration(); ok {
		t.Fatal("empty space hit a decoration")
	}
	e.SetDecorations("shade", nil)
	tt.Frame()
	if e.Doc.Version() != version || len(e.Doc.Ranges()) != len(ranges) || e.Doc.String() != "林晚推开门，旧钥匙掉了出来。\n"+strings.Repeat("她没有回头。", 25) {
		t.Fatal("display state entered the document")
	}
}
