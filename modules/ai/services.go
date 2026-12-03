package ai

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/tokens"
)

var protocols = []string{"chat", "responses", "anthropic"}

func serviceProtocolNames() []string {
	return []string{aitext.SettingsProtoChat(), "OpenAI Responses", "Anthropic Messages"}
}

func isLocal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// ChooseProvider loads provider id into the edit form on the frame thread.
func (a *Module) ChooseProvider(id string) {
	if a.backend == nil {
		return
	}
	for _, p := range a.backend.Providers() {
		if p.ID == id {
			a.ServiceForm.load(p)
			return
		}
	}
}

func (a *Module) drawAISettings(c *ui.Context) {
	if !a.active || a.backend == nil {
		return
	}
	if a.host.Store() != nil {
		a.drawBookModels(c)
		if a.usageEnabled() {
			a.usage.DrawUsage(c)
		}
		if a.continueEnabled() {
			a.predict.WritingSettingsSection(c)
		}
	}
	a.services(c)
}

func (a *Module) drawBookModels(c *ui.Context) {
	if !a.talkEnabled() && !a.continueEnabled() && !a.checkEnabled() {
		return
	}
	a.host.Colors().Subhead(c, aitext.SettingsBookModels(), "")
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		if a.talkEnabled() {
			a.talk.ModelSettings(c)
		}
		if a.continueEnabled() || a.checkEnabled() {
			a.predict.ModelSettings(c)
		}
	})
}

func (a *Module) services(c *ui.Context) {
	f := &a.ServiceForm
	pal := a.host.Colors()
	t := pal.Theme
	busy := a.host.Held()
	pal.Subhead(c, aitext.SettingsServices(), aitext.SettingsServicesNote())
	reveal := f.Edit != f.Shown
	f.Shown = f.Edit
	card := func(id string) ui.Element {
		box := ui.Column(c).FillWidth().Gap(12).Padding(12, 14).Radius(kit.RCard).Border(1, pal.Line)
		if reveal && f.Edit == id {
			box.ScrollIntoView()
		}
		return box
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		for _, p := range a.backend.Providers() {
			card(p.ID).Key("provider-" + p.ID).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).Children(func() {
						ui.Text(c, providerLabel(p)).FontSize(kit.FsBody).FontWeight(500).SingleLine().Ellipsis("…")
						sub := p.BaseURL
						if u, err := url.Parse(p.BaseURL); err == nil && u.Host != "" {
							sub = u.Host
						}
						sub = aitext.SettingsServiceMeta(sub, len(p.Models))
						if a.host.Store() != nil {
							if discussion, _ := a.host.ModelSelections(); discussion.Provider == p.ID {
								sub += " · " + aitext.SettingsInUse()
							}
						}
						ui.Text(c, sub).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody).SingleLine().Ellipsis("…")
					})
					open := f.Edit == p.ID
					text := locales.SettingsEdit()
					if open {
						text = aitext.SettingsCollapse()
					}
					if pal.Secondary(c, text).Label("提供商-" + p.ID).Disabled(busy).Clicked() {
						f.Close()
						if !open {
							a.ChooseProvider(p.ID)
							f.Edit = p.ID
						}
					}
				})
				if f.Edit == p.ID {
					a.providerForm(c)
				}
			})
		}
		if f.Edit == "+" {
			card("+").Children(func() { a.providerForm(c) })
			return
		}
		add := ui.ButtonBase(c).Row().FillWidth().Justify(ui.Start).Gap(8).AlignItems(ui.Center).Padding(12, 14).Radius(kit.RCard).Border(1, pal.Line).Label("+ 添加服务").Disabled(busy)
		if add.Hovered() {
			add.Background(t.SurfaceHover)
		}
		add.Children(func() {
			kit.Glyph(c, kit.IcPlus, kit.IconSm, t.TextMuted)
			ui.Text(c, aitext.SettingsAddService()).FontSize(kit.FsBody).TextColor(t.TextMuted)
		})
		if add.Clicked() {
			f.New()
		}
	})
	a.modelData(c)
	ui.Row(c).FillWidth().Gap(16).Justify(ui.End).Children(func() {
		if pal.Ghost(c, aitext.SettingsOpenConfig(), ui.Color{}).Disabled(a.backend.ConfigFile() == "").Clicked() {
			u := url.URL{Scheme: "file", Path: filepath.ToSlash(a.backend.ConfigFile())}
			if len(u.Path) > 1 && u.Path[1] == ':' {
				u.Path = "/" + u.Path
			}
			c.OpenURL(u.String())
		}
		if pal.Ghost(c, aitext.SettingsReload(), ui.Color{}).Disabled(busy || a.backend.ConfigFile() == "").Clicked() {
			err := a.backend.Reload()
			if err == nil {
				a.modelsChanged()
				f.Close()
				if ps := a.backend.Providers(); len(ps) > 0 {
					a.ChooseProvider(ps[0].ID)
				}
				a.host.Notices().Did(aitext.SettingsReloaded())
			}
			a.host.Notices().SetError(err)
		}
	})
}

func providerLabel(p backend.Provider) string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

func (a *Module) modelsChanged() {
	a.predict.Invalidate()
}

func (a *Module) providerForm(c *ui.Context) {
	f := &a.ServiceForm
	pal := a.host.Colors()
	t := pal.Theme
	busy := a.host.Held()
	p, bad := f.value(a.backend)
	red := func(why string) {
		ui.Text(c, why).FontSize(kit.FsNote).TextColor(t.Danger).LineHeight(kit.LhBody)
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			kit.Labeled(c, aitext.SettingsIDLabel(), func() {
				ui.TextInput(c, &f.Provider.ID).Label(aitext.SettingsProviderID()).Placeholder(p.ID).FillWidth().Disabled(busy || f.ProviderID != "")
			}).Width(200)
			kit.Labeled(c, aitext.SettingsDisplayName(), func() {
				ui.TextInput(c, &f.Provider.Name).Label(aitext.SettingsDisplayName()).FillWidth().Disabled(busy)
			}).Grow(1)
		})
		if bad.ID != nil && p.ID != "" {
			red(a.errorText(bad.ID))
		}
		kit.Labeled(c, aitext.SettingsAPIURL(), func() {
			ui.TextInput(c, &f.Provider.BaseURL).Label(aitext.SettingsAPIURL()).Placeholder("https://api.example.com/v1").FillWidth().Disabled(busy)
			if kit.Trim(f.Provider.BaseURL) != "" {
				if bad.BaseURL != nil {
					red(a.errorText(bad.BaseURL))
				} else if isLocal(f.Provider.BaseURL) {
					ui.Text(c, aitext.SettingsLocalNote()).FontSize(kit.FsNote).TextColor(t.TextMuted)
				} else {
					ui.Text(c, aitext.SettingsRemoteNote()).FontSize(kit.FsNote).TextColor(t.Warning)
				}
			}
		})
		kit.Labeled(c, aitext.SettingsProtocol(), func() {
			pal.SelectNamed(c, &f.Provider.Protocol, protocols, protocolName).Label(aitext.SettingsProtocolAPI()).FillWidth().Disabled(busy)
			if bad.Protocol != nil {
				red(a.errorText(bad.Protocol))
			}
		})
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
			kit.Labeled(c, "API key", func() {
				hint := aitext.SettingsKeyEmptySaved()
				if f.ProviderID == "" {
					hint = aitext.SettingsKeyEmptyNew()
				}
				ui.TextInput(c, &f.Key).Label("API key").Password().Placeholder(hint).FillWidth().Disabled(busy)
			}).Grow(1).Basis(0)
			kit.Labeled(c, aitext.SettingsEnvOr(), func() {
				ui.TextInput(c, &f.Provider.Env).Label(aitext.SettingsEnvName()).Placeholder(aitext.SettingsEnvExample()).FillWidth().Disabled(busy)
				if bad.Env != nil {
					red(a.errorText(bad.Env))
				}
			}).Grow(1).Basis(0)
		})
		hint := aitext.SettingsKeyNote()
		if env := kit.Trim(f.Provider.Env); env != "" && os.Getenv(env) != "" {
			hint += aitext.SettingsEnvDetected(env)
		}
		ui.Text(c, hint).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody).Margin(-6, 0, 0, 0)
		kit.Labeled(c, aitext.SettingsModels(), func() {
			a.limitTable(c)
			if bad.Models != nil {
				red(a.errorText(bad.Models))
			}
		})
		ui.Text(c, aitext.SettingsCompressNote()).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			if f.ProviderID != "" && pal.Ghost(c, aitext.SettingsClearKey(), t.Danger).Disabled(busy).Clicked() {
				err := a.backend.SetKey(f.ProviderID, "")
				a.modelsChanged()
				if err == nil {
					a.host.Notices().Did(aitext.SettingsKeyCleared())
				}
				a.host.Notices().SetError(err)
				f.Key = ""
			}
			if f.ProviderID == "" && pal.Secondary(c, locales.CommonCancel()).Disabled(busy).Clicked() {
				f.Close()
			}
			if pal.Secondary(c, aitext.SettingsAddModel()).Disabled(busy).Clicked() {
				m, _ := a.backend.Limits("")
				f.Limits = append(f.Limits, f.LimitRow(m))
			}
			if pal.Secondary(c, aitext.SettingsFetchModels()).Disabled(a.host.Busy() || bad.First() != nil).Clicked() {
				a.FetchModels(c)
			}
			if pal.Primary(c, aitext.SettingsSaveProvider()).Disabled(busy || bad.First() != nil).Clicked() {
				err := a.SaveProvider()
				if err == nil {
					a.host.Notices().Did(aitext.SettingsSaved())
					f.Edit = f.ProviderID
				}
				a.host.Notices().SetError(err)
			}
		})
	})
}

func (a *Module) limitTable(c *ui.Context) {
	f := &a.ServiceForm
	pal := a.host.Colors()
	t := pal.Theme
	busy := a.host.Held()
	if len(f.Limits) == 0 {
		ui.Text(c, aitext.SettingsNoModels()).FontSize(kit.FsNote).TextColor(t.TextMuted)
		return
	}
	gone := -1
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			head := func(s string) ui.Element { return ui.Text(c, s).FontSize(kit.FsNote).TextColor(t.TextMuted).Shrink(0) }
			head(aitext.SettingsModelID()).Grow(1).Shrink(1).MinWidth(0)
			head(aitext.SettingsContextLimit()).Width(96)
			head(aitext.SettingsMaxOutput()).Width(96)
			head(aitext.SettingsCompressPct()).Width(72)
			ui.Column(c).Width(kit.HControlSm).Shrink(0)
		})
		for i := range f.Limits {
			r := &f.Limits[i]
			n := "-" + strconv.Itoa(i+1)
			ui.Row(c.Key("limit-" + strconv.Itoa(r.Key))).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.TextInput(c, &r.ID).Label("模型 ID" + n).Placeholder(aitext.SettingsModelID()).Grow(1).Shrink(1).MinWidth(0).Disabled(busy).Changed() {
					if m, ok := a.backend.Limits(kit.Trim(r.ID)); ok {
						r.Window, r.Output, r.At = tokens.Format(m.Window), tokens.Format(m.Output), strconv.Itoa(m.CompactAt)
					}
				}
				ui.TextInput(c, &r.Window).Label("上下文上限" + n).Width(96).Shrink(0).Disabled(busy)
				ui.TextInput(c, &r.Output).Label("最大输出" + n).Width(96).Shrink(0).Disabled(busy)
				ui.TextInput(c, &r.At).Label("压缩阈值" + n).Width(72).Shrink(0).Disabled(busy)
				if kit.IconButton(c, kit.IcX, aitext.SettingsRemoveModel()+n, ui.Color{}).Tooltip(aitext.SettingsRemoveModel()).Disabled(busy).Clicked() {
					gone = i
				}
			})
		}
	})
	if gone >= 0 {
		f.Limits = append(f.Limits[:gone], f.Limits[gone+1:]...)
	}
}

// FetchModels fetches the remote model catalog for the edited provider.
func (a *Module) FetchModels(c *ui.Context) {
	if err := a.SaveProvider(); err != nil {
		a.host.Notices().SetError(err)
		return
	}
	catalog, err := a.backend.Catalog(a.ServiceForm.Provider.ID)
	if err != nil {
		a.host.Notices().SetError(err)
		return
	}
	generation := a.ServiceForm.Generation
	a.host.Request(c.Services(), aitext.SettingsFetching(), func(ctx context.Context) (func(), error) {
		models, err := catalog.ListModels(ctx)
		return func() {
			if a.ServiceForm.Generation != generation {
				return
			}
			if err == nil {
				a.ServiceForm.Limits = nil
				for _, id := range models {
					m, _ := a.backend.Limits(id)
					a.ServiceForm.Limits = append(a.ServiceForm.Limits, a.ServiceForm.LimitRow(m))
				}
				a.host.Notices().Did(aitext.SettingsModelsFetched())
			}
		}, err
	})
}

// SaveProvider validates and saves the provider draft and keychain secret.
func (a *Module) SaveProvider() error {
	f := &a.ServiceForm
	p, bad := f.value(a.backend)
	if why := bad.First(); why != nil {
		return &modules.SetupError{Err: why}
	}
	if err := a.backend.SaveProvider(p); err != nil {
		return err
	}
	f.Provider = p
	f.setModels(p.Models)
	f.ProviderID = p.ID
	defer a.modelsChanged()
	if f.Key != "" {
		if err := a.backend.SetKey(p.ID, f.Key); err != nil {
			return err
		}
		f.Key = ""
	}
	return nil
}

func protocolName(id string) string {
	names := serviceProtocolNames()
	for i, p := range protocols {
		if p == id {
			return names[i]
		}
	}
	return names[0]
}
