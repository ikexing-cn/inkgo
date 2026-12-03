package talkbook

import (
	"os/exec"
	"strings"
	"testing"
)

func TestNeutralBookDoesNotImportDiscussionOrHostModules(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, "writer/modules/ai/talkbook").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	for _, imp := range strings.Fields(string(out)) {
		if imp == "writer/modules/ai/engine" || strings.HasPrefix(imp, "writer/ext") || imp == "writer/modules/story" {
			t.Fatalf("talkbook imports %s", imp)
		}
	}
}
