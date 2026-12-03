package desk

import (
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLoreImportsOnlyPublicHostContracts(t *testing.T) {
	err := filepath.WalkDir("../modules/story", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			pkg, _ := strconv.Unquote(imp.Path.Value)
			switch pkg {
			case "writer/editor", "writer/modules", "writer/desk/kit", "writer/desk/book", "writer/workspace", "writer/locales", "writer/prefs", "writer/internal/textclip":
				continue
			}
			if strings.HasPrefix(pkg, "writer/modules/story/") || strings.HasPrefix(pkg, "github.com/egoist/mygo/") {
				continue
			}
			if p, err := build.Default.Import(pkg, "", build.FindOnly); err == nil && p.Goroot {
				continue
			}
			t.Errorf("%s imports %s", path, pkg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeskReachesLoreOnlyThroughPublicNavigation(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			pkg, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(pkg, "writer/modules/story") || strings.HasPrefix(pkg, "writer/ext/lore") {
				t.Errorf("%s imports %s outside assembly", path, pkg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
