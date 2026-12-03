package desk

import (
	"slices"
	"testing"
	"time"

	"writer/internal/testshot"
	"writer/modules"
	aimod "writer/modules/ai"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/model"
)

func TestAIServiceExistsOnlyWhileExtensionIsOn(t *testing.T) {
	a, _, _ := fixture(t)
	for _, on := range []bool{true, false, true} {
		a.turnAI(on)
		api := a.modules.AI()
		ok := api != nil && api.Enabled()
		if ok != on {
			t.Fatalf("service available=%v, switch=%v", ok, on)
		}
	}
}

func TestAIHasNoBookSwitchAndIgnoresPersistedBookOverride(t *testing.T) {
	a, tt, _ := fixture(t)
	if err := a.modules.SetBook("ai", false); err == nil {
		t.Fatal("accepted per-book AI switch")
	}
	if err := a.modStore.SaveBookSwitches(a.Store.Root(), map[string]bool{"ai": false}); err != nil {
		t.Fatal(err)
	}
	if err := a.modules.Open(""); err != nil {
		t.Fatal(err)
	}
	if err := a.modules.Open(a.Store.Root()); err != nil {
		t.Fatal(err)
	}
	a.syncModules()
	if !a.aiOn() {
		t.Fatal("per-book value disabled prerequisite")
	}
	a.openPrefs("AI")
	tt.Frame()
	if _, ok := tt.Find("ext-more-ai"); ok {
		t.Fatal("AI has a per-book menu")
	}
}

func TestAIErrorTranslationExistsOnlyWhileExtensionIsOn(t *testing.T) {
	a, _, _ := fixture(t)
	err := model.ErrRequestTooLarge
	for _, on := range []bool{true, false, true} {
		a.turnAI(on)
		want := err.Error()
		if on {
			want = aitext.StatusRequestTooLarge()
		}
		if got := a.errText(err); got != want {
			t.Fatalf("on=%v: %q, want %q", on, got, want)
		}
	}
}

func TestAISwitchingBooksRestartsCheaply(t *testing.T) {
	a, _, _ := fixture(t)
	a.modules.Close()
	a.initModules(append([]modules.Module{aimod.New(aimod.Options{ConfigFile: a.configFile})}, testModules()...))
	start := time.Now()
	for range 20 {
		if err := a.modules.Open(""); err != nil {
			t.Fatal(err)
		}
		if err := a.modules.Open(a.Store.Root()); err != nil {
			t.Fatal(err)
		}
	}
	a.syncModules()
	if time.Since(start) > time.Second {
		t.Fatal("book switches exceeded one second")
	}
	if api := a.modules.AI(); api == nil || !api.Enabled() {
		t.Fatal("missing service after switching")
	}
}

func TestShotExtAISettingsOnOffAndOverview(t *testing.T) {
	testshot.Dir(t)
	a, tt, _ := fixture(t)
	a.openPrefs("AI")
	shot(t, tt, "ext-ai-settings-on.png")
	a.turnAI(false)
	shot(t, tt, "ext-ai-settings-off.png")
	a.openPrefs("extensions")
	shot(t, tt, "ext-ai-overview.png")
}

func TestLoreAndOutlineToolsAreExposedViaStoryAPI(t *testing.T) {
	a, _, _ := fixture(t)
	st := a.modules.Story()
	if st == nil {
		t.Fatal("missing StoryAPI")
	}
	tools := st.AITools()
	for _, name := range []string{"look_up_setting", "note_setting", "read_outline"} {
		if !slices.ContainsFunc(tools, func(tool modules.AITool) bool { return tool.Name == name }) {
			t.Fatal(name, tools)
		}
	}
}

func unusedBackendKeepImport(_ backend.Backend) {}
