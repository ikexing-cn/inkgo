package desk

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/backup/archive"
	"writer/modules/backup/backuptext"
)

func TestSettingsSidebarOrdersAppearanceExtensionsThenHostAndRegisteredPages(t *testing.T) {
	a, tt, _ := fixture(t)
	for _, work := range []bool{true, false} {
		if !work {
			a.closeWork()
		}
		a.openPrefs("")
		tt.Frame()
		if a.settings.tab != "AI" {
			t.Fatal("default page is not AI")
		}
		var labels []string
		for _, tab := range a.prefTabs {
			if tab.available(a) {
				labels = append(labels, tab.label)
				if _, ok := tt.Find(tab.label); !ok {
					t.Fatal("missing sidebar button", tab.label)
				}
			}
		}
		want := []string{"设置-外观", "设置-扩展", "设置-AI"}
		want = append(want, "设置-提醒")
		want = append(want, "设置-备份")
		if !slices.Equal(labels, want) {
			t.Fatal(labels, want)
		}
	}
}

func TestBackupSettingsPageRemainsOnShelfWithoutWorkSettings(t *testing.T) {
	a, tt, _ := fixture(t)
	a.openPrefs("backup.settings")
	tt.Frame()
	if !tt.HasText(backuptext.BackupLocalOnly()) {
		t.Fatal("work settings missing")
	}
	a.closeWork()
	(deskHost{a}).OpenSettings("backup.settings")
	tt.Frame()
	if _, ok := tt.Find("设置-备份"); !ok {
		t.Fatal("shelf registration missing")
	}
	if a.settings.tab != "backup.settings" || tt.HasText(backuptext.BackupLocalOnly()) || tt.HasText(backuptext.BackupTiming()) {
		t.Fatal(a.settings, tt.Texts())
	}
}

type testSettingsMod struct {
	id, key string
	title   *string
	order   int
	drawn   *[]string
	hasSec  bool
}

func (m testSettingsMod) Meta() modules.Meta { return modules.Meta{ID: m.id} }
func (m testSettingsMod) Init(modules.Host) error { return nil }
func (m testSettingsMod) Start(*modules.Session) error { return nil }
func (m testSettingsMod) Stop() {}
func (m testSettingsMod) SaveState() {}
func (m testSettingsMod) SettingsPages() []modules.SettingsPage {
	titleFn := func() string { return m.id }
	if m.title != nil {
		t := m.title
		titleFn = func() string { return *t }
	}
	return []modules.SettingsPage{{ID: "settings", Key: m.key, Title: titleFn, Label: m.id, Order: m.order}}
}
func (m testSettingsMod) SettingsSections() []modules.SettingsSection {
	if !m.hasSec {
		return nil
	}
	return []modules.SettingsSection{{ID: "preferences", PageKey: "shared", Draw: func(c *ui.Context) {
		if m.drawn != nil {
			*m.drawn = append(*m.drawn, m.id)
		}
		ui.Text(c, m.id)
	}}}
}
func (m testSettingsMod) SettingsDetails() []modules.SettingsDetail { return nil }

func TestSettingsSameKeyMergesDifferentTitlesAndOrdersActiveSections(t *testing.T) {
	var drawn []string
	makeModule := func(id string, order int) modules.Module {
		return testSettingsMod{id: id, key: "shared", order: order, drawn: &drawn, hasSec: true}
	}
	a := newTestApp(backend.New(""), makeModule("late", 30), makeModule("early", 5), makeModule("equal", 5))
	defer a.Close()
	for _, id := range []string{"late.settings", "early.settings", "equal.settings"} {
		(deskHost{a}).OpenSettings(id)
		if a.settings.tab != "shared" {
			t.Fatal("shared ID did not resolve", a.settings)
		}
	}
	tt := stillTester(func(c *ui.Context) { a.moduleSettings(c, a.settings.tab) }, 500, 400)
	for _, on := range []bool{true, false, true} {
		requireExtension(t, a.modules.Set("early", on))
		a.syncModules()
		count := 0
		for _, tab := range a.prefTabs {
			if tab.id == "shared" {
				count++
			}
		}
		if count != 1 || a.prefTabs[2].id != "shared" || a.prefTabs[2].name() != "early" || a.prefTabs[2].label != "early" || a.prefTabs[2].order != 5 {
			t.Fatal(a.prefTabs)
		}
		drawn = nil
		tt.Frame()
		want := []string{"equal", "late"}
		if on {
			want = append([]string{"early"}, want...)
		}
		if !slices.Equal(drawn, want) {
			t.Fatal(drawn, want)
		}
	}
}

func TestSettingsDifferentKeysAndUnkeyedPagesStaySeparateWhenTranslatedTitlesMatch(t *testing.T) {
	title := "shared title"
	page := func(id, key string) modules.Module {
		return testSettingsMod{id: id, key: key, title: &title, order: 5}
	}
	a := newTestApp(backend.New(""), page("one", "first"), page("two", "second"), page("three", ""), page("four", ""))
	defer a.Close()
	for _, translated := range []string{"shared title", "same translation"} {
		title = translated
		a.localeRevision.Add(1)
		a.syncModules()
		for _, test := range []struct{ page, tab string }{{"one.settings", "first"}, {"two.settings", "second"}, {"three.settings", "three.settings"}, {"four.settings", "four.settings"}} {
			(deskHost{a}).OpenSettings(test.page)
			if a.settings.tab != test.tab {
				t.Fatal("translated title changed page identity", test.page, a.settings.tab)
			}
		}
	}
}

func TestOpenSettingsResolvesBackupAndUnknownIDsAndFooterCard(t *testing.T) {
	a, tt, _ := writingFixture(t, "雨停了。")
	for _, test := range []struct{ id, want string }{{"backup.settings", "backup.settings"}, {"unknown", "extensions"}} {
		(deskHost{a}).OpenSettings(test.id)
		tt.Frame()
		if a.settings.tab != test.want || !a.settings.open {
			t.Fatal(a.settings)
		}
	}
	a.closePrefs()
	backupOf(a).Configure(archive.Settings{Dir: t.TempDir()})
	tt.Frame()
	click(t, tt, "备份状态")
	click(t, tt, backuptext.BackupSettings())
	if a.settings.tab != "backup.settings" || !a.settings.open {
		t.Fatal(a.settings)
	}
}
