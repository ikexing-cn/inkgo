package talk

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

const column = 720

// Discussion draws the full-page conversation view.
func (a *Panel) Discussion(c *ui.Context) {
	pad := a.TalkPadding(c)
	ui.Row(c).FillWidth().Grow(1).AlignItems(ui.Stretch).Children(func() {
		chat := ui.Column(c).Grow(1).Shrink(1).FillHeight()
		a.LastChat = chat.Bounds()
		chat.Children(func() {
			a.ChatTop(c)
			a.ChatList(c, false)
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(0, pad, 20, pad).Children(func() {
				a.Composer(c)
			})
		})
		a.host.SettingColumn(c)
	})
}

// TalkPadding returns horizontal padding for the conversation view.
func (a *Panel) TalkPadding(c *ui.Context) float32 {
	win, _ := c.Size()
	if win < 1180 {
		return 24
	}
	return 32
}

// ChatList draws the virtualized message and digest list.
func (a *Panel) ChatList(c *ui.Context, side bool) {
	rows := a.Rows[:0]
	if !a.HasMessages() && !a.Replying() {
		rows = append(rows, -1)
	}
	digest, through := a.Compacted()
	for n, e := range a.Events {
		if said(e) {
			rows = append(rows, n)
		}
		if n == through {
			rows = append(rows, digest)
		}
	}
	if a.Replying() {
		rows = append(rows, -2)
	}
	a.Rows = rows
	if !side && len(rows) == 1 && rows[0] == -1 {
		ui.Column(c).Grow(1).FillWidth().Padding(24, a.TalkPadding(c)).Children(func() { a.EmptyChat(c) })
		return
	}
	a.Chat.FollowEnd = true
	a.Chat.Key = func(i int) any {
		if rows[i] < 0 {
			return rows[i]
		}
		return a.Events[rows[i]].ID
	}
	list := ui.List(c, &a.Chat, len(rows), func(i int) {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(column).Children(func() {
				switch r := rows[i]; r {
				case -1:
					a.EmptyChat(c)
				case -2:
					a.Thinking(c)
				default:
					if a.Events[r].Role == workspace.RoleDigest {
						a.Digest(c, a.Events[r], through)
					} else {
						a.Message(c, a.Events[r])
					}
				}
			})
		})
	})
	if side {
		list.Grow(1).FillWidth().Gap(20).Padding(8, 2, 12, 2)
	} else {
		list.Grow(1).FillWidth().Gap(24).Padding(32, a.TalkPadding(c), 24, a.TalkPadding(c))
	}
}

func said(e workspace.Event) bool {
	return e.Role == workspace.RoleUser || e.Role == workspace.RoleAssistant
}

// Compacted returns the index of the latest digest and the event index it covers through.
func (a *Panel) Compacted() (int, int) {
	for n := len(a.Events) - 1; n >= 0; n-- {
		if d := a.Events[n]; d.Role == workspace.RoleDigest {
			for m, e := range a.Events {
				if e.ID == d.Through {
					return n, m
				}
			}
			break
		}
	}
	return -1, -1
}

// Digest renders a collapsible compaction summary block.
func (a *Panel) Digest(c *ui.Context, d workspace.Event, through int) {
	t := a.palette().Theme
	turns := 0
	for _, e := range a.Events[:through+1] {
		if e.Role == workspace.RoleAssistant {
			turns++
		}
	}
	key := "digest-" + d.ID
	open := a.Thoughts[key]
	if open == nil {
		open = new(bool)
		a.Thoughts[key] = open
	}
	ui.Column(c.Key(d.ID)).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		label := aitext.ChatDigestRounds(turns)
		head := ui.ButtonBase(c).Row().Gap(4).AlignItems(ui.Center).Label(label)
		fg, mark := a.palette().Faint, kit.IcChevron
		if head.Hovered() {
			fg = a.palette().Ink
		}
		if *open {
			mark = kit.IcChevronDown
		}
		head.Children(func() {
			ui.Text(c, label).FontSize(kit.FsNote).TextColor(fg)
			kit.Glyph(c, mark, kit.IconXs, fg)
		})
		if head.Clicked() {
			*open = !*open
		}
		if !*open {
			return
		}
		ui.Column(c).FillWidth().Padding(12, 14).Gap(8).Radius(kit.RCard).Background(a.palette().Side).Border(1, a.palette().Line).Children(func() {
			for _, s := range workspace.DigestSections(d.Text) {
				ui.Column(c).FillWidth().Children(func() {
					if s[0] != "" {
						ui.Text(c, s[0]).FontSize(kit.FsNote).FontWeight(600).LineHeight(kit.LhBody).FillWidth()
					}
					a.Markdown(c, s[1], kit.DigestText)
				})
			}
			ui.Text(c, aitext.ChatDigestNote()).FontSize(kit.FsNote).LineHeight(kit.LhBody).TextColor(t.TextMuted).FillWidth()
		})
	})
}

// Spoken returns the count of user and assistant messages in the current session.
func (a *Panel) Spoken() int {
	n := 0
	for _, e := range a.Events {
		if said(e) {
			n++
		}
	}
	return n
}

// HasMessages reports whether the current session contains spoken messages.
func (a *Panel) HasMessages() bool { return a.Spoken() > 0 }

// LastMessage returns the ID of the latest spoken event, or "".
func (a *Panel) LastMessage() string {
	for n := len(a.Events) - 1; n >= 0; n-- {
		if said(a.Events[n]) {
			return a.Events[n].ID
		}
	}
	return ""
}

// ChatTop draws the conversation page header bar.
func (a *Panel) ChatTop(c *ui.Context) {
	t := a.palette().Theme
	words, _ := a.TalkName(a.Session)
	ui.Row(c).FillWidth().Height(kit.TitleHeight).Padding(0, 24).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, aitext.TalkAll()).FontSize(kit.FsControl).TextColor(t.TextMuted)
		kit.Glyph(c, kit.IcChevron, kit.IconSm, a.palette().Faint)
		ui.Text(c, words).FontSize(kit.FsBody).FontWeight(600).SingleLine().Ellipsis("…").Shrink(1)
		ui.Spacer(c)
		if n := a.Spoken(); n > 0 {
			ui.Text(c, aitext.TalkCount(n)).FontSize(kit.FsNote).TextColor(a.palette().Faint)
		}
	})
	a.palette().Hairline(c)
}

// OpenUnit reports whether the writing selection is a volume folder or chapter.
func (a *Panel) OpenUnit() string {
	if n, ok := a.content().Tree().Node(a.selected()); ok && n.Folder {
		return "volume"
	}
	return "chapter"
}

// SwitchSession changes the active conversation and reloads its events.
func (a *Panel) SwitchSession(id string) {
	if id == "" || id == a.Session {
		return
	}
	a.Session = id
	a.Source, a.SourceOpen, a.ContextReply = nil, false, ""
	a.SetError(a.Refresh())
	a.Chat = ui.ListState{}
}

// EmptyChat draws starter prompts when the current conversation has no messages.
func (a *Panel) EmptyChat(c *ui.Context) {
	t := a.palette().Theme
	title, about := aitext.TalkStartTitle(), aitext.TalkStartAbout()
	starts := []string{aitext.TalkStart1(), aitext.TalkStart2(), aitext.TalkStart3()}
	noLore := !a.loreEnabled()
	if noLore {
		about = aitext.TalkStartAboutNoLore()
	}
	if !noLore && len(a.entries()) > 0 {
		title, about = aitext.TalkContinueTitle(), aitext.TalkContinueAbout()
		starts = []string{aitext.TalkNext1(), aitext.TalkNext2(), aitext.TalkNext3()}
	}
	if a.host.Writing() {
		pace := aitext.ChatAskChapterPace()
		if n, ok := a.content().Tree().Node(a.selected()); ok && n.Folder {
			pace = aitext.ChatAskVolumePace()
		}
		starts = []string{pace, aitext.ChatAskNext(), aitext.ChatAskMotives()}
		ui.Column(c).FillWidth().Margin(0, -10).Children(func() {
			a.palette().PaneGroup(c, aitext.ChatExamples())
			for _, s := range starts {
				if a.palette().PaneRow(c, s, s, "", "", "", false).Clicked() {
					a.Input, a.FocusTalk = s, true
				}
			}
		})
		return
	}
	a.palette().Blank(c, kit.IcSparkle, title, about, func() {
		if noLore {
			before, after, _ := strings.Cut(aitext.TalkLoreSuggest("\x01"), "\x01")
			ui.Row(c).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Text(c, before).FontSize(kit.FsBody).LineHeight(kit.LhLoose).TextColor(t.TextMuted)
				if a.palette().Ghost(c, aitext.ModStoryName(), ui.Color{}).Margin(-2, -6).Clicked() {
					a.host.OpenModule("story")
				}
				ui.Text(c, after).FontSize(kit.FsBody).LineHeight(kit.LhLoose).TextColor(t.TextMuted)
			})
		}
		ui.Row(c).Gap(8).Padding(10, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
			for _, s := range starts {
				b := ui.ButtonBase(c).Padding(6, 12).Radius(kit.RRound).Border(1, t.Border)
				fg := t.TextMuted
				if b.Hovered() {
					b.Background(t.SurfaceHover)
					fg = t.Text
				}
				kit.PressRow(c, b)
				b.Children(func() { ui.Text(c, s).FontSize(kit.FsControl).TextColor(fg) })
				if b.Clicked() {
					a.Input, a.FocusTalk = s, true
				}
			}
		})
	})
}

// Answered reports whether userID has a stored assistant reply.
func (a *Panel) Answered(userID string) bool {
	for _, e := range a.Events {
		if e.Role == workspace.RoleAssistant && e.ReplyTo == userID {
			return true
		}
	}
	return false
}
