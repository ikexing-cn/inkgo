// Package draft owns outline drafting commands and their dialog.
package draft

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/tokens"
	"writer/prefs"
	"writer/workspace"
)

// ContextInfo summarizes fixed chapter context prepared by talk.
type ContextInfo struct {
	Tokens         int
	Previous       bool
	VolumeChapters bool
	Cards          int
}

// View keeps the drafting dialog on the frame thread.
type View struct {
	// Preview overrides context preview in UI fixtures; nil uses DraftContext.
	Preview      func() string
	DraftContext func() (ContextInfo, error)
	StartTalk    func(ui.Services, workspace.Event) bool

	host    modules.Host
	backend backend.Backend

	// Open reports whether the drafting dialog is open.
	Open bool
	// Words and Mode are the author's draft request; Note is its frozen context preview.
	Words, Mode, Note string
	// Cards is the chapter card count when the dialog opened.
	Cards int
}

const (
	draftAppend  = "append"
	draftReplace = "replace"
)

// Init wires host and backend dependencies.
func (v *View) Init(host modules.Host, b backend.Backend) {
	v.host, v.backend = host, b
}

// SetBackend swaps the AI backend used by draft actions and tests.
func (v *View) SetBackend(b backend.Backend) { v.backend = b }

// Stop closes the drafting dialog and resets transient draft inputs.
func (v *View) Stop() {
	v.Open = false
	v.Words, v.Mode, v.Note, v.Cards = "", "", "", 0
}

// Command returns the draft-from-outline command when active.
func (v *View) Command() modules.Command {
	return modules.Command{
		ID:   "draft",
		Name: aitext.CmdDraft,
		Hint: func() string {
			if v.ed() != nil && v.chapterOutline(v.node()) == "" {
				return aitext.CmdDraftNeedsOutline()
			}
			return ""
		},
		Can: func() bool {
			if v.host == nil || !v.outlinesEnabled() {
				return false
			}
			_, ed, ok := v.host.Chapter()
			return ok && ed != nil && !ed.ReadOnly() && v.chapterOutline(v.node()) != ""
		},
		Run:  v.OpenDraft,
		Menu: modules.MenuPosition{Menu: modules.MenuEdit, Order: 60},
	}
}

// Overlay returns the drafting modal overlay descriptor.
func (v *View) Overlay() modules.Overlay {
	return modules.Overlay{
		Open: func() bool { return v.Open },
		Draw: func(c *ui.Context) {
			if v.Open {
				v.draftView(c)
			}
		},
	}
}

func (v *View) outlinesEnabled() bool {
	if v.host == nil {
		return false
	}
	st := v.host.Story()
	return st != nil && st.OutlinesEnabled()
}

func (v *View) node() string {
	if v.host == nil {
		return ""
	}
	id, _, _ := v.host.Chapter()
	return id
}

func (v *View) ed() *editor.Editor {
	if v.host == nil {
		return nil
	}
	_, ed, _ := v.host.Chapter()
	return ed
}

func (v *View) outlineValue(id string) (string, bool) {
	if v.host == nil {
		return "", false
	}
	b := v.host.Content()
	if b == nil {
		return "", false
	}
	return b.Outlines()[id], true
}

func (v *View) chapterOutline(id string) string { s, _ := v.outlineValue(id); return s }
func (v *View) countUnit() string               { return v.host.Store().Work().Language.Unit() }

// DraftNote describes the fixed chapter context on the frame thread.
func (v *View) DraftNote() string {
	if v.Preview != nil {
		return v.Preview()
	}
	if v.DraftContext == nil {
		return ""
	}
	p, err := v.DraftContext()
	if err != nil {
		return ""
	}
	what := aitext.DraftItemBooks()
	if p.VolumeChapters {
		what = aitext.DraftItemVolume()
	}
	if p.Previous {
		what = aitext.DraftItemPrev() + locales.DraftListSep() + what
	}
	if p.Cards > 0 {
		what = aitext.DraftItemCards(p.Cards) + locales.DraftListSep() + what
	}
	return aitext.DraftSends(what, tokens.Round(p.Tokens))
}

func (v *View) beginTalk(c *ui.Context, e workspace.Event) bool {
	if v.StartTalk == nil {
		return false
	}
	return v.StartTalk(c.Services(), e)
}

// OpenDraft opens the chapter drafting dialog on the frame thread.
func (v *View) OpenDraft() {
	if _, present := v.outlineValue(v.node()); !present {
		return
	}
	v.host.Flush()
	v.Open, v.Words, v.Mode = true, "", draftAppend
	v.Cards = 0
	if b := v.host.Content(); b != nil && b.ReloadPlan() == nil {
		node := v.node()
		for _, card := range b.Plan().Cards {
			if card.Chapter == node {
				v.Cards++
			}
		}
	}
	v.Note = v.DraftNote()
}

// Draft opens a talk to draft the chapter shown from its outline.
func (v *View) Draft(c *ui.Context) {
	words, ok := prefs.CountOrNone(v.Words)
	if !ok {
		return
	}
	text := "按章纲起草本章"
	if words > 0 {
		if v.host.Store().Work().Language == "en" {
			text += fmt.Sprintf(", about %d words", words)
		} else {
			text += fmt.Sprintf("，约 %d 字", words)
		}
	}
	if ed := v.ed(); ed != nil && strings.TrimSpace(ed.Doc.String()) != "" {
		if v.Mode == draftReplace {
			text += "，覆盖已有内容"
		} else {
			text += "，接在已有内容之后"
		}
	}
	if v.beginTalk(c, workspace.Event{Origin: workspace.AIDraft, Text: text}) {
		v.Open = false
		v.host.CloseSelectionTools()
	}
}

func (v *View) draftView(c *ui.Context) {
	pal := v.host.Colors()
	t := pal.Theme
	pal.Modal(c, &v.Open, func() {
		ui.Column(c).Width(kit.DialogSmall).Padding(kit.DialogPad).Gap(16).Children(func() {
			head := aitext.DraftAboutOutline()
			if v.Cards > 0 {
				head = aitext.DraftAboutCards()
			}
			pal.DialogHead(c, aitext.CmdDraft(), aitext.DraftAbout(head, aitext.DraftAboutFlow()))
			ui.Box(c).FillWidth().Padding(10, 12).Radius(kit.RControl).Background(pal.Side).Children(func() {
				ui.Text(c, strings.TrimSpace(v.chapterOutline(v.node()))).FontSize(kit.FsControl).TextColor(t.TextMuted).LineHeight(kit.LhLoose).FillWidth()
			})
			_, fits := prefs.CountOrNone(v.Words)
			kit.Labeled(c, aitext.DraftGoal(v.countUnit()), func() {
				ui.TextInput(c, &v.Words).Label(aitext.DraftGoalLabel(v.countUnit())).Placeholder(aitext.DraftGoalHint()).FillWidth()
				if !fits {
					ui.Text(c, aitext.DraftGoalInvalid(v.countUnit())).FontSize(kit.FsNote).TextColor(t.Danger)
				}
			})
			if ed := v.ed(); ed != nil && strings.TrimSpace(ed.Doc.String()) != "" {
				kit.Labeled(c, aitext.DraftExisting(), func() {
					modes := []string{draftAppend, draftReplace}
					kit.Dots(c, &v.Mode, aitext.DraftExistingHow(), modes, []string{aitext.DraftAppend(), aitext.DraftOverwrite()})
				})
			}
			if v.Note != "" {
				ui.Text(c, v.Note).FontSize(kit.FsNote).TextColor(t.TextMuted).FillWidth()
			}
			if discussion, _ := v.host.ModelSelections(); discussion.Model != "" && v.backend != nil {
				ui.Text(c, aitext.DraftUsing(discussion.Model, v.backend.EffortLabel(discussion.Effort))).FontSize(kit.FsNote).TextColor(t.TextMuted).FillWidth()
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if pal.Secondary(c, locales.CommonCancel()).Clicked() {
					v.Open = false
				}
				if pal.Primary(c, aitext.DraftStart()).Disabled(!fits).Clicked() {
					v.Draft(c)
				}
			})
		})
	})
}
