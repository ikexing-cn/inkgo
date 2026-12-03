package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/exportfmt"
	"writer/desk/kit"
	"writer/internal/testshot"
	"writer/locales"
	"writer/workspace"
)

func exportOpen(tt *ui.Tester) bool { return tt.HasText("Word") && tt.HasText("纯文本") }

func TestSharedTestAssemblyRegistersExportInCore(t *testing.T) {
	a := newApp("")
	defer a.Close()
	if _, ok := a.modules.Module("export"); ok {
		t.Fatal("export should be Core, not a module")
	}
	if cmdExport.available(a) {
		t.Fatal("export available on shelf")
	}
}

func closeExport(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
}

func runExport(t *testing.T, a *App) {
	t.Helper()
	if !cmdExport.available(a) {
		t.Fatal("export command unavailable")
	}
	cmdExport.run(a)
}

func choicesOf(t *testing.T, a *App) exportChoices {
	t.Helper()
	data, ok := a.modStore.LoadSetting(false, exportChoicesKey)
	if !ok {
		t.Fatal("export choices missing")
	}
	var v exportChoices
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func saveChoices(t *testing.T, a *App, v exportChoices) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	a.modStore.SaveSetting(false, exportChoicesKey, data)
}

func TestExportAlwaysInCoreMenusCommandsAndDialog(t *testing.T) {
	a, tt, _ := writingFixture(t, "灯灭了。")
	m := &kit.Menu{}
	a.fileMenu(m, func(f func()) func() { return f })
	title := false
	for _, r := range m.Rows {
		title = title || r.Label == "导出…"
	}
	_, system := flattenSystemMenu(a.SystemMenu())["export"]
	command := false
	for _, c := range a.commandList() {
		command = command || c.name(a) == "导出…"
	}
	if !title || !system || !command {
		t.Fatalf("title=%v system=%v command=%v", title, system, command)
	}
	runExport(t, a)
	tt.Frame()
	if !exportOpen(tt) {
		t.Fatal("dialog did not open")
	}
}

func TestExportTracksPageRefreshAndWorkChanges(t *testing.T) {
	a, tt, id := writingFixture(t, "一二三")
	runExport(t, a)

	if err := a.Store.RenameChapter(id, "磁盘新名"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Store.NewChapter("", "磁盘新章", false); err != nil {
		t.Fatal(err)
	}
	a.checkDisk()
	tt.Frame()
	if err := a.Store.TrashChapter(id); err != nil {
		t.Fatal(err)
	}
	a.checkDisk()
	tt.Frame()
	showPage(a, pageTalk)
	tt.Frame()
	if tt.HasText("本章") {
		t.Fatal("page change left a stale current chapter", tt.Texts())
	}
	entry := setting(a).Entries[0].ID
	if _, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpMove, Entry: entry, Place: workspace.PlaceDropped}}}); err != nil {
		t.Fatal(err)
	}
	sessionPath := filepath.Join(a.Store.Root(), "ext", "talk", "sessions", talkOf(a).Session+".jsonl")
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, []byte("{broken\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.refresh(); err == nil {
		t.Fatal("a later refresh error left the setting plan stale", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("设定"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("还没有已定的设定，不导出设定。") {
		t.Fatal("refresh error left the plan stale", tt.Texts())
	}
	if err := os.WriteFile(sessionPath, data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.refresh(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("还没有已定的设定，不导出设定。") {
		t.Fatal("setting refresh did not update the plan", tt.Texts())
	}
	other, err := workspace.Create(filepath.Join(t.TempDir(), "other"), "另一部", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
	if err := a.Open(other.Root()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if exportOpen(tt) {
		t.Fatal("switching works left the export dialog open")
	}
}

func TestExportOutlineFollowsGlobalAndBookSwitchWithoutLosingTick(t *testing.T) {
	for _, perBook := range []bool{false, true} {
		t.Run(map[bool]string{false: "global", true: "book"}[perBook], func(t *testing.T) {
			a, tt, _ := writingFixture(t, "Text")
			setChapterOutline(a, "Outline")
			v := exportChoices{}
			v.Outline, v.Text = true, true
			saveChoices(t, a, v)
			runExport(t, a)
			tt.Frame()
			flip := func(on bool) {
				t.Helper()
				if perBook {
					if err := a.modules.SetBook("story", on); err != nil {
						t.Fatal(err)
					}
				} else {
					a.setExtension("outline", on, false)
				}
				tt.Frame()
			}
			flip(false)
			if tt.HasText("大纲") || !tt.HasText(locales.ExportAboutText()) || tt.HasText("范围") {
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
			if !choicesOf(t, a).Outline {
				t.Fatal("stored tick cleared")
			}
			flip(true)
			if !tt.HasText("大纲") {
				t.Fatal(tt.Texts())
			}
			r, _ = tt.Find("取消")
			tt.ClickAt(r.X+r.W+32, r.Y+r.H/2)
			tt.Frame()
			if _, err := os.Stat(filepath.Join(a.Store.Root(), "导出", "测试作品-大纲.txt")); err != nil {
				t.Fatal("restored tick did not export", err)
			}
		})
	}
}

func TestShotExportOutlineOff(t *testing.T) {
	testshot.Dir(t)
	a, tt, _ := writingFixture(t, "雨一直没有停。")
	a.setExtension("outline", false, false)
	runExport(t, a)
	shot(t, tt, "ext-export-outline-off.png")
}

func TestExportPlanChangesWithChoices(t *testing.T) {
	a, tt, _ := writingFixture(t, "一二三")
	for _, title := range []string{"第二章", "第三章"} {
		if _, err := a.Store.NewChapter("", title, false); err != nil {
			t.Fatal(err)
		}
	}
	a.page = pageTalk
	tt.Frame()
	a.openExport()
	tt.Frame()
	x := &a.export
	x.plan.Skip["cache"] = "kept"
	tt.Frame()
	if x.plan.Skip["cache"] != "kept" {
		t.Fatal("drawing rebuilt the plan")
	}
	change := func(labels ...string) {
		t.Helper()
		x.plan.Skip["cache"] = "kept"
		for _, label := range labels {
			if label == "从" || label == "到" {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatal(label)
				}
				tt.ClickAt(r.X+30, r.Y+r.H+6+kit.HControl/2)
			} else if err := tt.Click(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			tt.Frame()
		}
		if x.plan.Skip["cache"] != "" {
			t.Fatal("choice did not rebuild the plan", labels)
		}
	}
	for _, label := range []string{"正文", "正文", "大纲", "大纲", "设定", "设定", "纯文本", "指定范围"} {
		change(label)
	}
	change("到", "第二章")
	change("从", "第三章")
	if x.selection.To != "第三章" || x.plan.Part != "第三章" {
		t.Fatal("end was not moved with the start", x.selection, x.plan)
	}
	change("从", "第一章")
	if x.plan.Part != "第一章至第三章" {
		t.Fatal(x.plan.Part)
	}
	change("Word")
}

func TestExportOpensWithWholeWorkAndDefaultProseChoices(t *testing.T) {
	a, tt, _ := writingFixture(t, "一二三")
	a.openExport()
	tt.Frame()
	x := &a.export
	if x.selection.Scope != exportfmt.ScopeWork || a.exportPreferences().Options != (exportfmt.Options{Prose: true}) {
		t.Fatal("incorrect initial export choices", x.selection, a.exportPreferences())
	}
	x.selection.Scope = exportfmt.ScopeChapter
	x.Open = false
	a.openExport()
	if x.selection.Scope != exportfmt.ScopeWork {
		t.Fatal("reopening retained the chapter scope")
	}
}

func TestOpenDialogReplansOnlyWhenBookVersionOrCurrentChapterChanges(t *testing.T) {
	a, tt, id := writingFixture(t, "一二三")
	a.openExport()
	a.exportPreferences().Setting = true
	a.replanExport()
	x := &a.export
	x.plan.Skip["cache"] = "kept"
	for range 4 {
		tt.Frame()
	}
	if x.plan.Skip["cache"] != "kept" {
		t.Fatal("unchanged frames rebuilt the plan")
	}
	if _, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "主角怕黑"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.book.ReloadSetting(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if x.plan.Skip["cache"] != "" || x.plan.Skip[exportfmt.SettingContent] != "" {
		t.Fatal("book version did not refresh setting plan", x.plan)
	}
	x.plan.Skip["cache"] = "kept"
	a.page = pageTalk
	tt.Frame()
	if x.plan.Current != "" || x.plan.Skip["cache"] != "" {
		t.Fatal("page change did not refresh plan")
	}
	a.page = pageWrite
	tt.Frame()
	if x.plan.Current != id {
		t.Fatal("chapter change did not refresh plan")
	}
}

func TestLaterLinesFromChapters(t *testing.T) {
	a, _, _ := writingFixture(t, "一二三")
	if _, err := a.Store.NewChapter("", "第2章：井沿", false); err != nil {
		t.Fatal(err)
	}
	three, err := a.Store.NewChapter("", "第3章：停电", false)
	if err != nil {
		t.Fatal(err)
	}
	added, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "配角，林晚的同事。左手总揣在兜里，从来不拿出来。"}}})
	if err != nil {
		t.Fatal(err)
	}
	id := added.Ops[0].Entry
	if _, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpChange, Entry: id, From: three, Place: workspace.PlaceBody, Text: "配角，学会了修灯。"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.book.ReloadTree(); err != nil {
		t.Fatal(err)
	}
	if err := a.book.ReloadSetting(); err != nil {
		t.Fatal(err)
	}
	e, _ := a.book.Setting().Entry(id)
	if got := exportLaterLines(a.book, e, workspace.Chinese); !slices.Equal(got, []string{"第3章起：配角，学会了修灯。"}) {
		t.Fatalf("exports %q", got)
	}
}

func TestExportKeepsTheWorksPenWhileProseIsHidden(t *testing.T) {
	a, _, _ := writingFixture(t, "雨下着。")
	work := a.Store.Work()
	work.Pen = "雨声"
	if err := a.Store.SaveWork(work); err != nil {
		t.Fatal(err)
	}
	a.exportPreferences().Prose, a.exportPreferences().Outline = false, true
	a.saveExportChoices()
	a.openExport()
	if a.export.pen != "雨声" || a.exportPreferences().Prose || !a.exportPreferences().Outline {
		t.Fatal("the pen name or why the outline cannot go", a.export.pen)
	}
}

func TestExportFallsBackWhileRangeIsHidden(t *testing.T) {
	a, _, id := writingFixture(t, "一二三")
	a.openExport()
	a.export.selection.Scope = exportfmt.ScopeChapter
	a.replanExport()
	if a.export.plan.Scope != exportfmt.ScopeChapter {
		t.Fatal(a.export.plan)
	}
	a.exportPreferences().Options = exportfmt.Options{Setting: true}
	a.page = pageTalk
	a.replanExport()
	if a.export.selection.Scope != exportfmt.ScopeWork || a.export.plan.Scope != exportfmt.ScopeWork {
		t.Fatal("hidden range did not follow the plan", a.export.selection, a.export.plan)
	}
	a.page = pageWrite
	_ = id
	a.exportPreferences().Prose = true
	a.replanExport()
	if a.export.selection.Scope != exportfmt.ScopeWork {
		t.Fatal(a.export.selection)
	}
}

func TestExportJSON(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		original := map[string]any{"pen": "雨声"}
		for i, key := range []string{"prose", "outline", "setting", "text"} {
			if mask&(1<<i) != 0 {
				original[key] = true
			}
		}
		data, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var e exportChoices
		if err := json.Unmarshal(data, &e); err != nil {
			t.Fatal(err)
		}
		if e.Options != (exportfmt.Options{Prose: mask&1 != 0, Outline: mask&2 != 0, Setting: mask&4 != 0, Text: mask&8 != 0}) || e.Pen != "雨声" {
			t.Fatal(e)
		}
		got, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(got, &decoded); err != nil {
			t.Fatal(err)
		}
		roundTrip, err := json.Marshal(decoded)
		if err != nil || string(roundTrip) != string(data) {
			t.Fatalf("%s != %s: %v", roundTrip, data, err)
		}
	}
}

func TestExportMappingsInBothLocales(t *testing.T) {
	tag := "zh-Hans"
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(testLocale) })
	for _, next := range []string{"zh-Hans", "en"} {
		tag = next
		pairs := [][2]string{}
		for i, got := range exportScopeLabels([]string{exportfmt.ScopeWork, exportfmt.ScopeVolume, exportfmt.ScopeChapter, exportfmt.ScopeSpan}) {
			pairs = append(pairs, [2]string{got, []string{locales.ExportRangeBook(), locales.ExportRangeVolume(), locales.ExportRangeChapter(), locales.ExportRangeCustom()}[i]})
		}
		for _, tc := range []struct {
			what, why, want string
		}{
			{exportfmt.ProseContent, exportfmt.SkipNoChapters, locales.ExportSkipBody()},
			{exportfmt.OutlineContent, exportfmt.SkipNoChapters, locales.ExportSkipOutlineNone()},
			{exportfmt.OutlineContent, exportfmt.SkipNoOutlines, locales.ExportSkipOutlineEmpty()},
			{exportfmt.SettingContent, exportfmt.SkipNoLore, locales.ExportSkipSettings()},
		} {
			pairs = append(pairs, [2]string{exportSkipLabel(tc.what, tc.why), tc.want})
		}
		a, _, _ := writingFixture(t, "Text")
		for _, tc := range []struct {
			options exportfmt.Options
			want    string
		}{
			{exportfmt.Options{Prose: true, Outline: true}, locales.ExportAboutMany()},
			{exportfmt.Options{Setting: true}, locales.ExportAboutSettings()},
			{exportfmt.Options{Outline: true}, locales.ExportAboutOutline()},
			{exportfmt.Options{Prose: true, Text: true}, locales.ExportAboutText()},
			{exportfmt.Options{Prose: true}, locales.ExportAboutWord()},
		} {
			a.exportPreferences().Options = tc.options
			a.export.Open = true
			a.replanExport()
			pairs = append(pairs, [2]string{exportAboutLabel(a.export.plan.About), tc.want})
		}
		for _, pair := range pairs {
			if pair[0] != pair[1] || tag == "en" && strings.ContainsFunc(pair[0], func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				t.Fatal(tag, pair)
			}
		}
	}
}

func TestSpanExportFileNamesFollowInterfaceLanguage(t *testing.T) {
	tag := "zh-Hans"
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(testLocale) })
	for _, tc := range []struct{ lang, part string }{{"zh-Hans", "第一章至第三章"}, {"en", "第一章 to 第三章"}} {
		tag = tc.lang
		a, _, _ := writingFixture(t, "Text")
		if _, err := a.Store.NewChapter("", "第三章", false); err != nil {
			t.Fatal(err)
		}
		a.openExport()
		a.exportPreferences().Text = true
		a.export.selection = exportfmt.Selection{Scope: exportfmt.ScopeSpan, From: "第一章", To: "第三章"}
		a.replanExport()
		run := ui.NewTester(func(c *ui.Context) { a.runExportFiles(c, a.export.plan) }, 100, 100)
		run.Frame()
		path := filepath.Join(a.Store.Root(), "导出", "测试作品-"+tc.part+".txt")
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
