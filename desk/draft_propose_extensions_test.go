package desk

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/propose"
	"writer/workspace"
)

func TestDraftAndProposeOffRemoveEveryContributionAndOnRestoresThemGlobally(t *testing.T) {
	for _, id := range []string{"draft", "propose"} {
		t.Run(id, func(t *testing.T) {
			a, tt, ch := writingFixture(t, "原文。")
			before := slices.Clone(a.modViews.moduleViews["ai"].adds)
			if len(before) == 0 {
				t.Fatal("empty ledger")
			}
			if id == "propose" {
				proposeOf(a).Frame.Session = talkOf(a).Session
				proposeOf(a).TakeProposal("test", workspace.Proposal{Chapter: ch, Title: "第一章", At: workspace.ProposeEnd, Text: "提议。"}, false, "model")
				tt.Frame()
				if len(shownEditor(a).InlineBlocks()) == 0 {
					t.Fatal("proposal missing")
				}
			}
			a.setExtension(id, false, false)
			tt.Frame()
			if id == "draft" && draftCommand(a) != nil {
				t.Fatal("disabled draft command survived")
			}
			if id == "propose" {
				if a.rewriteCommand() != nil || len(shownEditor(a).InlineBlocks()) != 0 || aiModOf(a).Settings().Propose {
					t.Fatal("disabled proposals or command survived")
				}
			}
			a.setExtension(id, true, false)
			tt.Frame()
			if len(a.modViews.moduleViews["ai"].adds) != len(before) {
				t.Fatal("ledger lost declarations")
			}
			if id == "propose" {
				if !aiModOf(a).Settings().Propose || a.rewriteCommand() == nil {
					t.Fatal("propose contributions did not return")
				}
				proposeOf(a).TakeProposal("restored", workspace.Proposal{Chapter: ch, Title: "第一章", At: workspace.ProposeEnd, Text: "恢复。"}, false, "model")
				tt.Frame()
				if len(shownEditor(a).InlineBlocks()) == 0 {
					t.Fatal("restored propose could not accept proposals")
				}
			}
		})
	}
}

func TestDraftAndRewriteAreAbsentWhenTalkOffAndReturnWhenOn(t *testing.T) {
	a, tt, _ := writingFixture(t, "原文。")
	shownEditor(a).Select(0, 2)
	a.setExtension("talk", false, false)
	tt.Frame()
	if draftCommand(a).present(a) || a.rewriteAvailable() {
		t.Fatal("talk commands remained")
	}
	a.setExtension("talk", true, false)
	tt.Frame()
	if !draftCommand(a).present(a) || !a.rewriteAvailable() {
		t.Fatal("talk commands did not return")
	}
}

func TestAICoarseModuleLedgerKeepsAddsConsistent(t *testing.T) {
	a, _, _ := writingFixture(t, "原文")
	before := slices.Clone(a.modViews.moduleViews["ai"].adds)
	if len(before) == 0 {
		t.Fatal("ai empty ledger")
	}
	a.setExtension("ai", false, false)
	a.setExtension("ai", true, false)
	if !slices.Equal(a.modViews.moduleViews["ai"].adds, before) {
		t.Fatal("ai lost ledger adds across toggle")
	}
}

func (a *App) rewriteCommand() *command {
	for _, c := range a.moduleCommands() {
		if c.id == "propose.rewrite" {
			return c.cmd
		}
	}
	return nil
}
func (a *App) rewriteAvailable() bool { c := a.rewriteCommand(); return c != nil && c.available(a) }
func (a *App) runRewrite() {
	if c := a.rewriteCommand(); c != nil && c.available(a) {
		c.run(a)
	}
}

func TestProposeOffReceivesNoProposalAndHasNoCardActions(t *testing.T) {
	a, tt, _ := writingFixture(t, "原文。")
	a.setExtension("propose", false, false)
	tt.Frame()
	if aiModOf(a).Settings().Propose {
		t.Fatal("receiver remained")
	}
	p := talkOf(a)
	p.Events = []workspace.Event{{Role: workspace.RoleResult, Call: "old", Proposal: &workspace.Proposal{Title: "第一章", At: workspace.ProposeEnd, Text: "建议。"}}}
	if len(shownEditor(a).InlineBlocks()) != 0 {
		t.Fatal("proposal displayed while off")
	}
	cards := stillTester(func(c *ui.Context) { p.PropCard(c, p.Session, p.Events[0]) }, 600, 200)
	cards.Frame()
	if cards.HasText("在正文中查看") {
		t.Fatal("disabled proposal card has an action")
	}
}

func TestStoryOptionalForProposalAcceptanceAndMarksReturn(t *testing.T) {
	a, tt, ch := writingFixture(t, "原文。")
	a.setExtension("story", false, false)
	p := proposeOf(a)
	p.Frame.Session = talkOf(a).Session
	p.TakeProposal("optional", workspace.Proposal{Chapter: ch, Title: "第一章", At: workspace.ProposeEnd, Text: "建议。"}, false, "model")
	tt.Frame()
	if len(shownEditor(a).InlineBlocks()) != 1 {
		t.Fatal("story off disabled proposals")
	}
	p.TakeProps(p.Props)
	if len(shownEditor(a).Doc.Ranges()) == 0 {
		t.Fatal("accepted text has no provenance")
	}
	a.setExtension("story", true, false)
	tt.Frame()
	if len(a.modViews.decorations) == 0 {
		t.Fatal("prose marks did not return")
	}
}

func TestProposeToolReceivesItsOwnCompletedProposalWithoutTalkResultHandover(t *testing.T) {
	a, tt, ch := writingFixture(t, "原文。")
	session := talkOf(a).Session
	proposeOf(a).Begin()
	tool := proposeOf(a).Tool()
	result := tool.Run(context.Background(), modules.ToolEnv{Store: a.Store, Shared: backend.NewToolShared(a.Store), Session: session, Call: "own", Model: "test"}, json.RawMessage(`{"chapter":"第一章","at":"end","text":"工具自己收到。"}`))
	if result.Failed || result.Proposal == nil {
		t.Fatal(result)
	}
	proposeOf(a).Follow(propose.ProposalFrame{Session: session})
	tt.Frame()
	if len(proposeOf(a).Props) != 1 || proposeOf(a).Props[0].Chapter != ch {
		t.Fatal("completion required talk result handover")
	}
}
