package extras

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/modules"
	"writer/workspace"
)

func TestExtrasSubTogglesHidePhoneAndGoal(t *testing.T) {
	store, err := workspace.Create(t.TempDir(), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := &testHost{
		store:       store,
		content:     book.Open(store),
		rawSettings: map[string][]byte{},
		light:       kit.LightPalette(),
		dark:        kit.DarkPalette(),
	}
	mod := New()
	reg, err := modules.NewRegistry(modules.RegistryOptions{}, h, mod)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.Open(store.Root()); err != nil {
		t.Fatal(err)
	}
	if len(mod.Commands()) != 1 || len(mod.PaneTabs()) != 1 || mod.WordSuffix() == nil {
		t.Fatalf("expected both phone and goal enabled by default: cmds=%d tabs=%d suffix=%v", len(mod.Commands()), len(mod.PaneTabs()), mod.WordSuffix() != nil)
	}

	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(h.light.Theme)
		mod.SettingsSections()[0].Draw(c)
	}, 480, 240)
	tt.Frame()
	if err := tt.Click("extras-toggle-phone"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(mod.Commands()) != 0 || len(mod.PaneTabs()) != 0 || mod.WordSuffix() == nil {
		t.Fatal("disabling phone should leave goal active")
	}
	if err := tt.Click("extras-toggle-goal"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if mod.WordSuffix() != nil {
		t.Fatal("disabling goal should hide WordSuffix")
	}
}
