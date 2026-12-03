// Package ai implements Inkgo's consolidated AI module (backend, model
// directory, talk, continuation, drafting, edit proposals, consistency checks,
// and usage accounting).
package ai

import (
	"encoding/json"
	"slices"

	"github.com/egoist/mygo/ui"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/check"
	"writer/modules/ai/draft"
	"writer/modules/ai/model"
	"writer/modules/ai/predict"
	"writer/modules/ai/propose"
	"writer/modules/ai/talk"
	"writer/modules/ai/usage"
	"writer/prefs"
	"writer/workspace"
)

// Options configures a Module instance for production or isolated testing.
type Options struct {
	ConfigFile string
	Trace      string
	Factory    func() backend.Backend
	Updates    ModelUpdater
}

// ConfigPath locates this machine's model configuration file.
func ConfigPath() (string, error) { return backend.ConfigPath() }

// Module implements modules.Module, modules.AIAPI, and all UI/lifecycle contributor
// contracts for AI capabilities.
type Module struct {
	opts          Options
	host          modules.Host
	active        bool
	settings      Settings
	bookSettings  bookSettings
	modelsSyncing bool

	backend backend.Backend
	updates ModelUpdater

	ServiceForm ServiceForm

	talk    talk.Panel
	predict predict.View
	draft   draft.View
	propose propose.View
	check   check.Panel
	usage   usage.View

	marginStory  modules.StoryAPI
	unregPropose func()
	unregCheck   func()
}

var (
	_ modules.Module              = (*Module)(nil)
	_ modules.AIAPI               = (*Module)(nil)
	_ modules.CommandContributor  = (*Module)(nil)
	_ modules.PageContributor     = (*Module)(nil)
	_ modules.PaneContributor     = (*Module)(nil)
	_ modules.OverlayContributor  = (*Module)(nil)
	_ modules.SettingsContributor = (*Module)(nil)
	_ modules.EditorContributor   = (*Module)(nil)
	_ modules.FooterContributor   = (*Module)(nil)
	_ modules.PendingContributor  = (*Module)(nil)
	_ modules.LifecycleHooks      = (*Module)(nil)
	_ modules.ErrorTranslator     = (*Module)(nil)
)

// New constructs an AI module using optional configuration overrides.
func New(opts ...Options) *Module {
	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}
	return &Module{opts: o, settings: DefaultSettings()}
}

func (m *Module) Meta() modules.Meta {
	return modules.Meta{
		ID:         "ai",
		Order:      30,
		BookSwitch: false,
		Name:       aitext.ModAI,
		Desc:       aitext.ModAIAbout,
		OffNote:    locales.SettingsAIOffNote,
	}
}

// Init binds host and restores settings without constructing network clients or sending requests.
func (m *Module) Init(h modules.Host) error {
	m.host = h
	m.loadSettings()
	m.wireSubmodules()
	return nil
}

func (m *Module) wireSubmodules() {
	m.propose.Init(m.host, m.StartTalk, func(id string) {
		if m.talkEnabled() {
			m.talk.OpenInPane(id)
		}
	})
	m.talk.Init(m.host, nil, &m.propose)
	m.talk.Tools = m.collectTools
	m.draft.Init(m.host, nil)
	m.draft.DraftContext = m.talk.DraftContext
	m.draft.StartTalk = m.StartTalk
	m.predict.Init(m.host, nil,
		func() bool { return m.bookSettings.ContinueAuto },
		func(v bool) {
			m.bookSettings.ContinueAuto = v
			m.saveBookSettings()
		},
	)
	m.check.Init(m.host, nil)
	m.usage.Init(m.host, nil)
}

func (m *Module) collectTools() []modules.AITool {
	if !m.active {
		return nil
	}
	var tools []modules.AITool
	if st := m.host.Story(); st != nil {
		tools = append(tools, st.AITools()...)
	}
	if m.proposeEnabled() {
		tools = append(tools, m.propose.Tool())
	}
	return tools
}

// Start activates the backend and enabled sub-features for the current session.
func (m *Module) Start(*modules.Session) error {
	m.loadSettings()
	m.active = true
	if m.opts.Factory != nil {
		m.backend = m.opts.Factory()
	} else {
		svc := backend.New(m.opts.ConfigFile)
		svc.Trace = m.opts.Trace
		svc.ErrorText = func(err error) string {
			if text, ok := aitext.Text(err); ok {
				return text
			}
			return err.Error()
		}
		m.backend = svc
	}
	m.bindBackend(m.backend)

	if m.opts.Updates != nil {
		m.updates = m.opts.Updates
	} else if m.opts.Factory == nil && m.backend.ConfigFile() != "" {
		m.updates = model.NewModelUpdates(m.backend.ConfigFile(), "", nil)
	}
	if m.updates != nil {
		m.updates.SetEnabled(m.settings.ModelsAuto)
	}

	m.wireSubmodules()
	m.talk.Init(m.host, m.backend, &m.propose)
	m.talk.Tools = m.collectTools
	m.draft.Init(m.host, m.backend)
	m.draft.DraftContext = m.talk.DraftContext
	m.draft.StartTalk = m.StartTalk
	m.predict.Init(m.host, m.backend,
		func() bool { return m.bookSettings.ContinueAuto },
		func(v bool) {
			m.bookSettings.ContinueAuto = v
			m.saveBookSettings()
		},
	)
	m.check.Init(m.host, m.backend)
	m.usage.Init(m.host, m.backend)

	if m.backend.ConfigFile() != "" {
		if err := m.backend.Reload(); err != nil && m.host != nil {
			m.host.Notices().SetError(err)
		}
	}

	if m.usageEnabled() {
		m.usage.Start()
	}
	if m.continueEnabled() || m.checkEnabled() {
		m.predict.Start()
	}
	if m.talkEnabled() {
		if err := m.talk.Start(); err != nil {
			return err
		}
	}
	if m.proposeEnabled() {
		m.propose.Start()
	}
	if m.checkEnabled() {
		m.check.Start()
	}
	if m.host != nil {
		state := m.host.LoadBookState("ai")
		m.talk.LoadState(state)
		m.check.LoadState(state)
	}
	m.syncMargins()
	return nil
}

// Stop cancels active AI work, discards pending proposals with FateOff, and closes clients.
func (m *Module) Stop() {
	m.active = false
	m.unregisterMargins()
	m.propose.Stop(true, false)
	m.talk.Stop()
	m.draft.Stop()
	m.check.Stop()
	m.predict.Stop()
	m.usage.Stop()

	if closer, ok := m.backend.(interface{ Close() }); ok && m.opts.Factory == nil {
		closer.Close()
	}
	if m.updates != nil {
		m.updates.Close()
		m.updates = nil
	}
	m.backend = nil
	m.ServiceForm.Close()
}

// SaveState persists book-scoped AI UI state (shelved talks, check timing).
func (m *Module) SaveState() {
	if m.host == nil {
		return
	}
	merged := map[string]json.RawMessage{}
	for k, v := range m.talk.SaveState() {
		merged[k] = v
	}
	for k, v := range m.check.SaveState() {
		merged[k] = v
	}
	m.host.SaveBookState("ai", merged)
}

func (m *Module) unregisterMargins() {
	if m.unregPropose != nil {
		m.unregPropose()
		m.unregPropose = nil
	}
	if m.unregCheck != nil {
		m.unregCheck()
		m.unregCheck = nil
	}
	m.marginStory = nil
}

func (m *Module) syncMargins() {
	if !m.active || m.host == nil {
		m.unregisterMargins()
		return
	}
	st := m.host.Story()
	if st == nil || !st.MarksEnabled() {
		m.unregisterMargins()
		return
	}
	if m.marginStory != st {
		m.unregisterMargins()
		m.marginStory = st
	}
	if m.proposeEnabled() {
		if m.unregPropose == nil {
			m.unregPropose = st.RegisterMarginSource("ai-written", m.propose.MarginSource())
		}
	} else if m.unregPropose != nil {
		m.unregPropose()
		m.unregPropose = nil
	}
	if m.checkEnabled() {
		if m.unregCheck == nil {
			m.unregCheck = st.RegisterMarginSource("check-prose", m.check.MarginSource())
		}
	} else if m.unregCheck != nil {
		m.unregCheck()
		m.unregCheck = nil
	}
}

// --- modules.AIAPI ---

func (m *Module) Enabled() bool { return m.active }

func (m *Module) HasProvider(id string) bool {
	if !m.active || m.backend == nil || id == "" {
		return false
	}
	return slices.ContainsFunc(m.backend.Providers(), func(p backend.Provider) bool {
		return p.ID == id
	})
}

func (m *Module) ModelLabel(r workspace.AIRecord) string {
	if !m.active || m.backend == nil {
		return r.Model
	}
	return backend.RecordLabel(m.backend, r)
}

func (m *Module) ServiceModelLabel(name string) string {
	if !m.active || m.backend == nil {
		return name
	}
	return backend.ModelLabel(m.backend, name)
}

func (m *Module) TalkAvailable() bool { return m.talkEnabled() && m.talk.Available() }

func (m *Module) StartTalk(sv ui.Services, ev workspace.Event) bool {
	if !m.talkEnabled() {
		return false
	}
	return m.talk.StartTalk(sv, ev)
}

func (m *Module) OpenTalk(id string) {
	if !m.talkEnabled() {
		return
	}
	m.talk.OpenTalk(id)
}

func (m *Module) TalkTitle(id string) (string, bool) {
	if !m.talkEnabled() {
		return "", false
	}
	return m.talk.TalkName(id)
}

func (m *Module) TalkRunning() bool {
	return m.talkEnabled() && m.talk.Turn != nil && m.talk.Turn.Active
}

func (m *Module) CancelPending() {
	m.talk.Stop()
	m.propose.DropOff()
	m.draft.Stop()
	m.check.Stop()
	if m.active && m.talkEnabled() {
		_ = m.talk.Start()
	}
	if m.active && m.proposeEnabled() {
		m.propose.Start()
	}
	if m.active && m.checkEnabled() {
		m.check.Start()
	}
}

// --- Contributor interfaces ---

func (m *Module) Commands() []modules.Command {
	if !m.active {
		return nil
	}
	var out []modules.Command
	if m.continueEnabled() {
		out = append(out, m.predict.Command())
	}
	if m.draftEnabled() {
		out = append(out, m.draft.Command())
	}
	if m.proposeEnabled() {
		out = append(out, m.propose.Command())
	}
	if m.talkEnabled() {
		out = append(out, m.talk.Commands()...)
	}
	if m.checkEnabled() {
		out = append(out, m.check.Command())
	}
	return out
}

func (m *Module) Pages() []modules.Page {
	if !m.active {
		return nil
	}
	var out []modules.Page
	if m.talkEnabled() {
		out = append(out, m.talk.Page())
	}
	if m.checkEnabled() {
		out = append(out, m.check.Page())
	}
	return out
}

func (m *Module) PaneTabs() []modules.PaneTab {
	if !m.talkEnabled() {
		return nil
	}
	return []modules.PaneTab{m.talk.PaneTab()}
}

func (m *Module) BesideItems() []modules.DrawItem { return nil }

func (m *Module) Overlays() []modules.Overlay {
	if !m.active {
		return nil
	}
	var out []modules.Overlay
	if m.talkEnabled() {
		out = append(out, m.talk.Overlay())
	}
	if m.draftEnabled() {
		out = append(out, m.draft.Overlay())
	}
	if m.proposeEnabled() {
		out = append(out, m.propose.LeaveOverlay())
	}
	return out
}

func (m *Module) SettingsPages() []modules.SettingsPage {
	if !m.active {
		return nil
	}
	pages := []modules.SettingsPage{{
		ID:    "ai.settings",
		Key:   "AI",
		Title: aitext.ModAI,
		Label: "设置-AI",
		Order: 10,
	}}
	if m.checkEnabled() {
		pages = append(pages, modules.SettingsPage{
			ID:    "check.reminders",
			Key:   "reminders",
			Title: locales.SettingsTabRemind,
			Label: "设置-提醒",
			Order: 20,
		})
	}
	return pages
}

func (m *Module) SettingsSections() []modules.SettingsSection {
	sections := []modules.SettingsSection{{
		ID:   "ai.features",
		Draw: m.drawFeatureToggles,
	}}
	if !m.active {
		return sections
	}
	sections = append(sections, modules.SettingsSection{
		ID:      "ai.settings-content",
		PageKey: "AI",
		Draw:    m.drawAISettings,
	})
	if m.checkEnabled() {
		sections = append(sections, modules.SettingsSection{
			ID:      "check.timing",
			PageKey: "reminders",
			Work:    true,
			Draw:    m.check.TimingSection,
		})
	}
	return sections
}

func (m *Module) SettingsDetails() []modules.SettingsDetail {
	if !m.usageEnabled() {
		return nil
	}
	return []modules.SettingsDetail{m.usage.SettingsDetail()}
}

func (m *Module) BeforeEditor(c *ui.Context) {
	if m.proposeEnabled() {
		m.propose.BeforeEditor(c)
	}
}

func (m *Module) BeforeProse(*ui.Context) {}
func (m *Module) ChapterHead(*ui.Context) {}

func (m *Module) ProseOverlays(c *ui.Context) {
	if m.proposeEnabled() {
		m.propose.ProseOverlay(c)
	}
}

func (m *Module) ToolHints(*ui.Context) {}
func (m *Module) Tools() []modules.Tool { return nil }

func (m *Module) WritingKeys() []modules.WritingKey {
	if !m.proposeEnabled() {
		return nil
	}
	return []modules.WritingKey{m.propose.WritingKey()}
}

func (m *Module) SelectionButtons() []modules.SelectionButton {
	if !m.proposeEnabled() {
		return nil
	}
	return []modules.SelectionButton{m.propose.SelectionButton()}
}

func (m *Module) SelectionMenus(text string) []modules.SelectionMenu {
	if !m.active {
		return nil
	}
	var out []modules.SelectionMenu
	if m.continueEnabled() {
		out = append(out, m.predict.SelectionMenu())
	}
	if m.proposeEnabled() {
		out = append(out, m.propose.SelectionMenu())
	}
	if m.talkEnabled() {
		out = append(out, m.talk.SelectionMenu(text))
	}
	return out
}

func (m *Module) Decorations() *modules.ProseMarkProvider { return nil }
func (m *Module) Completions() modules.NameProvider       { return nil }

func (m *Module) Prediction() *modules.PredictionProvider {
	if !m.continueEnabled() {
		return nil
	}
	return m.predict.Prediction()
}

func (m *Module) FooterItems() []modules.DrawItem {
	if !m.checkEnabled() {
		return nil
	}
	return []modules.DrawItem{m.check.FooterItem()}
}

func (m *Module) TitleItems() []modules.DrawItem                 { return nil }
func (m *Module) WordSuffix() *modules.CountSuffix               { return nil }
func (m *Module) WordPopover(*ui.Context, ui.Element, bool)      {}

func (m *Module) PendingKey() string {
	if !m.checkEnabled() {
		return ""
	}
	return m.check.PendingKey()
}

func (m *Module) PendingGroups() []modules.PendingGroup {
	if !m.checkEnabled() {
		return nil
	}
	if g, ok := m.check.PendingGroup(); ok {
		return []modules.PendingGroup{g}
	}
	return nil
}

func (m *Module) FrameTick(c *ui.Context) {
	if !m.active {
		return
	}
	m.syncMargins()
	if m.usageEnabled() {
		m.usage.FlushErrors()
	}
	if m.continueEnabled() || m.checkEnabled() {
		m.predict.KeepPen()
	}
	if m.talkEnabled() {
		m.talk.FrameTick(c)
	}
	if m.checkEnabled() {
		m.check.FrameTick(c)
	}
}

func (m *Module) WindowActivity(bool, bool) {}
func (m *Module) ChapterOpened(string)      {}

func (m *Module) BeforeChapterChange() {
	if m.checkEnabled() {
		m.check.LeaveChapter()
	}
}

func (m *Module) BeforeLeave() {
	if m.checkEnabled() {
		m.check.LeaveChapter()
	}
}

func (m *Module) ChapterDirty(string) bool { return false }
func (m *Module) DiscardChapter(string)    {}
func (m *Module) SaveEdits() error         { return nil }

func (m *Module) LeaveQuestion(then func()) bool {
	if !m.proposeEnabled() {
		return false
	}
	return m.propose.Leave(then)
}

func (m *Module) RefreshViewState() error {
	if !m.active {
		return nil
	}
	if m.talkEnabled() {
		if err := m.talk.Refresh(); err != nil {
			return err
		}
	}
	if m.proposeEnabled() {
		return m.propose.RefreshViewState()
	}
	return nil
}

func (m *Module) PaneChanged(tab string) {
	if m.talkEnabled() {
		m.talk.PaneChanged(tab)
	}
}

func (m *Module) Activities() []modules.Activity {
	if !m.talkEnabled() {
		return nil
	}
	return []modules.Activity{m.talk.Activity()}
}

func (m *Module) TranslateError(err error, reason func(error) string) (string, bool) {
	if text, ok := formErrorText(err, reason); ok {
		return text, true
	}
	return aitext.Translate(err, reason)
}

// Test inspection helpers (for unit and integration tests).
func (m *Module) TalkPanel() *talk.Panel       { return &m.talk }
func (m *Module) ProposeView() *propose.View   { return &m.propose }
func (m *Module) DraftView() *draft.View       { return &m.draft }
func (m *Module) PredictView() *predict.View   { return &m.predict }
func (m *Module) CheckPanel() *check.Panel     { return &m.check }
func (m *Module) UsageView() *usage.View       { return &m.usage }
func (m *Module) Backend() backend.Backend     { return m.backend }

// SetBackend swaps the module's active backend and updates all sub-features.
func (m *Module) SetBackend(b backend.Backend) {
	m.backend = b
	m.bindBackend(b)
	m.talk.SetBackend(b)
	m.draft.SetBackend(b)
	m.predict.SetBackend(b)
	m.check.SetBackend(b)
	m.usage.SetBackend(b)
}

func (m *Module) bindBackend(b backend.Backend) {
	if b == nil {
		return
	}
	b.BindSwitch(func() bool { return m.active })
	if binder, ok := b.(interface {
		BindSelections(func(*workspace.Store) (workspace.Selection, workspace.Selection))
	}); ok {
		binder.BindSelections(func(st *workspace.Store) (workspace.Selection, workspace.Selection) {
			if st == nil {
				return workspace.Selection{}, workspace.Selection{}
			}
			if m.host != nil && m.host.Store() == st {
				return m.host.ModelSelections()
			}
			p := prefs.Load(st.StatePath())
			return p.Discussion, p.WritingModel
		})
	}
	if observer, ok := b.(interface {
		BindCalls(func() func(backend.Call))
	}); ok {
		observer.BindCalls(func() func(backend.Call) {
			return func(call backend.Call) {
				if m.usageEnabled() {
					m.usage.RecordCall(call)
				}
			}
		})
	}
}
