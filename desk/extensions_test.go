package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/config"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func requireExtension(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type testModule struct {
	meta         modules.Meta
	initFn       func(modules.Host) error
	startFn      func(*modules.Session) error
	stopFn       func()
	saveFn       func()
	cmds         []modules.Command
	pages        []modules.Page
	panes        []modules.PaneTab
	beside       []modules.DrawItem
	overlays     []modules.Overlay
	settingsPg   []modules.SettingsPage
	settingsSec  []modules.SettingsSection
	settingsDet  []modules.SettingsDetail
	selMenus     []modules.SelectionMenu
	footerItems  []modules.DrawItem
	titleItems   []modules.DrawItem
	frameTickFn  func(*ui.Context)
	beforeLeave  func()
	pendingKeyFn func() string
	pendingFn    func() []modules.PendingGroup
	host         modules.Host
}

func (m *testModule) Meta() modules.Meta { return m.meta }
func (m *testModule) Init(h modules.Host) error {
	m.host = h
	if m.initFn != nil {
		return m.initFn(h)
	}
	return nil
}
func (m *testModule) Start(s *modules.Session) error {
	if m.startFn != nil {
		return m.startFn(s)
	}
	return nil
}
func (m *testModule) Stop() {
	if m.stopFn != nil {
		m.stopFn()
	}
}
func (m *testModule) SaveState() {
	if m.saveFn != nil {
		m.saveFn()
	}
}
func (m *testModule) Commands() []modules.Command           { return m.cmds }
func (m *testModule) Pages() []modules.Page                 { return m.pages }
func (m *testModule) PaneTabs() []modules.PaneTab           { return m.panes }
func (m *testModule) BesideItems() []modules.DrawItem       { return m.beside }
func (m *testModule) Overlays() []modules.Overlay           { return m.overlays }
func (m *testModule) SettingsPages() []modules.SettingsPage { return m.settingsPg }
func (m *testModule) SettingsSections() []modules.SettingsSection {
	return m.settingsSec
}
func (m *testModule) SettingsDetails() []modules.SettingsDetail { return m.settingsDet }
func (m *testModule) BeforeEditor(*ui.Context)                  {}
func (m *testModule) BeforeProse(*ui.Context)                   {}
func (m *testModule) ChapterHead(*ui.Context)                   {}
func (m *testModule) ProseOverlays(*ui.Context)                 {}
func (m *testModule) ToolHints(*ui.Context)                     {}
func (m *testModule) Tools() []modules.Tool                     { return nil }
func (m *testModule) WritingKeys() []modules.WritingKey         { return nil }
func (m *testModule) SelectionButtons() []modules.SelectionButton {
	return nil
}
func (m *testModule) SelectionMenus(string) []modules.SelectionMenu { return m.selMenus }
func (m *testModule) Decorations() *modules.ProseMarkProvider       { return nil }
func (m *testModule) Completions() modules.NameProvider             { return nil }
func (m *testModule) Prediction() *modules.PredictionProvider       { return nil }
func (m *testModule) FooterItems() []modules.DrawItem               { return m.footerItems }
func (m *testModule) TitleItems() []modules.DrawItem                { return m.titleItems }
func (m *testModule) WordSuffix() *modules.CountSuffix              { return nil }
func (m *testModule) WordPopover(*ui.Context, ui.Element, bool)     {}
func (m *testModule) PendingKey() string {
	if m.pendingKeyFn != nil {
		return m.pendingKeyFn()
	}
	return ""
}
func (m *testModule) PendingGroups() []modules.PendingGroup {
	if m.pendingFn != nil {
		return m.pendingFn()
	}
	return nil
}
func (m *testModule) FrameTick(c *ui.Context) {
	if m.frameTickFn != nil {
		m.frameTickFn(c)
	}
}
func (m *testModule) WindowActivity(bool, bool) {}
func (m *testModule) ChapterOpened(string)      {}
func (m *testModule) BeforeChapterChange()      {}
func (m *testModule) BeforeLeave() {
	if m.beforeLeave != nil {
		m.beforeLeave()
	}
}
func (m *testModule) ChapterDirty(string) bool     { return false }
func (m *testModule) DiscardChapter(string)        {}
func (m *testModule) SaveEdits() error             { return nil }
func (m *testModule) LeaveQuestion(func()) bool    { return false }
func (m *testModule) RefreshViewState() error      { return nil }
func (m *testModule) PaneChanged(string)           {}
func (m *testModule) Activities() []modules.Activity { return nil }

func TestOverlaysDrawInRegistrationOrderEachFrameAndIsolatePanics(t *testing.T) {
	var calls []string
	mod := &testModule{
		meta: modules.Meta{ID: "layers"},
		overlays: []modules.Overlay{
			{ID: "one", Draw: func(*ui.Context) { calls = append(calls, "one") }},
			{ID: "two", Draw: func(*ui.Context) { calls = append(calls, "two") }},
		},
	}
	broken := &testModule{
		meta: modules.Meta{ID: "broken"},
		overlays: []modules.Overlay{
			{ID: "dialog", Draw: func(c *ui.Context) {
				ui.Column(c).Children(func() { ui.Text(c, "partial overlay"); panic("overlay failed") })
			}},
		},
	}
	a := newTestApp(backend.New(""), append(testModules(), mod, broken)...)
	defer a.Close()
	tt := stillTester(a.View, 1266, 780)
	for range 3 {
		calls = nil
		tt.Frame()
		if len(calls) < 2 || len(calls)%2 != 0 {
			t.Fatal(calls)
		}
		for i := 0; i < len(calls); i += 2 {
			if calls[i] != "one" || calls[i+1] != "two" {
				t.Fatal(calls)
			}
		}
		if tt.HasText("partial overlay") {
			t.Fatal("partial failed overlay visible")
		}
	}
	if len(a.modules.Errors("broken")) == 0 || !a.modules.Enabled("layers") {
		t.Fatal("overlay failure not isolated")
	}
}

func TestPhoneSwitchUpdatesEveryHostSurfaceWithoutRestart(t *testing.T) {
	a, tt, _ := writingFixture(t, "灯灭了。")
	for _, on := range []bool{false, true, false, true} {
		a.setExtension("phone", on, false)
		tt.Frame()
		m := &kit.Menu{}
		a.viewMenu(m, func(f func()) func() { return f })
		title := false
		for _, r := range m.Rows {
			title = title || r.Label == "手机预览"
		}
		_, system := flattenSystemMenu(a.SystemMenu())["phone.open"]
		command := false
		for _, c := range a.commandList() {
			command = command || c.name(a) == "手机预览"
		}
		_, tab := tt.Find("右栏-预览")
		if title != on || system != on || command != on || tab != on {
			t.Fatalf("on=%v title=%v system=%v command=%v tab=%v", on, title, system, command, tab)
		}
	}
}

func TestPaneDrawPanicHidesPartialFrameAndOnlyStopsItsExtension(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "ai.json")
	stopped := 0
	mod := &testModule{
		meta: modules.Meta{ID: "broken"},
		panes: []modules.PaneTab{{
			ID:    "pane",
			Title: func() string { return "Broken" },
			Draw: func(c *ui.Context) {
				ui.Column(c).Children(func() { ui.Text(c, "partial draw"); panic("draw failed") })
			},
		}},
		stopFn: func() { stopped++ },
	}
	a := newTestApp(backend.New(configPath), append(testModules(), mod)...)
	defer a.Close()
	root := extensionBook(t)
	requireExtension(t, a.Open(root))
	a.page = pageWrite
	stopped = 0
	a.doc.tab = "pane"
	tt := stillTester(a.View, 1266, 780)
	tt.Frame()
	tt.Frame()
	if len(a.modules.Errors("broken")) == 0 || !a.modules.Enabled("extras") {
		t.Fatal("failure spread or was ignored")
	}
	if !strings.Contains(a.errorText(), "draw failed") {
		t.Fatal("no failure toast", a.errorText())
	}
	if _, ok := tt.Find("右栏-预览"); !ok {
		t.Fatal("unrelated tab removed")
	}
	if tt.HasText("partial draw") {
		t.Fatal("partial draw visible")
	}
	requireExtension(t, a.modules.Set("broken", false))
	if stopped != 1 {
		t.Fatal("failed cleanup must run exactly once", stopped)
	}
}

func extensionBook(t *testing.T) string {
	t.Helper()
	s, err := workspace.Create(filepath.Join(t.TempDir(), "work"), "书", "网文", "zh-Hans")
	requireExtension(t, err)
	root := s.Root()
	requireExtension(t, s.Close())
	return root
}

func TestExtensionLocalSwitchAndSettingsPersistAcrossApps(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "ai.json")
	var host modules.Host
	mod := &testModule{
		meta:   modules.Meta{ID: "prefs"},
		initFn: func(h modules.Host) error { host = h; return nil },
	}
	a := newTestApp(backend.New(configPath), append(testModules(), mod)...)
	host.SaveSetting(false, "prefs", []byte(`{"size":17}`))
	requireExtension(t, a.modules.Set("extras", false))
	requireExtension(t, a.Close())
	var reloaded int
	mod2 := &testModule{
		meta: modules.Meta{ID: "prefs"},
		initFn: func(h modules.Host) error {
			if raw, ok := h.LoadSetting(false, "prefs"); ok {
				var v struct{ Size int }
				_ = json.Unmarshal(raw, &v)
				reloaded = v.Size
			}
			return nil
		},
	}
	b := newTestApp(backend.New(configPath), append(testModules(), mod2)...)
	defer b.Close()
	if b.modules.Own("extras") || reloaded != 17 {
		t.Fatal("local persistence lost", reloaded)
	}
	s, _, _, err := config.LoadSettings(config.SettingsPath(filepath.Dir(configPath)))
	requireExtension(t, err)
	var saved struct{ Size int }
	_ = json.Unmarshal(s.ModuleSettings["prefs"], &saved)
	if !reflect.DeepEqual(s.Off, []string{"extras"}) || saved.Size != 17 {
		t.Fatal(s)
	}
}

func TestExtensionBookSwitchAndSettingsPersistInWork(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "ai.json")
	root := extensionBook(t)
	var host modules.Host
	mod := &testModule{
		meta:   modules.Meta{ID: "prefs"},
		initFn: func(h modules.Host) error { host = h; return nil },
	}
	a := newTestApp(backend.New(configPath), append(testModules(), mod)...)
	requireExtension(t, a.Open(root))
	host.SaveSetting(true, "prefs", []byte(`{"word":"book value"}`))
	requireExtension(t, a.modules.SetBook("extras", false))
	requireExtension(t, a.Close())
	var reloaded string
	mod2 := &testModule{
		meta: modules.Meta{ID: "prefs"},
		startFn: func(*modules.Session) error {
			if raw, ok := host.LoadSetting(true, "prefs"); ok {
				var v struct{ Word string }
				_ = json.Unmarshal(raw, &v)
				reloaded = v.Word
			}
			return nil
		},
		initFn: func(h modules.Host) error { host = h; return nil },
	}
	b := newTestApp(backend.New(configPath), append(testModules(), mod2)...)
	defer b.Close()
	requireExtension(t, b.Open(root))
	if b.modules.Own("extras") || reloaded != "book value" {
		t.Fatal("book persistence lost", reloaded)
	}
	if on, ok := b.modules.BookOverride("extras"); !ok || on {
		t.Fatal("override lost")
	}
	data, err := os.ReadFile(config.BookStatePath(root))
	requireExtension(t, err)
	if !strings.Contains(string(data), "book value") {
		t.Fatal(string(data))
	}
}

func TestUnreadableExtensionFileIsEmptyReportedAndNotRewritten(t *testing.T) {
	for _, book := range []bool{false, true} {
		t.Run(map[bool]string{false: "local", true: "book"}[book], func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "ai.json")
			root := extensionBook(t)
			file := config.SettingsPath(filepath.Dir(configPath))
			if book {
				file = config.BookStatePath(root)
				requireExtension(t, os.MkdirAll(filepath.Dir(file), config.DirPerm))
			}
			damaged := []byte("{ broken JSON")
			requireExtension(t, os.WriteFile(file, damaged, config.FilePerm))
			a := newTestApp(backend.New(configPath), testModules()...)
			defer a.Close()
			if book {
				requireExtension(t, a.Open(root))
			}
			tt := stillTester(a.View, 1266, 780)
			tt.Frame()
			if !a.modules.Own("extras") || a.errorText() == "" {
				t.Fatal("bad file not empty or unreported")
			}
			data, err := os.ReadFile(file)
			requireExtension(t, err)
			if string(data) != string(damaged) {
				t.Fatalf("bad file overwritten on read: %q", data)
			}
			if book {
				requireExtension(t, a.modules.SetBook("extras", false))
			} else {
				requireExtension(t, a.modules.Set("extras", false))
			}
			data, err = os.ReadFile(file)
			requireExtension(t, err)
			if !json.Valid(data) {
				t.Fatal("explicit save did not replace damaged file")
			}
			backup, err := os.ReadFile(file + ".unreadable")
			requireExtension(t, err)
			if string(backup) != string(damaged) {
				t.Fatalf(".unreadable = %q, want %q", backup, damaged)
			}
		})
	}
}

func TestBookSwitchStopsAndStartsEachSessionOnceAndShelfCloses(t *testing.T) {
	var calls []string
	var curDir string
	mod := &testModule{
		meta: modules.Meta{ID: "count"},
		startFn: func(s *modules.Session) error {
			curDir = s.Book().Dir
			calls = append(calls, "+"+curDir)
			return nil
		},
		stopFn: func() { calls = append(calls, "-"+curDir) },
	}
	a := newTestApp(backend.New(""), append(testModules(), mod)...)
	defer a.Close()
	first, second := extensionBook(t), extensionBook(t)
	calls = nil
	requireExtension(t, a.Open(first))
	if !reflect.DeepEqual(calls, []string{"-", "+" + first}) {
		t.Fatal(calls)
	}
	calls = nil
	requireExtension(t, a.Open(second))
	if !reflect.DeepEqual(calls, []string{"-" + first, "+" + second}) {
		t.Fatal(calls)
	}
	calls = nil
	a.closeWork()
	if !reflect.DeepEqual(calls, []string{"-" + second, "+"}) {
		t.Fatal(calls)
	}
	calls = nil
	requireExtension(t, a.Open(second))
	if !reflect.DeepEqual(calls, []string{"-", "+" + second}) {
		t.Fatal("reopening closed book lost session", calls)
	}
}

func TestExtensionCommandsUseKeysHelpMenusAndCallIsolation(t *testing.T) {
	ran := 0
	mod := &testModule{
		meta: modules.Meta{ID: "keys"},
		cmds: []modules.Command{{
			ID: "act", Name: func() string { return "Extension action" }, Run: func() { ran++ },
			Key: ui.KeyK, Mods: ui.Ctrl, OnMac: true, MacKey: ui.KeyK, MacMods: ui.Super,
			Menu: modules.MenuPosition{Menu: modules.MenuView, After: "pane"},
		}},
	}
	a := newTestApp(backend.New(""), append(testModules(), mod)...)
	defer a.Close()
	tt := stillTester(a.View, 1266, 780)
	tt.Frame()
	mods := ui.Ctrl
	if onMacOS {
		mods = ui.Super
	}
	tt.Key(mods, ui.KeyK)
	tt.Frame()
	if ran != 1 {
		t.Fatal("extension shortcut not dispatched", ran)
	}
	a.QueueSystemMenu("act")
	tt.Frame()
	if ran != 2 {
		t.Fatal("system menu not dispatched", ran)
	}
	a.keysOpen = true
	tt.Frame()
	if !tt.HasText("Extension action") {
		t.Fatal("extension missing from help")
	}
	requireExtension(t, a.modules.Set("keys", false))
	tt.Frame()
	if tt.HasText("Extension action") {
		t.Fatal("disabled command remains in help")
	}
}

func TestExtensionCommandPanicIsReportedAndDoesNotCrash(t *testing.T) {
	mod := &testModule{
		meta: modules.Meta{ID: "broken"},
		cmds: []modules.Command{{
			ID: "act", Name: func() string { return "Broken" }, Run: func() { panic("command failed") },
			Menu: modules.MenuPosition{Menu: modules.MenuView},
		}},
	}
	a := newTestApp(backend.New(""), append(testModules(), mod)...)
	defer a.Close()
	tt := stillTester(a.View, 1266, 780)
	tt.Frame()
	a.QueueSystemMenu("act")
	tt.Frame()
	tt.Frame()
	if len(a.modules.Errors("broken")) == 0 || !strings.Contains(a.errorText(), "command failed") {
		t.Fatal("command failure not isolated")
	}
}

func TestContributedPaneTabsKeepAssemblyRegistrationOrderAndUnknownPrefsFallBack(t *testing.T) {
	makeModule := func(id string) modules.Module {
		return &testModule{
			meta: modules.Meta{ID: id},
			panes: []modules.PaneTab{
				{ID: id + ".one", Title: func() string { return "one" }},
				{ID: id + ".two", Title: func() string { return "two" }},
			},
		}
	}
	a := newTestApp(backend.New(""), append(testModules(), makeModule("second"), makeModule("first"))...)
	defer a.Close()
	var ids []paneTab
	for _, p := range a.paneTabs {
		if !strings.HasPrefix(string(p.id), "second.") && !strings.HasPrefix(string(p.id), "first.") {
			continue
		}
		ids = append(ids, p.id)
	}
	if !reflect.DeepEqual(ids, []paneTab{"second.one", "second.two", "first.one", "first.two"}) {
		t.Fatal(ids)
	}
	root := extensionBook(t)
	requireExtension(t, a.Open(root))
	a.doc.tab = "first.two"
	requireExtension(t, a.savePrefs())
	a.loadPrefs()
	if a.doc.tab != "first.two" {
		t.Fatal("contributed ID not restored")
	}
	requireExtension(t, a.modules.Set("first", false))
	a.syncModules()
	a.loadPrefs()
	if a.doc.tab != paneMargin {
		t.Fatal("unknown ID did not fall back", a.doc.tab)
	}
}

func TestExtensionPlatformOnlyShortcutsUseEffectiveBinding(t *testing.T) {
	macRuns, otherRuns := 0, 0
	mod := &testModule{
		meta: modules.Meta{ID: "keys"},
		cmds: []modules.Command{
			{ID: "mac", Name: func() string { return "Mac action" }, OnMac: true, MacKey: ui.KeyK, MacMods: ui.Super, Run: func() { macRuns++ }},
			{ID: "other", Name: func() string { return "Other action" }, Key: ui.KeyK, Mods: ui.Ctrl, OnMac: true, Run: func() { otherRuns++ }},
		},
	}
	old := onMacOS
	defer func() { onMacOS = old }()
	a := newTestApp(backend.New(""), append(testModules(), mod)...)
	defer a.Close()
	tt := stillTester(a.View, 1266, 780)
	onMacOS = true
	tt.Frame()
	tt.Key(ui.Super, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyK)
	if macRuns != 1 || otherRuns != 0 {
		t.Fatal("macOS binding not respected", macRuns, otherRuns)
	}
	onMacOS = false
	tt.Frame()
	tt.Key(ui.Super, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyK)
	if macRuns != 1 || otherRuns != 1 {
		t.Fatal("other platform binding not respected", macRuns, otherRuns)
	}
}

func TestUnchangedFramesReuseExtensionTables(t *testing.T) {
	a, tt, _ := writingFixture(t, "灯灭了。")
	commands, tabs, system, view := a.moduleCommands(), a.paneTabs, a.systemCommands(), a.viewCommands()
	list, help := a.commandList(), a.commandHelp()
	file, overlays := a.fileCommands(), a.modViews.overlay
	changes := a.modules.Changes()
	for range 6 {
		tt.Frame()
		a.SystemMenu()
		if &file[0] != &a.fileCommands()[0] || &overlays[0] != &a.modViews.overlay[0] || a.modules.Changes() != changes || &commands[0] != &a.moduleCommands()[0] || commands[0].cmd != a.moduleCommands()[0].cmd || &tabs[0] != &a.paneTabs[0] || &system[0] != &a.systemCommands()[0] || &view[0] != &a.viewCommands()[0] || &list[0] != &a.commandList()[0] || &help[0] != &a.commandHelp()[0] {
			t.Fatal("unchanged frame rebuilt extension tables")
		}
	}
	if allocs := testing.AllocsPerRun(50, func() {
		a.moduleCommands()
		a.commandList()
		a.commandHelp()
		a.systemCommands()
		a.viewCommands()
		a.fileCommands()
		a.syncModules()
	}); allocs != 0 {
		t.Fatal("cached reads allocated", allocs)
	}
	a.setExtension("phone", false, false)
	tt.Frame()
	if slices.ContainsFunc(a.moduleCommands(), func(c *ownedCommand) bool { return c.id == "phone.open" }) {
		t.Fatal("changed revision did not refresh tables")
	}
	a.setExtension("phone", true, false)
	tt.Frame()
	if &commands[0] == &a.moduleCommands()[0] {
		t.Fatal("new revision reused stale command table")
	}
}

func TestExtensionFailureToastsUseLocalizedNamesAndOriginalErrors(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv("MYGO_LOCALE", lang)
			name := func() string { return "阅读预览" }
			mod := &testModule{
				meta: modules.Meta{ID: "broken", Name: name},
				cmds: []modules.Command{{
					ID: "fail", Name: name, Run: func() { panic("original failure") },
					Menu: modules.MenuPosition{Menu: modules.MenuView},
				}},
			}
			a := newTestApp(backend.New(""), append(testModules(), mod)...)
			defer a.Close()
			tt := stillTester(a.View, 1266, 780)
			tt.Frame()
			a.QueueSystemMenu("fail")
			tt.Frame()
			tt.Frame()
			if a.errorText() != locales.ExtFailed(name(), "panic: original failure") {
				t.Fatal(a.errorText())
			}
			errs := a.modules.Errors("broken")
			if len(errs) != 1 || errs[0].Op == "" || errs[0].Stage == "" {
				t.Fatal("technical location missing from ledger", errs)
			}
		})
	}
}

func TestUnreadableExtensionFileUsesLocalizedDefaultNotice(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv("MYGO_LOCALE", lang)
			dir := t.TempDir()
			path := config.SettingsPath(dir)
			data := []byte("{broken")
			requireExtension(t, os.WriteFile(path, data, 0644))
			_, _, _, loadErr := config.LoadSettings(path)
			var notices []error
			s := newModuleStore(&App{Settings: Settings{configFile: filepath.Join(dir, "ai.json"), settingsFile: path}}, func(err error) { notices = append(notices, err) })
			s.LoadSetting(false, "phone.typesetting")
			if len(notices) != 1 || notices[0].Error() != locales.ExtFileUnreadable(loadErr.Error()) {
				t.Fatal(notices)
			}
		})
	}
}

func TestHostModelSelectionsPersistInBookStateWithoutClobberingPrefs(t *testing.T) {
	a, _, _ := writingFixture(t, "正文。")
	a.doc.width = 420
	requireExtension(t, a.savePrefs())
	requireExtension(t, a.modules.SetBook("extras", false))
	h := deskHost{a}
	disc := workspace.Selection{Provider: "deepseek", Model: "deepseek-chat", Effort: "low"}
	writ := workspace.Selection{Provider: "anthropic", Model: "claude-sonnet", Effort: "high"}
	requireExtension(t, h.SaveModelSelections(disc, writ))
	gotD, gotW := h.ModelSelections()
	if gotD != disc || gotW != writ {
		t.Fatalf("got (%+v, %+v), want (%+v, %+v)", gotD, gotW, disc, writ)
	}
	// Saving desk prefs afterwards preserves ModelSelections and book Switches.
	a.doc.hidden = true
	requireExtension(t, a.savePrefs())
	gotD, gotW = h.ModelSelections()
	if gotD != disc || gotW != writ {
		t.Fatalf("after savePrefs got (%+v, %+v)", gotD, gotW)
	}
	if on, ok := a.modules.BookOverride("extras"); !ok || on {
		t.Fatal("book switch lost after SaveModelSelections/savePrefs")
	}
	// ModelSelections serves from memory without re-reading state.json per frame.
	requireExtension(t, os.WriteFile(a.Store.StatePath(), []byte("{corrupt"), 0600))
	gotD, gotW = h.ModelSelections()
	if gotD != disc || gotW != writ {
		t.Fatalf("expected cached selections without disk read, got (%+v, %+v)", gotD, gotW)
	}
	a.closeWork()
	gotD, gotW = h.ModelSelections()
	if gotD != (workspace.Selection{}) || gotW != (workspace.Selection{}) {
		t.Fatalf("closeWork did not clear cached selections: (%+v, %+v)", gotD, gotW)
	}
}

func TestTitleAndSystemViewMenusShareExtensionOrdering(t *testing.T) {
	specs := []struct{ id, after string }{{"first", "focus"}, {"before", "pane"}, {"second", "focus"}, {"zoom", "zoom-reset"}, {"last", "unknown"}}
	var cmds []modules.Command
	for _, s := range specs {
		id := s.id
		cmds = append(cmds, modules.Command{
			ID:   id,
			Name: func() string { return id },
			Menu: modules.MenuPosition{Menu: modules.MenuView, After: s.after},
		})
	}
	mod := &testModule{meta: modules.Meta{ID: "menus"}, cmds: cmds}
	a := newTestApp(backend.New(""), append(testModules(), mod)...)
	defer a.Close()
	var expected, title, system []string
	known := map[string]bool{}
	for _, row := range a.viewCommands() {
		if row.cmd != nil {
			expected = append(expected, row.cmd.name(a))
			known[row.id] = true
		}
	}
	menu := &kit.Menu{}
	a.viewMenu(menu, func(f func()) func() { return f })
	for _, row := range menu.Rows {
		if row.Kind == kit.RowItem {
			title = append(title, row.Label)
		}
	}
	for _, root := range a.SystemMenu() {
		if root.ID == "view" {
			for _, row := range root.Children {
				if known[row.ID] {
					system = append(system, row.Label)
				}
			}
		}
	}
	if !reflect.DeepEqual(title, expected) || !reflect.DeepEqual(system, expected) {
		t.Fatal("different menu ordering", expected, title, system)
	}
}

func TestOldBookExtensionSettingsAreIgnored(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".writer"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".writer", "ext.json"), []byte(`{"switches":{"lore":false},"settings":{"lore.example":42}}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := newModuleStore(&App{configFile: filepath.Join(t.TempDir(), "ai.json")}, func(err error) { t.Fatal(err) })
	switches, err := store.LoadBookSwitches(root)
	if err != nil || len(switches) != 0 {
		t.Fatal(switches, err)
	}
	if data, ok := store.LoadSetting(true, "lore.example"); ok {
		t.Fatalf("read legacy settings: %s", data)
	}
}
