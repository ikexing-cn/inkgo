package desk

import (
	"slices"
	"testing"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/modules/story/storytext"
	"writer/workspace"
)

func TestEachProseExtensionGlobalAndBookOffRemovesItsSurfacesAndOnRestoresThem(t *testing.T) {
	for _, id := range []string{"hooks", "notes", "names", "story"} {
		bookModes := []bool{false}
		if id == "story" {
			bookModes = []bool{false, true}
		}
		for _, book := range bookModes {
			t.Run(id+map[bool]string{false: "/global", true: "/book"}[book], func(t *testing.T) {
				a, tt, _ := marginFixture(t, true)
				// This orphan is pending independently of the reminder threshold.
				lost := shownEditor(a).AddRange(editor.Range{Kind: workspace.MarkForeshadow, Meta: map[string]string{"key": "lost"}})
				shownEditor(a).Doc.EditRange(lost, func(m *editor.Range) { m.Orphaned = true; m.Quote = "gone" })
				tt.Frame()
				for _, on := range []bool{false, true} {
					a.setExtension(id, on, book)
					tt.Frame()
					tt.Frame()
					if id == "story" && a.modules.Enabled("story") != on {
						t.Fatal("switch", id, on)
					}
					if id == "names" {
						if (len(a.entities()) > 0) != on {
							t.Fatal("completion", id, on)
						}
						if (len(a.modViews.completions) > 0) != on {
							t.Fatal("name highlights", id, on)
						}
					} else if id == "story" {
						if (len(a.entities()) > 0) != on {
							t.Fatal("completion", id, on)
						}
						if (len(a.modViews.decorations) > 0) != on {
							t.Fatal("name highlights", id, on)
						}
					}
					if id == "hooks" || id == "story" {
						if (len(a.foreshadows()) > 0) != on {
							t.Fatal("reference provider", id, on)
						}
						hasPending := slices.ContainsFunc(a.pendingGroups(), func(g pendGroup) bool { return g.id == "marks" })
						if hasPending != on {
							t.Fatal("pending", id, on)
						}
						_, hasTab := a.moduleTab(paneFore)
						if hasTab != on {
							t.Fatal("fore tab", id, on)
						}
					}
					if id == "notes" || id == "story" {
						_, hasTab := a.moduleTab(paneMargin)
						if hasTab != on {
							t.Fatal("notes tab", id, on)
						}
					}
					a.openPrefs("extensions")
					a.settings.ext = "story"
					tt.Frame()
					if (id == "names" || id == "story") && tt.HasText(storytext.SettingsMarkNames()) != on {
						t.Fatal("settings", id, on)
					}
					a.closePrefs()
				}
			})
		}
	}
}

func TestMarksOffStopsHooksAndNotesAndRemovesEveryMarkIncludingCheck(t *testing.T) {
	a, tt, _ := marginFixture(t, true)
	shownEditor(a).AddRange(editor.Range{Kind: workspace.MarkAI, Start: 0, End: 1, SplitOnEdit: true})
	tt.Frame()
	for _, on := range []bool{false, true} {
		a.setExtension("story", on, false)
		tt.Frame()
		tt.Frame()
		if a.checksOn() != on {
			t.Fatal("check prerequisite", on)
		}
		var marks []editor.Decoration
		for _, it := range a.modViews.decorations {
			marks = append(marks, it.value.Marks(a.write.node, shownEditor(a).Doc.String())...)
		}
		if (len(marks) > 0) != on {
			t.Fatal("prose marks", on, marks)
		}
		if !on && len(checkRanges(a)) > 0 {
			t.Fatal("check marks")
		}
	}
}

func TestAIFollowsOnlyTheGlobalSwitchAndHasNoBookMenu(t *testing.T) {
	a, tt, _ := writingFixture(t, "prose")
	extensionDetails(t, a, tt, "ai")
	if _, ok := tt.Find("ext-more-ai"); ok {
		t.Fatal("global-only module has a book menu")
	}
	if err := a.modules.SetBook("ai", false); err == nil {
		t.Fatal("global-only module accepted a book switch")
	}
	if _, ok := a.modules.BookOverride("ai"); ok {
		t.Fatal("global-only module has a book override")
	}
}

func TestRemindersMergeHooksAndCheckIntoOnePageAndHideInactiveContent(t *testing.T) {
	a, tt, _ := marginFixture(t, true)
	count := 0
	for _, tab := range a.prefTabs {
		if tab.name() == locales.SettingsTabRemind() {
			count++
		}
	}
	if count != 1 {
		t.Fatal("pages", count)
	}
	a.openPrefs("reminders")
	tt.Frame()
	if !tt.HasText(storytext.SettingsLateAfter()) || !tt.HasText(aitext.SettingsCheckText()) {
		t.Fatal("missing sections")
	}
	a.setExtension("hooks", false, false)
	tt.Frame()
	if tt.HasText(storytext.SettingsLateAfter()) || !tt.HasText(aitext.SettingsCheckText()) {
		t.Fatal("inactive hooks")
	}
	a.setExtension("check", false, false)
	tt.Frame()
	if tt.HasText(aitext.SettingsCheckText()) {
		t.Fatal("inactive check")
	}
}

func TestEmptySelectionMenuGroupsDrawNoSeparator(t *testing.T) {
	a, _, _ := writingFixture(t, "prose")
	a.setExtension("ai", false, false)
	a.setExtension("lore", false, false)
	a.setExtension("hooks", false, false)
	menu := &kit.Menu{}
	a.textMenu(menu)
	if len(menu.Rows) != 4 {
		t.Fatal("empty groups left rows", len(menu.Rows))
	}
	for _, r := range menu.Rows {
		if r.Kind != kit.RowItem {
			t.Fatal("empty group separator")
		}
	}
	a.setExtension("hooks", true, false)
	menu = &kit.Menu{}
	a.textMenu(menu)
	if len(menu.Rows) != 7 {
		t.Fatal("hook group did not return", len(menu.Rows))
	}
}
