// Package shelf keeps the list of the author's works: where each lives,
// when it was last opened, and what it was called then, so the list shows
// without opening every work.
package shelf

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"writer/config"
	"writer/workspace"
)

const Schema = 1

// Book is a work on the shelf, as it was when last opened or closed.
type Book struct {
	Path   string    `json:"path"`
	Name   string    `json:"name"`
	Genre  string    `json:"genre"`
	Words  int       `json:"words"`
	Opened time.Time `json:"opened"`
}

// Shelf is shelf.json.
type Shelf struct {
	Schema  int    `json:"schema"`
	Library string `json:"library"`
	Cards   bool   `json:"cards,omitempty"`
	Books   []Book `json:"books"`
}

// File is the shelf beside the AI configuration at cfgPath.
func File(cfgPath string) string {
	return config.ShelfPath(filepath.Dir(cfgPath))
}

// DefaultLibrary is a 写作 folder in the author's documents.
func DefaultLibrary() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "写作"
	}
	return filepath.Join(home, "Documents", "写作")
}

// Start is a first shelf: the works already in library.
func Start(library string) Shelf {
	s := Shelf{Schema: Schema, Library: library}
	for _, p := range Scan(library) {
		s.Books = append(s.Books, Book{Path: p, Name: filepath.Base(p)})
	}
	return s
}

// Load reads the shelf at path; fresh says there is none yet.
// On a read, decode, or validation error, it returns a non-nil Recovery so
// callers can preserve the unreadable original before saving defaults.
func Load(path string) (s Shelf, fresh bool, recovery *config.Recovery, err error) {
	missing, err := config.LoadJSON(path, &s)
	if missing {
		return Shelf{}, true, nil, nil
	}
	if err != nil {
		return Shelf{}, false, config.NewRecovery(path), err
	}
	if s.Schema != Schema {
		return Shelf{}, false, config.NewRecovery(path), fmt.Errorf("%s: unsupported schema %d", path, s.Schema)
	}
	for _, bk := range s.Books {
		if !filepath.IsAbs(bk.Path) {
			return Shelf{}, false, config.NewRecovery(path), fmt.Errorf("%s: work path %q is not absolute", path, bk.Path)
		}
	}
	return s, false, nil, nil
}

// Save writes the shelf whole, preserving any unreadable original guarded by
// recovery before writing with 0700/0600 permissions.
func (s Shelf) Save(path string, recovery *config.Recovery) error {
	s.Schema = Schema
	if s.Books == nil {
		s.Books = []Book{}
	}
	if err := recovery.Preserve(); err != nil {
		return err
	}
	return config.WriteJSON(path, s)
}

// SameFolder tells whether two work paths are the same folder.
func SameFolder(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Find is the index of the work at path, or -1.
func (s *Shelf) Find(path string) int {
	return slices.IndexFunc(s.Books, func(b Book) bool { return SameFolder(b.Path, path) })
}

// Put adds the work or updates what the shelf remembers of it.
func (s *Shelf) Put(b Book) {
	if i := s.Find(b.Path); i >= 0 {
		if b.Opened.IsZero() {
			b.Opened = s.Books[i].Opened
		}
		s.Books[i] = b
		return
	}
	s.Books = append(s.Books, b)
}

// Remove takes the work off the shelf; its folder is left alone.
func (s *Shelf) Remove(path string) {
	if i := s.Find(path); i >= 0 {
		s.Books = slices.Delete(s.Books, i, i+1)
	}
}

// Relocate points the work at from to its new folder, keeping when it was
// last opened.
func (s *Shelf) Relocate(from, to string) {
	i := s.Find(from)
	if i < 0 {
		return
	}
	if j := s.Find(to); j >= 0 && j != i {
		s.Books = slices.Delete(s.Books, i, i+1) // the new folder is already on the shelf
		return
	}
	s.Books[i].Path = to
}

// Recent is the works by when they were last opened, newest first; works
// never opened come last, by name.
func (s *Shelf) Recent() []Book {
	out := slices.Clone(s.Books)
	slices.SortStableFunc(out, func(a, b Book) int {
		if c := b.Opened.Compare(a.Opened); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

// Scan is the works directly inside dir.
func Scan(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if p := filepath.Join(dir, e.Name()); e.IsDir() && workspace.IsWork(p) {
			out = append(out, p)
		}
	}
	return out
}
