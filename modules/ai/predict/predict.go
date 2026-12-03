// Package predict owns ghost-text continuation and the writing model selection.
package predict

import (
	"context"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/workspace"
)

// ModelChoices holds the editable writing model selection.
type ModelChoices struct{ PenProvider, PenModel, PenEffort string }

type penKey struct {
	writing, discussion workspace.Selection
	providers           int
	material            backend.Material
}

type pen struct {
	Writer  *atomic.Pointer[backend.Pen]
	chapter string
}

func (p pen) Suggest(ctx context.Context, before string) (string, error) {
	if w := p.Writer.Load(); w != nil {
		return (*w).Predict(ctx, backend.Scene{Chapter: p.chapter, Before: before})
	}
	return "", nil
}

// View owns ghost-text continuation and the writing model selection on the frame thread.
type View struct {
	host    modules.Host
	backend backend.Backend
	auto    func() bool
	setAuto func(bool)
	Writer  atomic.Pointer[backend.Pen]
	key     penKey
	Valid   bool
	Err     error
	choices ModelChoices
}

// Init wires host, backend, and the book-scoped automatic-continuation callbacks.
func (v *View) Init(host modules.Host, b backend.Backend, auto func() bool, setAuto func(bool)) {
	v.host, v.backend, v.auto, v.setAuto = host, b, auto, setAuto
}

// Start resets pen state and loads the book's writing model selections.
func (v *View) Start() {
	v.Valid = false
	v.Err = nil
	v.Writer.Store(nil)
	if v.host != nil && v.host.Store() != nil {
		_, w := v.host.ModelSelections()
		v.choices = ModelChoices{w.Provider, w.Model, w.Effort}
	}
}

// Stop clears the active pen so no further continuation requests run.
func (v *View) Stop() {
	v.Writer.Store(nil)
	v.Valid = false
	v.Err = nil
}

// Invalidate rebuilds the selected pen on the next frame or request.
func (v *View) Invalidate() { v.Valid = false }

// Choices exposes the editable writing model selection on the frame thread.
func (v *View) Choices() *ModelChoices { return &v.choices }

// KeepPen refreshes the writing pen when the book, selections, providers, or
// story material changed.
func (v *View) KeepPen() {
	if v.host == nil {
		return
	}
	st := v.host.Store()
	if st == nil {
		return
	}
	discussion, writing := v.host.ModelSelections()
	var mat backend.Material
	if story := v.host.Story(); story != nil {
		_, setting := story.Entries()
		mat = backend.Material{Setting: setting, Outline: story.HasOutlines()}
	}
	ai := v.currentAI()
	if ai == nil {
		return
	}
	key := penKey{writing, discussion, len(ai.Providers()), mat}
	if v.Valid && key == v.key {
		return
	}
	v.key = key
	v.Valid = true
	p, err := ai.Pen(st, key.material)
	v.Err = err
	if err != nil {
		v.Writer.Store(nil)
	} else {
		v.Writer.Store(&p)
	}
}

// Prediction returns the editor PredictionProvider for the AI module.
func (v *View) Prediction() *modules.PredictionProvider {
	return &modules.PredictionProvider{
		Predictor: func(id string) editor.GhostProvider { return pen{&v.Writer, id} },
		Note: func() string {
			if w := v.Writer.Load(); w != nil {
				return (*w).Name()
			}
			return ""
		},
		OnDemand: func() bool {
			if v.auto == nil {
				return true
			}
			return !v.auto()
		},
	}
}

// Command returns the manual continue command.
func (v *View) Command() modules.Command {
	return modules.Command{
		ID:         "continue",
		Menu:       modules.MenuPosition{Menu: modules.MenuEdit, Order: 50},
		Name:       aitext.CmdContinue,
		Key:        ui.KeyJ,
		Mods:       ui.Cmd,
		Can:        v.can,
		Run:        v.run,
		HelpGroup:  locales.HelpGroupWrite,
		HelpText:   aitext.HelpContinue,
		HelpBefore: "accept-drop",
	}
}

// SelectionMenu returns the selection menu entry for continuing from the cursor.
func (v *View) SelectionMenu() modules.SelectionMenu {
	return modules.SelectionMenu{
		Order: -30,
		Actions: []modules.SelectionAction{{
			Label:    aitext.CmdContinue(),
			Command:  "continue",
			Disabled: !v.can(),
			Run:      v.run,
		}},
	}
}

// WritingSettingsSection draws the automatic continuation checkbox under AI writing settings.
func (v *View) WritingSettingsSection(c *ui.Context) {
	if v.host == nil || v.host.Store() == nil {
		return
	}
	pal := v.host.Colors()
	pal.Subhead(c, aitext.SettingsWriting(), "")
	val := v.auto != nil && v.auto()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		if ui.Checkbox(c, &val, aitext.SettingsAutoContinue()).Disabled(v.host.Held()).Changed() {
			if v.setAuto != nil {
				v.setAuto(val)
			}
		}
		pal.TickNote(c, aitext.SettingsAutoNote())
	})
}

// Predict requests continuation on a worker.
func (v *View) Predict(ctx context.Context, chapter, before string) (string, error) {
	return (pen{&v.Writer, chapter}).Suggest(ctx, before)
}

// SetBackend overrides the pen backend in test fixtures on the frame thread.
func (v *View) SetBackend(b backend.Backend) { v.backend = b }

func (v *View) currentAI() backend.Backend { return v.backend }

func (v *View) can() bool {
	if v.host == nil {
		return false
	}
	_, ed, ok := v.host.Chapter()
	return ok && ed != nil && !ed.ReadOnly()
}

func (v *View) run() {
	v.KeepPen()
	if v.host == nil {
		return
	}
	_, ed, ok := v.host.Chapter()
	if !ok || ed == nil {
		return
	}
	if v.Writer.Load() == nil {
		v.host.Notices().Warn(v.Err)
		return
	}
	ed.RequestGhost()
	ed.Focus()
}
