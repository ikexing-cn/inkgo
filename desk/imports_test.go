package desk

import (
	"os/exec"
	"slices"
	"sort"
	"strings"
	"testing"
)

// What each package under desk may depend on, through direct imports.
// desk draws UI chrome and delegates domain workflows via writer/modules
// interfaces alone without importing any concrete modules/* implementation.
func TestImports(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}} {{join .Imports " "}}`, "writer/desk/...").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	deps := map[string][]string{}
	var packages []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		deps[f[0]] = f[1:]
		packages = append(packages, f[0])
	}
	if !slices.Contains(deps["writer/desk"], "writer/modules") {
		t.Fatalf("desk missing writer/modules dependency: %q", deps["writer/desk"])
	}
	sort.Strings(packages)
	within := func(p, root string) bool { return p == root || strings.HasPrefix(p, root+"/") }
	for _, p := range packages {
		wrong := slices.DeleteFunc(slices.Clone(deps[p]), func(d string) bool {
			underDesk := within(d, "writer/desk")
			switch {
			case within(d, "writer/ext") || within(d, "writer/ai") || within(d, "writer/model") || within(d, "writer/writing") || within(d, "writer/inference") || within(d, "writer/prompt") || within(d, "writer/tokens") || within(d, "writer/talkbook") || (strings.HasPrefix(d, "writer/modules/")):
				return false
			case p == "writer/desk":
				return true
			case p == "writer/desk/book":
				return !underDesk && !within(d, "writer/editor") && !within(d, "github.com/egoist/mygo")
			case p == "writer/desk/kit":
				return !underDesk
			}
			return !underDesk || d == "writer/desk/kit" || d == "writer/desk/book"
		})
		if len(wrong) > 0 {
			t.Errorf("%s depends on %s", p, strings.Join(wrong, ", "))
		}
	}
}
