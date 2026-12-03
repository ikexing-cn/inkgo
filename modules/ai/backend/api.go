package backend

import (
	"context"
	"errors"

	"writer/modules"
	"writer/modules/ai/model"
	"writer/modules/ai/prompt"
	"writer/workspace"
)

// ErrOff reports ai disabled.
var ErrOff = errors.New("ai: ai disabled")

// ErrChatModel reports chat model not selected.
var ErrChatModel = errors.New("ai: chat model not selected")

// Call describes one finished model call, without request or response text.
type Call struct {
	Store  *workspace.Store
	Record workspace.Record
}

// Material identifies reference providers available to a request. False means
// no provider, not empty content. The zero value has no providers.
type Material = prompt.Material

// Role identifies the selected model's purpose when constructing a request.
type Role string

const (
	// RoleTalk selects the book's discussion model.
	RoleTalk Role = "talk"
	// RoleWriting selects the writing model, falling back to discussion.
	RoleWriting Role = "writing"
)

// Settings configures this machine's model services. Catalog builds on
// the interface's thread and fails at once for invalid settings or while
// AI is off; the returned catalog sends off that thread.
type Settings interface {
	// BindSwitch supplies the machine's switch. The function is read only
	// while Catalog, Model or Pen builds on the interface's thread.
	BindSwitch(on func() bool)
	// ConfigFile is where the services are configured, or empty when there
	// is no such file.
	ConfigFile() string
	// Providers are the services configured, in their order.
	Providers() []Provider
	// Reload reads the configuration again; when that fails, the services
	// stay as they were.
	Reload() error
	// SaveProvider saves p in place of the service with its ID, or after
	// the others when none has it.
	SaveProvider(p Provider) error
	// Check says what keeps p from being saved, by the field each problem
	// is in, so that a form can say it there before it is pressed.
	Check(p Provider) Problems
	// Limits are the limits model id starts with when it is added to a
	// service: as the table built in has them, when known says it has the
	// model, or careful ones.
	Limits(id string) (m Model, known bool)
	// SetKey keeps the API key of a service in the system's keychain;
	// empty removes it.
	SetKey(providerID, key string) error
	// Catalog lists the models of a service.
	Catalog(providerID string) (Catalog, error)
	// Efforts are the reasoning efforts offered, in order; EffortLabel
	// names one.
	Efforts() []string
	EffortLabel(effort string) string
}

// Assistant selects recorded model handles and builds a work's pen on the
// frame thread. Both fail for invalid settings or while AI is off; completions
// and the pen send off that thread.
type Assistant interface {
	// Model selects a role on the frame thread. Its completer runs off that
	// thread and preserves usage records, traces and cancellation.
	Model(*workspace.Store, Role) (Handle, error)
	// Pen writes the prose of s with its writing model.
	Pen(s *workspace.Store, material Material) (Pen, error)
	// Writer adapts a selected handle without changing its request accounting.
	Writer(*workspace.Store, Handle, Material) Pen
	// MinCheck is the shortest prose worth a check.
	MinCheck() int
}

// Backend combines Settings and Assistant.
type Backend interface {
	Settings
	Assistant
}

// Provider is a service of models. Its key is kept apart, by SetKey.
type Provider struct {
	ID       string
	Name     string
	BaseURL  string
	Protocol string
	Env      string // the environment variable holding the key, if any
	Models   []Model
}

// Problems are what keep a service from being saved, by the field each is
// in; a field with none has nil.
type Problems struct {
	ID, Name, Protocol, BaseURL, Env, Models error
}

// First is the first problem in the order of the form, or nil.
func (p Problems) First() error {
	for _, s := range []error{p.ID, p.Name, p.Protocol, p.BaseURL, p.Env, p.Models} {
		if s != nil {
			return s
		}
	}
	return nil
}

// Model is a model of a service and its limits, in tokens: a request and
// its reply together take at most Window of them, the reply at most
// Output; a talk is compacted at CompactAt percent of Window.
type Model struct {
	ID                        string
	Window, Output, CompactAt int
}

// Input is the model window left after reserving its maximum reply.
func (m Model) Input() int { return m.Window - m.Output }

// Catalog lists a provider's models off the UI thread.
type Catalog interface {
	ListModels(ctx context.Context) ([]string, error)
}

// Pen writes the prose of one work with one model.
type Pen interface {
	// Name is the service and the model, as provider/model.
	Name() string
	Effort() string
	// Predict continues the chapter of scene with one sentence.
	Predict(ctx context.Context, scene Scene) (string, error)
	// Check reads the chapter as it is on disk against the setting.
	Check(ctx context.Context, chapter string) (workspace.Check, error)
}

// Scene is where in a chapter the model writes: the text before that
// place and after it, as the editor has them now.
type Scene struct {
	Chapter       string
	Before, After string
}

// Handle contains selected model identity, effort, limits and a completer.
// Build it on the frame thread; Complete runs on a worker. The backend wraps
// every completion with the same usage, trace and cancellation accounting.
type Handle struct {
	Model
	Name      string
	Effort    model.Effort
	Completer Completer
}

// Ready reports whether a selected model has a completion implementation.
func (h Handle) Ready() bool { return h.Completer != nil }

// Complete sends a request through the backend's adapted completion boundary.
func (h Handle) Complete(ctx context.Context, req model.Request, on func(model.Delta)) (model.Reply, error) {
	if req.MaxTokens == 0 || req.MaxTokens >= h.Output {
		req.MaxTokens = h.Output
	}
	return h.Completer.Complete(ctx, req, on)
}

// Completer is the model request boundary required by backend callers.
type Completer interface {
	Complete(context.Context, model.Request, func(model.Delta)) (model.Reply, error)
}

// SetupError aliases modules.SetupError for backend error handling.
type SetupError = modules.SetupError
