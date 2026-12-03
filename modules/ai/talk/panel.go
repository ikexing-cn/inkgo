package talk

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/engine"
	"writer/workspace"
)

// Panel owns the discussion's frame-thread view and conversation state.
type Panel struct {
	Store          *workspace.Store
	Session        string
	Sessions       []string
	Titles         map[string]workspace.ConversationTitle
	Blank          map[string]bool
	Events         []workspace.Event
	Input          string
	Source         *editor.Editor
	SourceMessage  string
	SourceOpen     bool
	SourceCategory string
	ContextReply   string
	Turn           *Turn
	Quotes         []workspace.Quote
	FocusTalk      bool
	Chat           ui.ListState
	Rows           []int
	Thoughts       map[string]*bool
	Shelved        map[string]bool
	ShowShelved    bool
	Talks          bool
	TalkQuery      string
	Attach         bool
	LastChat       ui.Rect

	active      bool
	host        modules.Host
	aiBackend   backend.Backend
	reload      bool
	suggestions Suggestions
	Tools       func() []modules.AITool
	renderer    *Markdown
	cancel      context.CancelFunc
	choices     ModelChoices
	Build       func(*workspace.Store, backend.Material, []modules.AITool, *engine.Writing, func(Progress), func(workspace.Event)) (Talk, error)
}

// Init wires host, backend, and proposal suggestion hooks once.
func (a *Panel) Init(host modules.Host, b backend.Backend, suggestions Suggestions) {
	a.host = host
	a.aiBackend = b
	a.suggestions = suggestions
	a.Turn = &Turn{}
	a.Titles = map[string]workspace.ConversationTitle{}
	a.Blank = map[string]bool{}
	a.Thoughts = map[string]*bool{}
	a.Shelved = map[string]bool{}
	a.Attach = true
	a.renderer = &Markdown{
		Palette: func() *kit.Palette { return a.palette() },
		Entries: func() []workspace.Entry { return a.entries() },
		ShowEntry: func(entry workspace.Entry) {
			a.showEntry(entry)
		},
	}
	a.Build = func(st *workspace.Store, material backend.Material, tools []modules.AITool, beside *engine.Writing, progress func(Progress), step func(workspace.Event)) (Talk, error) {
		return Build(a.aiBackend, st, material, tools, beside, progress, step)
	}
}

// SetBackend swaps the AI backend used by talk actions and tests.
func (a *Panel) SetBackend(b backend.Backend) { a.aiBackend = b }

// Start activates discussion state for the current book session.
func (a *Panel) Start() error {
	a.active = true
	if a.host == nil {
		return nil
	}
	st := a.host.Store()
	if st == a.Store {
		if a.reload {
			a.reload = false
			return a.Refresh()
		}
		return nil
	}
	a.reset()
	a.ShowShelved, a.FocusTalk = false, false
	a.SourceMessage, a.SourceCategory = "", ""
	a.Rows = nil
	a.Store = st
	if st != nil {
		discussion, _ := a.host.ModelSelections()
		a.choices = ModelChoices{TalkProvider: discussion.Provider, TalkModel: discussion.Model, TalkEffort: discussion.Effort}
	}
	a.Session = ""
	a.Sessions = nil
	a.Events = nil
	a.Titles = map[string]workspace.ConversationTitle{}
	a.Blank = map[string]bool{}
	a.Thoughts = map[string]*bool{}
	a.Shelved = map[string]bool{}
	a.Turn = &Turn{}
	a.Input = ""
	a.Quotes = nil
	a.Chat = ui.ListState{}
	a.Talks = false
	a.TalkQuery = ""
	a.Attach = true
	if st == nil {
		return nil
	}
	ids, err := st.Sessions()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		a.Session, err = st.NewSession()
	} else {
		a.Session = ids[len(ids)-1]
	}
	if err != nil {
		return err
	}
	return a.Refresh()
}

// Stop halts active requests and closes transient overlays when talk stops.
func (a *Panel) Stop() {
	a.active = false
	a.reload = a.Turn != nil && a.Turn.Active
	if a.Turn != nil && a.Turn.Active {
		if a.cancel != nil {
			a.cancel()
		} else if a.host != nil {
			a.host.CancelRequest()
		}
		a.Turn.Active = false
	}
	if a.suggestions != nil {
		a.suggestions.Drop()
	}
	a.SourceOpen = false
	a.Source = nil
	a.ContextReply = ""
	a.Turn = &Turn{}
}

// Available reports whether discussion UI and actions are active for the open work.
func (a *Panel) Available() bool { return a.active && a.Store != nil }

// Page returns the full-page discussion descriptor.
func (a *Panel) Page() modules.Page {
	return modules.Page{
		ID:        "talk.page",
		AI:        true,
		Title:     locales.PageTalk,
		Icon:      kit.IcChat,
		Order:     10,
		Available: a.Available,
		Sidebar:   a.SideBody,
		SidebarAction: func(c *ui.Context) {
			if kit.IconButton(c, kit.IcPlus, locales.SideNewTalk(), ui.Color{}).Disabled(a.held()).Clicked() {
				a.NewSession()
			}
		},
		Draw:       func(c *ui.Context) { a.Discussion(c) },
		HasPane:    func() bool { return a.host.HasBeside() },
		PaneOpen:   func() bool { return a.host.PaneOpen() },
		TogglePane: func() { a.host.TogglePane() },
	}
}

// PaneTab returns the writing-pane discussion tab descriptor.
func (a *Panel) PaneTab() modules.PaneTab {
	return modules.PaneTab{
		Key:       "talk",
		Before:    "fore",
		Title:     aitext.PaneTabChat,
		Available: a.Available,
		Draw:      func(c *ui.Context) { a.TalkPaneBody(c) },
	}
}

// Overlay returns the extract-to-setting overlay descriptor.
func (a *Panel) Overlay() modules.Overlay {
	return modules.Overlay{
		Open: func() bool { return a.SourceOpen },
		Draw: func(c *ui.Context) {
			if a.SourceOpen && a.Source != nil {
				a.Extraction(c)
			}
		},
	}
}

// Commands returns discussion commands for shortcuts and context menus.
func (a *Panel) Commands() []modules.Command {
	canQuote := func() bool {
		if !a.Available() {
			return false
		}
		_, ed, ok := a.host.Chapter()
		return ok && ed != nil && ed.SelectedText() != ""
	}
	return []modules.Command{
		{
			ID:        "talk.send",
			Name:      aitext.HelpSend,
			Key:       ui.KeyEnter,
			Mods:      ui.Cmd,
			Can:       func() bool { return false },
			HelpGroup: aitext.HelpGroupChat,
			HelpText:  aitext.HelpSend,
			HelpAfter: "zoom-text",
		},
		{
			ID:        "talk.quote",
			Name:      aitext.EditorQuote,
			Key:       ui.KeyL,
			Mods:      ui.Cmd,
			HelpGroup: locales.HelpGroupWrite,
			HelpText:  aitext.HelpCite,
			HelpAfter: "accept-drop",
			Can:       canQuote,
			Run:       func() { a.QuoteToTalk() },
		},
	}
}

// SelectionMenu returns the prose context-menu quote action.
func (a *Panel) SelectionMenu(text string) modules.SelectionMenu {
	return modules.SelectionMenu{
		Order: -10,
		Actions: []modules.SelectionAction{{
			Label:    aitext.EditorQuote(),
			Command:  "talk.quote",
			Disabled: text == "",
			Run:      func() { a.QuoteToTalk() },
		}},
	}
}

// Activity returns the nonblocking background discussion progress descriptor.
func (a *Panel) Activity() modules.Activity {
	return modules.Activity{
		Nonblocking: func() bool { return a.Turn != nil && a.Turn.Active },
		Presented:   a.ProgressVisible,
	}
}

// FrameTick advances streamed proposal state while active.
func (a *Panel) FrameTick(*ui.Context) {
	a.UpdateSuggestions()
	if a.host != nil && !a.host.Busy() && a.Turn != nil {
		a.Turn.Active = false
	}
}

// PaneChanged hides the session switcher list when leaving the talk pane tab.
func (a *Panel) PaneChanged(tab string) {
	if tab != "talk" {
		a.Talks = false
	}
}

// OpenTalk navigates to the discussion page and selects conversation id.
func (a *Panel) OpenTalk(id string) {
	if a.host == nil {
		return
	}
	a.host.ShowPage("talk.page")
	a.SwitchSession(id)
}

// OpenInPane selects conversation id and opens the talk pane beside the editor.
func (a *Panel) OpenInPane(id string) {
	if !a.Available() {
		return
	}
	a.OpenTalk(id)
	a.host.ShowPane("talk")
}

// LoadState restores collapsed sessions and attach-prose preference.
func (a *Panel) LoadState(m map[string]json.RawMessage) {
	var ids []string
	if raw, ok := m["shelved_sessions"]; ok {
		_ = json.Unmarshal(raw, &ids)
	}
	a.Shelved = map[string]bool{}
	for _, id := range ids {
		a.Shelved[id] = true
	}
	var no bool
	if raw, ok := m["no_attach"]; ok {
		_ = json.Unmarshal(raw, &no)
	}
	a.Attach = !no
}

// SaveState persists collapsed sessions and attach-prose preference.
func (a *Panel) SaveState() map[string]json.RawMessage {
	ids, _ := json.Marshal(slices.Sorted(maps.Keys(a.Shelved)))
	no, _ := json.Marshal(!a.Attach)
	return map[string]json.RawMessage{"shelved_sessions": ids, "no_attach": no}
}

func (a *Panel) content() *book.Book    { return a.host.Content() }
func (a *Panel) palette() *kit.Palette  { return a.host.Colors() }
func (a *Panel) backend() backend.Backend { return a.aiBackend }
func (a *Panel) notices() *kit.Status   { return a.host.Notices() }
func (a *Panel) selected() string       { id, _, _ := a.host.Selected(); return id }
func (a *Panel) lost() bool             { _, lost, _ := a.host.Selected(); return lost }
func (a *Panel) editor() *editor.Editor { _, ed, _ := a.host.Chapter(); return ed }
func (a *Panel) held() bool             { return a.host.Held() }
func (a *Panel) focused() bool          { return a.host.Focused() }
func (a *Panel) talkTab() bool          { return a.host.SelectedTab() == "talk" }
func (a *Panel) savePrefs()             { a.warn(a.host.SavePreferences()) }
func (a *Panel) warn(err error) {
	if err != nil {
		a.SetError(err)
	}
}

// SetError reports a discussion error on the frame thread.
func (a *Panel) SetError(err error) { a.notices().SetError(err) }

func (a *Panel) story() modules.StoryAPI {
	if a.host == nil {
		return nil
	}
	return a.host.Story()
}

func (a *Panel) loreEnabled() bool {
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

func (a *Panel) hasEntries() bool {
	if st := a.story(); st != nil {
		_, ok := st.Entries()
		return ok
	}
	return false
}

func (a *Panel) material() backend.Material {
	if st := a.story(); st != nil {
		_, setting := st.Entries()
		return backend.Material{Setting: setting, Outline: st.HasOutlines()}
	}
	return backend.Material{}
}

func (a *Panel) chapterOutline(id string) string {
	if st := a.story(); st != nil {
		s, _ := st.Outline(id)
		return s
	}
	return ""
}

func (a *Panel) refreshLore() error {
	if st := a.story(); st != nil {
		return st.RefreshLore()
	}
	return a.host.Refresh()
}

func (a *Panel) nodeTitle(id string) string {
	if a.host == nil || a.content() == nil {
		return ""
	}
	n, ok := a.content().Tree().Node(id)
	if ok {
		return n.Title
	}
	return ""
}

func (a *Panel) findInChapter(id, text string) { a.host.FindInChapter(id, text) }

func (a *Panel) entryNavigationAvailable() bool { return a.loreEnabled() }

func (a *Panel) showEntry(e workspace.Entry) {
	if st := a.story(); st != nil {
		st.OpenEntry(e)
	}
}

func (a *Panel) run(c *ui.Context, label string, fn func(context.Context) (func(), error)) {
	a.runServices(c.Services(), label, fn)
}

func (a *Panel) runServices(sv ui.Services, label string, fn func(context.Context) (func(), error)) {
	turn := a.Turn
	a.cancel = a.host.CancelRequest
	a.host.Request(sv, label, func(parent context.Context) (func(), error) {
		ctx, cancel := context.WithCancel(parent)
		defer cancel()
		apply, err := fn(ctx)
		return func() {
			if a.Turn != turn {
				return
			}
			a.UpdateSuggestions()
			if apply != nil {
				apply()
			}
			if a.suggestions != nil {
				a.suggestions.Finish(turn.Session)
			}
			turn.Active = false
			a.warn(a.Refresh())
		}, err
	})
}

func keyHint(k string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + k
	}
	return "Ctrl+" + k
}

func sendKeys() string {
	if runtime.GOOS == "darwin" {
		return "⌘↩"
	}
	return "Ctrl+Enter"
}

func talkDay(id string, now time.Time) string {
	t, err := time.ParseInLocation("20060102-1504", id[:min(len(id), 13)], time.Local)
	if err != nil {
		return ""
	}
	return kit.DayOf(t, now)
}

func isLocal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func (a *Panel) destination(sel workspace.Selection) string {
	for _, p := range a.backend().Providers() {
		if p.ID == sel.Provider {
			u, err := url.Parse(p.BaseURL)
			if err != nil {
				return locales.SettingsInvalidAddress()
			}
			kind := locales.SettingsRemote()
			if isLocal(p.BaseURL) {
				kind = locales.SettingsLocal()
			}
			return kind + " " + u.Host + " / " + sel.Model
		}
	}
	return locales.ChatNeedModel()
}

func (a *Panel) reset() {
	if a.cancel != nil {
		a.cancel()
	}
	a.Turn = &Turn{}
	a.Input = ""
	a.Quotes = nil
	a.Source = nil
	a.SourceOpen = false
	a.ContextReply = ""
	a.Talks = false
	a.Chat = ui.ListState{}
}

// ProgressVisible reports whether the current reply is shown on the frame thread.
func (a *Panel) ProgressVisible() bool {
	return a.Turn != nil && a.Turn.Active && a.Session == a.Turn.Session && a.TalkShown()
}
