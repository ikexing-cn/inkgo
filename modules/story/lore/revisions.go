package lore

import "writer/workspace"

// Revise records a setting revision on the frame thread.
func (p *Panel) Revise(r workspace.Revision) (workspace.Revision, error) {
	return p.host.Content().Revise(r)
}

// Refresh refreshes all setting consumers on the frame thread.
func (p *Panel) Refresh() error { return p.host.Refresh() }

// FlashNew highlights newly added AI setting entries in the lore list.
func (p *Panel) FlashNew() error {
	if p.host == nil || p.host.Content() == nil {
		return nil
	}
	setting := p.host.Content().Setting()
	for _, e := range setting.Entries {
		if e.Rev > p.seen && e.Rev <= len(setting.Revisions) && setting.Revisions[e.Rev-1].By == workspace.ByTalk {
			p.host.Flash(e.ID)
		}
	}
	p.seen = len(setting.Revisions)
	return nil
}
