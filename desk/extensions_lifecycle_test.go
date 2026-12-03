package desk

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/backup/archive"
	"writer/modules/backup/backuptext"
)

func TestDeskAssemblyIncludesBackupWithoutFirstOpenQuestion(t *testing.T) {
	a, tt, _ := fixture(t)
	if !a.modules.Enabled("backup") || backupOf(a).State.Ask || tt.HasText("作品目前仅保存在本机") {
		t.Fatal("desk test assembly must install quiet backups")
	}
}

func TestBackupConstructorKeepsHostViewsIndependentWithoutAProbeService(t *testing.T) {
	a, _, _ := fixture(t)
	b, _, _ := fixture(t)
	first, second := backupOf(a), backupOf(b)
	if first == second {
		t.Fatal("hosts share a backup view")
	}
	first.OpenAsk()
	if !first.State.Ask || second.State.Ask {
		t.Fatal("view state escaped its assembly")
	}
}

func TestExtensionSettingsFollowHostPagesThenStableOrderAndCache(t *testing.T) {
	var pgs []modules.SettingsPage
	var secs []modules.SettingsSection
	for _, p := range []struct {
		id    string
		order int
	}{{"late", 30}, {"first", 10}, {"second", 10}} {
		id := p.id
		pgs = append(pgs, modules.SettingsPage{ID: id, Title: func() string { return id }, Label: id, Order: p.order})
		secs = append(secs, modules.SettingsSection{ID: id + "-content", Draw: func(c *ui.Context) { ui.Text(c, id) }})
	}
	mod := &testModule{
		meta:        modules.Meta{ID: "pages"},
		settingsPg:  pgs,
		settingsSec: secs,
	}
	a := newTestApp(backend.New(""), mod)
	defer a.Close()
	want := []string{"appearance", "extensions", "pages.first", "pages.second", "AI", "reminders", "pages.late", "backup.settings"}
	for i, id := range want {
		if a.prefTabs[i].id != id {
			t.Fatal(a.prefTabs)
		}
	}
	first := &a.prefTabs[0]
	pages, sections := &a.modViews.settingsPages[0], &a.modViews.sections[0]
	a.syncModules()
	a.syncModules()
	if first != &a.prefTabs[0] || pages != &a.modViews.settingsPages[0] || sections != &a.modViews.sections[0] {
		t.Fatal("unchanged host rebuilt derived settings")
	}
	pagesCount := len(a.modViews.settingsPages)
	requireExtension(t, a.modules.Set("pages", false))
	a.syncModules()
	if len(a.prefTabs) != len(want) || len(a.modViews.settingsPages) != pagesCount || slices.ContainsFunc(a.modViews.sections, func(s ownedSection) bool { return s.owner == "pages" }) {
		t.Fatal("disabled pages disappeared or kept sections", len(a.prefTabs), len(a.modViews.settingsPages), len(a.modViews.sections))
	}
	requireExtension(t, a.modules.Set("pages", true))
	a.syncModules()
	if len(a.prefTabs) != len(want) {
		t.Fatal("pages not restored")
	}
}

func TestNewHostPointsIsolatePanicsAndHidePartialDraws(t *testing.T) {
	for _, kind := range []string{"footer", "title", "tick", "leave", "settings", "pending-key", "pending-group", "pending-action", "overlay-open"} {
		t.Run(kind, func(t *testing.T) {
			boom := func() { panic("broken callback") }
			draw := func(c *ui.Context) {
				ui.Column(c).Children(func() { ui.Text(c, "partial failed contribution"); boom() })
			}
			broken := &testModule{meta: modules.Meta{ID: "broken"}}
			switch kind {
			case "footer":
				broken.footerItems = []modules.DrawItem{{ID: "item", Draw: draw}}
			case "title":
				broken.titleItems = []modules.DrawItem{{ID: "item", Draw: draw}}
			case "tick":
				broken.frameTickFn = func(*ui.Context) { boom() }
			case "leave":
				broken.beforeLeave = boom
			case "settings":
				broken.settingsPg = []modules.SettingsPage{{ID: "item", Title: func() string { return "Broken" }, Label: "broken"}}
				broken.settingsSec = []modules.SettingsSection{{ID: "preferences", PageKey: "broken.item", Draw: draw}}
			case "pending-key":
				broken.pendingKeyFn = func() string { boom(); return "" }
			case "pending-group":
				broken.pendingFn = func() []modules.PendingGroup { boom(); return nil }
			case "pending-action":
				broken.pendingFn = func() []modules.PendingGroup {
					return []modules.PendingGroup{{Items: []modules.PendingItem{{Key: "broken.item", Open: func(ui.Services) { boom() }}}}}
				}
			case "overlay-open":
				broken.overlays = []modules.Overlay{{ID: "item", Open: func() bool { boom(); return false }}}
			}
			a := newTestApp(backend.New(""), broken, &testModule{meta: modules.Meta{ID: "healthy"}})
			defer a.Close()
			tt := stillTester(func(c *ui.Context) {
				switch kind {
				case "footer":
					a.moduleFooter(c)
				case "title":
					a.moduleTitle(c)
				case "tick":
					a.moduleTicks(c)
				case "leave":
					a.moduleLeave()
				case "settings":
					a.moduleSettings(c, "broken.item")
				case "pending-key":
					a.modulePendingKey()
				case "pending-group":
					a.modulePendingGroups()
				case "pending-action":
					for _, g := range a.modulePendingGroups() {
						for _, it := range g.items {
							it.open(c.Services())
						}
					}
				case "overlay-open":
					a.moduleModalOpen()
				}
			}, 500, 400)
			tt.Frame()
			if len(a.modules.Errors("broken")) == 0 || !a.modules.Enabled("healthy") {
				t.Fatal("failure escaped owner")
			}
			if tt.HasText("partial failed contribution") {
				t.Fatal("failed subtree remained visible")
			}
		})
	}
}

func TestBackupSwitchRemovesAndRestoresEverySurfaceAndLifecycle(t *testing.T) {
	a, tt, _ := writingFixture(t, "雨停了。")
	dir := t.TempDir()
	backupOf(a).Configure(archive.Settings{Dir: dir, OnClose: true, Daily: true})
	for _, on := range []bool{false, true, false, true} {
		requireExtension(t, a.modules.Set("backup", on))
		tt.Frame()
		a.syncModules()
		_, line := tt.Find("备份状态")
		if line != on {
			t.Fatalf("footer on=%v visible=%v", on, line)
		}
		hasFooter := slices.ContainsFunc(a.modViews.footer, func(d ownedDraw) bool { return d.owner == "backup" })
		hasTitle := slices.ContainsFunc(a.modViews.titleItems, func(d ownedDraw) bool { return d.owner == "backup" })
		hasPending := slices.ContainsFunc(a.modViews.pending, func(p ownedPending) bool { return p.owner == "backup" })
		hasSec := slices.ContainsFunc(a.modViews.sections, func(s ownedSection) bool { return s.owner == "backup" })
		hasHooks := slices.ContainsFunc(a.modViews.hooks, func(h ownedHooks) bool { return h.owner == "backup" })
		if hasFooter != on || hasTitle != on || hasPending != on || hasSec != on || hasHooks != on {
			t.Fatalf("stale contribution cache: on=%v", on)
		}
		if on {
			waitBackup(t, a, tt)
			backupOf(a).RecordResult(archive.Settings{Dir: dir}, os.ErrNotExist)
			tt.Frame()
			if len(a.pendingGroups()) != 1 {
				t.Fatal("pending group not restored")
			}
			if _, ok := tt.Find("备份提示"); !ok {
				t.Fatal("warning not restored")
			}
		} else {
			if len(a.pendingGroups()) != 0 {
				t.Fatal("disabled pending group visible")
			}
			if _, ok := tt.Find("备份提示"); ok {
				t.Fatal("disabled warning visible")
			}
			before := zips(t, dir)
			a.moduleLeave()
			if zips(t, dir) != before {
				t.Fatal("disabled leave hook ran")
			}
		}
		a.openPrefs("backup.settings")
		tt.Frame()
		_, tab := tt.Find("设置-备份")
		if !tab {
			t.Fatal("disabled settings page disappeared")
		}
		if tt.HasText(backuptext.BackupTiming()) != on {
			t.Fatal("stale backup settings content", tt.Texts())
		}
		a.closePrefs()
		tt.Frame()
	}
	backupOf(a).State.Policy.ForgetFailure()
	a.moduleLeave()
	if zips(t, dir) != 1 {
		t.Fatal("restored leave hook did not run")
	}
}

func TestBackupFailureIgnoreIsClearedOnlyAfterSuccess(t *testing.T) {
	a, tt, _ := writingFixture(t, "雨停了。")
	s := archive.Settings{Dir: t.TempDir()}
	backupOf(a).Configure(s)
	backupOf(a).RecordResult(s, os.ErrNotExist)
	tt.Frame()
	groups := a.pendingGroups()
	if len(groups) != 1 {
		t.Fatal(groups)
	}
	key := groups[0].items[0].key
	a.write.ignored[key] = true
	a.write.ignoredVer++
	a.savePrefs()
	tt.Frame()
	if len(a.pendingGroups()) != 0 {
		t.Fatal("ignored failure still visible")
	}
	backupOf(a).RecordResult(s, os.ErrPermission)
	if !a.write.ignored[key] {
		t.Fatal("failure cleared ignore")
	}
	backupOf(a).RecordResult(s, nil)
	tt.Frame()
	if a.write.ignored[key] {
		t.Fatal("success retained ignore")
	}
	backupOf(a).RecordResult(s, os.ErrNotExist)
	tt.Frame()
	if len(a.pendingGroups()) != 1 {
		t.Fatal("next failure suppressed")
	}
	prefs, err := os.ReadFile(filepath.Join(a.Store.Root(), ".inkgo", "state.json"))
	if err != nil || strings.Contains(string(prefs), key) {
		t.Fatal("ignore not cleared on disk", err)
	}
}
