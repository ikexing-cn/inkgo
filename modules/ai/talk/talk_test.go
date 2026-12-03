package talk

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/internal/testtmp"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type labelBackend struct{ backend.Backend }

func (labelBackend) EffortLabel(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func TestReplyLabel(t *testing.T) {
	a := &Panel{aiBackend: labelBackend{}}
	for _, tc := range []struct {
		name, effort, want string
	}{
		{"deepseek/deepseek-flash", "", "deepseek-flash"},
		{"relay/vendor/deepseek-flash", "high", "deepseek-flash · High"},
		{"bare", "low", "bare · Low"},
		{"", "high", ""},
		{"provider/", "high", ""},
	} {
		if got := a.ReplyLabel(tc.name, tc.effort); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestChatTablesFollowLocale(t *testing.T) {
	tag := "en"
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return "zh-Hans" }) })
	for _, tc := range []struct{ tag, part, fate, where string }{
		{"en", "Chapter Cards", "Accepted", "After a Sentence"},
		{"zh-Hans", "本章的卡片", "已采纳", "接在一句之后"},
	} {
		tag = tc.tag
		for label, pair := range map[string][2]string{
			"part":  {partNames[workspace.PartCards](), tc.part},
			"fate":  {fateNames[workspace.FateTaken](), tc.fate},
			"where": {whereNames[workspace.ProposeAfter](), tc.where},
		} {
			if pair[0] != pair[1] {
				t.Errorf("%s %s: got %q, want %q", tag, label, pair[0], pair[1])
			}
		}
	}
}

func stillTester(draw func(*ui.Context), w, h int) *ui.Tester {
	tt := ui.NewTester(draw, w, h)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	return tt
}

func TestDigestNamesEntries(t *testing.T) {
	entry := workspace.Entry{ID: "entry", Text: "主角怕黑"}
	opened := ""
	a := &Markdown{Palette: kit.LightPalette, Entries: func() []workspace.Entry { return []workspace.Entry{entry} }, ShowEntry: func(e workspace.Entry) { opened = e.ID }}
	src := "提到 [1] 和 [99]。\n\n`[1]`\n\n```\n[1]\n```\n\n[外部链接](https://example.com)"
	tt := stillTester(func(c *ui.Context) { a.Draw(c, src, kit.DigestText) }, 720, 800)
	for _, text := range []string{"「主角怕黑」", "[99]", "[1]"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in %q", text, tt.Texts())
		}
	}
	if err := tt.Click("外部链接"); err != nil {
		t.Fatal(err)
	}
	if opened != "" {
		t.Fatal("an external link opened an entry")
	}
	if err := tt.Click("主角怕黑"); err != nil {
		t.Fatal(err)
	}
	if opened != entry.ID {
		t.Fatalf("opened entry %q, want %q", opened, entry.ID)
	}
	if urls := tt.OpenedURLs(); len(urls) != 0 {
		t.Fatalf("digest opened %q", urls)
	}
}

func TestDigestKeepsCode(t *testing.T) {
	entry := workspace.Entry{ID: "entry", Text: "主角怕黑"}
	a := &Markdown{Palette: kit.LightPalette, Entries: func() []workspace.Entry { return []workspace.Entry{entry} }, ShowEntry: func(workspace.Entry) {}}
	for _, code := range []string{
		"`[1]`", "``[1] ` [1]``", "```\n[1]\n```", "~~~\n[1]\n~~~",
		"    [1]\n", "> ```\n> [1]\n> ```", "- `[1]`",
	} {
		if got := a.Digest(code); got != code {
			t.Errorf("code %q became %q", code, got)
		}
	}
}

func TestDigestEscapesNames(t *testing.T) {
	entry := workspace.Entry{ID: "entry", Text: "主角怕黑"}
	a := &Markdown{Palette: kit.LightPalette, Entries: func() []workspace.Entry { return []workspace.Entry{entry} }, ShowEntry: func(workspace.Entry) {}}
	name := "灯[塔]*_`\\|<&~"
	entry.Names = []string{name}
	src := "**[1]**，再提到 [01] 和 [999]。\n\n| 设定 |\n|---|\n| [1] |"
	tt := stillTester(func(c *ui.Context) { a.Draw(c, src, kit.DigestText) }, 720, 800)
	if !tt.HasText("「"+name+"」") || !tt.HasText("[999]") {
		t.Fatal("entry name changed the Markdown", tt.Texts())
	}
	if got := a.Digest(src); strings.Count(got, "inkgo-entry:") != 3 {
		t.Fatalf("references missing from %q", got)
	}
}

func TestMarkdownStreamFinishes(t *testing.T) {
	entry := workspace.Entry{ID: "entry", Text: "主角怕黑"}
	a := &Markdown{Palette: kit.LightPalette, Entries: func() []workspace.Entry { return []workspace.Entry{entry} }, ShowEntry: func(workspace.Entry) {}}
	src := "开头。\n\n**正在写"
	done := false
	tt := stillTester(func(c *ui.Context) {
		if done {
			a.Draw(c, src, kit.ReplyText)
		} else {
			a.Stream(c, src, kit.ReplyText)
		}
	}, 720, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("正在写") || tt.HasText("**") {
		t.Fatal("unfinished emphasis did not show", tt.Texts())
	}
	src += "完**。\n\n[链接](https://example.com)"
	tt.Frame()
	done = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("正在写完") || !tt.HasText("链接") || tt.HasText("**") {
		t.Fatal("finished reply did not show", tt.Texts())
	}
	if err := tt.Click("链接"); err != nil {
		t.Fatal(err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 0 {
		t.Fatalf("stream opened %q", urls)
	}
}

func TestPreloadedMapsTheTalksContext(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "雨城", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	vol, err := st.NewChapter("", "第一卷", true)
	if err != nil {
		t.Fatal(err)
	}
	one, err := st.NewChapter(vol, "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteChapter(one, "上一章的正文。", nil); err != nil {
		t.Fatal(err)
	}
	two, err := st.NewChapter(vol, "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveCard(workspace.Card{Title: "灯灭了", Chapter: two}, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Preloaded(st, backend.Material{Setting: true, Outline: true}, workspace.AIDraft, two)
	if err != nil || !got.Previous || got.Outlines != VolumeChapters || got.Tokens <= 0 || got.Cards != 1 {
		t.Fatal(got, err)
	}
	got, err = Preloaded(st, backend.Material{Setting: true, Outline: true}, workspace.AIRewrite, two)
	if err != nil || got.Previous || got.Outlines != VolumeChapters || got.Tokens <= 0 || got.Cards != 1 {
		t.Fatal(got, err)
	}
	got, err = Preloaded(st, backend.Material{Setting: true, Outline: true}, workspace.AIDraft, one)
	if err != nil || got.Previous {
		t.Fatal(got, err)
	}
}

func TestPreloadedReportsNoOutlineProviderInsteadOfEmptyOutlines(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "书", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chapter, err := st.NewChapter("", "章", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.WriteOutline(chapter, "章纲内容"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveCard(workspace.Card{Title: "本章卡片", Chapter: chapter}, ""); err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{workspace.AIDraft, workspace.AIRewrite} {
		off, err := Preloaded(st, backend.Material{}, origin, chapter)
		if err != nil {
			t.Fatal(err)
		}
		on, err := Preloaded(st, backend.Material{Setting: true, Outline: true}, origin, chapter)
		if err != nil {
			t.Fatal(err)
		}
		if off.Outlines != NoOutlines || off.Cards != 0 || on.Outlines != BookVolumes || on.Cards != 1 || off.Tokens >= on.Tokens {
			t.Fatal(off, on)
		}
	}
}
