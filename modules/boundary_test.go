package modules_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var legacyImportPrefixes = []string{
	"writer/ext",
	"writer/ai",
	"writer/model",
	"writer/inference",
	"writer/prompt",
	"writer/writing",
	"writer/talkbook",
	"writer/tokens",
}

var concreteModulePrefixes = []string{
	"writer/modules/story",
	"writer/modules/ai",
	"writer/modules/backup",
	"writer/modules/extras",
}

func hasPrefixOrEqual(imp string, prefixes []string) bool {
	for _, p := range prefixes {
		if imp == p || strings.HasPrefix(imp, p+"/") {
			return true
		}
	}
	return false
}

func walkGoImports(t *testing.T, root string, includeTests bool, fn func(rel, imp string)) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == ".tmp" || name == "prototype" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || (!includeTests && strings.HasSuffix(path, "_test.go")) {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(path)
		rel = strings.TrimPrefix(rel, "../")
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			fn(rel, imp)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPhase4ArchitectureBoundaries(t *testing.T) {
	walkGoImports(t, "..", true, func(rel, imp string) {
		// 1. Zero legacy ext/ or deleted top-level AI imports anywhere in the repository.
		if hasPrefixOrEqual(imp, legacyImportPrefixes) {
			t.Errorf("%s imports removed legacy package %s", rel, imp)
		}
		isTest := strings.HasSuffix(rel, "_test.go")

		// 2. editor/ production code has zero writer/* imports.
		if !isTest && strings.HasPrefix(rel, "editor/") && strings.HasPrefix(imp, "writer/") {
			t.Errorf("%s imports domain package %s", rel, imp)
		}

		// 3. desk/ production code never imports concrete modules/{story,ai,backup,extras}.
		if !isTest && strings.HasPrefix(rel, "desk/") && hasPrefixOrEqual(imp, concreteModulePrefixes) {
			t.Errorf("%s imports concrete module package %s", rel, imp)
		}

		// 4. modules/story and modules/ai never import each other (only writer/modules contracts).
		if strings.HasPrefix(rel, "modules/story/") && hasPrefixOrEqual(imp, []string{"writer/modules/ai", "writer/modules/backup", "writer/modules/extras"}) {
			t.Errorf("%s imports sibling module %s", rel, imp)
		}
		if strings.HasPrefix(rel, "modules/ai/") && hasPrefixOrEqual(imp, []string{"writer/modules/story", "writer/modules/backup", "writer/modules/extras"}) {
			t.Errorf("%s imports sibling module %s", rel, imp)
		}
		if strings.HasPrefix(rel, "modules/backup/") && hasPrefixOrEqual(imp, []string{"writer/modules/story", "writer/modules/ai", "writer/modules/extras"}) {
			t.Errorf("%s imports sibling module %s", rel, imp)
		}
		if strings.HasPrefix(rel, "modules/extras/") && hasPrefixOrEqual(imp, []string{"writer/modules/story", "writer/modules/ai", "writer/modules/backup"}) {
			t.Errorf("%s imports sibling module %s", rel, imp)
		}

		// 5. modules/ contract files import zero reflect and zero concrete module subpackages.
		if !isTest && strings.Count(rel, "/") == 1 && strings.HasPrefix(rel, "modules/") {
			if imp == "reflect" || hasPrefixOrEqual(imp, concreteModulePrefixes) {
				t.Errorf("%s violates contract purity by importing %s", rel, imp)
			}
		}
	})
}
