package talk

import (
	"writer/locales"
	"writer/workspace"
)

// TalkTitle derives a language-independent title record for events.
func (a *Panel) TalkTitle(events []workspace.Event) workspace.ConversationTitle {
	return workspace.TalkTitle(events, a.nodeTitle)
}

// TalkName returns the formatted title of a known conversation in the active locale.
func (a *Panel) TalkName(id string) (string, bool) {
	title, ok := a.Titles[id]
	return TitleText(title), ok
}

// TitleText formats a stored title record on the frame thread.
func TitleText(title workspace.ConversationTitle) string {
	switch title.Kind {
	case workspace.AIDraft:
		text := title.Text
		if text == "" {
			text = locales.AppChapterDeleted()
		}
		return locales.SideDraftTitle(text)
	case workspace.AIRewrite:
		return locales.SideRewriteTitle(title.Text)
	case workspace.TitleWords:
		return title.Text
	default:
		return locales.SideNewTalk()
	}
}
