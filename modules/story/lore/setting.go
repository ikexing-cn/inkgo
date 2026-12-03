package lore

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/story/storytext"
	"writer/workspace"
)

type settingBase int

const (
	baseList settingBase = iota
	baseWaiting
	baseDropped
)

// Route tracks the lore panel's navigation stack.
type Route struct {
	base    settingBase
	shown   string
	editing string
	asking  string
	change  string
	history bool
}

// Screen identifies what the lore panel currently renders.
type Screen int

const (
	screenList Screen = iota
	screenWaiting
	screenDropped
	screenEntry
	screenNewEntry
	screenEntryForm
	screenChange
	screenHistory
)

// Settle drops layers pointing to deleted entries, questions, or changes.
func (r *Route) Settle(set workspace.Setting) {
	if r.editing != "" && r.editing != "new" {
		if _, ok := set.Entry(r.editing); !ok {
			r.editing, r.asking = "", ""
		}
	}
	if q, ok := set.Entry(r.asking); r.asking != "" && (!ok || q.Place != workspace.PlaceOpen) {
		r.editing, r.asking = "", ""
	}
	shown, ok := set.Entry(r.shown)
	if !ok {
		r.shown, r.change = "", ""
	}
	if r.change != "new" && !slices.ContainsFunc(shown.Changes, func(g workspace.Change) bool { return g.ID == r.change && g.Place == workspace.PlaceBody }) {
		r.change = ""
	}
}

// Screen returns the active screen and its entry/change IDs.
func (r Route) Screen() (Screen, string, string) {
	switch {
	case r.history:
		return screenHistory, "", ""
	case r.editing == "new":
		return screenNewEntry, "", ""
	case r.editing != "":
		return screenEntryForm, r.editing, ""
	case r.shown != "" && r.change != "":
		return screenChange, r.shown, r.change
	case r.shown != "":
		return screenEntry, r.shown, ""
	case r.base == baseWaiting:
		return screenWaiting, "", ""
	case r.base == baseDropped:
		return screenDropped, "", ""
	}
	return screenList, "", ""
}

func (r Route) Entry() string          { return r.shown }
func (r Route) EditID() string         { return r.editing }
func (r Route) Question() string       { return r.asking }
func (r Route) ChangeID() string       { return r.change }
func (r Route) ShowingHistory() bool   { return r.history }
func (r Route) ShowingWaiting() bool   { return r.base == baseWaiting }
func (r *Route) OpenEntry(id string)   { r.shown = id }
func (r *Route) CloseEntry()           { r.shown, r.change = "", "" }
func (r *Route) JumpToEntry(id string) { *r = Route{shown: id} }
func (r *Route) JumpToWaiting()        { *r = Route{base: baseWaiting} }
func (r *Route) ShowWaiting()          { r.base = baseWaiting }
func (r *Route) CloseWaiting() {
	if r.base == baseWaiting {
		r.base = baseList
	}
}
func (r *Route) ShowDropped() { r.base = baseDropped }
func (r *Route) CloseDropped() {
	if r.base == baseDropped {
		r.base = baseList
	}
}
func (r *Route) ShowHistory()         { r.history = true }
func (r *Route) CloseHistory()        { r.history = false }
func (r *Route) NewEntry()            { r.editing, r.asking = "new", "" }
func (r *Route) Answer(q string)      { r.editing, r.asking = "new", q }
func (r *Route) EditEntry(id string)  { r.editing, r.asking = id, "" }
func (r *Route) CloseForm()           { r.editing, r.asking = "", "" }
func (r *Route) EditChange(id string) { r.change = id }
func (r *Route) CloseChange()         { r.change = "" }

var placeNames = map[string]func() string{
	workspace.PlaceBody:    storytext.LoreWhereBody,
	workspace.PlaceOpen:    storytext.LoreToConfirm,
	workspace.PlaceDropped: storytext.LoreDropped,
}

func settingPlaceName(place string) string {
	if say := placeNames[place]; say != nil {
		return say()
	}
	return ""
}

func (a *Panel) revise(ops ...workspace.Op) {
	_, err := a.host.Content().Revise(workspace.Revision{By: workspace.ByAuthor, Ops: ops})
	if err == nil {
		err = a.host.Refresh()
	}
	a.host.Notices().SetError(err)
}

func (a *Panel) settingPanel(c *ui.Context) {
	pal := a.host.Colors()
	pal.PaneTop(c).Children(func() {
		ui.Text(c, locales.RecordsLore()).FontSize(kit.FsControl).Margin(0, 0, 0, 10).Label("右栏设定标题")
		if open := a.ideas(); len(open) > 0 {
			ui.Textf(c, "%d", len(open)).FontSize(kit.FsNote).TextColor(pal.Faint).Padding(0, 0, 0, 4)
		}
	})
	a.body(c)
}

func (a *Panel) body(c *ui.Context) {
	if a.host.Content() == nil {
		return
	}
	d := &a.Doc
	d.Route.Settle(a.host.Content().Setting())
	switch screen, entry, _ := d.Route.Screen(); screen {
	case screenHistory:
		a.history(c)
	case screenNewEntry:
		a.entryForm(c, workspace.Entry{})
	case screenEntryForm:
		e, _ := a.host.Content().Setting().Entry(entry)
		a.entryForm(c, e)
	case screenChange:
		e, _ := a.host.Content().Setting().Entry(entry)
		a.changeForm(c, e)
	case screenEntry:
		e, _ := a.host.Content().Setting().Entry(entry)
		a.entryPage(c, e)
	case screenWaiting:
		a.ideasPage(c)
	case screenDropped:
		a.droppedList(c)
	default:
		a.settingList(c)
	}
}

func (a *Panel) bodyCount() int {
	n := 0
	for _, e := range a.host.Content().Setting().Entries {
		if e.Place == workspace.PlaceBody {
			n++
		}
	}
	return n
}

func entryName(e workspace.Entry) (name, gist string) {
	text := strings.Join(strings.Fields(e.Text), " ")
	if len(e.Names) == 0 {
		return text, ""
	}
	return kit.Clip(e.Names[0], 12), text
}

func (a *Panel) settingList(c *ui.Context) {
	d, pal := &a.Doc, a.host.Colors()
	open := a.ideas()
	waiting := map[string]bool{}
	for _, it := range open {
		waiting[it.About] = true
	}
	dropped := 0
	for _, e := range a.host.Content().Setting().Entries {
		if e.Place == workspace.PlaceDropped {
			dropped++
		}
	}
	if a.host.PaneFind(c, &d.Query, storytext.LoreSearch(), storytext.CommonNew(), func(m *kit.Menu) {
		m.Item(storytext.CheckDeleted()).Hint(kit.Count(dropped)).Do(d.Route.ShowDropped)
		m.Item(storytext.LoreLog()).Do(d.Route.ShowHistory)
		if a.host.Store() != nil {
			m.Item(locales.CmdCategories()).Do(func() { a.host.ShowPage("cats.categories") })
		}
	}) {
		d.Route.NewEntry()
		d.Text, d.Category, d.Name, d.Names = "", a.firstCategory(), "", ""
	}
	q := kit.Trim(d.Query)
	tree, here := a.host.Content().Tree(), a.here()
	o := tree.Order()
	row := func(e workspace.Entry) {
		side := changeSide(tree, o, e, here)
		e.Text, _, _ = e.Reading(o, here)
		name, gist := entryName(e)
		if q != "" {
			gist = kit.NearFind(gist, q)
		}
		b := pal.PaneRow(c.Key(e.ID), "设定-"+e.ID, name, gist, side, q, waiting[e.ID])
		if at, ok := a.host.Flashed(e.ID); ok {
			if left := flashFor - time.Since(at); left > 0 {
				b.Background(pal.Ink.Alpha(0.2 * float32(left) / float32(flashFor)))
				c.AnimationFrame()
			} else {
				a.host.ClearFlash(e.ID)
			}
		}
		if b.Clicked() {
			d.Route.OpenEntry(e.ID)
		}
	}
	pal.PaneRows(c, "setting", func() {
		if a.renamed.count > 0 {
			ui.Box(c).FillWidth().Padding(8, 0, 0, 0).Children(func() { a.renameNotice(c) })
		}
		if q != "" {
			var found []workspace.Entry
			for _, e := range a.host.Content().Setting().Entries {
				if e.Place == workspace.PlaceBody && (strings.Contains(e.Text, q) || slices.ContainsFunc(e.Names, func(n string) bool { return strings.Contains(n, q) })) {
					found = append(found, e)
				}
			}
			if len(found) == 0 {
				pal.PaneEmpty(c, locales.CommonNotFound(), "")
				return
			}
			pal.PaneGroup(c, locales.CommonFound(len(found)))
			for _, e := range found {
				row(e)
			}
			return
		}
		if len(open) > 0 && pal.PaneTodo(c, storytext.LoreToConfirm(), len(open)).Clicked() {
			d.Route.ShowWaiting()
		}
		if a.bodyCount() == 0 {
			how := storytext.LoreEmptyAi()
			if !a.aiEnabled() {
				how = storytext.LoreEmptyNoAi()
			}
			pal.PaneEmpty(c, storytext.LoreEmpty(), how)
			return
		}
		for _, cat := range a.host.Store().Work().Categories {
			first := true
			for _, e := range a.host.Content().Setting().Entries {
				if e.Place != workspace.PlaceBody || e.Category != cat.Name {
					continue
				}
				if first {
					pal.PaneGroup(c, cat.Name)
					first = false
				}
				row(e)
			}
		}
	})
}

func (a *Panel) droppedList(c *ui.Context) {
	d, pal := &a.Doc, a.host.Colors()
	if back, _ := pal.PaneBack(c, storytext.LoreAll(), ""); back {
		d.Route.CloseDropped()
	}
	pal.PaneRows(c, "dropped", func() {
		pal.PaneGroup(c, storytext.CheckDeleted())
		n := 0
		for _, e := range a.host.Content().Setting().Entries {
			if e.Place != workspace.PlaceDropped {
				continue
			}
			n++
			name, gist := entryName(e)
			if pal.PaneRow(c.Key(e.ID), "设定-"+e.ID, name, gist, "", "", false).Clicked() {
				d.Route.OpenEntry(e.ID)
			}
		}
		if n == 0 {
			pal.PaneEmpty(c, storytext.LoreNoneDropped(), "")
		}
	})
}

func (a *Panel) entryPage(c *ui.Context, e workspace.Entry) {
	d, pal := &a.Doc, a.host.Colors()
	from, act := storytext.LoreAll(), storytext.LoreDelete()
	switch e.Place {
	case workspace.PlaceDropped:
		from, act = storytext.CheckDeleted(), storytext.LoreRestore()
	case workspace.PlaceOpen:
		act = ""
	}
	back, acted := pal.PaneBack(c, from, act)
	if back {
		d.Route.CloseEntry()
	}
	if acted {
		place := workspace.PlaceDropped
		if e.Place == place {
			place = workspace.PlaceBody
		}
		a.revise(workspace.Op{Op: workspace.OpMove, Entry: e.ID, Place: place})
		d.Route.CloseEntry()
	}
	open := a.ideas()
	pal.PanePage(c, "entry-"+e.ID, func() {
		name, sub := e.Category, ""
		if len(e.Names) > 0 {
			name = e.Names[0]
			if len(e.Names) > 1 {
				sub = storytext.LoreAliasesOf(strings.Join(e.Names[1:], locales.DraftListSep()))
			}
		}
		if pal.PaneTitle(c, name, sub, storytext.CommonEdit()) {
			a.editSetting(e)
		}
		text := ui.Text(c, e.Text).FontSize(kit.FsBody).LineHeight(kit.LhLoose).Selectable().FillWidth()
		if e.Place == workspace.PlaceDropped {
			text.TextColor(pal.Theme.TextMuted)
		}
		if e.Asked != "" {
			pal.PaneNote(c, storytext.LoreAnswer(e.Asked))
		}
		if i := slices.IndexFunc(e.Sources, func(s workspace.Source) bool { return s.Chapter != "" }); i >= 0 {
			src := e.Sources[i]
			where := "“" + src.Quote + "”"
			if title, ok := a.host.ChapterTitle(src.Chapter); ok {
				where = "「" + title + "」" + where
			}
			if pal.PaneWhere(c, where, "原文-"+e.ID) {
				a.host.FindInChapter(src.Chapter, src.Quote)
			}
		}
		if e.Place != workspace.PlaceDropped {
			a.timeline(c, e)
		}
		first := true
		for _, it := range open {
			if it.About != e.ID {
				continue
			}
			pal.Hairline(c)
			if first {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					kit.Dot(c, pal.Amber, 6)
					ui.Text(c, storytext.LoreAiSuggest()).FontSize(kit.FsNote).FontWeight(600)
				})
				first = false
			}
			from := ""
			if it.Change.ID != "" {
				from = kit.FromLabel(a.host.Content().Tree(), it.Change.From)
			}
			a.idea(c, it, from)
		}
	})
}

func (a *Panel) entryForm(c *ui.Context, e workspace.Entry) {
	d, pal := &a.Doc, a.host.Colors()
	question := d.Route.Question()
	q, asked := a.host.Content().Setting().Entry(question)
	asked = asked && question != "" && e.ID == ""
	from := storytext.LoreAll()
	switch {
	case e.ID != "":
		from, _ = entryName(e)
		from = kit.Clip(from, 16)
	case asked:
		from = storytext.LoreToConfirm()
	}
	if back, _ := pal.PaneBack(c, from, ""); back {
		d.Route.CloseForm()
	}
	pal.PanePage(c, "form-"+e.ID, func() {
		content := func() {
			pal.PaneField(c, locales.ExportContent(), func() {
				in := ui.TextAreaBase(c, &d.Text).Label(locales.DialogSettingText()).FillWidth().Height(96).FontSize(kit.FsBody).LineHeight(kit.LhLoose).
					Padding(8, 10).Radius(kit.RControl).Background(pal.Canvas).Border(1, pal.Theme.Border)
				if e.ID == "" {
					in.AutoFocus()
				}
			})
		}
		name, alias := storytext.LoreName(), storytext.LoreAliases()
		if e.ID == "" {
			if asked {
				ui.Text(c, storytext.CommonAnswer()).FontSize(kit.FsGroup).FontWeight(600)
				pal.PaneNote(c, q.Text)
			} else {
				ui.Text(c, storytext.LoreNewLore()).FontSize(kit.FsGroup).FontWeight(600)
			}
			name, alias = storytext.LoreNameOptional(), storytext.LoreAliasesOptional()
			content()
		}
		pal.PaneField(c, name, func() {
			in := ui.TextInput(c, &d.Name).Label(storytext.LoreName()).FillWidth().FontSize(kit.FsBody)
			if e.ID != "" {
				in.AutoFocus()
			}
		})
		pal.PaneField(c, alias, func() {
			ui.TextInput(c, &d.Names).Label(storytext.LoreAliases()).Placeholder(storytext.LoreAliasHint()).FillWidth().FontSize(kit.FsBody)
		})
		if e.ID != "" {
			content()
		}
		pal.PaneField(c, storytext.LoreCategory(), func() {
			pal.Select(c, &d.Category, a.categoryNames()).Label(locales.DialogSettingCat()).FillWidth()
		})
		text := kit.Trim(d.Text)
		names := splitNames(d.Name + "、" + d.Names)
		kit.PaneButtons(c, func() {
			if pal.PaneButton(c, locales.CommonCancel(), false).Clicked() {
				d.Route.CloseForm()
			}
			if !pal.PaneButton(c, locales.CommonSave(), true).Disabled(text == "").Clicked() {
				return
			}
			a.host.Notices().SetError(a.SaveEdits())
			if a.host.Notices().ErrorText() == "" {
				d.Route.CloseForm()
				if len(e.Names) > 0 && len(names) > 0 {
					a.noteRename(e.Names[0], names[0])
				}
			}
		})
	})
}

func (a *Panel) history(c *ui.Context) {
	pal := a.host.Colors()
	if back, _ := pal.PaneBack(c, storytext.LoreAll(), ""); back {
		a.Doc.Route.CloseHistory()
	}
	pal.Hairline(c)
	ai := a.host.AI()
	aiOn := ai != nil && ai.Enabled()
	ui.Scroll(c.Key("history")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(10).Padding(16, 20, 20, 20).Children(func() {
			ui.Text(c, storytext.LoreLog()).FontSize(kit.FsGroup).FontWeight(600)
			shown := 0
			for n := len(a.host.Content().Setting().Revisions) - 1; n >= 0; n-- {
				r := a.host.Content().Setting().Revisions[n]
				if len(r.Ops) == 0 || r.By != workspace.ByAuthor && !aiOn {
					continue
				}
				shown++
				ui.Column(c.Key(r.ID)).FillWidth().Padding(10, 12).Gap(6).Radius(kit.RCard).Background(pal.Raised).Border(1, pal.Line).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						who := storytext.LoreWhoManual()
						if r.By != workspace.ByAuthor {
							who = locales.SettingsJobChat()
						}
						ui.Text(c, who).FontSize(kit.FsNote).FontWeight(600)
						ui.Spacer(c)
						ui.Text(c, kit.When(r.At, time.Now())).FontSize(kit.FsSmall).TextColor(pal.Faint)
					})
					for _, op := range r.Ops {
						ui.Text(c, a.DescribeOp(op)).FontSize(kit.FsNote).LineHeight(kit.LhBody).Selectable().FillWidth()
					}
					if r.By != workspace.ByAuthor && aiOn {
						if words, ok := ai.TalkTitle(r.Session); ok {
							if pal.PaneLink(c, storytext.LoreNotedIn(words), storytext.ChatViewTalk(), "讨论-"+r.ID) {
								ai.OpenTalk(r.Session)
							}
						}
					}
				})
			}
			switch {
			case shown > 0:
			case aiOn:
				pal.PaneNote(c, storytext.LoreLogEmptyAi())
			default:
				pal.PaneNote(c, storytext.LoreLogEmpty())
			}
		})
	})
}

// DescribeOp formats a setting revision operation for display in the history view.
func (a *Panel) DescribeOp(op workspace.Op) string {
	e, _ := a.host.Content().Setting().Entry(op.Entry)
	if op.Op == workspace.OpChange || op.Op == workspace.OpEditChange || op.Op == workspace.OpDropChange {
		var g workspace.Change
		if k := slices.IndexFunc(e.Changes, func(x workspace.Change) bool { return x.ID == op.Change }); k >= 0 {
			g = e.Changes[k]
		}
		from, text := cmp.Or(op.From, g.From), cmp.Or(op.Text, g.Text)
		said := shortName(e) + " · " + kit.FromLabel(a.host.Content().Tree(), from)
		switch {
		case op.Op == workspace.OpDropChange:
			return storytext.LoreChangeRemoved(shortName(e), kit.FromLabel(a.host.Content().Tree(), from))
		case op.Op == workspace.OpChange && op.Place == workspace.PlaceOpen:
			return storytext.LoreAddedWaitingChange(said, kit.Clip(text, 24))
		}
		return storytext.LoreChangeLog(shortName(e), kit.FromLabel(a.host.Content().Tree(), from), kit.Clip(text, 24))
	}
	switch op.Op {
	case workspace.OpAdd:
		return storytext.LoreAddedPlace(settingPlaceName(op.Place), op.Category, op.Text)
	case workspace.OpAnswer:
		return storytext.LoreAddedActive(op.Category, op.Text)
	case workspace.OpEdit:
		return storytext.LoreRewritten(op.Text)
	case workspace.OpName:
		if len(op.Names) == 0 {
			return storytext.LoreNamesRemoved(kit.Clip(e.Text, 24))
		}
		return storytext.LoreNamesChanged(strings.Join(op.Names, locales.DraftListSep()))
	}
	text := kit.Clip(e.Text, 24)
	if op.Place != "" {
		return storytext.LoreMovedTo(settingPlaceName(op.Place), text)
	}
	return storytext.LoreRecat(op.Category, text)
}

// SaveEdits persists the active entry or change form before leaving or disabling.
func (a *Panel) SaveEdits() error {
	if a.host == nil || a.host.Content() == nil {
		return nil
	}
	d := &a.Doc
	screen, id, _ := d.Route.Screen()
	if screen == screenChange {
		return a.saveChange()
	}
	if screen != screenNewEntry && screen != screenEntryForm {
		return nil
	}
	e, _ := a.host.Content().Setting().Entry(id)
	q, asked := a.host.Content().Setting().Entry(d.Route.Question())
	asked = asked && d.Route.Question() != "" && e.ID == ""
	text := kit.Trim(d.Text)
	if text == "" {
		return nil
	}
	names := splitNames(d.Name + "、" + d.Names)
	var ops []workspace.Op
	switch {
	case asked:
		ops = append(ops, workspace.Op{Op: workspace.OpAnswer, Entry: q.ID, Category: d.Category, Text: text, Names: names})
	case e.ID == "":
		ops = append(ops, workspace.Op{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: d.Category, Text: text, Names: names})
	default:
		if text != e.Text {
			ops = append(ops, workspace.Op{Op: workspace.OpEdit, Entry: e.ID, Text: text})
		}
		if d.Category != e.Category {
			ops = append(ops, workspace.Op{Op: workspace.OpMove, Entry: e.ID, Category: d.Category})
		}
		if !slices.Equal(names, e.Names) {
			ops = append(ops, workspace.Op{Op: workspace.OpName, Entry: e.ID, Names: names})
		}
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
	d.Route.CloseForm()
	return nil
}
