// Package check owns consistency checks and their writing interface.
package check

import (
	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/workspace"
)

// Panel owns the cached findings, route and cancellable runner.
type Panel struct {
	// State exposes cached findings and runner state for frame-thread diagnostics.
	State checks

	host    modules.Host
	backend backend.Backend
	active  bool
}

// Init wires host and backend dependencies.
func (a *Panel) Init(host modules.Host, b backend.Backend) {
	a.host, a.backend = host, b
}

// SetBackend swaps the AI backend used by consistency checks and tests.
func (a *Panel) SetBackend(b backend.Backend) { a.backend = b }

// Start activates checks for the current book session.
func (a *Panel) Start() {
	a.active = true
	var st *workspace.Store
	if a.host != nil {
		st = a.host.Store()
	}
	if a.State.Of != st {
		a.State = checks{Of: st}
	}
	a.State.Runner = checkRunner{host: a.host}
}

// Stop drops pending checks, cancels the running check, and closes transient popovers.
func (a *Panel) Stop() {
	a.active = false
	a.stopChecks()
	a.State.WhenOpen, a.State.AskOpen = false, false
	a.State.Due = nil
}

// Command returns the command that opens the consistency checks page.
func (a *Panel) Command() modules.Command {
	return modules.Command{
		ID:   "check.open",
		Name: locales.PageCheck,
		Can:  a.checksOn,
		Run:  func() { a.openCheck("") },
	}
}

// Page returns the consistency checks page descriptor.
func (a *Panel) Page() modules.Page {
	return modules.Page{
		ID:        "check.check",
		AI:        true,
		Title:     locales.PageCheck,
		Available: a.checksOn,
		Count:     func() int { return len(a.listedChecks()) },
		Icon:      kit.IcDone,
		Order:     40,
		Enter:     func() { a.loadChecks(); a.pruneStoredChecks(); a.State.ProseOf = "" },
		Draw:      a.checkPage,
	}
}

// FrameTick polls completed check jobs and queues pause checks.
func (a *Panel) FrameTick(c *ui.Context) {
	a.pollChecks(c)
	a.checkWhilePausing()
}

// LeaveChapter runs check pruning and on-leave enqueueing when leaving a chapter or book.
func (a *Panel) LeaveChapter() { a.leaveCheck() }

// FooterItem returns the prose footer check status item.
func (a *Panel) FooterItem() modules.DrawItem {
	return modules.DrawItem{
		ID:        "check.status",
		Placement: "prose",
		Draw: func(c *ui.Context) {
			if a.host == nil || !a.checksOn() {
				return
			}
			if _, ed, ok := a.host.Chapter(); ok && ed != nil {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() { a.footCheck(c) })
			}
		},
	}
}

// MarginSource returns the check-prose margin source for StoryAPI registration.
func (a *Panel) MarginSource() modules.MarginSource {
	return modules.MarginSource{
		Key:   func() any { return a.checkKey() },
		Notes: a.checkMarginSource,
	}
}

// PendingGroup returns the pending key/group generator for consistency findings.
func (a *Panel) PendingKey() string { return pendingKey(a.checkKey()) }

// PendingGroup builds the pending findings group if active and non-empty.
func (a *Panel) PendingGroup() (modules.PendingGroup, bool) { return a.checkPending() }

// TimingSection draws the check-timing settings under Settings -> Reminders.
func (a *Panel) TimingSection(c *ui.Context) {
	if a.host == nil || a.host.Store() == nil {
		return
	}
	a.pal().Subhead(c, aitext.SettingsCheckText(), "")
	ui.Column(c).FillWidth().Gap(2).Children(func() { a.whenRows(c) })
}

func (a *Panel) book() *book.Book {
	if a.host == nil {
		return nil
	}
	return a.host.Content()
}

func (a *Panel) pal() *kit.Palette { return a.host.Colors() }

func (a *Panel) store() *workspace.Store {
	if a.host == nil {
		return nil
	}
	return a.host.Store()
}

func (a *Panel) status() *kit.Status     { return a.host.Notices() }
func (a *Panel) ai() backend.Backend     { return a.backend }
func (a *Panel) node() string            { id, _, _ := a.host.Selected(); return id }
func (a *Panel) warn(err error)          { a.status().Warn(err) }
func (a *Panel) story() modules.StoryAPI { return a.host.Story() }

func (a *Panel) checksOn() bool {
	if !a.active || a.host == nil || a.store() == nil || a.book() == nil {
		return false
	}
	st := a.story()
	return st != nil && st.LoreEnabled()
}

func (a *Panel) entries() []workspace.Entry {
	if st := a.story(); st != nil {
		es, _ := st.Entries()
		return es
	}
	return nil
}

func (a *Panel) countUnit() string { return a.store().Work().Language.Unit() }

func (a *Panel) entryNavigationAvailable() bool {
	st := a.story()
	return st != nil && st.LoreEnabled()
}

func (a *Panel) pen() (chapterChecker, error) {
	st := a.story()
	setting, outline := false, false
	if st != nil {
		_, setting = st.Entries()
		outline = st.HasOutlines()
	}
	m, err := a.ai().Model(a.store(), backend.RoleWriting)
	if err != nil {
		return nil, err
	}
	return a.ai().Writer(a.store(), m, backend.Material{Setting: setting, Outline: outline}), nil
}

type currentChapter struct {
	ed            *editor.Editor
	saved         string
	savedVer      int
	changed, lost bool
}

type writingState struct {
	Node    string
	Chapter currentChapter
}

func (w writingState) cur() *currentChapter { return &w.Chapter }

func (a *Panel) writing() writingState {
	if a.host == nil {
		return writingState{}
	}
	_, ed, _ := a.host.Chapter()
	state := a.host.ChapterState()
	return writingState{a.node(), currentChapter{ed, state.Saved, state.Version, state.Changed, state.Lost}}
}
