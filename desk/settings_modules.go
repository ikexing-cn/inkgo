package desk

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
)

// moduleView caches metadata and status of one registered module for the frame path.
type moduleView struct {
	adds          []string
	meta          modules.Meta
	own, active   bool
	mine          bool
	waits         []string
	starts, stops []string
	metaText      string
	waiting       string
	errors        []modules.Failure
}

type moduleData struct {
	path  string
	size  int64
	local bool
}

type moduleDataCache struct {
	page       string
	generation uint64
	completed  uint64
	rows       map[string][]moduleData
}

func (a *App) cacheModuleViews(cache *moduleViews) {
	mods := a.modules.Modules()
	cache.metas = make([]modules.Meta, 0, len(mods))
	cache.moduleViews = make(map[string]moduleView, len(mods))
	for _, mod := range mods {
		meta := mod.Meta()
		cache.metas = append(cache.metas, meta)
		_, mine := a.modules.BookOverride(meta.ID)
		own := a.modules.Own(meta.ID)
		active := a.modules.Enabled(meta.ID)
		v := moduleView{
			meta:   meta,
			own:    own,
			active: active,
			mine:   mine,
			starts: a.modules.Starts(meta.ID),
			stops:  a.modules.Stops(meta.ID),
			errors: a.modules.Errors(meta.ID),
		}
		if v.own {
			for _, dep := range meta.Requires {
				if !a.modules.Enabled(dep) {
					v.waits = append(v.waits, dep)
				}
			}
		}
		cache.moduleViews[meta.ID] = v
		cache.overviewIDs = append(cache.overviewIDs, meta.ID)
	}
}

func (v moduleView) name() string {
	if v.meta.Name != nil {
		return v.meta.Name()
	}
	return v.meta.ID
}

func (a *App) moduleNames(ids []string) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, a.modViews.moduleViews[id].name())
	}
	return strings.Join(names, locales.ModListSep())
}

func (a *App) cacheModuleNotes() {
	for id, v := range a.modViews.moduleViews {
		var meta []string
		if len(v.meta.Requires) > 0 {
			meta = append(meta, locales.ModNeeds(a.moduleNames(v.meta.Requires)))
		}
		if v.mine {
			text := locales.ModBookOff()
			if v.own {
				text = locales.ModBookOn()
			}
			meta = append(meta, text)
		}
		v.adds = a.moduleAdds(id)
		v.metaText = strings.Join(meta, " · ")
		if len(v.waits) > 0 {
			v.waiting = locales.ModWaiting(a.moduleNames(v.waits))
		}
		a.modViews.moduleViews[id] = v
	}
}

func (a *App) moduleAdds(id string) []string {
	var groups []struct {
		word  string
		names []string
	}
	add := func(word, name string) {
		if word == "" {
			return
		}
		for n := range groups {
			if groups[n].word == word {
				if name != "" {
					groups[n].names = append(groups[n].names, name)
				}
				return
			}
		}
		row := struct {
			word  string
			names []string
		}{word: word}
		if name != "" {
			row.names = []string{name}
		}
		groups = append(groups, row)
	}
	for _, p := range a.modViews.pages {
		if p.owner == id && p.value.Title != nil {
			add("page", p.value.Title())
		}
	}
	for _, p := range a.modViews.panes {
		if p.owner == id && p.value.Title != nil {
			add("pane", p.value.Title())
		}
	}
	for _, c := range a.modViews.commands {
		if c.owner == id {
			for _, place := range c.value.Places() {
				add(place, "")
			}
		}
	}
	rows := make([]string, 0, len(groups))
	for _, g := range groups {
		rows = append(rows, locales.ModAdds(g.word, strings.Join(g.names, locales.ModListSep())))
	}
	return rows
}

func (a *App) modulePrefTitle(c *ui.Context) {
	if a.settings.tab != "extensions" || a.settings.ext == "" {
		ui.Text(c, a.prefTitle(a.settings.tab)).FontSize(kit.FsDialog).FontWeight(700)
		return
	}
	v := a.modViews.moduleViews[a.settings.ext]
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		b := ui.ButtonBase(c).Label("扩展总览").KeepFocus()
		fg := a.pal.Theme.TextMuted
		if b.Hovered() {
			fg = a.pal.Theme.Text
		}
		b.Children(func() {
			ui.Text(c, locales.SettingsTabExtensions()).FontSize(kit.FsDialog).FontWeight(400).TextColor(fg)
		})
		ui.Text(c, "›").FontSize(kit.FsDialog).FontWeight(400).TextColor(a.pal.Faint).Margin(0, 8)
		ui.Text(c, v.name()).FontSize(kit.FsDialog).FontWeight(700)
		if b.Clicked() {
			a.settings.ext = ""
			a.closeModuleMenu()
		}
	})
}

func (a *App) moduleOverview(c *ui.Context) {
	if a.modData.page != "" {
		a.modData.page = ""
		a.modData.generation++
	}
	ids := a.modViews.overviewIDs
	if len(ids) == 0 {
		return
	}
	ui.Column(c).FillWidth().Border(1, a.pal.Line).Radius(kit.RCard).Clip().Children(func() {
		for i := 0; i < len(ids); i += 2 {
			if i > 0 {
				a.pal.Hairline(c)
			}
			ui.Row(c).FillWidth().Children(func() {
				a.moduleCell(c, ids[i])
				ui.Box(c).Width(1).FillHeight().Background(a.pal.Line)
				if i+1 < len(ids) {
					a.moduleCell(c, ids[i+1])
				} else {
					moduleCellBox(ui.Box(c))
				}
			})
		}
	})
}

func moduleCellBox(e ui.Element) ui.Element {
	return e.Grow(1).Basis(0).Height(kit.HRow).Padding(4, 12, 4, 14)
}

func (a *App) moduleCell(c *ui.Context, id string) {
	v := a.modViews.moduleViews[id]
	b := ui.ButtonBase(c).Row().Gap(8).AlignItems(ui.Center).Label("扩展-" + id)
	moduleCellBox(b)
	if b.Hovered() {
		b.Background(a.pal.Theme.SurfaceHover)
	}
	kit.PressRow(c, b)
	b.Children(func() {
		fg := a.pal.Theme.Text
		if !v.active {
			fg = a.pal.Theme.TextMuted
		}
		ui.Text(c, v.name()).FontSize(kit.FsBody).TextColor(fg).Grow(1).Shrink(1).SingleLine()
		if !v.active {
			ui.Text(c, locales.ModOff()).FontSize(kit.FsNote).TextColor(a.pal.Faint)
		}
		kit.Glyph(c, kit.IcChevron, kit.IconXs, a.pal.Faint)
	})
	if b.Clicked() {
		a.settings.ext = id
	}
}

func (a *App) moduleDetailSection(c *ui.Context, id string) {
	v, ok := a.modViews.moduleViews[id]
	if !ok {
		return
	}
	ui.Column(c).FillWidth().Gap(14).Padding(16, 0).Children(func() {
		a.moduleHead(c, v)
		if !v.active {
			return
		}
		var matching []ownedSection
		for _, item := range a.modViews.sections {
			if item.owner == id && item.value.PageKey == "" && (!item.value.Work || a.Store != nil) {
				matching = append(matching, item)
			}
		}
		if len(matching) == 0 {
			return
		}
		ui.Column(c).FillWidth().Gap(10).Margin(0, 0, 0, kit.TickIndent).Children(func() {
			for _, item := range matching {
				var err error
				body := ui.Column(c).FillWidth().Gap(10)
				body.Children(func() {
					err = a.modules.Guard(item.owner, "settings."+item.value.ID, func() {
						if item.value.Draw != nil {
							item.value.Draw(c)
						}
					})
				})
				body.Hidden(err != nil)
			}
		})
	})
	if a.settings.tab == "extensions" && a.settings.ext == id {
		a.moduleLedger(c, v)
	}
}

func (a *App) moduleHead(c *ui.Context, v moduleView) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		on := v.own
		b := ui.Checkbox(c, &on, v.name()).FontSize(kit.FsGroup).FontWeight(600).Label("扩展开关-" + v.meta.ID)
		if len(v.waits) > 0 {
			b.Opacity(kit.OpacityDisabled)
		}
		if b.Changed() {
			a.flipModule(v.meta.ID, on, v.mine)
		}
		note := func(text string, color ui.Color) {
			ui.Text(c, text).FontSize(kit.FsNote).TextColor(color).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
		}
		if v.meta.Desc != nil {
			note(v.meta.Desc(), a.pal.Theme.TextMuted)
		}
		if !v.own && v.meta.OffNote != nil {
			note(v.meta.OffNote(), a.pal.Theme.TextMuted)
		}
		if v.metaText != "" {
			note(v.metaText, a.pal.Faint)
		}
		if v.waiting != "" {
			note(v.waiting, a.pal.Amber)
		}
		if a.Store != nil && v.meta.BookSwitch {
			a.moduleMore(c, v)
		}
	})
}

func (a *App) moduleMore(c *ui.Context, v moduleView) {
	key := "ext-more-" + v.meta.ID
	more := kit.IconButton(c, kit.IcMore, key, ui.Color{}).Tooltip(locales.CommonMoreActions()).Absolute().Top(-4).Right(0)
	a.menu.DropMenu(c, a.pal, more, key, func(panel ui.Element) {
		panel.AttachTo(more, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(4, 0, 0, 0)
	}, func(m *kit.Menu) {
		if v.mine {
			m.Item(locales.ModFollowLocal()).Do(func() { a.warn(a.modules.ClearBook(v.meta.ID)); a.syncModules() })
		} else {
			label := locales.ModBookOnlyOn()
			if v.own {
				label = locales.ModBookOnlyOff()
			}
			m.Item(label).Do(func() { a.flipModule(v.meta.ID, !v.own, true) })
		}
	})
}

func (a *App) closeModuleMenu() {
	if strings.HasPrefix(a.menu.Owner, "ext-more-") {
		a.menu = kit.MenuState{}
	}
}

func (a *App) flipModule(id string, on, book bool) {
	if id == "ai" {
		a.settings.askAI = true
		return
	}
	a.syncModules()
	v := a.modViews.moduleViews[id]
	also := v.stops
	if on {
		also = v.starts
	}
	if len(also) > 0 {
		a.settings.askExt, a.settings.flip, a.settings.flipOn, a.settings.flipBook = true, id, on, book
		return
	}
	a.setModule(id, on, book)
}

func (a *App) setModule(id string, on, book bool) {
	if book {
		a.warn(a.modules.SetBook(id, on))
	} else {
		a.warn(a.modules.Set(id, on))
	}
	a.syncModules()
}

func (a *App) askModule(c *ui.Context) {
	if !a.settings.askExt {
		return
	}
	id, on, book := a.settings.flip, a.settings.flipOn, a.settings.flipBook
	v := a.modViews.moduleViews[id]
	also := v.stops
	title, about, verb := locales.ModAskOffTitle(v.name()), locales.ModAskOffAbout(a.moduleNames(also)), locales.ModTurnOff()
	if on {
		also = v.starts
		title, about, verb = locales.ModAskOnTitle(v.name()), locales.ModAskOnAbout(a.moduleNames(also)), locales.ModTurnOn()
		if book {
			var globals []string
			for _, dep := range also {
				if !a.modViews.moduleViews[dep].meta.BookSwitch {
					globals = append(globals, dep)
				}
			}
			if len(globals) > 0 {
				about += "\n\n" + locales.ModAskLibraryLocal(a.moduleNames(globals))
			}
		}
	}
	turn := false
	a.pal.Modal(c, &a.settings.askExt, func() {
		ui.Column(c).Width(kit.DialogAsk).Padding(kit.DialogPad).Gap(16).Children(func() {
			a.pal.DialogHead(c, title, about)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if a.pal.Secondary(c, locales.CommonCancel()).Clicked() {
					a.settings.askExt = false
				}
				if a.pal.Primary(c, verb).Label("扩展确认开关").Clicked() {
					turn = true
				}
			})
		})
	})
	if turn {
		a.settings.askExt = false
		a.setModule(id, on, book)
	}
	if !a.settings.askExt {
		a.settings.flip = ""
	}
}

// measureModuleData runs only in a background job worker and never follows symlinks.
func measureModuleData(path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return 0, false
	}
	var size int64
	err = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	return size, err == nil
}

func (a *App) refreshModuleData(c *ui.Context, id string) {
	cache := &a.modData
	page := id + "\x00" + a.modules.Book().Dir
	if cache.page == page {
		return
	}
	cache.page = page
	cache.generation++
	generation := cache.generation
	if cache.rows == nil {
		cache.rows = map[string][]moduleData{}
	}
	reg := a.modules
	store := a.Store
	(deskHost{a}).StartJob(c.Services(), func(context.Context) func() {
		book, local := reg.DataPaths(id)
		var rows []moduleData
		if size, ok := measureModuleData(book); ok {
			rows = append(rows, moduleData{"ext/" + id, size, false})
		}
		localSize, hasLocal := measureModuleData(local)
		if store != nil {
			localBook, _ := store.LocalExtDir(id)
			if localBook != local {
				if size, ok := measureModuleData(localBook); ok {
					localSize += size
					hasLocal = true
				}
			}
		}
		if hasLocal {
			rows = append(rows, moduleData{"ext/" + id, localSize, true})
		}
		return func() {
			if a.modData.generation == generation {
				a.modData.rows[page] = rows
				a.modData.completed = generation
			}
		}
	})
}

func (a *App) moduleLedger(c *ui.Context, v moduleView) {
	a.refreshModuleData(c, v.meta.ID)
	part := func(title string, has bool, draw func()) {
		if !has {
			return
		}
		ui.Column(c).FillWidth().Gap(4).Margin(0, 0, 0, kit.TickIndent).Padding(0, 0, 14, 0).Children(func() {
			ui.Text(c, title).FontSize(kit.FsBody).FontWeight(500)
			draw()
		})
	}
	note := func(s string, color ui.Color) {
		ui.Text(c, s).FontSize(kit.FsNote).TextColor(color).LineHeight(kit.LhBody)
	}
	part(locales.ModLedgerAdds(), len(v.adds) > 0, func() {
		for _, row := range v.adds {
			note(row, a.pal.Theme.TextMuted)
		}
	})
	rows := a.modData.rows[a.modData.page]
	part(locales.ModLedgerData(), len(rows) > 0, func() {
		for _, r := range rows {
			size := fmt.Sprintf("%.1f KB", float64(r.size)/1024)
			text := locales.ModDataBook(r.path, size)
			if r.local {
				text = locales.ModDataLocal(r.path, size)
			}
			note(text, a.pal.Theme.TextMuted)
		}
	})
	part(locales.ModLedgerErrors(), len(v.errors) > 0, func() {
		for n := len(v.errors) - 1; n >= 0; n-- {
			e := v.errors[n]
			where := e.Stage
			if e.Op != "" {
				where += " · " + e.Op
			}
			note(locales.ModErrorRow(kit.When(e.At, time.Now()), where, e.Err.Error()), a.pal.Theme.TextMuted)
		}
	})
}
