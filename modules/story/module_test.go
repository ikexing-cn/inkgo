package story

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/modules"
	"writer/workspace"
)

type stubHost struct {
	modules.Host
	store    *workspace.Store
	book     *book.Book
	pal      *kit.Palette
	notices  kit.Status
	menu     kit.MenuState
	settings map[bool]map[string][]byte
	ed       *editor.Editor
	chapter  string
	reviewed [2]string
	pane     string
}

func newStubHost(t *testing.T) *stubHost {
	t.Helper()
	st, err := workspace.Create(t.TempDir(), "测试", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ch, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.WriteChapter(ch, "林晚推开窗，雨停了。", nil)
	if err != nil {
		t.Fatal(err)
	}
	return &stubHost{
		store:   st,
		book:    book.Open(st),
		pal:     kit.LightPalette(),
		chapter: ch,
		ed:      editor.New(editor.NewDoc("林晚推开窗，雨停了。"), editor.Options{}),
		settings: map[bool]map[string][]byte{
			false: {},
			true:  {},
		},
	}
}

func (h *stubHost) Store() *workspace.Store                    { return h.store }
func (h *stubHost) Content() *book.Book                        { return h.book }
func (h *stubHost) Colors() *kit.Palette                       { return h.pal }
func (h *stubHost) Notices() *kit.Status                       { return &h.notices }
func (h *stubHost) MenuState() *kit.MenuState                  { return &h.menu }
func (h *stubHost) MenuOpen(key string) bool                   { return h.menu.MenuOpen(key) }
func (h *stubHost) AI() modules.AIAPI                          { return nil }
func (h *stubHost) Refresh() error                             { return h.book.ReloadAll() }
func (h *stubHost) Chapter() (string, *editor.Editor, bool)    { return h.chapter, h.ed, true }
func (h *stubHost) Selected() (string, bool, bool)             { return h.chapter, false, false }
func (h *stubHost) Writing() bool                              { return true }
func (h *stubHost) CountText(string) int                       { return 3 }
func (h *stubHost) ReviewReplacement(old, repl string)         { h.reviewed = [2]string{old, repl} }
func (h *stubHost) Flashed(string) (time.Time, bool)           { return time.Time{}, false }
func (h *stubHost) ClearFlash(string)                          {}
func (h *stubHost) Flash(string)                               {}
func (h *stubHost) PaneVisible(string) bool                    { return true }
func (h *stubHost) PaneOpened() bool                           { return false }
func (h *stubHost) PaneHidden() bool                           { return false }
func (h *stubHost) ShowPane(tab string)                        { h.pane = tab }
func (h *stubHost) RevealPane(tab string)                      { h.pane = tab }
func (h *stubHost) CloseSelectionTools()                       {}
func (h *stubHost) Bounds() ui.Rect                            { return ui.Rect{W: 1000, H: 700} }
func (h *stubHost) SaveText() error                            { return nil }
func (h *stubHost) LoadSetting(bookScoped bool, id string) ([]byte, bool) {
	v, ok := h.settings[bookScoped][id]
	return append([]byte(nil), v...), ok
}
func (h *stubHost) SaveSetting(bookScoped bool, id string, data []byte) {
	h.settings[bookScoped][id] = append([]byte(nil), data...)
}

func TestModuleContractsSubFeatureTogglesAndStoryAPI(t *testing.T) {
	h := newStubHost(t)
	mod := New()
	meta := mod.Meta()
	if meta.ID != "story" || !meta.BookSwitch {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	reg, err := modules.NewRegistry(modules.RegistryOptions{}, h, mod)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()

	if err := reg.Open(h.store.Root()); err != nil {
		t.Fatal(err)
	}

	api := reg.Story()
	if api == nil {
		t.Fatal("expected active StoryAPI")
	}
	if !api.LoreEnabled() || !api.OutlinesEnabled() || !api.MarksEnabled() {
		t.Fatal("expected lore, outline, and marks enabled by default")
	}
	if !api.HasOutlines() {
		t.Fatal("expected HasOutlines true")
	}
	if entries, ok := api.Entries(); !ok || entries == nil {
		t.Fatalf("expected present entries slice, got (%v, %v)", entries, ok)
	}
	if hs, ok := api.Hooks(); !ok || hs == nil {
		t.Fatalf("expected present hooks slice, got (%v, %v)", hs, ok)
	}
	if tools := api.AITools(); len(tools) != 3 {
		t.Fatalf("expected 3 AI tools (2 lore + 1 outline), got %d", len(tools))
	}
	if len(mod.Pages()) != 1 || len(mod.PaneTabs()) != 3 || len(mod.Overlays()) != 2 {
		t.Fatalf("unexpected initial contributions: pages=%d tabs=%d overlays=%d", len(mod.Pages()), len(mod.PaneTabs()), len(mod.Overlays()))
	}
	if mod.Completions() == nil || mod.Decorations() == nil {
		t.Fatal("expected completions and decorations active")
	}

	// Lore revision + Name completions + DisableNameMarks toggle.
	if _, err := api.Revise(workspace.Revision{
		By: workspace.ByAuthor,
		Ops: []workspace.Op{{
			Op:       workspace.OpAdd,
			Place:    workspace.PlaceBody,
			Category: "人物",
			Text:     "林晚是主角",
			Names:    []string{"林晚"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := api.RefreshLore(); err != nil {
		t.Fatal(err)
	}
	comp := mod.Completions()()
	if len(comp.Entities) != 1 || comp.Entities[0].Label != "林晚" || len(comp.Links) != 1 {
		t.Fatalf("unexpected name completions: %+v", comp)
	}
	comp.Open(comp.Links[0].Entry)
	if h.pane != "setting" {
		t.Fatalf("expected Open link to show setting pane, got %q", h.pane)
	}

	// Hooks bury -> editor.Range -> Decoration + Notes + LateAfter persistence.
	h.ed.Select(0, 2)
	mod.hooks.OpenBury()
	mod.hooks.State.Note = "伏笔一"
	mod.hooks.Bury()
	if hs, ok := api.Hooks(); !ok || len(hs) != 1 || hs[0].Note != "伏笔一" {
		t.Fatalf("expected buried foreshadowing, got (%+v, %v)", hs, ok)
	}
	if decos := mod.Decorations().Marks(h.chapter, h.ed.Doc.String()); len(decos) != 1 || decos[0].Style != editor.DecoUnderlineDotted {
		t.Fatalf("expected foreshadow decoration, got %+v", decos)
	}
	if items := mod.notes.Notes(); len(items) != 1 || items[0].Title != "伏笔一" {
		t.Fatalf("expected margin note for foreshadow, got %+v", items)
	}
	mod.hooks.SetLateAfter(45)
	var savedBook bookConfig
	if raw, ok := h.LoadSetting(true, "story"); !ok || json.Unmarshal(raw, &savedBook) != nil || savedBook.LateAfter != 45 {
		t.Fatalf("expected book-scoped LateAfter=45 persisted, got ok=%v raw=%q", ok, string(raw))
	}

	// Settings UI toggles + reminders draw cleanly in a frame.
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(h.pal.Theme)
		ui.Column(c).Fill().Children(func() {
			for _, sec := range mod.SettingsSections() {
				sec.Draw(c)
			}
		})
	}, 600, 600)
	tt.Frame()
	if err := tt.Click("story-toggle-name-marks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if comp := mod.Completions()(); len(comp.Entities) != 1 || len(comp.Links) != 0 {
		t.Fatalf("expected name marks disabled while entities stay active, got %+v", comp)
	}

	// External margin source registration works and unregisters cleanly.
	unreg := api.RegisterMarginSource("ext-ai", modules.MarginSource{
		Notes: func(string, string) []modules.MarginItem {
			return []modules.MarginItem{{ID: "ai1", Start: 0, End: 2, Look: "check"}}
		},
	})
	decos := mod.Decorations().Marks(h.chapter, h.ed.Doc.String())
	if len(decos) != 2 || decos[1].ID != "ai1" {
		t.Fatalf("expected registered margin decoration, got %+v", decos)
	}
	unreg()
	if decos := mod.Decorations().Marks(h.chapter, h.ed.Doc.String()); len(decos) != 1 {
		t.Fatalf("expected unregistered decoration gone, got %+v", decos)
	}

	// Persisted sub-feature toggles selectively disable UI, tools, and providers
	// while keeping internal marks plumbing active.
	raw, _ := json.Marshal(Config{DisableLore: true, DisableOutline: true, DisableHooks: true, DisableNames: true, DisableNotes: true})
	h.SaveSetting(false, "story", raw)
	mod.loadConfig()

	if api.LoreEnabled() || api.OutlinesEnabled() || !api.MarksEnabled() {
		t.Fatal("expected lore/outline disabled and marks still enabled")
	}
	if api.HasOutlines() {
		t.Fatal("expected HasOutlines false when outline disabled")
	}
	if _, ok := api.Entries(); ok {
		t.Fatal("expected Entries absent when lore disabled")
	}
	if _, ok := api.Hooks(); ok {
		t.Fatal("expected Hooks absent when hooks disabled")
	}
	if _, ok := api.Outline(h.chapter); ok {
		t.Fatal("expected Outline absent when outline disabled")
	}
	if tools := api.AITools(); len(tools) != 0 {
		t.Fatalf("expected 0 AI tools when lore+outline disabled, got %d", len(tools))
	}
	if len(mod.Pages()) != 0 || len(mod.PaneTabs()) != 0 || len(mod.Overlays()) != 0 || mod.Completions() != nil {
		t.Fatal("expected UI/completions hidden when sub-features disabled")
	}
	if mod.Decorations() == nil {
		t.Fatal("expected internal marks provider active while story module is active")
	}

	// BookSwitch: true disables story for this book only.
	if err := reg.SetBook("story", false); err != nil {
		t.Fatal(err)
	}
	if reg.Story() != nil {
		t.Fatal("expected Story() nil when story disabled for book")
	}
}
