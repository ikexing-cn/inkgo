// Package usage owns AI usage records and their settings presentation.
package usage

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/workspace"
)

type logRun struct {
	active atomic.Bool
	store  *workspace.Store
	mu     sync.Mutex
	failed bool
	errors []error
}

// Init binds host and backend callbacks for this module instance.
func (a *View) Init(host modules.Host, b backend.Backend) {
	a.host, a.ai = host, b
}

// SetBackend swaps the AI backend used by usage queries and tests.
func (a *View) SetBackend(b backend.Backend) { a.ai = b }

// Start resets cached usage state for a newly opened book session.
func (a *View) Start() {
	if prev := a.current.Swap(nil); prev != nil {
		prev.active.Store(false)
	}
	if a.host != nil {
		a.store = a.host.Store()
		a.book = a.host.Content()
		a.pal = a.host.Colors()
	}
	run := &logRun{store: a.store}
	run.active.Store(true)
	a.current.Store(run)
	a.Record.reset()
	a.revision.Add(1)
}

// Stop halts usage recording and clears the in-memory snapshot.
func (a *View) Stop() {
	if prev := a.current.Swap(nil); prev != nil {
		prev.active.Store(false)
	}
	a.store = nil
	a.book = nil
	a.Record.reset()
}

// RecordCall logs a completed model call on its worker thread when active.
func (a *View) RecordCall(call backend.Call) {
	run := a.current.Load()
	if run == nil || !run.active.Load() || call.Store == nil || call.Store != run.store {
		return
	}
	run.mu.Lock()
	err := call.Store.Log(call.Record)
	if err == nil {
		run.failed = false
	} else if !run.failed {
		run.errors = append(run.errors, err)
		run.failed = true
	}
	run.mu.Unlock()
	a.revision.Add(1)
}

// FlushErrors emits warnings for any log write failures on the frame thread.
func (a *View) FlushErrors() {
	run := a.current.Load()
	if run == nil || !run.active.Load() || a.host == nil {
		return
	}
	run.mu.Lock()
	errs := run.errors
	run.errors = nil
	run.mu.Unlock()
	for _, err := range errs {
		a.host.Notices().Warn(fmt.Errorf("%s", aitext.UsageLogFailed(err.Error())))
	}
}

// DrawUsage renders the per-feature usage summary section inside AI settings.
func (a *View) DrawUsage(c *ui.Context) {
	if a.host == nil || a.host.Store() == nil {
		return
	}
	a.store = a.host.Store()
	if revision := a.revision.Load(); revision != a.loaded {
		records, err := a.store.Records()
		a.host.Notices().Warn(err)
		a.Record.load(records)
		a.loaded = revision
	}
	a.pal = a.host.Colors()
	a.spent(c)
}

// SettingsDetail returns the full AI usage records detail view descriptor.
func (a *View) SettingsDetail() modules.SettingsDetail {
	return modules.SettingsDetail{
		ID:      "usage.records",
		Enter:   func(string) { a.revision.Add(1) },
		Matches: func(tab string) bool { return tab == "AI" && a.Record.Showing && a.store != nil },
		Title:   aitext.SettingsRecordsTitle,
		Note:    aitext.SettingsRecordsNote,
		Draw:    a.recordsView,
		Close:   func() { a.Record.Showing = false },
	}
}

// Snapshot returns the usage view state on the frame thread.
func (a *View) Snapshot() *RecordView { return &a.Record }
