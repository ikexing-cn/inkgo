package talk

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

// Turn is one request's discussion context and streaming mailbox.
type Turn struct {
	Active           bool
	jobs             modules.JobsHost
	Session, Chapter string
	Pending          string
	Quotes           []workspace.Quote
	Live             Live
}

// Live buffers streaming reasoning, reply text, tool steps, and proposals on workers.
type Live struct {
	mu              sync.Mutex
	reasoning, text strings.Builder
	steps           []workspace.Event
	compacting      bool
	proposed        []Streamed
}

// Streamed is a streamed prose edit proposal before the tool call finishes.
type Streamed struct {
	Call     string
	Proposal workspace.Proposal
}

// Add receives worker progress without retaining frame objects.
func (l *Live) Add(p Progress) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.Proposal != nil {
		if i := slices.IndexFunc(l.proposed, func(s Streamed) bool { return s.Call == p.Call }); i >= 0 {
			l.proposed[i].Proposal = *p.Proposal
		} else {
			l.proposed = append(l.proposed, Streamed{p.Call, *p.Proposal})
		}
		return
	}
	l.reasoning.WriteString(p.Reasoning)
	l.text.WriteString(p.Text)
}

// Proposals returns a copy of the streaming proposals.
func (l *Live) Proposals() []Streamed {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.proposed)
}

// Step receives a completed worker event.
func (l *Live) Step(e workspace.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.Role == workspace.RoleDigest {
		l.compacting = e.ID == ""
		return
	}
	l.steps = append(l.steps, e)
	l.text.Reset()
}

// Read returns a thread-safe view snapshot.
func (l *Live) Read() (reasoning, text string, steps []workspace.Event, compacting bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.reasoning.String(), l.text.String(), slices.Clone(l.steps), l.compacting
}

// Talk builds a conversation runner for the current frame.
func (a *Panel) Talk(c *ui.Context) (Talk, error) { return a.talk(c.Services()) }

func (a *Panel) talk(sv ui.Services) (Talk, error) {
	if a.Build == nil || a.Store == nil {
		return nil, &modules.SetupError{Err: errors.New(locales.ChatNeedModel())}
	}
	turn := &Turn{jobs: a.host}
	a.Turn = turn
	if a.suggestions != nil {
		a.suggestions.Begin()
	}
	var tools []modules.AITool
	if a.Tools != nil {
		tools = a.Tools()
	}
	return a.Build(a.Store, a.material(), tools, a.Beside(), func(p Progress) {
		turn.Live.Add(p)
		sv.Invalidate()
	}, func(e workspace.Event) { a.Stepped(turn, sv, e) })
}

// Stepped receives worker events on the worker thread and posts refreshes to the frame thread.
func (a *Panel) Stepped(turn *Turn, sv ui.Services, e workspace.Event) {
	turn.Live.Step(e)
	if e.Revision != "" || e.Role == workspace.RoleDigest && e.ID != "" {
		jobs := turn.jobs
		if jobs == nil {
			jobs = a.host
		}
		if jobs != nil {
			jobs.Post(sv, func() {
				if a.Turn == turn {
					a.SetError(a.refreshLore())
				}
			})
		}
	}
	sv.Invalidate()
}

// Replying reports whether a turn is in flight in the shown session.
func (a *Panel) Replying() bool { return a.Turn.Active && a.Session == a.Turn.Session }

// Send submits the composer text on the frame thread.
func (a *Panel) Send(c *ui.Context) {
	if kit.Trim(a.Input) == "" {
		return
	}
	input, quotes := a.Input, a.Quotes
	words := workspace.Event{Text: input, Quotes: quotes}
	if a.host.Writing() {
		words.Chapter = a.selected()
	}
	a.Input, a.Quotes = "", nil
	a.Say(c, a.Session, words, func() {
		if a.Input == "" {
			a.Input, a.Quotes = input, quotes
		}
	})
}

// Say sends the author's words to session, invoking unsaid if saving fails.
func (a *Panel) Say(c *ui.Context, session string, words workspace.Event, unsaid func()) {
	a.say(c.Services(), session, words, unsaid)
}

func (a *Panel) say(sv ui.Services, session string, words workspace.Event, unsaid func()) {
	talk, err := a.talk(sv)
	if err != nil {
		a.SetError(err)
		if unsaid != nil {
			unsaid()
		}
		return
	}
	words.Role = workspace.RoleUser
	a.Turn.Pending, a.Turn.Quotes = words.Text, words.Quotes
	a.Chat.ScrollToEnd()
	a.runServices(sv, locales.ToastThinking(), func(ctx context.Context) (func(), error) {
		saved, err := talk.Say(ctx, session, words)
		return func() {
			a.Turn.Pending, a.Turn.Quotes = "", nil
			if !saved && unsaid != nil {
				unsaid()
			}
			if a.Session == session {
				a.Chat.ScrollToEnd()
			}
		}, err
	})
	a.Turn.Active, a.Turn.Session, a.Turn.Chapter = a.host.Busy(), session, originChapter(append(slices.Clip(a.Events), words))
}

// Retry resumes an unanswered user turn on the frame thread.
func (a *Panel) Retry(c *ui.Context, userID string) {
	talk, err := a.Talk(c)
	if err != nil {
		a.SetError(err)
		return
	}
	session := a.Session
	a.run(c, aitext.ChatRetrying(), func(ctx context.Context) (func(), error) {
		err := talk.Retry(ctx, session, userID)
		return func() {
			if a.Session == session {
				a.Chat.ScrollToEnd()
			}
		}, err
	})
	a.Turn.Active, a.Turn.Session, a.Turn.Chapter = a.host.Busy(), session, originChapter(a.Events)
}
