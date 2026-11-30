// Package config defines Inkgo's machine-local and book-local configuration
// paths, unified file permissions, strict JSON I/O, and corrupt-file recovery.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"writer/internal/atomicfile"
	"writer/internal/strictjson"
)

const (
	// DirName is the application folder under os.UserConfigDir.
	DirName = "inkgo"
	// BookDirName is the machine-local state folder inside a book directory.
	BookDirName = ".inkgo"
	// BookFile is the portable book metadata filename inside a book directory.
	BookFile = "book.yaml"
	// KeyringService is the OS keychain service name for provider API keys.
	KeyringService = "inkgo"

	// DirPerm is the permission mode applied when creating configuration directories.
	DirPerm fs.FileMode = 0o700
	// FilePerm is the permission mode applied when writing configuration files.
	FilePerm fs.FileMode = 0o600
)

// Dir returns Inkgo's machine-local configuration directory (<UserConfigDir>/inkgo).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, DirName), nil
}

// SettingsPath returns the path to settings.json inside dir.
func SettingsPath(dir string) string { return filepath.Join(dir, "settings.json") }

// ShelfPath returns the path to shelf.json inside dir.
func ShelfPath(dir string) string { return filepath.Join(dir, "shelf.json") }

// AIPath returns the path to ai.json inside dir.
func AIPath(dir string) string { return filepath.Join(dir, "ai.json") }

// ModelsCachePath returns the path to the models.dev cache inside dir.
func ModelsCachePath(dir string) string { return filepath.Join(dir, "models.json") }

// ModelsMetaPath returns the path to models.dev sync metadata inside dir.
func ModelsMetaPath(dir string) string { return filepath.Join(dir, "models-meta.json") }

// BookStatePath returns the machine-local state file path inside bookDir.
func BookStatePath(bookDir string) string {
	return filepath.Join(bookDir, BookDirName, "state.json")
}

// WriteJSON formats v as indented JSON with a trailing newline, creates parent
// directories with 0700, and atomically writes the file with 0600.
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeJSONBytes(path, b)
}

func writeJSONBytes(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), DirPerm); err != nil {
		return err
	}
	return atomicfile.Write(path, append(b, '\n'), FilePerm)
}

// LoadJSON reads path and decodes it via strictjson.Decode.
// If path does not exist, it returns missing=true, err=nil.
func LoadJSON(path string, dst any) (missing bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if err := strictjson.Decode(b, dst); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return false, nil
}

// Recovery moves an unreadable configuration file to <path>.unreadable at most
// once before a replacement is written.
type Recovery struct {
	mu   sync.Mutex
	path string
	done bool
}

// NewRecovery returns a one-shot corrupt-file recovery guard for path.
func NewRecovery(path string) *Recovery {
	return &Recovery{path: path}
}

// Preserve moves the unreadable file at r's path to <path>.unreadable once.
// It is a no-op on a nil Recovery or after a successful preservation.
func (r *Recovery) Preserve() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return nil
	}
	if err := PreserveUnreadable(r.path); err != nil {
		return err
	}
	r.done = true
	return nil
}

// PreserveUnreadable moves path to <path>.unreadable if path exists.
// It fails if path is a non-regular file (such as a directory or symlink) or if
// the rename fails, preventing callers from overwriting the corrupt original.
func PreserveUnreadable(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cannot preserve unreadable file: %s is not a regular file", path)
	}
	if err := os.Rename(path, path+".unreadable"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
