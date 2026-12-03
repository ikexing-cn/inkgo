package desk

import (
	"writer/modules/story/lore"
	"writer/workspace"
)

func (a *App) describeOp(op workspace.Op) string { return lorePanel(a).DescribeOp(op) }

func unusedLoreKeepImport(_ *lore.Panel) {}
