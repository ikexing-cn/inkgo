package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/internal/testshot"
	"writer/modules"
	"writer/workspace"
)

type snapHost struct {
	modules.Host
	store       *workspace.Store
	content     *book.Book
	pal         *kit.Palette
	notices     kit.Status
	id          string
	ed          *editor.Editor
	rawSettings map[string][]byte
	cleared     []string
}

func (h *snapHost) Colors() *kit.Palette                         { return h.pal }
func (h *snapHost) Notices() *kit.Status                         { return &h.notices }
func (h *snapHost) Store() *workspace.Store                      { return h.store }
func (h *snapHost) Content() *book.Book                          { return h.content }
func (h *snapHost) Dir() string                                  { return h.store.Root() }
func (h *snapHost) SameFolder(a, b string) bool                  { return a == b }
func (h *snapHost) Flush()                                       {}
func (h *snapHost) Writing() bool                                { return true }
func (h *snapHost) ChapterExternal() bool                        { return false }
func (h *snapHost) Selected() (string, bool, bool)               { return h.id, false, false }
func (h *snapHost) Chapter() (string, *editor.Editor, bool)      { return h.id, h.ed, h.ed != nil }
func (h *snapHost) Story() modules.StoryAPI                      { return nil }
func (h *snapHost) AI() modules.AIAPI                            { return nil }
func (h *snapHost) ClearIgnored(key string)                      { h.cleared = append(h.cleared, key) }
func (h *snapHost) CanPickFolder() bool                          { return false }
func (h *snapHost) SlideEdge(ui.Element)                         {}
func (h *snapHost) LoadSetting(_ bool, id string) ([]byte, bool) { b, ok := h.rawSettings[id]; return b, ok }
func (h *snapHost) SaveSetting(_ bool, id string, data []byte)   { h.rawSettings[id] = append([]byte(nil), data...) }
func (h *snapHost) StartJob(_ ui.Services, fn func(context.Context) func()) {
	if fn != nil {
		if apply := fn(context.Background()); apply != nil {
			apply()
		}
	}
}

func (h *snapHost) ChapterTitle(id string) (string, bool) {
	n, ok := h.content.Tree().Node(id)
	return n.Title, ok && !n.Folder
}

func (h *snapHost) SaveText() error {
	if h.ed == nil {
		return nil
	}
	_, err := h.store.WriteChapter(h.id, h.ed.Doc.String(), nil)
	return err
}

func (h *snapHost) RestoreSnapshot(sn workspace.Snapshot, text string) error {
	if _, err := h.store.TakeSnapshot(h.id, workspace.SnapRestore, h.ed.Doc.String(), nil); err != nil {
		return err
	}
	h.ed = editor.New(editor.NewDoc(text), editor.Options{Prose: true, Font: ui.Font{Size: kit.TextSizeDefault}, LineHeight: kit.LhPaper, GhostDisabled: true})
	_, err := h.store.WriteChapter(h.id, text, nil)
	return err
}

func snapFixture(t *testing.T, text string) (*snapHost, *Module, *ui.Tester, string) {
	t.Helper()
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
	st, err := workspace.Create(t.TempDir(), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	id, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteChapter(id, text, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TakeSnapshot(id, workspace.SnapOpen, text, nil); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(editor.NewDoc(text), editor.Options{Prose: true, Font: ui.Font{Size: kit.TextSizeDefault}, LineHeight: kit.LhPaper, GhostDisabled: true})
	h := &snapHost{
		store:       st,
		content:     book.Open(st),
		pal:         kit.LightPalette(),
		id:          id,
		ed:          ed,
		rawSettings: map[string][]byte{},
	}
	mod := New(false)
	reg, err := modules.NewRegistry(modules.RegistryOptions{}, h, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Open(st.Root()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Close)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(h.pal.Theme)
		ui.Box(c).Fill().Children(func() {
			for _, ov := range mod.Overlays() {
				if ov.Open == nil || ov.Open() {
					ov.Draw(c)
				}
			}
		})
	}, 1266, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	return h, mod, tt, id
}

func disk(t *testing.T, h *snapHost, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(h.store.Root(), "chapters", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRestoreASnapshot(t *testing.T) {
	h, mod, tt, id := snapFixture(t, "第一版。")
	h.ed.MoveTo(h.ed.Doc.Len(), false)
	h.ed.Insert("加了一句。")
	h.ed.Select(0, 3)
	mod.Snaps.OpenSnapshots()
	tt.Frame()
	if !tt.HasText("打开时 · 4 字") || !tt.HasText("第一版。") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("恢复这个版本"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := disk(t, h, "第一章.txt"); got != "第一版。" || h.ed.Doc.String() != "第一版。" {
		t.Fatalf("restored %q", got)
	}
	if s, e := h.ed.Selection(); s != e {
		t.Fatal("selection remained after restore", s, e)
	}
	snaps, _ := h.store.Snapshots(id)
	if snaps[0].Reason != workspace.SnapRestore {
		t.Fatalf("snapshots %+v", snaps)
	}
	if text, _ := h.store.SnapshotText(id, snaps[0].Name); text != "第一版。加了一句。" {
		t.Fatalf("the text replaced was not kept: %q", text)
	}
}

func TestASnapshotLikeTheChapter(t *testing.T) {
	h, mod, tt, _ := snapFixture(t, "第一版。")
	mod.Snaps.OpenSnapshots()
	tt.Frame()
	if !tt.HasText("该历史版本与当前正文相同") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("恢复这个版本"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !mod.Snaps.SnapsOpen || h.notices.NoticeText() != "" {
		t.Fatal("restored the same text", h.notices.NoticeText())
	}
}

func TestASnapshotSelectsAcrossItsParagraphs(t *testing.T) {
	old := "第一段旧的。\n\n第三段。\n第四段。"
	h, mod, tt, id := snapFixture(t, "第一段新的。\n\n第三段。\n第四段。")
	if _, err := h.store.TakeSnapshot(id, workspace.SnapInterval, old, nil); err != nil {
		t.Fatal(err)
	}
	mod.Snaps.OpenSnapshots()
	mod.Snaps.Compare = true
	tt.Frame()
	shown := &mod.Snaps.SnapShown
	if shown.Same || shown.Long || len(shown.Paras) != 4 || len(shown.Paras[0]) != 4 || len(shown.Paras[1]) != 0 {
		t.Fatalf("compared: %+v", shown.Paras)
	}
	first := &shown.Paras[0][0]
	tt.Move(500, 300)
	tt.Frame()
	if first != &mod.Snaps.SnapShown.Paras[0][0] {
		t.Fatal("the comparison was made again in a frame nothing changed in")
	}
	mod.Snaps.Compare = false
	tt.Frame()
	if len(shown.Paras) != 4 || len(shown.Paras[0]) != 1 || shown.Paras[0][0].Text != "第一段旧的。" {
		t.Fatalf("plain: %+v", shown.Paras)
	}
	from, ok := tt.Find("第一段旧的。")
	to, ok2 := tt.Find("第四段。")
	third, ok3 := tt.Find("第三段。")
	if !ok || !ok2 || !ok3 || to.Y <= third.Y {
		t.Fatal(from, to, tt.Texts())
	}
	if line := to.Y - third.Y; third.Y-from.Y < 2*line-1 || third.Y-from.Y > 2*line+1 {
		t.Fatalf("the first at %v, the third at %v, a line is %v", from.Y, third.Y, line)
	}
	tt.Press(from.X+1, from.Y+from.H/2)
	tt.Move(to.X+to.W-1, to.Y+to.H/2)
	tt.Frame()
	tt.Release(to.X+to.W-1, to.Y+to.H/2)
	tt.Frame()
	tt.Command("copy")
	tt.Frame()
	if got := tt.Clipboard(); got != old {
		t.Fatalf("copied %q", got)
	}
}

func TestALongSnapshot(t *testing.T) {
	var old strings.Builder
	n := 0
	for ; old.Len() <= 90_000; n++ {
		fmt.Fprintf(&old, "第%d段，街上的灯一盏一盏地灭下去。\n", n)
	}
	last := fmt.Sprintf("第%d段，街上的灯一盏一盏地灭下去。", n-1)
	h, mod, tt, id := snapFixture(t, "只有一句。")
	if _, err := h.store.TakeSnapshot(id, workspace.SnapInterval, old.String(), nil); err != nil {
		t.Fatal(err)
	}
	mod.Snaps.OpenSnapshots()
	mod.Snaps.Compare = false
	tt.Frame()
	tt.Frame()
	shown := &mod.Snaps.SnapShown
	if !shown.Long || len(shown.Paras) != n+1 {
		t.Fatalf("long %v, %d paragraphs of %d", shown.Long, len(shown.Paras), n+1)
	}
	if !tt.HasText("第0段，街上的灯一盏一盏地灭下去。") || tt.HasText(last) {
		t.Fatal("the paragraphs in view, and only those, are built")
	}
	at, _ := tt.Find("第0段，街上的灯一盏一盏地灭下去。")
	for range 4 {
		tt.Scroll(at.X+10, at.Y+10, 0, 600)
		tt.Frame()
	}
	if first, _ := shown.List.Visible(); first == 0 || tt.HasText("第0段，街上的灯一盏一盏地灭下去。") {
		t.Fatal("the long snapshot did not scroll: its first paragraph in view is", first)
	}
	if err := tt.Click("恢复这个版本"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := disk(t, h, "第一章.txt"); got != old.String() {
		t.Fatalf("restored %d bytes of %d", len(got), old.Len())
	}
}

func TestHistoryOpensUntickedAndEmptyHasNoColumns(t *testing.T) {
	h, mod, tt, id := snapFixture(t, "第一版。")
	mod.Snaps.OpenSnapshots()
	tt.Frame()
	if mod.Snaps.Compare {
		t.Fatal("comparison starts checked")
	}
	testshot.Save(t, "history-unticked.png", tt.Image())
	mod.Snaps.SnapsOpen = false
	if err := os.RemoveAll(filepath.Join(h.store.Root(), "history", id)); err != nil {
		t.Fatal(err)
	}
	mod.Snaps.OpenSnapshots()
	tt.Frame()
	if len(mod.Snaps.Snaps) != 0 || !tt.HasText("本章暂无历史版本") {
		t.Fatal(tt.Texts())
	}
	if _, ok := tt.Find("与当前对比"); ok {
		t.Fatal("empty history has preview tools")
	}
	if len(mod.Snaps.SnapShown.Paras) != 0 {
		t.Fatal("empty history has preview paragraphs")
	}
	if err := tt.Click("恢复这个版本"); err == nil {
		tt.Frame()
	}
	if !mod.Snaps.SnapsOpen {
		t.Fatal("empty history restored")
	}
	testshot.Save(t, "history-empty.png", tt.Image())
	_ = time.Now()
}
