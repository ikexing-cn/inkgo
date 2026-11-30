package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"writer/internal/strictjson"
)

func TestConstantsAndPaths(t *testing.T) {
	if DirName != "inkgo" {
		t.Fatalf("DirName = %q, want inkgo", DirName)
	}
	if BookDirName != ".inkgo" {
		t.Fatalf("BookDirName = %q, want .inkgo", BookDirName)
	}
	if BookFile != "book.yaml" {
		t.Fatalf("BookFile = %q, want book.yaml", BookFile)
	}
	if KeyringService != "inkgo" {
		t.Fatalf("KeyringService = %q, want inkgo", KeyringService)
	}

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error: %v", err)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() error: %v", err)
	}
	if want := filepath.Join(base, "inkgo"); dir != want {
		t.Fatalf("Dir() = %q, want %q", dir, want)
	}

	cfgDir := filepath.Join("root", "inkgo")
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"SettingsPath", SettingsPath(cfgDir), filepath.Join(cfgDir, "settings.json")},
		{"ShelfPath", ShelfPath(cfgDir), filepath.Join(cfgDir, "shelf.json")},
		{"AIPath", AIPath(cfgDir), filepath.Join(cfgDir, "ai.json")},
		{"ModelsCachePath", ModelsCachePath(cfgDir), filepath.Join(cfgDir, "models.json")},
		{"ModelsMetaPath", ModelsMetaPath(cfgDir), filepath.Join(cfgDir, "models-meta.json")},
		{"BookStatePath", BookStatePath(filepath.Join("books", "novel")), filepath.Join("books", "novel", ".inkgo", "state.json")},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestWriteAndLoadJSON(t *testing.T) {
	type sample struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	dir := filepath.Join(t.TempDir(), "nested", "inkgo")
	path := SettingsPath(dir)

	var missingDst sample
	missing, err := LoadJSON(path, &missingDst)
	if !missing || err != nil {
		t.Fatalf("LoadJSON missing = (%v, %v), want (true, nil)", missing, err)
	}

	in := sample{Name: "inkgo", Count: 42}
	if err := WriteJSON(path, in); err != nil {
		t.Fatalf("WriteJSON error: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	wantRaw := "{\n  \"name\": \"inkgo\",\n  \"count\": 42\n}\n"
	if string(raw) != wantRaw {
		t.Fatalf("written JSON = %q, want %q", string(raw), wantRaw)
	}

	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("Stat dir error: %v", err)
		}
		if perm := dirInfo.Mode().Perm(); perm != DirPerm {
			t.Fatalf("dir perm = %04o, want %04o", perm, DirPerm)
		}
		fileInfo, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat file error: %v", err)
		}
		if perm := fileInfo.Mode().Perm(); perm != FilePerm {
			t.Fatalf("file perm = %04o, want %04o", perm, FilePerm)
		}
	}

	var out sample
	missing, err = LoadJSON(path, &out)
	if missing || err != nil {
		t.Fatalf("LoadJSON existing = (%v, %v), want (false, nil)", missing, err)
	}
	if out != in {
		t.Fatalf("LoadJSON decoded = %+v, want %+v", out, in)
	}

	t.Run("strict rejection", func(t *testing.T) {
		badCases := []struct {
			name string
			data string
			is   error
		}{
			{"unknown field", `{"name":"inkgo","extra":true}`, nil},
			{"trailing object", `{"name":"inkgo"}{"name":"other"}`, strictjson.ErrTrailing},
			{"malformed", `{`, nil},
			{"empty", ``, nil},
		}
		for _, tc := range badCases {
			p := filepath.Join(t.TempDir(), tc.name+".json")
			if err := os.WriteFile(p, []byte(tc.data), FilePerm); err != nil {
				t.Fatal(err)
			}
			var dst sample
			m, err := LoadJSON(p, &dst)
			if m || err == nil {
				t.Fatalf("%s: LoadJSON = (%v, %v), want (false, non-nil)", tc.name, m, err)
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Fatalf("%s: errors.Is(%v, %v) = false", tc.name, err, tc.is)
			}
		}
	})
}

func TestPreserveUnreadableAndRecovery(t *testing.T) {
	t.Run("preserves corrupt file once", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		original := []byte("{ corrupt\n")
		if err := os.WriteFile(path, original, FilePerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".unreadable", []byte("stale"), FilePerm); err != nil {
			t.Fatal(err)
		}

		r := NewRecovery(path)
		if err := r.Preserve(); err != nil {
			t.Fatalf("first Preserve() error: %v", err)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("original path still exists after Preserve(): %v", err)
		}

		// Write a new valid file and call Preserve() again; .unreadable must remain original.
		if err := os.WriteFile(path, []byte(`{"schema":1}`), FilePerm); err != nil {
			t.Fatal(err)
		}
		if err := r.Preserve(); err != nil {
			t.Fatalf("second Preserve() error: %v", err)
		}
		gotBackup, err := os.ReadFile(path + ".unreadable")
		if err != nil || string(gotBackup) != string(original) {
			t.Fatalf(".unreadable = (%q, %v), want %q", gotBackup, err, original)
		}
		gotCurrent, err := os.ReadFile(path)
		if err != nil || string(gotCurrent) != `{"schema":1}` {
			t.Fatalf("current file = (%q, %v)", gotCurrent, err)
		}
	})

	t.Run("nil recovery is no-op", func(t *testing.T) {
		var r *Recovery
		if err := r.Preserve(); err != nil {
			t.Fatalf("nil Preserve() error: %v", err)
		}
	})

	t.Run("missing file is no-op", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")
		if err := PreserveUnreadable(path); err != nil {
			t.Fatalf("PreserveUnreadable(missing) = %v, want nil", err)
		}
	})

	t.Run("fails on non-regular directory", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.Mkdir(path, DirPerm); err != nil {
			t.Fatal(err)
		}
		r := NewRecovery(path)
		if err := r.Preserve(); err == nil {
			t.Fatal("Preserve() on directory succeeded, want error")
		}
		// After removing the directory and creating a regular file, recovery is not marked done yet.
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		recovered := []byte("corrupt-after-dir")
		if err := os.WriteFile(path, recovered, FilePerm); err != nil {
			t.Fatal(err)
		}
		if err := r.Preserve(); err != nil {
			t.Fatalf("Preserve() after directory removed: %v", err)
		}
		got, err := os.ReadFile(path + ".unreadable")
		if err != nil || string(got) != string(recovered) {
			t.Fatalf(".unreadable = (%q, %v), want %q", got, err, recovered)
		}
	})

	t.Run("fails on symlink if supported", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target.json")
		if err := os.WriteFile(target, []byte("secret"), FilePerm); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "settings.json")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlink unsupported in test environment: %v", err)
		}
		if err := PreserveUnreadable(link); err == nil {
			t.Fatal("PreserveUnreadable on symlink succeeded, want error")
		}
	})

	t.Run("fails when rename target blocks rename", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		original := []byte("{ broken }")
		if err := os.WriteFile(path, original, FilePerm); err != nil {
			t.Fatal(err)
		}
		blocker := filepath.Join(path+".unreadable", "keep")
		if err := os.MkdirAll(blocker, DirPerm); err != nil {
			t.Fatal(err)
		}
		r := NewRecovery(path)
		if err := r.Preserve(); err == nil {
			t.Fatal("Preserve() succeeded despite non-empty directory at .unreadable")
		}
		// Original file must remain intact and Recovery must remain active.
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(original) {
			t.Fatalf("original altered: (%q, %v)", got, err)
		}
		if err := os.RemoveAll(path + ".unreadable"); err != nil {
			t.Fatal(err)
		}
		if err := r.Preserve(); err != nil {
			t.Fatalf("Preserve() retry after unblocking failed: %v", err)
		}
	})
}

func TestSettingsRoundTripAndValidation(t *testing.T) {
	path := SettingsPath(filepath.Join(t.TempDir(), "inkgo"))

	s, fresh, rec, err := LoadSettings(path)
	if !fresh || rec != nil || err != nil || s.Schema != Schema {
		t.Fatalf("LoadSettings(missing) = (%+v, %v, %v, %v)", s, fresh, rec, err)
	}

	want := Settings{
		Schema: Schema,
		Theme:  "dark",
		Locale: "zh-Hans",
		Zoom:   1.25,
		NoGPU:  true,
		Off:    []string{"extras"},
		Injections: map[string]json.RawMessage{
			"sidebar": json.RawMessage(`{"order":["story","ai"]}`),
		},
		ModuleSettings: map[string]json.RawMessage{
			"names": json.RawMessage(`{"highlights":true}`),
		},
	}
	if err := want.Save(path, nil); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	got, fresh, rec, err := LoadSettings(path)
	if fresh || rec != nil || err != nil {
		t.Fatalf("LoadSettings(saved) = (fresh=%v, rec=%v, err=%v)", fresh, rec, err)
	}
	if got.Schema != want.Schema || got.Theme != want.Theme || got.Locale != want.Locale ||
		got.Zoom != want.Zoom || got.NoGPU != want.NoGPU || !reflect.DeepEqual(got.Off, want.Off) {
		t.Fatalf("round-trip scalar/off mismatch:\ngot  %+v\nwant %+v", got, want)
	}
	assertRawMapEqual(t, "Injections", got.Injections, want.Injections)
	assertRawMapEqual(t, "ModuleSettings", got.ModuleSettings, want.ModuleSettings)

	// Zero Schema defaults to Schema on Save.
	zeroSchemaPath := SettingsPath(filepath.Join(t.TempDir(), "inkgo"))
	if err := (Settings{Theme: "light"}).Save(zeroSchemaPath, nil); err != nil {
		t.Fatalf("Save with zero Schema failed: %v", err)
	}
	gotLight, fresh, rec, err := LoadSettings(zeroSchemaPath)
	if fresh || rec != nil || err != nil || gotLight.Schema != Schema || gotLight.Theme != "light" {
		t.Fatalf("LoadSettings(light) = (%+v, %v, %v, %v)", gotLight, fresh, rec, err)
	}
}

func assertRawMapEqual(t *testing.T, name string, got, want map[string]json.RawMessage) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s len = %d, want %d", name, len(got), len(want))
	}
	for k, w := range want {
		g, ok := got[k]
		if !ok {
			t.Fatalf("%s missing key %q", name, k)
		}
		var gb, wb bytes.Buffer
		if err := json.Compact(&gb, g); err != nil {
			t.Fatalf("%s[%q] compact got: %v", name, k, err)
		}
		if err := json.Compact(&wb, w); err != nil {
			t.Fatalf("%s[%q] compact want: %v", name, k, err)
		}
		if gb.String() != wb.String() {
			t.Fatalf("%s[%q] = %s, want %s", name, k, gb.String(), wb.String())
		}
	}
}

func TestSettingsValidationErrorsAndRecovery(t *testing.T) {
	t.Run("Save rejects invalid schema and theme", func(t *testing.T) {
		path := SettingsPath(t.TempDir())
		if err := (Settings{Schema: 2}).Save(path, nil); err == nil {
			t.Fatal("Save accepted unsupported schema 2")
		}
		if err := (Settings{Schema: Schema, Theme: "sepia"}).Save(path, nil); err == nil {
			t.Fatal("Save accepted unknown theme")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid Save wrote file: %v", err)
		}
	})

	t.Run("LoadSettings rejects bad inputs and preserves corrupt file on Save", func(t *testing.T) {
		badInputs := []struct {
			name string
			raw  string
		}{
			{"missing schema", `{"theme":"dark"}`},
			{"unsupported schema", `{"schema":99}`},
			{"unknown theme", `{"schema":1,"theme":"sepia"}`},
			{"unknown field", `{"schema":1,"unknown":1}`},
			{"malformed json", `{bad`},
		}
		for _, tc := range badInputs {
			t.Run(tc.name, func(t *testing.T) {
				path := SettingsPath(t.TempDir())
				if err := os.WriteFile(path, []byte(tc.raw), FilePerm); err != nil {
					t.Fatal(err)
				}
				s, fresh, rec, err := LoadSettings(path)
				if fresh || rec == nil || err == nil || s.Schema != Schema {
					t.Fatalf("LoadSettings(%s) = (%+v, fresh=%v, rec=%v, err=%v)", tc.name, s, fresh, rec, err)
				}
				s.Theme = "light"
				if err := s.Save(path, rec); err != nil {
					t.Fatalf("Save with recovery failed: %v", err)
				}
				// Second save must not clobber .unreadable.
				s.Theme = "dark"
				if err := s.Save(path, rec); err != nil {
					t.Fatalf("second Save failed: %v", err)
				}
				backup, err := os.ReadFile(path + ".unreadable")
				if err != nil || string(backup) != tc.raw {
					t.Fatalf(".unreadable = (%q, %v), want %q", backup, err, tc.raw)
				}
			})
		}
	})

	t.Run("Save aborts when Preserve fails", func(t *testing.T) {
		path := SettingsPath(t.TempDir())
		original := `{"schema":99}`
		if err := os.WriteFile(path, []byte(original), FilePerm); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(path+".unreadable", "nested"), DirPerm); err != nil {
			t.Fatal(err)
		}
		s, _, rec, err := LoadSettings(path)
		if err == nil || rec == nil {
			t.Fatalf("expected load error and recovery, got rec=%v err=%v", rec, err)
		}
		if err := s.Save(path, rec); err == nil {
			t.Fatal("Save succeeded even though Preserve failed")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != original {
			t.Fatalf("corrupt original overwritten: (%q, %v)", got, err)
		}
	})
}

func TestSettingsZoomSnapping(t *testing.T) {
	if NearestZoom(0) != 1 {
		t.Fatalf("NearestZoom(0) = %v, want 1", NearestZoom(0))
	}
	steps := ZoomSteps()
	if len(steps) == 0 || steps[0] != 0.5 || steps[len(steps)-1] != 2 {
		t.Fatalf("unexpected ZoomSteps: %v", steps)
	}

	for _, tc := range []struct {
		jsonTail string
		want     float32
	}{
		{"", 0},
		{`,"zoom":0`, 0},
		{`,"zoom":1.25`, 1.25},
		{`,"zoom":0.66`, 0.67},
		{`,"zoom":1.38`, 1.5},
		{`,"zoom":0.01`, 0.5},
		{`,"zoom":-1`, 0.5},
		{`,"zoom":4`, 2},
	} {
		path := SettingsPath(t.TempDir())
		raw := `{"schema":1` + tc.jsonTail + `}`
		if err := os.WriteFile(path, []byte(raw), FilePerm); err != nil {
			t.Fatal(err)
		}
		s, fresh, rec, err := LoadSettings(path)
		if fresh || rec != nil || err != nil || s.Zoom != tc.want {
			t.Fatalf("raw=%s -> (%+v, fresh=%v, rec=%v, err=%v), want Zoom=%v", raw, s, fresh, rec, err, tc.want)
		}
		if err := s.Save(path, nil); err != nil {
			t.Fatal(err)
		}
		if tc.want == 0 {
			b, err := os.ReadFile(path)
			if err != nil || strings.Contains(string(b), `"zoom"`) {
				t.Fatalf("zero zoom was not omitted: %s, %v", b, err)
			}
		}
	}
}
