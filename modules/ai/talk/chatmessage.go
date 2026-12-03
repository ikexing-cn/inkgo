package talk

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/modules/ai/tokens"
	"writer/workspace"
)

const replyIndent = 24 + 12

// AiMark draws the sparkle marker beside assistant replies.
func (a *Panel) AiMark(c *ui.Context) {
	ui.Box(c).Size(kit.HControlSm, kit.HControlSm).Center().Shrink(0).Children(func() {
		kit.Glyph(c, kit.IcSparkle, kit.IconSm, a.palette().Faint)
	})
}

// UserBubble draws the user's message bubble.
func (a *Panel) UserBubble(c *ui.Context, text string) {
	ui.Column(c).MaxWidthPercent(82).Padding(8, 12).Radius(kit.RDialog).Background(a.palette().Theme.SurfacePressed).Children(func() {
		ui.Text(c, text).FontSize(kit.FsRead).LineHeight(kit.LhLoose).Selectable()
	})
}

// Message draws one stored conversation message row.
func (a *Panel) Message(c *ui.Context, m workspace.Event) {
	t := a.palette().Theme
	user := m.Role == workspace.RoleUser
	align := ui.Start
	if user {
		align = ui.End
	}
	box := ui.Column(c.Key(m.ID)).FillWidth().AlignItems(align).Gap(8)
	shown := box.Hovered() || box.FocusWithin() || a.ContextReply == m.ID
	box.Children(func() {
		if user {
			for n, q := range m.Quotes {
				ui.Column(c).MaxWidthPercent(82).Children(func() {
					a.QuoteBlock(c, q, fmt.Sprintf("%s-%d", m.ID, n), nil)
				})
			}
			a.UserBubble(c, m.Text)
		} else {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
				a.AiMark(c)
				ui.Column(c).Grow(1).Shrink(1).Gap(10).Children(func() {
					if m.Reasoning != "" {
						a.Thought(c, m.ID, aitext.ChatThought(), m.Reasoning, false)
					}
					if found := workspace.Looks(a.Events, m.ReplyTo); len(found) > 0 {
						a.Looked(c, "look-"+m.ID, found, false)
					}
					for _, e := range proposed(a.Events, m.ReplyTo) {
						a.PropCard(c, a.Session, e)
					}
					a.Markdown(c, m.Text, kit.ReplyText)
					if m.Capped {
						ui.Text(c, aitext.ChatCapped()).FontSize(kit.FsNote).TextColor(t.TextMuted).FillWidth()
					}
				})
			})
		}
		acts := ui.Row(c).MaxWidthPercent(100).MinWidth(0).Gap(2).AlignItems(ui.Center)
		if !user {
			acts.Padding(0, 0, 0, replyIndent-6)
		}
		if !shown {
			acts.Opacity(0)
		}
		acts.Children(func() {
			if !user && !m.At.IsZero() {
				foot := kit.When(m.At, time.Now())
				if who := a.ReplyLabel(m.Model, m.Effort); who != "" {
					foot += " · " + who
				}
				if u, ok := workspace.Spent(a.Events, m); ok {
					foot += " · " + tokens.Round(u.Input+u.Output) + " token"
				}
				ui.Text(c, foot).FontSize(kit.FsSmall).TextColor(a.palette().Faint).Padding(0, 6, 0, 0).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).Tooltip(foot)
			}
			if a.hasEntries() {
				if kit.IconButton(c, kit.IcQuote, "摘取-"+m.ID, ui.Color{}).Tooltip(aitext.ChatPull()).KeepFocus().Disabled(a.held()).Clicked() {
					a.OpenSource(m, 0, 0)
				}
			}
			if !user {
				if kit.IconButton(c, kit.IcCopy, "复制-"+m.ID, ui.Color{}).Tooltip(aitext.ChatCopyAll()).Clicked() {
					c.WriteClipboard(m.Text)
				}
				on := a.ContextReply == m.ID
				color := ui.Color{}
				if on {
					color = a.palette().Ink
				}
				if kit.IconButton(c, kit.IcEye, "上下文-"+m.ID, color).Tooltip(aitext.ChatContextSent()).Clicked() {
					if on {
						a.ContextReply = ""
					} else {
						a.ContextReply = m.ID
					}
				}
			}
			if user && !m.At.IsZero() {
				ui.Text(c, kit.When(m.At, time.Now())).FontSize(kit.FsSmall).TextColor(a.palette().Faint).Padding(0, 0, 0, 6)
			}
		})
		if user && !a.Answered(m.ID) && !a.Replying() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				kit.Glyph(c, kit.IcAlert, kit.IconSm, t.Warning)
				ui.Text(c, aitext.ChatUnanswered()).FontSize(kit.FsNote).TextColor(t.Warning)
				if a.palette().Ghost(c, aitext.ChatRetry(), ui.Color{}).Disabled(a.host.Busy()).Clicked() {
					a.Retry(c, m.ID)
				}
			})
		}
		if !user && a.ContextReply == m.ID {
			a.Audit(c, m)
		}
	})
}

// Thinking draws the currently streaming turn in the active conversation.
func (a *Panel) Thinking(c *ui.Context) {
	t := a.palette().Theme
	if a.Turn.Pending != "" && !a.Saved() {
		ui.Column(c).FillWidth().AlignItems(ui.End).Gap(8).Children(func() {
			for n, q := range a.Turn.Quotes {
				ui.Column(c).MaxWidthPercent(82).Children(func() {
					a.QuoteBlock(c, q, fmt.Sprintf("pending-%d", n), nil)
				})
			}
			a.UserBubble(c, a.Turn.Pending)
		})
	}
	reasoning, text, steps, compacting := a.Turn.Live.Read()
	found := workspace.Looks(steps, "")
	proposing, writing := len(a.Turn.Live.Proposals()) > 0 || len(proposed(steps, "")) > 0, a.WritingProps()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
		a.AiMark(c)
		ui.Column(c).Grow(1).Shrink(1).Gap(10).Children(func() {
			if reasoning != "" {
				a.Thought(c, "live-reply", aitext.ChatThought(), reasoning, text == "" && len(found) == 0 && !proposing)
			}
			if len(found) > 0 {
				a.Looked(c, "live-look", found, text == "" && !proposing)
			}
			a.TurnCards(c, steps)
			if text != "" {
				a.LiveMarkdown(c, text, kit.ReplyText)
			}
			status := aitext.ChatReplying()
			switch {
			case compacting:
				status = aitext.ChatPacking()
			case writing:
				status = aitext.ChatProposing()
			case text != "":
			case len(found) > 0:
				status = aitext.ChatLookingMore()
			default:
				status = aitext.ChatThinkingMore()
			}
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, status).FontSize(kit.FsControl).TextColor(t.TextMuted).Grow(1).Shrink(1)
				if a.palette().Ghost(c, locales.ChatCancelRequest(), ui.Color{}).Clicked() && a.cancel != nil {
					a.cancel()
				}
			})
		})
	})
}

// Saved reports whether the pending user message has already been persisted into Events.
func (a *Panel) Saved() bool {
	for n := len(a.Events) - 1; n >= 0; n-- {
		if e := a.Events[n]; said(e) {
			return e.Role == workspace.RoleUser && e.Text == a.Turn.Pending
		}
	}
	return false
}

// Thought draws a collapsible reasoning trace block.
func (a *Panel) Thought(c *ui.Context, key, label, reasoning string, running bool) {
	t := a.palette().Theme
	open := a.Thoughts[key]
	if open == nil || running {
		v := running
		open = &v
		a.Thoughts[key] = open
	}
	if running {
		label = aitext.ChatThinking()
	}
	ui.Collapsible(c, label, open, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Padding(4, 0, 2, 2).Children(func() {
			ui.Box(c).Width(2).Radius(kit.RRound).Background(a.palette().Line).Shrink(0)
			if !running {
				ui.Text(c, reasoning).FontSize(kit.FsControl).LineHeight(kit.LhLoose).TextColor(t.TextMuted).Selectable().Grow(1).Shrink(1)
				return
			}
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				cut := strings.LastIndex(reasoning, "\n") + 1
				for _, s := range []string{strings.TrimSuffix(reasoning[:cut], "\n"), reasoning[cut:]} {
					if s != "" {
						ui.Text(c, s).FontSize(kit.FsControl).LineHeight(kit.LhLoose).TextColor(t.TextMuted).FillWidth()
					}
				}
			})
		})
	}).FillWidth()
}

func proposed(events []workspace.Event, userID string) []workspace.Event {
	var out []workspace.Event
	for _, e := range events {
		if e.Role == workspace.RoleResult && e.Proposal != nil && (userID == "" || e.ReplyTo == userID) {
			out = append(out, e)
		}
	}
	return out
}

// Looked draws a collapsible summary of tool lookups during a turn.
func (a *Panel) Looked(c *ui.Context, key string, found []workspace.Look, running bool) {
	t := a.palette().Theme
	open := a.Thoughts[key]
	if open == nil || running {
		v := running
		open = &v
		a.Thoughts[key] = open
	}
	label := aitext.ChatLooking()
	if !running {
		labels := make([]string, len(found))
		for n, l := range found {
			labels[n] = l.Label
		}
		label = strings.Join(labels, "，")
	}
	ui.Collapsible(c, label, open, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Padding(4, 0, 2, 2).Children(func() {
			ui.Box(c).Width(2).Radius(kit.RRound).Background(a.palette().Line).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).Gap(8).Children(func() {
				for n, l := range found {
					if r := l.Result.Revision; r != "" {
						if !a.entryNavigationAvailable() {
							ui.Text(c, l.Label).FontSize(kit.FsControl).TextColor(t.TextMuted)
						} else if a.palette().PaneLink(c, l.Label, aitext.ChatViewLore(), fmt.Sprintf("查看设定-%s-%d", key, n)) {
							a.ShowNoted(r)
						}
						continue
					}
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						ui.Text(c, l.Label).FontSize(kit.FsControl).TextColor(t.TextMuted).Selectable().FillWidth()
						if l.Result.Text != "" {
							ui.Text(c, l.Result.Text).FontSize(kit.FsNote).LineHeight(kit.LhBody).TextColor(a.palette().Faint).Selectable().FillWidth()
						}
					})
				}
			})
		})
	}).FillWidth()
}

// ShowNoted opens the setting entry added or edited by revision r.
func (a *Panel) ShowNoted(r string) {
	var entry string
	for _, rev := range a.content().Setting().Revisions {
		if rev.ID == r && len(rev.Ops) > 0 {
			entry = rev.Ops[0].Entry
		}
	}
	if e, ok := (workspace.Setting{Entries: a.entries()}).Entry(entry); ok {
		a.showEntry(e)
	}
}

// ReplyLabel formats the model short name and localized effort label.
func (a *Panel) ReplyLabel(name, effort string) string {
	ref, _ := workspace.ParseModelRef(name)
	name = ref.Model
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if effort != "" && name != "" {
		name += " · " + a.backend().EffortLabel(effort)
	}
	return name
}

var partNames = map[string]func() string{
	workspace.PartRules:    locales.ChatPartRules,
	workspace.PartIndex:    locales.ChatPartCatalog,
	workspace.PartDigest:   locales.ChatPartDigest,
	workspace.PartOutline:  locales.ChatPartOutline,
	workspace.PartCards:    locales.ChatPartCards,
	workspace.PartOutlines: locales.ChatPartPrevOutlines,
	workspace.PartPrevious: locales.ChatPartPrevChapter,
	workspace.PartChapter:  locales.ChatPartThisChapter,
	workspace.PartRecap:    locales.ChatPartRecap,
	workspace.PartLooked:   locales.ChatPartLook,
	workspace.PartTalk:     locales.ChatPartBefore,
	workspace.PartProse:    locales.ChatPartProse,
	workspace.PartInput:    locales.ChatPartSaid,
}

// Audit draws what context parts and tokens were sent with reply m.
func (a *Panel) Audit(c *ui.Context, m workspace.Event) {
	t := a.palette().Theme
	var setting, beside []workspace.ContextItem
	for _, item := range m.Context {
		if item.ID == "" {
			beside = append(beside, item)
		} else {
			setting = append(setting, item)
		}
	}
	index := m.Sent != nil && m.Sent.Part(workspace.PartIndex) > 0
	note := func(s string) {
		ui.Text(c, s).FontSize(kit.FsNote).TextColor(t.TextMuted).Selectable().FillWidth()
	}
	row := func(text string, tick bool) {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if tick {
				kit.Glyph(c, kit.IcCheck, kit.IconSm, t.Success)
			}
			ui.Text(c, text).FontSize(kit.FsNote).LineHeight(kit.LhBody).Selectable().Grow(1).Shrink(1)
		})
	}
	ui.Column(c).FillWidth().Padding(0, 0, 0, replyIndent).Children(func() {
		ui.Column(c).FillWidth().Padding(12, 14).Gap(8).Radius(kit.RCard).Background(a.palette().Side).Border(1, a.palette().Line).Children(func() {
			if s := m.Sent; s != nil {
				total := 0
				var parts []string
				for _, p := range s.Parts {
					total += p.Tokens
					name := ""
					if label := partNames[p.Name]; label != nil {
						name = label()
					}
					if p.Name == workspace.PartSetting {
						name = aitext.ChatPartLoreCount(len(setting))
					}
					parts = append(parts, name+" "+tokens.Round(p.Tokens))
				}
				ui.Text(c, aitext.ChatSentAbout(tokens.Round(total))).FontSize(kit.FsNote).FontWeight(600)
				if n := workspace.Requests(a.Events, m); n > 1 {
					note(aitext.ChatRoundRequests(n))
				}
				note(strings.Join(parts, " · "))
			}
			if u := m.Usage; u != nil {
				used := aitext.ChatUsage(tokens.Round(u.Input), tokens.Round(u.Output))
				if u.CacheRead > 0 {
					used = aitext.ChatUsageCached(tokens.Round(u.Input), tokens.Round(u.CacheRead), tokens.Round(u.Output))
				}
				note(used)
			}
			for _, item := range beside {
				row(item.Text, true)
			}
			head := aitext.ChatAttachedAll(len(setting))
			switch {
			case index:
				head = aitext.ChatCrowded()
			case len(m.Omitted) > 0:
				head = aitext.ChatAttachedOmitted(len(setting), len(m.Omitted))
			case m.Sent != nil && m.Sent.AsOf != "":
				head = aitext.ChatAttachedAt(len(setting), m.Sent.AsOf)
			}
			ui.Text(c, head).FontSize(kit.FsNote).FontWeight(600)
			if index {
				note(aitext.ChatCatalogNote())
			}
			if m.Sent != nil && m.Sent.Ahead > 0 {
				note(aitext.ChatMoreChanges(m.Sent.Ahead))
			}
			if len(setting) == 0 && len(m.Omitted) == 0 {
				note(aitext.ChatLoreEmpty())
			}
			for _, item := range setting {
				row(item.Text, !index)
				for _, later := range item.Changes {
					ui.Text(c, later).FontSize(kit.FsNote).LineHeight(kit.LhBody).TextColor(t.TextMuted).Selectable().FillWidth().Padding(0, 0, 0, kit.IconSm+8)
				}
			}
			for _, item := range m.Omitted {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					kit.Glyph(c, kit.IcX, kit.IconSm, a.palette().Faint)
					ui.Text(c, item.Text+" · "+item.Reason).FontSize(kit.FsNote).TextColor(t.TextMuted).Selectable().Grow(1).Shrink(1)
				})
			}
		})
	})
}
