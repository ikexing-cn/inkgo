package desk

import (
	"fmt"

	"writer/prefs"
)

func (a *App) loadPrefs() {
	path := a.Store.StatePath()
	a.stateMu.Lock()
	p := a.readPrefsLocked(path, a.moduleError)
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
	if a.modules != nil {
		a.modules.SaveStates()
	}
	path := a.Store.StatePath()
	a.stateMu.Lock()
	old := a.readPrefsLocked(path, a.moduleError)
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
	return a.readPrefsLocked(path, a.moduleError)
}
