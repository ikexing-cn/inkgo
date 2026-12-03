package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/exportfmt"
	"writer/desk/kit"
	"writer/internal/atomicfile"
	"writer/locales"
	"writer/workspace"
)

const exportChoicesKey = "export.choices"

// exportChoices keeps the export options and fallback pen name on this machine.
type exportChoices struct {
	exportfmt.Options
	Pen string `json:"pen,omitempty"`
}

type exportPlanKey struct {
	book    *book.Book
	version int
	chapter string
	locale  string
	outline bool
	lore    bool
}

type exportDialog struct {
	choices    *exportChoices
	generation uint64
	planned    exportPlanKey
	Open       bool
	pieces     []workspace.Piece
	selection  exportfmt.Selection
	pen        string
	indent     bool
	plan       exportfmt.Plan
}

func (d *exportDialog) reset() {
	d.generation++
	d.Open = false
	d.pieces = nil
	d.plan = exportfmt.Plan{}
	d.planned = exportPlanKey{}
	d.choices = nil
}

var cmdExport = &command{
	label: locales.CmdExport,
	page:  pageAny,
	can:   func(a *App) bool { return a.Store != nil },
	run:   func(a *App) { a.openExport() },
}

func (a *App) exportPreferences() *exportChoices {
	d := &a.export
	if d.choices == nil {
		v := exportChoices{Options: exportfmt.Options{Prose: true}}
		a.settingsMu.Lock()
		a.loadMachineSettingsLocked(a.SetError)
		if raw, ok := a.machineSettings.ModuleSettings[exportChoicesKey]; ok && len(raw) > 0 {
			v = exportChoices{}
			_ = json.Unmarshal(raw, &v)
		}
		a.settingsMu.Unlock()
		d.choices = &v
	}
	return d.choices
}

func (a *App) saveExportChoices() {
	prefs := *a.exportPreferences()
	a.export.choices = &prefs
	data, err := json.Marshal(prefs)
	if err != nil {
		a.warn(err)
		return
	}
	a.settingsMu.Lock()
	a.loadMachineSettingsLocked(a.SetError)
	if a.machineSettings.ModuleSettings == nil {
		a.machineSettings.ModuleSettings = map[string]json.RawMessage{}
	}
	old, existed := a.machineSettings.ModuleSettings[exportChoicesKey]
	a.machineSettings.ModuleSettings[exportChoicesKey] = json.RawMessage(data)
	if err := a.saveMachineSettingsLocked(); err != nil {
		if existed {
			a.machineSettings.ModuleSettings[exportChoicesKey] = old
		} else {
			delete(a.machineSettings.ModuleSettings, exportChoicesKey)
		}
		a.settingsMu.Unlock()
		a.warn(err)
		return
	}
	a.settingsMu.Unlock()
}

func (a *App) exportOutlineOn() bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	return st != nil && st.OutlinesEnabled()
}

func (a *App) exportLoreOn() bool {
	if a.modules == nil {
		return false
	}
	st := a.modules.Story()
	return st != nil && st.LoreEnabled()
}

func (a *App) exportEffectiveOptions() exportfmt.Options {
	options := a.exportPreferences().Options
	options.Outline = options.Outline && a.exportOutlineOn()
	options.Setting = options.Setting && a.exportLoreOn()
	return options
}

func (a *App) exportPlanKey() exportPlanKey {
	id, _, _ := (appHost{a}).Chapter()
	return exportPlanKey{a.book, a.book.Version(), id, i18n.Locale(), a.exportOutlineOn(), a.exportLoreOn()}
}

func (a *App) openExport() {
	if a.Store == nil {
		return
	}
	a.flush()
	pieces, err := a.Store.Pieces()
	if err != nil {
		a.status.Warn(err)
		return
	}
	d := &a.export
	d.Open, d.pieces, d.selection, d.pen, d.indent = true, pieces, exportfmt.Selection{Scope: exportfmt.ScopeWork}, a.Store.Work().Pen, true
	d.choices = nil
	d.generation++
	if d.pen == "" {
		d.pen = a.exportPreferences().Pen
	}
	if names, _ := exportfmt.ChapterNames(pieces); len(names) > 0 {
		d.selection.From, d.selection.To = names[0], names[min(2, len(names)-1)]
	}
	a.replanExport()
}

func (a *App) replanExport() {
	d := &a.export
	if !d.Open || a.book == nil || a.Store == nil {
		return
	}
	id, _, _ := (appHost{a}).Chapter()
	d.planned = a.exportPlanKey()
	d.plan = exportfmt.BuildPlan(d.pieces, a.entries(), id, a.exportEffectiveOptions(), d.selection, locales.ExportSpan, a.Store.Work().Language)
	d.selection.Scope = d.plan.Scope
}

func (a *App) exportView(c *ui.Context) {
	d := &a.export
	if !d.Open {
		return
	}
	t := a.pal.Theme
	set := a.exportPreferences()
	if d.planned != a.exportPlanKey() {
		a.replanExport()
	}
	a.pal.Modal(c, &d.Open, func() {
		plan := &d.plan
		ui.Column(c).Width(kit.DialogSmall).Padding(kit.DialogPad).Gap(16).Children(func() {
			a.pal.DialogHead(c, locales.ExportTitle(), exportAboutLabel(plan.About))
			kit.Labeled(c, locales.ExportContent(), func() {
				ui.Row(c).Gap(24).MinHeight(kit.HControl).AlignItems(ui.Center).Children(func() {
					for _, o := range []struct {
						on   *bool
						what string
					}{{&set.Prose, exportfmt.ProseContent}, {&set.Outline, exportfmt.OutlineContent}, {&set.Setting, exportfmt.SettingContent}} {
						if (o.what == exportfmt.OutlineContent && !a.exportOutlineOn()) || (o.what == exportfmt.SettingContent && !a.exportLoreOn()) {
							continue
						}
						if ui.Checkbox(c, o.on, exportContentLabel(o.what)).Changed() {
							a.saveExportChoices()
							a.replanExport()
						}
					}
				})
			})
			kit.Labeled(c, locales.ExportFormat(), func() {
				if kit.Dots(c, &set.Text, locales.ExportFormatAria(), []bool{false, true}, []string{"Word", locales.ExportPlain()}) {
					a.saveExportChoices()
					a.replanExport()
				}
			})
			if set.Prose || a.exportEffectiveOptions().Outline {
				kit.Labeled(c, locales.ExportRange(), func() {
					if kit.Dots(c, &d.selection.Scope, locales.ExportRangeAria(), plan.Scopes, exportScopeLabels(plan.Scopes)) {
						a.replanExport()
					}
				})
				if d.selection.Scope == exportfmt.ScopeSpan {
					a.exportSpan(c)
				}
			}
			if set.Prose && !set.Text {
				kit.Labeled(c, locales.ExportPen(), func() {
					ui.TextInput(c, &d.pen).Label(locales.ExportPen()).Placeholder(locales.ExportPenHint()).FillWidth()
				})
			}
			if set.Prose && set.Text {
				ui.Checkbox(c, &d.indent, locales.ExportIndent())
			}
			for _, what := range plan.Ticked {
				if why := plan.Skip[what]; why != "" {
					ui.Text(c, exportSkipLabel(what, why)).FontSize(kit.FsNote).TextColor(t.TextMuted)
				}
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if a.pal.Secondary(c, locales.CommonCancel()).Clicked() {
					d.Open = false
				}
				if a.pal.Primary(c, locales.ExportTitle()).Disabled(len(plan.Going) == 0).Clicked() {
					a.runExportFiles(c, d.plan)
				}
			})
		})
	})
}

func (a *App) exportSpan(c *ui.Context) {
	d := &a.export
	names := d.plan.Names
	at := func(name string) int { return max(0, slices.Index(names, name)) }
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		kit.Labeled(c, locales.ExportFrom(), func() {
			if a.pal.Select(c, &d.selection.From, names).Label(locales.ExportFrom()).FillWidth().MinWidth(0).Changed() {
				if at(d.selection.To) < at(d.selection.From) {
					d.selection.To = d.selection.From
				}
				a.replanExport()
			}
		})
		kit.Labeled(c, locales.ExportTo(), func() {
			if a.pal.Select(c, &d.selection.To, names[at(d.selection.From):]).Label(locales.ExportTo()).FillWidth().MinWidth(0).Changed() {
				a.replanExport()
			}
		})
	})
}

var exportFileName = strings.NewReplacer("：", " ", `\`, " ", "/", " ", ":", " ", "*", " ", "?", " ", `"`, " ", "<", " ", ">", " ", "|", " ")

func (a *App) runExportFiles(c *ui.Context, plan exportfmt.Plan) {
	d := &a.export
	generation := d.generation
	status := &a.status
	content := a.book
	set := a.exportPreferences()
	store := a.Store
	work := store.Work()
	suffix := ".docx"
	if set.Text {
		suffix = ".txt"
	}
	pen := strings.TrimSpace(d.pen)
	type file struct{ name, data string }
	var files []file
	for _, what := range plan.Going {
		var doc exportfmt.Doc
		parts := []string{work.Name}
		switch what {
		case exportfmt.ProseContent:
			count := kit.Words(plan.Words, work.Language)
			if work.Language == "en" {
				count = locales.In("en").StatusWords(plan.Words, "word")
			}
			doc = exportfmt.Prose(exportfmt.Cover{Title: work.Name, Pen: pen, Words: count}, plan.Pieces, plan.Whole)
			parts = append(parts, plan.Part)
		case exportfmt.OutlineContent:
			doc = exportfmt.Outline(work.Name, plan.Pieces)
			parts = append(parts, plan.Part, "大纲")
		case exportfmt.SettingContent:
			doc = exportfmt.Setting(work.Name, work.Categories, a.entries(), func(entry workspace.Entry) []string { return exportLaterLines(content, entry, work.Language) })
			parts = append(parts, "设定")
		}
		doc.Language = work.Language
		data := doc.Text(what == exportfmt.ProseContent && d.indent)
		if !set.Text {
			b, err := doc.Docx()
			if err != nil {
				status.Warn(err)
				return
			}
			data = string(b)
		}
		name := strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "-")
		files = append(files, file{exportFileName.Replace(name) + suffix, data})
	}
	write := func(dir string) {
		if d.generation != generation || !d.Open {
			return
		}
		var path string
		for _, f := range files {
			path = filepath.Join(dir, f.name)
			if err := atomicfile.Write(path, []byte(f.data), 0644); err != nil {
				status.Warn(err)
				return
			}
		}
		d.Open = false
		if set.Prose && !set.Text && pen != work.Pen {
			work.Pen = pen
			status.Warn(store.SaveWork(work))
		}
		if set.Prose && !set.Text && pen != set.Pen {
			set.Pen = pen
			a.saveExportChoices()
		}
		status.Did(locales.ExportedOne(path))
		if len(files) > 1 {
			status.Did(locales.ExportedMany(len(files), dir))
		}
	}
	if len(files) == 1 && (deskHost{a}).SaveInto(c, locales.ExportTitle(), files[0].name, func(path string, err error) {
		if d.generation != generation || !d.Open {
			return
		}
		if err != nil {
			status.Warn(err)
		} else if path != "" {
			files[0].name = filepath.Base(path)
			write(filepath.Dir(path))
		}
	}) {
		return
	}
	if len(files) > 1 && a.pickInto(c, locales.ExportInto(), write) {
		return
	}
	dir := filepath.Join(store.Root(), "导出")
	if err := os.MkdirAll(dir, 0755); err != nil {
		status.Warn(err)
		return
	}
	write(dir)
}

func exportLaterLines(b *book.Book, e workspace.Entry, language workspace.Language) []string {
	colon := "："
	if language == workspace.English {
		colon = ": "
	}
	var out []string
	o := b.Tree().Order()
	for _, g := range e.Holding(o) {
		out = append(out, kit.FromLabel(b.Tree(), g.From)+colon+g.Text)
	}
	return out
}

func exportContentLabel(what string) string {
	switch what {
	case exportfmt.ProseContent:
		return locales.ExportBody()
	case exportfmt.OutlineContent:
		return locales.PagePlan()
	case exportfmt.SettingContent:
		return locales.ExportSettings()
	}
	return what
}

func exportScopeLabels(scopes []string) []string {
	labels := make([]string, len(scopes))
	for i, scope := range scopes {
		switch scope {
		case exportfmt.ScopeWork:
			labels[i] = locales.ExportRangeBook()
		case exportfmt.ScopeVolume:
			labels[i] = locales.ExportRangeVolume()
		case exportfmt.ScopeChapter:
			labels[i] = locales.ExportRangeChapter()
		case exportfmt.ScopeSpan:
			labels[i] = locales.ExportRangeCustom()
		}
	}
	return labels
}

func exportAboutLabel(about string) string {
	switch about {
	case exportfmt.AboutMany:
		return locales.ExportAboutMany()
	case exportfmt.AboutLore:
		return locales.ExportAboutSettings()
	case exportfmt.AboutOutline:
		return locales.ExportAboutOutline()
	case exportfmt.AboutText:
		return locales.ExportAboutText()
	default:
		return locales.ExportAboutWord()
	}
}

func exportSkipLabel(what, why string) string {
	switch why {
	case exportfmt.SkipNoChapters:
		if what == exportfmt.ProseContent {
			return locales.ExportSkipBody()
		}
		return locales.ExportSkipOutlineNone()
	case exportfmt.SkipNoOutlines:
		return locales.ExportSkipOutlineEmpty()
	case exportfmt.SkipNoLore:
		return locales.ExportSkipSettings()
	}
	return ""
}
