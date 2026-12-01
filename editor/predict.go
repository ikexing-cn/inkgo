package editor

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
)

// GhostProvider supplies inline ghost-text suggestions after the caret. What it
// returns is display-only until accepted with Tab.
type GhostProvider interface {
	Suggest(ctx context.Context, before string) (string, error)
}

type ghostState struct {
	ghost                 string
	ghostAt, ghostVer     int
	suggestVer, suggestAt int
	suggesting, asked     bool
	stop                  context.CancelFunc
	results               chan ghostResult
}

type ghostResult struct {
	text    string
	err     error
	ver, at int
}

func (e *Editor) canSuggest() bool {
	return !e.opts.ReadOnly && !e.opts.GhostDisabled && e.opts.GhostProvider != nil
}

func (p *ghostState) ask(e *Editor, c *ui.Context) {
	if !e.canSuggest() || !e.focused || p.suggesting || e.caret != e.anchor || e.preedit != "" ||
		p.suggestVer == e.Doc.textVer && p.suggestAt == e.caret {
		return
	}
	if e.opts.GhostOnDemand && !p.asked || e.compOpen && !p.asked {
		return // while completions are offered, Tab belongs to them
	}
	if !p.asked {
		if e.caret < e.Doc.Len() && e.Doc.text[e.caret] != '\n' {
			return // automatic ghost text continues at paragraph ends
		}
		if wait := e.opts.GhostDelay - time.Since(e.lastEdit); wait > 0 {
			c.After(wait)
			return
		}
	}
	p.asked = false
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	p.stop, p.suggesting = cancel, true
	p.suggestVer, p.suggestAt = e.Doc.textVer, e.caret
	ver, at := e.Doc.textVer, e.caret
	from := max(0, at-2000)
	before := e.Doc.Slice(from, at)
	provider, results, sv := e.opts.GhostProvider, p.results, c.Services()
	go func() {
		s, err := provider.Suggest(ctx, before)
		results <- ghostResult{text: singleLine(s), err: err, ver: ver, at: at}
		sv.Invalidate()
	}()
}

func (p *ghostState) poll(e *Editor) {
	for {
		select {
		case r := <-p.results:
			if r.ver != p.suggestVer || r.at != p.suggestAt {
				continue // a request cancelled since
			}
			p.suggesting, p.stop = false, nil
			if r.err == nil && r.ver == e.Doc.textVer && r.at == e.caret && r.text != "" {
				p.ghost, p.ghostAt, p.ghostVer = r.text, r.at, r.ver
			}
		default:
			return
		}
	}
}

func (p *ghostState) cancel() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	p.suggesting = false
}

func (p *ghostState) valid(e *Editor) bool {
	return !e.opts.GhostDisabled && p.ghost != "" && p.ghostAt == e.caret && e.anchor == e.caret &&
		p.ghostVer == e.Doc.textVer && e.preedit == ""
}

func (p *ghostState) dismiss(e *Editor) {
	p.ghost = ""
	p.cancel()
	p.suggestVer, p.suggestAt = e.Doc.textVer, e.caret
}

// SetGhostOnDemand controls whether ghost text requests run only when asked
// via RequestGhost / Cmd+J, or also after typing pauses.
func (e *Editor) SetGhostOnDemand(on bool) { e.opts.GhostOnDemand = on }

// GhostOnDemand reports whether ghost text runs only on explicit request.
func (e *Editor) GhostOnDemand() bool { return e.opts.GhostOnDemand }

// SetGhostDisabled turns ghost text requests and display off or back on.
func (e *Editor) SetGhostDisabled(off bool) {
	e.opts.GhostDisabled = off
	if off {
		e.DismissGhost()
		e.ghost.asked = false
	}
}

// GhostDisabled reports whether ghost text is turned off.
func (e *Editor) GhostDisabled() bool { return e.opts.GhostDisabled }

// DismissGhost drops any shown ghost text without re-requesting at this caret.
func (e *Editor) DismissGhost() { e.ghost.dismiss(e) }

// RequestGhost asks the GhostProvider for a suggestion at the caret now,
// regardless of paragraph position or on-demand setting.
func (e *Editor) RequestGhost() {
	if !e.canSuggest() {
		return
	}
	e.ghost.cancel()
	e.ghost.ghost, e.ghost.asked, e.ghost.suggestVer, e.compOpen = "", true, -1, false
}
