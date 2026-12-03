package modules_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/workspace"
)

type memSwitches struct {
	off  []string
	book map[string]map[string]bool
}

func (m *memSwitches) LoadLocalOff() ([]string, error) { return slices.Clone(m.off), nil }
func (m *memSwitches) SaveLocalOff(off []string) error { m.off = slices.Clone(off); return nil }
func (m *memSwitches) LoadBookSwitches(dir string) (map[string]bool, error) {
	return maps.Clone(m.book[dir]), nil
}
func (m *memSwitches) SaveBookSwitches(dir string, v map[string]bool) error {
	if m.book == nil {
		m.book = map[string]map[string]bool{}
	}
	m.book[dir] = maps.Clone(v)
	return nil
}

type stubMod struct {
	meta    modules.Meta
	inited  int
	started int
	stopped int
	saved   int
	session *modules.Session
	onStart func(*modules.Session) error
}

func (m *stubMod) Meta() modules.Meta         { return m.meta }
func (m *stubMod) Init(modules.Host) error    { m.inited++; return nil }
func (m *stubMod) SaveState()                 { m.saved++ }
func (m *stubMod) Stop()                      { m.stopped++; m.session = nil }
func (m *stubMod) Start(s *modules.Session) error {
	m.started++
	m.session = s
	if m.onStart != nil {
		return m.onStart(s)
	}
	return nil
}

type stubStory struct{ stubMod }

func (s *stubStory) LoreEnabled() bool                                       { return true }
func (s *stubStory) OutlinesEnabled() bool                                   { return true }
func (s *stubStory) MarksEnabled() bool                                      { return true }
func (s *stubStory) Entries() ([]workspace.Entry, bool)                      { return nil, true }
func (s *stubStory) Hooks() ([]workspace.Foreshadow, bool)                   { return nil, true }
func (s *stubStory) Outline(string) (string, bool)                           { return "", true }
func (s *stubStory) HasOutlines() bool                                       { return true }
func (s *stubStory) OpenEntry(workspace.Entry)                               {}
func (s *stubStory) RevealEntry(string)                                      {}
func (s *stubStory) JumpEntry(string)                                        {}
func (s *stubStory) EditEntry(workspace.Entry)                               {}
func (s *stubStory) OpenWaitingEntries()                                     {}
func (s *stubStory) AnswerEntry(workspace.Entry)                             {}
func (s *stubStory) CloseWaitingEntries()                                    {}
func (s *stubStory) OpenSelectionTake()                                      {}
func (s *stubStory) SelectionTakeOpen() bool                                 { return false }
func (s *stubStory) UndoRevision(string, ...workspace.Op)                    {}
func (s *stubStory) Revise(workspace.Revision) (workspace.Revision, error)   { return workspace.Revision{}, nil }
func (s *stubStory) RefreshLore() error                                      { return nil }
func (s *stubStory) RegisterMarginSource(string, modules.MarginSource) func() { return func() {} }
func (s *stubStory) AITools() []modules.AITool                               { return nil }

type stubAI struct{ stubMod }

func (a *stubAI) Enabled() bool                                  { return true }
func (a *stubAI) HasProvider(string) bool                        { return false }
func (a *stubAI) ModelLabel(workspace.AIRecord) string           { return "" }
func (a *stubAI) ServiceModelLabel(string) string                { return "" }
func (a *stubAI) TalkAvailable() bool                            { return true }
func (a *stubAI) StartTalk(ui.Services, workspace.Event) bool    { return false }
func (a *stubAI) OpenTalk(string)                                {}
func (a *stubAI) TalkTitle(string) (string, bool)                { return "", false }
func (a *stubAI) TalkRunning() bool                              { return false }
func (a *stubAI) CancelPending()                                 {}

func TestRegistryLifecycleBookSwitchesAndTypedLookups(t *testing.T) {
	sw := &memSwitches{}
	story := &stubStory{stubMod{meta: modules.Meta{ID: "story", Order: 1, BookSwitch: true}}}
	ai := &stubAI{stubMod{meta: modules.Meta{ID: "ai", Order: 2, BookSwitch: false}}}
	backup := &stubMod{meta: modules.Meta{ID: "backup", Order: 3, BookSwitch: true}}

	reg, err := modules.NewRegistry(modules.RegistryOptions{Switches: sw}, nil, story, ai, backup)
	if err != nil {
		t.Fatal(err)
	}
	if story.inited != 1 || ai.inited != 1 || backup.inited != 1 {
		t.Fatalf("unexpected init counts: %d %d %d", story.inited, ai.inited, backup.inited)
	}
	if reg.Story() == nil || reg.AI() == nil {
		t.Fatal("expected Story() and AI() active by default")
	}

	// Open a book and override story off only for this book.
	if err := reg.Open("/books/a"); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetBook("story", false); err != nil {
		t.Fatal(err)
	}
	if reg.Enabled("story") || reg.Story() != nil {
		t.Fatal("expected Story() nil when story disabled for book")
	}
	if on, ok := reg.BookOverride("story"); !ok || on {
		t.Fatalf("expected book override off, got (%v, %v)", on, ok)
	}

	// AI does not allow per-book override; global switch disables it and returns nil AI().
	if err := reg.SetBook("ai", false); err == nil {
		t.Fatal("expected SetBook on global-only module ai to fail")
	}
	if err := reg.Set("ai", false); err != nil {
		t.Fatal(err)
	}
	if reg.AI() != nil {
		t.Fatal("expected AI() nil when ai disabled")
	}

	// Opening another book clears book A's story override and follows local default (on).
	if err := reg.Open("/books/b"); err != nil {
		t.Fatal(err)
	}
	if !reg.Enabled("story") || reg.Story() == nil {
		t.Fatal("expected story enabled on book B")
	}
	if reg.AI() != nil {
		t.Fatal("expected ai still disabled globally on book B")
	}

	// Returning to book A restores its persisted book override.
	if err := reg.Open("/books/a"); err != nil {
		t.Fatal(err)
	}
	if reg.Enabled("story") || reg.Story() != nil {
		t.Fatal("expected story override restored on book A")
	}
	if err := reg.ClearBook("story"); err != nil {
		t.Fatal(err)
	}
	if !reg.Enabled("story") || reg.Story() == nil {
		t.Fatal("expected ClearBook to restore local state")
	}
	reg.Close()
	if reg.Story() != nil || reg.Enabled("backup") {
		t.Fatal("expected all modules stopped after Close")
	}
}

func TestSessionWaitsForTasksAndRecoversPanics(t *testing.T) {
	var taskExited atomic.Bool
	var failures []modules.Failure
	mod := &stubMod{
		meta: modules.Meta{ID: "backup", BookSwitch: true},
		onStart: func(s *modules.Session) error {
			s.Go(func(ctx context.Context) {
				<-ctx.Done()
				taskExited.Store(true)
			})
			s.Go(func(context.Context) {
				panic("boom")
			})
			return nil
		},
	}
	reg, err := modules.NewRegistry(modules.RegistryOptions{
		OnFailure: func(id string, f modules.Failure) {
			if id == "backup" {
				failures = append(failures, f)
			}
		},
	}, nil, mod)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Guard("backup", "test-op", func() { panic(errors.New("ui-boom")) }); err == nil {
		t.Fatal("expected Guard to return recovered panic error")
	}
	reg.Close()
	if !taskExited.Load() {
		t.Fatal("expected Close to wait for Session.Go cancellation")
	}
	if len(failures) < 2 {
		t.Fatalf("expected recorded worker and guard failures, got %+v", failures)
	}
}
