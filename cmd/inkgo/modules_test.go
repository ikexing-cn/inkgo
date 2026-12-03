package main

import (
	"slices"
	"testing"

	"writer/modules"
	"writer/modules/backup"
	"writer/modules/extras"
	"writer/modules/story"
)

func testModules() []modules.Module {
	return []modules.Module{story.New(), backup.New(false), extras.New()}
}

func TestApplicationAssemblyExcludesAbsorbedCoreFeatures(t *testing.T) {
	core := map[string]bool{"focus": true, "find": true, "trash": true, "cats": true, "export": true}
	for _, m := range assembledModules("", "") {
		if core[m.Meta().ID] {
			t.Fatalf("absorbed core feature %q should not be a module", m.Meta().ID)
		}
	}
}

func TestApplicationListsCoarseModulesInOrder(t *testing.T) {
	var ids []string
	for _, m := range assembledModules("", "") {
		ids = append(ids, m.Meta().ID)
	}
	want := []string{"story", "backup", "extras", "ai"}
	if !slices.Equal(ids, want) {
		t.Fatal(ids)
	}
}
