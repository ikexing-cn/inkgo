package editor

import (
	"slices"
	"sort"

	"github.com/egoist/mygo/ui"
)

// DecoStyle selects how a Decoration renders in the editor.
type DecoStyle uint8

const (
	DecoHighlight DecoStyle = iota + 1 // rounded pill highlight behind glyphs
	DecoShade                          // full line-height background shade
	DecoUnderlineSolid
	DecoUnderlineDashed
	DecoUnderlineDotted
	DecoStrikethrough
)

// DecoTone selects a theme-reactive fallback color when Decoration.Color.A == 0.
type DecoTone uint8

const (
	DecoToneDefault DecoTone = iota
	DecoToneMuted            // TextMuted @ 0.75
	DecoToneSubtle           // TextMuted @ 0.30
	DecoToneText             // Text @ 0.55
	DecoToneWarning          // Warning
)

// Decoration is a display-only visual span with optional hover and click behavior.
type Decoration struct {
	ID         string
	Start, End int
	Style      DecoStyle
	Color      ui.Color
	Tone       DecoTone
	Layer      int
	Exclusive  bool
	HoverOnly  bool
	Hoverable  bool
	Tooltip    string
	Cursor     ui.Cursor
	OnClick    func()
}

// PatternDecoration matches every literal occurrence of Pattern in the document.
type PatternDecoration struct {
	Pattern   string
	Style     DecoStyle
	Color     ui.Color
	Tone      DecoTone
	Layer     int
	HoverOnly bool
	Tooltip   string
	Cursor    ui.Cursor
	OnClick   func()
}

type patternSpan struct {
	a, b int
	rule int
}

type patternBox struct {
	span      patternSpan
	x0, x1, y float32
}

type decoLayers struct {
	selectionPriority, selection bool
	blocks                       []InlineBlock
	aboveSel                     []Decoration // Exclusive, Layer > 0
	belowSel                     []Decoration // Exclusive, Layer <= 0
	resolved                     []Decoration // combined aboveSel + belowSel cached once per rebuild
	patterns                     []patternSpan
}

type decoCacheKey struct {
	text, blocks, deco, patterns int
	a, b                         int
	selectionPriority            bool
}

type decoCache struct {
	key    decoCacheKey
	valid  bool
	layers decoLayers
}

func sameDeco(a, b Decoration) bool {
	return a.ID == b.ID && a.Start == b.Start && a.End == b.End && a.Style == b.Style &&
		a.Color == b.Color && a.Tone == b.Tone && a.Layer == b.Layer &&
		a.Exclusive == b.Exclusive && a.HoverOnly == b.HoverOnly && a.Hoverable == b.Hoverable &&
		a.Tooltip == b.Tooltip && a.Cursor == b.Cursor && (a.OnClick != nil) == (b.OnClick != nil)
}

func sameDecos(a, b []Decoration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameDeco(a[i], b[i]) {
			return false
		}
	}
	return true
}

func samePattern(a, b PatternDecoration) bool {
	return a.Pattern == b.Pattern && a.Style == b.Style && a.Color == b.Color &&
		a.Tone == b.Tone && a.Layer == b.Layer && a.HoverOnly == b.HoverOnly &&
		a.Tooltip == b.Tooltip && a.Cursor == b.Cursor && (a.OnClick != nil) == (b.OnClick != nil)
}

func samePatterns(a, b []PatternDecoration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !samePattern(a[i], b[i]) {
			return false
		}
	}
	return true
}

// SetDecorations replaces the decorations stored under layer. Layers holding
// only non-exclusive decorations (e.g. "shade") paint directly without
// invalidating cached priority layers or layout.
func (e *Editor) SetDecorations(layer string, decos []Decoration) {
	if e.exclusiveLayers == nil {
		e.exclusiveLayers = map[string][]Decoration{}
	}
	if e.overlayLayers == nil {
		e.overlayLayers = map[string][]Decoration{}
	}
	var excl, over []Decoration
	for _, d := range decos {
		if d.Exclusive {
			excl = append(excl, d)
		} else {
			over = append(over, d)
		}
	}
	if len(over) == 0 {
		delete(e.overlayLayers, layer)
		e.overlayOrder = slices.DeleteFunc(e.overlayOrder, func(s string) bool { return s == layer })
	} else {
		e.overlayLayers[layer] = over
		if !slices.Contains(e.overlayOrder, layer) {
			e.overlayOrder = append(e.overlayOrder, layer)
			slices.Sort(e.overlayOrder)
		}
	}
	prev := e.exclusiveLayers[layer]
	if !sameDecos(prev, excl) {
		if len(excl) == 0 {
			delete(e.exclusiveLayers, layer)
			e.exclusiveOrder = slices.DeleteFunc(e.exclusiveOrder, func(s string) bool { return s == layer })
		} else {
			e.exclusiveLayers[layer] = excl
			if !slices.Contains(e.exclusiveOrder, layer) {
				e.exclusiveOrder = append(e.exclusiveOrder, layer)
				slices.Sort(e.exclusiveOrder)
			}
		}
		e.decoVer++
	}
}

// SetPatternDecorations replaces literal pattern decorations matched against
// the document text. Matching and box caches rebuild lazily on text/layout changes.
func (e *Editor) SetPatternDecorations(rules []PatternDecoration) {
	if samePatterns(e.patternRules, rules) {
		// Still refresh OnClick closures if callers rebuilt identical rules with fresh guards.
		if len(rules) > 0 {
			e.patternRules = slices.Clone(rules)
		}
		return
	}
	e.patternRules = slices.Clone(rules)
	e.patternRev++
	e.patternTextVer = -1
	e.patternBoxes = nil
}

// SetSelectionPriority gives active selection first whole-span exclusion priority
// over overlapping InlineBlocks.
func (e *Editor) SetSelectionPriority(on bool) {
	if e.selectionPriority != on {
		e.selectionPriority = on
		e.blockVer++
	}
}

// HoveredDecoration returns the currently hovered Hoverable decoration, if any.
func (e *Editor) HoveredDecoration() (Decoration, bool) {
	if e.decoHover.End > e.decoHover.Start {
		return e.decoHover, true
	}
	return Decoration{}, false
}

func (e *Editor) resolvedDecorations() []Decoration {
	return e.decoLayers().resolved
}

func (e *Editor) decoLayers() decoLayers {
	a, b := e.Selection()
	key := decoCacheKey{e.Doc.textVer, e.blockVer, e.decoVer, e.patternRev, a, b, e.selectionPriority}
	if e.decoCache.valid && e.decoCache.key == key {
		return e.decoCache.layers
	}
	out := decoLayers{selection: a != b}
	occupied := newSpanIndex(e.Doc.Len())
	if e.selectionPriority {
		out.selectionPriority = occupied.keep(a, b)
	}
	for _, blk := range e.blocks {
		if blk.Keep || occupied.keep(blk.Start, blk.End) {
			out.blocks = append(out.blocks, blk)
		}
	}

	var above, below []Decoration
	for _, layer := range e.exclusiveOrder {
		for _, d := range e.exclusiveLayers[layer] {
			if d.Layer > 0 {
				above = append(above, d)
			} else {
				below = append(below, d)
			}
		}
	}
	slices.SortStableFunc(above, func(x, y Decoration) int { return y.Layer - x.Layer })
	for _, d := range above {
		if occupied.keep(d.Start, d.End) {
			out.aboveSel = append(out.aboveSel, d)
		}
	}

	// Live selection paints independently, reserving space for lower-priority layers.
	occupied.add(a, b)

	slices.SortStableFunc(below, func(x, y Decoration) int { return y.Layer - x.Layer })
	for _, d := range below {
		if occupied.keep(d.Start, d.End) {
			out.belowSel = append(out.belowSel, d)
		}
	}

	e.rebuildPatterns()
	for _, ps := range e.patternSpans {
		if occupied.keep(ps.a, ps.b) {
			out.patterns = append(out.patterns, ps)
		}
	}
	slices.SortStableFunc(out.patterns, func(x, y patternSpan) int { return x.a - y.a })

	if len(out.aboveSel) == 0 {
		out.resolved = out.belowSel
	} else if len(out.belowSel) == 0 {
		out.resolved = out.aboveSel
	} else {
		out.resolved = make([]Decoration, 0, len(out.aboveSel)+len(out.belowSel))
		out.resolved = append(out.resolved, out.aboveSel...)
		out.resolved = append(out.resolved, out.belowSel...)
	}

	e.decoCache = decoCache{key: key, valid: true, layers: out}
	e.patternBoxes = nil
	return out
}

func (e *Editor) rebuildPatterns() {
	if e.patternTextVer == e.Doc.textVer {
		return
	}
	e.patternTextVer, e.patternSpans = e.Doc.textVer, e.patternSpans[:0]
	e.patternBoxes = nil
	for idx, rule := range e.patternRules {
		r := []rune(rule.Pattern)
		if len(r) == 0 {
			continue
		}
		for at := 0; at+len(r) <= e.Doc.Len(); at++ {
			if !slices.Equal(e.Doc.text[at:at+len(r)], r) {
				continue
			}
			e.patternSpans = append(e.patternSpans, patternSpan{at, at + len(r), idx})
			at += len(r) - 1
		}
	}
}

func (e *Editor) patternRanges() []patternSpan { return e.decoLayers().patterns }

func (e *Editor) visiblePatterns(top, bottom float32, fn func(patternBox)) {
	visible := e.patternRanges()
	if e.patternBoxes == nil || e.patternLayout != e.layoutVer {
		e.patternBoxes = make([]patternBox, 0, len(visible))
		e.patternLayout = e.layoutVer
		l := &e.lay
		for _, ps := range visible {
			l.eachVisible(l.toDisp(ps.a, true), l.toDisp(ps.b, false), -1, l.height, func(x0, x1, y float32) {
				e.patternBoxes = append(e.patternBoxes, patternBox{ps, x0, x1, y})
			})
		}
		slices.SortStableFunc(e.patternBoxes, func(a, b patternBox) int {
			if a.y < b.y {
				return -1
			}
			if a.y > b.y {
				return 1
			}
			return a.span.a - b.span.a
		})
	}
	i := sort.Search(len(e.patternBoxes), func(i int) bool { return e.patternBoxes[i].y >= top })
	for ; i < len(e.patternBoxes) && e.patternBoxes[i].y <= bottom; i++ {
		fn(e.patternBoxes[i])
	}
}

func (e *Editor) patternSpanAt(x, y float32) (patternSpan, bool) {
	e.ensureLayout()
	l := &e.lay
	var hit patternSpan
	found := false
	y += e.scrollY
	e.visiblePatterns(y-l.lineH, y, func(box patternBox) {
		if !found && x >= l.left+box.x0 && x < l.left+box.x1 && y < box.y+l.lineH {
			hit = box.span
			found = true
		}
	})
	return hit, found
}

func (e *Editor) decorationAt(x, y float32) (Decoration, bool) {
	l, ok := e.geometry()
	if !ok {
		return Decoration{}, false
	}
	y += e.scrollY
	ln := &l.lines[l.lineAt(y)]
	hit := func(a, b int) bool {
		from, to := max(l.toDisp(a, true), ln.start), min(l.toDisp(b, false), ln.end)
		if from >= to || y < ln.y || y >= ln.y+l.lineH {
			return false
		}
		if ln.sh.first != nil {
			return x >= l.left+l.x(ln, from) && x < l.left+l.x(ln, to)
		}
		okHit := false
		l.ranges(from, to, func(x0, x1, row float32) {
			if row == ln.y && x >= l.left+x0 && x < l.left+x1 {
				okHit = true
			}
		})
		return okHit
	}
	for _, d := range e.resolvedDecorations() {
		if d.End > d.Start && d.Hoverable && hit(d.Start, d.End) {
			return d, true
		}
	}
	return Decoration{}, false
}

// spanIndex is an occupancy tree over rune positions. Priority insertion and
// whole-span intersection take O(log n); adjacent intervals do not overlap.
// Node states are empty (0), mixed (1), and wholly occupied (2).
type spanIndex struct {
	n    int
	tree []uint8
}

func newSpanIndex(n int) spanIndex { return spanIndex{n: n, tree: make([]uint8, 4*n+4)} }
func (s spanIndex) keep(a, b int) bool {
	a, b = max(0, a), min(s.n, b)
	if b <= a || s.overlaps(1, 0, s.n, a, b) {
		return false
	}
	s.fill(1, 0, s.n, a, b)
	return true
}
func (s spanIndex) add(a, b int) {
	a, b = max(0, a), min(s.n, b)
	if b > a {
		s.fill(1, 0, s.n, a, b)
	}
}
func (s spanIndex) overlaps(node, lo, hi, a, b int) bool {
	if b <= lo || hi <= a || s.tree[node] == 0 {
		return false
	}
	if s.tree[node] == 2 || (a <= lo && hi <= b) {
		return true
	}
	mid := (lo + hi) / 2
	return s.overlaps(node*2, lo, mid, a, b) || s.overlaps(node*2+1, mid, hi, a, b)
}
func (s spanIndex) fill(node, lo, hi, a, b int) {
	if b <= lo || hi <= a || s.tree[node] == 2 {
		return
	}
	if a <= lo && hi <= b {
		s.tree[node] = 2
		return
	}
	mid := (lo + hi) / 2
	s.fill(node*2, lo, mid, a, b)
	s.fill(node*2+1, mid, hi, a, b)
	s.tree[node] = 1
	if s.tree[node*2] == 2 && s.tree[node*2+1] == 2 {
		s.tree[node] = 2
	}
}
