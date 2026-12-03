package desk

import (
	"writer/workspace"
)

func (a *App) outlineValue(id string) (string, bool) {
	if a.modules == nil {
		return "", false
	}
	st := a.modules.Story()
	if st == nil {
		return "", false
	}
	var text string
	var present bool
	err := a.modules.Guard("story", "story.outline", func() { text, present = st.Outline(id) })
	return text, err == nil && present
}

func (a *App) chapterOutline(id string) string { text, _ := a.outlineValue(id); return text }

func (a *App) hasOutlines() bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	if st == nil {
		return false
	}
	var has bool
	err := a.modules.Guard("story", "story.has_outlines", func() { has = st.HasOutlines() })
	return err == nil && has
}

func (a *App) entryValues() ([]workspace.Entry, bool) {
	if a.modules == nil {
		return nil, false
	}
	st := a.modules.Story()
	if st == nil {
		return nil, false
	}
	var entries []workspace.Entry
	var present bool
	err := a.modules.Guard("story", "story.entries", func() { entries, present = st.Entries() })
	return entries, err == nil && present
}

func (a *App) entries() []workspace.Entry { entries, _ := a.entryValues(); return entries }

func (a *App) hasEntries() bool { _, present := a.entryValues(); return present }
