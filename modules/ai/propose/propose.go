// Package propose owns AI edit suggestions and rewriting on the prose.
package propose

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

// ProposalUpdate streams or delivers a single proposed prose edit from talk.
type ProposalUpdate struct {
	Call     string
	Proposal workspace.Proposal
	Writing  bool
	Model    string
}

// ProposalFrame is a frame-thread snapshot of an active discussion run.
type ProposalFrame struct {
	Active  bool
	Visible bool
	Looking bool
	Session string
	Chapter string
	Updates []ProposalUpdate
	Failed  []string
	Stop    func()
}

type completedProposal struct {
	store                *workspace.Store
	session, call, model string
	p                    workspace.Proposal
}

// View keeps proposal state and placement caches on the frame thread.
type View struct {
	completedMu sync.Mutex
	completed   []completedProposal
	active      bool
	gen         uint64
	of          *workspace.Store

	host      modules.Host
	StartTalk func(ui.Services, workspace.Event) bool
	OpenTalk  func(string)

	// Frame is the latest copied talk snapshot on the frame thread.
	Frame ProposalFrame
	// Props holds undecided proposals.
	Props   []*Proposal
	propVer int
	seen    map[string]bool
	placed  placedKey
	// Rewriting reports whether the rewrite request bar is open.
	Rewriting bool
	// Instruction is the author's rewrite request.
	Instruction string
	// Leaving resumes the pending navigation after the author discards proposals.
	Leaving func()
}

// Init wires the module host callbacks.
func (v *View) Init(host modules.Host, startTalk func(ui.Services, workspace.Event) bool, openTalk func(string)) {
	v.host, v.StartTalk, v.OpenTalk = host, startTalk, openTalk
}

// Start activates proposal tracking for the current book session.
func (v *View) Start() {
	v.completedMu.Lock()
	v.active = true
	v.gen++
	v.completed = nil
	v.completedMu.Unlock()
	if v.host != nil {
		if st := v.host.Store(); st != v.of {
			v.of = st
			v.Props = nil
			v.seen = nil
			v.propVer++
			v.Instruction = ""
		}
	}
}

// Stop stops proposal tracking and drops pending proposals according to whether
// AI or talk stopped.
func (v *View) Stop(aiOff, talkOff bool) {
	v.completedMu.Lock()
	v.active = false
	v.gen++
	v.completed = nil
	v.completedMu.Unlock()
	v.Frame = ProposalFrame{}
	if aiOff {
		v.dropProps(v.Props, workspace.FateOff)
	} else if talkOff {
		v.Drop()
	}
	if ed := v.ed(); ed != nil {
		ed.SetInlineBlocks(nil, propRoom)
		ed.SetSelectionPriority(false)
	}
	v.Rewriting = false
	v.Leaving = nil
	v.placed = placedKey{}
}

// Begin resets edit-suggestion deduplication on the frame thread.
func (v *View) Begin() { v.seen = map[string]bool{} }

// Follow receives a copied discussion frame.
func (v *View) Follow(f ProposalFrame) { v.Frame = f; v.receiveCompleted(); v.followProps() }

// Finish drops unfinished text from this conversation on the frame thread.
func (v *View) Finish(session string) {
	v.Frame.Session = session
	v.unfinishedProps()
	v.Frame.Active = false
}

// Drop discards the book's undecided proposals on the frame thread.
func (v *View) Drop() {
	v.completedMu.Lock()
	v.completed = nil
	v.completedMu.Unlock()
	v.dropProps(v.Props, workspace.FateClosed)
	if ed := v.ed(); ed != nil {
		ed.SetInlineBlocks(nil, propRoom)
	}
	v.placed = placedKey{}
	v.Frame.Active = false
}

// DropOff discards undecided proposals when AI turns off.
func (v *View) DropOff() {
	v.completedMu.Lock()
	v.completed = nil
	v.completedMu.Unlock()
	v.dropProps(v.Props, workspace.FateOff)
	if ed := v.ed(); ed != nil {
		ed.SetInlineBlocks(nil, propRoom)
		ed.SetSelectionPriority(false)
	}
	v.Rewriting = false
	v.Leaving = nil
	v.placed = placedKey{}
	v.Frame.Active = false
}

// State queries a pending edit suggestion on the frame thread.
func (v *View) State(session, call string) (bool, bool) {
	p := v.propOf(session, call)
	if p == nil {
		return false, false
	}
	return true, p.Writing
}

// ShowProposal brings a pending edit suggestion into view on the frame thread.
func (v *View) ShowProposal(session, call string) {
	if p := v.propOf(session, call); p != nil {
		v.showProp(p)
	}
}

// Tool returns the guarded propose_edit AITool bound to this view's active session.
func (v *View) Tool() modules.AITool {
	tool := TalkTool()
	run := tool.Run
	tool.Run = func(ctx context.Context, env modules.ToolEnv, raw json.RawMessage) modules.ToolResult {
		v.completedMu.Lock()
		active, gen := v.active, v.gen
		v.completedMu.Unlock()
		result := run(ctx, env, raw)
		if result.Proposal != nil {
			accepted := false
			v.completedMu.Lock()
			if active && v.active && v.gen == gen && ctx.Err() == nil {
				accepted = true
				v.completed = append(v.completed, completedProposal{env.Store, env.Session, env.Call, env.Model, *result.Proposal})
			}
			v.completedMu.Unlock()
			if !accepted {
				return modules.ToolResult{Failed: true, Text: proposalNotTaken}
			}
		}
		return result
	}
	return tool
}

// MarginSource returns the ai-written margin source for registration with StoryAPI.
func (v *View) MarginSource() modules.MarginSource {
	return modules.MarginSource{
		Key: func() any {
			ed := v.ed()
			ver := 0
			if ed != nil {
				ver = ed.Doc.Version()
			}
			return struct {
				ed  *editor.Editor
				ver int
			}{ed, ver}
		},
		Notes: func(string, string) []modules.MarginItem {
			ed := v.ed()
			if ed == nil {
				return nil
			}
			var out []modules.MarginItem
			for _, r := range ed.Doc.Ranges() {
				if r.Kind == workspace.MarkAI && !r.Orphaned {
					out = append(out, modules.MarginItem{Start: r.Start, End: r.End, Look: workspace.MarkAI})
				}
			}
			return out
		},
	}
}

// SelectionButton returns the floating rewrite button for selected prose.
func (v *View) SelectionButton() modules.SelectionButton {
	return modules.SelectionButton{
		Icon:      kit.IcPen,
		Label:     aitext.EditorAIRewrite,
		Tip:       aitext.EditorRewriteSel,
		Available: v.canRewrite,
		Run:       v.OpenRewrite,
	}
}

// Command returns the prose rewrite command.
func (v *View) Command() modules.Command {
	return modules.Command{
		ID:   "propose.rewrite",
		Name: aitext.EditorAIRewriteMore,
		Can:  v.canRewrite,
		Run:  v.OpenRewrite,
	}
}

// SelectionMenu returns the context-menu rewrite action.
func (v *View) SelectionMenu() modules.SelectionMenu {
	return modules.SelectionMenu{
		Order: -20,
		Actions: []modules.SelectionAction{{
			Label:    aitext.EditorAIRewriteMore(),
			Disabled: !v.canRewrite(),
			Run:      v.OpenRewrite,
		}},
	}
}

// BeforeEditor places pending proposals and draws the rewrite/proposal bar.
func (v *View) BeforeEditor(c *ui.Context) {
	if ed := v.ed(); ed != nil {
		v.placeProps()
		v.aiBar(c)
		ed.SetSelectionPriority(v.Rewriting)
	}
}

// ProseOverlay draws floating accept/discard actions beside each proposal.
func (v *View) ProseOverlay(c *ui.Context) {
	if v.ed() != nil {
		v.propActs(c)
	}
}

// LeaveOverlay returns the modal confirmation overlay when leaving with undecided proposals.
func (v *View) LeaveOverlay() modules.Overlay {
	return modules.Overlay{Open: func() bool { return v.Leaving != nil }, Draw: v.leaveView}
}

// WritingKey returns keyboard handling for the rewrite bar.
func (v *View) WritingKey() modules.WritingKey {
	return modules.WritingKey{
		HideSelection: func() bool { return v.Rewriting },
		Close:         func() { v.Rewriting = false },
	}
}

// RefreshViewState prunes proposals for deleted chapters.
func (v *View) RefreshViewState() error {
	v.pruneProps()
	return nil
}

func (v *View) ed() *editor.Editor {
	if v.host == nil {
		return nil
	}
	_, ed, _ := v.host.Chapter()
	return ed
}

func (v *View) node() string {
	if v.host == nil {
		return ""
	}
	id, _, _ := v.host.Chapter()
	return id
}

func (v *View) title() string { s, _ := v.host.ChapterTitle(v.node()); return s }

func (v *View) canRewrite() bool {
	ed := v.ed()
	return ed != nil && !ed.ReadOnly() && func() bool { s, e := ed.Selection(); return s != e }()
}

func (v *View) warn(err error) {
	if err != nil && v.host != nil {
		if n := v.host.Notices(); n != nil {
			n.Warn(err)
		}
	}
}

func (v *View) beginTalk(c *ui.Context, e workspace.Event) bool {
	if v.StartTalk == nil {
		return false
	}
	return v.StartTalk(c.Services(), e)
}

func (v *View) receiveCompleted() {
	v.completedMu.Lock()
	got := v.completed
	v.completed = nil
	v.completedMu.Unlock()
	if v.host == nil {
		return
	}
	for _, p := range got {
		if p.store == v.host.Store() && p.session == v.Frame.Session {
			v.TakeProposal(p.call, p.p, false, p.model)
		}
	}
}

func storedMarks(rs []editor.Range) []workspace.ChapterMark {
	var out []workspace.ChapterMark
	for _, r := range rs {
		out = append(out, workspace.ChapterMark{
			Kind: r.Kind, Start: r.Start, End: r.End, Note: r.Tag,
			Orphaned: r.Orphaned, Quote: r.Quote,
			ID: r.Meta["key"], Of: r.Meta["ref"], At: r.Meta["at"], Dropped: r.Meta["dropped"] == "1",
		})
	}
	return out
}
