package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/internal/testshot"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/backup/archive"
	"writer/modules/backup/backuptext"
)

func extensionSettingsFixture(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	mods := append(testModules(),
		&testModule{meta: modules.Meta{
			ID: "source", BookSwitch: true,
			Name: func() string { return "前置功能" }, Desc: func() string { return "提供资料。" },
		}},
		&testModule{meta: modules.Meta{
			ID: "consumer", BookSwitch: true,
			Name: func() string { return "使用资料" }, Desc: func() string { return "读取资料。" }, OffNote: func() string { return "已停止读取。" },
			Requires: []string{"source"},
		}},
		&testModule{meta: modules.Meta{
			ID: "unused",
			Name: func() string { return "闲置基础" },
		}},
	)
	a := newTestApp(backend.New(filepath.Join(t.TempDir(), "ai.json")), mods...)
	t.Cleanup(func() { a.Close() })
	requireExtension(t, a.Open(extensionBook(t)))
	a.openPrefs("extensions")
	return a, stillTester(a.View, 1266, 780)
}

func extensionDetails(t *testing.T, a *App, tt *ui.Tester, id string) {
	t.Helper()
	a.openPrefs("extensions")
	tt.Frame()
	r := find(t, tt, "扩展-"+id)
	if r.Y > 650 {
		tt.Scroll(750, 500, 0, r.Y-550)
		tt.Frame()
	}
	if r.Y < 180 {
		tt.Scroll(750, 500, 0, r.Y-250)
		tt.Frame()
	}
	click(t, tt, "扩展-"+id)
}

func TestExtensionOverviewListsOnlyAssemblyInOrderAndResetsDetails(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	want := []string{"story", "backup", "extras", "source", "consumer", "unused", "ai"}
	if !slices.Equal(a.modViews.overviewIDs, want) {
		t.Fatal(a.modViews.overviewIDs, want)
	}
	if _, ok := tt.Find("扩展-missing"); ok {
		t.Fatal(tt.Texts())
	}
	for _, id := range a.modViews.overviewIDs {
		find(t, tt, "扩展-"+id)
	}
	left, right := find(t, tt, "扩展-story"), find(t, tt, "扩展-backup")
	if left.Y != right.Y || left.W != right.W || left.X >= right.X {
		t.Fatal("overview is not two equal columns", left, right)
	}
	// Cached host snapshots remain the same across unchanged frames.
	first := &a.modViews.metas[0]
	requires := a.modViews.moduleViews["consumer"].meta.Requires
	tt.Frame()
	if first != &a.modViews.metas[0] || &requires[0] != &a.modViews.moduleViews["consumer"].meta.Requires[0] {
		t.Fatal("rebuilt snapshots")
	}
	requireExtension(t, a.modules.Set("source", false))
	tt.Frame()
	if !tt.HasText(locales.ModOff()) || a.modViews.moduleViews["consumer"].active {
		t.Fatal("inactive dependency not reflected")
	}
	click(t, tt, "扩展-consumer")
	if a.settings.ext != "consumer" || a.settings.tab != "extensions" {
		t.Fatal(a.settings)
	}
	hasText(t, tt, "›")
	find(t, tt, "扩展总览")
	click(t, tt, "扩展总览")
	if a.settings.ext != "" {
		t.Fatal(a.settings)
	}
	if _, ok := tt.Find("扩展-consumer"); !ok {
		t.Fatal("breadcrumb did not return to overview")
	}
	click(t, tt, "扩展-story", "设置-外观", "设置-扩展")
	if a.settings.ext != "" {
		t.Fatal(a.settings)
	}
	click(t, tt, "扩展-story", locales.SettingsClose())
	a.openPrefs("extensions")
	tt.Frame()
	if a.settings.ext != "" {
		t.Fatal(a.settings)
	}
	click(t, tt, "扩展-story")
	a.closeWork()
	if a.settings.ext != "" {
		t.Fatal("work detail survived leaving")
	}
}

func TestExtensionHeaderExplainsDescriptionOffRequiredAndNeededBy(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	extensionDetails(t, a, tt, "consumer")
	hasText(t, tt, "读取资料。")
	hasText(t, tt, locales.ModNeeds("前置功能"))
	if tt.HasText("已停止读取。") {
		t.Fatal("off explanation while on")
	}
	click(t, tt, "扩展开关-consumer")
	hasText(t, tt, "已停止读取。")
	if a.settings.ext != "consumer" || a.settings.askExt {
		t.Fatal(a.settings)
	}
}

func TestExtensionCascadeAsksCancelsPreservesOwnSwitchesAndShadesOnce(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	extensionDetails(t, a, tt, "source")
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
		img := tt.Image()
		bounds := img.Bounds()
		corner := img.At(3, bounds.Max.Y-3)
		click(t, tt, "扩展开关-source")
		hasText(t, tt, locales.ModAskOffTitle("前置功能"))
		hasText(t, tt, locales.ModAskOffAbout("使用资料"))
		if got := tt.Image().At(3, bounds.Max.Y-3); got != corner {
			t.Fatal("double shade", dark, got, corner)
		}
		click(t, tt, locales.CommonCancel())
		if !a.modules.Own("source") || !a.modules.Enabled("consumer") {
			t.Fatal("cancel changed switches")
		}
	}
	click(t, tt, "扩展开关-source", "扩展确认开关")
	if a.modules.Own("source") || !a.modules.Own("consumer") || a.modules.Enabled("consumer") {
		t.Fatal("cascade rewrote own choice")
	}
	click(t, tt, "扩展开关-source")
	if a.settings.askExt || !a.modules.Enabled("consumer") {
		t.Fatal("dependency did not resume")
	}
	extensionDetails(t, a, tt, "consumer")
	click(t, tt, "扩展开关-consumer")
	requireExtension(t, a.modules.Set("source", false))
	tt.Frame()
	click(t, tt, "扩展开关-consumer")
	hasText(t, tt, locales.ModAskOnAbout("前置功能"))
	click(t, tt, locales.CommonCancel())
	if a.modules.Own("consumer") || a.modules.Own("source") {
		t.Fatal("cancel enabled dependency")
	}
	click(t, tt, "扩展开关-consumer", "扩展确认开关")
	if !a.modules.Enabled("consumer") || !a.modules.Own("source") {
		t.Fatal("required dependency not enabled")
	}
}

func TestExtensionMoreScopesSwitchToBookPersistsAndRestoresLocalDefault(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	root := a.Store.Root()
	extensionDetails(t, a, tt, "extras")
	click(t, tt, "ext-more-extras", locales.ModBookOnlyOff())
	if on, ok := a.modules.BookOverride("extras"); !ok || on {
		t.Fatal("no book override")
	}
	hasText(t, tt, locales.ModBookOff())
	data, err := os.ReadFile(filepath.Join(root, ".inkgo", "state.json"))
	requireExtension(t, err)
	var saved struct {
		Switches map[string]bool `json:"switches"`
	}
	requireExtension(t, json.Unmarshal(data, &saved))
	if on, ok := saved.Switches["extras"]; !ok || on {
		t.Fatal(string(data))
	}
	// Header changes an existing override, leaving the machine's switch alone.
	click(t, tt, "扩展开关-extras")
	hasText(t, tt, locales.ModBookOn())
	click(t, tt, "扩展开关-extras")
	requireExtension(t, a.Open(extensionBook(t)))
	if !a.modules.Own("extras") {
		t.Fatal("local switch was changed")
	}
	requireExtension(t, a.Open(root))
	if a.modules.Own("extras") {
		t.Fatal("book override not reloaded")
	}
	extensionDetails(t, a, tt, "extras")
	click(t, tt, "ext-more-extras", locales.ModFollowLocal())
	if _, ok := a.modules.BookOverride("extras"); ok || !a.modules.Own("extras") || a.settings.askExt {
		t.Fatal("did not follow local")
	}
	data, err = os.ReadFile(filepath.Join(root, ".inkgo", "state.json"))
	requireExtension(t, err)
	if strings.Contains(string(data), "extras") {
		t.Fatal("default not persisted", string(data))
	}
	// Book cascade uses the same question and only overrides feature switches.
	extensionDetails(t, a, tt, "source")
	click(t, tt, "ext-more-source", locales.ModBookOnlyOff())
	if !a.settings.askExt || !a.settings.flipBook {
		t.Fatal("book cascade not asked")
	}
	click(t, tt, locales.CommonCancel())
	if _, ok := a.modules.BookOverride("source"); ok {
		t.Fatal("cancel persisted override")
	}
	click(t, tt, "ext-more-source", locales.ModBookOnlyOff(), "扩展确认开关")
	if a.modules.Enabled("consumer") || !a.modules.Own("consumer") {
		t.Fatal("book cascade choices lost")
	}
	extensionDetails(t, a, tt, "unused")
	if _, ok := tt.Find("ext-more-unused"); ok {
		t.Fatal("global-only module has book menu")
	}
	a.closeWork()
	extensionDetails(t, a, tt, "extras")
	if _, ok := tt.Find("ext-more-extras"); ok {
		t.Fatal("shelf has book menu")
	}
}

func TestExtensionWaitingKeepsOwnCheckPalesBoxAndNamesMissingRequirement(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	extensionDetails(t, a, tt, "consumer")
	r := find(t, tt, "扩展开关-consumer")
	before := tt.Image().At(int(r.X)+1, int(r.Y+r.H/2))
	requireExtension(t, a.modules.Set("source", false))
	tt.Frame()
	tt.Frame()
	v := a.modViews.moduleViews["consumer"]
	if !v.own || v.active || !slices.Equal(v.waits, []string{"source"}) {
		t.Fatal(v)
	}
	hasText(t, tt, locales.ModWaiting("前置功能"))
	if tt.HasText("已停止读取。") {
		t.Fatal("own switch confused with waiting")
	}
	if got := tt.Image().At(int(r.X)+1, int(r.Y+r.H/2)); got == before {
		t.Fatal("waiting box not pale")
	}
	// The warning uses the palette's amber, not the ordinary note color.
	img := tt.Image()
	amber := a.pal.Amber
	found := false
	for y := int(r.Y + r.H); y < int(r.Y+r.H)+100; y++ {
		for x := int(r.X); x < int(r.X)+500; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if uint8(cr>>8) == amber.R && uint8(cg>>8) == amber.G && uint8(cb>>8) == amber.B {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("missing amber warning")
	}
}

func TestExtensionBookEnableAsksAndOverridesOnlyThisBooksFeatures(t *testing.T) {
	a, tt := extensionSettingsFixture(t)
	requireExtension(t, a.modules.Set("consumer", false))
	requireExtension(t, a.modules.Set("source", false))
	extensionDetails(t, a, tt, "consumer")
	click(t, tt, "ext-more-consumer", locales.ModBookOnlyOn())
	if !a.settings.askExt || !a.settings.flipBook {
		t.Fatal("missing book enable question")
	}
	hasText(t, tt, locales.ModAskOnAbout("前置功能"))
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.settings.askExt || !a.settings.open || a.modules.Own("consumer") || a.modules.Own("source") {
		t.Fatal("Escape changed book switches or closed settings")
	}
	click(t, tt, "ext-more-consumer", locales.ModBookOnlyOn(), "扩展确认开关")
	for _, id := range []string{"source", "consumer"} {
		if on, ok := a.modules.BookOverride(id); !ok || !on || !a.modules.Enabled(id) {
			t.Fatal("book dependency not enabled", id)
		}
	}
	hasText(t, tt, locales.ModBookOn())
	requireExtension(t, a.Open(extensionBook(t)))
	if a.modules.Own("consumer") || a.modules.Own("source") {
		t.Fatal("book enable changed local switches")
	}
}

func TestBackupPageKeepsHeaderWhenOffAndHidesWorkSettingsAndBookMenuOnShelf(t *testing.T) {
	a, tt, _ := fixture(t)
	backupOf(a).Configure(archive.Settings{Dir: t.TempDir()})
	a.openPrefs("backup.settings")
	tt.Frame()
	head := find(t, tt, "扩展开关-backup")
	settings := find(t, tt, backuptext.BackupTiming())
	if head.Y >= settings.Y {
		t.Fatal("header below settings")
	}
	click(t, tt, "扩展开关-backup")
	hasText(t, tt, backuptext.ModBackupOff())
	if a.modViews.moduleViews["backup"].own || tt.HasText(backuptext.BackupTiming()) || a.settings.tab != "backup.settings" {
		t.Fatal("disabled header/settings")
	}
	find(t, tt, "扩展开关-backup")
	click(t, tt, "扩展开关-backup")
	a.closeWork()
	a.openPrefs("backup.settings")
	tt.Frame()
	find(t, tt, "扩展开关-backup")
	if tt.HasText(backuptext.BackupTiming()) {
		t.Fatal("work settings on shelf")
	}
	if _, ok := tt.Find("ext-more-backup"); ok {
		t.Fatal("book menu on shelf")
	}
}

func TestShotSettingsExtensions(t *testing.T) {
	testshot.Dir(t)
	a, tt, _ := fixture(t)
	a.openPrefs("extensions")
	shot(t, tt, "settings-ext-overview.png")
	tt.SetDark(true)
	shot(t, tt, "settings-ext-overview-dark.png")
	tt.SetDark(false)
	extensionDetails(t, a, tt, "extras")
	click(t, tt, "ext-more-extras")
	shot(t, tt, "settings-ext-phone-more.png")
	a.showPref("backup.settings")
	tt.Frame()
	click(t, tt, "扩展开关-backup")
	shot(t, tt, "settings-ext-backup-off.png")
	a.closePrefs()
	b, bt := extensionSettingsFixture(t)
	extensionDetails(t, b, bt, "source")
	click(t, bt, "扩展开关-source")
	shot(t, bt, "settings-ext-cascade-ask.png")
	click(t, bt, "扩展确认开关")
	extensionDetails(t, b, bt, "consumer")
	shot(t, bt, "settings-ext-waiting.png")
	bt.SetDark(true)
	shot(t, bt, "settings-ext-waiting-dark.png")
}

func TestBookEnableSaysGlobalDependenciesTurnOnForEveryWork(t *testing.T) {
	mods := append(testModules(),
		&testModule{meta: modules.Meta{ID: "base", BookSwitch: false, Name: func() string { return "底层" }}},
		&testModule{meta: modules.Meta{ID: "user", BookSwitch: true, Name: func() string { return "上层" }, Requires: []string{"base"}}},
	)
	a := newTestApp(backend.New(filepath.Join(t.TempDir(), "ai.json")), mods...)
	t.Cleanup(func() { a.Close() })
	requireExtension(t, a.Open(extensionBook(t)))
	tt := stillTester(a.View, 1266, 780)
	requireExtension(t, a.modules.Set("user", false))
	requireExtension(t, a.modules.Set("base", false))
	extensionDetails(t, a, tt, "user")
	hint := locales.ModAskLibraryLocal("底层")
	click(t, tt, "扩展开关-user")
	if !a.settings.askExt || tt.HasText(hint) {
		t.Fatal("turning it on for every work says dependencies go along for every work")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	click(t, tt, "ext-more-user", locales.ModBookOnlyOn())
	hasText(t, tt, hint)
	click(t, tt, "扩展确认开关")
	if on, ok := a.modules.BookOverride("user"); !ok || !on || !a.modules.Own("base") {
		t.Fatal("this work's feature or global dependency is not on")
	}
}
