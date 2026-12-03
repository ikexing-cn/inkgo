package desk

import (
	"cmp"
	"slices"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules"
)

func (a *App) selectionMenus(m *kit.Menu, text string) { a.selectionMenusAt(m, text, false) }
func (a *App) selectionMenusAt(m *kit.Menu, text string, before bool) {
	a.selectionMenusIn(m, text, "", false, before)
}
func (a *App) selectionMenusGroup(m *kit.Menu, text, group string, separator bool) {
	a.selectionMenusIn(m, text, group, separator, false)
}

func (a *App) selectionMenusIn(m *kit.Menu, text, group string, separator, before bool) {
	a.syncModules()
	type ownedMenu struct {
		owner string
		menu  modules.SelectionMenu
	}
	var all []ownedMenu
	for _, ed := range a.modViews.editors {
		var menus []modules.SelectionMenu
		if a.modules.Guard(ed.owner, "selection_menus", func() { menus = ed.value.SelectionMenus(text) }) == nil {
			for _, sm := range menus {
				if sm.Group == group && (group != "" || (sm.Order < 0) == before) {
					all = append(all, ownedMenu{owner: ed.owner, menu: sm})
				}
			}
		}
	}
	slices.SortStableFunc(all, func(x, y ownedMenu) int { return cmp.Compare(x.menu.Order, y.menu.Order) })
	started := false
	for _, item := range all {
		if len(item.menu.Actions) > 0 {
			if separator && !started {
				m.Separator()
				started = true
			}
			a.selectionActions(m, item.owner, item.menu.Actions)
		}
	}
}

func (a *App) selectionActions(m *kit.Menu, owner string, actions []modules.SelectionAction) {
	for _, action := range actions {
		if action.Children != nil {
			m.Submenu(action.Label, func(sub *kit.Menu) { a.selectionActions(sub, owner, action.Children) })
			continue
		}
		hint := ""
		for _, cmd := range a.moduleCommands() {
			if cmd.id == action.Command {
				hint = cmd.cmd.keys()
				break
			}
		}
		run := action.Run
		m.Item(action.Label).Hint(hint).Disabled(action.Disabled).Do(func() {
			if run != nil {
				_ = a.modules.Guard(owner, "selection_action", run)
			}
		})
	}
}

func (a *App) besideItems(c *ui.Context) {
	a.syncModules()
	for _, item := range a.modViews.beside {
		var err error
		body := ui.Column(c).Fill()
		body.Children(func() {
			err = a.modules.Guard(item.owner, "beside."+item.value.ID, func() {
				if item.value.Draw != nil {
					item.value.Draw(c)
				}
			})
		})
		body.Hidden(err != nil)
	}
}
