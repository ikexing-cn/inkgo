package desk

import (
	"fmt"

	"writer/config"
	"writer/locales"
	"writer/prefs"
)

func (a *App) loadPrefs() {
	path := a.Store.StatePath()
	a.stateMu.Lock()
	p := a.readPrefsLocked(path, a.extensionError)
	a.discussionSel, a.writingSel, a.selectionsLoaded = p.Discussion, p.WritingModel, true
	a.stateMu.Unlock()
	if p.Unreadable() {
		a.warn(fmt.Errorf("preferences could not be read; using defaults: %s", path))
	}
	a.doc.hidden = p.SettingHidden
	a.sideHidden = p.SideHidden
	a.write.node, a.write.tabs, a.write.blank = p.Chapter, p.Tabs, p.Blank && p.Chapter == ""
	a.leftWriting = p.Writing
	if p.Writing {
		a.page = pageWrite
	}
	a.write.carets, a.write.size = p.Carets, p.TextSize
	a.write.ignored = map[string]bool{}
	for _, k := range p.Ignored {
		a.write.ignored[k] = true
	}
	a.write.ignoredVer++
	a.doc.width, a.doc.tab = p.PanelWidth, paneTab(p.PaneTab)
	known := false
	for _, tab := range a.paneTabs {
		known = known || tab.id == a.doc.tab
	}
	if !known {
		a.doc.tab = paneMargin
	}
}

func (a *App) savePrefs() error {
	a.extensions.SaveStates()
	path := a.Store.StatePath()
	a.stateMu.Lock()
	old := a.readPrefsLocked(path, a.extensionError)
	disc, writ := old.Discussion, old.WritingModel
	if a.selectionsLoaded {
		disc, writ = a.discussionSel, a.writingSel
	}
	p := prefs.Prefs{
		SettingHidden:  a.doc.hidden,
		SideHidden:     a.sideHidden,
		Chapter:        a.write.node,
		Tabs:           a.write.tabs,
		Blank:          a.write.blank,
		Writing:        a.leftWriting,
		PanelWidth:     a.doc.width,
		PaneTab:        string(a.doc.tab),
		Carets:         a.write.carets,
		TextSize:       a.write.size,
		Ignored:        a.write.ignoredKeys(),
		Discussion:     disc,
		WritingModel:   writ,
		Switches:       old.Switches,
		ModuleSettings: old.ModuleSettings,
		Extensions:     old.Extensions,
	}
	err := a.writePrefsLocked(p, path)
	a.stateMu.Unlock()
	a.warn(err)
	return err
}

func (a *App) readPrefs(path string) prefs.Prefs {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	return a.readPrefsLocked(path, a.extensionError)
}

func (a *App) readPrefsLocked(path string, report func(error)) prefs.Prefs {
	p := prefs.Load(path)
	if p.Unreadable() {
		if a.prefsRecovery == nil {
			a.prefsRecovery = map[string]*config.Recovery{}
		}
		if _, exists := a.prefsRecovery[path]; !exists {
			a.prefsRecovery[path] = p.Recovery()
		}
		if a.stateUnreadable == nil {
			a.stateUnreadable = map[string]bool{}
		}
		if !a.stateUnreadable[path] {
			a.stateUnreadable[path] = true
			if report != nil {
				report(fmt.Errorf("%s", locales.ExtFileUnreadable(path)))
			}
		}
	}
	return p
}

func (a *App) writePrefs(p prefs.Prefs, path string) error {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	return a.writePrefsLocked(p, path)
}

func (a *App) writePrefsLocked(p prefs.Prefs, path string) error {
	if rec := a.prefsRecovery[path]; rec != nil {
		if err := rec.Preserve(); err != nil {
			return err
		}
		delete(a.prefsRecovery, path)
	}
	err := p.Save(path)
	if err == nil && a.stateUnreadable != nil {
		delete(a.stateUnreadable, path)
	}
	return err
}

func (a *App) loadMachineSettings(report func(error)) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	a.loadMachineSettingsLocked(report)
}

func (a *App) loadMachineSettingsLocked(report func(error)) {
	if a.settingsLoaded {
		return
	}
	a.settingsLoaded = true
	if a.settingsFile == "" {
		a.machineSettings = config.DefaultSettings()
		return
	}
	s, _, rec, err := config.LoadSettings(a.settingsFile)
	if err != nil {
		a.machineSettings = s
		a.settingsRecovery = rec
		if report != nil {
			report(fmt.Errorf("%s", locales.ExtFileUnreadable(err.Error())))
		}
		return
	}
	a.machineSettings = s
	a.settingsRecovery = nil
}

func (a *App) saveMachineSettings() error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	return a.saveMachineSettingsLocked()
}

func (a *App) saveMachineSettingsLocked() error {
	if a.settingsFile == "" {
		return nil
	}
	err := a.machineSettings.Save(a.settingsFile, a.settingsRecovery)
	if err == nil {
		a.settingsRecovery = nil
	}
	return err
}
