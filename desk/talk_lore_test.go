package desk

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
	"writer/internal/testshot"
	"writer/modules/ai/aitext"
)

func TestTalkEmptyPageWithoutLore(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		t.Run(locale, func(t *testing.T) {
			i18n.SetLocaleFunc(func() string { return locale })
			defer i18n.SetLocaleFunc(testLocale)
			a, tt, _ := fixture(t) // This book has lore: disabling it must still use the starting page.
			showPage(a, pageTalk)
			tt.Frame()
			if !tt.HasText(aitext.TalkContinueTitle()) || !tt.HasText(aitext.TalkContinueAbout()) {
				t.Fatal("lore-on page changed", tt.Texts())
			}
			a.setExtension("lore", false, false)
			tt.Frame()
			for _, text := range []string{aitext.TalkStartTitle(), aitext.TalkStartAboutNoLore(), aitext.TalkStart1(), aitext.TalkStart2(), aitext.TalkStart3()} {
				if !tt.HasText(text) {
					t.Fatal("missing", text, tt.Texts())
				}
			}
			before, after, _ := strings.Cut(aitext.TalkLoreSuggest("\x01"), "\x01")
			if !tt.HasText(before) || !tt.HasText(after) || a.hasPane() || a.paneOpen() {
				t.Fatal("suggestion or pane", tt.Texts())
			}
			click(t, tt, aitext.ModStoryName())
			if !a.settings.open || a.settings.tab != "extensions" || a.settings.ext != "story" {
				t.Fatal("wrong settings destination", a.settings)
			}
			a.closePrefs()
			tt.Frame()
			click(t, tt, aitext.TalkStart1())
			if talkOf(a).Input != aitext.TalkStart1() {
				t.Fatal("starter did not fill composer")
			}
			a.setExtension("lore", true, false)
			tt.Frame()
			if !tt.HasText(aitext.TalkContinueTitle()) || tt.HasText(aitext.TalkStartAboutNoLore()) {
				t.Fatal("lore-on page did not return")
			}
		})
	}
}

func TestShotTalkWithoutLoreAndDependencies(t *testing.T) {
	testshot.Dir(t)
	for _, locale := range []string{"zh-Hans", "en"} {
		i18n.SetLocaleFunc(func() string { return locale })
		a, tt, _ := fixture(t)
		showPage(a, pageTalk)
		a.setExtension("lore", false, false)
		shot(t, tt, "talk-no-lore-"+locale+".png")
		a.openPrefs("extensions")
		a.settings.ext = "ai"
		shot(t, tt, "settings-ext-ai-"+locale+".png")
	}
	i18n.SetLocaleFunc(testLocale)
}
