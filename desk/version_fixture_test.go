package desk

import (
	"writer/modules/backup"
)

func snapsOf(a *App) *backup.SnapsView { return &backupModOf(a).Snaps }
func trashOf(a *App) *trashView        { return &a.trash }
func findOf(a *App) *findView          { return &a.find }

func (a *App) openSnapshots() {
	for _, r := range a.moduleCommands() {
		if r.id == "snaps.open" {
			r.cmd.run(a)
		}
	}
}
