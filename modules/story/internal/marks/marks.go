// Package marks aggregates persistent prose decorations and margin notes
// from internal story features and external modules via StoryAPI.RegisterMarginSource.
package marks

import (
	"slices"
	"sort"
	"sync"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/editor"
	"writer/modules"
)

type registeredSource struct {
	token uint64
	id    string
	src   modules.MarginSource
}

// Library aggregates registered margin sources, caches resolved items across
// steady frames, and maps items to editor.Decoration primitives.
type Library struct {
	mu       sync.Mutex
	nextTok  uint64
	sources  []registeredSource
	changes  uint64
	onPanic  func(id, stage string, v any)
	keys     []any
	seenChg  uint64
	locale   string
	serial   uint64
	items    []modules.MarginItem
	chapter  string
	text     string
	built    uint64
	builds   int
	snapshot []registeredSource
}

// New creates a new margin source aggregator. onPanic is optional and called
// when a source's Key, Notes, Open, or Action callback panics.
func New(onPanic func(id, stage string, v any)) *Library {
	return &Library{onPanic: onPanic}
}

// Register adds a margin source in registration order and returns an
// idempotent unregister function.
func (l *Library) Register(id string, src modules.MarginSource) func() {
	l.mu.Lock()
	l.nextTok++
	tok := l.nextTok
	l.sources = append(l.sources, registeredSource{token: tok, id: id, src: src})
	l.changes++
	l.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			before := len(l.sources)
			l.sources = slices.DeleteFunc(l.sources, func(s registeredSource) bool {
				return s.token == tok
			})
			if len(l.sources) != before {
				l.changes++
			}
		})
	}
}

// Clear removes all registered sources and resets cached items.
func (l *Library) Clear() {
	l.mu.Lock()
	l.sources = nil
	l.changes++
	l.mu.Unlock()
	l.keys = nil
	l.items = nil
	l.snapshot = nil
	l.built = 0
}

func (l *Library) guard(id, stage string, fn func()) (ok bool) {
	if fn == nil {
		return true
	}
	ok = true
	defer func() {
		if v := recover(); v != nil {
			ok = false
			if l.onPanic != nil {
				l.onPanic(id, stage, v)
			}
		}
	}()
	fn()
	return ok
}

// Revision returns a version counter that advances when sources, keys, or the
// display locale change.
func (l *Library) Revision() uint64 {
	l.mu.Lock()
	changes := l.changes
	var active []registeredSource
	if l.serial == 0 || l.seenChg != changes {
		active = slices.Clone(l.sources)
	}
	l.mu.Unlock()

	locale := i18n.Locale()
	dirty := l.serial == 0 || l.seenChg != changes || l.locale != locale
	if l.serial == 0 || l.seenChg != changes {
		l.snapshot = active
		l.keys = make([]any, len(active))
	}
	l.seenChg, l.locale = changes, locale
	for i, s := range l.snapshot {
		if s.src.Key == nil {
			continue
		}
		l.guard(s.id, "key", func() {
			key := s.src.Key()
			dirty = dirty || l.keys[i] != key
			l.keys[i] = key
		})
	}
	if dirty {
		l.serial++
	}
	return l.serial
}

// Items returns cached margin items for chapter and text, computing Paragraph
// and Character rune offsets and guarding item callbacks.
func (l *Library) Items(chapter, text string) []modules.MarginItem {
	revision := l.Revision()
	if l.built == revision && l.chapter == chapter && l.text == text {
		return l.items
	}
	l.built, l.chapter, l.text = revision, chapter, text
	l.builds++

	var out []modules.MarginItem
	runes := []rune(text)
	starts := []int{0}
	for i, r := range runes {
		if r == '\n' {
			starts = append(starts, i+1)
		}
	}
	for _, s := range l.snapshot {
		if s.src.Notes == nil {
			continue
		}
		var values []modules.MarginItem
		if !l.guard(s.id, "notes", func() {
			values = s.src.Notes(chapter, text)
		}) {
			continue
		}
		sourceID := s.id
		for _, v := range values {
			start := max(0, min(v.Start, len(runes)))
			v.Paragraph = sort.SearchInts(starts, start+1) - 1
			v.Character = start - starts[v.Paragraph]
			if v.Open != nil {
				f := v.Open
				v.Open = func() { l.guard(sourceID, "open", f) }
			}
			v.Actions = slices.Clone(v.Actions)
			for i, act := range v.Actions {
				if act.Run != nil {
					f := act.Run
					v.Actions[i].Run = func() { l.guard(sourceID, "action", f) }
				}
			}
			out = append(out, v)
		}
	}
	l.items = out
	return l.items
}

// Decorations returns a modules.ProseMarkProvider that maps active margin
// items into editor.Decoration primitives.
func (l *Library) Decorations() *modules.ProseMarkProvider {
	return &modules.ProseMarkProvider{
		Revision: l.Revision,
		Marks: func(chapter, text string) []editor.Decoration {
			var out []editor.Decoration
			for _, v := range l.Items(chapter, text) {
				if v.Look == "" || v.End <= v.Start {
					continue
				}
				d := editor.Decoration{
					ID:        v.ID,
					Start:     v.Start,
					End:       v.End,
					Color:     v.Color,
					Exclusive: true,
					Hoverable: true,
					OnClick:   v.Open,
				}
				if v.Open != nil {
					d.Cursor = ui.CursorPointer
				}
				switch v.Look {
				case "foreshadow":
					d.Style = editor.DecoUnderlineDotted
					if v.Dropped {
						d.Tone = editor.DecoToneSubtle
					} else {
						d.Tone = editor.DecoToneMuted
					}
				case "payoff":
					d.Style = editor.DecoUnderlineDotted
					d.Tone = editor.DecoToneText
				case "check":
					d.Style = editor.DecoUnderlineDashed
					d.Tone = editor.DecoToneWarning
				case "ai":
					d.Style = editor.DecoUnderlineSolid
					d.Color = ui.RGB(90, 140, 230).Alpha(0.55)
					d.Hoverable = false
				default:
					continue
				}
				out = append(out, d)
			}
			return out
		},
	}
}
