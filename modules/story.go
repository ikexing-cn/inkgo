package modules

import (
	"github.com/egoist/mygo/ui"
	"writer/workspace"
)

// MarginAction is a frame-thread action attached to a margin note.
type MarginAction struct {
	Label string
	Run   func()
}

// MarginItem describes a note attached to a prose range in the active chapter.
type MarginItem struct {
	Idea                  *workspace.Idea
	ID, Kind, Title, Text string
	Start, End            int
	Paragraph, Character  int
	Look                  string
	Color                 ui.Color
	Dropped               bool
	Warn                  bool
	Open                  func()
	Actions               []MarginAction
}

// MarginSource supplies prose marks and margin notes for the active chapter.
type MarginSource struct {
	Key   func() any
	Notes func(chapter, text string) []MarginItem
}

// StoryAPI is the strongly-typed contract exposed by modules/story to Core and modules/ai.
// Methods run on the frame thread unless documented otherwise.
type StoryAPI interface {
	LoreEnabled() bool
	OutlinesEnabled() bool
	MarksEnabled() bool

	Entries() ([]workspace.Entry, bool)
	Hooks() ([]workspace.Foreshadow, bool)
	Outline(id string) (string, bool)
	HasOutlines() bool

	OpenEntry(workspace.Entry)
	RevealEntry(id string)
	JumpEntry(id string)
	EditEntry(workspace.Entry)
	OpenWaitingEntries()
	AnswerEntry(workspace.Entry)
	CloseWaitingEntries()

	OpenSelectionTake()
	SelectionTakeOpen() bool

	UndoRevision(label string, ops ...workspace.Op)
	Revise(workspace.Revision) (workspace.Revision, error)
	RefreshLore() error

	// RegisterMarginSource adds a live prose/margin note contributor (used by AI check & propose).
	RegisterMarginSource(id string, src MarginSource) (unregister func())

	// AITools returns story tools (lore & outline lookups/notes) for AI talk sessions.
	AITools() []AITool
}
