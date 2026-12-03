package modules

import (
	"context"
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/workspace"
)

// ChapterState describes the saved prose and edit state of the active chapter tab.
type ChapterState struct {
	Saved   string
	Version int
	Changed bool
	Lost    bool
}

// BookHost exposes the open book and its machine-local model selections on the frame thread.
type BookHost interface {
	Store() *workspace.Store
	Content() *book.Book
	Held() bool
	ModelSelections() (discussion, writing workspace.Selection)
	SaveModelSelections(discussion, writing workspace.Selection) error
}

// EditingHost coordinates live editors, chapter tabs, search, and snapshots on the frame thread.
type EditingHost interface {
	Refresh() error
	ChapterExternal() bool
	SavePreferences() error
	ChapterState() ChapterState
	AcknowledgeChapterChange()
	SaveText() error
	RestoreSnapshot(workspace.Snapshot, string) error
	ReplaceBookText(old, replacement string) (chapters, total int, here bool, err error)
	ReviewReplacement(old, replacement string)
	Flash(id string)
	Flashed(id string) (time.Time, bool)
	ClearFlash(id string)
	Flush()
	Chapter() (id string, ed *editor.Editor, open bool)
	ChapterTitle(id string) (string, bool)
	ChapterText(id string) string
	EnsureTab(id string)
	FindInChapter(id, quote string)
	CountText(text string) int
}

// UIHost exposes desktop navigation, panes, menus, palettes, and notices on the frame thread.
type UIHost interface {
	Colors() *kit.Palette
	ScreenColors() (*kit.Palette, *kit.Palette)
	Notices() *kit.Status
	SlideEdge(ui.Element)
	MenuOpen(key string) bool
	MenuState() *kit.MenuState
	DropMenu(*ui.Context, ui.Element, string, func(ui.Element), func(*kit.Menu))
	SettingColumn(*ui.Context)
	Band(*ui.Context, float32, float32, func())
	Bounds() ui.Rect
	PaneVisible(tab string) bool
	PaneOpened() bool
	PaneHidden() bool
	SelectedTab() string
	HasBeside() bool
	PaneOpen() bool
	TogglePane()
	ShowPane(tab string)
	RevealPane(tab string)
	CloseSelectionTools()
	PaneFind(*ui.Context, *string, string, string, func(*kit.Menu)) bool
	Focused() bool
	SetFocus(bool)
	Selected() (id string, lost, paused bool)
	Writing() bool
	Page() string
	ShowPage(id string)
	OpenWriting(id string)
	OpenSettings(tab string)
	OpenModule(id string)
	ClearIgnored(key string)
	Dir() string
	SameFolder(a, b string) bool
}

// JobsHost runs background work and native file/folder dialogs bound to the current work.
type JobsHost interface {
	Run(func(context.Context))
	Busy() bool
	Request(ui.Services, string, func(context.Context) (func(), error))
	CancelRequest()
	Post(ui.Services, func())
	StartJob(ui.Services, func(context.Context) func())
	CanPickFolder() bool
	PickInto(*ui.Context, string, func(string)) bool
	SaveInto(*ui.Context, string, string, func(string, error)) bool
	Reveal(path string) error
}

// StorageHost persists per-module settings and per-book module view state.
type StorageHost interface {
	LoadSetting(bookScoped bool, moduleID string) ([]byte, bool)
	SaveSetting(bookScoped bool, moduleID string, data []byte)
	LoadBookState(moduleID string) map[string]json.RawMessage
	SaveBookState(moduleID string, state map[string]json.RawMessage)
	DataPaths(moduleID string) (bookDir, localDir string)
}

// Host is the strongly-typed capability surface provided by desk to each compiled-in module.
type Host interface {
	BookHost
	EditingHost
	UIHost
	JobsHost
	StorageHost
	Story() StoryAPI
	AI() AIAPI
}
