package main

import (
	"writer/modules"
	aimod "writer/modules/ai"
	"writer/modules/backup"
	"writer/modules/extras"
	"writer/modules/story"
)

// assembledModules explicitly wires the four compiled-in coarse modules.
func assembledModules(configFile, trace string) []modules.Module {
	return []modules.Module{
		story.New(),
		backup.New(true),
		extras.New(),
		aimod.New(aimod.Options{ConfigFile: configFile, Trace: trace}),
	}
}
