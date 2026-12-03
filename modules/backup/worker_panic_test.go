package backup

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/modules"
	"writer/modules/backup/archive"
	"writer/workspace"
)

type panicContext struct{ context.Context }

func (panicContext) Err() error { panic("backup worker") }

type panicHost struct {
	snapHost
	session *modules.Session
}

func (j *panicHost) StartJob(_ ui.Services, fn func(context.Context) func()) {
	j.session.Go(func(ctx context.Context) { fn(panicContext{ctx}) })
}

func TestWorkerPanicClosesDoneAndAllowsLeave(t *testing.T) {
	for _, leave := range []string{"backupNow", "close"} {
		t.Run(leave, func(t *testing.T) {
			st, err := workspace.Create(filepath.Join(t.TempDir(), "book"), "Book", "", "en")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			h := &panicHost{
				snapHost: snapHost{
					store:       st,
					content:     book.Open(st),
					pal:         kit.LightPalette(),
					rawSettings: map[string][]byte{},
				},
			}
			mod := New(false)
			reg, err := modules.NewRegistry(modules.RegistryOptions{}, h, mod)
			if err != nil {
				t.Fatal(err)
			}
			defer reg.Close()
			if err := reg.Open(st.Root()); err != nil {
				t.Fatal(err)
			}
			h.session = reg.Session("backup")

			mod.Backup.Configure(archive.Settings{Dir: t.TempDir()})
			mod.Backup.Run(ui.Services{})
			select {
			case <-mod.Backup.State.Done:
			case <-time.After(time.Second):
				t.Fatal("worker did not close done")
			}
			// Worker panic is guaranteed to be recorded before State.Done closes.
			if got := mod.Backup.State.WorkerPanic(); got != "backup worker" {
				t.Fatalf("expected recorded worker panic before Done closed, got %v", got)
			}

			finished := make(chan struct{})
			go func() {
				if leave == "backupNow" {
					mod.Backup.backupNow()
				} else {
					reg.Close()
				}
				close(finished)
			}()
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("leave stuck after panic")
			}

			tt := ui.NewTester(func(c *ui.Context) { ui.Text(c, "next frame") }, 160, 64)
			tt.Frame()
			tt.Frame()
			if !tt.HasText("next frame") {
				t.Fatal("next frame did not draw")
			}
		})
	}
}
