package desk

import (
	"writer/workspace"
)

func (a *App) modelLabel(r workspace.AIRecord) string {
	if ai := a.modules.AI(); ai != nil {
		return ai.ModelLabel(r)
	}
	return r.Model
}

func (a *App) serviceModel(name string) string {
	if ai := a.modules.AI(); ai != nil {
		return ai.ServiceModelLabel(name)
	}
	return name
}
