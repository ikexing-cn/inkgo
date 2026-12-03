package extras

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

type testHost struct {
	modules.Host
	store       *workspace.Store
	content     *book.Book
	rawSettings map[string][]byte
	light, dark *kit.Palette
	id          string
	ed          *editor.Editor
	prose       ui.Rect
	notices     kit.Status
	shownPane   string
}

func (h *testHost) Colors() *kit.Palette                          { return h.light }
func (h *testHost) ScreenColors() (*kit.Palette, *kit.Palette)    { return h.light, h.dark }
func (h *testHost) Notices() *kit.Status                          { return &h.notices }
func (h *testHost) Content() *book.Book                           { return h.content }
func (h *testHost) Store() *workspace.Store                       { return h.store }
func (h *testHost) Dir() string                                   { return h.store.Root() }
func (h *testHost) Held() bool                                    { return false }
func (h *testHost) Flush()                                        {}
func (h *testHost) Flashed(string) (time.Time, bool)              { return time.Time{}, false }
func (h *testHost) ClearFlash(string)                             {}
func (h *testHost) Flash(string)                                  {}
func (h *testHost) ShowPane(tab string)                           { h.shownPane = tab }
func (h *testHost) Story() modules.StoryAPI                       { return nil }
func (h *testHost) AI() modules.AIAPI                             { return nil }
func (h *testHost) LoadSetting(_ bool, id string) ([]byte, bool)  { b, ok := h.rawSettings[id]; return b, ok }
func (h *testHost) SaveSetting(_ bool, id string, data []byte)    { h.rawSettings[id] = append([]byte(nil), data...) }

func (h *testHost) Chapter() (string, *editor.Editor, bool) {
	n, ok := h.content.Tree().Node(h.id)
	return h.id, h.ed, ok && !n.Folder && h.ed != nil
}

func (h *testHost) ChapterTitle(id string) (string, bool) {
	n, ok := h.content.Tree().Node(id)
	return n.Title, ok && !n.Folder
}

func (h *testHost) openChapter(t *testing.T, id string) {
	t.Helper()
	if err := h.content.ReloadTree(); err != nil {
		t.Fatal(err)
	}
	ch, err := h.store.ReadChapter(id)
	if err != nil {
		t.Fatal(err)
	}
	h.id = id
	h.ed = editor.New(editor.NewDoc(ch.Text), editor.Options{Prose: true, Font: ui.Font{Size: kit.TextSizeDefault}, LineHeight: kit.LhPaper, GhostDisabled: true})
}

func (h *testHost) setPhonePrefs(p *Typesetting) {
	if p == nil {
		delete(h.rawSettings, "extras")
		return
	}
	data, _ := json.Marshal(Config{Typesetting: *p})
	h.rawSettings["extras"] = data
}

func previewFixture(t *testing.T, text string) (*testHost, *PhonePanel, *ui.Tester, string) {
	t.Helper()
	store, err := workspace.Create(t.TempDir(), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	id, err := store.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteChapter(id, text, nil); err != nil {
		t.Fatal(err)
	}
	h := &testHost{
		store:       store,
		content:     book.Open(store),
		rawSettings: map[string][]byte{},
		light:       kit.LightPalette(),
		dark:        kit.DarkPalette(),
	}
	h.openChapter(t, id)
	mod := New()
	reg, err := modules.NewRegistry(modules.RegistryOptions{}, h, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err = reg.Open(store.Root()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Close)
	p := &mod.Phone
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(h.light.Theme)
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Grow(1).Height(320).Children(func() { h.prose = h.ed.View(c).Fill().Bounds() })
			ui.Column(c).Width(420).FillHeight().Children(func() { p.View(c) })
		})
	}, 1000, 780)
	tt.Frame()
	tt.Frame()
	return h, p, tt, id
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
}
