package desk

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/internal/testshot"
	"writer/locales"
)

func TestAroundKeepsALittleOnEachSide(t *testing.T) {
	if got := around("一二三四五林晚六七八九十", "林晚", 2); got != "…四五林晚六七…" {
		t.Fatal(got)
	}
	if got := around("林晚\n\n走了", "林晚", 5); got != "林晚 走了" {
		t.Fatal(got)
	}
}

func TestAroundMeasure(t *testing.T) {
	if got := around("甲乙ab\n关键\ncd丙丁", "关键", 3); got != "…ab 关键 cd…" {
		t.Fatalf("around = %q", got)
	}
	if got := around("甲乙", "无", 3); got != "" {
		t.Fatalf("missing match = %q", got)
	}
}

func TestFindAndReplaceInAChapter(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚说，林晚走了。")
	if err := tt.Click("查找替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	findOf(a).Query, findOf(a).With = "林晚", "沈砚"
	tt.Frame()
	if !tt.HasText("1 / 2") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("全部替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := shownEditor(a).Doc.String(); got != "沈砚说，沈砚走了。" {
		t.Fatalf("replaced %q", got)
	}
	shownEditor(a).Undo()
	if got := shownEditor(a).Doc.String(); got != "林晚说，林晚走了。" {
		t.Fatalf("undo %q", got)
	}
}

func TestFindWhatIsPicked(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚说，林晚走了。\n雨还在下。")
	shownEditor(a).Select(4, 6)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if findOf(a).Query != "林晚" || !tt.HasText("2 / 2") || !tt.Focused("查找") {
		t.Fatalf("query %q, %v, focused %v", findOf(a).Query, tt.Texts(), tt.Focused("查找"))
	}
	tt.Type("雨")
	tt.Frame()
	if findOf(a).Query != "雨" || !tt.HasText("1 / 1") {
		t.Fatalf("typed over: query %q", findOf(a).Query)
	}
	shownEditor(a).Select(6, 12)
	shownEditor(a).Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if findOf(a).Query != "雨" || !tt.Focused("查找") {
		t.Fatalf("a pick over two paragraphs: query %q, focused %v", findOf(a).Query, tt.Focused("查找"))
	}
}

func TestEscapeBacksOutOfFinding(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚说，林晚走了。")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	findOf(a).Query = "林晚"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s, e := shownEditor(a).Selection(); !tt.HasText("2 / 2") || s != 4 || e != 6 {
		t.Fatalf("Enter in the find bar went to %d-%d: %q", s, e, tt.Texts())
	}
	if tt.HasText("加入设定") {
		t.Error("stepping through what is found shows the bar over a pick")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if findOf(a).Finding || tt.HasText("2 / 2") || !tt.Focused("正文") {
		t.Fatalf("Escape left the find bar: finding %v, the prose focused %v", findOf(a).Finding, tt.Focused("正文"))
	}
	if !tt.HasText("加入设定") {
		t.Fatal("what was found is no longer picked in the prose")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s, e := shownEditor(a).Selection(); s != e || e != 6 || tt.HasText("加入设定") {
		t.Fatalf("a second Escape left the pick %d-%d", s, e)
	}
}

func TestFindInTheWholeBook(t *testing.T) {
	a, tt, first := writingFixture(t, "林晚走进雨里。")
	second, err := a.Store.NewChapter("", "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Store.WriteChapter(second, "门开了，林晚又看见了林晚的影子。", nil); err != nil {
		t.Fatal(err)
	}
	markUnchecked(a)
	tt.Frame()
	if err = tt.Click("查找替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("林晚")
	tt.Frame()
	if err = tt.Click("全书"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("全书 2 章、共 3 处") || !tt.HasText("门开了，林晚又看见了林晚的影子。") {
		t.Fatal(tt.Texts())
	}
	testshot.Save(t, "find-each-hit.png", tt.Image())
	if !tt.HasText("第二章 · 2 处") {
		t.Fatal(tt.Texts())
	}
	if _, ok := tt.Find("全书结果-第二章-1"); !ok {
		t.Fatal("missing first hit")
	}
	if err = tt.Click("全书结果-第二章-2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shownChapter(a) != second || !findOf(a).Finding || findOf(a).Wide || findOf(a).Current != 1 {
		t.Fatal("the chapter chosen did not open with the search", shownChapter(a), first)
	}
	if s, e := shownEditor(a).Selection(); s != 10 || e != 12 {
		t.Fatal("the chosen match is not selected", s, e)
	}
	if _, ok := tt.Find("全书结果-第二章-1"); ok {
		t.Fatal("book list remained")
	}
	if err = tt.Click("全书"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shownEditor(a).Replace(0, 0, "林晚")
	tt.Frame()
	if !tt.HasText("全书 2 章、共 4 处") {
		t.Fatal(tt.Texts())
	}
}

func TestReplaceThroughTheBook(t *testing.T) {
	a, tt, first := writingFixture(t, "林晚走进雨里。")
	second, err := a.Store.NewChapter("", "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Store.WriteChapter(second, "门开了，林晚又看见了林晚的影子。", nil); err != nil {
		t.Fatal(err)
	}
	markUnchecked(a)
	tt.Frame()
	if err = tt.Click("查找替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("林晚")
	findOf(a).With = "苏晴"
	tt.Frame()
	if err = tt.Click("全书"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err = tt.Click("全书替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("将全书 2 章中的 3 处“林晚”替换为“苏晴”？仅修改正文，设定和章纲不变；各章替换前均保存历史版本。") {
		t.Fatal("no asking", tt.Texts())
	}
	if ch, _ := a.Store.ReadChapter(second); ch.Text != "门开了，林晚又看见了林晚的影子。" {
		t.Fatal("replaced before asked", ch.Text)
	}
	testshot.Save(t, "find-replace-dialog.png", tt.Image())
	if err = tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if findOf(a).Sure || shownEditor(a).Doc.String() != "林晚走进雨里。" {
		t.Fatal("cancel changed prose")
	}
	if ch, _ := a.Store.ReadChapter(second); ch.Text != "门开了，林晚又看见了林晚的影子。" {
		t.Fatal("cancel changed disk")
	}
	if err = tt.Click("全书替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err = tt.Click("确定替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ch, _ := a.Store.ReadChapter(second); ch.Text != "门开了，苏晴又看见了苏晴的影子。" {
		t.Fatal(ch.Text)
	}
	if ch, _ := a.Store.ReadChapter(first); ch.Text != "苏晴走进雨里。" {
		t.Fatal(ch.Text)
	}
	if snaps, err := a.Store.Snapshots(second); err != nil || len(snaps) == 0 || snaps[0].Reason != "replace" {
		t.Fatal("no snapshot before replacing", snaps, err)
	}
	if !tt.HasText("全书未找到") {
		t.Fatal(tt.Texts())
	}
	shownEditor(a).Undo()
	if shownEditor(a).Doc.String() != "林晚走进雨里。" {
		t.Fatal("the chapter open cannot be undone", shownEditor(a).Doc.String())
	}
}

func TestBookFindLongListScrollAndFrameCost(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚走进雨里。")
	second, err := a.Store.NewChapter("", "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Store.WriteChapter(second, strings.Repeat("林晚走了。\n", 10000), nil); err != nil {
		t.Fatal(err)
	}
	markUnchecked(a)
	v := findOf(a)
	v.Finding = true
	v.Query = "林晚"
	for range 5 {
		tt.Frame()
	}
	measure := func() time.Duration {
		start := time.Now()
		for range 30 {
			tt.Frame()
		}
		return time.Since(start) / 30
	}
	base := measure()
	v.Wide = true
	for range 5 {
		tt.Frame()
	}
	if v.hitTotal != 10001 || len(v.hitRows) != 10003 {
		t.Fatal(v.hitTotal, len(v.hitRows))
	}
	first := &v.hitRows[0]
	cost := measure()
	if first != &v.hitRows[0] || len(tt.Texts()) > 200 {
		t.Fatal("steady frame rebuilt results or built hidden rows")
	}
	at, ok := tt.Find("全书结果-第二章-1")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.Scroll(at.X+10, at.Y+10, 0, 1200)
	tt.Frame()
	tt.Frame()
	if start, _ := v.hitList.Visible(); start == 0 {
		t.Fatal("results did not scroll")
	}
	testshot.Save(t, "find-long-scrolled.png", tt.Image())
	start, _ := v.hitList.Visible()
	index := start + 2
	if index >= len(v.hitRows) {
		t.Fatal(index)
	}
	row := v.hitRows[index]
	label := fmt.Sprintf("全书结果-第二章-%d", row.Match+1)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shownChapter(a) != second || v.Wide || v.Current != row.Match {
		t.Fatal("scrolled result did not open", v.Current, row.Match)
	}
	want := v.Hits[row.Chapter].Matches[row.Match]
	if s, e := shownEditor(a).Selection(); s != want.Start || e != want.End {
		t.Fatal(s, e, want)
	}
	t.Logf("steady frame: closed=%s; 10,001 hits=%s", base, cost)
	if cost > max(base*3, 20*time.Millisecond) {
		t.Fatal("long results slowed steady frames", base, cost)
	}
}

func TestFindReplacementSafetyGates(t *testing.T) {
	for _, state := range []string{"lost", "paused", "external"} {
		for _, wide := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/book-%t", state, wide), func(t *testing.T) {
				const original = "林晚说，林晚走了。"
				a, tt, id := writingFixture(t, original)
				v := findOf(a)
				v.Finding, v.Wide, v.Query, v.With = true, wide, "林晚", "苏晴"
				tt.Frame()
				tt.Frame()
				click := func(label string) {
					t.Helper()
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
				}
				click(locales.FindReplaceWith())
				if !tt.Focused(locales.FindReplaceWith()) {
					t.Fatal("replacement field is not focused")
				}
				switch state {
				case "lost":
					v.lostGate = true
				case "paused":
					v.pausedGate = true
				case "external":
					v.externalGate = true
				}
				tt.Frame()
				if a.findLost() != (state == "lost") || a.findPaused() != (state != "lost") {
					t.Fatal("safety signals are not isolated", a.findLost(), a.findPaused())
				}
				if len(shownEditor(a).Doc.Find(v.Query)) != 2 || wide && v.hitTotal != 2 {
					t.Fatal("gate must be tested with hits")
				}
				version := shownEditor(a).Doc.Version()
				start, end := shownEditor(a).Selection()
				unchanged := func() {
					t.Helper()
					if shownEditor(a).Doc.Version() != version || shownEditor(a).Doc.String() != original || v.Sure {
						t.Fatal("blocked action changed the editor or opened replacement review")
					}
					if s, e := shownEditor(a).Selection(); s != start || e != end {
						t.Fatal("blocked action moved the selection", s, e)
					}
					ch, err := a.Store.ReadChapter(id)
					if err != nil || ch.Text != original {
						t.Fatal("blocked action changed disk", ch, err)
					}
				}
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				unchanged()
				if wide {
					click(locales.FindReplaceBook())
					unchanged()
				} else if state == "lost" {
					for _, label := range []string{locales.FindReplace(), locales.FindReplaceAll()} {
						click(label)
						unchanged()
						if tt.Focused(label) {
							t.Fatal("disabled replacement button took focus", label)
						}
					}
				}
				v.lostGate, v.pausedGate, v.externalGate = false, false, false
				tt.Frame()
				if wide {
					click(locales.FindReplaceBook())
					if !v.Sure {
						t.Fatal("replacement review did not recover")
					}
					click("取消")
				}
				click(locales.FindReplaceWith())
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if got := shownEditor(a).Doc.String(); got != "苏晴说，林晚走了。" {
					t.Fatal("Enter did not recover after the safety signal cleared", got)
				}
			})
		}
	}
}
