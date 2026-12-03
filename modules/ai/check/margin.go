package check

import (
	"strings"
	"unicode/utf8"

	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

func (a *Panel) checkMarginSource(chapter, text string) []modules.MarginItem {
	if !a.checksOn() {
		return nil
	}
	var out []modules.MarginItem
	for _, it := range a.checkItems(false) {
		if it.Node != chapter || it.F.Quote == "" {
			continue
		}
		at := strings.Index(text, it.F.Quote)
		if at < 0 {
			continue
		}
		start := utf8.RuneCountInString(text[:at])
		n := modules.MarginItem{
			ID:    "check-" + it.F.ID,
			Kind:  kindLabel(it.F.Kind),
			Title: it.F.Title,
			Start: start,
			End:   start + utf8.RuneCountInString(it.F.Quote),
			Warn:  true,
			Look:  "check",
			Color: a.pal().Amber,
			Open:  func() { a.State.Tab = 0; a.openCheck(it.F.ID) },
		}
		switch it.F.Kind {
		case workspace.FindConflict:
			n.Kind, n.Text = aitext.NotesKindInconsistent(), aitext.NotesSays(it.F.Says)
		case workspace.FindNew:
			n.Text = it.F.Text
		}
		for _, act := range a.checkActions(it) {
			n.Actions = append(n.Actions, modules.MarginAction{Label: act.label, Run: act.run})
		}
		out = append(out, n)
	}
	return out
}
