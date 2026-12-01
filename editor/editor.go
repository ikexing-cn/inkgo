package editor

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const defaultFontFamily = "Microsoft YaHei UI, PingFang SC, Noto Sans CJK SC"

// Options configure an Editor.
type Options struct {
	// ReadOnly allows selection and copying without changing the document.
	ReadOnly bool
	// Completions are the completion candidates offered as prefixes are typed.
	Completions []CompletionItem
	// GhostProvider supplies inline ghost-text suggestions at the caret.
	GhostProvider GhostProvider
	GhostDelay    time.Duration
	// GhostOnDemand asks GhostProvider only on explicit RequestGhost / Cmd+J.
	GhostOnDemand bool
	// GhostDisabled suppresses ghost-text requests and display.
	GhostDisabled bool
	// OnAcceptGhost, if set, runs right after Tab accepts ghost text within
	// the same undoable step, receiving the inserted rune span [start, end).
	OnAcceptGhost func(d *Doc, start, end int)
	Font          ui.Font
	// Column limits the text inside the full editor viewport. Zero uses
	// the default line width and margins.
	Column TextColumn
	// LineHeight is the height of a line as a multiple of the font's size;
	// zero takes 1.8.
	LineHeight float32
	// Prose indents each paragraph's first line as it shows it, keeping
	// indents out of the text: Tab inserts none, and a paste loses its own.
	Prose bool
	// Placeholder shows while the text is empty.
	Placeholder func() string
	// OwnMenu, when set, leaves the context menu to the host, which draws
	// its own: it is told where in the window one was asked for, the
	// pointer or, for the menu key, under the caret.
	OwnMenu func(x, y float32)
	// Zoom, when set, takes Ctrl+wheel (Cmd on macOS): d is 1 to make the
	// text larger, -1 smaller.
	Zoom func(d int)
}

// Editor edits a Doc in a window of native UI. Its methods run on the main
// thread, as the view does.
type Editor struct {
	Doc  *Doc
	opts Options

	caret, anchor int
	goalX         float32
	hasGoal       bool
	undo, redo    []undoStep

	// The input method's composition, shown at the caret, not in the text.
	preedit      string
	preeditCaret int

	ghost    ghostState
	lastEdit time.Time

	// Completion popup state.
	comp      []CompletionItem
	compTyped int
	compSel   int
	compOpen  bool

	// Transient inline blocks and layered decorations.
	blocks            []InlineBlock
	invalidatedBlocks []string
	gap               float32
	blockVer          int
	selectionPriority bool
	follow, show      string

	exclusiveLayers map[string][]Decoration
	exclusiveOrder  []string
	overlayLayers   map[string][]Decoration
	overlayOrder    []string
	decoVer         int
	decoCache       decoCache
	decoHover       Decoration

	patternRules   []PatternDecoration
	patternRev     int
	patternTextVer int
	patternSpans   []patternSpan
	patternBoxes   []patternBox
	patternHover   patternSpan
	hasPatternHover bool
	patternLayout  int
	layoutVer      int

	// View state.
	sv            ui.Services // the window's clipboard and redraw, also outside a frame
	lay           layout
	layKey        layoutKey
	shapes        []paragraphShape
	width, height float32
	scrollY       float32
	reveal        bool
	// typewriter keeps the line written on mid-view; centered is the
	// version of the text it was last centered for.
	typewriter bool
	centered   int
	// zoomed is how far a touchpad has scrolled toward the next Zoom step.
	zoomed    float32
	dragging  bool
	wantFocus bool
	menuKey   bool // the menu key was pressed: the host is told in View
	focused   bool
	popRect   ui.Rect
	// barDrag is the scroll bar's thumb held, pressed barAt down the view
	// with the text scrolled barFrom; barHot is the pointer on the bar.
	barDrag, barHot bool
	barFrom, barAt  float32
	barOffset       float32 // the scroll bar's right edge relative to the viewport's
}

type undoStep struct {
	at                        int
	removed, inserted         []rune
	caretBefore, anchorBefore int
	caretAfter                int
	rangesBefore, rangesAfter []Range
	typing                    bool
	when                      time.Time
	// joined undoes and redoes the step with the one before it.
	joined bool
}

// New returns an editor of doc.
func New(doc *Doc, opts Options) *Editor {
	if opts.Font.Size == 0 {
		opts.Font.Size = 17
	}
	if opts.Font.Family == "" {
		opts.Font.Family = defaultFontFamily
	}
	return &Editor{
		Doc: doc, opts: opts, ghost: ghostState{suggestVer: -1, results: make(chan ghostResult, 4)},
		lastEdit: time.Now(), wantFocus: true,
	}
}

// Caret returns the caret's offset, and Selection the selected range.
func (e *Editor) Caret() int { return e.caret }
func (e *Editor) Selection() (int, int) {
	return min(e.caret, e.anchor), max(e.caret, e.anchor)
}

// Preedit is the input method's composition; Ghost the active suggestion shown.
func (e *Editor) Preedit() string { return e.preedit }
func (e *Editor) Ghost() string {
	if e.ghost.valid(e) {
		return e.ghost.ghost
	}
	return ""
}
func (e *Editor) Suggesting() bool { return e.ghost.suggesting }

// Completions returns the candidates offered at the caret, if any.
func (e *Editor) Completions() []CompletionItem {
	if !e.compOpen {
		return nil
	}
	return slices.Clone(e.comp)
}

func singleLine(s string) string { return strings.ReplaceAll(normalize(s), "\n", "") }
