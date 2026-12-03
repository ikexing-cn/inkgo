package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"writer/modules/extras"
)

func goalOf(a *App) *extras.GoalPage { return &extrasModOf(a).Goal }
func catsOf(a *App) *catsPage        { return &a.cats }

func focusCommand(t *testing.T) *command {
	t.Helper()
	return cmdFocus
}

func savedGoal(t *testing.T, a *App) extras.Counter {
	t.Helper()
	dir, err := a.Store.LocalExtDir("goal")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "counter.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c extras.Counter
	if err = json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}
