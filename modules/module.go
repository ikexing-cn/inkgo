// Package modules defines strongly-typed interfaces between the Inkgo core
// host and the four compiled-in coarse modules (extras, backup, story, ai).
package modules

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"
	"writer/editor"
)

// Meta describes a compiled-in module's identity, ordering, and UI labels.
type Meta struct {
	ID         string
	Order      int
	BookSwitch bool
	Requires   []string
	Name       func() string
	Desc       func() string
	OffNote    func() string
}

// BookContext identifies the open work (empty Dir when on the shelf).
type BookContext struct {
	Dir string
}

// Session owns background tasks and book-scoped paths for one module activation.
type Session struct {
	id        string
	book      BookContext
	localRoot string
	bookDir   func(string, string) (string, error)
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	stopped   bool
	wg        sync.WaitGroup
	onPanic   func(any)
	cleanups  []func()
}

func newSession(id string, book BookContext, localRoot string, bookDir func(string, string) (string, error), onPanic func(any)) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{
		id:        id,
		book:      book,
		localRoot: localRoot,
		bookDir:   bookDir,
		ctx:       ctx,
		cancel:    cancel,
		onPanic:   onPanic,
	}
}

// ID returns the owning module ID.
func (s *Session) ID() string { return s.id }

// Book returns the open work context on any goroutine.
func (s *Session) Book() BookContext { return s.book }

// Context returns the cancellation context for this activation.
func (s *Session) Context() context.Context { return s.ctx }

// Active reports whether this activation has not been stopped.
func (s *Session) Active() bool { return s != nil && s.ctx.Err() == nil }

// BookDir returns the module's per-book data directory without creating it.
func (s *Session) BookDir() (string, bool) {
	if s.book.Dir == "" || s.bookDir == nil {
		return "", false
	}
	dir, err := s.bookDir(s.book.Dir, s.id)
	return dir, err == nil
}

// LocalDir returns the module's machine-local data directory without creating it.
func (s *Session) LocalDir() string {
	if s.localRoot == "" {
		return ""
	}
	return filepath.Join(s.localRoot, "ext", s.id)
}

// Go runs work owned by this activation and waited on during Stop.
func (s *Session) Go(fn func(context.Context)) {
	if s == nil || fn == nil {
		return
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		defer func() {
			if v := recover(); v != nil {
				if s.onPanic != nil {
					s.onPanic(v)
				} else {
					panic(v)
				}
			}
		}()
		fn(s.ctx)
	}()
}

// OnStop registers a frame-thread cleanup run after active tasks finish stopping.
func (s *Session) OnStop(fn func()) {
	if s != nil && fn != nil {
		s.cleanups = append(s.cleanups, fn)
	}
}

func (s *Session) stop(onCleanupPanic func(any)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.stopped = true
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		fn := s.cleanups[i]
		func() {
			defer func() {
				if v := recover(); v != nil && onCleanupPanic != nil {
					onCleanupPanic(v)
				}
			}()
			fn()
		}()
	}
	s.cleanups = nil
}

// Module is the base lifecycle contract implemented by all compiled-in modules.
type Module interface {
	Meta() Meta
	Init(Host) error
	Start(*Session) error
	Stop()
	SaveState()
}

// Menu identifies a host menu slot.
type Menu string

const (
	MenuFile Menu = "file"
	MenuEdit Menu = "edit"
	MenuView Menu = "view"
)

// MenuPosition places a command relative to an anchor command ID.
type MenuPosition struct {
	Menu  Menu
	After string
	Order int
}

// CommandModifier represents the platform command modifier in portable bindings.
const CommandModifier ui.Modifiers = 1 << 7

// Command describes a menu item, command palette entry, or shortcut contributed by a module.
type Command struct {
	ID         string
	HelpGroup  func() string
	HelpText   func() string
	HelpAfter  string
	HelpBefore string
	Present    func() bool
	Hint       func() string
	Name       func() string
	Can        func() bool
	Run        func()
	Menu       MenuPosition
	Key        ui.Key
	Mods       ui.Modifiers
	MacKey     ui.Key
	MacMods    ui.Modifiers
	OnMac      bool
}

// ShortcutBindings identifies each platform's effective command binding.
func (c Command) ShortcutBindings() [2]string {
	var out [2]string
	for n := range 2 {
		key, mods := c.Key, c.Mods
		if n == 1 && c.OnMac {
			key, mods = c.MacKey, c.MacMods
		}
		if mods&CommandModifier != 0 {
			mods &^= CommandModifier
			if n == 1 {
				mods |= ui.Super
			} else {
				mods |= ui.Ctrl
			}
		}
		if key != 0 {
			out[n] = fmt.Sprintf("%d:%d", mods, key)
		}
	}
	return out
}

// Places returns the host UI places occupied by this command for module ledger display.
func (c Command) Places() []string {
	var places []string
	switch c.Menu.Menu {
	case MenuFile:
		places = append(places, "file")
	case MenuEdit:
		places = append(places, "edit")
	case MenuView:
		places = append(places, "view")
	}
	if c.Key != 0 || c.MacKey != 0 {
		places = append(places, "keys")
	}
	return places
}

// CommandContributor exposes module commands and keyboard shortcuts.
type CommandContributor interface {
	Commands() []Command
}

// Page describes a title-bar page contributed by a module.
type Page struct {
	ID            string
	MenuOnly      bool
	AI            bool
	Title         func() string
	Icon          *ui.SVG
	Order         int
	Label         string
	Count         func() int
	Sidebar       func(*ui.Context)
	SidebarAction func(*ui.Context)
	Enter         func()
	Leave         func()
	Draw          func(*ui.Context)
	Available     func() bool
	HasPane       func() bool
	PaneOpen      func() bool
	TogglePane    func()
}

// PageContributor exposes top-level pages contributed by a module.
type PageContributor interface {
	Pages() []Page
}

// PaneTab describes a tab in the writing page's right-hand pane.
type PaneTab struct {
	ID             string
	Key            string
	Before         string
	BeforeFallback string
	Fallback       bool
	Count          func() int
	Title          func() string
	Draw           func(*ui.Context)
	Available      func() bool
}

// DrawItem draws inline UI in a host slot on the frame thread.
type DrawItem struct {
	ID        string
	Placement string
	Draw      func(*ui.Context)
}

// PaneContributor exposes right-pane tabs and beside-pane widgets.
type PaneContributor interface {
	PaneTabs() []PaneTab
	BesideItems() []DrawItem
}

// Overlay describes a modal or floating overlay drawn above pages.
type Overlay struct {
	ID   string
	Open func() bool
	Draw func(*ui.Context)
}

// OverlayContributor exposes module overlays/dialogs.
type OverlayContributor interface {
	Overlays() []Overlay
}

// SettingsPage describes a persistent sidebar tab in the Settings dialog.
type SettingsPage struct {
	ID    string
	Key   string
	Title func() string
	Label string
	Order int
}

// SettingsSection draws settings controls for a settings page or module detail.
type SettingsSection struct {
	ID        string
	PageKey   string
	Placement string
	Work      bool
	Draw      func(*ui.Context)
}

// SettingsDetail replaces a settings page body while a nested detail view is active.
type SettingsDetail struct {
	ID      string
	Enter   func(string)
	Matches func(string) bool
	Title   func() string
	Note    func() string
	Draw    func(*ui.Context)
	Close   func()
}

// SettingsContributor exposes settings pages, embedded sections, and detail views.
type SettingsContributor interface {
	SettingsPages() []SettingsPage
	SettingsSections() []SettingsSection
	SettingsDetails() []SettingsDetail
}

// Tool draws a writing toolbar button on the frame thread.
type Tool struct {
	ID    string
	Order int
	Draw  func(*ui.Context)
}

// WritingKey handles escape/selection suppression on the writing page.
type WritingKey struct {
	Escape        func() bool
	HideSelection func() bool
	Close         func()
}

// SelectionButton contributes an action button above selected prose.
type SelectionButton struct {
	Icon      *ui.SVG
	Label     func() string
	Tip       func() string
	Available func() bool
	Run       func()
}

// SelectionAction describes a prose context-menu item or submenu.
type SelectionAction struct {
	Label    string
	Command  string
	Disabled bool
	Children []SelectionAction
	Run      func()
}

// SelectionMenu supplies a group of prose context-menu actions.
type SelectionMenu struct {
	Order   int
	Group   string
	Actions []SelectionAction
}

// NameLink pairs a confirmed name with a setting entry ID.
type NameLink struct{ Name, Entry string }

// Names supplies completion items and clickable setting links for the editor.
type Names struct {
	Revision uint64
	Entities []editor.CompletionItem
	Links    []NameLink
	Open     func(string)
}

// NameProvider supplies live name completions on the frame thread.
type NameProvider func() Names

// ProseMarkProvider supplies cached editor decorations for the active chapter.
type ProseMarkProvider struct {
	Revision func() uint64
	Marks    func(chapter, text string) []editor.Decoration
}

// PredictionProvider supplies inline ghost-text continuation for a chapter.
type PredictionProvider struct {
	Predictor func(string) editor.GhostProvider
	Note      func() string
	OnDemand  func() bool
}

// EditorContributor integrates a module into the prose editor and writing toolbar.
type EditorContributor interface {
	BeforeEditor(*ui.Context)
	BeforeProse(*ui.Context)
	ChapterHead(*ui.Context)
	ProseOverlays(*ui.Context)
	ToolHints(*ui.Context)
	Tools() []Tool
	WritingKeys() []WritingKey
	SelectionButtons() []SelectionButton
	SelectionMenus(text string) []SelectionMenu
	Decorations() *ProseMarkProvider
	Completions() NameProvider
	Prediction() *PredictionProvider
}

// CountSuffix supplies an inline suffix and tooltip beside the footer word count.
type CountSuffix struct {
	Text    func() string
	Tooltip func(string) string
}

// FooterContributor exposes status-bar, title-bar, and word-count extensions.
type FooterContributor interface {
	FooterItems() []DrawItem
	TitleItems() []DrawItem
	WordSuffix() *CountSuffix
	WordPopover(c *ui.Context, anchor ui.Element, clicked bool)
}

// PendingItem describes an actionable pending item in the pending popover.
type PendingItem struct {
	Key  string
	Text string
	Sub  string
	Here bool
	Open func(ui.Services)
}

// PendingGroup groups pending items by category.
type PendingGroup struct {
	ID    string
	Name  string
	Color ui.Color
	Items []PendingItem
}

// PendingContributor supplies pending-list items and a cheap invalidation key.
type PendingContributor interface {
	PendingKey() string
	PendingGroups() []PendingGroup
}

// Activity reports whether a background operation is nonblocking or already has UI progress.
type Activity struct {
	Nonblocking func() bool
	Presented   func() bool
}

// LifecycleHooks receives frame, chapter, window, and work-lifecycle callbacks.
type LifecycleHooks interface {
	FrameTick(*ui.Context)
	WindowActivity(active, returned bool)
	ChapterOpened(id string)
	BeforeChapterChange()
	BeforeLeave()
	ChapterDirty(id string) bool
	DiscardChapter(id string)
	SaveEdits() error
	LeaveQuestion(then func()) bool
	RefreshViewState() error
	PaneChanged(tab string)
	Activities() []Activity
}

// ErrorTranslator formats module-specific errors for display in status notices.
type ErrorTranslator interface {
	TranslateError(err error, reason func(error) string) (string, bool)
}
