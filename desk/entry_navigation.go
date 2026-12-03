package desk

import (
	"writer/modules"
	"writer/workspace"
)

func (a *App) entryNavigation(run func(modules.StoryAPI)) bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	if st == nil || !st.LoreEnabled() {
		return false
	}
	return a.modules.Guard("story", "entry-navigation", func() { run(st) }) == nil
}

func (a *App) showEntry(e workspace.Entry) {
	a.entryNavigation(func(st modules.StoryAPI) { st.OpenEntry(e) })
}

func (a *App) seeName(id string) {
	a.entryNavigation(func(st modules.StoryAPI) { st.JumpEntry(id) })
}

func (a *App) entryNavigationAvailable() bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	return st != nil && st.LoreEnabled()
}
