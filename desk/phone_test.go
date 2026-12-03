package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"writer/modules/extras"
	"writer/workspace"
)

const phoneLongText = "雨水顺着屋檐往下淌，巷子尽头那盏灯晃了两下，终于灭了。她数着自己的脚步，一步，两步，三步，数到第十七步的时候，听见身后有人喊她的名字，声音很轻，像是怕惊动了什么。她没有回头，只是把手电攥得更紧，指节都发了白。"

func TestPhonePreviewOpensAndKeepsItsTabs(t *testing.T) {
	a, tt, _ := writingFixture(t, "整条街的灯是同时灭的。")
	a.doc.hidden = true
	tt.Frame()
	if err := clickMenu(tt, "视图", "菜单-手机预览"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	if a.doc.hidden || shownTab(a) != paneTab("phone.preview") || !tt.HasText("第 1 屏，共 1 屏") {
		t.Fatal("preview did not open", tt.Texts())
	}
	a.turnAI(!(true))
	tt.Frame()
	if _, ok := tt.Find("右栏-预览"); !ok {
		t.Fatal("AI off hid preview")
	}
	if _, ok := tt.Find("右栏-讨论"); ok {
		t.Fatal("AI off retained talk tab")
	}
	click(t, tt, "右栏-设定")
	if shownTab(a) != paneSetting || !tt.HasText("主角怕黑") {
		t.Fatal("cannot leave preview")
	}
	click(t, tt, "右栏-预览")
}

func TestPhonePreferencesAreLocal(t *testing.T) {
	a, tt, _ := writingFixture(t, "灯灭了。")
	if _, ok := a.modStore.LoadSetting(false, "extras"); ok {
		t.Fatal("untouched phone preferences should be absent")
	}
	(deskHost{a}).ShowPane("phone.preview")
	tt.Frame()
	click(t, tt, "滚动")
	click(t, tt, "Aa")
	for _, label := range []string{"宽屏", "A+", "宽松", "护眼", "显示手机外框", "标出超过 5 行的段落"} {
		click(t, tt, label)
	}
	want := savedTypesetting(t, a)
	if want.Mode != "scroll" || want.Screen != "wide" || want.Size != 21 || want.Spacing != "loose" || want.Theme != "eye" || !want.NoFrame || !want.NoLong {
		t.Fatal(want)
	}
	configPath := a.configFile
	data, err := os.ReadFile(filepath.Join(filepath.Dir(configPath), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		ModuleSettings map[string]json.RawMessage `json:"module_settings"`
	}
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	var value extras.Config
	if err = json.Unmarshal(saved.ModuleSettings["extras"], &value); err != nil || value.Typesetting != want {
		t.Fatalf("settings.json typesetting: %s %v", data, err)
	}
	for _, dir := range []string{filepath.Dir(configPath), filepath.Join(a.Store.Root(), ".inkgo")} {
		if _, err = os.Stat(filepath.Join(dir, "phone.json")); !os.IsNotExist(err) {
			t.Fatal("separate phone.json", dir, err)
		}
	}
	b := newApp(configPath)
	defer b.Close()
	if savedTypesetting(t, b) != want {
		t.Fatalf("reopened %+v want %+v", savedTypesetting(t, b), want)
	}
	root := filepath.Join(t.TempDir(), "other")
	store, err := workspace.Create(root, "另一本", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if err = b.Open(root); err != nil {
		t.Fatal(err)
	}
	if savedTypesetting(t, b) != want {
		t.Fatal("work changed phone preferences")
	}
	if _, err = os.Stat(filepath.Join(root, ".inkgo", "phone.json")); !os.IsNotExist(err) {
		t.Fatal("phone preferences were written in work")
	}
}

func TestPhonePreferencesReadUnknownChoices(t *testing.T) {
	a, _, _ := writingFixture(t, "灯灭了。")
	config := a.configFile
	for _, tc := range []struct {
		name  string
		phone *extras.Typesetting
	}{
		{"untouched", nil},
		{"missing choices", &extras.Typesetting{}},
		{"unknown choices", &extras.Typesetting{Mode: "future", Screen: "future", Size: 25, Spacing: "future", Theme: "future"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.phone != nil {
				data, _ := json.Marshal(extras.Config{Typesetting: *tc.phone})
				a.modStore.SaveSetting(false, "extras", data)
			}
			b := newApp(config)
			defer b.Close()
			if b.errorText() != "" {
				t.Fatalf("read defaults: %+v, error %q", savedTypesetting(t, b), b.errorText())
			}
			if tc.phone == nil && hasTypesetting(b) {
				t.Fatal("reading untouched preferences materialized defaults")
			}
		})
	}
}

func hasTypesetting(a *App) bool {
	_, ok := a.modStore.LoadSetting(false, "extras")
	return ok
}
func savedTypesetting(t *testing.T, a *App) extras.Typesetting {
	t.Helper()
	var cfg extras.Config
	data, ok := a.modStore.LoadSetting(false, "extras")
	if !ok {
		return cfg.Typesetting
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.Typesetting
}
