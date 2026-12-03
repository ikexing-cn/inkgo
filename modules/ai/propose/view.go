package propose

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

// Proposal is a change an AI proposed in a talk that the author has not
// decided on.
type Proposal struct {
	workspace.Proposal
	session, call string
	model         string
	base          string
	near          int
	Writing       bool
	fresh         bool
	placed        bool
	shown         bool
}

// ID names p to the editor.
func (p *Proposal) ID() string { return p.session + "/" + p.call }

const (
	propRoom  = 132
	propInset = 10
)

type placedKey struct {
	ed            *editor.Editor
	ver, Proposal int
}

func (w *View) propOf(session, call string) *Proposal {
	for _, p := range w.Props {
		if p.session == session && p.call == call {
			return p
		}
	}
	return nil
}

func (a *View) followProps() {
	f := a.Frame
	if !f.Active || a.host == nil || a.host.Store() == nil {
		return
	}
	for _, u := range f.Updates {
		a.TakeProposal(u.Call, u.Proposal, u.Writing, u.Model)
	}
	for _, call := range f.Failed {
		if p := a.propOf(f.Session, call); p != nil && p.Writing {
			a.forget(p)
		}
	}
}

// TakeProposal shows what the call of the turn in flight proposes: as far as
// its text came, or whole.
func (a *View) TakeProposal(call string, p workspace.Proposal, writing bool, model string) {
	session := a.Frame.Session
	key := session + "/" + call
	if a.seen[key] {
		pr := a.propOf(session, call)
		switch {
		case pr == nil || !pr.Writing:
		case writing:
			if pr.Text != p.Text {
				pr.Text = p.Text
				a.propVer++
			}
		default:
			pr.Proposal, pr.Writing, pr.fresh, pr.model = p, false, true, model
			a.propVer++
		}
		return
	}
	if a.seen == nil {
		a.seen = map[string]bool{}
	}
	a.seen[key] = true
	pr := &Proposal{Proposal: p, session: session, call: call, model: model, Writing: writing, base: a.chapterText(p.Chapter)}
	var over []*Proposal
	if at, ok := pr.forEditor(pr.base); ok {
		for _, q := range a.Props {
			if q.Chapter != p.Chapter {
				continue
			}
			if qat, ok := q.forEditor(pr.base); ok && samePlace(at, qat, p.At == workspace.ProposeAll || q.At == workspace.ProposeAll) {
				over = append(over, q)
			}
		}
	}
	a.dropProps(over, workspace.FateReplaced)
	a.Props = append(a.Props, pr)
	a.propVer++
	if a.node() != p.Chapter && a.host != nil {
		a.host.EnsureTab(p.Chapter)
	}
}

func samePlace(p, q editor.InlineBlock, whole bool) bool {
	switch {
	case whole:
		return true
	case p.Start == p.End && q.Start == q.End:
		return p.Start == q.Start
	case p.Start == p.End:
		return q.Start < p.Start && p.Start < q.End
	case q.Start == q.End:
		return p.Start < q.Start && q.Start < p.End
	}
	return max(p.Start, q.Start) < min(p.End, q.End)
}

func (a *View) unfinishedProps() {
	if !a.Frame.Active {
		return
	}
	n := len(a.Props)
	a.Props = slices.DeleteFunc(a.Props, func(p *Proposal) bool { return p.Writing && p.session == a.Frame.Session })
	if len(a.Props) != n {
		a.propVer++
	}
}

func (a *View) forget(p *Proposal) {
	a.Props = slices.DeleteFunc(a.Props, func(q *Proposal) bool { return q == p })
	a.propVer++
}

func (a *View) dropProps(ps []*Proposal, fate string) {
	if len(ps) == 0 {
		return
	}
	ps = slices.Clone(ps)
	shown := false
	var st *workspace.Store
	if a.host != nil {
		st = a.host.Store()
	}
	for _, p := range ps {
		a.Props = slices.DeleteFunc(a.Props, func(q *Proposal) bool { return q == p })
		if st != nil {
			_, err := st.Append(p.session, workspace.Event{Role: workspace.RoleFate, Call: p.call, Fate: fate})
			a.warn(err)
		}
		shown = true
	}
	a.propVer++
	if shown && a.host != nil {
		a.warn(a.host.Refresh())
	}
}

func (a *View) letGo(ps []*Proposal) {
	if slices.ContainsFunc(ps, func(p *Proposal) bool { return p.Writing }) && a.Frame.Stop != nil {
		a.Frame.Stop()
	}
	a.dropProps(ps, workspace.FateDropped)
}

// TakeProps puts the proposals ps of the chapter shown into its text.
func (a *View) TakeProps(ps []*Proposal) {
	ed := a.ed()
	if ed == nil || a.host == nil {
		return
	}
	a.placeProps()
	text := ed.Doc.String()
	var list []*Proposal
	var ids []string
	var talks []string
	for _, p := range ps {
		if p.Chapter != a.node() || p.Writing || !p.placed {
			continue
		}
		list, ids = append(list, p), append(ids, p.ID())
		if !slices.Contains(talks, p.session) {
			talks = append(talks, p.session)
		}
	}
	if len(list) == 0 {
		return
	}
	if err := a.host.Store().SnapshotForTalks(a.node(), text, storedMarks(ed.Doc.Ranges()), talks); err != nil {
		a.warn(err)
		return
	}
	modelName := list[0].model
	if !ed.AcceptInlineBlocks(ids, func(d *editor.Doc, start, end int) {
		d.AddRange(editor.Range{Kind: workspace.MarkAI, Start: start, End: end, Tag: modelName, SplitOnEdit: true})
	}) {
		return
	}
	a.warn(a.host.SaveText())
	a.dropProps(list, workspace.FateTaken)
	a.host.Notices().Did(aitext.EditorProposalAccepted())
	ed.Focus()
}

func (a *View) chapterText(ID string) string {
	if a.host == nil {
		return ""
	}
	return a.host.ChapterText(ID)
}

func (p *Proposal) forEditor(text string) (editor.InlineBlock, bool) {
	at, near, ok := p.Proposal.Place(text, p.base, p.near)
	p.near = near
	return editor.InlineBlock{
		ID:        p.ID(),
		Start:     at.A,
		End:       at.B,
		Keep:      at.Keep,
		Separate:  at.Apart,
		Text:      at.Text,
		Streaming: p.Writing,
	}, ok
}

func (a *View) placeProps() {
	ed := a.ed()
	if ed == nil {
		return
	}
	if key := (placedKey{ed, ed.Doc.Version(), a.propVer}); key != a.placed {
		text := ed.Doc.String()
		inv := ed.InvalidatedInlineBlocks()
		var shown []editor.InlineBlock
		var void []*Proposal
		late := false
		for _, p := range a.Props {
			if p.Chapter != a.node() {
				continue
			}
			at, ok := p.forEditor(text)
			if !p.Writing && slices.Contains(inv, p.ID()) {
				ok = false
			}
			p.placed = ok
			switch {
			case ok:
				shown = append(shown, at)
				p.fresh = false
			case !p.Writing:
				void = append(void, p)
				late = late || p.fresh
			}
		}
		ed.SetInlineBlocks(shown, propRoom)
		a.placed = placedKey{ed, ed.Doc.Version(), a.propVer}
		if a.host != nil {
			switch {
			case len(void) == 1 && late:
				a.host.Notices().Hint(aitext.EditorProposalVoid())
			case len(void) > 0:
				a.host.Notices().Hint(aitext.EditorProposalsVoid(len(void)))
			}
		}
		a.dropProps(void, workspace.FateVoid)
	}
	for _, p := range a.Props {
		if p.Chapter == a.node() && p.placed && !p.shown {
			p.shown = true
			ed.RevealInlineBlock(p.ID())
		}
	}
}

func (a *View) pruneProps() {
	if a.host == nil || a.host.Content() == nil || a.host.Content().Tree().Root == nil {
		return
	}
	var gone []*Proposal
	for _, p := range a.Props {
		if _, ok := a.host.Content().Tree().Node(p.Chapter); !ok {
			gone = append(gone, p)
		}
	}
	a.dropProps(gone, workspace.FateVoid)
}

func (a *View) showProp(p *Proposal) {
	if a.ed() == nil || a.node() != p.Chapter {
		a.host.OpenWriting(p.Chapter)
	}
	p.shown = false
}

func (a *View) openTalk(ID string) {
	if a.OpenTalk != nil {
		a.OpenTalk(ID)
	}
}

func (a *View) propActs(c *ui.Context) {
	pal := a.host.Colors()
	t := pal.Theme
	ed := a.ed()
	var take, drop *Proposal
	for _, p := range a.Props {
		if p.Chapter != a.node() {
			continue
		}
		r, ok := ed.InlineBlockGap(p.ID())
		if !ok {
			continue
		}
		ui.Row(c.Key("提议-" + p.ID())).Absolute().Left(r.X + propInset).Top(r.Y).Height(r.H).Gap(6).AlignItems(ui.Center).Children(func() {
			tip := aitext.EditorDropOne()
			if p.Writing {
				tip = aitext.EditorStopDrop()
			}
			if pal.Soft(c, aitext.CommonDiscard()).Tooltip(tip).KeepFocus().Clicked() {
				drop = p
			}
			if p.Writing {
				ui.Text(c, locales.EditorWriting()).FontSize(kit.FsControl).TextColor(t.TextMuted).SingleLine()
			} else if pal.Primary(c, locales.EditorAccept()).Tooltip(aitext.EditorAcceptOne()).KeepFocus().Clicked() {
				take = p
			}
		})
	}
	if drop != nil {
		a.letGo([]*Proposal{drop})
		ed.Focus()
	}
	if take != nil {
		a.TakeProps([]*Proposal{take})
	}
}

func (a *View) aiBar(c *ui.Context) {
	pal := a.host.Colors()
	t := pal.Theme
	ed := a.ed()
	bar := func(fn func()) {
		a.host.Band(c, 10, 0, func() {
			ui.Row(c).FillWidth().Padding(6, 8, 6, 12).Gap(8).AlignItems(ui.Center).Radius(kit.RCard).Border(1, t.Border).Background(pal.Side).Children(fn)
		})
	}
	see := func(session string) {
		if !(a.Frame.Visible && a.Frame.Session == session) && pal.Ghost(c, aitext.EditorSeeTalk(), ui.Color{}).Clicked() {
			a.openTalk(session)
		}
	}
	if a.Rewriting {
		bar(func() {
			kit.Glyph(c, kit.IcPen, kit.IconMd, t.TextMuted)
			in := ui.TextInput(c, &a.Instruction).Label(aitext.EditorRewriteLabel()).Placeholder(aitext.EditorRewriteHint()).Grow(1).Shrink(1).AutoFocus()
			s, e := ed.Selection()
			can := s != e && strings.TrimSpace(a.Instruction) != ""
			if (pal.Primary(c, aitext.EditorRewrite()).Disabled(!can).Clicked() || in.Submitted()) && can {
				a.Rewrite(c)
				ed.Focus()
			}
			if kit.IconButton(c, kit.IcX, aitext.EditorCloseRewrite(), ui.Color{}).Clicked() || in.Shortcut(0, ui.KeyEscape) {
				a.Rewriting = false
				ed.Focus()
			}
		})
		return
	}
	var here []*Proposal
	for _, p := range a.Props {
		if p.Chapter == a.node() {
			here = append(here, p)
		}
	}
	if len(here) == 0 {
		if !a.Frame.Active || a.Frame.Chapter == "" || a.Frame.Chapter != a.node() {
			return
		}
		say := locales.ToastThinking()
		if a.Frame.Looking {
			say = aitext.EditorLooking()
		}
		bar(func() {
			ui.Spinner(c)
			ui.Text(c, say).FontSize(kit.FsControl).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			see(a.Frame.Session)
			if pal.Soft(c, locales.ToastCancel()).Clicked() && a.Frame.Stop != nil {
				a.Frame.Stop()
				ed.Focus()
			}
		})
		return
	}
	writing := slices.ContainsFunc(here, func(p *Proposal) bool { return p.Writing })
	struck := slices.ContainsFunc(here, func(p *Proposal) bool { return p.At == workspace.ProposeReplace || p.At == workspace.ProposeAll })
	bar(func() {
		what, color := aitext.EditorSuggestionsHere(len(here)), t.Success
		if writing {
			what, color = aitext.EditorWritingSuggestions(), t.TextMuted
		}
		kit.Glyph(c, kit.IcSparkle, kit.IconMd, color)
		say := ui.Text(c, what).FontSize(kit.FsControl).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
		if !writing {
			how := aitext.EditorHowAppend()
			if struck {
				how = aitext.EditorHowReplace()
			}
			say.Tooltip(how)
		}
		see(here[len(here)-1].session)
		if pal.Soft(c, aitext.EditorDropAll()).Clicked() {
			a.letGo(here)
			ed.Focus()
		}
		if pal.Primary(c, aitext.EditorAcceptAll()).Disabled(writing).Clicked() {
			a.TakeProps(here)
		}
	})
}

// Leave asks, as the work is about to be left with undecided proposals, whether to discard them.
func (a *View) Leave(then func()) bool {
	if a.host == nil || a.host.Store() == nil || len(a.Props) == 0 {
		return false
	}
	a.Leaving = then
	return true
}

func (a *View) leaveView(c *ui.Context) {
	open := a.Leaving != nil
	if !open {
		return
	}
	pal := a.host.Colors()
	var then func()
	pal.Modal(c, &open, func() {
		ui.Column(c).Width(kit.DialogAsk).Padding(kit.DialogPad).Gap(16).Children(func() {
			pal.DialogHead(c, aitext.DialogLeaveTitle(len(a.Props)), aitext.DialogLeaveAbout())
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if pal.Secondary(c, locales.ToastCancel()).Clicked() {
					open = false
				}
				if pal.Primary(c, aitext.DialogLeaveDiscard()).Clicked() {
					then, open = a.Leaving, false
				}
			})
		})
	})
	if !open {
		a.Leaving = nil
	}
	if then != nil {
		a.dropProps(a.Props, workspace.FateClosed)
		then()
	}
}

// OpenRewrite asks how to rewrite the words selected.
func (a *View) OpenRewrite() {
	ed := a.ed()
	if ed == nil {
		return
	}
	if s, e := ed.Selection(); s == e {
		return
	}
	a.host.CloseSelectionTools()
	a.Rewriting, a.Instruction = true, ""
}

// Rewrite opens a talk to rewrite the words selected as the author asked.
func (a *View) Rewrite(c *ui.Context) {
	ed := a.ed()
	if ed == nil {
		return
	}
	s, e := ed.Selection()
	wish, quote := strings.TrimSpace(a.Instruction), strings.TrimSpace(ed.Doc.Slice(s, e))
	if wish == "" || quote == "" {
		return
	}
	q := workspace.Quote{Chapter: a.node(), Title: a.title(), Text: quote}
	if a.beginTalk(c, workspace.Event{Origin: workspace.AIRewrite, Text: wish, Quotes: []workspace.Quote{q}}) {
		a.Rewriting, a.Instruction = false, ""
		ed.MoveTo(e, false)
	}
}
