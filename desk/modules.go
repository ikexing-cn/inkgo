package desk

import (
	"cmp"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/shelf"
	"writer/workspace"
)

type moduleFailedError struct {
	name func() string
	err  error
}

func (e moduleFailedError) Error() string { return locales.ExtFailed(e.name(), e.err.Error()) }

func (e moduleFailedError) Unwrap() error { return e.err }

type moduleNotices struct {
	mu         sync.Mutex
	invalidate func()
	errors     []error
}

func (a *App) moduleError(err error) {
	if err == nil {
		return
	}
	n := &a.modNotices
	n.mu.Lock()
	n.errors = append(n.errors, err)
	invalidate := n.invalidate
	n.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

func (a *App) moduleFrame(c *ui.Context) {
	n := &a.modNotices
	n.mu.Lock()
	sv := c.Services()
	n.invalidate = sv.Invalidate
	n.mu.Unlock()
	n.mu.Lock()
	errors := n.errors
	n.errors = nil
	n.mu.Unlock()
	for _, err := range errors {
		a.status.SetError(err)
	}
	a.syncModules()
}

func (a *App) initModules(mods []modules.Module) {
	root := ""
	if a.configFile != "" {
		root = filepath.Dir(a.configFile)
	}
	a.modStore = newModuleStore(a, a.moduleError)
	names := map[string]func() string{}
	for _, mod := range mods {
		meta := mod.Meta()
		name := meta.Name
		if name == nil {
			id := meta.ID
			name = func() string { return id }
		}
		names[meta.ID] = name
	}
	reg, err := modules.NewRegistry(modules.RegistryOptions{
		LocalRoot: root,
		BookDir:   workspace.ExtDir,
		Switches:  a.modStore,
		OnFailure: func(id string, f modules.Failure) {
			name := names[id]
			if name == nil {
				name = func() string { return id }
			}
			a.moduleError(moduleFailedError{name: name, err: f.Err})
		},
	}, deskHost{a}, mods...)
	if err != nil {
		panic(err)
	}
	a.modules = reg
	a.syncModules()
}

type ownedCommand struct {
	owner string
	id    string
	cmd   *command
	menu  modules.MenuPosition
	value modules.Command
}

type ownedPage struct {
	owner string
	value modules.Page
}

type ownedPane struct {
	owner string
	value modules.PaneTab
}

type ownedOverlay struct {
	owner string
	value modules.Overlay
}

type ownedDraw struct {
	owner string
	value modules.DrawItem
}

type ownedSection struct {
	owner string
	value modules.SettingsSection
}

type ownedDetail struct {
	owner string
	value modules.SettingsDetail
}

type ownedTool struct {
	owner string
	value modules.Tool
}

type ownedSelectionMenu struct {
	owner string
	value modules.SelectionMenu
}

type ownedSelectionButton struct {
	owner string
	value modules.SelectionButton
}

type ownedWritingKey struct {
	owner string
	value modules.WritingKey
}

type ownedNameProvider struct {
	owner string
	fn    modules.NameProvider
}

type ownedProseMarks struct {
	owner string
	value *modules.ProseMarkProvider
}

type ownedPending struct {
	owner string
	value modules.PendingContributor
}

type ownedActivity struct {
	owner    string
	activity modules.Activity
}

type ownedHooks struct {
	owner string
	value modules.LifecycleHooks
}

type ownedErrorTranslator struct {
	owner string
	value modules.ErrorTranslator
}

// moduleViews caches derived contributor tables until registry state or locale changes.
type moduleViews struct {
	ready          bool
	version        uint64
	changes        uint64
	localeRevision uint64

	metas       []modules.Meta
	moduleViews map[string]moduleView
	overviewIDs []string

	commands []*ownedCommand
	list     []*command
	help     []*helpRow
	system   []*ownedCommand
	view     []*ownedCommand
	file     []*ownedCommand
	edit     []*ownedCommand

	pages   []ownedPage
	panes   []ownedPane
	beside  []ownedDraw
	overlay []ownedOverlay

	settingsPages []struct {
		owner string
		value modules.SettingsPage
	}
	sections     []ownedSection
	details      []ownedDetail
	settingsTabs map[string]string
	pageOwners   map[string][]string

	beforeEditor     []ownedDraw
	beforeProse      []ownedDraw
	chapterHead      []ownedDraw
	proseOverlays    []ownedDraw
	toolHints        []ownedDraw
	tools            []ownedTool
	writingKeys      []ownedWritingKey
	selectionButtons []ownedSelectionButton
	selectionMenus   []ownedSelectionMenu
	decorations      []ownedProseMarks
	completions      []ownedNameProvider
	prediction       *modules.PredictionProvider

	footer      []ownedDraw
	proseFooter []ownedDraw
	titleItems  []ownedDraw
	wordSuffix  []struct {
		owner string
		value *modules.CountSuffix
	}
	wordPopovers []struct {
		owner string
		value modules.FooterContributor
	}

	pending []ownedPending
	hooks   []ownedHooks
	acts    []ownedActivity
	errTx   []ownedErrorTranslator
	editors []struct {
		owner string
		value modules.EditorContributor
	}
}

func (a *App) syncModules() {
	if a.modules == nil {
		return
	}
	aiAPI := a.modules.AI()
	aiOn := aiAPI != nil && aiAPI.Enabled()
	if a.aiWasOn != aiOn {
		a.aiWasOn = aiOn
		a.applyAI(aiOn)
	}
	changes := a.modules.Changes()
	revision := a.localeRevision.Load()
	if a.modViews.ready && a.modViews.changes == changes && a.modViews.localeRevision == revision {
		return
	}

	cache := moduleViews{
		ready:          true,
		version:        a.modViews.version + 1,
		changes:        changes,
		localeRevision: revision,
		settingsTabs: map[string]string{},
		pageOwners:   map[string][]string{},
	}

	a.cacheModuleViews(&cache)

	for _, mod := range a.modules.Modules() {
		id := mod.Meta().ID
		if !a.modules.Enabled(id) {
			if sc, ok := mod.(modules.SettingsContributor); ok {
				var pages []modules.SettingsPage
				if a.modules.Guard(id, "settings_pages", func() { pages = sc.SettingsPages() }) == nil {
					for _, p := range pages {
						cache.settingsPages = append(cache.settingsPages, struct {
							owner string
							value modules.SettingsPage
						}{owner: id, value: p})
					}
				}
			}
			continue
		}
		if cc, ok := mod.(modules.CommandContributor); ok {
			var cmds []modules.Command
			if a.modules.Guard(id, "commands", func() { cmds = cc.Commands() }) == nil {
				for _, c := range cmds {
					cache.commands = append(cache.commands, a.buildModuleCommand(id, c))
				}
			}
		}
		if pc, ok := mod.(modules.PageContributor); ok {
			var pages []modules.Page
			if a.modules.Guard(id, "pages", func() { pages = pc.Pages() }) == nil {
				for _, p := range pages {
					cache.pages = append(cache.pages, ownedPage{owner: id, value: p})
				}
			}
		}
		if pc, ok := mod.(modules.PaneContributor); ok {
			var tabs []modules.PaneTab
			if a.modules.Guard(id, "pane_tabs", func() { tabs = pc.PaneTabs() }) == nil {
				for _, t := range tabs {
					cache.panes = append(cache.panes, ownedPane{owner: id, value: t})
				}
			}
			var beside []modules.DrawItem
			if a.modules.Guard(id, "beside", func() { beside = pc.BesideItems() }) == nil {
				for _, b := range beside {
					cache.beside = append(cache.beside, ownedDraw{owner: id, value: b})
				}
			}
		}
		if oc, ok := mod.(modules.OverlayContributor); ok {
			var overlays []modules.Overlay
			if a.modules.Guard(id, "overlays", func() { overlays = oc.Overlays() }) == nil {
				for _, o := range overlays {
					cache.overlay = append(cache.overlay, ownedOverlay{owner: id, value: o})
				}
			}
		}
		if sc, ok := mod.(modules.SettingsContributor); ok {
			var pages []modules.SettingsPage
			if a.modules.Guard(id, "settings_pages", func() { pages = sc.SettingsPages() }) == nil {
				for _, p := range pages {
					cache.settingsPages = append(cache.settingsPages, struct {
						owner string
						value modules.SettingsPage
					}{owner: id, value: p})
				}
			}
			var sections []modules.SettingsSection
			if a.modules.Guard(id, "settings_sections", func() { sections = sc.SettingsSections() }) == nil {
				for _, s := range sections {
					cache.sections = append(cache.sections, ownedSection{owner: id, value: s})
				}
			}
			var details []modules.SettingsDetail
			if a.modules.Guard(id, "settings_details", func() { details = sc.SettingsDetails() }) == nil {
				for _, d := range details {
					cache.details = append(cache.details, ownedDetail{owner: id, value: d})
				}
			}
		}
		if ec, ok := mod.(modules.EditorContributor); ok {
			a.collectEditor(&cache, id, ec)
		}
		if fc, ok := mod.(modules.FooterContributor); ok {
			a.collectFooter(&cache, id, fc)
		}
		if pc, ok := mod.(modules.PendingContributor); ok {
			cache.pending = append(cache.pending, ownedPending{owner: id, value: pc})
		}
		if lh, ok := mod.(modules.LifecycleHooks); ok {
			cache.hooks = append(cache.hooks, ownedHooks{owner: id, value: lh})
			var acts []modules.Activity
			if a.modules.Guard(id, "activities", func() { acts = lh.Activities() }) == nil {
				for _, act := range acts {
					cache.acts = append(cache.acts, ownedActivity{owner: id, activity: act})
				}
			}
		}
		if et, ok := mod.(modules.ErrorTranslator); ok {
			cache.errTx = append(cache.errTx, ownedErrorTranslator{owner: id, value: et})
		}
	}

	slices.SortStableFunc(cache.tools, func(x, y ownedTool) int { return cmp.Compare(x.value.Order, y.value.Order) })
	slices.SortStableFunc(cache.selectionMenus, func(x, y ownedSelectionMenu) int { return cmp.Compare(x.value.Order, y.value.Order) })

	a.resolveCommands(&cache)
	a.mergeModulePages(&cache)
	a.mergeModulePaneTabs(&cache)
	a.mergeModuleSettings(&cache)

	a.modViews = cache
	a.cacheModuleNotes()
}

func (a *App) collectEditor(cache *moduleViews, id string, ec modules.EditorContributor) {
	cache.editors = append(cache.editors, struct {
		owner string
		value modules.EditorContributor
	}{owner: id, value: ec})
	cache.beforeEditor = append(cache.beforeEditor, ownedDraw{owner: id, value: modules.DrawItem{ID: id + ".before_editor", Draw: ec.BeforeEditor}})
	cache.beforeProse = append(cache.beforeProse, ownedDraw{owner: id, value: modules.DrawItem{ID: id + ".before_prose", Draw: ec.BeforeProse}})
	cache.chapterHead = append(cache.chapterHead, ownedDraw{owner: id, value: modules.DrawItem{ID: id + ".chapter_head", Draw: ec.ChapterHead}})
	cache.proseOverlays = append(cache.proseOverlays, ownedDraw{owner: id, value: modules.DrawItem{ID: id + ".prose_overlays", Draw: ec.ProseOverlays}})
	cache.toolHints = append(cache.toolHints, ownedDraw{owner: id, value: modules.DrawItem{ID: id + ".tool_hints", Draw: ec.ToolHints}})

	var tools []modules.Tool
	if a.modules.Guard(id, "tools", func() { tools = ec.Tools() }) == nil {
		for _, t := range tools {
			cache.tools = append(cache.tools, ownedTool{owner: id, value: t})
		}
	}
	var keys []modules.WritingKey
	if a.modules.Guard(id, "writing_keys", func() { keys = ec.WritingKeys() }) == nil {
		for _, k := range keys {
			cache.writingKeys = append(cache.writingKeys, ownedWritingKey{owner: id, value: k})
		}
	}
	var buttons []modules.SelectionButton
	if a.modules.Guard(id, "selection_buttons", func() { buttons = ec.SelectionButtons() }) == nil {
		for _, b := range buttons {
			cache.selectionButtons = append(cache.selectionButtons, ownedSelectionButton{owner: id, value: b})
		}
	}
	var dec *modules.ProseMarkProvider
	if a.modules.Guard(id, "decorations", func() { dec = ec.Decorations() }) == nil && dec != nil {
		cache.decorations = append(cache.decorations, ownedProseMarks{owner: id, value: dec})
	}
	var comp modules.NameProvider
	if a.modules.Guard(id, "completions", func() { comp = ec.Completions() }) == nil && comp != nil {
		cache.completions = append(cache.completions, ownedNameProvider{owner: id, fn: comp})
	}
	var pred *modules.PredictionProvider
	if a.modules.Guard(id, "prediction", func() { pred = ec.Prediction() }) == nil && pred != nil && cache.prediction == nil {
		cache.prediction = pred
	}
}

func (a *App) collectFooter(cache *moduleViews, id string, fc modules.FooterContributor) {
	var items []modules.DrawItem
	if a.modules.Guard(id, "footer_items", func() { items = fc.FooterItems() }) == nil {
		for _, it := range items {
			if it.Placement == "prose" {
				cache.proseFooter = append(cache.proseFooter, ownedDraw{owner: id, value: it})
			} else {
				cache.footer = append(cache.footer, ownedDraw{owner: id, value: it})
			}
		}
	}
	var titles []modules.DrawItem
	if a.modules.Guard(id, "title_items", func() { titles = fc.TitleItems() }) == nil {
		for _, it := range titles {
			cache.titleItems = append(cache.titleItems, ownedDraw{owner: id, value: it})
		}
	}
	var suffix *modules.CountSuffix
	if a.modules.Guard(id, "word_suffix", func() { suffix = fc.WordSuffix() }) == nil && suffix != nil {
		cache.wordSuffix = append(cache.wordSuffix, struct {
			owner string
			value *modules.CountSuffix
		}{owner: id, value: suffix})
		cache.wordPopovers = append(cache.wordPopovers, struct {
			owner string
			value modules.FooterContributor
		}{owner: id, value: fc})
	}
}

func (a *App) buildModuleCommand(owner string, value modules.Command) *ownedCommand {
	sysMenu := value.Menu.Menu == modules.MenuView || value.Menu.Menu == modules.MenuFile || value.Menu.Menu == modules.MenuEdit
	cmd := &command{
		label:      value.Name,
		key:        value.Key,
		mods:       value.Mods,
		macKey:     value.MacKey,
		macMods:    value.MacMods,
		onMac:      value.OnMac,
		page:       pageAny,
		by:         byDesk,
		systemMenu: sysMenu,
		presentNow: value.Present,
	}
	if value.Hint != nil {
		hint := value.Hint
		cmd.hint = func(*App) string {
			var out string
			_ = a.modules.Guard(owner, "command.hint/"+value.ID, func() { out = hint() })
			return out
		}
	}
	cmd.can = func(*App) bool {
		if value.Can == nil {
			return true
		}
		var ok bool
		if err := a.modules.Guard(owner, "command.can/"+value.ID, func() { ok = value.Can() }); err != nil {
			return false
		}
		return ok
	}
	cmd.when = cmd.can
	cmd.run = func(*App) {
		if value.Run != nil {
			_ = a.modules.Guard(owner, "command.run/"+value.ID, value.Run)
		}
	}
	id := value.ID
	if id == "" {
		id = owner + ".command"
	}
	return &ownedCommand{owner: owner, id: id, cmd: cmd, menu: value.Menu, value: value}
}

func (a *App) resolveCommands(cache *moduleViews) {
	type keySlot struct {
		mac     bool
		binding string
	}
	type claimEntry struct {
		owner      string
		cmd        *command
		ownerName  func() string
		otherNames []func() string
	}
	claims := map[keySlot]*claimEntry{}
	registerKey := func(cmd *command, owner string, ownerName func() string) {
		cmd.keyLost = false
		cmd.clash = nil
		b := modules.Command{Key: cmd.key, Mods: cmd.mods, MacKey: cmd.macKey, MacMods: cmd.macMods, OnMac: cmd.onMac}.ShortcutBindings()
		for macIdx, bind := range b {
			if bind == "" {
				continue
			}
			mac := macIdx == 1
			if mac != onMacOS {
				continue
			}
			slot := keySlot{mac: mac, binding: bind}
			if existing := claims[slot]; existing != nil {
				cmd.keyLost = true
				if existing.owner != owner {
					existing.otherNames = append(existing.otherNames, ownerName)
					winnerName := existing.ownerName
					others := existing.otherNames
					existing.cmd.clash = func() string {
						names := make([]string, 0, len(others))
						for _, fn := range others {
							names = append(names, fn())
						}
						return locales.KeysConflict(strings.Join(names, locales.ModListSep()), winnerName())
					}
				}
			} else {
				claims[slot] = &claimEntry{owner: owner, cmd: cmd, ownerName: ownerName}
			}
		}
	}

	for _, cmd := range baseCommands() {
		if cmd != cmdTake || a.hasEntries() {
			cache.list = append(cache.list, cmd)
		}
		registerKey(cmd, "host", cmd.label)
	}
	cache.help = append(cache.help, baseCommandHelp()...)
	for _, row := range systemCommandRows() {
		cache.system = append(cache.system, &ownedCommand{id: row.id, cmd: row.cmd})
	}
	for _, c := range cache.commands {
		ownerName := func() string { return c.owner }
		if v, ok := cache.moduleViews[c.owner]; ok {
			view := v
			ownerName = view.name
		}
		registerKey(c.cmd, c.owner, ownerName)
		cache.list = append(cache.list, c.cmd)
		if c.cmd.key != 0 || c.cmd.macKey != 0 {
			row := &helpRow{id: c.id, group: locales.HelpGroupGlobal, does: c.cmd.label, cmds: []*command{c.cmd}}
			if c.value.HelpGroup != nil {
				row.group = c.value.HelpGroup
			}
			if c.value.HelpText != nil {
				row.does = c.value.HelpText
			}
			at := len(cache.help)
			if c.value.HelpAfter != "" {
				for i, h := range cache.help {
					if h.id == c.value.HelpAfter {
						at = i + 1
					}
				}
			}
			if c.value.HelpBefore != "" {
				for i, h := range cache.help {
					if h.id == c.value.HelpBefore {
						at = i
						break
					}
				}
			}
			cache.help = slices.Insert(cache.help, at, row)
		}
		if c.menu.Menu == modules.MenuView || c.menu.Menu == modules.MenuFile || c.menu.Menu == modules.MenuEdit {
			cache.system = append(cache.system, c)
		}
	}
	cache.edit = orderMenuCommands(modules.MenuEdit, editCommandRows(), cache.commands)
	cache.file = orderMenuCommands(modules.MenuFile, fileCommandRows(), cache.commands)
	cache.view = orderMenuCommands(modules.MenuView, viewCommandRows(), cache.commands)
}

func editCommandRows() []*ownedCommand {
	return []*ownedCommand{
		{id: "undo", cmd: cmdUndo},
		{id: "redo", cmd: cmdRedo},
		{id: "edit-find-separator"},
		{id: "find", cmd: cmdFind},
		{id: "rename", cmd: cmdRename},
	}
}

func fileCommandRows() []*ownedCommand {
	return []*ownedCommand{
		{id: "new-chapter", cmd: cmdNewChapter},
		{id: "new-folder", cmd: cmdNewFolder},
		{id: "file-save-separator"},
		{id: "save", cmd: cmdSave},
		{id: "export", cmd: cmdExport, menu: modules.MenuPosition{After: "snaps.open"}},
		{id: "file-organize-separator"},
		{id: "categories", cmd: cmdCategories},
		{id: "trash", cmd: cmdTrash},
	}
}

func orderMenuCommands(menu modules.Menu, base, pending []*ownedCommand) []*ownedCommand {
	rows := make([]*ownedCommand, 0, len(base)+len(pending))
	for i, r := range base {
		cp := *r
		cp.menu.Order = (i + 1) * 10
		rows = append(rows, &cp)
	}
	for _, c := range pending {
		if c.menu.Menu == menu {
			rows = append(rows, c)
		}
	}
	slices.SortStableFunc(rows, func(a, b *ownedCommand) int { return cmp.Compare(a.menu.Order, b.menu.Order) })
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.id] = true
	}
	var out []*ownedCommand
	seen := map[string]bool{}
	var emit func(*ownedCommand)
	emit = func(r *ownedCommand) {
		if seen[r.id] {
			return
		}
		seen[r.id] = true
		out = append(out, r)
		for _, c := range rows {
			if c.menu.After == r.id {
				emit(c)
			}
		}
	}
	for _, r := range rows {
		if r.menu.After == "" || !ids[r.menu.After] {
			emit(r)
		}
	}
	for _, r := range rows {
		emit(r)
	}
	return out
}

func (a *App) mergeModulePages(cache *moduleViews) {
	if a.pageIDs == nil {
		a.pageIDs = map[string]page{"cats.categories": pageCategories, "talk.page": pageTalk, "host.write": pageWrite, "check.check": pageCheck, "outline.outline": pagePlan}
	}
	for i := range a.pages {
		if i == int(pageTalk) || i == int(pagePlan) || i == int(pageCheck) || i > int(pageCategories) {
			a.pages[i].visible = func() bool { return false }
		}
	}
	a.pageOrder = []page{pageWrite}
	for _, item := range cache.pages {
		p := item.value
		owner := item.owner
		id, ok := a.pageIDs[p.ID]
		if !ok {
			id = page(len(a.pages))
			a.pageIDs[p.ID] = id
			a.pages = append(a.pages, pageView{})
		}
		guardBool := func(op string, fn func() bool, fallback bool) func() bool {
			return func() bool {
				v := fallback
				err := a.modules.Guard(owner, p.ID+"."+op, func() {
					if fn != nil {
						v = fn()
					}
				})
				return err == nil && v
			}
		}
		view := pageView{
			tabEntry: tabEntry[page]{
				id: id,
				ai: p.AI,
				name: func() string {
					var title string
					_ = a.modules.Guard(owner, p.ID+".title", func() {
						if p.Title != nil {
							title = p.Title()
						}
					})
					return title
				},
				count: func() int {
					n := 0
					_ = a.modules.Guard(owner, p.ID+".count", func() {
						if p.Count != nil {
							n = p.Count()
						}
					})
					return n
				},
				icon:    p.Icon,
				label:   p.Label,
				order:   p.Order,
				visible: guardBool("available", p.Available, true),
			},
			enter: func() {
				if p.Enter != nil {
					_ = a.modules.Guard(owner, p.ID+".enter", p.Enter)
				}
			},
			leave: func() {
				if p.Leave != nil {
					_ = a.modules.Guard(owner, p.ID+".leave", p.Leave)
				}
			},
			view: func(c *ui.Context) {
				if p.Draw != nil {
					_ = a.modules.Guard(owner, p.ID+".draw", func() { p.Draw(c) })
				}
			},
			hasPane:  guardBool("has_pane", p.HasPane, false),
			paneOpen: guardBool("pane_open", p.PaneOpen, false),
			togglePane: func() {
				if p.TogglePane != nil {
					_ = a.modules.Guard(owner, p.ID+".toggle_pane", p.TogglePane)
				}
			},
		}
		if p.Sidebar != nil {
			view.sidebar = func(c *ui.Context) {
				_ = a.modules.Guard(owner, p.ID+".sidebar", func() { p.Sidebar(c) })
			}
		}
		if p.SidebarAction != nil {
			view.sidebarAction = func(c *ui.Context) {
				_ = a.modules.Guard(owner, p.ID+".sidebar_action", func() { p.SidebarAction(c) })
			}
		}
		a.pages[id] = view
		if !p.MenuOnly {
			a.pageOrder = append(a.pageOrder, id)
		}
	}
	slices.SortStableFunc(a.pageOrder, func(x, y page) int { return cmp.Compare(a.pages[x].order, a.pages[y].order) })
}

func (a *App) mergeModulePaneTabs(cache *moduleViews) {
	a.paneTabs = append(tabTable[paneTab](nil), a.hostPaneTabs...)
	for _, item := range cache.panes {
		p := item.value
		owner := item.owner
		id := p.Key
		if id == "" {
			id = p.ID
		}
		row := tabEntry[paneTab]{
			id:       paneTab(id),
			name:     p.Title,
			visible:  p.Available,
			fallback: p.Fallback,
		}
		if p.Count != nil {
			row.count = func() int {
				n := 0
				_ = a.modules.Guard(owner, p.ID+".count", func() { n = p.Count() })
				return n
			}
		}
		at := len(a.paneTabs)
		before := p.Before
		if !slices.ContainsFunc(a.paneTabs, func(row tabEntry[paneTab]) bool { return string(row.id) == before }) {
			before = p.BeforeFallback
		}
		for i, existing := range a.paneTabs {
			if before != "" && string(existing.id) == before {
				at = i
				break
			}
		}
		a.paneTabs = slices.Insert(a.paneTabs, at, row)
	}
}

func (a *App) mergeModuleSettings(cache *moduleViews) {
	sorted := slices.Clone(cache.settingsPages)
	slices.SortStableFunc(sorted, func(x, y struct {
		owner string
		value modules.SettingsPage
	}) int {
		return cmp.Compare(x.value.Order, y.value.Order)
	})
	a.prefTabs = slices.Clone(a.hostPrefTabs)
	pagesByKey := map[string]string{}
	for _, item := range sorted {
		p := item.value
		qualID := p.ID
		if qualID == "" {
			qualID = item.owner + ".settings"
		} else if !strings.Contains(qualID, ".") {
			qualID = item.owner + "." + qualID
		}
		key := p.Key
		if key == "" {
			key = qualID
		}
		id, shared := pagesByKey[key]
		if !shared {
			id = key
			if p.ID == "ai.settings" {
				id = "AI"
			}
			pagesByKey[key] = id
			a.prefTabs = append(a.prefTabs, tabEntry[string]{
				id:       id,
				name:     p.Title,
				label:    p.Label,
				order:    p.Order,
				fallback: item.owner == "ai",
			})
		}
		if p.ID != "" {
			cache.settingsTabs[p.ID] = id
		}
		cache.settingsTabs[qualID] = id
		cache.settingsTabs[item.owner+".settings"] = id
		if !slices.Contains(cache.pageOwners[id], item.owner) {
			cache.pageOwners[id] = append(cache.pageOwners[id], item.owner)
		}
	}
	slices.SortStableFunc(a.prefTabs, func(x, y tabEntry[string]) int { return cmp.Compare(x.order, y.order) })
	tabOrder := map[string]int{}
	for _, item := range sorted {
		id := cache.settingsTabs[item.value.ID]
		if _, exists := tabOrder[id+"|"+item.owner]; !exists {
			tabOrder[id+"|"+item.owner] = item.value.Order
		}
	}
	slices.SortStableFunc(cache.sections, func(x, y ownedSection) int {
		if x.value.PageKey != y.value.PageKey {
			return 0
		}
		ox, okX := tabOrder[x.value.PageKey+"|"+x.owner]
		oy, okY := tabOrder[y.value.PageKey+"|"+y.owner]
		if okX && okY {
			return cmp.Compare(ox, oy)
		}
		return 0
	})
}

func (a *App) moduleCommands() []*ownedCommand { a.syncModules(); return a.modViews.commands }
func (a *App) commandList() []*command          { a.syncModules(); return a.modViews.list }
func (a *App) commandHelp() []*helpRow          { a.syncModules(); return a.modViews.help }
func (a *App) viewCommands() []*ownedCommand    { a.syncModules(); return a.modViews.view }
func (a *App) editCommands() []*ownedCommand    { a.syncModules(); return a.modViews.edit }
func (a *App) fileCommands() []*ownedCommand    { a.syncModules(); return a.modViews.file }
func (a *App) systemCommands() []*ownedCommand  { a.syncModules(); return a.modViews.system }

func (a *App) moduleTab(id paneTab) (ownedPane, bool) {
	a.syncModules()
	for _, item := range a.modViews.panes {
		key := item.value.Key
		if key == "" {
			key = item.value.ID
		}
		if key == string(id) {
			return item, true
		}
	}
	return ownedPane{}, false
}

func (a *App) modulePane(c *ui.Context, item ownedPane) {
	a.pal.PaneTop(c).Children(func() { a.panelTabs(c) })
	var err error
	body := ui.Column(c).Fill()
	body.Children(func() {
		err = a.modules.Guard(item.owner, "pane."+item.value.ID, func() {
			if item.value.Draw != nil {
				item.value.Draw(c)
			}
		})
	})
	body.Hidden(err != nil)
	a.syncModules()
}

func (a *App) moduleOverlays(c *ui.Context) {
	a.syncModules()
	for _, item := range a.modViews.overlay {
		var err error
		body := ui.Box(c)
		body.Children(func() {
			err = a.modules.Guard(item.owner, "overlay."+item.value.ID, func() {
				if item.value.Draw != nil {
					item.value.Draw(c)
				}
			})
		})
		body.Hidden(err != nil)
	}
	a.syncModules()
}

func (a *App) moduleModalOpen() bool {
	a.syncModules()
	for _, item := range a.modViews.overlay {
		var open bool
		err := a.modules.Guard(item.owner, "overlay.open."+item.value.ID, func() {
			if item.value.Open != nil {
				open = item.value.Open()
			}
		})
		if err == nil && open {
			return true
		}
	}
	return false
}

func (a *App) moduleSettings(c *ui.Context, tab string) {
	a.syncModules()
	ui.Column(c).FillWidth().Children(func() {
		owners := a.modViews.pageOwners[tab]
		if len(owners) == 1 {
			if v, ok := a.modViews.moduleViews[owners[0]]; ok {
				a.moduleHead(c, v)
				if !v.active {
					return
				}
			}
		}
		first := len(owners) != 1
		for _, item := range a.modViews.sections {
			if item.value.PageKey != tab || item.value.Work && a.Store == nil {
				continue
			}
			if !first {
				a.pal.Hairline(c)
			}
			first = false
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
	a.syncModules()
}

func (a *App) drawModuleItems(c *ui.Context, op string, items []ownedDraw, guardedBox bool) {
	for _, item := range items {
		if !guardedBox {
			_ = a.modules.Guard(item.owner, op+"."+item.value.ID, func() {
				if item.value.Draw != nil {
					item.value.Draw(c)
				}
			})
			continue
		}
		var err error
		body := ui.Box(c)
		body.Children(func() {
			err = a.modules.Guard(item.owner, op+"."+item.value.ID, func() {
				if item.value.Draw != nil {
					item.value.Draw(c)
				}
			})
		})
		body.Hidden(err != nil)
	}
	a.syncModules()
}

func (a *App) moduleFooter(c *ui.Context) {
	a.syncModules()
	a.drawModuleItems(c, "footer", a.modViews.footer, true)
}

func (a *App) moduleProseFooter(c *ui.Context, chapter bool) {
	if !chapter {
		return
	}
	a.syncModules()
	a.drawModuleItems(c, "footer", a.modViews.proseFooter, false)
}

func (a *App) moduleTitle(c *ui.Context) {
	a.syncModules()
	a.drawModuleItems(c, "title", a.modViews.titleItems, true)
}

func (a *App) moduleTools(c *ui.Context) {
	a.syncModules()
	for _, item := range a.modViews.tools {
		_ = a.modules.Guard(item.owner, "tool."+item.value.ID, func() {
			if item.value.Draw != nil {
				item.value.Draw(c)
			}
		})
	}
}

func (a *App) moduleTicks(c *ui.Context) {
	a.syncModules()
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "frame_tick", func() { h.value.FrameTick(c) })
	}
	a.syncModules()
}

func (a *App) moduleWindowActivity(active, returned bool) {
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "window_activity", func() { h.value.WindowActivity(active, returned) })
	}
}

func (a *App) moduleChapterOpened(id string) {
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "chapter_opened", func() { h.value.ChapterOpened(id) })
	}
}

func (a *App) beforeChapterChange() {
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "before_chapter_change", h.value.BeforeChapterChange)
	}
}

func (a *App) moduleLeave() {
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "before_leave", h.value.BeforeLeave)
	}
}

func (a *App) chapterEdits(id string, discard bool) bool {
	dirty := false
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "chapter_edits", func() {
			if discard {
				h.value.DiscardChapter(id)
			} else if h.value.ChapterDirty(id) {
				dirty = true
			}
		})
	}
	return dirty
}

func (a *App) saveModuleEdits() error {
	for _, h := range a.modViews.hooks {
		var res error
		if err := a.modules.Guard(h.owner, "save_edits", func() { res = h.value.SaveEdits() }); err != nil {
			return err
		}
		if res != nil {
			return res
		}
	}
	return nil
}

func (a *App) moduleRefreshViewState() error {
	for _, h := range a.modViews.hooks {
		var res error
		if err := a.modules.Guard(h.owner, "refresh_view_state", func() { res = h.value.RefreshViewState() }); err != nil {
			return err
		}
		if res != nil {
			return res
		}
	}
	return nil
}

func (a *App) paneChanged(tab string) {
	for _, h := range a.modViews.hooks {
		_ = a.modules.Guard(h.owner, "pane_changed", func() { h.value.PaneChanged(tab) })
	}
}

func (a *App) chapterHead(c *ui.Context) {
	a.syncModules()
	for _, item := range a.modViews.chapterHead {
		_ = a.modules.Guard(item.owner, "chapter_head", func() { item.value.Draw(c) })
	}
}

func (a *App) writingKeys(fn func(modules.WritingKey)) {
	a.syncModules()
	for _, k := range a.modViews.writingKeys {
		_ = a.modules.Guard(k.owner, "writing_keys", func() { fn(k.value) })
	}
}

func (a *App) writingEscape() bool {
	done := a.findEscape()
	a.writingKeys(func(k modules.WritingKey) {
		if k.Escape != nil {
			done = k.Escape() || done
		}
	})
	return done
}

func (a *App) hideSelection() bool {
	hide := a.findHideSelection()
	a.writingKeys(func(k modules.WritingKey) {
		if k.HideSelection != nil {
			hide = k.HideSelection() || hide
		}
	})
	return hide
}

func (a *App) closeFind() {
	a.closeFindBar()
	a.writingKeys(func(k modules.WritingKey) {
		if k.Close != nil {
			k.Close()
		}
	})
}

func (a *App) beforeProse(c *ui.Context) {
	if ed := a.findEditor(); a.find.Finding && ed != nil && !ed.ReadOnly() {
		a.findBar(c)
	}
	a.drawModuleItems(c, "before_prose", a.modViews.beforeProse, true)
}

func (a *App) modulePendingKey() string {
	a.syncModules()
	parts := []any{a.modViews.changes}
	for _, item := range a.modViews.pending {
		var key string
		err := a.modules.Guard(item.owner, "pending.key", func() {
			key = item.value.PendingKey()
		})
		if err == nil {
			parts = append(parts, item.owner, key)
		}
	}
	data, _ := json.Marshal(parts)
	return string(data)
}

func (a *App) modulePendingGroups() []pendGroup {
	a.syncModules()
	var groups []pendGroup
	for _, item := range a.modViews.pending {
		var items []modules.PendingGroup
		err := a.modules.Guard(item.owner, "pending.groups", func() {
			items = item.value.PendingGroups()
		})
		if err != nil {
			continue
		}
		for _, value := range items {
			g := pendGroup{id: value.ID, name: value.Name, color: value.Color}
			for _, it := range value.Items {
				if a.write.ignored[it.Key] {
					continue
				}
				action := it.Open
				key := it.Key
				g.items = append(g.items, pendItem{
					key:  it.Key,
					text: it.Text,
					sub:  it.Sub,
					here: it.Here,
					open: func(sv ui.Services) {
						_ = a.modules.Guard(item.owner, "pending.open/"+key, func() {
							if action != nil {
								action(sv)
							}
						})
					},
				})
			}
			if len(g.items) > 0 {
				groups = append(groups, g)
			}
		}
	}
	return groups
}

func (a *App) busyPresented() bool {
	a.syncModules()
	for _, act := range a.modViews.acts {
		shown := false
		_ = a.modules.Guard(act.owner, "activity.presented", func() {
			shown = act.activity.Presented != nil && act.activity.Presented()
		})
		if shown {
			return true
		}
	}
	return false
}

func (a *App) nonblockingActivity() bool {
	a.syncModules()
	for _, act := range a.modViews.acts {
		active := false
		_ = a.modules.Guard(act.owner, "activity.nonblocking", func() {
			active = act.activity.Nonblocking != nil && act.activity.Nonblocking()
		})
		if active {
			return true
		}
	}
	return false
}

// --- modules.Host implementation ---

type deskHost struct{ a *App }

var _ modules.Host = deskHost{}

// BookHost
func (h deskHost) Store() *workspace.Store { return h.a.Store }
func (h deskHost) Content() *book.Book     { return h.a.book }
func (h deskHost) Held() bool              { return h.a.held() }
func (h deskHost) ModelSelections() (workspace.Selection, workspace.Selection) {
	return h.a.modelSelections(h.a.moduleError)
}
func (h deskHost) SaveModelSelections(discussion, writing workspace.Selection) error {
	return h.a.saveModelSelections(discussion, writing, h.a.moduleError)
}

// EditingHost
func (h deskHost) Refresh() error             { return h.a.refresh() }
func (h deskHost) ChapterExternal() bool      { return h.a.write.cur().external != nil }
func (h deskHost) SavePreferences() error     { return h.a.savePrefs() }
func (h deskHost) AcknowledgeChapterChange()  { h.a.write.cur().changed = false }
func (h deskHost) SaveText() error            { return h.a.saveText() }
func (h deskHost) Flush()                     { h.a.flush() }
func (h deskHost) Flash(id string)            { h.a.flash[id] = time.Now() }
func (h deskHost) ClearFlash(id string)       { delete(h.a.flash, id) }
func (h deskHost) FindInChapter(id, q string) { h.a.findInChapter(id, q) }
func (h deskHost) ReviewReplacement(old, replacement string) {
	h.a.ReviewReplacement(old, replacement)
}
func (h deskHost) Flashed(id string) (time.Time, bool) {
	at, ok := h.a.flash[id]
	return at, ok
}
func (h deskHost) ChapterState() modules.ChapterState {
	w := h.a.write.cur()
	return modules.ChapterState{Saved: w.saved, Version: w.savedVer, Changed: w.changed, Lost: w.lost}
}
func (h deskHost) Chapter() (string, *editor.Editor, bool) {
	return (appHost{h.a}).Chapter()
}
func (h deskHost) ChapterTitle(id string) (string, bool) {
	if h.a.book == nil {
		return "", false
	}
	n, ok := h.a.book.Tree().Node(id)
	if !ok || n == nil {
		return "", false
	}
	return n.Title, !n.Folder
}
func (h deskHost) ChapterText(id string) string {
	if c := h.a.write.open[id]; c != nil && c.ed != nil {
		return c.ed.Doc.String()
	}
	ch, err := h.a.Store.ReadChapter(id)
	if err != nil {
		return ""
	}
	return ch.Text
}
func (h deskHost) EnsureTab(id string) {
	for _, tab := range h.a.write.tabs {
		if tab == id {
			return
		}
	}
	h.a.write.tabs = append(h.a.write.tabs, id)
	h.a.savePrefs()
}
func (h deskHost) CountText(text string) int {
	if text == "" || h.a.loadTree() != nil {
		return 0
	}
	texts, err := h.a.Store.Texts()
	if err != nil {
		return 0
	}
	if ed := h.a.write.cur().ed; ed != nil {
		texts[h.a.write.node] = ed.Doc.String()
	}
	n := 0
	for _, s := range texts {
		n += strings.Count(s, text)
	}
	return n
}
func (h deskHost) RestoreSnapshot(sn workspace.Snapshot, text string) error {
	a := h.a
	w := &a.write
	if err := a.saveText(); err != nil {
		return err
	}
	if _, err := a.Store.TakeSnapshot(w.node, workspace.SnapRestore, w.cur().ed.Doc.String(), storedMarks(w.cur().ed.Doc.Ranges())); err != nil {
		return err
	}
	w.cur().ed = a.chapterEditor(text, sn.Marks)
	w.cur().ed.Select(0, 0)
	w.cur().savedVer = -1
	return a.saveText()
}
func (h deskHost) ReplaceBookText(q, to string) (chapters, total int, here bool, err error) {
	a := h.a
	if q == "" {
		return
	}
	if err = a.saveText(); err != nil {
		return
	}
	var ids []string
	a.book.Tree().Walk(func(n *workspace.Node, _ int) {
		if !n.Folder {
			ids = append(ids, n.ID)
		}
	})
	for _, id := range ids {
		ch, e := a.Store.ReadChapter(id)
		if e != nil {
			err = e
			return
		}
		ed := a.write.cur().ed
		text := ch.Text
		current := id == a.write.node && ed != nil
		if current {
			text = ed.Doc.String()
		}
		doc := editor.NewDoc(text)
		doc.LoadRanges(editorRanges(ch.Marks))
		if len(doc.Find(q)) == 0 {
			continue
		}
		if _, err = a.Store.TakeSnapshot(id, workspace.SnapReplace, text, ch.Marks); err != nil {
			return
		}
		n := 0
		if current {
			n = ed.ReplaceAll(q, to)
			here = true
			err = a.saveText()
		} else {
			n = doc.ReplaceAll(q, to)
			_, err = a.book.SaveChapterOver(id, doc.String(), storedMarks(doc.Ranges()), ch.Stamp)
		}
		if err != nil {
			return
		}
		chapters++
		total += n
	}
	return
}

// UIHost
func (h deskHost) Colors() *kit.Palette                    { return h.a.pal }
func (h deskHost) ScreenColors() (*kit.Palette, *kit.Palette) { return h.a.light, h.a.dark }
func (h deskHost) Notices() *kit.Status                    { return &h.a.status }
func (h deskHost) SlideEdge(e ui.Element)                  { h.a.slideEdge(e) }
func (h deskHost) MenuOpen(key string) bool                { return h.a.menu.MenuOpen(key) }
func (h deskHost) MenuState() *kit.MenuState               { return &h.a.menu }
func (h deskHost) SettingColumn(c *ui.Context)             { h.a.settingColumn(c) }
func (h deskHost) Band(c *ui.Context, top, bottom float32, fn func()) {
	h.a.overProse(c, top, bottom, fn)
}
func (h deskHost) DropMenu(c *ui.Context, b ui.Element, key string, place func(ui.Element), build func(*kit.Menu)) {
	h.a.dropMenu(c, b, key, place, build)
}
func (h deskHost) Bounds() ui.Rect { return h.a.LastProse }
func (h deskHost) PaneVisible(key string) bool {
	a := h.a
	return a.page == pageWrite && (a.paneOpen() || a.foldLeaving(false)) && !a.focused() && string(a.paneTabs.shown(a, a.doc.tab)) == key
}
func (h deskHost) PaneOpened() bool { return h.a.fold.paneOpened }
func (h deskHost) PaneHidden() bool { return h.a.doc.hidden }
func (h deskHost) SelectedTab() string {
	return string(h.a.paneTabs.shown(h.a, h.a.doc.tab))
}
func (h deskHost) HasBeside() bool {
	return len(h.a.modViews.beside) > 0
}
func (h deskHost) PaneOpen() bool          { return !h.a.doc.hidden }
func (h deskHost) TogglePane()             { h.a.setDocHidden(!h.a.doc.hidden) }
func (h deskHost) CloseSelectionTools()    { h.a.closeFind() }
func (h deskHost) Focused() bool           { return h.a.write.focus }
func (h deskHost) SetFocus(v bool)         { h.a.write.focus = v }
func (h deskHost) Writing() bool           { return h.a.page == pageWrite }
func (h deskHost) OpenWriting(id string)   { (appHost{h.a}).OpenWriting(id) }
func (h deskHost) SameFolder(a, b string) bool { return shelf.SameFolder(a, b) }
func (h deskHost) ShowPane(tab string) {
	h.a.doc.hidden, h.a.doc.tab, h.a.write.focus = false, paneTab(tab), false
	h.a.paneChanged(tab)
	if h.a.Store != nil {
		h.a.savePrefs()
	}
}
func (h deskHost) RevealPane(tab string) {
	h.a.setDocHidden(false)
	h.a.doc.tab = paneTab(tab)
	h.a.paneChanged(tab)
}
func (h deskHost) PaneFind(c *ui.Context, q *string, hint, add string, more func(*kit.Menu)) bool {
	return h.a.paneFind(c, q, hint, add, more)
}
func (h deskHost) Selected() (string, bool, bool) {
	return h.a.write.node, h.a.write.cur().lost, len(h.a.write.closing) > 0
}
func (h deskHost) Page() string {
	for id, p := range h.a.pageIDs {
		if p == h.a.page {
			return id
		}
	}
	return ""
}
func (h deskHost) ShowPage(id string) {
	h.a.syncModules()
	p, ok := h.a.pageIDs[id]
	if ok && h.a.pages[p].available(h.a) {
		h.a.page = p
	} else {
		h.a.page = pageWrite
	}
}
func (h deskHost) OpenSettings(id string) {
	h.a.syncModules()
	tab, ok := h.a.modViews.settingsTabs[id]
	if !ok {
		tab = "extensions"
	}
	h.a.openPrefs(tab)
}
func (h deskHost) OpenModule(id string) {
	h.a.openPrefs("extensions")
	if _, ok := h.a.modViews.moduleViews[id]; ok {
		h.a.settings.ext = id
	}
}
func (h deskHost) ClearIgnored(key string) {
	if h.a.Store != nil && h.a.write.ignored[key] {
		delete(h.a.write.ignored, key)
		h.a.write.ignoredVer++
		h.a.savePrefs()
	}
}
func (h deskHost) Dir() string {
	if h.a.Store == nil {
		return ""
	}
	return h.a.Store.Root()
}

// JobsHost
func (h deskHost) Busy() bool { return h.a.busy != "" }
func (h deskHost) Run(fn func(context.Context)) {
	if fn == nil {
		return
	}
	h.a.goSession(fn)
}
func (h deskHost) Request(sv ui.Services, label string, fn func(context.Context) (func(), error)) {
	h.a.startWork(sv, true, label, fn)
}
func (h deskHost) CancelRequest() {
	if h.a.cancel != nil {
		h.a.cancel()
	}
}
func (h deskHost) Post(sv ui.Services, fn func()) { h.a.jobs.post(sv, fn) }
func (h deskHost) StartJob(sv ui.Services, fn func(context.Context) func()) {
	h.a.goSession(func(ctx context.Context) {
		apply := fn(ctx)
		h.a.jobs.post(sv, func() {
			if apply != nil {
				apply()
			}
		})
	})
}
func (h deskHost) CanPickFolder() bool { return h.a.PickFolder != nil }
func (h deskHost) PickInto(c *ui.Context, title string, picked func(string)) bool {
	return h.a.pickInto(c, title, picked)
}
func (h deskHost) SaveInto(c *ui.Context, title, name string, picked func(string, error)) bool {
	save := h.a.SaveFile
	if save == nil {
		return false
	}
	h.a.jobs.start(c.Services(), func() func() {
		path, err := save(title, name)
		return func() { picked(path, err) }
	})
	return true
}
func (h deskHost) Reveal(path string) error {
	return (appHost{h.a}).Reveal(path)
}

// StorageHost
func (h deskHost) LoadSetting(bookScoped bool, moduleID string) ([]byte, bool) {
	return h.a.modStore.LoadSetting(bookScoped, moduleID)
}
func (h deskHost) SaveSetting(bookScoped bool, moduleID string, data []byte) {
	h.a.modStore.SaveSetting(bookScoped, moduleID, data)
	h.a.modViews.ready = false
}
func (h deskHost) LoadBookState(moduleID string) map[string]json.RawMessage {
	return h.a.modStore.LoadBookState(moduleID)
}
func (h deskHost) SaveBookState(moduleID string, state map[string]json.RawMessage) {
	h.a.modStore.SaveBookState(moduleID, state)
}
func (h deskHost) DataPaths(moduleID string) (bookDir, localDir string) {
	if h.a.modules == nil {
		return "", ""
	}
	return h.a.modules.DataPaths(moduleID)
}

// Cross-module APIs
func (h deskHost) Story() modules.StoryAPI {
	if h.a.modules == nil {
		return nil
	}
	return h.a.modules.Story()
}
func (h deskHost) AI() modules.AIAPI {
	if h.a.modules == nil {
		return nil
	}
	return h.a.modules.AI()
}
