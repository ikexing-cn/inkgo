package desk

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutlineUsesPublicContractsAndDeskNeverCallsConcreteOutline(t *testing.T) {
	for _, dir := range []string{".", "../modules/story/outline"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if dir == "../modules/story/outline" {
				for _, imp := range file.Imports {
					if imp.Path.Value == "\"writer/desk\"" {
						t.Fatal(name, "imports desk")
					}
				}
				continue
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				receiver, ok := sel.X.(*ast.SelectorExpr)
				if ok && receiver.Sel.Name == "plan" {
					t.Errorf("%s directly calls outline method %s", name, sel.Sel.Name)
				}
				return true
			})
		}
	}
}
