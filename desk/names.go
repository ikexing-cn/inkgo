package desk

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"writer/editor"
	"writer/modules"
)

// nameFeed retains module name results and aggregates only new revisions.
type nameFeed struct {
	changes uint64
	inputs  []modules.Names
	value   modules.Names
	builds  int
}

func (a *App) nameValues() modules.Names {
	a.syncModules()
	c := &a.write.names
	dirty := c.builds == 0 || c.changes != a.modViews.changes
	if dirty {
		c.inputs = make([]modules.Names, len(a.modViews.completions))
		c.changes = a.modViews.changes
	}
	for i, item := range a.modViews.completions {
		var v modules.Names
		if a.modules.Guard(item.owner, "completions", func() { v = item.fn() }) == nil {
			dirty = dirty || c.inputs[i].Revision != v.Revision
			c.inputs[i] = v
		}
	}
	if !dirty {
		return c.value
	}
	var out modules.Names
	for i, item := range a.modViews.completions {
		v := c.inputs[i]
		out.Entities = append(out.Entities, v.Entities...)
		out.Links = append(out.Links, v.Links...)
		if v.Open != nil {
			owner, open := item.owner, v.Open
			out.Open = func(entry string) { _ = a.modules.Guard(owner, "completions.open", func() { open(entry) }) }
		}
	}
	c.builds++
	out.Revision = uint64(c.builds)
	c.value = out
	return c.value
}

func (a *App) feedNames() {
	if ed := a.write.cur().ed; ed != nil {
		w := &a.write
		names := a.nameValues()
		if w.named == ed && w.namedRevs == names.Revision {
			return
		}
		if w.named != ed || !slices.Equal(w.namedValues.Entities, names.Entities) {
			ed.SetCompletions(names.Entities)
		}
		if w.named != ed || !slices.Equal(w.namedValues.Links, names.Links) {
			rules := make([]editor.PatternDecoration, len(names.Links))
			for i, l := range names.Links {
				entry := l.Entry
				rules[i] = editor.PatternDecoration{
					Pattern:   l.Name,
					Style:     editor.DecoUnderlineDashed,
					Tone:      editor.DecoToneSubtle,
					HoverOnly: true,
					Cursor:    ui.CursorPointer,
					OnClick: func() {
						if open := a.write.names.value.Open; open != nil {
							open(entry)
						}
					},
				}
			}
			ed.SetPatternDecorations(rules)
		}
		w.named, w.namedRevs = ed, names.Revision
		w.namedValues = names
	}
}
