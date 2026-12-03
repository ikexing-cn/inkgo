package check

import (
	"context"
	"errors"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/workspace"
)

type chapterChecker interface {
	Check(context.Context, string) (workspace.Check, error)
}

type checkRunner struct {
	Cancel context.CancelFunc
	host   modules.JobsHost
	Done   chan checkDone
}

type checkDone struct {
	Chapter string
	Store   *workspace.Store
	Check   workspace.Check
	Err     error
}

func (c *checkRunner) start(pen chapterChecker, store *workspace.Store, chapter string, services ui.Services) {
	if c.Done == nil {
		c.Done = make(chan checkDone, 1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.Cancel = cancel
	done := c.Done
	work := func(parent context.Context) {
		stop := context.AfterFunc(parent, cancel)
		defer stop()
		check, err := pen.Check(ctx, chapter)
		if errors.Is(ctx.Err(), context.Canceled) {
			err = context.Canceled
		}
		cancel()
		done <- checkDone{Chapter: chapter, Store: store, Check: check, Err: err}
	}
	c.host.Run(func(parent context.Context) {
		work(parent)
		services.Invalidate()
	})
}

func (c *checkRunner) stop() {
	if c.Cancel != nil {
		c.Cancel()
	}
}

func (c *checkRunner) finished() (checkDone, bool) {
	select {
	case done := <-c.Done:
		c.Cancel = nil
		return done, true
	default:
		return checkDone{}, false
	}
}
