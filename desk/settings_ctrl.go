package desk

import (
	"fmt"
	"sync"

	"writer/config"
	"writer/locales"
)

// Settings owns machine-local settings persistence and the settings dialog state.
type Settings struct {
	configFile       string
	settingsMu       sync.Mutex
	settingsFile     string
	settingsLoaded   bool
	machineSettings  config.Settings
	settingsRecovery *config.Recovery
	ranNoGPU         bool // machineSettings.NoGPU as the software opened, which cmd/inkgo draws by

	settings     settingsView
	prefTabs     tabTable[string]
	hostPrefTabs tabTable[string]
	modData      moduleDataCache
}

// Locale returns the language selected on this machine, empty for the system.
func (s *Settings) Locale() string { return s.machineSettings.Locale }

// NoGPU reports whether this machine draws the window without the GPU;
// cmd/inkgo asks before the window draws.
func (s *Settings) NoGPU() bool { return offerNoGPU && s.machineSettings.NoGPU }

// Theme is the appearance chosen on this machine: "light", "dark", or
// empty to follow the system.
func (s *Settings) Theme() string { return s.machineSettings.Theme }

// Zoom is the content scale chosen on this machine; zero means actual size.
func (s *Settings) Zoom() float32 {
	if s.machineSettings.Zoom == 0 {
		return 1
	}
	return s.machineSettings.Zoom
}

func (s *Settings) loadMachineSettings(report func(error)) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	s.loadMachineSettingsLocked(report)
}

func (s *Settings) loadMachineSettingsLocked(report func(error)) {
	if s.settingsLoaded {
		return
	}
	s.settingsLoaded = true
	if s.settingsFile == "" {
		s.machineSettings = config.DefaultSettings()
		return
	}
	loaded, _, rec, err := config.LoadSettings(s.settingsFile)
	if err != nil {
		s.machineSettings = loaded
		s.settingsRecovery = rec
		if report != nil {
			report(fmt.Errorf("%s", locales.ExtFileUnreadable(err.Error())))
		}
		return
	}
	s.machineSettings = loaded
	s.settingsRecovery = nil
}

func (s *Settings) saveMachineSettings() error {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	return s.saveMachineSettingsLocked()
}

func (s *Settings) saveMachineSettingsLocked() error {
	if s.settingsFile == "" {
		return nil
	}
	err := s.machineSettings.Save(s.settingsFile, s.settingsRecovery)
	if err == nil {
		s.settingsRecovery = nil
	}
	return err
}
