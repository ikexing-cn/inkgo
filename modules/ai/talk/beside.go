package talk

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/modules/ai/engine"
	"writer/workspace"
)

// TalkPaneBody draws the contributed conversation pane below the shared tabs.
func (a *Panel) TalkPaneBody(c *ui.Context) {
	if a.Talks {
		a.TalkList(c)
		return
	}
	if back, _ := a.palette().PaneBack(c, aitext.ChatAll(), ""); back && !a.held() {
		a.Talks = true
	}
	a.palette().Hairline(c)
	ui.Column(c).FillWidth().Grow(1).Shrink(1).Padding(0, 20).Children(func() {
		a.ChatList(c, true)
	})
	ui.Box(c).FillWidth().Padding(0, 20, 14, 20).Shrink(0).Children(func() { a.Composer(c) })
}

// TalkList lists the talks of the work, newest first.
func (a *Panel) TalkList(c *ui.Context) {
	if a.paneFind(c, &a.TalkQuery, aitext.ChatSearch(), aitext.ChatNew(), nil) {
		if id, err := a.BlankSession(); err != nil {
			a.SetError(err)
		} else {
			a.SwitchSession(id)
			a.Talks, a.FocusTalk = false, true
		}
	}
	q := kit.Trim(a.TalkQuery)
	a.palette().PaneRows(c, "talks", func() {
		group := aitext.ChatRecent()
		if q != "" {
			group = aitext.ChatFound()
		}
		n := 0
		for i := len(a.Sessions) - 1; i >= 0; i-- {
			id := a.Sessions[i]
			words, _ := a.TalkName(id)
			if a.Blank[id] || a.Shelved[id] && id != a.Session || q != "" && !strings.Contains(words, q) {
				continue
			}
			if n == 0 {
				a.palette().PaneGroup(c, group)
			}
			n++
			if a.palette().PaneRow(c.Key(id), "讨论-"+id, words, "", talkDay(id, time.Now()), "", false).Clicked() {
				a.SwitchSession(id)
				a.Talks = false
			}
		}
		if n == 0 {
			a.palette().PaneEmpty(c, locales.FindNone(), "")
		}
	})
}

// Beside returns what the author is writing beside the conversation, or nil.
func (a *Panel) Beside() *engine.Writing {
	if a.host == nil || !a.host.Writing() || !a.Attach || a.selected() == "" || a.lost() {
		return nil
	}
	n, ok := a.content().Tree().Node(a.selected())
	if !ok {
		return nil
	}
	if n.Folder {
		return &engine.Writing{Folder: true, Title: n.Title, VolumeOutline: a.chapterOutline(a.selected())}
	}
	out := &engine.Writing{Title: n.Title, Outline: a.chapterOutline(a.selected())}
	if p := n.Parent; p != nil && p.Parent != nil {
		out.Volume = p.Title
		out.VolumeOutline = a.chapterOutline(p.ID)
	}
	if a.editor() != nil {
		s, _ := a.editor().Selection()
		out.Before = string([]rune(a.editor().Doc.String())[:s])
	}
	return out
}

// QuoteToTalk attaches selected prose to the talk beside the editor.
func (a *Panel) QuoteToTalk() {
	if !a.Available() || a.editor() == nil || a.selected() == "" {
		return
	}
	s, e := a.editor().Selection()
	text := strings.TrimSpace(a.editor().Doc.Slice(s, e))
	if text == "" {
		return
	}
	title := ""
	if n, ok := a.content().Tree().Node(a.selected()); ok {
		title = n.Title
	}
	a.Quotes = append(a.Quotes, workspace.Quote{Chapter: a.selected(), Title: title, Text: text})
	a.host.SetFocus(false)
	a.host.ShowPane("talk")
	a.FocusTalk = true
	a.savePrefs()
}

// QuoteBlock draws quoted prose under its chapter title.
func (a *Panel) QuoteBlock(c *ui.Context, q workspace.Quote, key string, remove func()) {
	t := a.palette().Theme
	b := ui.ButtonBase(c.Key(key)).Row().FillWidth().Gap(8).AlignItems(ui.Stretch).Padding(6, 8, 6, 0).Radius(kit.RControl).Label("引用-" + key).Tooltip(aitext.ChatLocate())
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Box(c).Width(3).Radius(kit.RRound).Background(a.palette().Ink.Alpha(0.55)).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			title := q.Title
			if n, ok := a.content().Tree().Node(q.Chapter); ok {
				title = n.Title
			}
			ui.Text(c, "《"+title+"》").FontSize(kit.FsNote).TextColor(a.palette().Ink)
			ui.Text(c, kit.Clip(q.Text, 160)).FontSize(kit.FsControl).LineHeight(kit.LhBody).TextColor(t.TextMuted).FillWidth()
		})
		if remove != nil && kit.IconButton(c, kit.IcX, "去掉引用-"+key, ui.Color{}).Tooltip(aitext.ChatRemoveCite()).Clicked() {
			remove()
		}
	})
	if b.Clicked() {
		a.findInChapter(q.Chapter, q.Text)
	}
}
