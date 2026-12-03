package desk

import (
	"writer/desk/book"
	"writer/editor"
)

type proseKey struct {
	book     *book.Book
	ed       *editor.Editor
	doc      *editor.Doc
	version  int
	chapter  string
	changes  uint64
	revision uint64
}

type proseFeed struct {
	marks     cached[proseKey, []editor.Decoration]
	changes   uint64
	revisions []uint64
	serial    uint64
}

func (a *App) feedMarks() {
	ed := a.write.cur().ed
	if ed == nil {
		return
	}
	a.syncModules()
	c := &a.write.prose
	if c.serial == 0 || c.changes != a.modViews.version {
		c.changes = a.modViews.version
		c.revisions = make([]uint64, len(a.modViews.decorations))
		c.serial++
	}
	for i, item := range a.modViews.decorations {
		if item.value.Revision != nil {
			_ = a.modules.Guard(item.owner, "decorations.revision", func() {
				revision := item.value.Revision()
				if c.revisions[i] != revision {
					c.revisions[i] = revision
					c.serial++
				}
			})
		}
	}
	key := proseKey{a.book, ed, ed.Doc, ed.Doc.Version(), a.write.node, c.changes, c.serial}
	c.marks.get(key, func() []editor.Decoration {
		var out []editor.Decoration
		text := ed.Doc.String()
		for _, item := range a.modViews.decorations {
			var v []editor.Decoration
			if a.modules.Guard(item.owner, "decorations.marks", func() { v = item.value.Marks(a.write.node, text) }) == nil {
				out = append(out, v...)
			}
		}
		ed.SetDecorations("marks", out)
		return out
	})
}

func (a *App) marksOn() bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	return st != nil && st.MarksEnabled()
}
