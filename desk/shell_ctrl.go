package desk

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/shelf"
)

// Shell owns window chrome, title bar, page navigation, menu/toast/error UI,
// window callbacks, and shelf/book dialogs.
type Shell struct {
	// PickFolder shows a native folder dialog; it runs off the UI thread.
	// Nil hides the browse buttons (tests, platforms without dialogs).
	PickFolder func(title string) (string, error)
	// SaveFile asks where to save a file named name, off the UI thread;
	// nil saves exports into the work's 导出 folder.
	SaveFile func(title, name string) (string, error)
	// Reveal shows a folder in the system's file manager; nil hides it.
	Reveal func(path string) error
	// SetTitle names the window, reporting false when there is no window
	// yet to name; nil leaves the title as it is.
	SetTitle func(title string) bool
	// MenuChanged gets the system menu as each frame leaves it, on the view
	// thread; nil where there is no system menu (see system_menu.go).
	MenuChanged func([]SystemMenuItem)
	// Appearance applies the appearance chosen: "light", "dark", or empty
	// to follow the system. cmd/inkgo hands it to the window.
	Appearance func(string)
	// ZoomFits says whether the current display can hold the window at z.
	// Nil, every step fits. cmd/inkgo supplies the display's cached work area.
	ZoomFits func(float32) bool
	// ZoomChanged asks the host to resize the window outside the frame.
	ZoomChanged func(float32)
	// Relaunch closes the software and opens it again, on the same work.
	// cmd/inkgo hands it mygo's; nil, the settings only say that a change
	// waits for the software to open again.
	Relaunch func()
	// SetLocale applies a language chosen in settings through the window host.
	SetLocale func(string)

	// Window callbacks only touch these atomics. View consumes the return
	// signal, even when blur and focus both happened between two frames.
	windowInactive atomic.Bool
	windowReturned atomic.Bool
	nativeMenu     systemMenuQueue
	titled         string // the window title last set
	// localeRevision counts the language changes LocaleChanged heard, from
	// mygo's main thread; caches of words keep the one they were built at.
	localeRevision atomic.Uint64
	// localeShown is the revision the window title was last set at.
	localeShown uint64

	light, dark *kit.Palette
	pal         *kit.Palette
	fold        foldState
	sideHidden  bool // the author put the sidebar away
	bar         barState
	menu        kit.MenuState
	keysOpen    bool // the shortcuts shown

	page         page
	pages        []pageView
	pageOrder    []page
	pageIDs      map[string]page
	paneTabs     tabTable[paneTab]
	hostPaneTabs tabTable[paneTab]
	offFrom      page // the page of the AI the prose took the place of as the AI was turned off,
	offAway      bool // while there is one
	shown        page // the page the last frame showed

	toastShown map[string]string // what each toast shows, by its id
	toastsOpen bool              // the folded toasts opened
	status     kit.Status        // the error, the failures, and what the toasts say
	// ErrorText contains translators registered by application features.
	ErrorText []ErrorTranslator

	shelf shelf.Shelf
	books shelfView
}

// SetError shows err in a toast until the author closes it; nil clears it.
func (s *Shell) SetError(err error) { s.status.SetError(err) }

// errorText is the error shown, as text; "" when there is none.
func (s *Shell) errorText() string { return s.status.ErrorText() }

// warn shows err, leaving an error shown alone when there is none.
func (s *Shell) warn(err error) { s.status.Warn(err) }

// LocaleChanged schedules translated state to be refreshed on the view thread.
// MyGo calls listeners on its main thread, independently of drawing a frame.
func (s *Shell) LocaleChanged() { s.localeRevision.Add(1) }

// QueueSystemMenu may be called on the main thread. It retains no frame objects.
func (s *Shell) QueueSystemMenu(id string) {
	s.nativeMenu.mu.Lock()
	s.nativeMenu.ids = append(s.nativeMenu.ids, id)
	s.nativeMenu.mu.Unlock()
}

func (s *Shell) dropMenu(c *ui.Context, b ui.Element, key string, place func(ui.Element), build func(*kit.Menu)) {
	s.menu.DropMenu(c, s.pal, b, key, place, build)
}

func (s *Shell) treeShown() bool { return s.pages[s.page].sidebar == nil }
