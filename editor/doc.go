// Package editor is a plain-text editor drawn with mygo's native UI:
// Chinese line breaking, input methods, edit-tracking ranges, layered
// decorations, completion candidates, inline ghost text, and inline diff blocks.
package editor

import (
	"maps"
	"slices"
)

// Range is a span of the text, in runes [Start, End), that moves with edits.
type Range struct {
	ID         int
	Kind       string
	Tag        string
	Start, End int
	// Orphaned tells that all the text the range covered was deleted.
	Orphaned bool
	// Quote is the text the range covered as it was made or loaded, which
	// tells what an orphaned range was.
	Quote string
	// SplitOnEdit controls inner-edit behavior: when true, edits strictly
	// inside [Start, End) split/trim the range around the edited span rather
	// than absorbing the edit.
	SplitOnEdit bool
	// Meta holds opaque caller metadata carried along with the range.
	Meta map[string]string
}

func cloneRange(r Range) Range {
	if r.Meta != nil {
		r.Meta = maps.Clone(r.Meta)
	}
	return r
}

func cloneRanges(rs []Range) []Range {
	if len(rs) == 0 {
		return nil
	}
	out := make([]Range, len(rs))
	for i, r := range rs {
		out[i] = cloneRange(r)
	}
	return out
}

// Doc is the plain text of a document and its tracked ranges. Offsets are rune indexes.
type Doc struct {
	text    []rune
	ranges  []Range
	nextID  int
	version int
	textVer int
}

// NewDoc returns a document holding s.
func NewDoc(s string) *Doc { return &Doc{text: []rune(normalize(s)), nextID: 1} }

func (d *Doc) Len() int              { return len(d.text) }
func (d *Doc) String() string        { return string(d.text) }
func (d *Doc) Version() int          { return d.version }
func (d *Doc) Slice(a, b int) string { return string(d.text[a:b]) }

// Ranges returns a deep copy of the tracked ranges.
func (d *Doc) Ranges() []Range { return cloneRanges(d.ranges) }

func (d *Doc) setRanges(r []Range) { d.ranges = cloneRanges(r) }

// AddRange attaches r to the document and returns the assigned range ID.
func (d *Doc) AddRange(r Range) int {
	a, b := d.span(r.Start, r.End)
	r = cloneRange(r)
	r.ID, r.Start, r.End, r.Orphaned, r.Quote = d.nextID, a, b, false, string(d.text[a:b])
	d.nextID++
	d.ranges = append(d.ranges, r)
	d.version++
	return r.ID
}

// EditRange updates the range of id via fn and reports whether it exists.
// Moving Start or End refreshes Quote and clears Orphaned.
func (d *Doc) EditRange(id int, fn func(r *Range)) bool {
	for i := range d.ranges {
		r := &d.ranges[i]
		if r.ID != id {
			continue
		}
		a, b := r.Start, r.End
		fn(r)
		r.ID = id
		if r.Start != a || r.End != b {
			r.Start, r.End = d.span(r.Start, r.End)
			r.Orphaned, r.Quote = false, string(d.text[r.Start:r.End])
		}
		d.version++
		return true
	}
	return false
}

// RemoveRange removes the range of id.
func (d *Doc) RemoveRange(id int) {
	n := len(d.ranges)
	d.ranges = slices.DeleteFunc(d.ranges, func(r Range) bool { return r.ID == id })
	if len(d.ranges) != n {
		d.version++
	}
}

// LoadRanges replaces the document's ranges with persisted ones, assigning fresh IDs.
func (d *Doc) LoadRanges(ranges []Range) {
	d.ranges = nil
	for _, r := range ranges {
		r = cloneRange(r)
		r.Start, r.End = clamp(r.Start, 0, len(d.text)), clamp(r.End, 0, len(d.text))
		r.End = max(r.End, r.Start)
		r.ID = d.nextID
		d.nextID++
		d.ranges = append(d.ranges, r)
	}
	d.version++
}

// Find returns the ranges where q occurs, without overlapping.
func (d *Doc) Find(q string) [][2]int {
	k := []rune(q)
	var out [][2]int
	if len(k) == 0 {
		return nil
	}
	for i := 0; i+len(k) <= len(d.text); {
		if slices.Equal(d.text[i:i+len(k)], k) {
			out = append(out, [2]int{i, i + len(k)})
			i += len(k)
			continue
		}
		i++
	}
	return out
}

// ReplaceAll replaces every q with s, moving ranges with the text as an edit
// would, and returns how many were replaced. It operates outside undo history;
// Editor.ReplaceAll records a single undoable step.
func (d *Doc) ReplaceAll(q, s string) int {
	found := d.Find(q)
	ins := []rune(s)
	for i := len(found) - 1; i >= 0; i-- {
		d.replace(found[i][0], found[i][1], ins)
	}
	return len(found)
}

// replace replaces runes [a, b) with ins, moving tracked ranges with the text.
func (d *Doc) replace(a, b int, ins []rune) {
	d.text = slices.Concat(d.text[:a:a], ins, d.text[b:])
	n := len(ins)
	var split []Range
	drop := map[int]bool{}
	for i := range d.ranges {
		r := &d.ranges[i]
		wasEmpty := r.End <= r.Start
		if r.SplitOnEdit && !wasEmpty && a < r.End && b > r.Start {
			delta := n - (b - a)
			before, after := r.Start < a, b < r.End
			switch {
			case before && after:
				split = append(split, Range{
					Kind: r.Kind, Tag: r.Tag, Start: a + n, End: r.End + delta,
					SplitOnEdit: true, Meta: maps.Clone(r.Meta),
				})
				r.End = a
			case before:
				r.End = a
			case after:
				r.Start, r.End = a+n, r.End+delta
			default:
				drop[r.ID] = true
			}
			continue
		}
		if r.Start == a && r.End == b && !wasEmpty && n > 0 {
			r.End = a + n
			continue
		}
		// Start stays after text inserted at Start, and End before text
		// inserted at End, so typing at range edges does not grow the range.
		r.Start = mapPos(r.Start, a, b, n, true)
		r.End = mapPos(r.End, a, b, n, false)
		if r.End <= r.Start {
			r.End = r.Start
			if !wasEmpty {
				r.Orphaned = true
			}
		}
	}
	d.ranges = slices.DeleteFunc(d.ranges, func(r Range) bool { return drop[r.ID] })
	for _, r := range split {
		r.ID = d.nextID
		d.nextID++
		d.ranges = append(d.ranges, r)
	}
	d.version++
	if a != b || len(ins) != 0 {
		d.textVer++
	}
}

// mapPos maps offset p across the replacement of [a, b) by n runes; right
// biases it after text inserted at it or replacing it.
func mapPos(p, a, b, n int, right bool) int {
	switch {
	case p < a:
		return p
	case p > b:
		return p + n - (b - a)
	case right:
		return a + n
	default:
		return a
	}
}

// normalize turns the line breaks of other systems into \n, and drops
// control characters and the internal gap placeholder rune.
func normalize(s string) string {
	out := make([]rune, 0, len(s))
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == '\r' {
			if i+1 < len(rs) && rs[i+1] == '\n' {
				continue
			}
			r = '\n'
		}
		if r == '\t' {
			r = ' '
		}
		if r < 0x20 && r != '\n' || r == gapRune {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func (d *Doc) span(a, b int) (int, int) {
	return clamp(min(a, b), 0, d.Len()), clamp(max(a, b), 0, d.Len())
}
