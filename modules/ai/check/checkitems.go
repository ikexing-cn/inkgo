package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

type checkKey struct {
	locale  string
	book    *book.Book
	version int
	ed      *editor.Editor
	doc     int
	Node    string
	Live    bool
}

func (a *Panel) checkKey() checkKey {
	b := a.book()
	if b == nil {
		return checkKey{locale: i18n.Locale()}
	}
	w := a.writing()
	doc := 0
	if w.cur().ed != nil {
		doc = w.cur().ed.Doc.Version()
	}
	return checkKey{i18n.Locale(), b, b.Version(), w.cur().ed, doc, w.Node, a.liveChapter()}
}

func (a *Panel) liveChapter() bool {
	if a.host == nil {
		return false
	}
	w := a.writing()
	return w.cur().ed != nil && w.Node != "" && a.host.Writing()
}

func (a *Panel) liveText() (string, bool) {
	w := a.writing()
	k := &a.State
	if !a.liveChapter() {
		return "", false
	}
	if k.LiveOf != w.Node || k.LiveVer != w.cur().ed.Doc.Version() || k.Live == "" {
		k.Live, k.LiveOf, k.LiveVer = w.cur().ed.Doc.String(), w.Node, w.cur().ed.Doc.Version()
	}
	return k.Live, true
}

func (a *Panel) checkItems(meant bool) []Item {
	c := &a.State.Items
	if meant {
		c = &a.State.ItemsMeant
	}
	return c.get(a.checkKey(), func() []Item { return a.buildCheckItems(meant) })
}

func (a *Panel) buildCheckItems(meant bool) []Item {
	b := a.book()
	if b == nil {
		return nil
	}
	tree := b.Tree()
	live, open := a.liveText()
	left := map[string]bool{}
	for _, had := range b.Checks() {
		for _, F := range had.Findings {
			if F.Kind == workspace.FindNew && F.Meant {
				left[F.Name] = true
			}
		}
	}
	var out []Item
	o := tree.Order()
	entries := a.entries()
	tree.Walk(func(nd *workspace.Node, _ int) {
		if nd.Folder {
			return
		}
		here := open && nd.ID == a.node()
		for _, F := range b.Checks()[nd.ID].Findings {
			if F.Meant && !meant || here && !strings.Contains(live, F.Quote) {
				continue
			}
			it := Item{Node: nd.ID, Title: nd.Title, Here: here, F: F}
			switch F.Kind {
			case workspace.FindConflict:
				e, ok := (workspace.Setting{Entries: entries}).Entry(F.Entry)
				e.Text, _, _ = e.Reading(o, nd.ID)
				if !ok || F.Says != "" && !strings.Contains(e.Text, F.Says) {
					continue
				}
				it.Entry = e
			case workspace.FindName:
				for _, e := range entries {
					if slices.Contains(e.Names, F.Name) {
						it.Entry = e
					}
				}
				if it.Entry.ID == "" {
					continue
				}
			case workspace.FindNew:
				if slices.ContainsFunc(entries, func(e workspace.Entry) bool {
					return e.Place != workspace.PlaceDropped && slices.Contains(e.Names, F.Name)
				}) || left[F.Name] && !meant {
					continue
				}
			}
			out = append(out, it)
		}
	})
	return out
}

func (a *Panel) listedChecks() []Item {
	return a.State.Listed.get(a.checkKey(), func() []Item {
		var out []Item
		first := map[string]int{}
		for _, it := range a.checkItems(false) {
			if it.F.Kind == workspace.FindNew {
				if i, ok := first[it.F.Name]; ok {
					out[i].Also = append(out[i].Also, it)
					continue
				}
				first[it.F.Name] = len(out)
			}
			out = append(out, it)
		}
		return out
	})
}

func (a *Panel) setMeant(it Item) {
	before := a.book().Checks()[it.Node]
	had := before
	had.Findings = slices.Clone(before.Findings)
	for i := range had.Findings {
		if had.Findings[i].ID == it.F.ID {
			had.Findings[i].Meant = true
		}
	}
	if err := a.book().SaveCheckOver(it.Node, had, before); err != nil {
		a.warn(err)
		return
	}
	st := a.store()
	what := aitext.CheckMarkedNoChange()
	if it.F.Kind == workspace.FindNew {
		what = locales.CheckIgnored()
	}
	a.status().Did(what, func() error {
		if a.store() != st {
			return fmt.Errorf("%s", locales.StatusWorkSwitchedUndo())
		}
		return a.book().SaveCheckOver(it.Node, before, had)
	})
}

func (a *Panel) checkDue() []string {
	texts, err := a.store().Texts()
	if err != nil {
		a.warn(err)
		return nil
	}
	return workspace.DueChapters(a.book().Checks(), a.book().Tree(), texts, a.ai().MinCheck(), a.store().Work().Language)
}

func (a *Panel) openCheck(id string) {
	a.host.ShowPage("check.check")
	if id != "" {
		a.State.Shown, a.State.Tab = id, 0
	}
}

func (a *Panel) checkPending() (modules.PendingGroup, bool) {
	if !a.checksOn() {
		return modules.PendingGroup{}, false
	}
	g := modules.PendingGroup{ID: "check", Name: locales.PageCheck(), Color: a.pal().Amber}
	for _, it := range a.listedChecks() {
		finding := it.F.ID
		p := modules.PendingItem{Key: "检查/" + it.Node + "/" + it.F.Kind + "/" + it.F.Quote, Text: it.F.Title, Sub: it.Title, Here: it.Here}
		for _, o := range it.Also {
			if o.Here && !p.Here {
				p.Sub, p.Here, finding = o.Title, true, o.F.ID
			}
		}
		p.Open = func(_ ui.Services) { a.openCheck(finding) }
		if it.F.Kind == workspace.FindNew {
			p.Text = aitext.StatusNotInLore(it.F.Name)
		}
		if it.Here {
			p.Sub += locales.StatusHereTag()
		}
		g.Items = append(g.Items, p)
	}
	return g, len(g.Items) > 0
}

func (a *Panel) checkState() (line string, found int, can bool, tip string) {
	w := a.writing()
	k := &a.State
	for _, it := range a.checkItems(false) {
		if it.Here {
			found++
		}
	}

	text, _ := a.liveText()
	had, ok := a.book().Checks()[w.Node]
	switch {
	case k.Queue.Running == w.Node:
		return aitext.StatusChecking(), 0, false, ""
	case slices.Contains(k.Queue.Pending, w.Node):
		return aitext.StatusQueued(), 0, false, ""
	case k.Queue.Failed[w.Node] != nil:
		line := aitext.StatusFailed(a.status().FormatError(k.Queue.Failed[w.Node]))
		return line, 0, true, line
	case !a.hasSetting():
		return aitext.CheckNoSettings(), 0, false, ""
	case a.store().Work().Language.Count(text) < a.ai().MinCheck():
		return aitext.CheckMinimum(a.ai().MinCheck(), a.countUnit()), 0, false, ""
	case !ok:
		return aitext.StatusNever(), 0, true, ""
	case found > 0 && had.Stale(text):
		return aitext.StatusDirtyIssues(found), found, true, ""
	case found > 0 && had.Read > 0:
		return aitext.StatusPartIssues(had.Read, found, a.countUnit()), found, false, ""
	case found > 0:
		return aitext.StatusIssues(found), found, false, ""
	case had.Stale(text):
		return aitext.StatusEdited(), 0, true, ""
	case had.Read > 0:
		return aitext.StatusPartOK(had.Read, a.countUnit()), 0, false, aitext.StatusPartLong()
	}
	return aitext.StatusChecked(), 0, false, ""
}
