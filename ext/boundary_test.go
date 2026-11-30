package ext_test

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// extensionImport checks public API imports against the owning Module's graph.
func extensionImport(pkg, imp string, deps []string) error {
	if !strings.HasPrefix(imp, "writer/") && !strings.Contains(strings.Split(imp, "/")[0], ".") {
		if p, err := build.Default.Import(imp, "", build.FindOnly); err == nil && p.Goroot {
			return nil
		}
	}
	for _, allowed := range []string{"writer/ext", "writer/ext/hostapi", "writer/desk/kit", "writer/editor", "writer/locales", "writer/workspace", "writer/desk/book", "writer/internal/atomicfile", "writer/talkbook"} {
		if imp == allowed {
			return nil
		}
	}
	if (pkg == "writer/ext/lore" || pkg == "writer/ext/outline") && slices.Contains([]string{"writer/prompt", "writer/internal/textclip"}, imp) {
		return nil
	}
	if strings.HasPrefix(imp, "github.com/egoist/mygo/") {
		return nil
	}
	if pkg == "writer/ext/ai/aiapi" && imp == "writer/model" {
		return nil
	}
	if pkg == "writer/ext/check" && imp == "writer/internal/textclip" {
		return nil
	}
	if pkg == "writer/ext/snaps/textdiff" && imp == "github.com/sergi/go-diff/diffmatchpatch" {
		return nil
	}
	if (pkg == "writer/ext/talk" || pkg == "writer/ext/talk/engine") && slices.Contains([]string{"writer/model", "writer/prompt", "writer/internal/textclip", "writer/tokens"}, imp) {
		return nil
	}
	if (pkg == "writer/ext/usage" && imp == "writer/tokens") || (pkg == "writer/ext/draft" && (imp == "writer/prefs" || imp == "writer/tokens")) {
		return nil
	}
	if (pkg == "writer/ext/ai" || pkg == "writer/ext/ai/aitext") && slices.Contains([]string{"writer/ai", "writer/model", "writer/inference", "writer/writing", "writer/tokens", "writer/prefs", "writer/config"}, imp) {
		return nil
	}
	owner := strings.Split(strings.TrimPrefix(pkg, "writer/ext/"), "/")[0]
	if strings.HasPrefix(imp, "writer/ext/"+owner+"/") {
		return nil
	}
	parts := strings.Split(imp, "/")
	if len(parts) == 4 && parts[0] == "writer" && parts[1] == "ext" && parts[3] == parts[2]+"api" {
		for _, id := range deps {
			if id == parts[2] {
				return nil
			}
		}
	}
	return fmt.Errorf("%s imports forbidden or undeclared dependency %s", pkg, imp)
}

func moduleDependencies(dir string) ([]string, error) {
	files, err := parser.ParseDir(token.NewFileSet(), dir, func(info fs.FileInfo) bool { return !strings.HasSuffix(info.Name(), "_test.go") }, 0)
	if err != nil {
		return nil, err
	}
	var deps []string
	for _, pkg := range files {
		for _, file := range pkg.Files {
			aliases := map[string]bool{}
			for _, imp := range file.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				if path == "writer/ext" {
					name := "ext"
					if imp.Name != nil {
						name = imp.Name.Name
					}
					aliases[name] = true
				}
			}
			var scanErr error
			ast.Inspect(file, func(node ast.Node) bool {
				if scanErr != nil {
					return false
				}
				lit, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				typ, ok := lit.Type.(*ast.SelectorExpr)
				if !ok || typ.Sel.Name != "Module" {
					return true
				}
				qualifier, ok := typ.X.(*ast.Ident)
				if !ok || !aliases[qualifier.Name] {
					return true
				}
				for _, element := range lit.Elts {
					kv, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Requires" && key.Name != "Optional" {
						continue
					}
					list, ok := kv.Value.(*ast.CompositeLit)
					if !ok {
						scanErr = fmt.Errorf("dependency list must be literal in %s", dir)
						return false
					}
					for _, item := range list.Elts {
						value, ok := item.(*ast.BasicLit)
						if !ok {
							scanErr = fmt.Errorf("dependency ID must be literal in %s", dir)
							return false
						}
						id, err := strconv.Unquote(value.Value)
						if err != nil {
							scanErr = err
							return false
						}
						deps = append(deps, id)
					}
				}
				return true
			})
			if scanErr != nil {
				return nil, scanErr
			}
		}
	}
	return deps, nil
}

func TestProductionDependencyBoundaries(t *testing.T) {
	root := filepath.Clean("..")
	deps := map[string][]string{}
	for _, tree := range []string{"ext", "desk"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(dir string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			p, err := build.Default.ImportDir(dir, 0)
			if _, ok := err.(*build.NoGoError); ok {
				return nil
			}
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, dir)
			pkg := "writer/" + filepath.ToSlash(rel)
			for _, imp := range p.Imports {
				switch {
				case pkg == "writer/ext" || pkg == "writer/ext/hostapi":
					if imp == "writer/shelf" || imp == "writer/desk" || strings.HasPrefix(imp, "writer/desk/") && imp != "writer/desk/kit" && imp != "writer/desk/book" {
						t.Errorf("%s imports %s", pkg, imp)
					}
					if pkg == "writer/ext" {
						if p, err := build.Default.Import(imp, "", build.FindOnly); err != nil || !p.Goroot {
							t.Errorf("ext must use only standard library: %s", imp)
						}
					} else {
						allowed := imp == "writer/ext" || imp == "github.com/egoist/mygo/ui" || imp == "writer/desk/kit" || imp == "writer/editor" || imp == "writer/workspace" || imp == "writer/desk/book"
						if !allowed {
							p, err := build.Default.Import(imp, "", build.FindOnly)
							if err != nil || !p.Goroot {
								t.Errorf("hostapi imports outside its contracts: %s", imp)
							}
						}
					}
				case strings.HasPrefix(pkg, "writer/desk"):
					if strings.HasPrefix(imp, "writer/ext/") && imp != "writer/ext/hostapi" && !deskContextImport(pkg, imp) && !deskLoreImport(pkg, imp) && !deskAIImport(pkg, imp) {
						t.Errorf("%s imports concrete extension %s", pkg, imp)
					}
				default:
					id := strings.Split(strings.TrimPrefix(pkg, "writer/ext/"), "/")[0]
					if _, ok := deps[id]; !ok {
						list, err := moduleDependencies(filepath.Join(root, "ext", id))
						if err != nil {
							return err
						}
						deps[id] = list
					}
					if err := extensionImport(pkg, imp, deps[id]); err != nil {
						t.Error(err)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublicAPIImportWithoutDeclaredDependencyFails(t *testing.T) {
	imp := "writer/ext/context/contextapi"
	if extensionImport("writer/ext/fake", imp, nil) == nil {
		t.Fatal("undeclared API import accepted")
	}
	if err := extensionImport("writer/ext/fake", imp, []string{"context"}); err != nil {
		t.Fatal(err)
	}
	if extensionImport("writer/ext/fake", "writer/ext/context/internal", []string{"context"}) == nil {
		t.Fatal("private import accepted")
	}
}

func TestExtensionsMayImportOwnSubpackagesAndBookData(t *testing.T) {
	for _, imp := range []string{"writer/ext/export/format", "writer/ext/export/format/internal", "writer/workspace", "writer/desk/book", "writer/internal/atomicfile", "writer/talkbook"} {
		if err := extensionImport("writer/ext/export/format", imp, nil); err != nil {
			t.Error(err)
		}
	}
}

func TestExtensionsCannotImportOtherPrivateSubpackages(t *testing.T) {
	if extensionImport("writer/ext/phone", "writer/ext/export/format", []string{"export"}) == nil {
		t.Fatal("private subpackage accepted")
	}
}

func TestExtensionsCannotImportDeskOrShelf(t *testing.T) {
	for _, imp := range []string{"writer/desk", "writer/shelf"} {
		if extensionImport("writer/ext/export", imp, nil) == nil {
			t.Errorf("accepted %s", imp)
		}
	}
}

func TestModuleDependenciesIncludeLiteralsReturnedFromFunctions(t *testing.T) {
	dir := t.TempDir()
	source := `package fake
import "writer/ext"
var Other = ext.Module{Optional: []string{"lore"}}
func New() ext.Module {
 return ext.Module{Requires: []string{"context"}, Optional: []string{"marks"}}
}
`
	if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	deps, err := moduleDependencies(dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(deps)
	if !slices.Equal(deps, []string{"context", "lore", "marks"}) {
		t.Fatal(deps)
	}
	if extensionImport("writer/ext/fake", "writer/ext/undeclared/undeclaredapi", deps) == nil {
		t.Fatal("undeclared import accepted")
	}
	if err := extensionImport("writer/ext/fake", "writer/ext/context/contextapi", deps); err != nil {
		t.Fatal(err)
	}
}

func TestModuleDependenciesRejectNonliteralListsInsideFunctions(t *testing.T) {
	for _, field := range []string{"Requires", "Optional"} {
		t.Run(field, func(t *testing.T) {
			dir := t.TempDir()
			source := "package fake\nimport \"writer/ext\"\nfunc New() ext.Module { return ext.Module{" + field + ": dependencies} }\n"
			if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte(source), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := moduleDependencies(dir); err == nil {
				t.Fatal("nonliteral dependencies accepted")
			}
		})
	}
}

// deskContextImport remains for the host material assembly.
// Only the host package may consume the context public contract.
func deskContextImport(pkg, imp string) bool {
	return pkg == "writer/desk" && imp == "writer/ext/context/contextapi"
}

func TestDeskContextExceptionDoesNotAllowConcreteOutline(t *testing.T) {
	if !deskContextImport("writer/desk", "writer/ext/context/contextapi") || deskContextImport("writer/desk", "writer/ext/outline") || deskContextImport("writer/desk/book", "writer/ext/context/contextapi") {
		t.Fatal("context exception escaped its named boundary")
	}
}

// deskLoreImport is temporary: author entry actions and AI-off cleanup still use navigation.
// Only their host package may consume entry navigation.
func deskLoreImport(pkg, imp string) bool {
	return pkg == "writer/desk" && imp == "writer/ext/lore/loreapi"
}

func TestDeskLoreExceptionDoesNotAllowConcreteLore(t *testing.T) {
	if !deskLoreImport("writer/desk", "writer/ext/lore/loreapi") || deskLoreImport("writer/desk", "writer/ext/lore") || deskLoreImport("writer/desk/book", "writer/ext/lore/loreapi") {
		t.Fatal("lore exception escaped its named boundary")
	}
}

// deskAIImport remains for the backend contract and host assembly.
// The exception is only for their public contract, never ext/ai.
func deskAIImport(pkg, imp string) bool { return pkg == "writer/desk" && imp == "writer/ext/ai/aiapi" }

func TestDeskAIExceptionDoesNotAllowConcreteAI(t *testing.T) {
	if !deskAIImport("writer/desk", "writer/ext/ai/aiapi") || deskAIImport("writer/desk", "writer/ext/ai") || deskAIImport("writer/desk/book", "writer/ext/ai/aiapi") {
		t.Fatal("AI exception escaped its boundary")
	}
}

func TestOnlyTalkProductionCodeImportsItsEngine(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".tmp" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if name == "writer/ext/talk/engine" && !strings.HasPrefix(filepath.ToSlash(path), "../ext/talk/") {
				t.Errorf("%s imports talk's engine", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHostAPIHasNoTalkService(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), "hostapi", func(info fs.FileInfo) bool { return !strings.HasSuffix(info.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && id.Name == "TalkService" {
					t.Error("hostapi still declares TalkService")
				}
				return true
			})
		}
	}
}

func TestTemporaryAISettingsUsageAndSuggestionsBridgesAreGone(t *testing.T) {
	files, err := filepath.Glob("hostapi/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"SettingsHostService", "AIUsage", "SuggestionsService"} {
			if strings.Contains(string(data), name) {
				t.Errorf("%s still declares %s", path, name)
			}
		}
	}
	for _, path := range []string{"hostapi/ai_settings.go", "hostapi/suggestions.go"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("temporary bridge remains: %s", path)
		}
	}
}

func TestDeskTemporaryAIContextAndLoreImportsStayInRemainingConsumers(t *testing.T) {
	allowed := map[string][]string{
		"writer/ext/ai/aiapi":           {"app.go", "ai.go", "errtext.go", "extensions.go", "welcome.go"},
		"writer/ext/context/contextapi": {"context.go"},
		"writer/ext/lore/loreapi":       {"entry_navigation.go", "app.go", "take.go"},
	}
	files, err := filepath.Glob("../desk/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if names, ok := allowed[name]; ok && !slices.Contains(names, filepath.Base(path)) {
				t.Errorf("%s added temporary import %s", path, name)
			}
		}
	}
}

func TestExtensionsOwnModelHandles(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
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
		aliases := map[string]bool{}
		for _, imp := range file.Imports {
			if imp.Path.Value == `"writer/inference"` {
				name := "inference"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				aliases[name] = true
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok && sel.Sel.Name == "Model" {
				if pkg, ok := sel.X.(*ast.Ident); ok && aliases[pkg.Name] {
					t.Errorf("%s imports inference.Model; extension model handles belong to aiapi", path)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Desktop", "AIService"} {
		files, _ := filepath.Glob("hostapi/*.go")
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "type "+name+" interface") || strings.Contains(string(data), "const "+name+" ") {
				t.Errorf("obsolete broad capability %s in %s", name, path)
			}
		}
	}
}

func TestDeskDoesNotKnowConversationContracts(t *testing.T) {
	files, err := filepath.Glob("../desk/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			if strings.HasPrefix(strings.Trim(imp.Path.Value, "\""), "writer/ext/talk") {
				t.Errorf("%s imports talk's contract", path)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"TalkStarter", "TalkStarters", "ProposalFrame", "Suggestions"}, id.Name) {
				t.Errorf("%s knows conversation contract %s", path, id.Name)
			}
			return true
		})
	}
}
