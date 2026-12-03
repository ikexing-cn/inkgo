package modules

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"
)

// SwitchStore loads and saves global disabled module IDs and per-book overrides.
type SwitchStore interface {
	LoadLocalOff() ([]string, error)
	SaveLocalOff(off []string) error
	LoadBookSwitches(dir string) (map[string]bool, error)
	SaveBookSwitches(dir string, switches map[string]bool) error
}

// Failure records a runtime panic or lifecycle error attributed to a module.
type Failure struct {
	Stage string
	Op    string
	Err   error
	At    time.Time
}

// RegistryOptions configures a Registry at startup.
type RegistryOptions struct {
	LocalRoot string
	BookDir   func(bookRoot, moduleID string) (string, error)
	Switches  SwitchStore
	OnFailure func(moduleID string, failure Failure)
}

type regEntry struct {
	mod     Module
	meta    Meta
	session *Session
	active  bool
	failed  bool
	errors  []Failure
}

// Registry manages compiled-in modules, switches, lifecycle sessions, and typed lookups.
type Registry struct {
	opMu       sync.Mutex
	mu         sync.RWMutex
	opts       RegistryOptions
	host       Host
	entries    []*regEntry
	byID       map[string]*regEntry
	book       BookContext
	closed     bool
	off        map[string]bool
	bookSwitch map[string]bool
	bookMemory map[string]map[string]bool
	changes    uint64
}

// NewRegistry validates and initializes compiled-in modules in assembly order.
func NewRegistry(opts RegistryOptions, host Host, mods ...Module) (*Registry, error) {
	reg := &Registry{
		opts:       opts,
		host:       host,
		byID:       map[string]*regEntry{},
		off:        map[string]bool{},
		bookSwitch: map[string]bool{},
		bookMemory: map[string]map[string]bool{},
	}
	for _, m := range mods {
		if m == nil {
			continue
		}
		meta := m.Meta()
		if meta.ID == "" {
			return nil, fmt.Errorf("module has empty ID")
		}
		if _, dup := reg.byID[meta.ID]; dup {
			return nil, fmt.Errorf("module %s: duplicate ID", meta.ID)
		}
		meta.Requires = slices.Clone(meta.Requires)
		e := &regEntry{mod: m, meta: meta}
		reg.entries = append(reg.entries, e)
		reg.byID[meta.ID] = e
	}
	for _, e := range reg.entries {
		for _, dep := range e.meta.Requires {
			if reg.byID[dep] == nil {
				return nil, fmt.Errorf("module %s: missing dependency %q", e.meta.ID, dep)
			}
		}
	}
	for _, e := range reg.entries {
		if err := e.mod.Init(host); err != nil {
			return nil, fmt.Errorf("module %s: init: %w", e.meta.ID, err)
		}
	}
	if opts.Switches != nil {
		off, err := opts.Switches.LoadLocalOff()
		if err != nil {
			return nil, fmt.Errorf("load local switches: %w", err)
		}
		for _, id := range off {
			if reg.byID[id] != nil {
				reg.off[id] = true
			}
		}
	}
	reg.reconcile()
	return reg, nil
}

// Modules returns all compiled-in modules in assembly order.
func (r *Registry) Modules() []Module {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Module, len(r.entries))
	for i, e := range r.entries {
		out[i] = e.mod
	}
	return out
}

// Module looks up a compiled-in module by ID.
func (r *Registry) Module(id string) (Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID[id]
	if e == nil {
		return nil, false
	}
	return e.mod, true
}

// Meta returns a module's descriptor by ID.
func (r *Registry) Meta(id string) (Meta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID[id]
	if e == nil {
		return Meta{}, false
	}
	m := e.meta
	m.Requires = slices.Clone(m.Requires)
	return m, true
}

func (r *Registry) ownLocked(id string) bool {
	e := r.byID[id]
	if e == nil {
		return false
	}
	if r.book.Dir != "" && e.meta.BookSwitch {
		if on, ok := r.bookSwitch[id]; ok {
			return on
		}
	}
	return !r.off[id]
}

// Own reports the module's own switch setting for the current context.
func (r *Registry) Own(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.ownLocked(id)
}

// BookOverride reports whether the open book overrides id's switch and its value.
func (r *Registry) BookOverride(id string) (on, ok bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID[id]
	if e == nil || r.book.Dir == "" || !e.meta.BookSwitch {
		return false, false
	}
	on, ok = r.bookSwitch[id]
	return on, ok
}

// Enabled reports whether a module is currently active.
func (r *Registry) Enabled(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID[id]
	return e != nil && r.ownLocked(id) && e.active
}

// Changes returns a monotonically increasing counter of switch/lifecycle changes.
func (r *Registry) Changes() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.changes
}

// Book returns the current book context.
func (r *Registry) Book() BookContext {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.book
}

// Session returns the active session of id, or nil if inactive.
func (r *Registry) Session(id string) *Session {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if e := r.byID[id]; e != nil && e.active {
		return e.session
	}
	return nil
}

// DataPaths returns book-local and machine-local directories for id.
func (r *Registry) DataPaths(id string) (bookDir, localDir string) {
	r.mu.RLock()
	b := r.book
	localRoot := r.opts.LocalRoot
	bookDirFn := r.opts.BookDir
	r.mu.RUnlock()
	if b.Dir != "" && bookDirFn != nil {
		if dir, err := bookDirFn(b.Dir, id); err == nil {
			bookDir = dir
		}
	}
	if localRoot != "" {
		localDir = localRoot + "/ext/" + id
	}
	return bookDir, localDir
}

// Errors returns recorded failures for module id.
func (r *Registry) Errors(id string) []Failure {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID[id]
	if e == nil {
		return nil
	}
	return slices.Clone(e.errors)
}

// Story returns the active StoryAPI when story is enabled, or nil otherwise.
func (r *Registry) Story() StoryAPI {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID["story"]
	if e == nil || !e.active || !r.ownLocked("story") {
		return nil
	}
	api, _ := e.mod.(StoryAPI)
	return api
}

// AI returns the active AIAPI when ai is enabled, or nil otherwise.
func (r *Registry) AI() AIAPI {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.byID["ai"]
	if e == nil || !e.active || !r.ownLocked("ai") {
		return nil
	}
	api, _ := e.mod.(AIAPI)
	return api
}

// Starts lists disabled required dependencies that enabling id would also enable.
func (r *Registry) Starts(id string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.startsLocked(id)
}

func (r *Registry) startsLocked(id string) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(cur string) {
		e := r.byID[cur]
		if e == nil {
			return
		}
		for _, dep := range e.meta.Requires {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			if !r.ownLocked(dep) {
				out = append(out, dep)
			}
			walk(dep)
		}
	}
	walk(id)
	return out
}

// Stops lists active modules that depend on id and would stop if id were disabled.
func (r *Registry) Stops(id string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(cur string) {
		for _, e := range r.entries {
			if !seen[e.meta.ID] && e.active && slices.Contains(e.meta.Requires, cur) {
				seen[e.meta.ID] = true
				out = append(out, e.meta.ID)
				walk(e.meta.ID)
			}
		}
	}
	walk(id)
	return out
}

// Set toggles a module globally on this machine.
func (r *Registry) Set(id string, on bool) error { return r.set(id, on, false, false) }

// SetBook toggles a module for the currently open book only.
func (r *Registry) SetBook(id string, on bool) error { return r.set(id, on, true, false) }

// ClearBook removes the open book's override for id so it follows the machine setting.
func (r *Registry) ClearBook(id string) error { return r.set(id, false, true, true) }

func (r *Registry) set(id string, on, book, clear bool) error {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.mu.RLock()
	e := r.byID[id]
	if e == nil {
		r.mu.RUnlock()
		return fmt.Errorf("module %q: unknown ID", id)
	}
	if book && (r.book.Dir == "" || !e.meta.BookSwitch) {
		r.mu.RUnlock()
		return fmt.Errorf("module %s: book switch not supported", id)
	}
	local := maps.Clone(r.off)
	if local == nil {
		local = map[string]bool{}
	}
	overrides := maps.Clone(r.bookSwitch)
	if overrides == nil {
		overrides = map[string]bool{}
	}
	curBook := r.book
	ids := []string{id}
	if on && !clear {
		ids = append(r.startsLocked(id), id)
	}
	r.mu.RUnlock()

	localChanged, bookChanged := false, false
	for _, target := range ids {
		te := r.byID[target]
		if book && te.meta.BookSwitch {
			if clear {
				if _, ok := overrides[target]; ok {
					delete(overrides, target)
					bookChanged = true
				}
			} else if v, ok := overrides[target]; !ok || v != on {
				overrides[target] = on
				bookChanged = true
			}
		} else if local[target] == on {
			if on {
				delete(local, target)
			} else {
				local[target] = true
			}
			localChanged = true
		}
	}

	if localChanged && r.opts.Switches != nil {
		off := make([]string, 0, len(local))
		for k := range local {
			off = append(off, k)
		}
		slices.Sort(off)
		if err := r.opts.Switches.SaveLocalOff(off); err != nil {
			return fmt.Errorf("module %s: save local switches: %w", id, err)
		}
	}
	if bookChanged {
		if r.opts.Switches != nil {
			if err := r.opts.Switches.SaveBookSwitches(curBook.Dir, maps.Clone(overrides)); err != nil {
				if localChanged {
					r.mu.Lock()
					r.off = local
					r.mu.Unlock()
					r.reconcile()
				}
				return fmt.Errorf("module %s: save book switches: %w", id, err)
			}
		}
	}
	r.mu.Lock()
	r.off, r.bookSwitch = local, overrides
	if bookChanged {
		r.bookMemory[curBook.Dir] = maps.Clone(overrides)
	}
	r.mu.Unlock()
	r.reconcile()
	return nil
}

// Open activates modules for bookDir (empty for the shelf).
func (r *Registry) Open(bookDir string) error {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.mu.RLock()
	same := r.book.Dir == bookDir && !r.closed
	r.mu.RUnlock()
	if same {
		return nil
	}
	switches := map[string]bool{}
	if bookDir != "" {
		if r.opts.Switches != nil {
			loaded, err := r.opts.Switches.LoadBookSwitches(bookDir)
			if err != nil {
				return fmt.Errorf("load book switches: %w", err)
			}
			switches = maps.Clone(loaded)
		} else {
			r.mu.RLock()
			switches = maps.Clone(r.bookMemory[bookDir])
			r.mu.RUnlock()
		}
	}
	if switches == nil {
		switches = map[string]bool{}
	}
	r.stopAllLocked()
	r.mu.Lock()
	r.book = BookContext{Dir: bookDir}
	r.bookSwitch = switches
	r.closed = false
	for _, e := range r.entries {
		e.failed = false
	}
	r.mu.Unlock()
	r.reconcile()
	return nil
}

// Close stops all active modules and waits for their background sessions.
func (r *Registry) Close() {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.stopAllLocked()
	r.mu.Lock()
	r.closed = true
	r.changes++
	r.mu.Unlock()
}

// SaveStates asks active modules to persist per-book view state.
func (r *Registry) SaveStates() {
	r.mu.RLock()
	var active []*regEntry
	for _, e := range r.entries {
		if e.active {
			active = append(active, e)
		}
	}
	r.mu.RUnlock()
	for _, e := range active {
		_ = r.Guard(e.meta.ID, "SaveState", e.mod.SaveState)
	}
}

// Guard executes fn inside a panic recovery boundary attributed to module id.
func (r *Registry) Guard(id, op string, fn func()) (err error) {
	if fn == nil {
		return nil
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
			r.recordFailure(id, Failure{Stage: "Call", Op: op, Err: err, At: time.Now()})
		}
	}()
	fn()
	return nil
}

func (r *Registry) recordFailure(id string, f Failure) {
	r.mu.Lock()
	if e := r.byID[id]; e != nil {
		e.errors = append(e.errors, f)
	}
	cb := r.opts.OnFailure
	r.mu.Unlock()
	if cb != nil {
		cb(id, f)
	}
}

func (r *Registry) stopAllLocked() {
	for i := len(r.entries) - 1; i >= 0; i-- {
		if r.entries[i].active {
			r.stopEntry(r.entries[i])
		}
	}
}

func (r *Registry) reconcile() {
	r.mu.RLock()
	wanted := map[string]bool{}
	for _, e := range r.entries {
		on := r.ownLocked(e.meta.ID)
		for _, dep := range e.meta.Requires {
			on = on && wanted[dep]
		}
		wanted[e.meta.ID] = on
	}
	entries := slices.Clone(r.entries)
	r.mu.RUnlock()

	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if !wanted[e.meta.ID] && e.active {
			r.stopEntry(e)
		}
	}
	for _, e := range entries {
		if !wanted[e.meta.ID] || e.active || e.failed {
			continue
		}
		ready := true
		r.mu.RLock()
		for _, dep := range e.meta.Requires {
			if !r.byID[dep].active {
				ready = false
			}
		}
		r.mu.RUnlock()
		if ready {
			r.startEntry(e)
		}
	}
	r.mu.Lock()
	r.changes++
	r.mu.Unlock()
}

func (r *Registry) startEntry(e *regEntry) {
	r.mu.RLock()
	book := r.book
	localRoot := r.opts.LocalRoot
	bookDirFn := r.opts.BookDir
	r.mu.RUnlock()

	s := newSession(e.meta.ID, book, localRoot, bookDirFn, func(v any) {
		r.recordFailure(e.meta.ID, Failure{
			Stage: "Task",
			Err:   fmt.Errorf("panic: %v", v),
			At:    time.Now(),
		})
	})

	var startErr error
	func() {
		defer func() {
			if v := recover(); v != nil {
				startErr = fmt.Errorf("panic: %v", v)
			}
		}()
		startErr = e.mod.Start(s)
	}()
	if startErr != nil {
		s.stop(func(v any) {
			r.recordFailure(e.meta.ID, Failure{Stage: "OnStop", Err: fmt.Errorf("panic: %v", v), At: time.Now()})
		})
		r.mu.Lock()
		e.failed = true
		r.mu.Unlock()
		r.recordFailure(e.meta.ID, Failure{Stage: "Start", Err: startErr, At: time.Now()})
		return
	}
	r.mu.Lock()
	e.session = s
	e.active = true
	r.mu.Unlock()
}

func (r *Registry) stopEntry(e *regEntry) {
	_ = r.Guard(e.meta.ID, "SaveState", e.mod.SaveState)
	r.mu.Lock()
	s := e.session
	e.session = nil
	e.active = false
	r.mu.Unlock()
	s.stop(func(v any) {
		r.recordFailure(e.meta.ID, Failure{Stage: "OnStop", Err: fmt.Errorf("panic: %v", v), At: time.Now()})
	})
	func() {
		defer func() {
			if v := recover(); v != nil {
				r.recordFailure(e.meta.ID, Failure{Stage: "Stop", Err: fmt.Errorf("panic: %v", v), At: time.Now()})
			}
		}()
		e.mod.Stop()
	}()
}
