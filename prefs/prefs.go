package prefs

import (
	"encoding/json"
	"fmt"

	"writer/config"
	"writer/workspace"
)

// Prefs are the machine-local per-book state in <book>/.inkgo/state.json,
// which is kept out of version control and portable backups.
type Prefs struct {
	SettingHidden bool   `json:"setting_hidden"`
	SideHidden    bool   `json:"side_hidden,omitempty"` // the sidebar is put away
	Chapter       string `json:"chapter,omitempty"`     // the node last open
	// Tabs are the nodes open in tabs, left to right; Chapter is the one shown.
	Tabs []string `json:"tabs,omitempty"`
	// Blank says the author closed every tab: none opens by itself.
	Blank bool `json:"blank,omitempty"`
	// Writing reopens the work on the writing page, where it was left.
	Writing bool `json:"writing,omitempty"`
	// The right column's width and selected tab.
	PanelWidth float32 `json:"panel_width,omitempty"`
	PaneTab    string  `json:"pane_tab,omitempty"`
	// Carets is where the caret was left in each chapter, by ID.
	Carets map[string]int `json:"carets,omitempty"`
	// TextSize is the size of the chapters' text, or 0 for the default.
	TextSize int `json:"text_size,omitempty"`
	// Ignored are the keys of the pending things the author ignored.
	Ignored []string `json:"ignored,omitempty"`
	// Discussion and WritingModel hold this machine's per-book AI model selections.
	Discussion   workspace.Selection `json:"discussion,omitempty"`
	WritingModel workspace.Selection `json:"writing_model,omitempty"`
	// Switches holds per-book module on/off overrides.
	Switches map[string]bool `json:"switches,omitempty"`
	// ModuleSettings preserves each module's opaque per-book settings, even while off.
	ModuleSettings map[string]json.RawMessage `json:"module_settings,omitempty"`
	// Extensions preserves each module's opaque view/UI preferences, even while off.
	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`

	unreadable bool
	recovery   *config.Recovery
}

// Load reads <book>/.inkgo/state.json from path using strict JSON decoding.
// Missing or unreadable files fall back to Writing: true; unreadable files
// carry a Recovery so Save preserves the corrupt original before replacing it.
func Load(path string) Prefs {
	var p Prefs
	missing, err := config.LoadJSON(path, &p)
	if missing {
		return Prefs{Writing: true}
	}
	if err != nil {
		return Prefs{Writing: true, unreadable: true, recovery: config.NewRecovery(path)}
	}
	if err := p.validate(); err != nil {
		return Prefs{Writing: true, unreadable: true, recovery: config.NewRecovery(path)}
	}
	return p
}

// Save validates p, preserves any unreadable original once, and writes
// formatted JSON atomically with 0700/0600 permissions.
func (p Prefs) Save(path string) error {
	if err := p.validate(); err != nil {
		return err
	}
	if err := p.PreserveUnreadable(path); err != nil {
		return err
	}
	return config.WriteJSON(path, p)
}

func (p Prefs) validate() error {
	if err := workspace.ValidateSelection(p.Discussion); err != nil {
		return fmt.Errorf("discussion: %w", err)
	}
	if err := workspace.ValidateSelection(p.WritingModel); err != nil {
		return fmt.Errorf("writing_model: %w", err)
	}
	return nil
}

// Unreadable reports whether loading used defaults after a read, decode, or validation failure.
func (p Prefs) Unreadable() bool { return p.unreadable }

// Recovery returns the one-shot corrupt-file recovery guard if p was unreadable.
func (p Prefs) Recovery() *config.Recovery { return p.recovery }

// PreserveUnreadable moves an unreadable original beside its replacement once.
// A failed move prevents saving, including after a transient read failure.
func (p Prefs) PreserveUnreadable(path string) error {
	if !p.unreadable {
		return nil
	}
	if p.recovery != nil {
		return p.recovery.Preserve()
	}
	return config.PreserveUnreadable(path)
}
