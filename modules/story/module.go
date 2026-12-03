// Package story provides Inkgo's compiled-in story module, consolidating
// lore, outlines, foreshadowing, name completion, margin notes, and internal
// context/marks plumbing.
package story

import (
	"encoding/json"
	"errors"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/story/hooks"
	storyctx "writer/modules/story/internal/context"
	"writer/modules/story/internal/marks"
	"writer/modules/story/lore"
	"writer/modules/story/names"
	"writer/modules/story/notes"
	"writer/modules/story/outline"
	"writer/modules/story/storytext"
	"writer/workspace"
)

// Config persists internal story sub-feature toggles in StorageHost.
// All sub-features default to enabled.
type Config struct {
	DisableLore      bool `json:"disable_lore,omitempty"`
	DisableOutline   bool `json:"disable_outline,omitempty"`
	DisableHooks     bool `json:"disable_hooks,omitempty"`
	DisableNames     bool `json:"disable_names,omitempty"`
	DisableNotes     bool `json:"disable_notes,omitempty"`
	DisableNameMarks bool `json:"disable_name_marks,omitempty"`
}

type bookConfig struct {
	LateAfter int `json:"late_after,omitempty"`
}

// Module implements modules.Module, modules.StoryAPI, and all story UI/editor
// contributor contracts.
type Module struct {
	host    modules.Host
	session *modules.Session
	active  bool

	cfg     Config
	bookCfg bookConfig

	ctx   *storyctx.Library
	marks *marks.Library

	unregInternal []func()

	lore    lore.Panel
	outline outline.Page
	hooks   hooks.Panel
	names   names.Provider
	notes   notes.Panel
}

// New constructs an independent story module instance.
func New() *Module {
	m := &Module{}
	m.marks = marks.New(nil)
	m.ctx = storyctx.New(storyctx.Sources{
		Entries: func() ([]workspace.Entry, bool) {
			if !m.LoreEnabled() {
				return nil, false
			}
			return m.lore.Entries(), true
		},
		Hooks: func() ([]workspace.Foreshadow, bool) {
			if !m.hooksEnabled() {
				return nil, false
			}
			return m.hooks.Hooks(), true
		},
		Outlines: func() (func(string) string, bool) {
			if !m.OutlinesEnabled() {
				return nil, false
			}
			return m.outline.ChapterOutline, true
		},
	})
	return m
}

// LorePanel returns the lore sub-controller for test inspection.
func (m *Module) LorePanel() *lore.Panel { return &m.lore }

// OutlinePage returns the outline sub-controller for test inspection.
func (m *Module) OutlinePage() *outline.Page { return &m.outline }

// HooksPanel returns the hooks sub-controller for test inspection.
func (m *Module) HooksPanel() *hooks.Panel { return &m.hooks }

// NotesPanel returns the notes sub-controller for test inspection.
func (m *Module) NotesPanel() *notes.Panel { return &m.notes }

func (m *Module) Meta() modules.Meta {
	return modules.Meta{
		ID:         "story",
		Order:      10,
		BookSwitch: true,
		Name:       storytext.ModStory,
		Desc:       storytext.ModStoryAbout,
	}
}

func (m *Module) Init(h modules.Host) error {
	m.host = h
	m.lore.Init(h)
	m.outline.Init(h)
	m.hooks.Init(h, m.lateAfter, m.setLateAfter)
	m.names.Init(h, m.nameMarksEnabled, m.JumpEntry)
	m.notes.Init(h, m.marks)
	m.loadConfig()
	m.loadBookConfig()
	return nil
}

func (m *Module) Start(s *modules.Session) error {
	m.session = s
	m.active = true
	m.loadConfig()
	m.loadBookConfig()
	m.lore.Start()
	m.outline.Start()
	m.hooks.Start()
	m.names.Reset()
	m.notes.Start()
	m.registerInternalMargins()
	return nil
}

func (m *Module) Stop() {
	for _, unreg := range m.unregInternal {
		unreg()
	}
	m.unregInternal = nil
	m.lore.Stop()
	m.outline.Stop()
	m.hooks.Stop()
	m.names.Reset()
	m.notes.Stop()
	m.active = false
	m.session = nil
}

func (m *Module) SaveState() {}

func (m *Module) registerInternalMargins() {
	for _, unreg := range m.unregInternal {
		unreg()
	}
	m.unregInternal = nil

	hooksSrc := m.hooks.MarginSource()
	m.unregInternal = append(m.unregInternal, m.marks.Register("story.hooks", modules.MarginSource{
		Key: func() any {
			if !m.hooksEnabled() {
				return false
			}
			return hooksSrc.Key()
		},
		Notes: func(chapter, text string) []modules.MarginItem {
			if !m.hooksEnabled() {
				return nil
			}
			return hooksSrc.Notes(chapter, text)
		},
	}))

	loreSrc := m.lore.MarginSource()
	m.unregInternal = append(m.unregInternal, m.marks.Register("story.lore", modules.MarginSource{
		Key: func() any {
			if !m.LoreEnabled() {
				return false
			}
			return loreSrc.Key()
		},
		Notes: func(chapter, text string) []modules.MarginItem {
			if !m.LoreEnabled() {
				return nil
			}
			return loreSrc.Notes(chapter, text)
		},
	}))
}

func (m *Module) loadConfig() {
	m.cfg = Config{}
	if m.host == nil {
		return
	}
	if raw, ok := m.host.LoadSetting(false, "story"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.cfg)
	}
}

func (m *Module) saveConfig() {
	if m.host == nil {
		return
	}
	if data, err := json.Marshal(m.cfg); err == nil {
		m.host.SaveSetting(false, "story", data)
	}
}

func (m *Module) loadBookConfig() {
	m.bookCfg = bookConfig{LateAfter: 30}
	if m.host == nil {
		return
	}
	if raw, ok := m.host.LoadSetting(true, "story"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.bookCfg)
	}
	m.bookCfg.LateAfter = workspace.LateThreshold(m.bookCfg.LateAfter)
}

func (m *Module) saveBookConfig() {
	if m.host == nil {
		return
	}
	if data, err := json.Marshal(m.bookCfg); err == nil {
		m.host.SaveSetting(true, "story", data)
	}
}

func (m *Module) lateAfter() int {
	return workspace.LateThreshold(m.bookCfg.LateAfter)
}

func (m *Module) setLateAfter(n int) {
	m.bookCfg.LateAfter = workspace.LateThreshold(n)
	m.saveBookConfig()
}

func (m *Module) hooksEnabled() bool {
	return m.active && !m.cfg.DisableHooks
}

func (m *Module) namesEnabled() bool {
	return m.LoreEnabled() && !m.cfg.DisableNames
}

func (m *Module) nameMarksEnabled() bool {
	return m.namesEnabled() && !m.cfg.DisableNameMarks
}

func (m *Module) notesEnabled() bool {
	return m.active && !m.cfg.DisableNotes
}

// --- modules.StoryAPI ---

func (m *Module) LoreEnabled() bool     { return m.active && !m.cfg.DisableLore }
func (m *Module) OutlinesEnabled() bool { return m.active && !m.cfg.DisableOutline }
func (m *Module) MarksEnabled() bool    { return m.active }

func (m *Module) Entries() ([]workspace.Entry, bool)     { return m.ctx.Entries() }
func (m *Module) Hooks() ([]workspace.Foreshadow, bool)  { return m.ctx.Hooks() }
func (m *Module) Outline(id string) (string, bool)       { return m.ctx.Outline(id) }
func (m *Module) HasOutlines() bool                      { return m.ctx.HasOutlines() }

func (m *Module) OpenEntry(e workspace.Entry) {
	if m.LoreEnabled() {
		m.lore.Open(e)
	}
}

func (m *Module) RevealEntry(id string) {
	if m.LoreEnabled() {
		m.lore.Reveal(id)
	}
}

func (m *Module) JumpEntry(id string) {
	if m.LoreEnabled() {
		m.lore.Jump(id)
	}
}

func (m *Module) EditEntry(e workspace.Entry) {
	if m.LoreEnabled() {
		m.lore.Edit(e)
	}
}

func (m *Module) OpenWaitingEntries() {
	if m.LoreEnabled() {
		m.lore.Waiting()
	}
}

func (m *Module) AnswerEntry(e workspace.Entry) {
	if m.LoreEnabled() {
		m.lore.Answer(e)
	}
}

func (m *Module) CloseWaitingEntries() {
	if m.LoreEnabled() {
		m.lore.CloseWaiting()
	}
}

func (m *Module) OpenSelectionTake() {
	if m.LoreEnabled() {
		m.lore.OpenSelection()
	}
}

func (m *Module) SelectionTakeOpen() bool {
	return m.LoreEnabled() && m.lore.SelectionOpen()
}

func (m *Module) UndoRevision(label string, ops ...workspace.Op) {
	if m.LoreEnabled() {
		m.lore.UndoRevision(label, ops...)
	}
}

func (m *Module) Revise(r workspace.Revision) (workspace.Revision, error) {
	if !m.LoreEnabled() {
		return workspace.Revision{}, errors.New("lore is disabled")
	}
	return m.lore.Revise(r)
}

func (m *Module) RefreshLore() error {
	if !m.LoreEnabled() {
		return nil
	}
	return m.lore.Refresh()
}

func (m *Module) RegisterMarginSource(id string, src modules.MarginSource) func() {
	return m.marks.Register(id, src)
}

func (m *Module) AITools() []modules.AITool {
	var tools []modules.AITool
	if m.LoreEnabled() {
		tools = append(tools, lore.TalkTools()...)
	}
	if m.OutlinesEnabled() {
		tools = append(tools, outline.TalkTools()...)
	}
	return tools
}

// --- modules.PageContributor ---

func (m *Module) Pages() []modules.Page {
	if !m.OutlinesEnabled() {
		return nil
	}
	return []modules.Page{{
		ID:         "outline.outline",
		Title:      locales.PagePlan,
		Label:      "大纲",
		Icon:       kit.IcOutline,
		Order:      30,
		Available:  func() bool { return m.host != nil && m.host.Store() != nil },
		Enter:      m.outline.Enter,
		Leave:      m.outline.Leave,
		Draw:       m.outline.View,
		HasPane:    func() bool { return true },
		PaneOpen:   func() bool { return m.outline.Pane },
		TogglePane: func() { m.outline.Pane = !m.outline.Pane },
	}}
}

// --- modules.PaneContributor ---

func (m *Module) PaneTabs() []modules.PaneTab {
	var tabs []modules.PaneTab
	if m.notesEnabled() {
		tabs = append(tabs, modules.PaneTab{
			ID:     "margin",
			Key:    "margin",
			Before: "talk",
			Title:  storytext.PaneTabNotes,
			Draw:   m.notes.Draw,
		})
	}
	if m.LoreEnabled() {
		tabs = append(tabs, modules.PaneTab{
			ID:             "setting",
			Key:            "setting",
			Before:         "talk",
			BeforeFallback: "fore",
			Fallback:       true,
			Title:          storytext.PaneTabLore,
			Draw:           m.lore.Draw,
			Count:          func() int { return len(m.lore.Ideas()) },
		})
	}
	if m.hooksEnabled() {
		tabs = append(tabs, modules.PaneTab{
			ID:    "fore",
			Key:   "fore",
			Title: storytext.PaneTabHooks,
			Draw:  m.hooks.Draw,
			Count: m.hooks.Waiting,
		})
	}
	return tabs
}

func (m *Module) BesideItems() []modules.DrawItem {
	if !m.LoreEnabled() {
		return nil
	}
	return []modules.DrawItem{{
		ID:   "setting-column",
		Draw: m.lore.SettingPanel,
	}}
}

// --- modules.OverlayContributor ---

func (m *Module) Overlays() []modules.Overlay {
	var out []modules.Overlay
	if m.LoreEnabled() {
		out = append(out, modules.Overlay{
			ID:   "take",
			Open: m.lore.SelectionOpen,
			Draw: m.lore.DrawTake,
		})
	}
	if m.OutlinesEnabled() {
		out = append(out, modules.Overlay{
			ID:   "outline-dialog",
			Draw: m.outline.Dialog,
		})
	}
	return out
}

// --- modules.SettingsContributor ---

func (m *Module) SettingsPages() []modules.SettingsPage {
	if !m.hooksEnabled() {
		return nil
	}
	return []modules.SettingsPage{{
		ID:    "reminders",
		Key:   "reminders",
		Title: locales.SettingsTabRemind,
		Label: "设置-提醒",
		Order: 20,
	}}
}

func (m *Module) SettingsSections() []modules.SettingsSection {
	sections := []modules.SettingsSection{{
		ID:   "story-features",
		Draw: m.drawSettings,
	}}
	if m.hooksEnabled() {
		sections = append(sections, modules.SettingsSection{
			ID:      "reminders-section",
			PageKey: "reminders",
			Work:    true,
			Draw:    m.hooks.RemindersView,
		})
	}
	return sections
}

func (m *Module) SettingsDetails() []modules.SettingsDetail { return nil }

func (m *Module) drawSettings(c *ui.Context) {
	pal := m.host.Colors()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		loreOn := !m.cfg.DisableLore
		if ui.Checkbox(c, &loreOn, storytext.ModLore()).Label("story-toggle-lore").Changed() {
			if !loreOn && m.host != nil && m.host.Content() != nil {
				m.host.Notices().SetError(m.lore.SaveEdits())
			}
			m.cfg.DisableLore = !loreOn
			m.saveConfig()
		}
		ui.Text(c, storytext.ModLoreAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)

		outlineOn := !m.cfg.DisableOutline
		if ui.Checkbox(c, &outlineOn, storytext.ModOutline()).Label("story-toggle-outline").Changed() {
			if !outlineOn {
				m.outline.FinishOutline()
			}
			m.cfg.DisableOutline = !outlineOn
			m.saveConfig()
		}
		ui.Text(c, storytext.ModOutlineAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)

		hooksOn := !m.cfg.DisableHooks
		if ui.Checkbox(c, &hooksOn, storytext.ModHooks()).Label("story-toggle-hooks").Changed() {
			m.cfg.DisableHooks = !hooksOn
			m.saveConfig()
		}
		ui.Text(c, storytext.ModHooksAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)

		namesOn := !m.cfg.DisableNames
		nb := ui.Checkbox(c, &namesOn, storytext.ModNames()).Label("story-toggle-names").Disabled(!loreOn)
		if !loreOn {
			nb.Opacity(kit.OpacityDisabled)
		}
		if nb.Changed() {
			m.cfg.DisableNames = !namesOn
			m.saveConfig()
		}
		ui.Text(c, storytext.ModNamesAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
		if loreOn && namesOn {
			marksOn := !m.cfg.DisableNameMarks
			if ui.Checkbox(c, &marksOn, storytext.SettingsMarkNames()).Label("story-toggle-name-marks").Margin(0, 0, 0, kit.TickIndent).Changed() {
				m.cfg.DisableNameMarks = !marksOn
				m.saveConfig()
			}
		}

		notesOn := !m.cfg.DisableNotes
		if ui.Checkbox(c, &notesOn, storytext.ModNotes()).Label("story-toggle-notes").Changed() {
			m.cfg.DisableNotes = !notesOn
			m.saveConfig()
		}
		ui.Text(c, storytext.ModNotesAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
	})
}

// --- modules.EditorContributor ---

func (m *Module) BeforeEditor(*ui.Context) {}
func (m *Module) BeforeProse(*ui.Context)  {}

func (m *Module) ChapterHead(c *ui.Context) {
	if m.OutlinesEnabled() {
		m.outline.ChapterHead(c)
	}
}

func (m *Module) ProseOverlays(c *ui.Context) {
	if m.hooksEnabled() {
		m.hooks.ForePopover(c)
	}
}

func (m *Module) ToolHints(c *ui.Context) {
	if m.hooksEnabled() {
		m.hooks.ToolHints(c)
	}
}

func (m *Module) Tools() []modules.Tool { return nil }

func (m *Module) WritingKeys() []modules.WritingKey {
	if !m.hooksEnabled() {
		return nil
	}
	return []modules.WritingKey{m.hooks.WritingKey()}
}

func (m *Module) SelectionButtons() []modules.SelectionButton { return nil }

func (m *Module) SelectionMenus(text string) []modules.SelectionMenu {
	if !m.active {
		return nil
	}
	var out []modules.SelectionMenu
	if m.LoreEnabled() {
		out = append(out, modules.SelectionMenu{
			Actions: m.lore.NameMenu(text),
		})
	}
	if m.hooksEnabled() {
		out = append(out, modules.SelectionMenu{
			Group:   "hooks",
			Actions: m.hooks.SelectionMenu(),
		})
	}
	return out
}

func (m *Module) Decorations() *modules.ProseMarkProvider {
	if !m.active {
		return nil
	}
	return m.marks.Decorations()
}

func (m *Module) Completions() modules.NameProvider {
	if !m.namesEnabled() {
		return nil
	}
	return m.names.Names
}

func (m *Module) Prediction() *modules.PredictionProvider { return nil }

// --- modules.PendingContributor ---

func (m *Module) PendingKey() string {
	if !m.hooksEnabled() {
		return ""
	}
	return m.hooks.PendingKey()
}

func (m *Module) PendingGroups() []modules.PendingGroup {
	if !m.hooksEnabled() {
		return nil
	}
	if g, ok := m.hooks.Pending(); ok {
		return []modules.PendingGroup{g}
	}
	return nil
}

// --- modules.LifecycleHooks ---

func (m *Module) FrameTick(c *ui.Context) {
	if m.OutlinesEnabled() {
		m.outline.WatchChapter(c)
	}
	if m.notesEnabled() {
		m.notes.FrameTick(c)
	}
}

func (m *Module) WindowActivity(active, returned bool) {
	if m.OutlinesEnabled() {
		m.outline.WindowActivity(active, returned)
	}
}

func (m *Module) ChapterOpened(id string) {
	if m.OutlinesEnabled() {
		m.outline.OpenChapter(id)
	}
}

func (m *Module) BeforeChapterChange() {
	if m.OutlinesEnabled() {
		m.outline.FinishOutline()
	}
}

func (m *Module) BeforeLeave() {
	if m.LoreEnabled() {
		m.host.Notices().SetError(m.lore.SaveEdits())
	}
	if m.OutlinesEnabled() {
		m.outline.FinishOutline()
	}
}

func (m *Module) ChapterDirty(id string) bool {
	return m.OutlinesEnabled() && m.outline.ChapterDirty(id)
}

func (m *Module) DiscardChapter(id string) {
	if m.OutlinesEnabled() {
		m.outline.DiscardChapter(id)
	}
}

func (m *Module) SaveEdits() error {
	if m.LoreEnabled() {
		if err := m.lore.SaveEdits(); err != nil {
			return err
		}
	}
	if m.OutlinesEnabled() {
		if err := m.outline.SaveChapter(); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) LeaveQuestion(func()) bool { return false }

func (m *Module) RefreshViewState() error {
	if m.LoreEnabled() {
		return m.lore.FlashNew()
	}
	return nil
}

func (m *Module) PaneChanged(string)             {}
func (m *Module) Activities() []modules.Activity { return nil }
