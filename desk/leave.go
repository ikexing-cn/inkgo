package desk

// Leave asks active modules about undecided author work before leaving.
func (a *App) Leave(then func()) bool {
	a.syncModules()
	for _, h := range a.modViews.hooks {
		asked := false
		_ = a.modules.Guard(h.owner, "leave_question", func() { asked = h.value.LeaveQuestion(then) })
		if asked {
			return true
		}
	}
	return false
}
