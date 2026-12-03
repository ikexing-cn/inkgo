package lore

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/story/storytext"
	"writer/workspace"
)

func shortName(e workspace.Entry) string {
	if len(e.Names) > 0 {
		return kit.Clip(e.Names[0], 12)
	}
	return e.Category
}

func (a *Panel) here() string {
	if !a.host.Writing() {
		return ""
	}
	if _, ok := a.host.Content().Tree().Node(a.selected()); ok {
		return a.selected()
	}
	return ""
}

func changeSide(tree workspace.Tree, o workspace.Order, e workspace.Entry, at string) string {
	if _, g, ok := e.Reading(o, at); ok {
		return kit.FromLabel(tree, g.From)
	}
	if at != "" && slices.ContainsFunc(e.Holding(o), func(g workspace.Change) bool { return o[g.From] > o[at] }) {
		return storytext.LoreLaterChanges()
	}
	return ""
}

func nodeChoices(tree workspace.Tree) (names []string, ids map[string]string) {
	ids = map[string]string{}
	tree.Walk(func(n *workspace.Node, _ int) {
		name := n.Title
		for i := 2; ids[name] != ""; i++ {
			name = n.Title + " (" + strconv.Itoa(i) + ")"
		}
		names, ids[name] = append(names, name), n.ID
	})
	return names, ids
}

func (a *Panel) timeline(c *ui.Context, e workspace.Entry) {
	d, pal, tree := &a.Doc, a.host.Colors(), a.host.Content().Tree()
	t := pal.Theme
	o, here := tree.Order(), a.here()
	hold := e.Holding(o)
	var gone []workspace.Change
	for _, g := range e.Changes {
		if _, ok := o[g.From]; !ok && g.Place == workspace.PlaceBody {
			gone = append(gone, g)
		}
	}
	on, holds := e.At(o, here)
	open := func(g workspace.Change) {
		d.Route.EditChange(g.ID)
		d.From, d.Text = g.From, g.Text
	}
	add := func() {
		label := storytext.LoreChangeFromChapter()
		if n, _ := tree.Node(here); n != nil && n.Folder {
			label = storytext.LoreChangeFromVolume()
		}
		if pal.Ghost(c, label, ui.Color{}).Clicked() {
			d.Route.EditChange("new")
			d.From, d.Text = here, e.ReadingBefore(o, here)
		}
	}
	mine := here != "" && slices.ContainsFunc(hold, func(g workspace.Change) bool { return g.From == here })
	if len(hold)+len(gone) == 0 {
		if here != "" {
			pal.Hairline(c)
			ui.Row(c).FillWidth().Children(add)
		}
		return
	}
	pal.Hairline(c)
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, storytext.LoreChanges()).FontSize(kit.FsNote).FontWeight(600)
		ui.Spacer(c)
		if here != "" && !mine {
			add()
		}
	})
	if here != "" && !holds {
		pal.PaneNote(c, storytext.LoreOriginalHere())
	}
	step := func(g workspace.Change, label string, current, faded bool) {
		ui.Column(c.Key(g.ID)).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).Shrink(1)
				if current {
					ui.Text(c, storytext.LoreHere()).FontSize(kit.FsSmall).TextColor(pal.Ink).Padding(0, 6).Radius(kit.RXs).Background(t.SurfacePressed).Shrink(0)
				}
				if pal.Ghost(c, storytext.CommonEdit(), ui.Color{}).Label("修改变化-" + g.ID).Clicked() {
					open(g)
				}
			})
			text := ui.Text(c, g.Text).FontSize(kit.FsBody).LineHeight(kit.LhLoose).Selectable().FillWidth()
			if faded {
				text.TextColor(pal.Faint)
			}
		})
	}
	for _, g := range hold {
		step(g, kit.FromLabel(tree, g.From), holds && on.ID == g.ID, false)
	}
	for _, g := range gone {
		step(g, storytext.LoreGoneInactive(), false, true)
	}
}

func (a *Panel) changeForm(c *ui.Context, e workspace.Entry) {
	d, pal, tree := &a.Doc, a.host.Colors(), a.host.Content().Tree()
	name := shortName(e)
	if back, _ := pal.PaneBack(c, name, ""); back {
		d.Route.CloseChange()
	}
	pal.PanePage(c, "change-"+e.ID, func() {
		ui.Text(c, name+" · "+kit.FromLabel(tree, d.From)).FontSize(kit.FsGroup).FontWeight(600)
		note := storytext.LoreChangeNoteNoAi()
		if a.aiEnabled() {
			note = storytext.LoreChangeNoteAi()
		}
		pal.PaneNote(c, note)
		pal.PaneField(c, storytext.LoreFromChapter(), func() {
			names, ids := nodeChoices(tree)
			chosen := locales.AppChapterGone()
			for n, id := range ids {
				if id == d.From {
					chosen = n
				}
			}
			if pal.Select(c, &chosen, names).Label(storytext.LoreFromChapter()).FillWidth().Changed() {
				d.From = ids[chosen]
			}
		})
		pal.PaneField(c, storytext.LoreContent(), func() {
			ui.TextAreaBase(c, &d.Text).Label(storytext.LoreChangedText()).FillWidth().Height(120).FontSize(kit.FsBody).LineHeight(kit.LhLoose).
				Padding(8, 10).Radius(kit.RControl).Background(pal.Canvas).Border(1, pal.Theme.Border).AutoFocus()
		})
		text := kit.Trim(d.Text)
		change := d.Route.ChangeID()
		was := slices.IndexFunc(e.Changes, func(g workspace.Change) bool { return g.ID == change })
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if was >= 0 && pal.Ghost(c, storytext.LoreDropChange(), pal.Theme.Danger).Clicked() {
				a.revise(workspace.Op{Op: workspace.OpDropChange, Entry: e.ID, Change: change})
				d.Route.CloseChange()
				return
			}
			ui.Spacer(c)
			if pal.PaneButton(c, locales.ToastCancel(), false).Clicked() {
				d.Route.CloseChange()
			}
			if !pal.PaneButton(c, locales.CmdSave(), true).Disabled(text == "").Clicked() {
				return
			}
			a.host.Notices().SetError(a.saveChange())
			if a.host.Notices().ErrorText() == "" {
				d.Route.CloseChange()
			}
		})
	})
}

func (a *Panel) takeChange(e workspace.Entry, g workspace.Change) {
	var ops []workspace.Op
	for _, x := range e.Changes {
		if x.ID != g.ID && x.Place == workspace.PlaceBody && x.From == g.From {
			ops = append(ops, workspace.Op{Op: workspace.OpDropChange, Entry: e.ID, Change: x.ID})
		}
	}
	a.UndoRevision(storytext.LoreNotedTo(shortName(e), kit.FromLabel(a.host.Content().Tree(), g.From)), append(ops, workspace.Op{Op: workspace.OpEditChange, Entry: e.ID, Change: g.ID, Place: workspace.PlaceBody})...)
}

func (a *Panel) saveChange() error {
	d := &a.Doc
	tree := a.host.Content().Tree()
	_, id, _ := d.Route.Screen()
	e, _ := a.host.Content().Setting().Entry(id)
	text := kit.Trim(d.Text)
	if text == "" {
		return nil
	}
	change := d.Route.ChangeID()
	was := slices.IndexFunc(e.Changes, func(g workspace.Change) bool { return g.ID == change })
	var ops []workspace.Op
	_, inTree := tree.Node(d.From)
	for _, g := range e.Changes {
		if g.ID != change && g.Place == workspace.PlaceBody && g.From == d.From && inTree {
			ops = append(ops, workspace.Op{Op: workspace.OpDropChange, Entry: e.ID, Change: g.ID})
		}
	}
	if was < 0 {
		ops = append(ops, workspace.Op{Op: workspace.OpChange, Entry: e.ID, From: d.From, Place: workspace.PlaceBody, Text: text})
	} else if g := e.Changes[was]; g.Text != text || g.From != d.From {
		op := workspace.Op{Op: workspace.OpEditChange, Entry: e.ID, Change: g.ID}
		if g.Text != text {
			op.Text = text
		}
		if g.From != d.From {
			op.From = d.From
		}
		ops = append(ops, op)
	}
	if len(ops) > 0 {
		_, err := a.host.Content().Revise(workspace.Revision{By: workspace.ByAuthor, Ops: ops})
		if err != nil {
			return err
		}
		if err = a.host.Refresh(); err != nil {
			return err
		}
	}
	d.Route.CloseChange()
	return nil
}
