package desk

import (
	"bytes"
	"encoding/json"
	"maps"

	"writer/config"
	"writer/prefs"
)

// moduleStore backs modules.SwitchStore and modules.StorageHost using
// settings.json for machine-local data and .inkgo/state.json for open books.
type moduleStore struct {
	app    *App
	report func(error)
}

func newModuleStore(a *App, report func(error)) *moduleStore {
	return &moduleStore{app: a, report: report}
}

func (s *moduleStore) LoadLocalOff() ([]string, error) {
	s.app.settingsMu.Lock()
	defer s.app.settingsMu.Unlock()
	s.app.loadMachineSettingsLocked(s.report)
	return append([]string(nil), s.app.machineSettings.Off...), nil
}

func (s *moduleStore) SaveLocalOff(off []string) error {
	s.app.settingsMu.Lock()
	defer s.app.settingsMu.Unlock()
	s.app.loadMachineSettingsLocked(s.report)
	old := s.app.machineSettings.Off
	s.app.machineSettings.Off = append([]string(nil), off...)
	if err := s.app.saveMachineSettingsLocked(); err != nil {
		s.app.machineSettings.Off = old
		return err
	}
	return nil
}

func (s *moduleStore) LoadBookSwitches(dir string) (map[string]bool, error) {
	if dir == "" {
		return map[string]bool{}, nil
	}
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(config.BookStatePath(dir), s.report)
	return copyBookSwitches(p.Switches), nil
}

func (s *moduleStore) SaveBookSwitches(dir string, switches map[string]bool) error {
	if dir == "" {
		return nil
	}
	path := config.BookStatePath(dir)
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(path, s.report)
	p.Switches = copyBookSwitches(switches)
	return s.app.writePrefsLocked(p, path)
}

func (s *moduleStore) LoadSetting(bookScoped bool, moduleID string) ([]byte, bool) {
	if !bookScoped {
		s.app.settingsMu.Lock()
		defer s.app.settingsMu.Unlock()
		s.app.loadMachineSettingsLocked(s.report)
		data, ok := s.app.machineSettings.ModuleSettings[moduleID]
		return append([]byte(nil), data...), ok
	}
	if s.app.Store == nil {
		return nil, false
	}
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(s.app.Store.StatePath(), s.report)
	data, ok := p.ModuleSettings[moduleID]
	return append([]byte(nil), data...), ok
}

func (s *moduleStore) SaveSetting(bookScoped bool, moduleID string, data []byte) {
	if !bookScoped {
		s.app.settingsMu.Lock()
		defer s.app.settingsMu.Unlock()
		s.app.loadMachineSettingsLocked(s.report)
		if s.app.machineSettings.ModuleSettings == nil {
			s.app.machineSettings.ModuleSettings = map[string]json.RawMessage{}
		}
		old, existed := s.app.machineSettings.ModuleSettings[moduleID]
		s.app.machineSettings.ModuleSettings[moduleID] = append(json.RawMessage(nil), data...)
		if err := s.app.saveMachineSettingsLocked(); err != nil {
			if existed {
				s.app.machineSettings.ModuleSettings[moduleID] = old
			} else {
				delete(s.app.machineSettings.ModuleSettings, moduleID)
			}
			if s.report != nil {
				s.report(err)
			}
		}
		return
	}
	if s.app.Store == nil {
		return
	}
	path := s.app.Store.StatePath()
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(path, s.report)
	if p.ModuleSettings == nil {
		p.ModuleSettings = map[string]json.RawMessage{}
	}
	p.ModuleSettings[moduleID] = append(json.RawMessage(nil), data...)
	if err := s.app.writePrefsLocked(p, path); err != nil && s.report != nil {
		s.report(err)
	}
}

func (s *moduleStore) LoadBookState(moduleID string) map[string]json.RawMessage {
	if s.app.Store == nil {
		return nil
	}
	p := s.app.readPrefs(s.app.Store.StatePath())
	var state map[string]json.RawMessage
	_ = json.Unmarshal(p.Extensions[moduleID], &state)
	return state
}

func (s *moduleStore) SaveBookState(moduleID string, state map[string]json.RawMessage) {
	if s.app.Store == nil {
		return
	}
	path := s.app.Store.StatePath()
	s.app.stateMu.Lock()
	p := s.app.readPrefsLocked(path, s.report)
	if p.Extensions == nil {
		p.Extensions = map[string]json.RawMessage{}
	}
	raw, _ := json.Marshal(state)
	if bytes.Equal(p.Extensions[moduleID], raw) {
		s.app.stateMu.Unlock()
		return
	}
	p.Extensions[moduleID] = raw
	err := s.app.writePrefsLocked(p, path)
	s.app.stateMu.Unlock()
	s.app.warn(err)
}

func (s *moduleStore) readBookPrefsLocked(path string) prefs.Prefs {
	return s.app.readPrefsLocked(path, s.report)
}

func copyBookSwitches(v map[string]bool) map[string]bool {
	out := map[string]bool{}
	maps.Copy(out, v)
	return out
}
