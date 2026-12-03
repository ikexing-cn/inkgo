package check

import (
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

type noteAction struct {
	label string
	run   func()
}

func (a *Panel) checkActions(it Item) []noteAction {
	leave := noteAction{aitext.CheckNoChange(), func() { a.setMeant(it) }}
	prose := noteAction{aitext.CheckEditText(), func() { a.host.FindInChapter(it.Node, it.F.Quote) }}
	switch it.F.Kind {
	case workspace.FindNew:
		leave.label = locales.CheckIgnore()
		return []noteAction{leave, {aitext.CheckAddToSettings(), func() { a.takeFound(it) }}}
	case workspace.FindConflict:
		st := a.story()
		if st == nil || !st.LoreEnabled() {
			return []noteAction{leave, prose}
		}
		return []noteAction{leave, {aitext.CheckEditSetting(), func() {
			a.host.FindInChapter(it.Node, it.F.Quote)
			st.EditEntry(it.Entry)
			_ = a.host.SavePreferences()
		}}, prose}
	}
	return []noteAction{leave, prose}
}
