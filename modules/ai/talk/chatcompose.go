package talk

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/workspace"
)

// Composer renders the discussion input box, attached prose quotes, and model chip.
func (a *Panel) Composer(c *ui.Context) {
	t := a.palette().Theme
	discussion, _ := a.host.ModelSelections()
	ready := discussion.Provider != "" && discussion.Model != ""
	side := a.host.Writing()
	chip := func() {
		chip := ui.ButtonBase(c).Row().Gap(6).AlignItems(ui.Center).Padding(4, 8).Radius(kit.RControl).Label(aitext.ChatCurrentModel()).Tooltip(a.destination(discussion)).Shrink(1).Disabled(a.held())
		if chip.Hovered() || a.host.MenuOpen("chat-model") {
			chip.Background(t.SurfaceHover)
		}
		chip.Children(func() {
			if ready {
				color := t.Success
				if !isLocal(a.ProviderURL(discussion.Provider)) {
					color = a.palette().Ink
				}
				kit.Dot(c, color, 6)
				ui.Text(c, discussion.Model).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1)
				ui.Text(c, a.backend().EffortLabel(discussion.Effort)).FontSize(kit.FsNote).TextColor(a.palette().Faint).SingleLine()
			} else {
				kit.Dot(c, t.Warning, 6)
				ui.Text(c, aitext.ChatPickModel()).FontSize(kit.FsNote).TextColor(t.Warning).SingleLine()
			}
			kit.Glyph(c, kit.IcChevronUp, kit.IconXs, a.palette().Faint)
		})
		a.host.MenuState().DropMenu(c, a.palette(), chip, "chat-model", func(panel ui.Element) {
			panel.TransformOrigin(1, 1)
			panel.AttachTo(chip, ui.AnchorTopRight, ui.AnchorBottomRight).Margin(0, 0, 4, 0).Width(220)
		}, func(m *kit.Menu) { a.ModelMenu(m, discussion) })
	}
	send := func() {
		can := !a.host.Busy() && kit.Trim(a.Input) != ""
		send := ui.ButtonBase(c).Size(kit.HControl, kit.HControl).Radius(kit.RRound).Center().Label(aitext.HelpSend()).Tooltip(aitext.TalkSend(sendKeys())).Disabled(!can).Shrink(0)
		bg := a.palette().Ink
		if !can {
			bg = t.SurfacePressed
		} else if send.Hovered() {
			bg = t.AccentHover
		}
		kit.Squeeze(send)
		send.Background(bg).Children(func() {
			fg := a.palette().OnInk
			if !can {
				fg = a.palette().Faint
			}
			kit.Glyph(c, kit.IcSend, kit.IconMd, fg)
		})
		if !a.host.Busy() && (send.Clicked() || c.Shortcut(ui.Cmd, ui.KeyEnter)) {
			a.Send(c)
		}
	}
	field := func(hint string, per, least int) ui.Element {
		lines := strings.Count(a.Input, "\n") + 1 + len([]rune(a.Input))/per
		h := float32(min(max(lines, least), 7)) * 25
		in := ui.TextAreaBase(c, &a.Input).Label(aitext.TalkInputLabel()).Placeholder(hint).Height(h).FontSize(kit.FsRead).LineHeight(kit.LhLoose).Disabled(a.held())
		if a.FocusTalk {
			n := utf8.RuneCountInString(a.Input)
			in.Focus().SetTextSelection(n, n)
			a.FocusTalk = false
		}
		return in
	}
	quotes := func() {
		for n, q := range a.Quotes {
			a.QuoteBlock(c, q, fmt.Sprintf("new-%d", n), func() { a.Quotes = append(a.Quotes[:n:n], a.Quotes[n+1:]...) })
		}
	}
	if side {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			box := ui.Column(c).FillWidth().Padding(10, 10, 10, 14).Gap(6).Radius(kit.RDialog).Background(a.palette().Canvas).Border(1, t.Border)
			if box.FocusWithin() {
				box.BorderColor(t.TextMuted.Alpha(0.55))
			}
			box.Children(func() {
				quotes()
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
					hint := aitext.ChatTypeMessage()
					if !a.HasMessages() {
						hint = aitext.ChatTypeTopic()
					}
					field(aitext.ChatSendHint(hint, sendKeys()), 16, 1).Grow(1).Shrink(1)
					send()
				})
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				if kept := a.KeptTo(); kept != "" {
					ui.Text(c, aitext.ChatFollows(a.nodeTitle(kept))).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).
						Tooltip(aitext.ChatFixedTip())
				} else {
					label, tip := aitext.ChatAttachChapter(), aitext.ChatAttachChapterTip(a.Store.Work().Language.Unit())
					if a.OpenUnit() == "volume" {
						label, tip = aitext.ChatAttachVolume(), aitext.ChatAttachVolumeTip()
					}
					if ui.Checkbox(c, &a.Attach, label).Tooltip(tip).Changed() {
						a.savePrefs()
					}
				}
				ui.Spacer(c)
				chip()
			})
		})
		return
	}
	box := ui.Column(c).FillWidth().MaxWidth(column).Padding(12, 12, 10, 16).Gap(6).Radius(kit.RDialog).Background(a.palette().Raised).Border(1, t.Border)
	a.palette().Raise.On(box)
	if box.FocusWithin() {
		box.BorderColor(t.TextMuted.Alpha(0.55))
	}
	box.Children(func() {
		quotes()
		field(aitext.TalkInputHint(), 46, 2).FillWidth()
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			chip()
			ui.Spacer(c)
			ui.Text(c, sendKeys()).FontSize(kit.FsSmall).TextColor(a.palette().Faint)
			send()
		})
	})
}

// ProviderURL returns the configured base URL for provider id.
func (a *Panel) ProviderURL(id string) string {
	for _, p := range a.backend().Providers() {
		if p.ID == id {
			return p.BaseURL
		}
	}
	return ""
}

// KeptTo returns the chapter ID pinned to a draft/rewrite discussion.
func (a *Panel) KeptTo() string {
	if a.Turn.Active && a.Turn.Session == a.Session {
		return a.Turn.Chapter
	}
	return originChapter(a.Events)
}

func originChapter(events []workspace.Event) string {
	for _, e := range events {
		if e.Role == workspace.RoleUser {
			if e.Origin != "" {
				return e.Chapter
			}
			return ""
		}
	}
	return ""
}

// OpenSource opens the read-only extraction modal on message m.
func (a *Panel) OpenSource(m workspace.Event, start, end int) {
	if !a.hasEntries() {
		return
	}
	a.Source = editor.New(editor.NewDoc(m.Text), editor.Options{ReadOnly: true, LineHeight: kit.LhRead,
		OwnMenu: func(x, y float32) { *a.host.MenuState() = kit.MenuState{Owner: "source-text", X: x, Y: y} }})
	if end > start {
		a.Source.MoveTo(start, false)
		a.Source.MoveTo(end, true)
	}
	a.SourceMessage = m.ID
	a.SourceCategory = a.Store.Work().Language.OtherCategory()
	a.SourceOpen = true
}

// Extraction draws the modal for saving selected discussion text to story settings.
func (a *Panel) Extraction(c *ui.Context) {
	if !a.hasEntries() {
		a.SourceOpen = false
		a.Source = nil
		return
	}
	t := a.palette().Theme
	a.palette().Modal(c, &a.SourceOpen, func() {
		ui.Column(c).Width(kit.DialogSource).Padding(kit.DialogPad).Gap(16).Children(func() {
			a.palette().DialogHead(c, aitext.ChatPull(), aitext.DialogSourceAbout())
			a.Source.View(c).Height(220).FillWidth().Border(1, t.Border).Radius(kit.RCard)
			start, end := a.Source.Selection()
			a.host.MenuState().MenuAt(c, a.palette(), "source-text", func(m *kit.Menu) {
				m.Item(locales.CommonCopy()).Hint(keyHint("C")).Disabled(start == end).Do(func() { a.Source.Copy() })
				m.Item(locales.CommonSelectAll()).Hint(keyHint("A")).Do(func() { a.Source.SelectAll() })
			})
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				a.palette().Select(c, &a.SourceCategory, a.CategoryNames()).Label(aitext.DialogSourceCat()).Width(140)
				if start == end {
					ui.Text(c, aitext.DialogNotPicked()).FontSize(kit.FsNote).TextColor(a.palette().Faint)
				} else {
					ui.Text(c, aitext.DialogPicked(a.Store.Work().Language.Count(a.Source.SelectedText()), a.Store.Work().Language.Unit())).FontSize(kit.FsNote).TextColor(a.palette().Ink)
				}
				ui.Spacer(c)
				if a.palette().Ghost(c, aitext.DialogSourceCollapse(), ui.Color{}).Clicked() {
					a.SourceOpen = false
				}
				if a.palette().Primary(c, locales.EditorAddToLore()).Disabled(a.held() || start == end).Clicked() {
					entry, err := Extract(a.Store, a.Session, a.SourceMessage, start, end, a.SourceCategory)
					if err == nil {
						a.SourceOpen = false
						a.notices().Did(locales.DialogSettingAdded())
						err = a.refreshLore()
						a.host.Flash(entry.ID)
					}
					a.SetError(err)
				}
			})
		})
	})
	if !a.SourceOpen {
		a.Source = nil
	}
}

// CategoryNames returns the work's configured setting category names.
func (a *Panel) CategoryNames() []string {
	var names []string
	for _, cat := range a.Store.Work().Categories {
		names = append(names, cat.Name)
	}
	return names
}

// ModelMenu populates the quick model & effort picker menu on the composer chip.
func (a *Panel) ModelMenu(m *kit.Menu, discussion workspace.Selection) {
	var with []backend.Provider
	for _, p := range a.backend().Providers() {
		if len(p.Models) > 0 {
			with = append(with, p)
		}
	}
	for _, p := range with {
		head := aitext.ChatModel()
		if len(with) > 1 {
			head = p.Name
		}
		m.Head(head)
		for _, id := range modelIDs(p) {
			on := discussion.Provider == p.ID && discussion.Model == id
			m.Item(id).On(on).Do(func() { a.SetTalk(func(s *workspace.Selection) { s.Provider, s.Model = p.ID, id }) })
		}
	}
	m.Item(aitext.ChatAiConfig()).Do(func() { a.host.OpenSettings("ai.settings") })
	m.Separator()
	m.Head(aitext.ChatEffort())
	for _, e := range a.backend().Efforts() {
		m.Item(a.backend().EffortLabel(e)).On(discussion.Effort == e).Do(func() {
			a.SetTalk(func(s *workspace.Selection) { s.Effort = e })
		})
	}
}

// SetTalk updates and saves the discussion model selection on the frame thread.
func (a *Panel) SetTalk(change func(*workspace.Selection)) {
	discussion, writing := a.host.ModelSelections()
	change(&discussion)
	err := a.host.SaveModelSelections(discussion, writing)
	if err == nil {
		a.choices = ModelChoices{TalkProvider: discussion.Provider, TalkModel: discussion.Model, TalkEffort: discussion.Effort}
	}
	a.SetError(err)
}
