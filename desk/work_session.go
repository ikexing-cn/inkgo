package desk

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/config"
	"writer/desk/book"
	"writer/locales"
	"writer/prefs"
	"writer/workspace"
)

// WorkSession owns the active open work lifecycle: store, book model,
// open tabs/editors, right pane, jobs/work epoch, and book-local prefs.
type WorkSession struct {
	stateMu          sync.Mutex
	prefsRecovery    map[string]*config.Recovery
	stateUnreadable  map[string]bool
	discussionSel    workspace.Selection
	writingSel       workspace.Selection
	selectionsLoaded bool

	Store *workspace.Store
	// book is the work's content as the view reads it; nil while no work is
	// open. It is used on the view thread only.
	book              *book.Book
	path, name, genre string

	workEpoch     uint64
	sessionCtx    context.Context
	sessionStop   context.CancelFunc
	busy          string
	cancel        context.CancelFunc
	jobs          jobs
	nonblocking   bool
	moduleRequest bool
	reqWG         sync.WaitGroup

	doc         docView
	write       writeView
	flash       map[string]time.Time
	prediction  predictionFeed
	leftWriting bool // the work was last on the writing page, not the discussion

	LastSetting, LastWrite, LastProse ui.Rect
}

func (w *WorkSession) goSession(fn func(context.Context)) {
	ctx := w.sessionCtx
	if ctx == nil {
		ctx = context.Background()
	}
	go fn(ctx)
}

func (w *WorkSession) resetSessionState() {
	if w.cancel != nil {
		w.cancel()
	}
	if w.sessionStop != nil {
		w.sessionStop()
	}
	w.sessionCtx, w.sessionStop = context.WithCancel(context.Background())
	w.workEpoch++
	w.busy, w.cancel, w.nonblocking, w.moduleRequest = "", nil, false, false
	w.stateMu.Lock()
	w.discussionSel, w.writingSel, w.selectionsLoaded = workspace.Selection{}, workspace.Selection{}, false
	w.stateMu.Unlock()
	w.flash, w.doc, w.write = map[string]time.Time{}, docView{}, writeView{}
}

// nodeTitle is the title of the chapter of id, as the book has its tree;
// "" when the book has none.
func (w *WorkSession) nodeTitle(id string) string {
	if id == "" || w.book == nil {
		return ""
	}
	if n, ok := w.book.Tree().Node(id); ok {
		return n.Title
	}
	return ""
}

// chapterTitle is the title of chapter node, if the book has it.
func (w *WorkSession) chapterTitle(node string) (string, bool) {
	title, ok := "", false
	if w.book == nil {
		return "", false
	}
	w.book.Tree().Walk(func(nd *workspace.Node, _ int) {
		if !nd.Folder && nd.ID == node {
			title, ok = nd.Title, true
		}
	})
	return title, ok
}

func (w *WorkSession) readPrefsLocked(path string, report func(error)) prefs.Prefs {
	p := prefs.Load(path)
	if p.Unreadable() {
		if w.prefsRecovery == nil {
			w.prefsRecovery = map[string]*config.Recovery{}
		}
		if _, exists := w.prefsRecovery[path]; !exists {
			w.prefsRecovery[path] = p.Recovery()
		}
		if w.stateUnreadable == nil {
			w.stateUnreadable = map[string]bool{}
		}
		if !w.stateUnreadable[path] {
			w.stateUnreadable[path] = true
			if report != nil {
				report(fmt.Errorf("%s", locales.ExtFileUnreadable(path)))
			}
		}
	}
	return p
}

func (w *WorkSession) writePrefs(p prefs.Prefs, path string) error {
	w.stateMu.Lock()
	defer w.stateMu.Unlock()
	return w.writePrefsLocked(p, path)
}

func (w *WorkSession) writePrefsLocked(p prefs.Prefs, path string) error {
	if rec := w.prefsRecovery[path]; rec != nil {
		if err := rec.Preserve(); err != nil {
			return err
		}
		delete(w.prefsRecovery, path)
	}
	err := p.Save(path)
	if err == nil && w.stateUnreadable != nil {
		delete(w.stateUnreadable, path)
	}
	return err
}

func (w *WorkSession) modelSelections(report func(error)) (discussion, writing workspace.Selection) {
	if w.Store == nil {
		return workspace.Selection{}, workspace.Selection{}
	}
	w.stateMu.Lock()
	if !w.selectionsLoaded {
		p := w.readPrefsLocked(w.Store.StatePath(), report)
		w.discussionSel, w.writingSel, w.selectionsLoaded = p.Discussion, p.WritingModel, true
	}
	d, wr := w.discussionSel, w.writingSel
	w.stateMu.Unlock()
	return d, wr
}

func (w *WorkSession) saveModelSelections(discussion, writing workspace.Selection, report func(error)) error {
	if w.Store == nil {
		return nil
	}
	path := w.Store.StatePath()
	w.stateMu.Lock()
	defer w.stateMu.Unlock()
	p := w.readPrefsLocked(path, report)
	p.Discussion = discussion
	p.WritingModel = writing
	if err := w.writePrefsLocked(p, path); err != nil {
		return err
	}
	w.discussionSel, w.writingSel, w.selectionsLoaded = discussion, writing, true
	return nil
}
