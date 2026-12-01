package editor

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// InlineBlock is a transient inline diff/review block rendered within or below
// document text without mutating Doc until accepted. Text is displayed after
// [Start, End), which is struck through unless Keep is true. Separate displays
// Text on its own paragraph below [Start, End).
type InlineBlock struct {
	ID        string
	Start     int
	End       int
	Keep      bool
	Separate  bool
	Text      string
	Streaming bool
}

// gapRune reserves horizontal space after an InlineBlock for host action widgets
// without drawing a glyph.
const gapRune = '￼'

func (e *Editor) ReadOnly() bool { return e.opts.ReadOnly }

// SetInlineBlocks replaces the active inline blocks, reserving trailingGap DIPs
// after each block's text. A streaming block whose text grows while its gap is
// in view keeps its end scrolled into view.
func (e *Editor) SetInlineBlocks(blocks []InlineBlock, trailingGap float32) {
	blocks = slices.Clone(blocks)
	for i := range blocks {
		blocks[i] = e.normalizeBlock(blocks[i])
	}
	if trailingGap != e.gap {
		e.gap, e.shapes = trailingGap, nil
		e.blockVer++
	}
	if slices.Equal(blocks, e.blocks) {
		return
	}
	for _, b := range blocks {
		if old := slices.IndexFunc(e.blocks, func(q InlineBlock) bool { return q.ID == b.ID }); old >= 0 && len(b.Text) > len(e.blocks[old].Text) {
			if _, seen := e.InlineBlockGap(b.ID); seen {
				e.follow = b.ID
			}
		}
	}
	e.blocks = blocks
	e.blockVer++
}

// InlineBlocks returns a copy of the active inline blocks.
func (e *Editor) InlineBlocks() []InlineBlock { return slices.Clone(e.blocks) }

// AppendInlineBlock appends delta to an existing inline block's Text, keeping its
// trailing gap in view if it was visible before appending.
func (e *Editor) AppendInlineBlock(id, delta string) bool {
	idx := slices.IndexFunc(e.blocks, func(b InlineBlock) bool { return b.ID == id })
	if idx < 0 {
		return false
	}
	_, seen := e.InlineBlockGap(id)
	prevLen := len(e.blocks[idx].Text)
	e.blocks[idx].Text = singleParagraphs(e.blocks[idx].Text + delta)
	if len(e.blocks[idx].Text) > prevLen && seen {
		e.follow = id
	}
	e.blockVer++
	return true
}

// InlineBlockGap returns the trailing gap rect after block id's text in element
// coordinates. ok is false before paint, if id is absent, or while scrolled out.
func (e *Editor) InlineBlockGap(id string) (r ui.Rect, ok bool) {
	l, ready := e.geometry()
	if !ready {
		return ui.Rect{}, false
	}
	d, found := l.gaps[id]
	if !found {
		return ui.Rect{}, false
	}
	ln := &l.lines[l.lineOf(d)]
	y := ln.y - e.scrollY
	if y < 0 || y+l.lineH > e.height {
		return ui.Rect{}, false
	}
	return ui.Rect{X: l.left + l.x(ln, d), Y: y, W: e.gap, H: l.lineH}, true
}

// RevealInlineBlock scrolls the start of block id's text into view.
func (e *Editor) RevealInlineBlock(id string) { e.show = id }

// RejectInlineBlocks removes the inline blocks with the given IDs.
func (e *Editor) RejectInlineBlocks(ids ...string) {
	if len(ids) == 0 || len(e.blocks) == 0 {
		return
	}
	n := len(e.blocks)
	e.blocks = slices.DeleteFunc(e.blocks, func(b InlineBlock) bool {
		return slices.Contains(ids, b.ID)
	})
	if len(e.blocks) != n {
		e.blockVer++
	}
}

// InvalidatedInlineBlocks returns and clears the IDs of non-streaming blocks
// invalidated by document edits since the last call.
func (e *Editor) InvalidatedInlineBlocks() []string {
	if len(e.invalidatedBlocks) == 0 {
		return nil
	}
	out := slices.Clone(e.invalidatedBlocks)
	e.invalidatedBlocks = nil
	return out
}

// AcceptInlineBlocks atomically applies the active inline blocks matching ids as
// a single undoable step, removing them from active blocks and calling onAccept
// for each inserted non-newline span [start, end) before finalizing the undo step.
// Overlapping blocks after an earlier one are skipped.
func (e *Editor) AcceptInlineBlocks(ids []string, onAccept func(d *Doc, start, end int)) bool {
	if len(ids) == 0 || len(e.blocks) == 0 {
		return false
	}
	var matching []InlineBlock
	for _, b := range e.blocks {
		if slices.Contains(ids, b.ID) {
			matching = append(matching, b)
		}
	}
	if len(matching) == 0 {
		return false
	}
	slices.SortStableFunc(matching, func(p, q InlineBlock) int { return p.Start - q.Start })
	var took []InlineBlock
	end := -1
	for _, b := range matching {
		b = e.normalizeBlock(b)
		if b.Keep {
			b.Start = b.End
		}
		if b.Start < end {
			continue
		}
		took = append(took, b)
		end = b.End
	}
	if len(took) == 0 {
		return false
	}
	e.DismissGhost()
	// Remove accepted blocks first so updateBlocksOnEdit shifts only remaining blocks.
	acceptedIDs := make([]string, 0, len(took))
	for _, b := range took {
		acceptedIDs = append(acceptedIDs, b.ID)
	}
	e.RejectInlineBlocks(acceptedIDs...)

	steps := len(e.undo)
	for i := len(took) - 1; i >= 0; i-- {
		b := took[i]
		e.replaceRange(b.Start, b.End, b.Text, false)
		if len(e.undo) > steps+1 {
			e.undo[len(e.undo)-1].joined = true
		}
	}
	if len(e.undo) == steps {
		return false
	}
	shift, caret := 0, 0
	for _, b := range took {
		at := b.Start + shift
		from, to := words(normalize(b.Text))
		if to > from && onAccept != nil {
			onAccept(e.Doc, at+from, at+to)
		}
		caret = at + to
		shift += len([]rune(normalize(b.Text))) - (b.End - b.Start)
	}
	e.undo[steps].caretBefore, e.undo[steps].anchorBefore = took[0].Start, took[0].Start
	e.undo[len(e.undo)-1].rangesAfter, e.undo[len(e.undo)-1].caretAfter = e.Doc.Ranges(), caret
	e.caret, e.anchor, e.reveal = caret, caret, true
	e.compOpen = false
	return true
}

func (e *Editor) updateBlocksOnEdit(a, b, n int) {
	if len(e.blocks) == 0 {
		return
	}
	kept := e.blocks[:0]
	changed := false
	for _, blk := range e.blocks {
		if !blk.Streaming && !blk.Keep && blk.End > blk.Start && a < blk.End && b > blk.Start {
			e.invalidatedBlocks = append(e.invalidatedBlocks, blk.ID)
			changed = true
			continue
		}
		start, end := blk.Start, blk.End
		if blk.Keep && blk.Start == blk.End {
			pos := mapPos(blk.Start, a, b, n, true)
			blk.Start, blk.End = pos, pos
		} else {
			blk.Start = mapPos(blk.Start, a, b, n, true)
			blk.End = mapPos(blk.End, a, b, n, false)
			if blk.End < blk.Start {
				blk.End = blk.Start
			}
		}
		if blk.Start != start || blk.End != end {
			changed = true
		}
		kept = append(kept, blk)
	}
	e.blocks = kept
	if changed {
		e.blockVer++
	}
}

// words returns the rune bounds of s excluding leading/trailing newlines.
func words(s string) (from, to int) {
	r := []rune(s)
	from, to = 0, len(r)
	for from < to && r[from] == '\n' {
		from++
	}
	for to > from && r[to-1] == '\n' {
		to--
	}
	return from, to
}

// singleParagraphs collapses multiple consecutive newlines into one while keeping
// a single leading newline when present.
func singleParagraphs(s string) string {
	var out []rune
	r := []rune(normalize(s))
	if len(r) > 0 && r[0] == '\n' {
		out = append(out, '\n')
	}
	for _, c := range r {
		if c == '\n' && (len(out) == 0 || out[len(out)-1] == '\n') {
			continue
		}
		out = append(out, c)
	}
	for len(out) > 1 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return string(out)
}

func (e *Editor) normalizeBlock(b InlineBlock) InlineBlock {
	b.Start, b.End = e.Doc.span(b.Start, b.End)
	b.Text = singleParagraphs(b.Text)
	return b
}
