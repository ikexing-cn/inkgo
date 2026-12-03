package lore

import (
	"strings"
	"unicode/utf8"

	"writer/modules"
	"writer/modules/story/storytext"
)

// MarginSource returns the live margin note source for pending setting changes.
func (a *Panel) MarginSource() modules.MarginSource {
	return modules.MarginSource{
		Key: func() any {
			var b any
			ver := 0
			if a.host != nil && a.host.Content() != nil {
				content := a.host.Content()
				b = content
				ver = content.Version()
			}
			return struct {
				book    any
				version int
				ai      bool
			}{b, ver, a.aiEnabled()}
		},
		Notes: a.marginNotes,
	}
}

func (a *Panel) marginNotes(chapter, text string) []modules.MarginItem {
	var out []modules.MarginItem
	for _, it := range a.ideas() {
		if it.Change.ID == "" || it.Change.From != chapter {
			continue
		}
		start, end := 0, 0
		for _, name := range it.Entry.Names {
			at := strings.Index(text, name)
			if name != "" && at >= 0 {
				s := utf8.RuneCountInString(text[:at])
				e := s + utf8.RuneCountInString(name)
				if end == 0 || s < start {
					start, end = s, e
				}
			}
		}
		name := shortName(it.Entry)
		if len(it.Entry.Names) > 0 {
			name = it.Entry.Names[0]
		}
		item := it
		n := modules.MarginItem{
			Idea:  &item,
			ID:    "idea-" + item.ID(),
			Kind:  storytext.NotesKindIdea(),
			Title: storytext.NotesLoreChanged(name),
			Text:  item.Change.Text,
			Start: start,
			End:   end,
			Warn:  true,
			Open:  a.Waiting,
		}
		for _, act := range a.changeActions(item) {
			n.Actions = append(n.Actions, modules.MarginAction{Label: act.label, Run: act.run})
		}
		out = append(out, n)
	}
	return out
}
