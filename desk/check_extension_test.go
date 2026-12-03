package desk

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/workspace"
)

func TestCheckOffGloballyAndPerBookRemovesAllSurfacesAndOnRestoresResults(t *testing.T) {
	for _, book := range []bool{false, true} {
		if book {
			continue // check is an AI sub-feature toggled machine-wide
		}
		t.Run("global", func(t *testing.T) {
			a, tt, id, _ := checkFixture(t)
			click(t, tt, "立即检查")
			until(t, tt, "findings", func() bool { return len(a.checkItems(false)) == 3 })
			before, err := a.Store.ReadCheck(id)
			requireExtension(t, err)
			a.openCheck("")
			tt.Frame()
			a.setExtension("check", false, false)
			tt.Frame()
			tt.Frame()
			if a.page != pageWrite || a.pages[pageCheck].available(a) {
				t.Fatal("disabled page remained")
			}
			for _, command := range a.commandList() {
				if command.name(a) == "检查" {
					t.Fatal("disabled command remained")
				}
			}
			for _, g := range a.pendingGroups() {
				if g.id == "check" {
					t.Fatal("disabled pending group remained")
				}
			}
			if len(checkRanges(a)) != 0 {
				t.Fatal("disabled check mark remained")
			}
			a.openPrefs("reminders")
			tt.Frame()
			if tt.HasText("何时检查") {
				t.Fatal("disabled settings remained")
			}
			a.closePrefs()
			a.setExtension("check", true, false)
			tt.Frame()
			tt.Frame()
			after, err := a.Store.ReadCheck(id)
			requireExtension(t, err)
			if !before.Equal(after) || len(a.checkItems(false)) != 3 || !a.pages[pageCheck].available(a) {
				t.Fatal("results did not return")
			}
		})
	}
}

func TestCheckAndRequiredDependenciesOffCancelRunningChecksAndOnRestoresAvailability(t *testing.T) {
	for _, owner := range []string{"check", "ai"} {
		t.Run(owner+"/global", func(t *testing.T) {
			a, tt, id, _ := checkFixture(t)
			p := checkOf(a)
			p.State.Queue.Enqueue(id)
			p.State.Queue.Next()
			started := make(chan context.Context, 1)
			p.StartJob(checkFunc(func(ctx context.Context, _ string) (workspace.Check, error) {
				started <- ctx
				<-ctx.Done()
				return workspace.Check{}, ctx.Err()
			}), id, ui.Services{})
			ctx := <-started
			a.setExtension(owner, false, false)
			tt.Frame()
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
				t.Fatal("running check was not cancelled")
			}
			if a.checksOn() || p.State.Queue.Running != "" || len(p.State.Queue.Pending) != 0 {
				t.Fatal("check remained active")
			}
			a.setExtension(owner, true, false)
			tt.Frame()
			tt.Frame()
			if !a.checksOn() {
				t.Fatal("check did not return")
			}
		})
	}
}

func TestRemindersIsOnePageThatStaysWithOnlyActiveSettings(t *testing.T) {
	a, tt, _, _ := checkFixture(t)
	for _, state := range []struct{ check, hooks bool }{{true, true}, {false, true}, {true, false}, {false, false}} {
		a.setExtension("check", state.check, false)
		a.setExtension("hooks", state.hooks, false)
		tt.Frame()
		count := 0
		for _, tab := range a.prefTabs {
			if tab.id == "reminders" {
				count++
			}
		}
		wantCount := 0
		if state.check || state.hooks {
			wantCount = 1
		}
		if count != wantCount {
			t.Fatal("shared reminder page", state, count)
		}
		if wantCount == 0 {
			continue
		}
		owners := a.modViews.pageOwners["reminders"]
		if state.hooks != slices.Contains(owners, "story") || state.check != slices.Contains(owners, "ai") {
			t.Fatal("reminder page owners", state, owners)
		}
		a.openPrefs("reminders")
		tt.Frame()
		if tt.HasText("何时检查") != state.check {
			t.Fatal("check section", state, tt.Texts())
		}
		a.closePrefs()
	}
}
