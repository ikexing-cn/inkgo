package prefs

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"writer/config"
	"writer/workspace"
)

func TestLoadPreferences(t *testing.T) {
	path := config.BookStatePath(t.TempDir())
	if p := Load(path); !p.Writing || p.Unreadable() {
		t.Fatalf("new work should open on prose cleanly: %+v", p)
	}
	if err := os.MkdirAll(filepath.Dir(path), config.DirPerm); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		data       string
		tab        string
		writing    bool
		unreadable bool
	}{
		{"empty object", `{}`, "", false, false},
		{"malformed", `{`, "", true, true},
		{"legacy talk_tab rejected", `{"talk_tab":true}`, "", true, true},
		{"legacy fore_tab rejected", `{"fore_tab":true}`, "", true, true},
		{"legacy auto_predict rejected", `{"auto_predict":true}`, "", true, true},
		{"legacy late_after rejected", `{"late_after":5}`, "", true, true},
		{"trailing content rejected", `{}{}`, "", true, true},
		{"invalid discussion selection rejected", `{"discussion":{"provider":"openai"}}`, "", true, true},
		{"invalid writing effort rejected", `{"writing_model":{"provider":"openai","model":"gpt-5","effort":"bogus"}}`, "", true, true},
		{"valid state", `{"pane_tab":"phone","writing":true}`, "phone", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.data), config.FilePerm); err != nil {
				t.Fatal(err)
			}
			p := Load(path)
			if p.PaneTab != tc.tab || p.Writing != tc.writing || p.Unreadable() != tc.unreadable {
				t.Fatalf("%s: got %+v (unreadable=%v)", tc.data, p, p.Unreadable())
			}
			if tc.unreadable && p.Recovery() == nil {
				t.Fatalf("%s: expected non-nil Recovery", tc.data)
			}
		})
	}
}

func TestPreferencesKeepJSONValues(t *testing.T) {
	bookDir := t.TempDir()
	path := config.BookStatePath(bookDir)
	p := Prefs{
		SettingHidden: true,
		Chapter:       "chapter",
		Tabs:          []string{"chapter"},
		Writing:       true,
		PaneTab:       "phone",
		Carets:        map[string]int{"chapter": 3},
		Discussion:    workspace.Selection{Provider: "deepseek", Model: "deepseek-chat", Effort: "low"},
		WritingModel:  workspace.Selection{Provider: "anthropic", Model: "claude-sonnet", Effort: "high"},
		Switches:      map[string]bool{"ai": false, "story": true},
		ModuleSettings: map[string]json.RawMessage{
			"export": json.RawMessage(`{"pen":"雨声"}`),
		},
		Extensions: map[string]json.RawMessage{
			"story": json.RawMessage(`{"tab":"lore"}`),
		},
	}
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	gotRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", gotRaw, err)
	}
	if !strings.HasSuffix(string(gotRaw), "\n") || !strings.Contains(string(gotRaw), "\n  ") {
		t.Fatalf("expected formatted JSON with trailing newline, got:\n%s", gotRaw)
	}
	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(filepath.Dir(path))
		if err != nil || dirInfo.Mode().Perm() != config.DirPerm {
			t.Fatalf("dir perm = (%v, %v)", dirInfo, err)
		}
		fileInfo, err := os.Stat(path)
		if err != nil || fileInfo.Mode().Perm() != config.FilePerm {
			t.Fatalf("file perm = (%v, %v)", fileInfo, err)
		}
	}

	q := Load(path)
	if q.Unreadable() || q.Carets["chapter"] != 3 ||
		q.Discussion != p.Discussion || q.WritingModel != p.WritingModel ||
		!reflect.DeepEqual(q.Switches, p.Switches) {
		t.Fatalf("loaded mismatch: %+v", q)
	}
	var gotMod, wantMod bytes.Buffer
	_ = json.Compact(&gotMod, q.ModuleSettings["export"])
	_ = json.Compact(&wantMod, p.ModuleSettings["export"])
	if gotMod.String() != wantMod.String() {
		t.Fatalf("ModuleSettings = %s, want %s", gotMod.String(), wantMod.String())
	}
	var gotExt, wantExt bytes.Buffer
	_ = json.Compact(&gotExt, q.Extensions["story"])
	_ = json.Compact(&wantExt, p.Extensions["story"])
	if gotExt.String() != wantExt.String() {
		t.Fatalf("Extensions = %s, want %s", gotExt.String(), wantExt.String())
	}

	if err := (Prefs{}).Save(filepath.Join(path, "state.json")); err == nil {
		t.Fatal("write failure lost")
	}
}

func TestPreferencesSaveValidatesSelections(t *testing.T) {
	path := config.BookStatePath(t.TempDir())
	if err := (Prefs{Discussion: workspace.Selection{Provider: "openai"}}).Save(path); err == nil {
		t.Fatal("Save accepted incomplete Discussion selection")
	}
	if err := (Prefs{WritingModel: workspace.Selection{Provider: "openai", Model: "gpt-5", Effort: "invalid"}}).Save(path); err == nil {
		t.Fatal("Save accepted invalid WritingModel effort")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid Save created file: %v", err)
	}
}

// What the desk remembers of a work is written whole: the file is put in
// place of the last, with nothing left beside it.
func TestPrefsAreWrittenWhole(t *testing.T) {
	path := config.BookStatePath(t.TempDir())
	p := Prefs{Chapter: "chapter"}
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), p.Chapter) {
		t.Fatalf("%s, %v", b, err)
	}
	if _, err = os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("a file left beside it: %v", err)
	}
}

func TestUnreadablePreferencesPreserveOriginalOnce(t *testing.T) {
	path := config.BookStatePath(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(path), config.DirPerm); err != nil {
		t.Fatal(err)
	}
	original := []byte("{ broken\n")
	if err := os.WriteFile(path, original, config.FilePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".unreadable", []byte("older"), config.FilePerm); err != nil {
		t.Fatal(err)
	}
	p := Load(path)
	if !p.Unreadable() || !p.Writing {
		t.Fatal(p)
	}
	for range 2 {
		if err := p.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path + ".unreadable")
	if err != nil || string(b) != string(original) {
		t.Fatal(string(b), err)
	}
	b, err = os.ReadFile(path)
	if err != nil || !json.Valid(b) {
		t.Fatal(string(b), err)
	}
}

func TestReadFailurePreservesBytesWhenReadingRecovers(t *testing.T) {
	path := config.BookStatePath(t.TempDir())
	// A directory gives a deterministic I/O read failure, including as root.
	if err := os.MkdirAll(path, config.DirPerm); err != nil {
		t.Fatal(err)
	}
	p := Load(path)
	if !p.Unreadable() {
		t.Fatal("missing read failure")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	original := `{"extensions":{"inactive":{"raw":123}}}`
	if err := os.WriteFile(path, []byte(original), config.FilePerm); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path + ".unreadable")
	if err != nil || string(b) != original {
		t.Fatal(string(b), err)
	}
}
