package modules

import (
	"context"
	"encoding/json"

	"github.com/egoist/mygo/ui"
	"writer/workspace"
)

// SetupError marks AI configuration errors that can be corrected in AI settings.
type SetupError struct{ Err error }

func (e *SetupError) Error() string { return e.Err.Error() }
func (e *SetupError) Unwrap() error { return e.Err }
func (e *SetupError) Setup()        {}

// ToolBook provides read-only, model-friendly chapter and outline lookups off the UI thread.
type ToolBook interface {
	Tree() workspace.Tree
	Docs() []*workspace.Node
	Name(id string) string
	Find(name string) (*workspace.Node, string)
	Named(name string) string
	CardLine(plan workspace.Plan, idx int) string
	Changes(set workspace.Setting) map[string][]string
}

// ToolShared caches read-only book and setting snapshots for one AI reply.
type ToolShared interface {
	Book() (ToolBook, error)
	Setting() (workspace.Setting, error)
	Named(name string) string
}

// ToolEnv is the immutable environment of an AI tool call off the UI thread.
type ToolEnv struct {
	Store   *workspace.Store
	Session string
	Turn    string
	Call    string
	At      string
	Model   string
	Effort  string
	Shared  ToolShared
}

// ToolResult reports an AI tool invocation's text output and optional side effects.
type ToolResult struct {
	Text     string
	Failed   bool
	Revision string
	Proposal *workspace.Proposal
}

// ToolPrompt supplies lookup phrases, notes, and sections for the AI system prompt.
type ToolPrompt struct {
	Order        int
	Lookup       string
	Notes        string
	Section      string
	SettingIndex string
}

// AITool defines a tool callable by AI discussion sessions off the UI thread.
type AITool struct {
	Name        string
	Description string
	Order       int
	Schema      func(workspace.Work) json.RawMessage
	Run         func(context.Context, ToolEnv, json.RawMessage) ToolResult
	Label       func(ToolEnv, json.RawMessage) string
	Prompt      ToolPrompt
}

// AIAPI is the strongly-typed contract exposed by modules/ai to Core and modules/story.
type AIAPI interface {
	Enabled() bool
	HasProvider(id string) bool
	ModelLabel(workspace.AIRecord) string
	ServiceModelLabel(name string) string

	TalkAvailable() bool
	StartTalk(sv ui.Services, ev workspace.Event) bool
	OpenTalk(id string)
	TalkTitle(id string) (string, bool)
	TalkRunning() bool

	CancelPending()
}
