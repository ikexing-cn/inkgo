package ai

import (
	"encoding/json"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules/ai/aitext"
)

// Settings stores machine-global sub-feature toggles and model data auto-sync preference.
type Settings struct {
	Talk       bool `json:"talk"`
	Continue   bool `json:"continue"`
	Draft      bool `json:"draft"`
	Propose    bool `json:"propose"`
	Check      bool `json:"check"`
	Usage      bool `json:"usage"`
	ModelsAuto bool `json:"models_auto"`
}

// DefaultSettings returns all AI sub-features and model auto-sync enabled.
func DefaultSettings() Settings {
	return Settings{
		Talk:       true,
		Continue:   true,
		Draft:      true,
		Propose:    true,
		Check:      true,
		Usage:      true,
		ModelsAuto: true,
	}
}

type bookSettings struct {
	ContinueAuto bool `json:"continue_auto"`
}

func (m *Module) loadSettings() {
	m.settings = DefaultSettings()
	m.bookSettings = bookSettings{}
	if m.host == nil {
		return
	}
	if raw, ok := m.host.LoadSetting(false, "ai"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.settings)
	}
	if raw, ok := m.host.LoadSetting(true, "ai"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.bookSettings)
	}
}

func (m *Module) saveSettings() {
	if m.host == nil {
		return
	}
	if b, err := json.Marshal(m.settings); err == nil {
		m.host.SaveSetting(false, "ai", b)
	}
}

func (m *Module) saveBookSettings() {
	if m.host == nil {
		return
	}
	if b, err := json.Marshal(m.bookSettings); err == nil {
		m.host.SaveSetting(true, "ai", b)
	}
}

// Settings returns a copy of the module's current sub-feature settings.
func (m *Module) Settings() Settings { return m.settings }

func (m *Module) talkEnabled() bool {
	return m.active && m.settings.Talk
}

func (m *Module) continueEnabled() bool {
	return m.active && m.settings.Continue
}

func (m *Module) draftEnabled() bool {
	if !m.active || !m.settings.Draft || !m.settings.Talk || m.host == nil {
		return false
	}
	st := m.host.Story()
	return st != nil && st.OutlinesEnabled()
}

func (m *Module) proposeEnabled() bool {
	return m.active && m.settings.Propose && m.settings.Talk
}

func (m *Module) checkEnabled() bool {
	if !m.active || !m.settings.Check || m.host == nil {
		return false
	}
	st := m.host.Story()
	return st != nil && st.LoreEnabled()
}

func (m *Module) usageEnabled() bool {
	return m.active && m.settings.Usage
}

// SetFeatures updates internal sub-feature toggles, cleanly stopping any disabled
// sub-feature or starting newly enabled ones when AI is active.
func (m *Module) SetFeatures(next Settings) {
	prev := m.settings
	m.settings = next
	m.saveSettings()
	if m.updates != nil {
		m.updates.SetEnabled(m.settings.ModelsAuto)
	}
	if !m.active {
		return
	}
	if prev.Talk && !next.Talk {
		m.talk.Stop()
		m.propose.Stop(false, true)
		m.draft.Stop()
	} else if !prev.Talk && next.Talk {
		prevStore := m.talk.Store
		_ = m.talk.Start()
		if m.host != nil && prevStore != m.host.Store() {
			m.talk.LoadState(m.host.LoadBookState("ai"))
		}
		if next.Propose {
			m.propose.Start()
		}
	}
	if prev.Propose && !next.Propose {
		m.propose.DropOff()
		m.propose.Stop(false, true)
	} else if !prev.Propose && next.Propose && next.Talk {
		m.propose.Start()
	}
	if prev.Draft && !next.Draft {
		m.draft.Stop()
	}
	if prev.Continue && !next.Continue {
		m.predict.Stop()
	} else if !prev.Continue && next.Continue {
		m.predict.Start()
	}
	if prev.Check && !next.Check {
		m.check.Stop()
	} else if !prev.Check && next.Check {
		prevOf := m.check.State.Of
		m.check.Start()
		if m.host != nil && prevOf != m.host.Store() {
			m.check.LoadState(m.host.LoadBookState("ai"))
		}
	}
	if prev.Usage && !next.Usage {
		m.usage.Stop()
	} else if !prev.Usage && next.Usage {
		m.usage.Start()
	}
	m.syncMargins()
}

func (m *Module) drawFeatureToggles(c *ui.Context) {
	if m.host == nil {
		return
	}
	pal := m.host.Colors()
	next := m.settings
	changed := false
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		toggle := func(val *bool, title, about, label string, disabled bool) {
			cb := ui.Checkbox(c, val, title).Label(label).Disabled(disabled)
			if disabled {
				cb.Opacity(kit.OpacityDisabled)
			}
			if cb.Changed() {
				changed = true
			}
			ui.Text(c, about).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
		}
		toggle(&next.Talk, aitext.ModTalk(), aitext.ModTalkAbout(), "ai-toggle-talk", false)
		toggle(&next.Propose, aitext.ModPropose(), aitext.ModProposeAbout(), "ai-toggle-propose", !next.Talk)
		toggle(&next.Draft, aitext.ModDraft(), aitext.ModDraftAbout(), "ai-toggle-draft", !next.Talk)
		toggle(&next.Continue, aitext.ModContinue(), aitext.ModContinueAbout(), "ai-toggle-continue", false)
		toggle(&next.Check, aitext.ModCheck(), aitext.ModCheckAbout(), "ai-toggle-check", false)
		toggle(&next.Usage, aitext.ModUsage(), aitext.ModUsageAbout(), "ai-toggle-usage", false)
	})
	if changed {
		m.SetFeatures(next)
	}
}
