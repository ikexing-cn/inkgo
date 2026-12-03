package talk

import (
	"writer/modules"
	"writer/modules/ai/draft"
	"writer/workspace"
)

// DraftContext builds the fixed context summary for the chapter drafting dialog.
func (a *Panel) DraftContext() (draft.ContextInfo, error) {
	var tools []modules.AITool
	if a.Tools != nil {
		for _, tl := range a.Tools() {
			if tl.Name == workspace.ProposeTool {
				tools = append(tools, tl)
			}
		}
	}
	p, err := Preloaded(a.Store, a.material(), workspace.AIDraft, a.selected(), tools...)
	return draft.ContextInfo{
		Tokens:         p.Tokens,
		Cards:          p.Cards,
		Previous:       p.Previous,
		VolumeChapters: p.Outlines == VolumeChapters,
	}, err
}
