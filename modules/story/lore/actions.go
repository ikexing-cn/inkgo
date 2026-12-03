package lore

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/story/storytext"
	"writer/workspace"
)

func (a *Panel) named(name string) bool {
	return slices.ContainsFunc(a.host.Content().Setting().Entries, func(e workspace.Entry) bool {
		return e.Place != workspace.PlaceDropped && slices.Contains(e.Names, name)
	})
}

// NameMenu offers to make the selection, a short name, an entry of its own in
// a category of names.
func (a *Panel) NameMenu(sel string) []modules.SelectionAction {
	name := strings.TrimSpace(sel)
	n := utf8.RuneCountInString(name)
	if n == 0 || n > 12 || strings.ContainsAny(name, "\n\r\t") {
		return []modules.SelectionAction{{Label: storytext.EditorAddName(), Disabled: true}}
	}
	if a.named(name) {
		return []modules.SelectionAction{{Label: storytext.EditorAlreadyNamed(), Disabled: true}}
	}
	children := make([]modules.SelectionAction, 0)
	for _, cat := range a.host.Store().Work().Categories {
		if slices.Contains(workspace.NameCategories, cat.Name) {
			catName := cat.Name
			children = append(children, modules.SelectionAction{Label: catName, Run: func() {
				a.revise(workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: catName, Text: name, Names: []string{name}})
				if a.host.Notices().ErrorText() == "" {
					a.host.Notices().Did(storytext.EditorAddedToLore(name, catName))
				}
			}})
		}
	}
	return []modules.SelectionAction{{Label: storytext.EditorAddName(), Children: children}}
}

func splitNames(s string) []string {
	return workspace.CleanNames(strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '　' || strings.ContainsRune("、,，;；/|", r)
	}))
}

func (a *Panel) noteRename(old, new string) {
	a.renamed = renamed{}
	if old == "" || old == new || a.host.Store() == nil {
		return
	}
	n := a.host.CountText(old)
	if n > 0 {
		a.renamed = renamed{old: old, new: new, count: n}
	}
}

func (a *Panel) renameNotice(c *ui.Context) {
	r := a.renamed
	if r.count == 0 {
		return
	}
	pal := a.host.Colors()
	ui.Row(c).FillWidth().Gap(6).Padding(6, 8, 6, 10).Radius(kit.RCard).Background(pal.Raised).Border(1, pal.Line).AlignItems(ui.Center).Children(func() {
		ui.Text(c, storytext.LoreRenamedLeft(r.count, r.old)).FontSize(kit.FsNote).Grow(1).Shrink(1)
		if pal.Ghost(c, storytext.LoreReplaceAll(), ui.Color{}).Label("将旧名替换为新名").Clicked() {
			a.renamed = renamed{}
			a.host.ReviewReplacement(r.old, r.new)
		}
		if kit.IconButton(c, kit.IcX, storytext.LoreKeepOld(), ui.Color{}).Tooltip(storytext.LoreKeepOldTip()).Clicked() {
			a.renamed = renamed{}
		}
	})
}

func (a *Panel) editSetting(e workspace.Entry) {
	d := &a.Doc
	d.Route.EditEntry(e.ID)
	d.Text, d.Category, d.Name, d.Names = e.Text, e.Category, "", ""
	if len(e.Names) > 0 {
		d.Name, d.Names = e.Names[0], strings.Join(e.Names[1:], "、")
	}
}

func (a *Panel) changeActions(it workspace.Idea) []noteAction {
	return []noteAction{
		{locales.CheckIgnore(), func() {
			a.UndoRevision(locales.CheckIgnored(), workspace.Op{Op: workspace.OpDropChange, Entry: it.Entry.ID, Change: it.Change.ID})
		}},
		{locales.EditorAccept(), func() { a.takeChange(it.Entry, it.Change) }},
	}
}
