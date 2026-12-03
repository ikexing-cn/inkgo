package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"writer/modules"
	"writer/modules/ai/backend"
	"writer/prefs"
)

func TestRecoverableExtensionStateBelongsToBook(t *testing.T) {
	for _, off := range []bool{false, true} {
		t.Run(map[bool]string{false: "active", true: "disabled"}[off], func(t *testing.T) {
			a, _, _ := writingFixture(t, "原文。")
			talkOf(a).Attach = false
			talkOf(a).Shelved[talkOf(a).Session] = true
			if off {
				a.setExtension("ai", false, false)
				a.setExtension("ai", true, false)
				if talkOf(a).Attach || !talkOf(a).Shelved[talkOf(a).Session] {
					t.Fatal("same-book state lost", talkOf(a).Attach, talkOf(a).Shelved)
				}
				a.setExtension("ai", false, false)
			} else {
				requireExtension(t, a.savePrefs())
			}
			if err := a.Open(extensionBook(t)); err != nil {
				t.Fatal(err)
			}
			a.setExtension("ai", true, false)
			if !talkOf(a).Attach || len(talkOf(a).Shelved) != 0 {
				t.Fatal("book A state survived", talkOf(a).Attach, talkOf(a).Shelved)
			}
		})
	}
}

func TestOpaquePreferencesSurviveInactiveSaveAndReopen(t *testing.T) {
	var value string
	var host modules.Host
	mod := &testModule{
		meta:   modules.Meta{ID: "opaque"},
		initFn: func(h modules.Host) error { host = h; return nil },
		startFn: func(*modules.Session) error {
			m := host.LoadBookState("opaque")
			value = ""
			_ = json.Unmarshal(m["unknown-key"], &value)
			return nil
		},
		saveFn: func() {
			b, _ := json.Marshal(value)
			host.SaveBookState("opaque", map[string]json.RawMessage{"unknown-key": b})
		},
	}
	a := newTestApp(backend.New(""), mod)
	defer a.Close()
	root := extensionBook(t)
	requireExtension(t, a.Open(root))
	value = "kept"
	requireExtension(t, a.savePrefs())
	requireExtension(t, a.modules.Set("opaque", false))
	requireExtension(t, a.savePrefs())
	requireExtension(t, a.Open(root))
	requireExtension(t, a.savePrefs())
	value = ""
	requireExtension(t, a.modules.Set("opaque", true))
	if value != "kept" {
		t.Fatal(value)
	}
}

func TestCheckTimingPersistsAcrossActivationAndReopen(t *testing.T) {
	a, _, _ := writingFixture(t, "正文。")
	checkOf(a).State.When = "always"
	requireExtension(t, a.savePrefs())
	root := a.Store.Root()
	a.setExtension("ai", false, false)
	requireExtension(t, a.Open(root))
	a.setExtension("ai", true, false)
	if checkOf(a).State.When != "always" {
		t.Fatal(checkOf(a).State.When)
	}
}

func TestUnreadablePreferencesUseDefaultsAndCanSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	requireExtension(t, os.WriteFile(path, []byte("{"), 0600))
	p := prefs.Load(path)
	if !p.Unreadable() || !p.Writing {
		t.Fatal("expected defaults and notice")
	}
	requireExtension(t, p.Save(path))
	if prefs.Load(path).Unreadable() {
		t.Fatal("next save did not repair preferences")
	}
}

func TestDeskSavesPreserveUnreadablePreferences(t *testing.T) {
	for _, module := range []bool{false, true} {
		t.Run(map[bool]string{false: "desk", true: "module"}[module], func(t *testing.T) {
			a, _, _ := writingFixture(t, "正文。")
			path := a.Store.StatePath()
			original := []byte("{ corrupt\n")
			requireExtension(t, os.WriteFile(path, original, 0600))
			a.loadPrefs()
			if module {
				a.modStore.SaveBookState("test", map[string]json.RawMessage{"value": json.RawMessage(`true`)})
			} else {
				requireExtension(t, a.savePrefs())
			}
			b, err := os.ReadFile(path + ".unreadable")
			if err != nil || string(b) != string(original) {
				t.Fatal(string(b), err)
			}
			b, err = os.ReadFile(path)
			if err != nil || !json.Valid(b) {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDeskRetainsTransientPreferencesReadFailureUntilSave(t *testing.T) {
	a, _, _ := writingFixture(t, "正文。")
	path := a.Store.StatePath()
	requireExtension(t, os.Remove(path))
	requireExtension(t, os.Mkdir(path, 0700))
	a.loadPrefs()
	requireExtension(t, os.Remove(path))
	original := []byte(`{"extensions":{"inactive":{"raw":123}}}`)
	requireExtension(t, os.WriteFile(path, original, 0600))
	requireExtension(t, a.savePrefs())
	b, err := os.ReadFile(path + ".unreadable")
	if err != nil || string(b) != string(original) {
		t.Fatal(string(b), err)
	}
	var inactive any
	if err := json.Unmarshal(prefs.Load(path).Extensions["inactive"], &inactive); err != nil {
		t.Fatal("inactive namespace lost:", err)
	}
	if b, _ := json.Marshal(inactive); string(b) != `{"raw":123}` {
		t.Fatalf("inactive namespace = %s, want {\"raw\":123}", b)
	}
}
