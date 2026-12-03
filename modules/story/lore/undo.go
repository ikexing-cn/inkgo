package lore

import (
	"errors"
	"slices"

	"writer/locales"
	"writer/workspace"
)

type checkEdit struct {
	node          string
	before, after workspace.Check
}

// UndoRevision applies a setting decision with reversible check updates.
func (a *Panel) UndoRevision(what string, ops ...workspace.Op) {
	st := a.host.Store()
	var check *checkEdit
	for _, op := range ops {
		if op.Op != workspace.OpEditChange || op.Place != workspace.PlaceBody {
			continue
		}
		e, _ := a.host.Content().Setting().Entry(op.Entry)
		for _, g := range e.Changes {
			if g.ID != op.Change {
				continue
			}
			before := a.host.Content().Checks()[g.From]
			after := before
			after.Findings = slices.DeleteFunc(slices.Clone(before.Findings), func(f workspace.Finding) bool {
				return f.Kind == workspace.FindConflict && f.Entry == op.Entry
			})
			if len(before.Findings) != len(after.Findings) {
				check = &checkEdit{g.From, before, after}
			}
		}
	}
	rev, err := a.host.Content().Revise(workspace.Revision{By: workspace.ByAuthor, Ops: ops})
	if err != nil {
		a.host.Notices().Warn(err)
		return
	}
	if check != nil {
		if err := a.host.Content().SaveCheckOver(check.node, check.after, check.before); err != nil {
			a.host.Notices().Warn(errors.Join(err, a.host.Content().Unrevise(rev.ID)))
			a.host.Notices().Warn(a.host.Refresh())
			return
		}
	}
	a.host.Notices().Warn(a.host.Refresh())
	a.host.Notices().Did(what, func() error {
		if a.host.Store() != st {
			return errors.New(locales.StatusWorkSwitchedUndo())
		}
		if check != nil {
			if err := a.host.Content().CheckUnchanged(check.node, check.after); err != nil {
				return err
			}
		}
		if err := a.host.Content().Unrevise(rev.ID); err != nil {
			return err
		}
		if check != nil {
			if err := a.host.Content().SaveCheckOver(check.node, check.before, check.after); err != nil {
				_, again := a.host.Content().Revise(rev)
				return errors.Join(err, again)
			}
		}
		return a.host.Refresh()
	})
}
