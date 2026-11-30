package config

import (
	"encoding/json"
	"fmt"
	"math"
)

// Schema is the current version of settings.json.
const Schema = 1

// Settings holds machine-local preferences and global module state in
// <UserConfigDir>/inkgo/settings.json.
type Settings struct {
	Schema         int                        `json:"schema"`
	Theme          string                     `json:"theme,omitempty"`
	Locale         string                     `json:"locale,omitempty"`
	Zoom           float32                    `json:"zoom,omitempty"`
	NoGPU          bool                       `json:"no_gpu,omitempty"`
	Off            []string                   `json:"off,omitempty"`
	Injections     map[string]json.RawMessage `json:"injections,omitempty"`
	ModuleSettings map[string]json.RawMessage `json:"module_settings,omitempty"`
}

// DefaultSettings returns the default machine-local settings for schema v1.
func DefaultSettings() Settings {
	return Settings{Schema: Schema}
}

// LoadSettings loads settings.json from path using strict JSON decoding.
// When the file is missing, it returns DefaultSettings(), fresh=true, nil, nil.
// On any read, decode, or validation failure, it returns a non-nil Recovery
// so the caller can preserve the corrupt original before saving defaults.
func LoadSettings(path string) (s Settings, fresh bool, recovery *Recovery, err error) {
	missing, err := LoadJSON(path, &s)
	if missing {
		return DefaultSettings(), true, nil, nil
	}
	if err != nil {
		return DefaultSettings(), false, NewRecovery(path), err
	}
	if err := s.validate(); err != nil {
		return DefaultSettings(), false, NewRecovery(path), fmt.Errorf("%s: %w", path, err)
	}
	if s.Zoom != 0 {
		s.Zoom = NearestZoom(s.Zoom)
	}
	return s, false, nil, nil
}

// Save validates s, preserves any unreadable original guarded by recovery,
// and atomically writes s to path as formatted JSON with 0600 permissions.
func (s Settings) Save(path string, recovery *Recovery) error {
	if s.Schema == 0 {
		s.Schema = Schema
	}
	if err := s.validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := recovery.Preserve(); err != nil {
		return err
	}
	return writeJSONBytes(path, b)
}

func (s Settings) validate() error {
	if s.Schema != Schema {
		return fmt.Errorf("unsupported schema %d", s.Schema)
	}
	if s.Theme != "" && s.Theme != "light" && s.Theme != "dark" {
		return fmt.Errorf("unknown theme %q", s.Theme)
	}
	return nil
}

// ZoomSteps returns the supported UI content scale steps from 50% to 200%.
func ZoomSteps() []float32 {
	return []float32{0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}
}

// NearestZoom snaps z to the closest supported zoom step; zero means actual size (1).
func NearestZoom(z float32) float32 {
	if z == 0 {
		return 1
	}
	steps := ZoomSteps()
	best := steps[0]
	for _, step := range steps[1:] {
		if math.Abs(float64(z-step)) < math.Abs(float64(z-best)) {
			best = step
		}
	}
	return best
}
