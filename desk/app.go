package desk

import (
	"path/filepath"
	"time"

	"writer/config"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/workspace"
)

// flashFor is how long an entry a talk just noted stays tinted.
const flashFor = 3 * time.Second

type App struct {
	Shell
	WorkSession
	Settings

	// Core absorbed features
	find   findView
	trash  trashView
	cats   catsPage
	export exportDialog

	aiWasOn bool
	aiOff   []func()

	modViews   moduleViews
	modules    *modules.Registry
	modStore   *moduleStore
	modNotices moduleNotices
}

// New assembles the host with a stable machine configuration location and an
// explicit module list. The shelf and module switches live beside it.
func New(configFile string, mods ...modules.Module) *App {
	a := &App{
		Shell: Shell{
			light: kit.LightPalette(),
			dark:  kit.DarkPalette(),
		},
		WorkSession: WorkSession{
			genre: "网文",
			flash: map[string]time.Time{},
		},
		Settings: Settings{
			configFile:      configFile,
			machineSettings: config.DefaultSettings(),
		},
	}
	a.status.Translate = a.errText
	a.pal = a.light
	a.initPages()
	a.initTabs()
	a.aiOff = []func(){
		func() {
			if a.cancel != nil {
				a.cancel()
			}
		},
		func() {
			if st := a.modules.Story(); st != nil {
				st.CloseWaitingEntries()
			}
		},
		a.status.Clear,
	}
	if configFile != "" {
		a.settingsFile = config.SettingsPath(filepath.Dir(configFile))
		a.loadMachineSettings(a.SetError)
		a.loadShelf()
	}
	a.initModules(mods)
	a.ranNoGPU = a.machineSettings.NoGPU
	return a
}

func (a *App) Open(path string) error {
	s, err := workspace.Open(path)
	if err != nil {
		return openBookError{book: filepath.Base(path), err: err}
	}
	return a.attach(s, path, false)
}

// attach makes s the current work, starting a session when it has none.
func (a *App) attach(s *workspace.Store, path string, fresh bool) error {
	if a.Store != nil {
		a.leaveWork()
		a.Store.Close()
	} else if a.modules != nil {
		a.modules.Close()
	}
	a.Store, a.path = s, path
	a.book = book.Open(s)
	a.remember(true)
	a.resetView()
	if err := a.modules.Open(s.Root()); err != nil {
		return err
	}
	a.syncModules()
	a.loadPrefs()

	return a.refresh()
}

func (a *App) resetView() {
	a.resetSessionState()
	a.resetPrefs()
	a.closeFind()
	a.trash.reset()
	a.cats.reset()
	a.export.reset()
	a.page, a.shown, a.offAway = pageTalk, pageTalk, false
}

// closeWork returns to the welcome page, with its form cleared so a new work
// does not inherit the last one's folder or name.
func (a *App) closeWork() {
	a.leaveWork()
	a.SetError(a.Store.Close())
	a.Store = nil
	a.book = nil
	a.path, a.name = "", ""
	a.resetView()
	// Close ended the book sessions; shelf features run with no book.
	a.warn(a.modules.Open(""))
	a.syncModules()
	a.lookForBooks()
}

func (a *App) Close() error {
	if a.cancel != nil {
		a.cancel()
	}
	a.leaveWork()
	a.reqWG.Wait()
	a.settleRequest()
	a.resetPrefs()
	a.workEpoch++
	// Window shutdown exits the process. A cancelled worker may still be
	// saving what it already has, so leave the store open for it.
	if a.Store != nil && a.busy == "" {
		return a.Store.Close()
	}
	return nil
}

// leaveWork leaves the store open for each caller to close; Close keeps it for a busy worker.
func (a *App) leaveWork() {
	defer func() {
		if a.modules != nil {
			a.modules.Close()
		}
	}()
	if a.Store == nil {
		return
	}
	a.flush()
	a.keepUnsettled()
	a.remember(false)
	a.moduleLeave()
}

func (a *App) refresh() error {
	if a.Store == nil {
		return nil
	}
	if err := a.book.ReloadSetting(); err != nil {
		return err
	}
	return a.refreshFromSetting()
}

// refreshFromSetting notifies active modules after a setting reload.
func (a *App) refreshFromSetting() error {
	if a.Store == nil {
		return nil
	}
	return a.moduleRefreshViewState()
}

func (a *App) categoriesChanged() error {
	if err := a.book.ReloadSetting(); err != nil {
		return err
	}
	return a.refreshFromSetting()
}

// openBookError retains the original cause while localizing the application message.
type openBookError struct {
	book string
	err  error
}

func (e openBookError) Error() string { return locales.AppOpenBookFailed(e.book, e.err.Error()) }

func (e openBookError) Unwrap() error { return e.err }
