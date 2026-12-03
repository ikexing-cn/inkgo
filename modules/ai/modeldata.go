package ai

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules/ai/aitext"
	"writer/modules/ai/model"
)

// ModelDataState tracks background model-directory synchronization state.
type ModelDataState = model.ModelUpdateState

// ModelUpdater abstracts models.dev background refresh for tests and runtime.
type ModelUpdater interface {
	Status() ModelDataState
	Sync(context.Context) error
	SetEnabled(bool)
	OnChange(func())
	Close()
}

func modelFailure(kind string) string {
	switch kind {
	case "connect":
		return aitext.SettingsModelsConnect()
	case "http":
		return aitext.SettingsModelsHTTP()
	case "data":
		return aitext.SettingsModelsData()
	default:
		return aitext.SettingsModelsCache()
	}
}

func (a *Module) modelData(c *ui.Context) {
	if a.updates != nil {
		sv := c.Services()
		host := a.host
		a.updates.OnChange(func() { host.Post(sv, func() {}) })
	}
	pal := a.host.Colors()
	pal.Subhead(c, aitext.SettingsModelData(), aitext.SettingsModelDataNote())

	if ui.Checkbox(c, &a.settings.ModelsAuto, aitext.SettingsModelsAuto()).Label("模型资料-后台自动同步").Changed() {
		a.saveSettings()
		if a.updates != nil {
			a.updates.SetEnabled(a.settings.ModelsAuto)
		}
	}
	pal.TickNote(c, aitext.SettingsModelsAutoNote())
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			text, color := aitext.SettingsModelsNever(), pal.Theme.Text
			switch s := a.modelStatus(); {
			case a.modelsSyncing:
				text = aitext.SettingsModelsSyncing()
			case s.Failure != "":
				text, color = aitext.SettingsModelsFailed(modelFailure(s.Failure)), pal.Theme.Danger
			case !s.Success.IsZero():
				text = aitext.SettingsModelsLast(kit.When(s.Success, time.Now()))
			}
			ui.Text(c, text).FontSize(kit.FsControl).TextColor(color)
			ui.Text(c, aitext.SettingsModelsSyncNote()).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted)
		})
		if pal.Secondary(c, aitext.SettingsModelsSyncNow()).Disabled(a.updates == nil || a.modelsSyncing).Clicked() {
			updates := a.updates
			a.modelsSyncing = true
			status := a.host.Notices()
			a.host.StartJob(c.Services(), func(ctx context.Context) func() {
				err := updates.Sync(ctx)
				return func() {
					a.modelsSyncing = false
					if err == nil {
						status.Did(aitext.SettingsModelsSynced())
					}
				}
			})
		}
	})
}

func (a *Module) modelStatus() ModelDataState {
	if a.updates == nil {
		return ModelDataState{}
	}
	return a.updates.Status()
}
