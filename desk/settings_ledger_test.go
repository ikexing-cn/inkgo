package desk

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/internal/testshot"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/backend"
)

func ledgerFixture(t *testing.T, extra ...modules.Module) (*App, *ui.Tester, *int, *int) {
	t.Helper()
	first, second := new(int), new(int)
	rival := func(id, name string, n *int) modules.Module {
		return &testModule{
			meta: modules.Meta{ID: id, Name: func() string { return name }},
			cmds: []modules.Command{{
				ID: "key", Name: func() string { return name }, Key: ui.KeyA, Mods: ui.Ctrl | ui.Shift,
				HelpBefore: "new-chapter", HelpGroup: locales.HelpGroupWrite, Run: func() { *n++ },
			}},
		}
	}
	saveRival := &testModule{
		meta: modules.Meta{ID: "saverival", Name: locales.ModClassic},
		cmds: []modules.Command{{
			ID: "save", Name: locales.ModClassic, Key: ui.KeyS, Mods: modCmd,
			Menu: modules.MenuPosition{Menu: modules.MenuFile}, Run: func() { *second++ },
		}},
	}
	mods := append(testModules(), saveRival, rival("vertical", "Vertical", first), rival("classic", "Classic", second), &testModule{meta: modules.Meta{ID: "brokenledger", Name: func() string { return "Broken" }}})
	mods = append(mods, extra...)
	a := newTestApp(backend.New(filepath.Join(t.TempDir(), "ai.json")), mods...)
	t.Cleanup(func() { a.Close() })
	requireExtension(t, a.Open(extensionBook(t)))
	tt := stillTester(a.View, 1266, 780)
	return a, tt, first, second
}

func showLedger(a *App, tt *ui.Tester, id string) {
	a.openPrefs("extensions")
	a.settings.ext = id
	tt.Frame()
}

func waitLedger(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		tt.Frame()
		if a.modData.completed == a.modData.generation {
			tt.Frame()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("ledger worker did not finish")
}

func TestLedgerPartsOffSharedDataAndErrors(t *testing.T) {
	a, tt, _, _ := ledgerFixture(t)
	book, _ := a.modules.DataPaths("story")
	requireExtension(t, os.MkdirAll(book, 0755))
	requireExtension(t, os.WriteFile(filepath.Join(book, "ledger-fixture"), make([]byte, 12800), 0600))
	showLedger(a, tt, "story")
	waitLedger(t, a, tt)
	if !tt.HasText(locales.ModLedgerAdds()) || !tt.HasText(locales.ModLedgerData()) || tt.HasText(locales.ModLedgerErrors()) || tt.HasText(locales.ModLedgerInjected()) {
		t.Fatal(tt.Texts())
	}
	localBook, err := a.Store.LocalExtDir("extras")
	requireExtension(t, err)
	requireExtension(t, os.MkdirAll(localBook, 0755))
	requireExtension(t, os.WriteFile(filepath.Join(localBook, "ledger-fixture"), make([]byte, 400), 0600))
	_, global := a.modules.DataPaths("extras")
	requireExtension(t, os.MkdirAll(global, 0755))
	requireExtension(t, os.WriteFile(filepath.Join(global, "ledger-fixture"), make([]byte, 500), 0600))
	showLedger(a, tt, "extras")
	waitLedger(t, a, tt)
	found := false
	locals := 0
	for _, row := range a.modData.rows[a.modData.page] {
		if row.local {
			locals++
		}
		if row.path == "ext/extras" && row.local && row.size >= 900 {
			found = true
		}
	}
	if !found || locals != 1 {
		t.Fatal("machine data must be totaled into one row")
	}
	showLedger(a, tt, "brokenledger")
	if tt.HasText(locales.ModLedgerAdds()) || tt.HasText(locales.ModLedgerData()) {
		t.Fatal(tt.Texts())
	}
	_ = a.modules.Guard("brokenledger", "first", func() { panic(errors.New("first failure")) })
	requireExtension(t, a.modules.Set("brokenledger", false))
	requireExtension(t, a.modules.Set("brokenledger", true))
	_ = a.modules.Guard("brokenledger", "second", func() { panic("second failure") })
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "first failure") || !strings.Contains(texts, "second failure") || strings.Index(texts, "second failure") > strings.Index(texts, "first failure") || !strings.Contains(texts, locales.TimeTodayDay()) {
		t.Fatal(texts)
	}
	a.openPrefs("reminders")
	tt.Frame()
	if tt.HasText(locales.ModLedgerAdds()) || tt.HasText(locales.ModLedgerErrors()) {
		t.Fatal(tt.Texts())
	}
}

func TestLedgerDataWorkerCachesAndRefreshesOnOpening(t *testing.T) {
	dir := t.TempDir()
	local := t.TempDir()
	file := filepath.Join(dir, "data")
	requireExtension(t, os.WriteFile(file, make([]byte, 12800), 0600))
	requireExtension(t, os.MkdirAll(filepath.Join(local, "ext", "sample"), 0755))
	requireExtension(t, os.WriteFile(filepath.Join(local, "ext", "sample", "data"), make([]byte, 400), 0600))
	goroutine := func() string {
		var b [80]byte
		n := runtime.Stack(b[:], false)
		return strings.Fields(string(b[:n]))[1]
	}
	frameID := goroutine()
	var calls atomic.Int32
	var onFrame atomic.Bool
	reg, err := modules.NewRegistry(modules.RegistryOptions{
		LocalRoot: local,
		BookDir: func(string, string) (string, error) {
			calls.Add(1)
			if goroutine() == frameID {
				onFrame.Store(true)
			}
			return dir, nil
		},
	}, nil, &testModule{meta: modules.Meta{ID: "sample"}})
	requireExtension(t, err)
	defer reg.Close()
	requireExtension(t, reg.Open(dir))
	a := &App{modules: reg}
	tt := stillTester(func(c *ui.Context) { a.jobs.poll(); a.refreshModuleData(c, "sample") }, 500, 400)
	waitLedger(t, a, tt)
	rows := a.modData.rows[a.modData.page]
	if onFrame.Load() || len(rows) != 2 || rows[0].size != 12800 || rows[1].size != 400 || !rows[1].local {
		t.Fatal(onFrame.Load(), rows)
	}
	before := calls.Load()
	requireExtension(t, os.WriteFile(file, make([]byte, 1024), 0600))
	for range 5 {
		tt.Frame()
	}
	if calls.Load() != before || a.modData.rows[a.modData.page][0].size != 12800 {
		t.Fatal("steady frame did filesystem work")
	}
	a.modData.page = ""
	tt.Frame()
	waitLedger(t, a, tt)
	if a.modData.rows[a.modData.page][0].size != 1024 {
		t.Fatal("opening did not refresh")
	}
}

func TestLedgerPaneAddsTitle(t *testing.T) {
	mod := &testModule{
		meta:  modules.Meta{ID: "named"},
		panes: []modules.PaneTab{{ID: "pane", Title: func() string { return "Declared pane" }}},
	}
	a := newTestApp(backend.New(""), mod)
	defer a.Close()
	a.syncModules()
	a.settings.tab = "extensions"
	a.settings.ext = "named"
	tt := stillTester(func(c *ui.Context) { a.moduleDetailSection(c, "named") }, 600, 400)
	if !tt.HasText(locales.ModAdds("pane", "Declared pane")) {
		t.Fatal(tt.Texts())
	}
}

func TestShortcutWinnerOnlyHostSaveAndLanguageSwitch(t *testing.T) {
	a, tt, first, second := ledgerFixture(t)
	a.keysOpen = true
	tt.Frame()
	for _, lang := range []string{"zh-Hans", "en"} {
		i18n.SetLocaleFunc(func() string { return lang })
		a.localeRevision.Add(1)
		tt.Frame()
		want := locales.KeysConflict("Classic", "Vertical")
		texts := strings.Join(paintedTexts(tt), "\n")
		if strings.Count(texts, want) != 1 {
			t.Fatal("clash must occur once", texts)
		}
		saveClash := locales.KeysConflict(locales.ModClassic(), locales.CmdSave())
		if !strings.Contains(texts, saveClash) {
			t.Fatal("host save clash missing", texts, saveClash)
		}
		for _, cmd := range a.moduleCommands() {
			if (cmd.owner == "classic" && cmd.id == "key") || (cmd.owner == "saverival" && cmd.id == "save") {
				if cmd.cmd.keys() != "" || systemAccelerator(cmd.cmd) != "" {
					t.Fatal("loser retained accelerator")
				}
			}
		}
	}
	t.Cleanup(func() { i18n.SetLocaleFunc(testLocale) })
	a.keysOpen = false
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyS)
	tt.Frame()
	if *second != 0 {
		t.Fatal("host save loser fired")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	tt.Frame()
	if *first != 1 || *second != 0 {
		t.Fatal(*first, *second)
	}
}

func TestShotExtensionLedger(t *testing.T) {
	testshot.Dir(t)
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			i18n.SetLocaleFunc(func() string { return lang })
			t.Cleanup(func() { i18n.SetLocaleFunc(testLocale) })
			a, tt, _, _ := ledgerFixture(t)
			book, _ := a.modules.DataPaths("story")
			requireExtension(t, os.MkdirAll(book, 0755))
			requireExtension(t, os.WriteFile(filepath.Join(book, "ledger-fixture"), make([]byte, 12800), 0600))
			showLedger(a, tt, "story")
			waitLedger(t, a, tt)
			shot(t, tt, "ledger-lore-"+lang+".png")
			_ = a.modules.Guard("brokenledger", "draw", func() { panic("draw failed") })
			showLedger(a, tt, "brokenledger")
			shot(t, tt, "ledger-error-"+lang+".png")
			a.SetError(nil)
			a.closePrefs()
			requireExtension(t, a.modules.Set("saverival", false))
			a.keysOpen = true
			tt.Frame()
			shot(t, tt, "ledger-keys-"+lang+".png")
			requireExtension(t, a.modules.Set("saverival", true))
			tt.Frame()
			shot(t, tt, "ledger-keys-save-"+lang+".png")
		})
	}
}
