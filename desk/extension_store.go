package desk

import (
	"encoding/json"
	"maps"

	"writer/config"
	"writer/ext"
)

type extensionStore struct {
	app    *App
	report func(error)
}

func newExtensionStore(root string, report func(error)) *extensionStore {
	a := &App{machineSettings: config.DefaultSettings()}
	if root != "" {
		a.settingsFile = config.SettingsPath(root)
	}
	return &extensionStore{app: a, report: report}
}

func newAppExtensionStore(a *App, report func(error)) *extensionStore {
	return &extensionStore{app: a, report: report}
}

func (s *extensionStore) Load(b ext.Book, id string) ([]byte, bool) {
	if b.Dir == "" {
		s.app.settingsMu.Lock()
		defer s.app.settingsMu.Unlock()
		s.app.loadMachineSettingsLocked(s.report)
		data, ok := s.app.machineSettings.ModuleSettings[id]
		return append([]byte(nil), data...), ok
	}
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(config.BookStatePath(b.Dir), s.report)
	data, ok := p.ModuleSettings[id]
	return append([]byte(nil), data...), ok
}

func (s *extensionStore) Save(b ext.Book, id string, data []byte) {
	if b.Dir == "" {
		s.app.settingsMu.Lock()
		defer s.app.settingsMu.Unlock()
		s.app.loadMachineSettingsLocked(s.report)
		if s.app.machineSettings.ModuleSettings == nil {
			s.app.machineSettings.ModuleSettings = map[string]json.RawMessage{}
		}
		old, existed := s.app.machineSettings.ModuleSettings[id]
		s.app.machineSettings.ModuleSettings[id] = append(json.RawMessage(nil), data...)
		if err := s.app.saveMachineSettingsLocked(); err != nil {
			if existed {
				s.app.machineSettings.ModuleSettings[id] = old
			} else {
				delete(s.app.machineSettings.ModuleSettings, id)
			}
			if s.report != nil {
				s.report(err)
			}
		}
		return
	}
	path := config.BookStatePath(b.Dir)
	s.app.stateMu.Lock()
	defer s.app.stateMu.Unlock()
	p := s.app.readPrefsLocked(path, s.report)
	if p.ModuleSettings == nil {
		p.ModuleSettings = map[string]json.RawMessage{}
	}
	p.ModuleSettings[id] = append(json.RawMessage(nil), data...)
	if err := s.app.writePrefsLocked(p, path); err != nil && s.report != nil {
		s.report(err)
	}
}

type localExtensions struct{ s *extensionStore }

func (l localExtensions) Load() ([]string, error) {
	l.s.app.settingsMu.Lock()
	defer l.s.app.settingsMu.Unlock()
	l.s.app.loadMachineSettingsLocked(l.s.report)
	return append([]string(nil), l.s.app.machineSettings.Off...), nil
}

func (l localExtensions) Save(off []string) error {
	l.s.app.settingsMu.Lock()
	defer l.s.app.settingsMu.Unlock()
	l.s.app.loadMachineSettingsLocked(l.s.report)
	old := l.s.app.machineSettings.Off
	l.s.app.machineSettings.Off = append([]string(nil), off...)
	if err := l.s.app.saveMachineSettingsLocked(); err != nil {
		l.s.app.machineSettings.Off = old
		return err
	}
	return nil
}

type bookExtensions struct{ s *extensionStore }

func (l bookExtensions) Load(b ext.Book) (map[string]bool, error) {
	if b.Dir == "" {
		return map[string]bool{}, nil
	}
	l.s.app.stateMu.Lock()
	defer l.s.app.stateMu.Unlock()
	p := l.s.app.readPrefsLocked(config.BookStatePath(b.Dir), l.s.report)
	return copyBookSwitches(p.Switches), nil
}

func (l bookExtensions) Save(b ext.Book, v map[string]bool) error {
	if b.Dir == "" {
		return nil
	}
	path := config.BookStatePath(b.Dir)
	l.s.app.stateMu.Lock()
	defer l.s.app.stateMu.Unlock()
	p := l.s.app.readPrefsLocked(path, l.s.report)
	p.Switches = copyBookSwitches(v)
	return l.s.app.writePrefsLocked(p, path)
}

func copyBookSwitches(v map[string]bool) map[string]bool {
	out := map[string]bool{}
	maps.Copy(out, v)
	return out
}

type injectionExtensions struct{ s *extensionStore }

func (l injectionExtensions) Load() (map[string]ext.InjectionPreference, error) {
	l.s.app.settingsMu.Lock()
	defer l.s.app.settingsMu.Unlock()
	l.s.app.loadMachineSettingsLocked(l.s.report)
	out := map[string]ext.InjectionPreference{}
	for k, raw := range l.s.app.machineSettings.Injections {
		var p ext.InjectionPreference
		if err := json.Unmarshal(raw, &p); err != nil {
			if l.s.report != nil {
				l.s.report(err)
			}
			continue
		}
		out[k] = p
	}
	return out, nil
}

func (l injectionExtensions) Save(v map[string]ext.InjectionPreference) error {
	l.s.app.settingsMu.Lock()
	defer l.s.app.settingsMu.Unlock()
	l.s.app.loadMachineSettingsLocked(l.s.report)
	encoded := make(map[string]json.RawMessage, len(v))
	for k, p := range v {
		p.Order = append([]string(nil), p.Order...)
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		encoded[k] = data
	}
	old := l.s.app.machineSettings.Injections
	l.s.app.machineSettings.Injections = encoded
	if err := l.s.app.saveMachineSettingsLocked(); err != nil {
		l.s.app.machineSettings.Injections = old
		return err
	}
	return nil
}
