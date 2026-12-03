package desk

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/workspace"
)

func TestDisabledFileExtensionsRemoveOnlyTheirCommandsAndOverlays(t *testing.T) {
	a, tt, _ := writingFixture(t, "正文")
	a.openSnapshots()
	a.setExtension("snaps", false, false)
	tt.Frame()
	for _, c := range a.moduleCommands() {
		if c.id == "snaps" || len(c.id) > 6 && c.id[:6] == "snaps." {
			t.Fatal("command survived", c.id)
		}
	}
	for _, c := range a.modViews.overlay {
		if c.value.ID == "snaps" {
			t.Fatal("overlay survived", c.value.ID)
		}
	}
	for _, book := range []bool{false, true} {
		t.Run(map[bool]string{false: "Local", true: "Book"}[book], func(t *testing.T) {
			b, bt, _ := writingFixture(t, "正文")
			b.openSnapshots()
			b.setExtension("backup", false, book)
			bt.Frame()
			for _, c := range b.moduleCommands() {
				if c.owner == "backup" {
					t.Fatal("command survived", c.id)
				}
			}
			for _, c := range b.modViews.overlay {
				if c.owner == "backup" {
					t.Fatal("overlay survived", c.value.ID)
				}
			}
			if b.modules.Enabled("backup") {
				t.Fatal("still on")
			}
		})
	}
}

func TestSnapshotsOffStillTakesSnapshotsOnSaveAndProposalAcceptance(t *testing.T) {
	a, tt, id := writingFixture(t, "她走到井边。")
	a.setExtension("snaps", false, false)
	a.write.cur().lastSnap = time.Now().Add(-2 * snapEvery)
	shownEditor(a).Insert("雨。")
	a.saveNow()
	snaps, err := a.Store.Snapshots(id)
	if err != nil || !slices.ContainsFunc(snaps, func(s workspace.Snapshot) bool { return s.Reason == workspace.SnapInterval }) {
		t.Fatal(snaps, err)
	}
	proposeOf(a).Frame.Session = talkOf(a).Session
	proposeOf(a).TakeProposal("snapshot-off", workspace.Proposal{Chapter: id, At: workspace.ProposeReplace, Quote: "她走到井边。", Text: "她慢慢走到井边。"}, false, "test-model")
	tt.Frame()
	if len(proposeOf(a).Props) == 0 {
		t.Fatal("no proposal")
	}
	proposeOf(a).TakeProps(proposeOf(a).Props[:1])
	snaps, err = a.Store.Snapshots(id)
	if err != nil || !slices.ContainsFunc(snaps, func(s workspace.Snapshot) bool { return s.Reason == workspace.SnapAI }) {
		t.Fatal(snaps, err)
	}
}

func TestCoreTrashMovesTreeNodesIntoCoreTrash(t *testing.T) {
	a, tt, id := writingFixture(t, "正文")
	if err := tt.RightClick("章节-第一章"); err != nil {
		t.Fatal(err)
	}
	if err := pick(tt, "移到回收站"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	items, err := a.Store.Trash()
	if err != nil || len(items) != 1 || items[0].ID != id {
		t.Fatal(items, err)
	}
	if _, ok := a.book.Tree().Node(id); ok {
		t.Fatal("tree kept trashed node")
	}
}

func TestCoreFindBarOpensAndClosesCleanly(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !findOf(a).Finding {
		t.Fatal("not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if findOf(a).Finding || tt.HasText("替换为") {
		t.Fatal("bar did not close")
	}
}

// renameForFindReview changes a lore name through its real edit form.
func renameForFindReview(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	a.revise(workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "主角修路灯", Names: []string{"林晚"}})
	e := setting(a).Entries[len(setting(a).Entries)-1]
	editEntry(a, e.ID)
	lorePanel(a).Doc.Text, lorePanel(a).Doc.Category, lorePanel(a).Doc.Names = e.Text, e.Category, "沈砚"
	tt.Frame()
	click(t, tt, "保存")
	if !tt.HasText("正文中仍有 2 处「林晚」") {
		t.Fatal("missing rename notice", tt.Texts())
	}
}

func TestLoreReplacementKeepOldKeepsProseAndSearchCounting(t *testing.T) {
	a, tt, id := writingFixture(t, "林晚走了，林晚回来了。")
	renameForFindReview(t, a, tt)
	if _, ok := tt.Find("将旧名替换为新名"); !ok {
		t.Fatal("replacement link missing")
	}
	if _, ok := tt.Find("保留旧名"); !ok {
		t.Fatal("keep-old action missing")
	}
	if n := (deskHost{a}).CountText("林晚"); n != 2 {
		t.Fatal("host search unavailable", n)
	}
	ch, err := a.Store.ReadChapter(id)
	if err != nil || ch.Text != "林晚走了，林晚回来了。" || shownEditor(a).Doc.String() != ch.Text {
		t.Fatal("prose changed without confirmation", ch, err)
	}
	click(t, tt, "保留旧名")
	if lorePanel(a).RenameCount() != 0 || findOf(a).Finding {
		t.Fatal("keep-old opened find or kept notice")
	}
	if shownEditor(a).Doc.String() != ch.Text {
		t.Fatal("keep-old changed prose")
	}
}

func TestLoreReplacementOpensCoreFindReviewAndWaitsForConfirmation(t *testing.T) {
	a, tt, id := writingFixture(t, "林晚走了，林晚回来了。")
	renameForFindReview(t, a, tt)
	click(t, tt, "将旧名替换为新名")
	f := findOf(a)
	if !f.Finding || !f.Wide || f.Query != "林晚" || f.With != "沈砚" || shownChapter(a) != id {
		t.Fatal("find not prefilled")
	}
	original := "林晚走了，林晚回来了。"
	if shownEditor(a).Doc.String() != original {
		t.Fatal("review changed prose")
	}
	click(t, tt, "全书替换")
	ch, err := a.Store.ReadChapter(id)
	if err != nil || ch.Text != original {
		t.Fatal("confirmation changed prose", ch, err)
	}
	click(t, tt, "确定替换")
	ch, err = a.Store.ReadChapter(id)
	if err != nil || ch.Text != "沈砚走了，沈砚回来了。" {
		t.Fatal(ch, err)
	}
}

func TestExportUsesSnapshotAnchorWhenPresentAndOrderWhenMissing(t *testing.T) {
	a, _, _ := writingFixture(t, "正文")
	for _, on := range []bool{true, false, true} {
		a.setExtension("snaps", on, false)
		var ids []string
		for _, r := range a.fileCommands() {
			ids = append(ids, r.id)
		}
		at := slices.Index(ids, "export")
		if at < 0 || at >= slices.Index(ids, "file-organize-separator") {
			t.Fatal(ids)
		}
		anchor := "save"
		if on {
			anchor = "snaps.open"
		}
		if at != slices.Index(ids, anchor)+1 {
			t.Fatal(ids)
		}
	}
}

func TestVersionExtensionsDeclareContributionsOnLedger(t *testing.T) {
	a, _, _ := writingFixture(t, "正文")
	v := a.modViews.moduleViews["backup"]
	if len(v.adds) == 0 {
		t.Fatal("backup", v.adds)
	}
}

func TestRestoreServicesRefreshEditorTreeCountsAndKeepSelectedTab(t *testing.T) {
	a, tt, id := writingFixture(t, "第一版。")
	before, _ := a.Store.Snapshots(id)
	shownEditor(a).Insert("后来")
	if err := (deskHost{a}).RestoreSnapshot(before[0], "第一版。"); err != nil {
		t.Fatal(err)
	}
	if shownEditor(a).Doc.String() != "第一版。" || a.write.node != id {
		t.Fatal("editor or tab changed")
	}
	two, err := a.book.NewChapter("", "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.book.SaveChapter(two, "另一章。", nil); err != nil {
		t.Fatal(err)
	}
	n, _ := a.book.Tree().Node(two)
	a.trashNode(n)
	if err = a.book.RestoreChapter(two); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.book.Tree().Node(two); !ok {
		t.Fatal("tree was not refreshed")
	}
	if a.book.Counts()[two] == 0 || a.write.node != id {
		t.Fatal("counts or selected tab stale")
	}
	a.trashNode(n)
	if err = a.book.PurgeChapter(two); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.write.node != id {
		t.Fatal("purge changed selected tab")
	}
	items, err := a.Store.Trash()
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}
