package desk

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"writer/editor"
	"writer/workspace"
)

func TestNamesInTheProse(t *testing.T) {
	a, tt, _ := writingFixture(t, "小祥跟着林晚修灯。")
	a.revise(workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "配角，林晚的同事", Names: []string{"周祥", "小祥"}},
		workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceOpen, Category: "人物", Text: "还没确定", Names: []string{"林晚"}})
	id := setting(a).Entries[len(setting(a).Entries)-2].ID
	tt.Frame()
	ed := shownEditor(a)
	caret := ed.Caret()
	clickName := func() {
		t.Helper()
		r, ok := ed.RangeBox(0, 2)
		if !ok {
			t.Fatal("name not visible")
		}
		box := a.LastProse
		tt.ClickAt(box.X+r.X+ed.FontSize()/2, box.Y+r.Y+r.H/2)
		tt.Frame()
	}
	a.doc.hidden = true
	tt.Frame()
	clickName()
	if a.doc.hidden || shownEntry(a) != id || ed.Caret() != caret {
		t.Fatal("name did not open setting", shownEntry(a), ed.Caret())
	}
	hasText(t, tt, "配角，林晚的同事")
	tt.Type("雨")
	if !strings.HasPrefix(ed.Doc.String(), "雨小祥") || !tt.Focused("正文") {
		t.Fatal("name stole caret", ed.Doc.String())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	click(t, tt, "菜单栏-文件", "菜单-设置")
	extensionDetails(t, a, tt, "story")
	hasText(t, tt, "标出设定里的名字")
	if tt.HasText("名字下面一道虚线") {
		t.Fatal("unnecessary names note", tt.Texts())
	}
	click(t, tt, "标出设定里的名字")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	showEntry(a, "")
	clickName()
	if shownEntry(a) != "" || namesShown(a) {
		t.Fatal("names still open")
	}
	b := newApp(a.configFile)
	defer b.Close()
	if namesShown(b) {
		t.Fatal("appearance not persisted")
	}
	s, err := workspace.Create(filepath.Join(t.TempDir(), "another"), "另一本", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	root := s.Root()
	s.Close()
	if err = b.Open(root); err != nil {
		t.Fatal(err)
	}
	if namesShown(b) {
		t.Fatal("preference did not follow work switch")
	}
	click(t, tt, "菜单栏-文件", "菜单-设置")
	extensionDetails(t, a, tt, "story")
	click(t, tt, "标出设定里的名字")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	showEntry(a, "")
	clickName()
	if shownEntry(a) != id {
		t.Fatal("names did not return")
	}
}

// The settled names of the categories of names complete in the prose,
// another name showing whose it is; open ones and other categories do
// not.
func TestNamesComplete(t *testing.T) {
	a, tt, _ := writingFixture(t, "")
	if _, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{
		{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "林晚修路灯", Names: []string{"林晚", "晚晚"}},
		{Op: workspace.OpAdd, Place: workspace.PlaceOpen, Category: "人物", Text: "林舟是她哥哥", Names: []string{"林舟"}},
		{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: workspace.Other, Text: "林间小屋", Names: []string{"林间"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := a.refresh(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shownEditor(a).Focus()
	tt.Frame()
	tt.Type("林")
	if c := shownEditor(a).Completions(); !slices.Equal(c, []editor.CompletionItem{{Label: "林晚", Kind: "人物"}}) {
		t.Fatal("completions", c)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Type("和晚")
	if c := shownEditor(a).Completions(); len(c) != 1 || c[0].Detail != "林晚" {
		t.Fatal("another name", c)
	}
}

// A name selected in the prose joins the setting from the context menu.
func TestAddANameFromTheProse(t *testing.T) {
	a, tt, _ := writingFixture(t, "沈砚推开门。")
	shownEditor(a).Select(0, 2)
	tt.Frame()
	tt.RightClickAt(550, 300) // on the prose
	if err := pick(tt, "加入名字表", "人物"); err != nil {
		t.Fatal(err, rows(tt))
	}
	tt.Frame()
	e := setting(a).Entries[len(setting(a).Entries)-1]
	if e.Category != "人物" || e.Place != workspace.PlaceBody || !slices.Equal(e.Names, []string{"沈砚"}) {
		t.Fatalf("entry %+v", e)
	}
	tt.RightClickAt(550, 300)
	if !slices.Contains(rows(tt), "已在名字表中") {
		t.Fatal("offered twice", rows(tt))
	}
}

// The author names an entry in the panel; renaming it offers to replace
// the old name through the book.
func TestRenameOffersToReplace(t *testing.T) {
	a, tt, id := writingFixture(t, "林晚推开门。林晚笑了。")
	a.revise(workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "主角修路灯"})
	e := setting(a).Entries[len(setting(a).Entries)-1]
	editEntry(a, e.ID)
	lorePanel(a).Doc.Text, lorePanel(a).Doc.Category, lorePanel(a).Doc.Names = e.Text, e.Category, " 林晚、晚晚，林晚"
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e, _ = setting(a).Entry(e.ID); !slices.Equal(e.Names, []string{"林晚", "晚晚"}) || lorePanel(a).RenameCount() != 0 {
		t.Fatal("names", e.Names, lorePanel(a).RenameCount())
	}
	editEntry(a, e.ID)
	lorePanel(a).Doc.Text, lorePanel(a).Doc.Category, lorePanel(a).Doc.Names = e.Text, e.Category, "苏晴、晚晚"
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正文中仍有 2 处「林晚」") {
		t.Fatal("no notice", lorePanel(a).RenameCount(), tt.Texts())
	}
	if err := tt.Click("将旧名替换为新名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !findOf(a).Finding || !findOf(a).Wide || findOf(a).Query != "林晚" || findOf(a).With != "苏晴" || shownChapter(a) != id {
		t.Fatalf("find bar %v %v %q %q", findOf(a).Finding, findOf(a).Wide, findOf(a).Query, findOf(a).With)
	}
	if !tt.HasText("全书 1 章、共 2 处") || strings.Contains(shownEditor(a).Doc.String(), "苏晴") {
		t.Fatal("replaced before the confirmation", tt.Texts())
	}
}

func namesShown(a *App) bool {
	if s := storyOf(a); s != nil {
		var cfg struct {
			DisableLore      bool `json:"disable_lore"`
			DisableNames     bool `json:"disable_names"`
			DisableNameMarks bool `json:"disable_name_marks"`
		}
		if raw, ok := a.modStore.LoadSetting(false, "story"); ok && len(raw) > 0 {
			_ = json.Unmarshal(raw, &cfg)
		}
		return a.modules.Enabled("story") && !cfg.DisableLore && !cfg.DisableNames && !cfg.DisableNameMarks
	}
	return false
}
