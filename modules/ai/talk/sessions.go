package talk

import (
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules/ai/aitext"
)

// SideBody lists the talks on the discussion page sidebar.
func (a *Panel) SideBody(c *ui.Context) {
	ui.Scroll(c.Key("sessions")).FillWidth().Grow(1).Gap(2).Children(func() {
		put := 0
		for n := len(a.Sessions) - 1; n >= 0; n-- {
			id := a.Sessions[n]
			if a.Blank[id] {
				continue
			}
			if a.Shelved[id] {
				put++
				if !a.ShowShelved && id != a.Session {
					continue
				}
			}
			a.SessionItem(c, id)
		}
		if put > 0 {
			label := aitext.SideFoldedCount(put)
			if a.ShowShelved {
				label = aitext.SideHideFolded()
			}
			if a.palette().Ghost(c, label, ui.Color{}).Label("收起的对话").Margin(6, 0, 0, 4).Clicked() {
				a.ShowShelved = !a.ShowShelved
			}
		}
	})
}

// TalkShown reports whether the discussion is currently visible on screen.
func (a *Panel) TalkShown() bool {
	if a.Store == nil || a.host == nil {
		return false
	}
	return a.host.Page() == "talk.page" || a.host.Writing() && a.talkTab() && a.host.PaneOpen() && !a.Talks && !a.focused()
}

// SessionItem draws one conversation row in the sidebar.
func (a *Panel) SessionItem(c *ui.Context, id string) {
	t := a.palette().Theme
	words, _ := a.TalkName(id)
	on := id == a.Session && !a.host.Writing()
	b := ui.ButtonBase(c.Key("s-"+id)).Row().FillWidth().Justify(ui.Start).AlignItems(ui.Center).Gap(8).Padding(6, 10).Radius(kit.RControl).Label("对话-" + id).Disabled(a.held())
	if on {
		b.Background(t.SurfacePressed)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	kit.PressRow(c, b)
	b.Children(func() {
		fg := t.TextMuted
		if on {
			fg = t.Text
		}
		if a.Shelved[id] {
			fg = a.palette().Faint
		}
		ui.Text(c, words).FontSize(kit.FsControl).TextColor(fg).SingleLine().Ellipsis("…").Grow(1).Shrink(1)
		if b.Hovered() || b.FocusWithin() || a.host.MenuOpen("talk-"+id) {
			ui.Text(c, talkDay(id, time.Now())).FontSize(kit.FsSmall).TextColor(a.palette().Faint).SingleLine()
		}
	})
	a.host.MenuState().ContextMenu(c, a.palette(), b, "talk-"+id, func(m *kit.Menu) {
		if a.Shelved[id] {
			m.Item(aitext.SideMoveBack()).Disabled(a.held()).Do(func() {
				delete(a.Shelved, id)
				a.savePrefs()
			})
		} else {
			m.Item(aitext.SideCollapseTalk()).Disabled(a.held()).Do(func() { a.Shelve(id) })
		}
	})
	if b.Clicked() {
		a.host.ShowPage("talk.page")
		a.SwitchSession(id)
	}
}

// NewSession opens a blank conversation and navigates to the talk page.
func (a *Panel) NewSession() {
	session, err := a.BlankSession()
	if err != nil {
		a.SetError(err)
		return
	}
	a.host.ShowPage("talk.page")
	a.SwitchSession(session)
}

// BlankSession reuses an existing blank unshelved session or creates a new one.
func (a *Panel) BlankSession() (string, error) {
	if a.Blank[a.Session] && !a.Shelved[a.Session] {
		return a.Session, nil
	}
	for _, id := range a.Sessions {
		if a.Blank[id] && !a.Shelved[id] {
			return id, nil
		}
	}
	return a.Store.NewSession()
}

// Shelve collapses a conversation out of the main sidebar list.
func (a *Panel) Shelve(id string) {
	if a.Shelved == nil {
		a.Shelved = map[string]bool{}
	}
	a.Shelved[id] = true
	a.savePrefs()
	if id != a.Session {
		return
	}
	for n := len(a.Sessions) - 1; n >= 0; n-- {
		if sid := a.Sessions[n]; !a.Shelved[sid] && !a.Blank[sid] {
			a.SwitchSession(sid)
			return
		}
	}
	a.NewSession()
}
