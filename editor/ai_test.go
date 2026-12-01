package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// On demand, a ghost suggestion comes only when requested, and anywhere.
func TestGhostOnDemand(t *testing.T) {
	e := New(NewDoc("她推开门。窗外下雨"), Options{
		GhostProvider: testGhostProvider{},
		GhostOnDemand: true,
		OnAcceptGhost: func(d *Doc, start, end int) {
			d.AddRange(Range{Kind: "ai", Start: start, End: end, SplitOnEdit: true})
		},
	})
	e.MoveTo(5, false)
	tt := newTester(e)
	time.Sleep(30 * time.Millisecond)
	tt.Frame()
	if e.Ghost() != "" || e.Suggesting() {
		t.Fatal("ghost text came unasked")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	deadline := time.Now().Add(2 * time.Second)
	for e.Ghost() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if e.Ghost() == "" {
		t.Fatal("no ghost text when asked")
	}
	tt.Key(0, ui.KeyTab)
	if rs := e.Doc.Ranges(); len(rs) != 1 || rs[0].Kind != "ai" || !rs[0].SplitOnEdit {
		t.Fatalf("ranges %+v", rs)
	}
}

// Inline blocks render in display text without changing Doc until accepted;
// streaming append, edit tracking, atomic single-step accept, and undo/redo work.
func TestInlineBlocksShowStreamAndAcceptAsOneStep(t *testing.T) {
	e := New(NewDoc("她走到井边。井里有光。\n雨停了。"), Options{Prose: true})
	tt := newTester(e)
	blocks := []InlineBlock{
		{ID: "swap", Start: 0, End: 6, Text: "她慢慢走到井边，\n\n停住了。"},
		{ID: "end", Start: 16, End: 16, Keep: true, Text: "\n天亮"},
	}
	e.SetInlineBlocks(blocks, 80)
	if !e.AppendInlineBlock("end", "了。") {
		t.Fatal("AppendInlineBlock failed")
	}
	tt.Frame()
	if e.Doc.String() != "她走到井边。井里有光。\n雨停了。" {
		t.Fatal("an inline block changed the text")
	}
	if got := string(e.lay.disp); got != "她走到井边。她慢慢走到井边，\n停住了。\uFFFC井里有光。\n雨停了。\n天亮了。\uFFFC" {
		t.Fatalf("shown %q", got)
	}
	var struck, green []string
	for i, k := range e.lay.kinds {
		switch k {
		case runeStruck:
			struck = append(struck, string(e.lay.disp[i]))
		case runeNew:
			green = append(green, string(e.lay.disp[i]))
		}
	}
	if strings.Join(struck, "") != "她走到井边。" || strings.Join(green, "") != "她慢慢走到井边，\n停住了。\n天亮了。" {
		t.Fatalf("struck %q, green %q", struck, green)
	}
	gap, ok := e.InlineBlockGap("swap")
	if !ok || gap.W != 80 {
		t.Fatalf("room %+v %v", gap, ok)
	}
	ln := &e.lay.lines[e.lay.lineOf(e.lay.gaps["swap"])]
	if x := e.lay.x(ln, e.lay.gaps["swap"]+1) - e.lay.x(ln, e.lay.gaps["swap"]); x != 80 {
		t.Fatalf("the room is %v wide", x)
	}
	if d := e.lay.toDoc(e.lay.gaps["swap"] - 2); d != 6 {
		t.Fatalf("maps to %d", d)
	}
	if d := e.lay.toDisp(7, false); string(e.lay.disp[d]) != "里" {
		t.Fatalf("the text after shows at %d", d)
	}
	e.MoveTo(e.Doc.Len(), false)
	e.Insert("后来")
	if e.Doc.String() != "她走到井边。井里有光。\n雨停了。后来" {
		t.Fatalf("typed %q", e.Doc.String())
	}
	ok = e.AcceptInlineBlocks([]string{"swap", "end"}, func(d *Doc, start, end int) {
		d.AddRange(Range{Kind: "ai", Start: start, End: end, Tag: "deepseek/deepseek-flash", SplitOnEdit: true})
	})
	if !ok {
		t.Fatal("AcceptInlineBlocks returned false")
	}
	if e.Doc.String() != "她慢慢走到井边，\n停住了。井里有光。\n雨停了。后来\n天亮了。" {
		t.Fatalf("accepted %q", e.Doc.String())
	}
	if len(e.InlineBlocks()) != 0 {
		t.Fatalf("accepted blocks remained: %+v", e.InlineBlocks())
	}
	rs := e.Doc.Ranges()
	if len(rs) != 2 || rs[0].Kind != "ai" || e.Doc.Slice(rs[0].Start, rs[0].End) != "她慢慢走到井边，\n停住了。" ||
		e.Doc.Slice(rs[1].Start, rs[1].End) != "天亮了。" || rs[1].Tag != "deepseek/deepseek-flash" || e.Caret() != e.Doc.Len() {
		t.Fatalf("ranges %+v, caret %d", rs, e.Caret())
	}
	e.Undo()
	if e.Doc.String() != "她走到井边。井里有光。\n雨停了。后来" || len(e.Doc.Ranges()) != 0 || e.Caret() != 0 {
		t.Fatalf("undo %q %+v, caret %d", e.Doc.String(), e.Doc.Ranges(), e.Caret())
	}
	e.Redo()
	if e.Doc.String() != "她慢慢走到井边，\n停住了。井里有光。\n雨停了。后来\n天亮了。" || len(e.Doc.Ranges()) != 2 || e.Caret() != e.Doc.Len() {
		t.Fatalf("redo %q %+v, caret %d", e.Doc.String(), e.Doc.Ranges(), e.Caret())
	}
}

// A separate inline block shows below the words it would replace, and accepted replaces them.
func TestInlineBlockSeparateShowsBelow(t *testing.T) {
	e := New(NewDoc("旧的开头。"), Options{Prose: true})
	tt := newTester(e)
	e.SetInlineBlocks([]InlineBlock{{ID: "all", Start: 0, End: 5, Separate: true, Text: "雨下了一夜。\n她醒了。"}}, 60)
	tt.Frame()
	if got := string(e.lay.disp); got != "旧的开头。\n雨下了一夜。\n她醒了。\uFFFC" || e.lay.lines[1].y == e.lay.lines[0].y {
		t.Fatalf("shown %q", got)
	}
	e.AcceptInlineBlocks([]string{"all"}, func(d *Doc, start, end int) {
		d.AddRange(Range{Kind: "ai", Start: start, End: end, Tag: "m", SplitOnEdit: true})
	})
	if rs := e.Doc.Ranges(); e.Doc.String() != "雨下了一夜。\n她醒了。" || len(rs) != 1 || rs[0].Start != 0 || rs[0].End != e.Doc.Len() {
		t.Fatalf("accepted %q %+v", e.Doc.String(), rs)
	}
	e.Undo()
	if e.Doc.String() != "旧的开头。" {
		t.Fatalf("undo %q", e.Doc.String())
	}
}

// Editing inside an inline block's anchored span invalidates it, while editing outside shifts it.
// RejectInlineBlocks drops blocks cleanly.
func TestInlineBlockInvalidationAndReject(t *testing.T) {
	e := New(NewDoc("甲乙丙丁戊己"), Options{})
	e.SetInlineBlocks([]InlineBlock{
		{ID: "first", Start: 0, End: 2, Text: "新甲"},
		{ID: "second", Start: 4, End: 6, Text: "新己"},
		{ID: "stream", Start: 2, End: 4, Text: "流", Streaming: true},
	}, 40)
	// Edit inside "first" invalidates only "first", keeping "stream" (Streaming) and "second".
	e.Replace(0, 1, "改")
	if inv := e.InvalidatedInlineBlocks(); !slices.Equal(inv, []string{"first"}) {
		t.Fatalf("invalidated = %v", inv)
	}
	if inv := e.InvalidatedInlineBlocks(); len(inv) != 0 {
		t.Fatalf("invalidated not cleared: %v", inv)
	}
	blks := e.InlineBlocks()
	if len(blks) != 2 || blks[0].ID != "second" || blks[0].Start != 4 || blks[0].End != 6 || blks[1].ID != "stream" {
		t.Fatalf("remaining blocks = %+v", blks)
	}
	e.RejectInlineBlocks("stream")
	if blks = e.InlineBlocks(); len(blks) != 1 || blks[0].ID != "second" {
		t.Fatalf("after reject = %+v", blks)
	}
}

// A streaming inline block keeps its end in view while that was in view;
// revealed explicitly, its start comes into view.
func TestInlineBlockRevealAndFollow(t *testing.T) {
	e := New(NewDoc(strings.Repeat("雨下了一夜。\n", 40)), Options{Prose: true})
	tt := newTester(e)
	n := e.Doc.Len()
	e.SetInlineBlocks([]InlineBlock{{ID: "d", Start: n, End: n, Keep: true, Text: "她"}}, 60)
	tt.Frame()
	if _, ok := e.InlineBlockGap("d"); ok {
		t.Fatal("the end of a long text is in view")
	}
	e.RevealInlineBlock("d")
	tt.Frame()
	if _, ok := e.InlineBlockGap("d"); !ok {
		t.Fatal("not brought into view")
	}
	e.AppendInlineBlock("d", strings.Repeat("醒了。\n", 12))
	tt.Frame()
	if _, ok := e.InlineBlockGap("d"); !ok {
		t.Fatal("the end went out of view as it grew")
	}
	e.SetInlineBlocks([]InlineBlock{{ID: "d", Start: n, End: n, Keep: true, Text: "她"}}, 60)
	e.MoveTo(0, false)
	e.RevealInlineBlock("d")
	tt.Frame()
	if _, ok := e.InlineBlockGap("d"); !ok {
		t.Fatal("the caret took the view from the inline block asked for")
	}
}

// SplitOnEdit ranges shrink/split around inner edits while keeping outer ends intact.
func TestSplitOnEditRangeLetsGoOfEditedWords(t *testing.T) {
	d := NewDoc("雨下了一夜，她醒了。")
	d.AddRange(Range{Kind: "ai", Start: 0, End: 10, SplitOnEdit: true})
	d.replace(3, 5, []rune("整整一夜")) // "一夜" becomes "整整一夜"
	rs := d.Ranges()
	if len(rs) != 2 || d.Slice(rs[0].Start, rs[0].End) != "雨下了" || d.Slice(rs[1].Start, rs[1].End) != "，她醒了。" {
		t.Fatalf("split %+v %q", rs, d.String())
	}
	d.replace(0, 3, []rune("大雨"))
	if rs = d.Ranges(); len(rs) != 1 || d.Slice(rs[0].Start, rs[0].End) != "，她醒了。" {
		t.Fatalf("rewritten whole %+v", rs)
	}
	d.replace(d.Len(), d.Len(), []rune("后来"))
	if rs = d.Ranges(); len(rs) != 1 || d.Slice(rs[0].Start, rs[0].End) != "，她醒了。" {
		t.Fatalf("typing after %+v", rs)
	}
}

// With ghost text disabled, nothing asks the provider and any shown ghost drops.
// Caller-filtered RangeAt/RemoveRange hides ranges dynamically without deleting them.
func TestGhostDisabledAndFilteredRanges(t *testing.T) {
	const text = "她推开门。窗外下雨"
	e := New(NewDoc(text), Options{GhostProvider: testGhostProvider{}, GhostOnDemand: true})
	e.Doc.AddRange(Range{Kind: "ai", Start: 0, End: 5, Tag: "deepseek/deepseek-flash", SplitOnEdit: true})
	e.MoveTo(len([]rune(text)), false)
	tt := newTester(e)
	tt.Key(ui.Cmd, ui.KeyJ)
	deadline := time.Now().Add(2 * time.Second)
	for e.Ghost() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if e.Ghost() == "" {
		t.Fatal("no ghost text when asked")
	}
	on := pixels(tt)
	e.SetGhostDisabled(true)
	tt.Frame()
	if e.Ghost() != "" {
		t.Fatal("the ghost text stayed while disabled")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	time.Sleep(50 * time.Millisecond)
	tt.Frame()
	if e.Ghost() != "" || e.Suggesting() {
		t.Fatal("Cmd+J asked for ghost text while disabled")
	}
	plain := New(NewDoc(text), Options{GhostDisabled: true})
	plain.MoveTo(len([]rune(text)), false)
	if off := pixels(tt); off == on || off != pixels(newTester(plain)) {
		t.Fatal("with decorations suppressed, underline still painted")
	}
	e.MoveTo(2, false)
	if _, ok := e.RangeAt(e.Caret(), func(r Range) bool { return r.Kind != "ai" }); ok {
		t.Fatal("filtered RangeAt matched hidden kind")
	}
	if len(e.Doc.Ranges()) != 1 {
		t.Fatalf("range disappeared: %+v", e.Doc.Ranges())
	}
	e.SetGhostDisabled(false)
	if _, ok := e.RangeAt(e.Caret(), nil); !ok {
		t.Fatal("RangeAt missed range")
	}
}

func pixels(tt *ui.Tester) string {
	tt.Frame()
	img := tt.Image()
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			out = append(out, byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8))
		}
	}
	return string(out)
}

func TestGhostSurvivesRangeChanges(t *testing.T) {
	e := New(NewDoc("雨"), Options{})
	e.MoveTo(1, false)
	e.ghost.ghost, e.ghost.ghostAt, e.ghost.ghostVer = "停了。", 1, e.Doc.textVer
	e.Doc.AddRange(Range{Kind: "foreshadow", Start: 0, End: 1})
	if e.Ghost() != "停了。" {
		t.Fatal("range edit invalidated ghost")
	}
	e.Insert("又下")
	if e.Ghost() != "" {
		t.Fatal("text edit left ghost valid")
	}
}
