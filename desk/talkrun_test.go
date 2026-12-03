package desk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/engine"
	talkmod "writer/modules/ai/talk"
	"writer/workspace"
)

func awaitJob(t *testing.T, a *App) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !a.jobs.pending(); {
		if time.Now().After(end) {
			t.Fatal("worker did not return")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestOldRequestCannotFinishNewWork(t *testing.T) {
	a := newApp("")
	oldReady, newReady := make(chan struct{}), make(chan struct{})
	defer close(newReady)
	var oldCtx context.Context
	oldApplied := false
	a.work(ui.Services{}, "old", func(ctx context.Context) (func(), error) {
		oldCtx = ctx
		<-oldReady
		return func() { oldApplied = true }, errors.New("old failure")
	})
	a.resetView()
	a.work(ui.Services{}, "new", func(ctx context.Context) (func(), error) {
		<-newReady
		return nil, nil
	})
	close(oldReady)
	awaitJob(t, a)
	a.poll()
	if oldApplied || a.busy != "new" || a.cancel == nil || a.errorText() != "" || oldCtx.Err() != context.Canceled {
		t.Fatal("old result affected the new request", oldApplied, a.busy, a.errorText())
	}
	a.cancel()
}

type capturedStream struct {
	backend.Backend
	progress func(talkmod.Progress)
	step     func(workspace.Event)
}

func (s *capturedStream) Build(_ *workspace.Store, _ backend.Material, _ []modules.AITool, _ *engine.Writing, progress func(talkmod.Progress), step func(workspace.Event)) (talkmod.Talk, error) {
	s.progress, s.step = progress, step
	return nil, nil
}

func TestOldStreamCannotEnterNewDiscussion(t *testing.T) {
	a, _, _ := fixture(t)
	stream := &capturedStream{Backend: aiViewOf(a).Backend()}
	talkOf(a).Build = stream.Build
	start := true
	stillTester(func(c *ui.Context) {
		if start {
			start = false
			if _, err := talkOf(a).Talk(c); err != nil {
				t.Fatal(err)
			}
		}
	}, 64, 64)
	old := talkOf(a).Turn
	a.setExtension("talk", false, false)
	a.setExtension("talk", true, false)
	talkOf(a).Turn = &talkmod.Turn{}
	a.SetError(errors.New("current error"))
	stream.progress(talkmod.Progress{Text: "old reply"})
	stream.step(workspace.Event{Revision: "old revision"})
	a.poll()
	_, text, steps, _ := talkOf(a).Turn.Live.Read()
	if text != "" || len(steps) != 0 || a.errorText() != "current error" {
		t.Fatal("old stream changed the new discussion")
	}
	_, text, steps, _ = old.Live.Read()
	if text != "" || len(steps) != 1 {
		t.Fatal("old stream did not remain with its own turn")
	}
}
