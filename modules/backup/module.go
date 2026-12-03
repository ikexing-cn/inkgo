// Package backup provides Inkgo's compiled-in backup module, combining
// chapter snapshots and automatic archive backups.
package backup

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules"
	"writer/modules/backup/archive"
	"writer/modules/backup/backuptext"
)

// Config persists backup sub-feature toggles and per-folder archive choices.
type Config struct {
	DisableSnaps  bool                        `json:"disable_snaps,omitempty"`
	DisableBackup bool                        `json:"disable_backup,omitempty"`
	Choices       map[string]archive.Settings `json:"choices,omitempty"`
}

// Module implements modules.Module and contributes chapter snapshots and auto-backup archives.
type Module struct {
	host    modules.Host
	session *modules.Session
	ask     bool
	cfg     Config
	Snaps   SnapsView
	Backup  BackupView
}

// New constructs a backup module. ask enables the first-open destination question.
func New(ask bool) *Module {
	return &Module{ask: ask}
}

func (m *Module) Meta() modules.Meta {
	return modules.Meta{
		ID:         "backup",
		Order:      30,
		BookSwitch: true,
		Name:       backuptext.ModBackup,
		Desc:       backuptext.ModBackupAbout,
		OffNote:    backuptext.ModBackupOff,
	}
}

func (m *Module) Init(h modules.Host) error {
	m.host = h
	m.Snaps.host = h
	m.Backup.host = h
	m.Backup.loadChoices = m.loadChoices
	m.Backup.saveChoices = m.saveChoices
	m.loadConfig()
	return nil
}

func (m *Module) Start(s *modules.Session) error {
	m.session = s
	m.loadConfig()
	m.Snaps.reset(m.host)
	m.Backup.reset(m.host, m.loadChoices, m.saveChoices)
	if m.ask && s.Book().Dir != "" && !m.cfg.DisableBackup {
		m.Backup.askBackup()
	}
	return nil
}

func (m *Module) Stop() {
	m.Backup.generation++
	if m.Backup.State.Running && m.Backup.State.Done != nil {
		<-m.Backup.State.Done
	}
	m.Backup.State = State{}
	m.Snaps.reset(m.host)
	m.session = nil
}

func (m *Module) SaveState() {}

func (m *Module) loadConfig() {
	m.cfg = Config{}
	if m.host == nil {
		return
	}
	if raw, ok := m.host.LoadSetting(false, "backup"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.cfg)
	}
}

func (m *Module) saveConfig() {
	if m.host == nil {
		return
	}
	if data, err := json.Marshal(m.cfg); err == nil {
		m.host.SaveSetting(false, "backup", data)
	}
}

func (m *Module) loadChoices() Choices {
	m.loadConfig()
	return Choices(m.cfg.Choices)
}

func (m *Module) saveChoices(c Choices) {
	m.cfg.Choices = map[string]archive.Settings(c)
	m.saveConfig()
}

// Commands exposes the chapter snapshots command when snapshots are enabled.
func (m *Module) Commands() []modules.Command {
	if m.cfg.DisableSnaps {
		return nil
	}
	return []modules.Command{{
		ID:   "snaps.open",
		Name: backuptext.CmdSnapshots,
		Can: func() bool {
			if m.host == nil {
				return false
			}
			_, ed, ok := m.host.Chapter()
			_, lost, _ := m.host.Selected()
			return ok && !ed.ReadOnly() && !lost && !m.host.ChapterExternal()
		},
		Run:  m.Snaps.OpenSnapshots,
		Menu: modules.MenuPosition{Menu: modules.MenuFile, After: "save", Order: 35},
	}}
}

// Overlays exposes snapshot and first-open backup destination dialogs.
func (m *Module) Overlays() []modules.Overlay {
	var out []modules.Overlay
	if !m.cfg.DisableSnaps {
		out = append(out, modules.Overlay{
			ID:   "snaps.dialog",
			Open: func() bool { return m.Snaps.SnapsOpen },
			Draw: func(c *ui.Context) {
				if m.Snaps.SnapsOpen {
					m.Snaps.snapshots(c)
				}
			},
		})
	}
	if !m.cfg.DisableBackup {
		out = append(out, modules.Overlay{
			ID:   "backup.question",
			Open: func() bool { return m.Backup.State.Ask && m.host != nil && m.host.Store() != nil },
			Draw: func(c *ui.Context) {
				if m.Backup.State.Ask && m.host != nil && m.host.Store() != nil {
					m.Backup.askView(c)
				}
			},
		})
	}
	return out
}

// SettingsPages registers the Backup settings tab.
func (m *Module) SettingsPages() []modules.SettingsPage {
	return []modules.SettingsPage{{
		ID:    "backup.settings",
		Title: backuptext.ModBackup,
		Label: "设置-备份",
		Order: 30,
	}}
}

// SettingsSections exposes sub-feature toggles and archive preferences.
func (m *Module) SettingsSections() []modules.SettingsSection {
	sections := []modules.SettingsSection{{
		ID:   "backup.toggles",
		Draw: m.drawToggles,
	}}
	if !m.cfg.DisableBackup {
		sections = append(sections, modules.SettingsSection{
			ID:      "backup.preferences",
			PageKey: "backup.settings",
			Work:    true,
			Draw:    m.Backup.backupSettingsView,
		})
	}
	return sections
}

// SettingsDetails returns nil.
func (m *Module) SettingsDetails() []modules.SettingsDetail { return nil }

func (m *Module) drawToggles(c *ui.Context) {
	pal := m.host.Colors()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		snapsOn := !m.cfg.DisableSnaps
		if ui.Checkbox(c, &snapsOn, backuptext.ModSnaps()).Label("backup-toggle-snaps").Changed() {
			m.cfg.DisableSnaps = !snapsOn
			m.saveConfig()
		}
		ui.Text(c, backuptext.ModSnapsAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)

		archiveOn := !m.cfg.DisableBackup
		if ui.Checkbox(c, &archiveOn, backuptext.ModArchive()).Label("backup-toggle-archive").Changed() {
			m.cfg.DisableBackup = !archiveOn
			m.saveConfig()
		}
		ui.Text(c, backuptext.ModArchiveAbout()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody).Margin(0, 0, 0, kit.TickIndent)
	})
}

// FooterItems exposes the backup status indicator in the footer.
func (m *Module) FooterItems() []modules.DrawItem {
	if m.cfg.DisableBackup {
		return nil
	}
	return []modules.DrawItem{{ID: "backup.status", Draw: m.Backup.backupLine}}
}

// TitleItems exposes the backup failure warning chip in the title bar.
func (m *Module) TitleItems() []modules.DrawItem {
	if m.cfg.DisableBackup {
		return nil
	}
	return []modules.DrawItem{{ID: "backup.warning", Draw: m.Backup.backupChip}}
}

// WordSuffix returns nil.
func (m *Module) WordSuffix() *modules.CountSuffix { return nil }

// WordPopover is a no-op.
func (m *Module) WordPopover(*ui.Context, ui.Element, bool) {}

// PendingKey invalidates the pending popover when backup failure state changes.
func (m *Module) PendingKey() string {
	if m.cfg.DisableBackup {
		return ""
	}
	s, ok := m.Backup.Settings()
	short := ""
	minute := int64(0)
	if m.Backup.State.Policy.Failed() {
		short, _, _ = TroubleText(m.Backup.State.Policy.Trouble(s.Dir))
		minute = time.Now().Unix() / 60
	}
	return fmt.Sprint(ok, s, m.Backup.State.Policy.Failed(), short, minute)
}

// PendingGroups surfaces failed backup notices in the pending popover.
func (m *Module) PendingGroups() []modules.PendingGroup {
	if m.cfg.DisableBackup {
		return nil
	}
	g, ok := m.Backup.backupPending()
	if !ok {
		return nil
	}
	return []modules.PendingGroup{g}
}

// FrameTick triggers scheduled daily/hourly backups when due.
func (m *Module) FrameTick(c *ui.Context) {
	if !m.cfg.DisableBackup {
		m.Backup.backupDue(c)
	}
}

// BeforeLeave runs an on-close backup when leaving a work.
func (m *Module) BeforeLeave() {
	if !m.cfg.DisableBackup {
		m.Backup.backupNow()
	}
}

func (m *Module) WindowActivity(bool, bool)      {}
func (m *Module) ChapterOpened(string)           {}
func (m *Module) BeforeChapterChange()           {}
func (m *Module) ChapterDirty(string) bool       { return false }
func (m *Module) DiscardChapter(string)          {}
func (m *Module) SaveEdits() error               { return nil }
func (m *Module) LeaveQuestion(func()) bool      { return false }
func (m *Module) RefreshViewState() error        { return nil }
func (m *Module) PaneChanged(string)             {}
func (m *Module) Activities() []modules.Activity { return nil }
