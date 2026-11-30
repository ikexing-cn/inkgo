package shelf

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"writer/config"
)

func work(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, config.BookFile), []byte("schema: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The shelf is saved and read back whole, and lists the works last opened
// first.
func TestShelfRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inkgo")
	path := File(filepath.Join(dir, "ai.json"))
	if filepath.Base(path) != "shelf.json" {
		t.Fatalf("File() = %q, want shelf.json", path)
	}
	if _, fresh, rec, err := Load(path); err != nil || !fresh || rec != nil {
		t.Fatal(fresh, rec, err)
	}
	now := time.Now().Truncate(time.Second)
	s := Shelf{Library: dir, Cards: true}
	s.Put(Book{Path: filepath.Join(dir, "a"), Name: "甲", Opened: now.Add(-time.Hour)})
	s.Put(Book{Path: filepath.Join(dir, "b"), Name: "乙", Opened: now})
	s.Put(Book{Path: filepath.Join(dir, "c"), Name: "丙"})
	s.Put(Book{Path: filepath.Join(dir, "a"), Name: "甲改", Words: 12}) // keeps when it was opened
	if err := s.Save(path, nil); err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if dirInfo.Mode().Perm() != config.DirPerm {
			t.Fatalf("dir perm = %04o, want %04o", dirInfo.Mode().Perm(), config.DirPerm)
		}
		fileInfo, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fileInfo.Mode().Perm() != config.FilePerm {
			t.Fatalf("file perm = %04o, want %04o", fileInfo.Mode().Perm(), config.FilePerm)
		}
	}

	got, fresh, rec, err := Load(path)
	if err != nil || fresh || rec != nil || !got.Cards || got.Library != dir || len(got.Books) != 3 {
		t.Fatalf("%+v fresh=%v rec=%v err=%v", got, fresh, rec, err)
	}
	var names []string
	for _, b := range got.Recent() {
		names = append(names, b.Name)
	}
	if strings.Join(names, "|") != "乙|甲改|丙" {
		t.Fatal(names)
	}
	if b := got.Books[got.Find(filepath.Join(dir, "a"))]; b.Words != 12 || !b.Opened.Equal(now.Add(-time.Hour)) {
		t.Fatalf("%+v", b)
	}

	got.Relocate(filepath.Join(dir, "a"), filepath.Join(dir, "d"))
	if got.Find(filepath.Join(dir, "a")) >= 0 || got.Books[got.Find(filepath.Join(dir, "d"))].Name != "甲改" {
		t.Fatalf("%+v", got.Books)
	}
	got.Relocate(filepath.Join(dir, "d"), filepath.Join(dir, "b")) // already there: one entry left
	got.Remove(filepath.Join(dir, "c"))
	if len(got.Books) != 1 || got.Books[0].Name != "乙" {
		t.Fatalf("%+v", got.Books)
	}
}

// A shelf that does not read is an error, returns a Recovery, and is never taken for an empty one.
func TestBrokenShelfAndRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shelf.json")
	badInputs := []string{
		`{"schema":1,"books":[`,
		`{"schema":2,"books":[]}`,
		`{"schema":1,"shelves":[]}`,
		`{"schema":1,"books":[{"path":"rel"}]}`,
		`{"schema":1,"theme":"dark","books":[]}`,
		`{"schema":1,"noNames":true,"books":[]}`,
		`{"schema":1,"noGPU":true,"books":[]}`,
	}
	for _, bad := range badInputs {
		if err := os.WriteFile(path, []byte(bad), config.FilePerm); err != nil {
			t.Fatal(err)
		}
		if _, fresh, rec, err := Load(path); err == nil || fresh || rec == nil {
			t.Fatalf("%s: fresh=%v rec=%v err=%v", bad, fresh, rec, err)
		}
	}

	// Saving with the returned Recovery preserves the corrupt original once.
	corrupt := `{"schema":1,"books":[`
	if err := os.WriteFile(path, []byte(corrupt), config.FilePerm); err != nil {
		t.Fatal(err)
	}
	_, fresh, rec, err := Load(path)
	if err == nil || fresh || rec == nil {
		t.Fatalf("expected error + recovery, got fresh=%v rec=%v err=%v", fresh, rec, err)
	}
	replacement := Shelf{Library: dir}
	if err := replacement.Save(path, rec); err != nil {
		t.Fatalf("Save with recovery failed: %v", err)
	}
	replacement.Cards = true
	if err := replacement.Save(path, rec); err != nil {
		t.Fatalf("second Save failed: %v", err)
	}
	backup, err := os.ReadFile(path + ".unreadable")
	if err != nil || string(backup) != corrupt {
		t.Fatalf(".unreadable = (%q, %v), want %q", backup, err, corrupt)
	}

	// Save aborts without overwriting if Preserve fails.
	blockerDir := t.TempDir()
	blockedPath := filepath.Join(blockerDir, "shelf.json")
	if err := os.WriteFile(blockedPath, []byte(corrupt), config.FilePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(blockedPath+".unreadable", "keep"), config.DirPerm); err != nil {
		t.Fatal(err)
	}
	_, _, rec2, err := Load(blockedPath)
	if err == nil || rec2 == nil {
		t.Fatalf("expected error + recovery, got rec=%v err=%v", rec2, err)
	}
	if err := replacement.Save(blockedPath, rec2); err == nil {
		t.Fatal("Save succeeded despite Preserve failure")
	}
	still, err := os.ReadFile(blockedPath)
	if err != nil || string(still) != corrupt {
		t.Fatalf("corrupt original overwritten: (%q, %v)", still, err)
	}
}

// A first shelf holds the works directly inside the library.
func TestStartScansTheLibrary(t *testing.T) {
	lib := t.TempDir()
	a := work(t, filepath.Join(lib, "雨城来信"))
	work(t, filepath.Join(lib, "深处", "旧城"))
	if err := os.Mkdir(filepath.Join(lib, "杂物"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Start(lib)
	if s.Library != lib || len(s.Books) != 1 || s.Books[0].Path != a || s.Books[0].Name != "雨城来信" {
		t.Fatalf("%+v", s)
	}
	if len(Start(filepath.Join(lib, "没有")).Books) != 0 {
		t.Fatal("a missing library has works")
	}
}

func TestShelfRejectsTrailingContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shelf.json")
	for _, tail := range []string{"{}", "null", "trailing", "{"} {
		if err := os.WriteFile(path, []byte(`{"schema":1,"books":[]}`+tail), config.FilePerm); err != nil {
			t.Fatal(err)
		}
		if _, fresh, rec, err := Load(path); err == nil || fresh || rec == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("tail %q: fresh=%v rec=%v err=%v", tail, fresh, rec, err)
		}
	}
}

func TestShelfSaveMissingParentCreatesDir(t *testing.T) {
	path := config.ShelfPath(filepath.Join(t.TempDir(), "newdir", "inkgo"))
	if err := (Shelf{Library: "/books"}).Save(path, nil); err != nil {
		t.Fatalf("Save error: %v", err)
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shelf.json not created: %v", err)
	}
}
