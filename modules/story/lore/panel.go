// Package lore owns the setting panel and its authoring interactions.
package lore

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/story/internal/storyutil"
	"writer/workspace"
)

const flashFor = 3 * time.Second

type renamed struct {
	old, new string
	count    int
}

type noteAction struct {
	label string
	run   func()
}

// Panel owns one work's entry routes and form drafts.
type Panel struct {
	host    modules.Host
	Take    SelectionDraft
	seen    int
	Doc     Form
	renamed renamed
}

// Form holds the entry panel draft and route.
type Form struct {
	Query                             string
	Route                             Route
	From, Text, Category, Name, Names string
	ideas                             storyutil.Cached[ideasKey, []workspace.Idea]
}

// Init binds the lore panel to host.
func (a *Panel) Init(h modules.Host) {
	a.host = h
}

// Start initializes lore state for the active book session.
func (a *Panel) Start() {
	a.Reset()
	a.seen = 0
	if a.host != nil {
		if b := a.host.Content(); b != nil {
			a.seen = len(b.Setting().Revisions)
		}
	}
}

// Stop flushes active entry forms and clears lore state.
func (a *Panel) Stop() {
	if a.host != nil && a.host.Content() != nil {
		a.host.Notices().SetError(a.SaveEdits())
	}
	a.Reset()
	a.seen = 0
}

func (a *Panel) aiEnabled() bool {
	if a.host == nil {
		return false
	}
	ai := a.host.AI()
	return ai != nil && ai.Enabled()
}

// Entries returns all setting entries for the active book.
func (a *Panel) Entries() []workspace.Entry {
	if a.host == nil || a.host.Content() == nil {
		return []workspace.Entry{}
	}
	return a.host.Content().Setting().Entries
}

func (a *Panel) selected() string { id, _, _ := a.host.Selected(); return id }

func (a *Panel) firstCategory() string {
	cats := a.host.Store().Work().Categories
	if len(cats) > 0 {
		return cats[0].Name
	}
	return ""
}

func (a *Panel) categoryNames() []string {
	var out []string
	for _, c := range a.host.Store().Work().Categories {
		out = append(out, c.Name)
	}
	return out
}

// Reset drops routes and drafts when the work is closed.
func (a *Panel) Reset() { a.Doc = Form{}; a.renamed = renamed{} }

// Draw renders the lore right-pane tab on the frame thread.
func (a *Panel) Draw(c *ui.Context) { a.body(c) }

// SettingPanel renders lore inside non-writing pages' right column.
func (a *Panel) SettingPanel(c *ui.Context) { a.settingPanel(c) }

// DrawTake renders the modal selection-to-lore overlay when open.
func (a *Panel) DrawTake(c *ui.Context) {
	if a.Take.Open {
		a.take(c)
	}
}

// Open shows an entry, or the pending list for an unsettled entry.
func (a *Panel) Open(e workspace.Entry) {
	a.host.RevealPane("setting")
	if e.Place == workspace.PlaceOpen {
		a.Doc.Route.JumpToWaiting()
	} else {
		a.Doc.Route.JumpToEntry(e.ID)
	}
}

// Jump opens an entry directly.
func (a *Panel) Jump(id string) { a.host.ShowPane("setting"); a.Doc.Route.JumpToEntry(id) }

// Edit opens the entry's form.
func (a *Panel) Edit(e workspace.Entry) {
	a.host.RevealPane("setting")
	a.Doc.Route.JumpToEntry(e.ID)
	a.editSetting(e)
}

// Waiting opens the pending list.
func (a *Panel) Waiting() { a.host.ShowPane("setting"); a.Doc.Route.JumpToWaiting() }

// Answer opens a question's answer form.
func (a *Panel) Answer(e workspace.Entry) {
	a.Open(e)
	a.Doc.Route.Answer(e.ID)
	a.Doc.Text, a.Doc.Category, a.Doc.Name, a.Doc.Names = "", e.Category, "", ""
	if len(e.Names) > 0 {
		a.Doc.Name, a.Doc.Names = e.Names[0], strings.Join(e.Names[1:], "、")
	}
}

// CloseWaiting closes pending entries when AI is turned off.
func (a *Panel) CloseWaiting() { a.Doc.Route.CloseWaiting() }

// RenameCount reports remaining prose matches of the old name.
func (a *Panel) RenameCount() int { return a.renamed.count }

// Reveal shows an entry over the current route.
func (a *Panel) Reveal(id string) {
	a.host.RevealPane("setting")
	a.Doc.Route.OpenEntry(id)
}

// CacheBuilds reports derived-value rebuilds for frame performance diagnostics.
func (a *Panel) CacheBuilds() int { return a.Doc.ideas.Builds }
