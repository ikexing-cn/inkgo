package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/backup"
	"writer/modules/extras"
	"writer/modules/story"
	"writer/workspace"
)

func TestApplicationBackupAssemblyAsksButTestAssemblyDoesNot(t *testing.T) {
	prod := []modules.Module{story.New(), backup.New(true), extras.New()}
	for _, tc := range []struct {
		name string
		mods []modules.Module
		ask  bool
	}{{"production", prod, true}, {"tests", testModules(), false}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "work")
			st, err := workspace.Create(dir, "测试作品", "网文", "zh-Hans")
			if err != nil {
				t.Fatal(err)
			}
			st.Close()
			a := newModuleApp(filepath.Join(root, "ai.json"), tc.mods...)
			defer a.Close()
			if err := a.Open(dir); err != nil {
				t.Fatal(err)
			}
			tt := ui.NewTester(a.View, 1266, 780)
			tt.Frame()
			if tt.HasText("作品目前仅保存在本机") != tc.ask {
				t.Fatal("incorrect first-open question", tt.Texts())
			}
			found := false
			for _, m := range tc.mods {
				if m.Meta().ID == "backup" {
					found = true
				}
			}
			if !found {
				t.Fatal("backup missing")
			}
		})
	}
}
