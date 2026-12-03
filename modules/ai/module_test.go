package ai

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/internal/testtmp"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/model"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type stubStory struct {
	modules.StoryAPI
	lore    bool
	outline bool
	marks   bool
	margins map[string]modules.MarginSource
	tools   []modules.AITool
}

func newStubStory() *stubStory {
	return &stubStory{
		lore:    true,
		outline: true,
		marks:   true,
		margins: map[string]modules.MarginSource{},
		tools: []modules.AITool{{
			Name:   "story_stub",
			Schema: func(workspace.Work) json.RawMessage { return json.RawMessage(`{"type":"object"}`) },
			Run:    func(context.Context, modules.ToolEnv, json.RawMessage) modules.ToolResult { return modules.ToolResult{} },
		}},
	}
}

func (s *stubStory) LoreEnabled() bool     { return s.lore }
func (s *stubStory) OutlinesEnabled() bool { return s.outline }
func (s *stubStory) MarksEnabled() bool    { return s.marks }
func (s *stubStory) Entries() ([]workspace.Entry, bool) {
	return nil, s.lore
}
func (s *stubStory) HasOutlines() bool { return s.outline }
func (s *stubStory) RegisterMarginSource(id string, src modules.MarginSource) func() {
	s.margins[id] = src
	return func() { delete(s.margins, id) }
}
func (s *stubStory) AITools() []modules.AITool { return s.tools }

type testHost struct {
	modules.Host
	st         *workspace.Store
	content    *book.Book
	story      modules.StoryAPI
	switches   map[string]bool
	localPrefs map[string][]byte
	bookPrefs  map[string][]byte
	bookState  map[string]map[string]json.RawMessage
	notices    kit.Status
	pal        kit.Palette
	discussion workspace.Selection
	writing    workspace.Selection
	chID       string
	ed         *editor.Editor
	busy       bool
}

func newTestHost(st *workspace.Store) *testHost {
	var b *book.Book
	if st != nil {
		b = book.Open(st)
	}
	return &testHost{
		st:         st,
		content:    b,
		switches:   map[string]bool{},
		localPrefs: map[string][]byte{},
		bookPrefs:  map[string][]byte{},
		bookState:  map[string]map[string]json.RawMessage{},
		pal:        kit.Palette{Theme: &ui.Theme{}},
	}
}

func (h *testHost) Store() *workspace.Store               { return h.st }
func (h *testHost) Content() *book.Book                   { return h.content }
func (h *testHost) Held() bool                            { return h.busy }
func (h *testHost) Busy() bool                            { return h.busy }
func (h *testHost) Colors() *kit.Palette                  { return &h.pal }
func (h *testHost) Notices() *kit.Status                  { return &h.notices }
func (h *testHost) Story() modules.StoryAPI               { return h.story }
func (h *testHost) Refresh() error                        { return nil }
func (h *testHost) CancelRequest()                        {}
func (h *testHost) Writing() bool                         { return true }
func (h *testHost) Selected() (string, bool, bool)        { return h.chID, false, false }
func (h *testHost) Chapter() (string, *editor.Editor, bool) { return h.chID, h.ed, h.ed != nil }
func (h *testHost) ChapterState() modules.ChapterState    { return modules.ChapterState{} }
func (h *testHost) ChapterText(string) string             { return "" }
func (h *testHost) EnsureTab(string)                      {}
func (h *testHost) ModelSelections() (workspace.Selection, workspace.Selection) {
	return h.discussion, h.writing
}
func (h *testHost) SaveModelSelections(d, w workspace.Selection) error {
	h.discussion, h.writing = d, w
	return nil
}
func (h *testHost) LoadSetting(bookScoped bool, moduleID string) ([]byte, bool) {
	m := h.localPrefs
	if bookScoped {
		m = h.bookPrefs
	}
	b, ok := m[moduleID]
	return b, ok
}
func (h *testHost) SaveSetting(bookScoped bool, moduleID string, data []byte) {
	m := h.localPrefs
	if bookScoped {
		m = h.bookPrefs
	}
	m[moduleID] = slices.Clone(data)
}
func (h *testHost) LoadBookState(moduleID string) map[string]json.RawMessage {
	return h.bookState[moduleID]
}
func (h *testHost) SaveBookState(moduleID string, state map[string]json.RawMessage) {
	h.bookState[moduleID] = state
}

type memSwitches struct {
	off  []string
	book map[string]map[string]bool
}

func (m *memSwitches) LoadLocalOff() ([]string, error) { return slices.Clone(m.off), nil }
func (m *memSwitches) SaveLocalOff(off []string) error { m.off = slices.Clone(off); return nil }
func (m *memSwitches) LoadBookSwitches(dir string) (map[string]bool, error) {
	return maps.Clone(m.book[dir]), nil
}
func (m *memSwitches) SaveBookSwitches(dir string, v map[string]bool) error {
	if m.book == nil {
		m.book = map[string]map[string]bool{}
	}
	m.book[dir] = maps.Clone(v)
	return nil
}

func TestFormErrorsTranslateInBothLocales(t *testing.T) {
	original := i18n.Locale()
	tag := "zh-Hans"
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return original }) })
	for _, locale := range []string{"zh-Hans", "en"} {
		tag = locale
		for _, tc := range []struct {
			err  error
			want string
		}{
			{&modelRuleError{id: "x", rule: "numbers"}, aitext.SettingsModelNumbers("x")},
			{&modelRuleError{id: "x", rule: "integer"}, aitext.SettingsModelAtInt("x")},
			{&modelRuleError{id: "x", rule: "output"}, aitext.SettingsModelOutMax("x")},
			{&modelRuleError{id: "x", rule: "threshold"}, aitext.SettingsModelAtRange("x")},
			{&providerIDTakenError{name: "x"}, aitext.SettingsIDTaken("x")},
		} {
			text, ok := formErrorText(tc.err, nil)
			if !ok || text != tc.want || text == tc.err.Error() {
				t.Errorf("%s %T: %q, want %q", tag, tc.err, text, tc.want)
			}
		}
	}
}

func TestZeroForbiddenImportsInModulesAI(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "writer/modules/ai/...").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, d := range strings.Fields(string(out)) {
		for _, forbidden := range []string{"writer/ext", "writer/modules/story", "writer/desk/app"} {
			if d == forbidden || strings.HasPrefix(d, forbidden+"/") {
				t.Errorf("modules/ai depends on forbidden package %s", d)
			}
		}
	}
}

func TestDisabledModuleHasZeroUIZeroNetworkAndCancelsPending(t *testing.T) {
	bookDir := t.TempDir()
	st, err := workspace.Create(bookDir, "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chID, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	cfgFile := filepath.Join(t.TempDir(), "ai.json")
	if err := model.Save(cfgFile, model.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	var built atomic.Int32
	mod := New(Options{
		ConfigFile: cfgFile,
		Factory: func() backend.Backend {
			built.Add(1)
			return backend.New(cfgFile)
		},
	})
	if meta := mod.Meta(); meta.ID != "ai" || meta.BookSwitch {
		t.Fatalf("meta = %+v", meta)
	}

	host := newTestHost(st)
	story := newStubStory()
	host.story = story
	host.chID = chID
	host.ed = editor.New(editor.NewDoc("正文"), editor.Options{})

	reg, err := modules.NewRegistry(modules.RegistryOptions{Switches: &memSwitches{off: []string{"ai"}}}, host, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Open(bookDir); err != nil {
		t.Fatal(err)
	}
	defer reg.Close()

	// AI disabled at startup: zero factory calls, zero AIUI, AIAPI returns nil from Registry / Enabled()=false on module.
	if built.Load() != 0 {
		t.Fatalf("factory called %d times with AI off", built.Load())
	}
	if mod.Enabled() || mod.TalkAvailable() || mod.HasProvider("deepseek") || reg.AI() != nil {
		t.Fatalf("AI reports enabled while off: enabled=%v talk=%v hasProvider=%v regAI=%v", mod.Enabled(), mod.TalkAvailable(), mod.HasProvider("deepseek"), reg.AI())
	}
	if len(mod.Pages()) != 0 || len(mod.PaneTabs()) != 0 || len(mod.Commands()) != 0 || len(mod.Overlays()) != 0 ||
		len(mod.SettingsPages()) != 0 || len(mod.FooterItems()) != 0 || mod.Prediction() != nil ||
		len(mod.SelectionButtons()) != 0 || len(mod.SelectionMenus("sel")) != 0 || len(mod.PendingGroups()) != 0 {
		t.Fatal("disabled AI module exposed UI contributions")
	}
	if len(story.margins) != 0 {
		t.Fatalf("registered margins while off: %+v", story.margins)
	}

	// Enable AI: starts backend, registers margin sources, activates UI.
	if err := reg.Set("ai", true); err != nil {
		t.Fatal(err)
	}
	if built.Load() != 1 || !mod.Enabled() || !mod.TalkAvailable() {
		t.Fatalf("after enable: built=%d enabled=%v talk=%v", built.Load(), mod.Enabled(), mod.TalkAvailable())
	}
	if !mod.HasProvider("deepseek") || mod.HasProvider("other") || mod.HasProvider("") {
		t.Fatalf("HasProvider mismatch: deepseek=%v other=%v empty=%v", mod.HasProvider("deepseek"), mod.HasProvider("other"), mod.HasProvider(""))
	}
	if mod.DraftView() == nil || mod.PredictView() == nil || mod.UsageView() == nil {
		t.Fatal("missing test inspection accessors")
	}
	origBackend := mod.Backend()
	mod.SetBackend(backend.New(""))
	if mod.HasProvider("deepseek") {
		t.Fatal("SetBackend did not replace backend")
	}
	mod.SetBackend(origBackend)
	if !mod.HasProvider("deepseek") {
		t.Fatal("SetBackend did not restore backend")
	}
	if len(story.margins) != 2 || story.margins["ai-written"].Notes == nil || story.margins["check-prose"].Notes == nil {
		t.Fatalf("margins = %+v", story.margins)
	}
	if len(mod.Pages()) != 2 || len(mod.PaneTabs()) != 1 || len(mod.SettingsPages()) != 2 || mod.Prediction() == nil {
		t.Fatal("enabled AI missing expected UI contributions")
	}

	// Enqueue a pending proposal, then turn AI off: proposal must drop with FateOff and margin sources unregister.
	mod.ProposeView().Frame.Active = true
	mod.ProposeView().Frame.Session = sess
	mod.ProposeView().TakeProposal("c1", workspace.Proposal{Chapter: chID, Title: "第一章", At: workspace.ProposeEnd, Text: "新段落。"}, false, "ds/chat")
	if len(mod.ProposeView().Props) != 1 {
		t.Fatalf("expected 1 proposal, got %d", len(mod.ProposeView().Props))
	}

	if err := reg.Set("ai", false); err != nil {
		t.Fatal(err)
	}
	if mod.Enabled() || mod.HasProvider("deepseek") || len(story.margins) != 0 || len(mod.ProposeView().Props) != 0 {
		t.Fatalf("after AI off: enabled=%v hasProvider=%v margins=%d props=%d", mod.Enabled(), mod.HasProvider("deepseek"), len(story.margins), len(mod.ProposeView().Props))
	}
	events, err := st.Events(sess)
	if err != nil || len(events) != 1 || events[0].Fate != workspace.FateOff {
		t.Fatalf("proposal fate events = (%+v, %v)", events, err)
	}
}

func TestSubFeatureTogglesPersistAndNilStoryDegradesGracefully(t *testing.T) {
	bookDir := t.TempDir()
	st, err := workspace.Create(bookDir, "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	host := newTestHost(st)
	story := newStubStory()
	host.story = story

	mod := New(Options{Factory: func() backend.Backend { return backend.New("") }})
	reg, err := modules.NewRegistry(modules.RegistryOptions{Switches: &memSwitches{}}, host, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Open(bookDir); err != nil {
		t.Fatal(err)
	}
	defer reg.Close()

	// Disable Check + Continue + Usage sub-features via SetFeatures.
	s := mod.Settings()
	s.Check = false
	s.Continue = false
	s.Usage = false
	mod.SetFeatures(s)

	if mod.Prediction() != nil || len(mod.FooterItems()) != 0 || len(mod.SettingsDetails()) != 0 {
		t.Fatal("disabled sub-features still exposed UI/providers")
	}
	if _, ok := story.margins["check-prose"]; ok {
		t.Fatal("check margin remained registered when Check disabled")
	}
	if _, ok := story.margins["ai-written"]; !ok {
		t.Fatal("propose margin should remain active")
	}

	// Re-open with persisted settings and nil StoryAPI.
	host.story = nil
	mod2 := New(Options{Factory: func() backend.Backend { return backend.New("") }})
	reg2, err := modules.NewRegistry(modules.RegistryOptions{Switches: &memSwitches{}}, host, mod2)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg2.Open(bookDir); err != nil {
		t.Fatal(err)
	}
	defer reg2.Close()

	got := mod2.Settings()
	if got.Check || got.Continue || got.Usage || !got.Talk || !got.Propose || !got.Draft || !got.ModelsAuto {
		t.Fatalf("persisted settings mismatch = %+v", got)
	}
	// With nil StoryAPI: Talk works, Draft & Check gracefully hide, collectTools has propose_edit only.
	if !mod2.TalkAvailable() || len(mod2.Pages()) != 1 || len(mod2.FooterItems()) != 0 {
		t.Fatalf("nil StoryAPI behavior mismatch: talk=%v pages=%d footer=%d", mod2.TalkAvailable(), len(mod2.Pages()), len(mod2.FooterItems()))
	}
	if tools := mod2.collectTools(); len(tools) != 1 || tools[0].Name != workspace.ProposeTool {
		t.Fatalf("collectTools with nil StoryAPI = %+v", tools)
	}

	// ErrorTranslator checks both form errors and aitext errors.
	if msg, ok := mod2.TranslateError(errors.New("unrecognized"), nil); ok || msg != "" {
		t.Fatalf("unexpected translation: %q", msg)
	}
	if msg, ok := mod2.TranslateError(backend.ErrOff, nil); !ok || msg == "" {
		t.Fatal("expected translation for backend.ErrOff")
	}
}

func TestBookStateRestoredAcrossActivationAndToggle(t *testing.T) {
	bookDir := t.TempDir()
	st, err := workspace.Create(bookDir, "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	host := newTestHost(st)
	host.story = newStubStory()
	host.SaveBookState("ai", map[string]json.RawMessage{
		"checkWhen":        json.RawMessage(`"demand"`),
		"shelved_sessions": json.RawMessage(`["s1"]`),
		"no_attach":        json.RawMessage(`true`),
	})

	// 1. Start with AI disabled, then enable AI: Start() must restore persisted checkWhen, Shelved, Attach.
	mod := New(Options{Factory: func() backend.Backend { return backend.New("") }})
	reg, err := modules.NewRegistry(modules.RegistryOptions{Switches: &memSwitches{off: []string{"ai"}}}, host, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Open(bookDir); err != nil {
		t.Fatal(err)
	}
	defer reg.Close()

	if err := reg.Set("ai", true); err != nil {
		t.Fatal(err)
	}
	if got := mod.CheckPanel().State.When; got != "demand" {
		t.Fatalf("after enabling AI: checkWhen = %q, want %q", got, "demand")
	}
	if !mod.TalkPanel().Shelved["s1"] || mod.TalkPanel().Attach {
		t.Fatalf("after enabling AI: talk Shelved=%v Attach=%v", mod.TalkPanel().Shelved, mod.TalkPanel().Attach)
	}

	// 2. Start with Talk/Check sub-features disabled, then toggle them on via SetFeatures.
	s := DefaultSettings()
	s.Talk = false
	s.Check = false
	mod.SetFeatures(s)

	mod2 := New(Options{Factory: func() backend.Backend { return backend.New("") }})
	reg2, err := modules.NewRegistry(modules.RegistryOptions{Switches: &memSwitches{}}, host, mod2)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg2.Open(bookDir); err != nil {
		t.Fatal(err)
	}
	defer reg2.Close()

	s.Talk = true
	s.Check = true
	mod2.SetFeatures(s)
	if got := mod2.CheckPanel().State.When; got != "demand" {
		t.Fatalf("after toggling Check on: checkWhen = %q, want %q", got, "demand")
	}
	if !mod2.TalkPanel().Shelved["s1"] || mod2.TalkPanel().Attach {
		t.Fatalf("after toggling Talk on: talk Shelved=%v Attach=%v", mod2.TalkPanel().Shelved, mod2.TalkPanel().Attach)
	}
}
