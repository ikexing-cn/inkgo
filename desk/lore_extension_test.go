package desk

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"writer/internal/testshot"
	"writer/locales"
	"writer/modules/story/storytext"
)

func TestLoreGlobalAndBookSwitchRemoveAndRestoreDependentInterfaces(t *testing.T) {
	for _, bookScope := range []bool{false, true} {
		id := "lore"
		if bookScope {
			id = "story"
		}
		t.Run(map[bool]string{false: "global", true: "book"}[bookScope], func(t *testing.T) {
			a, tt, _ := marginFixture(t, true)
			for _, on := range []bool{false, true} {
				a.setExtension(id, on, bookScope)
				tt.Frame()
				tt.Frame()
				if (len(a.nameValues().Links) > 0) != on || (len(checkRanges(a)) > 0) != on {
					t.Fatal("prose name links or check marks", on)
				}
				if a.hasEntries() != on || a.checksOn() != on || (len(a.entities()) > 0) != on {
					t.Fatal("entry consumers", on)
				}
				if a.pages[pageCheck].available(a) != on {
					t.Fatal("check page", on)
				}
				if slices.Contains(a.commandList(), cmdTake) != on {
					t.Fatal("selection command", on)
				}
				if hasLoreSelectionMenu(a) != on {
					t.Fatal("lore selection menu", on)
				}
				if bookScope && (len(a.modViews.decorations) > 0) != on {
					t.Fatal("story decorations", on)
				}
				if _, ok := a.moduleTab(paneSetting); ok != on {
					t.Fatal("setting tab", on)
				}
				for _, note := range a.marginNotes() {
					if !on && (note.idea != nil || note.check != nil) {
						t.Fatal("disabled margin note")
					}
				}
				for _, g := range a.pendingGroups() {
					if !on && (g.id == "check" || (bookScope && g.id == "marks")) {
						t.Fatal("disabled pending checks", g.id)
					}
				}
				for _, page := range []page{pageTalk, pagePlan} {
					if !a.pages[page].available(a) {
						continue
					}
					a.page = page
					tt.Frame()
					if a.hasPane() != on {
						t.Fatal("beside pane", page, on)
					}
					// DESIGN.md: the switch stays in place, disabled, on a page without the column.
					if _, ok := tt.Find(cmdPane.name(a)); !ok {
						t.Fatal("pane switch removed", page, on)
					}
				}
				a.page = pageWrite
				a.openPrefs("extensions")
				a.settings.ext = "story"
				tt.Frame()
				if tt.HasText(storytext.SettingsMarkNames()) != on {
					t.Fatal("appearance", on)
				}
				a.closePrefs()
			}
			a.page = pageCheck
			a.setExtension(id, false, bookScope)
			tt.Frame()
			if a.page != pageWrite {
				t.Fatal("check page did not return to prose")
			}
		})
	}
}

func TestStorySwitchStopsLoreChecksAndNamesAndRestoreRestoresThem(t *testing.T) {
	a, tt, _ := marginFixture(t, true)
	a.setExtension("story", false, false)
	tt.Frame()
	if a.modules.Enabled("story") || a.hasEntries() || a.checksOn() || len(a.entities()) != 0 {
		t.Fatal("dependent interfaces survived")
	}
	a.setExtension("story", true, false)
	tt.Frame()
	if !a.modules.Enabled("story") || !a.hasEntries() || !a.checksOn() || len(a.entities()) == 0 {
		t.Fatal("requirements not restored")
	}
}

func TestLoreStopSavesEntryAndChangeFormsAndRestartDoesNotLeakBookState(t *testing.T) {
	a, tt, e := fixture(t)
	p := lorePanel(a)
	p.Edit(e)
	p.Doc.Text = "关闭前写的设定"
	a.openPrefs("extensions")
	tt.Frame()
	click(t, tt, "扩展-story", "story-toggle-lore")
	entry, _ := a.book.Setting().Entry(e.ID)
	if entry.Text != "关闭前写的设定" {
		t.Fatal(entry)
	}
	click(t, tt, "story-toggle-lore")
	a.closePrefs()
	p = lorePanel(a)
	p.Jump(e.ID)
	p.Doc.Route.EditChange("new")
	chapter, err := a.book.NewChapter("", "变化起点", false)
	if err != nil {
		t.Fatal(err)
	}
	p.Doc.From = chapter
	p.Doc.Text = "关闭前写的变化"
	a.openPrefs("extensions")
	tt.Frame()
	click(t, tt, "扩展-story", "story-toggle-lore", "story-toggle-lore")
	a.closePrefs()
	entry, _ = a.book.Setting().Entry(e.ID)
	if len(entry.Changes) != 1 || entry.Changes[0].Text != "关闭前写的变化" {
		t.Fatal(entry)
	}
	start := time.Now()
	for range 50 {
		a.modules.Close()
		requireExtension(t, a.modules.Open(a.Store.Root()))
	}
	elapsed := time.Since(start)
	t.Logf("50 book Stop/Start cycles: %s", elapsed)
	if elapsed > time.Second {
		t.Fatal("book restart too expensive", elapsed)
	}
	if lorePanel(a).Doc.Text != "" {
		t.Fatal("draft leaked across session")
	}
	requireExtension(t, a.Open(extensionBook(t)))
	if lorePanel(a).Doc.Text != "" {
		t.Fatal("draft leaked across books")
	}
}

func TestLoreExportOptionFollowsGlobalAndBookSwitchWithoutLosingTick(t *testing.T) {
	for _, perBook := range []bool{false, true} {
		t.Run(map[bool]string{false: "global", true: "book"}[perBook], func(t *testing.T) {
			a, tt, _ := writingFixture(t, "Text")
			v := exportChoices{}
			v.Setting, v.Text = true, true
			saveChoices(t, a, v)
			runExport(t, a)
			tt.Frame()
			flip := func(on bool) {
				t.Helper()
				if perBook {
					a.setExtension("story", on, true)
				} else {
					a.setExtension("lore", on, false)
				}
				tt.Frame()
			}
			flip(false)
			if tt.HasText("设定") || !tt.HasText(locales.ExportAboutText()) || tt.HasText("范围") {
				t.Fatal(tt.Texts())
			}
			// Clicking the disabled export button must create no output.
			r, ok := tt.Find("取消")
			if !ok {
				t.Fatal(tt.Texts())
			}
			tt.ClickAt(r.X+r.W+32, r.Y+r.H/2)
			tt.Frame()
			if _, err := os.Stat(filepath.Join(a.Store.Root(), "导出")); !os.IsNotExist(err) {
				t.Fatal("disabled export wrote files", err)
			}
			if !choicesOf(t, a).Setting {
				t.Fatal("stored tick cleared")
			}
			flip(true)
			if !tt.HasText("设定") {
				t.Fatal(tt.Texts())
			}
			r, _ = tt.Find("取消")
			tt.ClickAt(r.X+r.W+32, r.Y+r.H/2)
			tt.Frame()
			if _, err := os.Stat(filepath.Join(a.Store.Root(), "导出", "测试作品-设定.txt")); err != nil {
				t.Fatal("restored tick did not export", err)
			}
		})
	}
}

func TestShotLoreExtension(t *testing.T) {
	testshot.Dir(t)
	a, tt, _ := writingFixture(t, "林晚沿着路灯走进旧城。")
	a.openPrefs("extensions")
	shot(t, tt, "ext-lore-overview.png")
	click(t, tt, "扩展-story")
	shot(t, tt, "ext-lore-details.png")
	a.closePrefs()
	a.setExtension("lore", false, false)
	shot(t, tt, "ext-lore-off-writing.png")
	a.page = pageTalk
	shot(t, tt, "ext-lore-off-talk.png")
	runExport(t, a)
	shot(t, tt, "ext-lore-off-export.png")
}

func hasLoreSelectionMenu(a *App) bool {
	for _, ed := range a.modViews.editors {
		if ed.owner != "story" {
			continue
		}
		for _, sm := range ed.value.SelectionMenus("林") {
			if sm.Group == "" && len(sm.Actions) > 0 {
				return true
			}
		}
	}
	return false
}
