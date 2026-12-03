package desk

import (
	"writer/modules"
	aimod "writer/modules/ai"
	"writer/modules/ai/backend"
	"writer/modules/backup"
	"writer/modules/extras"
	"writer/modules/story"
)

func backupOf(a *App) *backup.BackupView { return &backupModOf(a).Backup }

func enableBackupQuestion(a *App) {
	b := aiModOf(a).Backend()
	a.modules.Close()
	a.initModules([]modules.Module{
		story.New(),
		backup.New(true),
		extras.New(),
		aimod.New(aimod.Options{ConfigFile: a.configFile, Factory: func() backend.Backend { return b }}),
	})
}
