package check

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/modules/ai/aitext"
	"writer/workspace"
)

const (
	checkOnLeave  = ""
	checkOnDemand = "manual"
	checkOnPause  = "always"
)

var checkWhens = []struct {
	When       string
	label, sub func() string
}{
	{checkOnLeave, aitext.StatusWhenAfter, aitext.StatusWhenAfterAbout},
	{checkOnDemand, aitext.StatusWhenManual, aitext.StatusWhenManualAbout},
	{checkOnPause, aitext.StatusWhenWriting, aitext.StatusWhenWritingAbout},
}

type checks struct {
	Queue  workspace.CheckQueue
	Runner checkRunner
	Of     *workspace.Store
	When   string

	Items      cached[checkKey, []Item]
	ItemsMeant cached[checkKey, []Item]
	Listed     cached[checkKey, []Item]

	Tab      int
	Shown    string
	WhenOpen bool
	AskOpen  bool
	Due      []string

	Prose, ProseOf string
	Live           string
	LiveOf         string
	LiveVer        int
}

// Item is a finding with where it is.
type Item struct {
	Node, Title string
	Here        bool
	F           workspace.Finding
	Entry       workspace.Entry
	Also        []Item
}

func entryTitle(e workspace.Entry) string {
	if len(e.Names) > 0 {
		return e.Category + " · " + e.Names[0]
	}
	return e.Category
}

func (a *Panel) loadChecks() {
	if b := a.book(); b != nil {
		a.warn(b.ReloadChecks())
		a.warn(b.ReloadTree())
	}
}

func (a *Panel) hasSetting() bool {
	return slices.ContainsFunc(a.entries(), func(e workspace.Entry) bool { return e.Place == workspace.PlaceBody })
}

func (a *Panel) leaveCheck() {
	if !a.checksOn() {
		return
	}
	w := a.writing()
	k := &a.State
	if w.Node == "" || w.cur().ed == nil || w.cur().lost || a.store() == nil {
		return
	}
	a.pruneStoredCheck(w.Node, w.cur().saved)
	changed := w.cur().changed
	a.host.AcknowledgeChapterChange()
	if !changed || k.When != checkOnLeave || !a.hasSetting() {
		return
	}
	k.Queue.Language = a.store().Work().Language
	k.Queue.EnqueueStale(a.book().Checks(), w.Node, w.cur().saved, a.ai().MinCheck())
}

func (a *Panel) pruneStoredCheck(chapter, text string) {
	had, ok := a.book().Checks()[chapter]
	if !ok {
		return
	}
	had, changed := had.Prune(text)
	if !changed {
		return
	}
	if err := a.book().SaveCheck(chapter, had); err != nil {
		a.warn(err)
	}
}

func (a *Panel) pruneStoredChecks() {
	for _, id := range workspace.PrunableChapters(a.book().Checks()) {
		if ch, err := a.store().ReadChapter(id); err == nil {
			a.pruneStoredCheck(id, ch.Text)
		}
	}
}

func (a *Panel) pollChecks(c *ui.Context) {
	k := &a.State
	if !a.checksOn() {
		a.stopChecks()
		return
	}
	if k.Of != a.store() {
		k.Of = a.store()
		k.Shown, k.Prose, k.ProseOf, k.Tab = "", "", "", 0
		k.Queue.WorkChanged()
		a.loadChecks()
	}
	if d, ok := k.Runner.finished(); ok {
		k.Queue.Finished()
		if d.Store == a.store() {
			a.saveCheckResult(d)
		}
	}
	id, ok := k.Queue.Next()
	if !ok {
		return
	}
	pw, err := a.pen()
	if err != nil {
		k.Queue.CannotStart(id, err)
		return
	}
	k.Runner.start(pw, a.store(), id, c.Services())
}

func (a *Panel) saveCheckResult(d checkDone) {
	k := &a.State
	result, keep := k.Queue.Keep(d.Chapter, a.book().Checks()[d.Chapter], d.Check, d.Err)
	if !keep {
		return
	}
	if err := a.book().SaveCheck(d.Chapter, result); err != nil {
		k.Queue.Fail(d.Chapter, err)
	}
}

func (a *Panel) stopChecks() {
	k := &a.State
	k.Runner.stop()
	k.Queue.Stop()
	k.Queue.Finished()
}

func (a *Panel) checkWhilePausing() {
	if !a.checksOn() {
		return
	}
	w := a.writing()
	k := &a.State
	if k.When != checkOnPause || w.cur().ed == nil || w.Node == "" || w.cur().lost || w.cur().ed.Doc.Version() != w.cur().savedVer || !a.hasSetting() {
		return
	}
	k.Queue.Language = a.store().Work().Language
	k.Queue.AfterPause(w.Node, w.cur().saved, a.book().Checks()[w.Node], a.ai().MinCheck(), w.cur().ed.LastEdit(), time.Now())
}
