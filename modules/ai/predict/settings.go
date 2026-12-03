package predict

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/workspace"
)

// SaveChoices persists the writing model draft on the frame thread.
func (v *View) SaveChoices() error {
	if v.host == nil || v.host.Store() == nil {
		return nil
	}
	discussion, writing := v.host.ModelSelections()
	selection := workspace.Selection{
		Provider: kit.Trim(v.choices.PenProvider),
		Model:    kit.Trim(v.choices.PenModel),
		Effort:   v.choices.PenEffort,
	}
	if selection.Provider != "" && selection.Model == "" || writing == selection {
		return nil
	}
	return v.host.SaveModelSelections(discussion, selection)
}

// ModelSettings draws the writing & checking model selector row inside AI settings.
func (v *View) ModelSettings(c *ui.Context) {
	if v.host == nil || v.host.Store() == nil {
		return
	}
	if !v.useRow(c, aitext.ContinueSettingsJobCheck(), aitext.ContinueSettingsJobCheckAbout(), &v.choices.PenProvider, aitext.ContinueSettingsSameAsTalk(), "续写和检查提供商", &v.choices.PenModel, "续写和检查模型", &v.choices.PenEffort, "续写和检查的思考程度") {
		if err := v.SaveChoices(); err != nil {
			v.host.Notices().SetError(err)
		}
	}
}

func (v *View) useRow(c *ui.Context, who, what string, provider *string, none, provLabel string, model *string, modelLabel string, effort *string, effortLabel string) (typing bool) {
	busy := v.host.Held()
	pal := v.host.Colors()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(120).Shrink(0).Children(func() {
			ui.Text(c, who).FontSize(kit.FsBody).FontWeight(500)
			ui.Text(c, what).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).LineHeight(kit.LhBody)
		})
		ui.Column(c).Width(150).Shrink(0).Children(func() {
			if v.providerSelect(c, provider, none, provLabel, busy) {
				*model = ""
				if ids := v.providerModels(*provider); len(ids) > 0 {
					*model = ids[0]
				}
			}
		})
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			if none != "" && *provider == "" {
				*model = ""
				return
			}
			typing = modelField(c, model, v.providerModels(*provider)).Label(modelLabel).Placeholder(aitext.ContinueModelHint()).FillWidth().Disabled(busy).Focused()
		})
		ui.Column(c).Width(110).Shrink(0).Children(func() {
			v.effortSelect(c, effort, effortLabel, busy)
		})
	})
	return typing
}

func (v *View) providerSelect(c *ui.Context, id *string, none, label string, disabled bool) bool {
	var names []string
	if none != "" {
		names = append(names, none)
	}
	chosen := none
	providers := v.currentAI().Providers()
	for _, p := range providers {
		names = append(names, providerLabel(p))
		if p.ID == *id {
			chosen = providerLabel(p)
		}
	}
	if *id != "" && chosen == none {
		chosen = *id
		names = append(names, *id)
	}
	if !v.host.Colors().Select(c, &chosen, names).Label(label).FillWidth().MinWidth(0).Disabled(disabled).Changed() {
		return false
	}
	*id = ""
	if chosen != none {
		*id = chosen
	}
	for _, p := range providers {
		if providerLabel(p) == chosen {
			*id = p.ID
		}
	}
	return true
}

func providerLabel(p backend.Provider) string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

func (v *View) effortSelect(c *ui.Context, value *string, label string, disabled bool) {
	efforts := v.currentAI().Efforts()
	names := make([]string, len(efforts))
	chosen := v.currentAI().EffortLabel(*value)
	for n, e := range efforts {
		names[n] = v.currentAI().EffortLabel(e)
	}
	if v.host.Colors().Select(c, &chosen, names).Label(label).FillWidth().MinWidth(0).Disabled(disabled).Changed() {
		for _, e := range efforts {
			if v.currentAI().EffortLabel(e) == chosen {
				*value = e
			}
		}
	}
}

func modelField(c *ui.Context, value *string, models []string) ui.Element {
	t := c.Theme()
	cb := ui.ComboboxBase(c, value)
	in := cb.Input
	in.Padding(t.Space(1.5), t.Space(2.5)).Radius(kit.RControl).Background(t.Surface).Border(1, t.Border)
	if in.Focused() {
		in.Border(1, t.Accent)
	} else if in.Hovered() {
		in.Border(1, t.Border.Mix(t.Text, 0.25))
	}
	shown := models
	if q := strings.ToLower(strings.TrimSpace(*value)); cb.Filtering() && q != "" {
		var starts, contains []string
		for _, m := range models {
			switch l := strings.ToLower(m); {
			case l == q:
			case strings.HasPrefix(l, q):
				starts = append(starts, m)
			case strings.Contains(l, q):
				contains = append(contains, m)
			}
		}
		shown = append(starts, contains...)
	}
	cb.Popup(func(panel ui.Element) {
		panel.Margin(t.Space(1), 0, 0, 0).Padding(t.Space(1)).Radius(kit.RCard).Background(t.Background).Border(1, t.Border)
		kit.ShadowOf(c, "pop").On(panel)
		ui.Scroll(c).MaxHeight(t.Space(70)).FillWidth().Children(func() {
			for _, m := range shown {
				item := cb.Item(m).Padding(t.Space(1.5), t.Space(2.5)).Radius(kit.RControl)
				switch {
				case item.Highlighted():
					item.Background(t.Accent).TextColor(t.AccentText)
					item.ScrollIntoView()
				case m == *value:
					item.Background(t.Surface)
				}
				item.Children(func() { ui.Text(c, m).SingleLine() })
			}
		})
	})
	if m, ok := cb.Chosen(); ok {
		*value = m
	}
	return in
}

func (v *View) providerModels(id string) []string {
	for _, p := range v.currentAI().Providers() {
		if p.ID == id {
			return modelIDs(p)
		}
	}
	return nil
}

func modelIDs(p backend.Provider) []string {
	ids := make([]string, len(p.Models))
	for i, m := range p.Models {
		ids[i] = m.ID
	}
	return ids
}
