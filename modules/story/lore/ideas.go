package lore

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/story/storytext"
	"writer/workspace"
)

type ideasKey struct {
	book    *book.Book
	version int
	ai      bool
}

func (a *Panel) ideas() []workspace.Idea {
	if a.host == nil {
		return nil
	}
	b := a.host.Content()
	ver := 0
	if b != nil {
		ver = b.Version()
	}
	aiOn := a.aiEnabled()
	key := ideasKey{b, ver, aiOn}
	return a.Doc.ideas.Get(key, func() []workspace.Idea {
		if b == nil || !aiOn {
			return nil
		}
		return b.Setting().Ideas(b.Tree().Order())
	})
}

func asks(e workspace.Entry) bool {
	text := strings.TrimSpace(e.Text)
	return strings.HasSuffix(text, "？") || strings.HasSuffix(text, "?")
}

func (a *Panel) idea(c *ui.Context, it workspace.Idea, about string) {
	d, pal, e, g := &a.Doc, a.host.Colors(), it.Entry, it.Change
	text := e.Text
	if g.ID != "" {
		text = g.Text
	}
	ui.Column(c.Key(it.ID())).FillWidth().Gap(8).Children(func() {
		if about != "" {
			ui.Text(c, about).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).SingleLine().Ellipsis("…").FillWidth()
		}
		ui.Text(c, text).FontSize(kit.FsBody).LineHeight(kit.LhLoose).Selectable().FillWidth()
		kit.PaneButtons(c, func() {
			if g.ID != "" {
				for i, act := range a.changeActions(it) {
					if pal.PaneButton(c, act.label, i == 1).Label(act.label + "-" + it.ID()).Clicked() {
						act.run()
					}
				}
				return
			}
			if pal.PaneButton(c, storytext.CommonIgnore(), false).Label("忽略-" + it.ID()).Clicked() {
				a.revise(workspace.Op{Op: workspace.OpMove, Entry: e.ID, Place: workspace.PlaceDropped})
			}
			switch {
			case asks(e):
				if pal.PaneButton(c, storytext.CommonAnswer(), true).Label("回答-" + e.ID).Clicked() {
					d.Route.Answer(e.ID)
					d.Text, d.Category, d.Name, d.Names = "", e.Category, "", ""
					if len(e.Names) > 0 {
						d.Name, d.Names = e.Names[0], strings.Join(e.Names[1:], "、")
					}
				}
			default:
				if pal.PaneButton(c, locales.EditorAccept(), true).Label("采纳-" + e.ID).Clicked() {
					a.revise(workspace.Op{Op: workspace.OpMove, Entry: e.ID, Place: workspace.PlaceBody})
				}
			}
		})
	})
}

func (a *Panel) ideasPage(c *ui.Context) {
	d, pal := &a.Doc, a.host.Colors()
	if back, _ := pal.PaneBack(c, storytext.LoreAll(), ""); back {
		d.Route.CloseWaiting()
	}
	open := a.ideas()
	if len(open) == 0 {
		d.Route.CloseWaiting()
	}
	pal.PanePage(c, "ideas", func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, storytext.LoreToConfirm()).FontSize(kit.FsGroup).FontWeight(600)
			ui.Spacer(c)
			ui.Text(c, storytext.LoreAiCount(len(open))).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted)
		})
		for i, it := range open {
			if i > 0 {
				pal.Hairline(c)
			}
			words := storytext.LoreNew()
			if b, ok := a.host.Content().Setting().Entry(it.About); ok {
				words = storytext.LoreAbout(shortName(b))
				if it.Change.ID != "" {
					words = storytext.LoreAboutFrom(shortName(b), kit.FromLabel(a.host.Content().Tree(), it.Change.From))
				}
			}
			a.idea(c, it, words)
		}
	})
}

// Ideas returns the live pending setting ideas for frame-thread diagnostics.
func (a *Panel) Ideas() []workspace.Idea { return a.ideas() }
