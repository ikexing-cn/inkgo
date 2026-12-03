// Package extras provides Inkgo's compiled-in extras module, combining the
// mobile reading preview and daily word goal tracking.
package extras

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules"
	"writer/modules/extras/extrastext"
)

// Config persists extras sub-feature toggles and phone typesetting preferences.
type Config struct {
	DisablePhone bool        `json:"disable_phone,omitempty"`
	DisableGoal  bool        `json:"disable_goal,omitempty"`
	Typesetting  Typesetting `json:"typesetting,omitempty"`
}

// Module implements modules.Module and contributes phone preview and daily word goal.
type Module struct {
	host    modules.Host
	session *modules.Session
	cfg     Config
	Phone   PhonePanel
	Goal    GoalPage
}

// New creates an independent extras module controller.
func New() *Module {
	return &Module{}
}

func (m *Module) Meta() modules.Meta {
	return modules.Meta{
		ID:         "extras",
		Order:      40,
		BookSwitch: true,
		Name:       extrastext.ModExtras,
		Desc:       extrastext.ModExtrasAbout,
	}
}

func (m *Module) Init(h modules.Host) error {
	m.host = h
	m.Phone.host = h
	m.Phone.load = m.loadTypesetting
	m.Phone.save = m.saveTypesetting
	m.Goal.host = h
	m.loadConfig()
	return nil
}

func (m *Module) Start(s *modules.Session) error {
	m.session = s
	m.loadConfig()
	m.Phone.resetForBook(s.Book().Dir)
	m.Goal.reset(m.host)
	if !m.cfg.DisableGoal && m.host != nil && m.host.Store() != nil {
		return m.Goal.load()
	}
	return nil
}

func (m *Module) Stop() {
	if !m.cfg.DisableGoal {
		m.Goal.rollAndPersist()
	}
	m.session = nil
	m.Phone.resetForBook("")
	m.Goal.reset(m.host)
}

func (m *Module) SaveState() {}

func (m *Module) loadConfig() {
	m.cfg = Config{Typesetting: defaultPhone()}
	if m.host == nil {
		return
	}
	if raw, ok := m.host.LoadSetting(false, "extras"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.cfg)
	}
}

func (m *Module) saveConfig() {
	if m.host == nil {
		return
	}
	if data, err := json.Marshal(m.cfg); err == nil {
		m.host.SaveSetting(false, "extras", data)
	}
}

func (m *Module) loadTypesetting() Typesetting {
	m.loadConfig()
	return normalizePhone(m.cfg.Typesetting)
}

func (m *Module) saveTypesetting(p Typesetting) {
	m.cfg.Typesetting = p
	m.saveConfig()
}

// Commands exposes the phone preview command when phone preview is enabled.
func (m *Module) Commands() []modules.Command {
	if m.cfg.DisablePhone {
		return nil
	}
	return []modules.Command{{
		ID:   "phone.open",
		Name: extrastext.CmdPhonePreview,
		Can: func() bool {
			if m.host == nil {
				return false
			}
			_, _, open := m.host.Chapter()
			return open
		},
		Run: func() {
			if m.host != nil {
				m.host.ShowPane("phone.preview")
			}
		},
		Menu: modules.MenuPosition{Menu: modules.MenuView, After: "focus"},
	}}
}

// PaneTabs contributes the phone preview tab when enabled.
func (m *Module) PaneTabs() []modules.PaneTab {
	if m.cfg.DisablePhone {
		return nil
	}
	return []modules.PaneTab{{
		ID:    "phone.preview",
		Key:   "phone.preview",
		Title: extrastext.PaneTabPreview,
		Draw:  m.Phone.View,
	}}
}

// BesideItems returns nil; extras contributes no beside-pane widgets.
func (m *Module) BesideItems() []modules.DrawItem { return nil }

// FooterItems returns nil; extras uses WordSuffix and WordPopover.
func (m *Module) FooterItems() []modules.DrawItem { return nil }

// TitleItems returns nil; extras contributes no title-bar widgets.
func (m *Module) TitleItems() []modules.DrawItem { return nil }

// WordSuffix returns today's progress suffix and tooltip when word goal is enabled.
func (m *Module) WordSuffix() *modules.CountSuffix {
	if m.cfg.DisableGoal {
		return nil
	}
	return &modules.CountSuffix{
		Text:    func() string { s, _ := m.Goal.suffix(""); return s },
		Tooltip: func(book string) string { _, s := m.Goal.suffix(book); return s },
	}
}

// WordPopover draws the daily word goal popover when word goal is enabled.
func (m *Module) WordPopover(c *ui.Context, anchor ui.Element, clicked bool) {
	if m.cfg.DisableGoal {
		return
	}
	m.Goal.popover(c, anchor, clicked)
}

// SettingsPages returns nil; extras settings live under Settings -> Modules.
func (m *Module) SettingsPages() []modules.SettingsPage { return nil }

// SettingsSections exposes internal sub-feature toggles inside Settings -> Modules -> Extras.
func (m *Module) SettingsSections() []modules.SettingsSection {
	return []modules.SettingsSection{{
		ID:   "extras.toggles",
		Draw: m.drawSettings,
	}}
}

// SettingsDetails returns nil.
func (m *Module) SettingsDetails() []modules.SettingsDetail { return nil }

func (m *Module) drawSettings(c *ui.Context) {
	pal := m.host.Colors()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		phoneOn := !m.cfg.DisablePhone
		if ui.Checkbox(c, &phoneOn, extrastext.ModPhone()).Label("extras-toggle-phone").Changed() {
			m.cfg.DisablePhone = !phoneOn
			m.saveConfig()
		}
		ui.Text(c, extrastext.ModPhoneAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)

		goalOn := !m.cfg.DisableGoal
		if ui.Checkbox(c, &goalOn, extrastext.ModGoal("character")).Label("extras-toggle-goal").Changed() {
			m.cfg.DisableGoal = !goalOn
			m.saveConfig()
			if goalOn && m.host != nil && m.host.Store() != nil {
				_ = m.Goal.load()
			}
		}
		ui.Text(c, extrastext.ModGoalAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
	})
}

// FrameTick rolls the daily word goal baseline at midnight when enabled.
func (m *Module) FrameTick(c *ui.Context) {
	if m.cfg.DisableGoal {
		return
	}
	m.Goal.rollAndPersist()
	c.After(time.Minute)
}

// SaveEdits rolls the daily word goal baseline before saving.
func (m *Module) SaveEdits() error {
	if !m.cfg.DisableGoal {
		m.Goal.rollAndPersist()
	}
	return nil
}

func (m *Module) WindowActivity(bool, bool)      {}
func (m *Module) ChapterOpened(string)           {}
func (m *Module) BeforeChapterChange()           {}
func (m *Module) BeforeLeave()                   {}
func (m *Module) ChapterDirty(string) bool       { return false }
func (m *Module) DiscardChapter(string)          {}
func (m *Module) LeaveQuestion(func()) bool      { return false }
func (m *Module) RefreshViewState() error        { return nil }
func (m *Module) PaneChanged(string)             {}
func (m *Module) Activities() []modules.Activity { return nil }
