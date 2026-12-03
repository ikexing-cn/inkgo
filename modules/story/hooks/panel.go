// Package hooks owns foreshadowing and its writing interface.
package hooks

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/story/internal/storyutil"
	"writer/modules/story/storytext"
	"writer/workspace"
)

// The least and the most the author may set that number to, and the step.
const lateMin, lateMax, lateStep = 10, 120, 5

var foreLabels = map[workspace.ForeshadowStatus]func() string{
	workspace.ForeOpen:    storytext.HooksUnpaid,
	workspace.ForeDone:    storytext.HooksDone,
	workspace.ForeDropped: locales.HooksDropped,
	workspace.ForeLost:    storytext.HooksLost,
}

// Panel owns one book's foreshadowing routes and drafts.
type Panel struct {
	host    modules.Host
	late    func() int
	setLate func(int)
	State   State
	fores   storyutil.Cached[foreshadowKey, []workspace.Foreshadow]
}

// Init binds the panel to the host and book-scoped late threshold accessors.
func (a *Panel) Init(h modules.Host, late func() int, setLate func(int)) {
	a.host = h
	a.late = late
	a.setLate = setLate
}

// Start resets foreshadowing UI state and cache for a new book session.
func (a *Panel) Start() {
	a.State = State{}
	a.fores.Reset()
}

// Stop clears foreshadowing UI state when leaving a book or stopping the module.
func (a *Panel) Stop() {
	a.State = State{}
	a.fores.Reset()
}

func (a *Panel) lateAfter() int {
	if a.late == nil {
		return 30
	}
	return workspace.LateThreshold(a.late())
}

func (a *Panel) book() *book.Book  { return a.host.Content() }
func (a *Panel) pal() *kit.Palette { return a.host.Colors() }
func (a *Panel) node() string      { id, _, _ := a.host.Chapter(); return id }
func (a *Panel) lost() bool        { _, lost, _ := a.host.Selected(); return lost }

type currentChapter struct{ ed *editor.Editor }

func (a *Panel) current() currentChapter {
	_, ed, _ := a.host.Chapter()
	return currentChapter{ed}
}
func (a *Panel) warn(err error) { a.host.Notices().Warn(err) }

// Hooks returns all live foreshadowings in the open book.
func (a *Panel) Hooks() []workspace.Foreshadow {
	return a.foreshadows()
}

// Waiting returns the count of orphaned or overdue foreshadowing.
func (a *Panel) Waiting() int {
	n := 0
	late := a.lateAfter()
	for _, f := range a.foreshadows() {
		if f.Status() == workspace.ForeLost || f.Late(late) {
			n++
		}
	}
	return n
}

// WritingKey returns the Escape and selection-suppression handlers for the writing page.
func (a *Panel) WritingKey() modules.WritingKey {
	return modules.WritingKey{
		HideSelection: func() bool { return a.State.Noting || a.State.Paying },
		Escape: func() bool {
			f := &a.State
			open := f.Noting || f.Paying
			f.Noting, f.Paying = false, false
			return open
		},
		Close: func() { a.State.Noting, a.State.Paying = false, false },
	}
}

// SelectionMenu returns the prose context-menu actions for foreshadowing.
func (a *Panel) SelectionMenu() []modules.SelectionAction {
	ed := a.current().ed
	disabled := ed == nil
	if ed != nil {
		s, e := ed.Selection()
		disabled = s == e || ed.ReadOnly()
	}
	out := []modules.SelectionAction{
		{Label: locales.EditorMarkForeshadow(), Disabled: disabled, Run: a.openBury},
		{Label: storytext.EditorMarkPay(), Disabled: disabled, Run: func() { a.openPay("") }},
	}
	if ed != nil {
		if id := a.foreAt(); id != "" {
			out = append(out, modules.SelectionAction{Label: storytext.EditorSeeMark(), Run: func() { a.showFore(id) }})
		}
	}
	return out
}

// MarginSource returns the live prose decoration and margin note source for foreshadowing.
func (a *Panel) MarginSource() modules.MarginSource {
	return modules.MarginSource{
		Key:   func() any { return a.foreshadowKey() },
		Notes: a.marginNotes,
	}
}

func (a *Panel) marginNotes(chapter, text string) []modules.MarginItem {
	var out []modules.MarginItem
	for _, f := range a.foreshadows() {
		if f.Status() != workspace.ForeOpen && f.Status() != workspace.ForeDone {
			continue
		}
		id := f.ID
		open := func() { a.showFore(id) }
		if f.Node == chapter && f.End > f.Start {
			kind := storytext.NotesKindHook()
			if f.Status() == workspace.ForeDone {
				kind = storytext.NotesKindHookPaid()
			}
			out = append(out, modules.MarginItem{
				ID:      "fore-" + f.ID,
				Kind:    kind,
				Title:   foreName(f),
				Start:   f.Start,
				End:     f.End,
				Look:    workspace.MarkForeshadow,
				Dropped: f.Status() == workspace.ForeDropped,
				Open:    open,
			})
		}
		for _, p := range f.Payoffs {
			if p.Node == chapter && p.End > p.Start {
				out = append(out, modules.MarginItem{
					ID:    "pay-" + p.ID,
					Kind:  storytext.NotesKindPayoff(),
					Title: foreName(f),
					Text:  storytext.NotesPlanted(f.Title),
					Start: p.Start,
					End:   p.End,
					Look:  workspace.MarkPayoff,
					Open:  open,
				})
			}
		}
	}
	return out
}

// PendingKey returns a cheap invalidation key for the pending popover.
func (a *Panel) PendingKey() string {
	return fmt.Sprint(a.foreshadowKey(), a.lateAfter())
}

// Pending returns the pending-list group for orphaned and overdue foreshadowing.
func (a *Panel) Pending() (modules.PendingGroup, bool) {
	group := modules.PendingGroup{ID: "marks", Name: storytext.StatusGroupMarks(), Color: a.pal().Faint}
	late := a.lateAfter()
	for _, f := range a.foreshadows() {
		it := modules.PendingItem{Here: f.Here, Sub: f.Title}
		switch {
		case f.Status() == workspace.ForeLost:
			it.Key = "伏笔/失去锚点/" + f.Node + "/" + f.Quote
			it.Text = storytext.StatusQuoteGone(kit.Clip(foreName(f), 16))
		case f.Late(late):
			it.Key = "伏笔/没回收/" + f.Node + "/" + f.Quote
			it.Text = storytext.StatusUnpaid(kit.Clip(foreName(f), 16), f.Gap)
			it.Sub = storytext.StatusPlantedIn(it.Sub)
		default:
			continue
		}
		if f.Here {
			it.Sub += locales.StatusHereTag()
		}
		node, id := f.Node, f.ID
		it.Open = func(ui.Services) {
			a.showMark(node, id)
			if a.host.PaneVisible("margin") || a.host.PaneVisible("fore") || a.host.PaneVisible("setting") || a.host.PaneVisible("talk") {
				a.showFore(id)
			}
		}
		group.Items = append(group.Items, it)
	}
	return group, len(group.Items) > 0
}

// OpenBury starts a foreshadowing draft for the current selection.
func (a *Panel) OpenBury() { a.openBury() }

// OpenPay starts a payoff draft, optionally selecting a foreshadowing.
func (a *Panel) OpenPay(id string) { a.openPay(id) }

// Pay records the payoff draft.
func (a *Panel) Pay(id string) { a.pay(id) }

// Renote changes a foreshadowing's note.
func (a *Panel) Renote(f workspace.Foreshadow, note string) { a.renoteFore(f, note) }

// Drop changes whether a foreshadowing has been given up.
func (a *Panel) Drop(f workspace.Foreshadow, dropped bool) { a.dropFore(f, dropped) }

// Rehang anchors an orphaned foreshadowing to the current selection.
func (a *Panel) Rehang(f workspace.Foreshadow) { a.rehang(f) }

// Show selects a foreshadowing in its pane.
func (a *Panel) Show(id string) { a.showFore(id) }

// SetLateAfter saves the book-scoped reminder threshold.
func (a *Panel) SetLateAfter(n int) {
	if a.setLate != nil {
		a.setLate(n)
	}
}

// CacheBuilds reports reference-cache rebuilds for diagnostics.
func (a *Panel) CacheBuilds() int { return a.fores.Builds }

// Bury records the current foreshadowing draft.
func (a *Panel) Bury() { a.bury() }

func foreName(f workspace.Foreshadow) string {
	if strings.TrimSpace(f.Note) != "" {
		return f.Note
	}
	return kit.Clip(f.Quote, 24)
}

func foreMeta(f workspace.Foreshadow, here int) string {
	paid := len(f.Payoffs) > 0
	switch {
	case f.Here && paid:
		return storytext.EditorMetaHerePaid()
	case f.Here:
		return storytext.EditorMetaHere()
	case paid:
		return storytext.EditorMetaPaid(f.Title)
	}
	return storytext.EditorMetaBefore(f.Title, max(here-f.Chapter, 0))
}

// State is what the foreshadowings' column and popovers show.
type State struct {
	Status workspace.ForeshadowStatus
	Query  string
	Shown  string

	Noting   bool
	From, To int
	Note     string

	Paying   bool
	PayQuery string
	Pick     string

	Renoting bool
	Renote   string
}

type foreshadowKey struct {
	book    *book.Book
	version int
	ed      *editor.Editor
	doc     int
	node    string
}

func (a *Panel) foreshadowKey() foreshadowKey {
	b := a.book()
	ver := 0
	if b != nil {
		ver = b.Version()
	}
	doc := 0
	ed := a.current().ed
	if ed != nil {
		doc = ed.Doc.Version()
	}
	return foreshadowKey{b, ver, ed, doc, a.node()}
}

func (a *Panel) foreshadows() []workspace.Foreshadow {
	if a.book() == nil {
		return nil
	}
	key := a.foreshadowKey()
	return a.fores.Get(key, func() []workspace.Foreshadow {
		current := ""
		var live []workspace.ChapterMark
		if a.current().ed != nil {
			current, live = a.node(), liveMarks(a.current().ed.Doc)
		}
		return a.book().Tree().Foreshadows(a.book().Marks(), current, live)
	})
}

func markID() string {
	var b [5]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (a *Panel) openBury() {
	w := &a.State
	if a.current().ed == nil {
		return
	}
	s, e := a.current().ed.Selection()
	if s == e || a.current().ed.ReadOnly() {
		return
	}
	a.host.CloseSelectionTools()
	w.Noting, w.Paying, w.From, w.To, w.Note = true, false, s, e, ""
}

func (a *Panel) bury() {
	f := &a.State
	if !f.Noting || a.current().ed == nil {
		return
	}
	id := markID()
	a.current().ed.AddRange(editor.Range{
		Kind: workspace.MarkForeshadow, Start: f.From, End: f.To, Tag: strings.TrimSpace(f.Note),
		Meta: map[string]string{"key": id, "at": time.Now().Format(time.RFC3339)},
	})
	f.Noting = false
	a.warn(a.host.SaveText())
	a.current().ed.Focus()
}

func (a *Panel) openPay(id string) {
	w := &a.State
	if a.current().ed == nil || a.current().ed.ReadOnly() {
		return
	}
	s, e := a.current().ed.Selection()
	if s == e {
		a.host.Notices().Hint(storytext.EditorSelectFirst())
		return
	}
	a.host.CloseSelectionTools()
	w.Paying, w.Noting, w.From, w.To, w.PayQuery, w.Pick = true, false, s, e, "", id
}

func (a *Panel) pay(id string) {
	f := &a.State
	if !f.Paying || a.current().ed == nil || id == "" {
		return
	}
	a.current().ed.AddRange(editor.Range{
		Kind: workspace.MarkPayoff, Start: f.From, End: f.To,
		Meta: map[string]string{"key": markID(), "ref": id, "at": time.Now().Format(time.RFC3339)},
	})
	f.Paying = false
	a.warn(a.host.SaveText())
	a.showFore(id)
	a.current().ed.Focus()
}

func (a *Panel) editMark(node, id string, fn func(m *workspace.ChapterMark) (keep bool)) {
	if node == a.node() && a.current().ed != nil {
		for _, m := range a.current().ed.Doc.Ranges() {
			if m.Meta["key"] != id {
				continue
			}
			cm := storedMarks([]editor.Range{m})[0]
			if fn(&cm) {
				a.current().ed.Doc.EditRange(m.ID, func(x *editor.Range) {
					x.Tag = cm.Note
					if x.Meta == nil && cm.Dropped {
						x.Meta = map[string]string{}
					}
					if cm.Dropped {
						x.Meta["dropped"] = "1"
					} else if x.Meta != nil {
						delete(x.Meta, "dropped")
					}
				})
			} else {
				a.current().ed.Doc.RemoveRange(m.ID)
			}
		}
		a.warn(a.host.SaveText())
		return
	}
	ch, err := a.host.Store().ReadChapter(node)
	if err != nil {
		a.warn(err)
		return
	}
	marks := ch.Marks[:0]
	for _, m := range ch.Marks {
		if m.ID != id || fn(&m) {
			marks = append(marks, m)
		}
	}
	_, err = a.book().SaveChapterOver(node, ch.Text, marks, ch.Stamp)
	a.warn(err)
}

func (a *Panel) renoteFore(f workspace.Foreshadow, note string) {
	a.editMark(f.Node, f.ID, func(m *workspace.ChapterMark) bool {
		m.Note = strings.TrimSpace(note)
		return true
	})
}

func (a *Panel) dropFore(f workspace.Foreshadow, dropped bool) {
	a.editMark(f.Node, f.ID, func(m *workspace.ChapterMark) bool {
		m.Dropped = dropped
		return true
	})
}

func (a *Panel) unpay(f workspace.Foreshadow) {
	for _, p := range f.Payoffs {
		a.editMark(p.Node, p.ID, func(*workspace.ChapterMark) bool { return false })
	}
}

func (a *Panel) rehang(f workspace.Foreshadow) {
	if a.current().ed == nil || a.current().ed.ReadOnly() {
		return
	}
	s, e := a.current().ed.Selection()
	if s == e {
		a.host.Notices().Hint(storytext.HooksSelectFirst())
		return
	}
	if f.Node == a.node() {
		for _, m := range a.current().ed.Doc.Ranges() {
			if m.Meta["key"] == f.ID {
				a.current().ed.Doc.EditRange(m.ID, func(x *editor.Range) { x.Start, x.End, x.Orphaned = s, e, false })
			}
		}
	} else {
		a.editMark(f.Node, f.ID, func(*workspace.ChapterMark) bool { return false })
		a.current().ed.AddRange(editor.Range{
			Kind: workspace.MarkForeshadow, Start: s, End: e, Tag: f.Note,
			Meta: map[string]string{"key": f.ID, "at": f.At},
		})
	}
	a.warn(a.host.SaveText())
}

func (a *Panel) showFore(id string) {
	a.State.Shown, a.State.Renoting = id, false
	a.host.ShowPane("fore")
}

func (a *Panel) showMark(node, id string) {
	if a.node() != node {
		a.host.OpenWriting(node)
	}
	if a.node() != node || a.current().ed == nil {
		return
	}
	for _, m := range a.current().ed.Doc.Ranges() {
		if m.Meta["key"] == id {
			a.current().ed.Select(m.Start, m.End)
			a.current().ed.Focus()
		}
	}
}

func (a *Panel) foreAt() string {
	at := a.current().ed.Caret()
	id, size := "", -1
	for _, m := range a.current().ed.Doc.Ranges() {
		if m.Kind != workspace.MarkForeshadow && m.Kind != workspace.MarkPayoff || m.Start > at || at > m.End || m.End == m.Start {
			continue
		}
		if size < 0 || m.End-m.Start < size {
			size = m.End - m.Start
			if id = m.Meta["key"]; m.Kind == workspace.MarkPayoff {
				id = m.Meta["ref"]
			}
		}
	}
	return id
}

// ForePopover floats under the passage being marked as a foreshadowing or payoff.
func (a *Panel) ForePopover(c *ui.Context) {
	f := &a.State
	if !f.Noting && !f.Paying {
		return
	}
	if a.current().ed == nil || a.current().ed.ReadOnly() || a.lost() || a.host.ChapterExternal() {
		f.Noting, f.Paying = false, false
		return
	}
	r, ok := a.current().ed.RangeBox(f.From, f.To)
	if !ok {
		return
	}
	t := a.pal().Theme
	width, tall := float32(360), float32(132)
	if f.Paying {
		width, tall = 380, 340
	}
	top := r.Y + r.H + 6
	if top+tall > a.current().ed.Height() && r.Y-tall-6 >= 4 {
		top = r.Y - tall - 6
	}
	left := max(8, min(r.X, a.current().ed.Width()-width-8))
	box := ui.Column(c).Absolute().Left(left).Top(top).Width(width).Background(a.pal().Canvas).Border(1, t.Border)
	kit.PopIn(box, 0, 0)
	a.pal().Pop.On(box)
	if f.Noting {
		box.Padding(12).Gap(10).Radius(kit.RCard).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				kit.Glyph(c, kit.IcFlag, kit.IconXs, t.TextMuted)
				ui.Text(c, storytext.EditorBuryTitle()).FontSize(kit.FsNote).TextColor(t.TextMuted)
			})
			in := ui.TextInput(c, &f.Note).Label(storytext.EditorBuryLabel()).Placeholder(storytext.EditorBuryHint()).FillWidth().AutoFocus()
			cancel := in.Shortcut(0, ui.KeyEscape)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if a.pal().Secondary(c, locales.CommonCancel()).Label("取消记伏笔").Clicked() {
					cancel = true
				}
				if a.pal().Primary(c, storytext.CommonConfirm()).Clicked() || in.Submitted() {
					a.bury()
				}
			})
			if cancel {
				f.Noting = false
				a.current().ed.Focus()
			}
		})
		return
	}
	list, here := a.book().Tree().ForeshadowCandidates(a.foreshadows(), a.node(), f.PayQuery)
	if !slices.ContainsFunc(list, func(x workspace.Foreshadow) bool { return x.ID == f.Pick }) {
		f.Pick = ""
		if len(list) > 0 {
			f.Pick = list[0].ID
		}
	}
	box.Padding(10).Gap(6).Radius(kit.RControl).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(2, 4).Children(func() {
			kit.Glyph(c, kit.IcLink, kit.IconXs, t.TextMuted)
			ui.Text(c, storytext.EditorPayTitle()).FontSize(kit.FsNote).TextColor(t.TextMuted)
		})
		in := ui.TextInput(c, &f.PayQuery).Label(storytext.EditorPayLabel()).Placeholder(storytext.EditorPayHint()).FillWidth().AutoFocus()
		cancel := in.Shortcut(0, ui.KeyEscape)
		at := slices.IndexFunc(list, func(x workspace.Foreshadow) bool { return x.ID == f.Pick })
		if in.Shortcut(0, ui.KeyDown) && at+1 < len(list) {
			f.Pick = list[at+1].ID
		}
		if in.Shortcut(0, ui.KeyUp) && at > 0 {
			f.Pick = list[at-1].ID
		}
		if len(list) == 0 {
			words := storytext.EditorNoMatch()
			if strings.TrimSpace(f.PayQuery) == "" {
				words = storytext.EditorNoMarks()
			}
			ui.Text(c, words).FontSize(kit.FsNote).TextColor(a.pal().Faint).Padding(8).LineHeight(kit.LhBody)
		}
		ui.Scroll(c.Key("pay-list")).FillWidth().MaxHeight(200).Children(func() {
			for _, x := range list {
				row := ui.ButtonBase(c).Column().FillWidth().AlignItems(ui.Stretch).Padding(8).Gap(2).Radius(kit.RControl).Label("回收-" + foreName(x))
				if x.ID == f.Pick {
					row.Background(a.pal().Bubble)
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				kit.PressRow(c, row)
				row.Children(func() {
					ui.Text(c, foreName(x)).FontSize(kit.FsBody).FontWeight(500).SingleLine().Ellipsis("…").FillWidth()
					ui.Text(c, foreMeta(x, here)).FontSize(kit.FsSmall).TextColor(t.TextMuted).SingleLine().Ellipsis("…").FillWidth()
				})
				if row.Clicked() {
					f.Pick = x.ID
				}
			}
		})
		a.pal().Hairline(c)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(2, 4, 0, 4).Children(func() {
			ui.Spacer(c)
			if a.pal().Secondary(c, locales.CommonCancel()).Label("取消回收选择").Clicked() {
				cancel = true
			}
			if a.pal().Primary(c, storytext.HooksMarkPaid()).Label("确定回收").Disabled(f.Pick == "").Clicked() || in.Submitted() && f.Pick != "" {
				a.pay(f.Pick)
			}
		})
		if cancel {
			f.Paying = false
			a.current().ed.Focus()
		}
	})
}

// Draw renders the foreshadowing right-pane tab on the frame thread.
func (a *Panel) Draw(c *ui.Context) {
	w := &a.State
	all := a.foreshadows()
	find := func(id string) (workspace.Foreshadow, bool) {
		i := slices.IndexFunc(all, func(f workspace.Foreshadow) bool { return f.ID == id })
		if i < 0 || id == "" {
			return workspace.Foreshadow{}, false
		}
		return all[i], true
	}
	if f, ok := find(w.Pick); ok && w.Paying {
		a.forePicked(c, f)
		return
	}
	if f, ok := find(w.Shown); ok {
		a.foreDetail(c, f)
		return
	}
	w.Shown = ""
	a.foreList(c, all)
}

func (a *Panel) foreList(c *ui.Context, all []workspace.Foreshadow) {
	s := &a.State
	counts := map[workspace.ForeshadowStatus]int{}
	for _, f := range all {
		counts[f.Status()]++
	}
	row := func(f workspace.Foreshadow) {
		side := f.Title
		if f.Here {
			side = locales.ExportRangeChapter()
		}
		if a.pal().PaneRow(c.Key(f.ID), "伏笔-"+foreName(f), foreName(f), "", side, "", false).Clicked() {
			a.showFore(f.ID)
		}
	}
	if s.Status != workspace.ForeOpen {
		if back, _ := a.pal().PaneBack(c, storytext.HooksAll(), ""); back {
			s.Status = workspace.ForeOpen
		}
		a.pal().PaneRows(c, fmt.Sprintf("fore-%d", s.Status), func() {
			a.pal().PaneGroup(c, foreLabels[s.Status]())
			for _, f := range all {
				if f.Status() == s.Status {
					row(f)
				}
			}
			if counts[s.Status] == 0 {
				a.pal().PaneEmpty(c, storytext.HooksNoneHere(), "")
			}
		})
		return
	}
	a.host.PaneFind(c, &s.Query, storytext.HooksSearch(), "", func(m *kit.Menu) {
		for _, st := range []workspace.ForeshadowStatus{workspace.ForeDone, workspace.ForeDropped} {
			m.Item(foreLabels[st]()).Hint(kit.Count(counts[st])).Do(func() { s.Status = st })
		}
	})
	q := strings.TrimSpace(s.Query)
	a.pal().PaneRows(c, "fore", func() {
		if len(all) == 0 {
			a.pal().PaneEmpty(c, storytext.HooksEmpty(), storytext.HooksEmptyHow())
			return
		}
		if q != "" {
			var found []workspace.Foreshadow
			for _, f := range all {
				if strings.Contains(f.Note, q) || strings.Contains(f.Quote, q) {
					found = append(found, f)
				}
			}
			if len(found) == 0 {
				a.pal().PaneEmpty(c, locales.CommonNotFound(), "")
				return
			}
			a.pal().PaneGroup(c, locales.CommonFound(len(found)))
			for _, f := range found {
				row(f)
			}
			return
		}
		var over, fresh []workspace.Foreshadow
		lost := ""
		late := a.lateAfter()
		for _, f := range all {
			switch st := f.Status(); {
			case st == workspace.ForeLost:
				lost = f.ID
			case f.Late(late):
				over = append(over, f)
			case st == workspace.ForeOpen:
				fresh = append(fresh, f)
			}
		}
		slices.Reverse(fresh)
		if n := counts[workspace.ForeLost]; n > 0 && a.pal().PaneTodo(c, foreLabels[workspace.ForeLost](), n).Clicked() {
			if n == 1 {
				a.showFore(lost)
			} else {
				s.Status = workspace.ForeLost
			}
		}
		if len(over) > 0 {
			a.pal().PaneGroup(c, storytext.HooksLong())
			for _, f := range over {
				row(f)
			}
		}
		if len(fresh) > 0 {
			a.pal().PaneGroup(c, foreLabels[workspace.ForeOpen]())
			for _, f := range fresh {
				row(f)
			}
		}
		if len(over)+len(fresh)+counts[workspace.ForeLost] == 0 {
			a.pal().PaneEmpty(c, storytext.HooksNoneOpen(), "")
		}
	})
}

func (a *Panel) foreDetail(c *ui.Context, f workspace.Foreshadow) {
	s := &a.State
	st := f.Status()
	act := map[workspace.ForeshadowStatus]string{
		workspace.ForeOpen:    storytext.HooksDrop(),
		workspace.ForeDone:    storytext.HooksCancelPayoff(),
		workspace.ForeLost:    storytext.HooksDelete(),
		workspace.ForeDropped: storytext.HooksRestore(),
	}[st]
	back, acted := a.pal().PaneBack(c, storytext.HooksAll(), act)
	if back {
		s.Shown, s.Renoting = "", false
	}
	if acted {
		switch st {
		case workspace.ForeOpen:
			a.dropFore(f, true)
		case workspace.ForeDone:
			a.unpay(f)
		case workspace.ForeDropped:
			a.dropFore(f, false)
		case workspace.ForeLost:
			a.editMark(f.Node, f.ID, func(*workspace.ChapterMark) bool { return false })
			s.Shown = ""
		}
	}
	a.pal().PanePage(c, "fore-"+f.ID, func() {
		switch {
		case s.Renoting:
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				in := ui.TextInput(c, &s.Renote).Label(storytext.HooksEditNote()).Placeholder(storytext.HooksNote()).Grow(1).Shrink(1).AutoFocus()
				if a.pal().PaneButton(c, locales.CmdSave(), true).Label("保存备注").Clicked() || in.Submitted() {
					a.renoteFore(f, s.Renote)
					s.Renoting = false
				}
				if in.Shortcut(0, ui.KeyEscape) {
					s.Renoting = false
				}
			})
		case st == workspace.ForeLost:
			a.pal().PaneTitle(c, foreName(f), "", "")
		default:
			if a.pal().PaneTitle(c, foreName(f), "", storytext.HooksEditNoteBtn()) {
				s.Renoting, s.Renote = true, f.Note
			}
		}
		where, link := storytext.HooksPlanted(f.Title), locales.CheckSeeText()
		switch {
		case st == workspace.ForeLost:
			where = storytext.HooksLostIn(f.Title)
			if f.Here {
				link = ""
			}
		case st == workspace.ForeOpen && f.Gap > 0:
			where = storytext.HooksPlantedGap(f.Title, f.Gap)
		}
		if a.pal().PaneWhere(c, where, link) {
			a.showMark(f.Node, f.ID)
		}
		a.pal().PaneQuote(c, f.Quote, f.Lost)
		a.pal().Hairline(c)
		unpicked := func(b ui.Element) ui.Element {
			none := true
			if ed := a.current().ed; ed != nil {
				s, e := ed.Selection()
				none = s == e || ed.ReadOnly()
			}
			if none {
				kit.Pale(b.Disabled(true))
			}
			return b
		}
		switch st {
		case workspace.ForeLost:
			a.pal().PaneNote(c, storytext.HooksSelectNew())
			kit.PaneButtons(c, func() {
				if unpicked(a.pal().PaneButton(c, storytext.HooksReplaceQuote(), true)).Clicked() {
					a.rehang(f)
				}
			})
		case workspace.ForeOpen:
			ui.Text(c, foreLabels[st]()).FontSize(kit.FsBody).FontWeight(600)
			a.pal().PaneNote(c, storytext.HooksSelectPayoff())
			kit.PaneButtons(c, func() {
				if unpicked(a.pal().PaneButton(c, storytext.HooksMarkPaid(), true)).Clicked() {
					a.openPay(f.ID)
				}
			})
		case workspace.ForeDropped:
			ui.Text(c, foreLabels[st]()).FontSize(kit.FsBody).FontWeight(600)
		}
		for i, p := range f.Payoffs {
			if st != workspace.ForeDone {
				break
			}
			if a.pal().PaneWhere(c, storytext.HooksPaidIn(p.Title, max(p.Chapter-f.Chapter, 0)), fmt.Sprintf("看回收-%d", i+1)) {
				a.showMark(p.Node, p.ID)
			}
			a.pal().PaneQuote(c, p.Quote, false)
		}
	})
}

func (a *Panel) forePicked(c *ui.Context, f workspace.Foreshadow) {
	a.pal().PanePage(c, "fore-picked", func() {
		a.pal().PaneTitle(c, foreName(f), "", "")
		where := storytext.HooksPlanted(f.Title)
		if f.Gap > 0 && len(f.Payoffs) == 0 {
			where = storytext.HooksPlantedGap(f.Title, f.Gap)
		}
		a.pal().PaneWhere(c, where, "")
		a.pal().PaneQuote(c, f.Quote, false)
		for _, p := range f.Payoffs {
			a.pal().PaneNote(c, storytext.HooksAlreadyPaid(p.Title))
		}
	})
}

// RemindersView draws the overdue foreshadowing threshold controls in Settings -> Reminders.
func (a *Panel) RemindersView(c *ui.Context) {
	t := a.pal().Theme
	late := a.lateAfter()
	n := 0
	for _, f := range a.foreshadows() {
		if f.Late(late) {
			n++
		}
	}
	ui.Row(c).FillWidth().MinHeight(kit.HControl).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, storytext.SettingsLateAfter()).FontSize(kit.FsBody).LineHeight(kit.LhBody).Grow(1).Shrink(1)
		set := func(v int) {
			a.SetLateAfter(min(max(v, lateMin), lateMax))
		}
		ui.Row(c).Height(kit.HControl).AlignItems(ui.Center).Radius(kit.RControl).Border(1, t.Border).Shrink(0).Children(func() {
			step := func(sign, label, tip string, off bool, to int) {
				b := ui.ButtonBase(c).Width(kit.HControlSm).FillHeight().Center().Label(label).Tooltip(tip).Disabled(off)
				fg := t.TextMuted
				switch {
				case off:
					kit.Pale(b)
				case b.Hovered():
					b.Background(t.SurfaceHover)
					fg = t.Text
				}
				b.Children(func() { ui.Text(c, sign).FontSize(kit.FsBody).TextColor(fg) })
				if b.Clicked() {
					set(to)
				}
			}
			step("−", "提醒章数减少", storytext.SettingsLateLess(), late <= lateMin, late-lateStep)
			ui.Text(c, storytext.SettingsLateChapters(late)).FontSize(kit.FsControl).Padding(0, 10)
			step("+", "提醒章数增加", storytext.SettingsLateMore(), late >= lateMax, late+lateStep)
		})
	})
	ui.Text(c, storytext.SettingsLateNow(n)).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
}
