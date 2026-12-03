package propose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"writer/desk/kit"
	"writer/editor"
	"writer/internal/testtmp"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

func TestAProposalFindsItsPlace(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "测试", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	volume, err := st.NewChapter("", "第一卷", true)
	if err != nil {
		t.Fatal(err)
	}
	two, err := st.NewChapter(volume, "第二章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteChapter(two, "她推开门。\n灯灭了。\n灯灭了。她没动。", nil); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		in   proposeArgs
		want string
		got  workspace.Proposal
	}{
		{in: proposeArgs{Chapter: "第二章", At: "replace", Quote: "“她推开门”", Text: "她撞开门。"}, got: workspace.Proposal{Chapter: two, Title: "第二章", At: "replace", Quote: "她推开门", Text: "她撞开门。"}},
		{in: proposeArgs{Chapter: "第二章", At: "after", Quote: "她没动。", Text: "\n她等着。"}, got: workspace.Proposal{Chapter: two, Title: "第二章", At: "after", Quote: "她没动。", Text: "\n她等着。"}},
		{in: proposeArgs{Chapter: "第二章", At: "all", Text: "全新的一章。"}, got: workspace.Proposal{Chapter: two, Title: "第二章", At: "all", Text: "全新的一章。"}},
		{in: proposeArgs{Chapter: "第二章", At: "replace", Quote: "灯灭了。", Text: "x"}, want: "出现了 2 次"},
		{in: proposeArgs{Chapter: "第二章", At: "replace", Quote: "她跑了", Text: "x"}, want: "找不到 quote"},
		{in: proposeArgs{Chapter: "第二章", At: "after", Text: "x"}, want: "要在 quote 里逐字复制"},
		{in: proposeArgs{Chapter: "第一卷", At: "end", Text: "x"}, want: "是一卷"},
		{in: proposeArgs{Chapter: "第九章", At: "end", Text: "x"}, want: "没有叫「第九章」的章"},
		{in: proposeArgs{Chapter: "第二章", At: "middle", Text: "x"}, want: "at 只能是"},
		{in: proposeArgs{Chapter: "第二章", At: "end", Text: " \n "}, want: "text 要写新的正文"},
	} {
		raw, _ := json.Marshal(c.in)
		out := runProposal(context.Background(), modules.ToolEnv{Store: st, Shared: backend.NewToolShared(st)}, raw)
		switch {
		case c.want != "" && (!out.Failed || !strings.Contains(out.Text, c.want) || out.Proposal != nil):
			t.Errorf("%+v: %s", c.in, out.Text)
		case c.want == "" && (out.Failed || out.Proposal == nil || *out.Proposal != c.got):
			t.Errorf("%+v: %s %+v", c.in, out.Text, out.Proposal)
		}
	}
}

type stubHost struct {
	modules.Host
	st   *workspace.Store
	chID string
	ed   *editor.Editor
}

func (h *stubHost) Store() *workspace.Store               { return h.st }
func (h *stubHost) Chapter() (string, *editor.Editor, bool) { return h.chID, h.ed, h.ed != nil }
func (h *stubHost) ChapterText(string) string             { return h.ed.Doc.String() }
func (h *stubHost) EnsureTab(string)                      {}
func (h *stubHost) Refresh() error                        { return nil }
func (h *stubHost) Notices() *kit.Status                  { return &kit.Status{} }

func TestToolRejectsCompletedProposalAfterStopAndDropOffWritesFateOff(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "测试", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chID, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteChapter(chID, "第一段。", nil); err != nil {
		t.Fatal(err)
	}
	sess, err := st.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	ed := editor.New(editor.NewDoc("第一段。"), editor.Options{})
	sh := &stubHost{st: st, chID: chID, ed: ed}
	var v View
	v.Init(sh, nil, nil)
	v.Start()

	v.Frame = ProposalFrame{Active: true, Session: sess}
	v.TakeProposal("c1", workspace.Proposal{Chapter: chID, Title: "第一章", At: workspace.ProposeEnd, Text: "新增一段。"}, false, "ds/chat")
	if len(v.Props) != 1 {
		t.Fatalf("props = %d", len(v.Props))
	}

	// Simulate AI turning off while proposal is pending.
	v.Stop(true, false)
	if len(v.Props) != 0 {
		t.Fatalf("props after Stop(aiOff=true) = %d", len(v.Props))
	}
	events, err := st.Events(sess)
	if err != nil || len(events) != 1 || events[0].Role != workspace.RoleFate || events[0].Fate != workspace.FateOff {
		t.Fatalf("events after DropOff = (%+v, %v)", events, err)
	}

	// Tool executed while inactive fails cleanly.
	raw, _ := json.Marshal(proposeArgs{Chapter: "第一章", At: workspace.ProposeEnd, Text: "新段落"})
	out := v.Tool().Run(context.Background(), modules.ToolEnv{
		Store: st, Session: sess, Call: "c2", Shared: backend.NewToolShared(st),
	}, raw)
	if !out.Failed || out.Text != proposalNotTaken {
		t.Fatalf("tool result while stopped = %+v", out)
	}
}
