package desk

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/workspace"
)

func TestGoalOffRemovesSuffixPopoverAndCountClickGloballyAndPerBook(t *testing.T) {
	for _, book := range []bool{false, true} {
		t.Run(map[bool]string{false: "global", true: "book"}[book], func(t *testing.T) {
			a, tt, _ := writingFixture(t, "正文")
			goalOf(a).SetGoal("2000")
			click(t, tt, "字数")
			target := "goal"
			if book {
				target = "extras"
			}
			a.setExtension(target, false, book)
			tt.Frame()
			if tt.HasText("每日目标") || tt.HasText("/ 2,000") {
				t.Fatal(tt.Texts())
			}
			click(t, tt, "字数")
			tt.Frame()
			if tt.HasText("每日目标") {
				t.Fatal("disabled count opened goal")
			}
			a.setExtension(target, true, book)
			tt.Frame()
			if goalOf(a).Counter.Goal != 2000 {
				t.Fatal("goal was not restored")
			}
		})
	}
}

func TestFocusRemainsAlwaysOnInCore(t *testing.T) {
	a, tt, _ := writingFixture(t, "正文")
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if !a.write.focus {
		t.Fatal("focus did not start")
	}
	if _, ok := tt.Find("退出专注"); !ok {
		t.Fatal("exit focus button missing")
	}
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if a.write.focus {
		t.Fatal("focus did not stop")
	}
	if _, ok := tt.Find("专注写作"); !ok {
		t.Fatal("focus button missing")
	}
}

func TestCategoriesPageRemainsAlwaysAvailableInCore(t *testing.T) {
	a, tt, _ := writingFixture(t, "正文")
	if _, ok := a.pageIDs["cats.categories"]; !ok || !a.pages[pageCategories].available(a) {
		t.Fatal("category page missing")
	}
	clickMenu(tt, "文件", "菜单-作品分类")
	tt.Frame()
	if a.page != pageCategories {
		t.Fatal("category page did not open")
	}
	a.closeWork()
	tt.Frame()
	if a.pages[pageCategories].available(a) {
		t.Fatal("category page available on shelf")
	}
}

func TestGoalCounterUsesLocalExtensionDirectoryAndNeverDeskPreferences(t *testing.T) {
	a, _, _ := writingFixture(t, "正文")
	goalOf(a).SetGoal("2000")
	if savedGoal(t, a).Goal != 2000 {
		t.Fatal("goal not saved")
	}
	requireExtension(t, a.savePrefs())
	b, err := os.ReadFile(a.Store.StatePath())
	requireExtension(t, err)
	var prefs map[string]json.RawMessage
	requireExtension(t, json.Unmarshal(b, &prefs))
	for _, key := range []string{"day", "day_start", "day_goal", "days"} {
		if _, ok := prefs[key]; ok {
			t.Fatal("counter in desk prefs", key)
		}
	}
}

func TestTrashingChapterCountsAgainstToday(t *testing.T) {
	a, tt, id := writingFixture(t, "一二三")
	before := goalOf(a).Today(time.Now())
	n, _ := a.book.Tree().Node(id)
	a.trashNode(n)
	tt.Frame()
	if got := goalOf(a).Today(time.Now()); got != before-3 {
		t.Fatalf("today = %d, want %d", got, before-3)
	}
}

func TestSavingAndDroppingCategoriesRefreshesLoreAndCompletionInOpenBook(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚")
	_, err := a.Store.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "主角", Names: []string{"林晚"}}}})
	requireExtension(t, err)
	requireExtension(t, a.refresh())
	page := catsOf(a)
	page.Name, page.Target = "线索", "大纲"
	requireExtension(t, a.saveCategory())
	tt.Frame()
	if !slices.ContainsFunc(a.Store.Work().Categories, func(c workspace.Category) bool { return c.Name == "线索" }) {
		t.Fatal("new category missing")
	}
	if len(a.entities()) == 0 {
		t.Fatal("fixture has no completion names")
	}
	a.dropCategory("人物")
	tt.Frame()
	for _, entry := range a.book.Setting().Entries {
		if entry.Category == "人物" {
			t.Fatal("lore retained removed category")
		}
	}
	for _, entry := range a.entities() {
		if entry.Kind == "人物" {
			t.Fatal("completion retained removed category")
		}
	}
	// The live lore draw also observes the updated book, without reopening it.
	showTab(a, paneSetting)
	tt.Frame()
	if tt.HasText("删除-人物") {
		t.Fatal("stale lore category")
	}
}
