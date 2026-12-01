package editor

import (
	"slices"
	"time"

	"github.com/go-text/typesetting/segmenter"
)

// typingMerge is how close keystrokes must come to undo together.
const typingMerge = time.Second

// replaceRange replaces [a, b) with s as one undoable step and puts the
// caret after it. typing merges the step into the last one while typing.
func (e *Editor) replaceRange(a, b int, s string, typing bool) {
	a, b = e.Doc.span(a, b)
	ins := []rune(normalize(s))
	if a == b && len(ins) == 0 {
		return
	}
	now := time.Now()
	rangesBefore := e.Doc.Ranges()
	removed := slices.Clone(e.Doc.text[a:b])
	e.Doc.replace(a, b, ins)
	e.updateBlocksOnEdit(a, b, len(ins))
	step := undoStep{
		at: a, removed: removed, inserted: ins,
		caretBefore: e.caret, anchorBefore: e.anchor, caretAfter: a + len(ins),
		rangesBefore: rangesBefore, rangesAfter: e.Doc.Ranges(), typing: typing, when: now,
	}
	if last := len(e.undo) - 1; typing && last >= 0 && e.undo[last].typing &&
		len(removed) == 0 && len(e.undo[last].removed) == 0 &&
		e.undo[last].caretAfter == a && now.Sub(e.undo[last].when) < typingMerge {
		u := &e.undo[last]
		u.inserted = append(u.inserted, ins...)
		u.caretAfter, u.rangesAfter, u.when = step.caretAfter, step.rangesAfter, now
	} else {
		e.undo = append(e.undo, step)
	}
	e.redo = nil
	e.caret, e.anchor = step.caretAfter, step.caretAfter
	e.edited()
}

// edited follows a change of the text.
func (e *Editor) edited() {
	e.hasGoal, e.reveal = false, true
	e.lastEdit = time.Now()
	e.ghost.ghost = ""
	e.ghost.cancel()
}

// Insert types s at the caret, replacing the selection.
func (e *Editor) Insert(s string) {
	a, b := e.Selection()
	e.replaceRange(a, b, s, true)
	e.updateCompletion()
}

// Undo and Redo take back the last edit, and put it back; steps joined
// go together.
func (e *Editor) Undo() {
	for len(e.undo) > 0 {
		u := e.undo[len(e.undo)-1]
		e.undo = e.undo[:len(e.undo)-1]
		e.Doc.replace(u.at, u.at+len(u.inserted), u.removed)
		e.Doc.setRanges(u.rangesBefore)
		e.redo = append(e.redo, u)
		e.caret, e.anchor = u.caretBefore, u.anchorBefore
		if !u.joined {
			break
		}
	}
	e.clampCaret()
	e.edited()
	e.compOpen = false
}

func (e *Editor) Redo() {
	for first := true; len(e.redo) > 0; first = false {
		u := e.redo[len(e.redo)-1]
		if !first && !u.joined {
			break
		}
		e.redo = e.redo[:len(e.redo)-1]
		e.Doc.replace(u.at, u.at+len(u.removed), u.inserted)
		e.Doc.setRanges(u.rangesAfter)
		u.typing = false
		e.undo = append(e.undo, u)
		e.caret, e.anchor = u.caretAfter, u.caretAfter
	}
	e.clampCaret()
	e.edited()
	e.compOpen = false
}

// CanUndo and CanRedo report whether there is a step to take back, or to
// put back.
func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }

func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }

// Replace replaces runes [a, b) with s as one undoable step.
func (e *Editor) Replace(a, b int, s string) {
	e.replaceRange(a, b, s, false)
	e.compOpen = false
}

// ReplaceAll replaces every q with s as one undoable step, ranges moving
// with the text around each, and returns how many it replaced.
func (e *Editor) ReplaceAll(q, s string) int {
	found := e.Doc.Find(q)
	for i := len(found) - 1; i >= 0; i-- {
		n := len(e.undo)
		e.replaceRange(found[i][0], found[i][1], s, false)
		if i < len(found)-1 && len(e.undo) > n {
			e.undo[len(e.undo)-1].joined = true
		}
	}
	e.compOpen = false
	return len(found)
}

// Select selects runes [a, b), scrolling them into view.
func (e *Editor) Select(a, b int) {
	n := e.Doc.Len()
	e.anchor, e.caret = clamp(a, 0, n), clamp(b, 0, n)
	e.hasGoal, e.reveal, e.compOpen = false, true, false
}

func (e *Editor) LastEdit() time.Time { return e.lastEdit }

func (e *Editor) clampCaret() {
	n := e.Doc.Len()
	e.caret, e.anchor = clamp(e.caret, 0, n), clamp(e.anchor, 0, n)
}

func (e *Editor) backspace() {
	a, b := e.Selection()
	if a == b {
		if a == 0 {
			return
		}
		a, b = e.graphemeSpan(a - 1)
	}
	e.replaceRange(a, b, "", false)
	e.updateCompletion()
}

func (e *Editor) deleteForward() {
	a, b := e.Selection()
	if a == b {
		if b >= e.Doc.Len() {
			return
		}
		a, b = e.graphemeSpan(b)
	}
	e.replaceRange(a, b, "", false)
	e.compOpen = false
}

// deleteWord deletes the selection, or else back (forward when ahead) to
// where word navigation would go. At a paragraph's edge it takes only
// the line break, as a plain Backspace (Delete) does.
func (e *Editor) deleteWord(ahead bool) {
	a, b := e.Selection()
	switch {
	case a != b:
	case ahead && b < e.Doc.Len() && e.Doc.text[b] == '\n', !ahead && a > 0 && e.Doc.text[a-1] == '\n':
		if ahead {
			b++
		} else {
			a--
		}
	case ahead:
		b = e.wordRight()
	default:
		a = e.wordLeft()
	}
	if a == b {
		return
	}
	e.replaceRange(a, b, "", false)
	e.compOpen = false
}

// MoveTo moves the caret to i, extending the selection when extend.
func (e *Editor) MoveTo(i int, extend bool) {
	e.caret = clamp(i, 0, e.Doc.Len())
	if !extend {
		e.anchor = e.caret
	}
	e.hasGoal, e.reveal, e.compOpen = false, true, false
}

func (e *Editor) SelectAll() {
	e.anchor, e.caret = 0, e.Doc.Len()
	e.compOpen = false
}

func (e *Editor) SelectedText() string {
	a, b := e.Selection()
	return e.Doc.Slice(a, b)
}

// wordAt returns the run of runes of one class around i.
func (e *Editor) wordAt(i int) (int, int) {
	r := e.Doc.text
	if len(r) == 0 {
		return 0, 0
	}
	i = clamp(i, 0, len(r)-1)
	if r[i] == '\n' && i > 0 {
		i--
	}
	cls := runeClass(r[i])
	a, b := i, i+1
	for a > 0 && r[a-1] != '\n' && runeClass(r[a-1]) == cls {
		a--
	}
	for b < len(r) && r[b] != '\n' && runeClass(r[b]) == cls {
		b++
	}
	a, _ = e.graphemeSpan(a)
	_, b = e.graphemeSpan(b - 1)
	return a, b
}

// graphemeSpan returns the cluster containing rune i, segmenting only its paragraph.
// Newlines are single clusters, including at paragraph and document edges.
func (e *Editor) graphemeSpan(i int) (int, int) {
	r := e.Doc.text
	if i < 0 {
		return 0, 0
	}
	if i >= len(r) {
		return len(r), len(r)
	}
	if r[i] == '\n' {
		return i, i + 1
	}
	a, b := e.paragraphAt(i)
	var seg segmenter.Segmenter
	seg.Init(r[a:b])
	it := seg.GraphemeIterator()
	for it.Next() {
		g := it.Grapheme()
		start, end := a+g.Offset, a+g.Offset+len(g.Text)
		if i < end {
			return start, end
		}
	}
	return b, b
}

// paragraphAt returns the paragraph around i, without its line break.
func (e *Editor) paragraphAt(i int) (int, int) {
	r := e.Doc.text
	a, b := clamp(i, 0, len(r)), clamp(i, 0, len(r))
	for a > 0 && r[a-1] != '\n' {
		a--
	}
	for b < len(r) && r[b] != '\n' {
		b++
	}
	return a, b
}

// acceptGhost inserts the shown ghost text as one undoable step and notifies
// OnAcceptGhost so the caller can attach a Range atomically.
func (e *Editor) acceptGhost() bool {
	if !e.ghost.valid(e) {
		return false
	}
	s, at := e.ghost.ghost, e.caret
	e.replaceRange(at, at, s, false)
	n := len([]rune(s))
	if e.opts.OnAcceptGhost != nil && n > 0 {
		e.opts.OnAcceptGhost(e.Doc, at, at+n)
		e.undo[len(e.undo)-1].rangesAfter = e.Doc.Ranges()
	}
	return true
}

// AddRange attaches r to Doc as one undoable step and returns its ID.
func (e *Editor) AddRange(r Range) int {
	before := e.Doc.Ranges()
	id := e.Doc.AddRange(r)
	e.pushRangeStep(before).at = r.Start
	return id
}

// RemoveRange removes the range with id as one undoable step and reports whether it existed.
func (e *Editor) RemoveRange(id int) bool {
	before := e.Doc.Ranges()
	if !slices.ContainsFunc(before, func(r Range) bool { return r.ID == id }) {
		return false
	}
	e.Doc.RemoveRange(id)
	e.pushRangeStep(before)
	return true
}

// RangeSelection attaches r covering the current non-empty selection as one
// undoable step, returning its ID and whether a selection existed.
func (e *Editor) RangeSelection(r Range) (int, bool) {
	a, b := e.Selection()
	if a == b {
		return 0, false
	}
	r.Start, r.End = a, b
	return e.AddRange(r), true
}

// RangeAt returns the innermost non-empty range containing pos for which match
// returns true (or any non-empty range if match is nil).
func (e *Editor) RangeAt(pos int, match func(Range) bool) (Range, bool) {
	var best Range
	size := -1
	for _, r := range e.Doc.ranges {
		if r.Start <= pos && pos <= r.End && r.End > r.Start && (match == nil || match(r)) {
			if size < 0 || r.End-r.Start < size {
				best, size = cloneRange(r), r.End-r.Start
			}
		}
	}
	return best, size >= 0
}

// updateCompletion offers the items matching what was just typed.
func (e *Editor) updateCompletion() {
	e.compOpen = false
	if e.caret != e.anchor || len(e.opts.Completions) == 0 {
		return
	}
	c, k := candidates(e.Doc.text[:e.caret], e.opts.Completions)
	if len(c) == 0 {
		return
	}
	e.comp, e.compTyped, e.compSel, e.compOpen = c, k, 0, true
}

func (e *Editor) acceptCompletion() bool {
	if !e.compOpen || e.compSel >= len(e.comp) {
		return false
	}
	rest := []rune(e.comp[e.compSel].Label)[e.compTyped:]
	e.compOpen = false
	e.replaceRange(e.caret, e.caret, string(rest), false)
	return true
}

func (e *Editor) pushRangeStep(before []Range) *undoStep {
	e.undo = append(e.undo, undoStep{
		at: e.caret, caretBefore: e.caret, anchorBefore: e.anchor, caretAfter: e.caret,
		rangesBefore: before, rangesAfter: e.Doc.Ranges(), when: time.Now(),
	})
	e.redo = nil
	return &e.undo[len(e.undo)-1]
}
