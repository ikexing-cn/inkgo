package backup

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"writer/modules"
)

func TestBackupSubTogglesHideSnapsAndArchive(t *testing.T) {
	h, mod, _, _ := snapFixture(t, "正文。")
	if len(mod.Commands()) != 1 || len(mod.Overlays()) != 2 || len(mod.FooterItems()) != 1 || len(mod.TitleItems()) != 1 || len(mod.SettingsSections()) != 2 {
		t.Fatalf("unexpected default backup contributions")
	}

	var toggleSec modules.SettingsSection
	for _, s := range mod.SettingsSections() {
		if s.ID == "backup.toggles" {
			toggleSec = s
		}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(h.pal.Theme)
		toggleSec.Draw(c)
	}, 480, 240)
	tt.Frame()

	if err := tt.Click("backup-toggle-snaps"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(mod.Commands()) != 0 || len(mod.Overlays()) != 1 || len(mod.FooterItems()) != 1 {
		t.Fatal("disabling snaps should keep auto-backup active")
	}

	if err := tt.Click("backup-toggle-archive"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(mod.Overlays()) != 0 || len(mod.FooterItems()) != 0 || len(mod.TitleItems()) != 0 || len(mod.SettingsSections()) != 1 {
		t.Fatal("disabling archive should hide archive overlays, footer, title chip, and prefs")
	}
}
