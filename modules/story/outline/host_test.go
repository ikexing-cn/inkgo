package outline

import (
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
	store      *workspace.Store
	book       *book.Book
	pal        *kit.Palette
	status     kit.Status
	menu       kit.MenuState
	plan       Page
	current    string
	writing    bool
	revealFile func(string) error
}

func newTestHost(t *testing.T) *testHost {
	t.Helper()
	store, err := workspace.Create(t.TempDir(), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := &testHost{store: store, book: book.Open(store), pal: kit.LightPalette()}
	h.plan.Init(h)
	return h
}

func (h *testHost) Store() *workspace.Store                    { return h.store }
func (h *testHost) Colors() *kit.Palette                       { return h.pal }
func (h *testHost) ScreenColors() (*kit.Palette, *kit.Palette) { return h.pal, h.pal }
func (h *testHost) Content() *book.Book                        { return h.book }
func (h *testHost) Notices() *kit.Status                       { return &h.status }
func (h *testHost) Dir() string                                { return h.store.Root() }
func (h *testHost) Flush()                                     {}
func (h *testHost) Held() bool                                 { return false }
func (h *testHost) SavePreferences() error                     { return nil }
func (h *testHost) Flash(string)                               {}
func (h *testHost) Flashed(string) (time.Time, bool)           { return time.Time{}, false }
func (h *testHost) ClearFlash(string)                          {}
func (h *testHost) CanPickFolder() bool                        { return false }
func (h *testHost) PickInto(*ui.Context, string, func(string)) bool {
	return false
}
func (h *testHost) SaveInto(*ui.Context, string, string, func(string, error)) bool {
	return false
}
func (h *testHost) Writing() bool                  { return h.writing }
func (h *testHost) SlideEdge(ui.Element)           {}
func (h *testHost) OpenSettings(string)            {}
func (h *testHost) ShowPage(string)                { h.writing = false }
func (h *testHost) SameFolder(a, b string) bool    { return a == b }
func (h *testHost) Selected() (string, bool, bool) { return h.current, false, false }
func (h *testHost) MenuOpen(key string) bool       { return h.menu.MenuOpen(key) }
func (h *testHost) MenuState() *kit.MenuState      { return &h.menu }
func (h *testHost) Focused() bool                  { return false }
func (h *testHost) SetFocus(bool)                  {}
func (h *testHost) Page() string                   { return "outline.outline" }
func (h *testHost) SettingColumn(*ui.Context)      {}

func (h *testHost) Chapter() (string, *editor.Editor, bool) {
	n, ok := h.book.Tree().Node(h.current)
	return h.current, nil, ok && !n.Folder
}

func (h *testHost) ChapterTitle(id string) (string, bool) {
	n, ok := h.book.Tree().Node(id)
	if !ok {
		return "", false
	}
	return n.Title, !n.Folder
}

func (h *testHost) OpenWriting(id string) { h.current, h.writing = id, true }

func (h *testHost) Reveal(path string) error {
	if h.revealFile != nil {
		return h.revealFile(path)
	}
	return nil
}

func (h *testHost) DropMenu(c *ui.Context, button ui.Element, key string, place func(ui.Element), build func(*kit.Menu)) {
	h.menu.DropMenu(c, h.pal, button, key, place, build)
}

func (h *testHost) draw(c *ui.Context) {
	c.SetTheme(h.pal.Theme)
	ui.Column(c).Fill().Children(func() {
		if h.writing {
			h.plan.ChapterStory(c)
		} else {
			h.plan.View(c)
		}
	})
	h.plan.Dialog(c)
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
}

func find(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatal(label, tt.Texts())
	}
	return rect
}

func hasText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if !tt.HasText(text) {
		t.Fatal(text, tt.Texts())
	}
}

func outline(h *testHost) workspace.Plan { return h.book.Plan() }
func outlineErr(h *testHost) error       { return h.plan.loadErr }
func forgetOutline(h *testHost)          { h.plan.Enter() }
