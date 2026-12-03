package desk

func (a *App) openTake() {
	if a.modules == nil {
		return
	}
	if st := a.modules.Story(); st != nil {
		_ = a.modules.Guard("story", "story.selection", st.OpenSelectionTake)
	}
}

func (a *App) takeOpen() bool {
	if a.modules == nil {
		return false
	}
	if st := a.modules.Story(); st != nil {
		var open bool
		_ = a.modules.Guard("story", "story.selection", func() { open = st.SelectionTakeOpen() })
		return open
	}
	return false
}
