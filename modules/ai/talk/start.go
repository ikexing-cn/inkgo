package talk

import (
	"errors"

	"github.com/egoist/mygo/ui"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

// StartTalk opens a new talk that keeps to the chapter shown, to draft or
// rewrite it, with the author's first words. Runs on the frame thread.
func (a *Panel) StartTalk(sv ui.Services, words workspace.Event) bool {
	if !a.active || a.host == nil || a.Store == nil {
		return false
	}
	if discussion, _ := a.host.ModelSelections(); discussion.Provider == "" || discussion.Model == "" {
		a.SetError(&modules.SetupError{Err: errors.New(locales.ChatNeedModel())})
		return false
	}
	what := map[string]string{workspace.AIDraft: locales.SettingsFeatureDraft(), workspace.AIRewrite: locales.SettingsFeatureRewrite()}[words.Origin]
	if a.host.Busy() {
		a.notices().Hint(aitext.DraftBusyOther(what))
		return false
	}
	a.host.Flush()
	id, err := a.BlankSession()
	if err != nil {
		a.warn(err)
		return false
	}
	a.SwitchSession(id)
	words.Chapter, words.Role = a.selected(), workspace.RoleUser
	a.Titles[id], a.Blank[id] = a.TalkTitle([]workspace.Event{words}), false
	a.host.ShowPane("talk")
	a.Talks = false
	a.host.SetFocus(false)
	a.savePrefs()
	a.say(sv, id, words, nil)
	return true
}
