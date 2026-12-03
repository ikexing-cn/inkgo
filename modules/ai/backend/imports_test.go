package backend

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// backend draws nothing: aside from what writer/modules itself brings in, no
// package of desk, ext, engine, or mygo is among what it depends on.
func TestImports(t *testing.T) {
	deps := func(pkg string) []string {
		out, err := exec.Command("go", "list", "-deps", pkg).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", pkg, err, out)
		}
		return strings.Fields(string(out))
	}
	base := map[string]bool{}
	for _, d := range deps("writer/modules") {
		base[d] = true
	}
	within := func(p, root string) bool { return p == root || strings.HasPrefix(p, root+"/") }
	wrong := slices.DeleteFunc(deps("writer/modules/ai/backend"), func(d string) bool {
		if base[d] {
			return true
		}
		return !within(d, "writer/desk") && !within(d, "writer/ext") &&
			!within(d, "writer/modules/ai/engine") && !within(d, "github.com/egoist/mygo")
	})
	if len(wrong) > 0 {
		t.Errorf("backend depends on %s", strings.Join(wrong, ", "))
	}
}
