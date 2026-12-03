package usage

import (
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/tokens"
	"writer/workspace"
)

// RecordView owns one work's AI usage snapshot and its request list.
// Loading invalidates row indices; only leaving the work resets the view.
type RecordView struct {
	Records  []workspace.Record
	Showing  bool
	Only     int
	Expanded int
	Rows     []int
	RowsFor  int
	List     ui.ListState
}

func (v *RecordView) reset() { *v = RecordView{Expanded: -1} }

func (v *RecordView) load(records []workspace.Record) {
	v.Records, v.Rows = records, nil
}

func (v *RecordView) show() { v.Showing, v.Only, v.Expanded = true, 0, -1 }

var recordFeatures = []struct {
	id   string
	name func() string
}{
	{workspace.FeatureTalk, locales.PageTalk},
	{workspace.FeatureDraft, locales.SettingsFeatureDraft},
	{workspace.FeatureRewrite, locales.SettingsFeatureRewrite},
	{workspace.FeatureContinue, aitext.SettingsFeatureContinue},
	{workspace.FeatureCheck, locales.PageCheck},
}

func featureName(id string) string {
	for _, f := range recordFeatures {
		if f.id == id {
			return f.name()
		}
	}
	return id
}

func (a *View) spent(c *ui.Context) {
	t := a.pal.Theme
	a.pal.Subhead(c, aitext.SettingsUsage(), "")
	if len(a.Record.Records) == 0 {
		ui.Text(c, aitext.SettingsNoUsage()).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
		return
	}
	all := 0
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for _, f := range recordFeatures {
			var rows []workspace.Record
			var u workspace.Usage
			for _, r := range a.Record.Records {
				if r.Feature == f.id {
					rows = append(rows, r)
					u = u.Add(r.Usage)
				}
			}
			n := len(rows)
			if len(rows) == 0 {
				continue
			}
			all += n
			cached := 0
			if u.Input > 0 {
				cached = int(math.Round(float64(u.CacheRead) * 100 / float64(u.Input)))
			}
			used := aitext.SettingsSpentRow(n, tokens.Round(u.Input), cached, tokens.Round(u.Output))
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, f.name()).FontSize(kit.FsControl).Width(120).Shrink(0).SingleLine()
				ui.Text(c, used).FontSize(kit.FsControl).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			})
		}
	})
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		if a.pal.Ghost(c, aitext.SettingsViewAll(all), ui.Color{}).Clicked() {
			a.Record.show()
		}
	})
}

func (a *View) recordsView(c *ui.Context) {
	a.pal = a.host.Colors()
	t := a.pal.Theme
	names := []string{aitext.SettingsRecordsAll()}
	for _, f := range recordFeatures {
		names = append(names, f.name())
	}
	ui.Column(c).FillWidth().Grow(1).Shrink(1).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Padding(12, 56, 0, 32).Shrink(0).AlignItems(ui.Center).Gap(12).Children(func() {
			if a.pal.Ghost(c, aitext.SettingsUsageBack(), ui.Color{}).Clicked() {
				a.Record.Showing = false
			}
			ui.Spacer(c)
			was := a.Record.Only
			a.pal.Segments(c, &a.Record.Only, aitext.SettingsFilterByFeature(), names)
			if a.Record.Only != was {
				a.Record.Expanded = -1
			}
		})
		rows := a.Record.filtered()
		if len(rows) == 0 {
			ui.Text(c, aitext.SettingsNoRecords()).FontSize(kit.FsNote).TextColor(t.TextMuted).Padding(12, 56, 12, 32)
			return
		}
		now := time.Now()
		a.Record.List.Key = func(i int) any { return rows[i] }
		ui.List(c, &a.Record.List, len(rows), func(i int) {
			a.recordRow(c, rows[i], now)
		}).Grow(1).FillWidth().Padding(0, 56, 32, 32)
	})
}

func (v *RecordView) filtered() []int {
	if v.Rows != nil && v.RowsFor == v.Only {
		return v.Rows
	}
	rows := make([]int, 0, len(v.Records))
	for i := len(v.Records) - 1; i >= 0; i-- {
		if v.Only == 0 || v.Records[i].Feature == recordFeatures[v.Only-1].id {
			rows = append(rows, i)
		}
	}
	v.Rows, v.RowsFor = rows, v.Only
	return rows
}

func (a *View) recordRow(c *ui.Context, i int, now time.Time) {
	t := a.pal.Theme
	r := a.Record.Records[i]
	a.pal.Hairline(c)
	open := a.Record.Expanded == i
	at, where, end, endColor := kit.When(r.At, now), featureName(r.Feature)+" · "+a.recordWhere(r), "", t.TextMuted
	switch r.Outcome {
	case workspace.OutcomeDone:
		end, endColor = aitext.SettingsRecordDone(), t.Text
	case workspace.OutcomeCancelled:
		end = aitext.SettingsRecordCancelled()
	default:
		end, endColor = aitext.SettingsRecordFailed(r.Error), t.Danger
	}
	row := ui.ButtonBase(c).Row().FillWidth().MinHeight(kit.HRow+3).Gap(12).AlignItems(ui.Center).Padding(0, 6).Radius(kit.RXs).Label("记录-" + at + " " + where)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, at).FontSize(kit.FsControl).TextColor(t.TextMuted).Width(92).Shrink(0).SingleLine()
		ui.Text(c, where).FontSize(kit.FsControl).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
		ui.Text(c, tokens.Round(r.Usage.Input+r.Usage.Output)).FontSize(kit.FsControl).TextColor(t.TextMuted).Width(64).Shrink(0).SingleLine().TextAlign(ui.End)
		ui.Text(c, end).FontSize(kit.FsControl).TextColor(endColor).Width(150).Shrink(0).SingleLine().Ellipsis("…")
		chevron := kit.IcChevron
		if open {
			chevron = kit.IcChevronDown
		}
		kit.Glyph(c, chevron, kit.IconXs, a.pal.Faint)
	})
	if row.Clicked() {
		a.Record.Expanded = i
		if open {
			a.Record.Expanded = -1
		}
	}
	if open {
		a.recordMore(c, r)
	}
}

func (a *View) recordMore(c *ui.Context, r workspace.Record) {
	t := a.pal.Theme
	note := func(s string) {
		ui.Text(c, s).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody).Selectable().FillWidth()
	}
	ui.Column(c).FillWidth().Padding(0, 6, 10, 6+92+12).Gap(2).Children(func() {
		switch {
		case r.Effort == "none":
			note(aitext.SettingsRecordNoThinking(a.recordReplyLabel(r.Model, "")))
		default:
			note(a.recordReplyLabel(r.Model, "") + " · " + a.ai.EffortLabel(r.Effort))
		}
		if len(r.Parts) > 0 {
			var parts []string
			for _, p := range r.Parts {
				name := ""
				if label := partNames[p.Name]; label != nil {
					name = label()
				}
				switch {
				case p.Name == workspace.PartSetting:
					name = locales.RecordsLore()
				case p.Name == workspace.PartProse && r.Feature != workspace.FeatureTalk:
					name = aitext.RecordsChapterText()
				case name == "":
					name = p.Name
				}
				parts = append(parts, name+" "+tokens.Round(p.Tokens))
			}
			note(aitext.SettingsRecordSent(strings.Join(parts, " · ")))
		}
		used := aitext.SettingsRecordActual(tokens.Round(r.Usage.Input), tokens.Round(r.Usage.Output))
		if r.Usage.CacheRead > 0 {
			used = aitext.SettingsRecordActualCached(tokens.Round(r.Usage.Input), tokens.Round(r.Usage.CacheRead), tokens.Round(r.Usage.Output))
		}
		note(used)
		if r.Outcome == workspace.OutcomeFailed {
			ui.Text(c, r.Error).FontSize(kit.FsNote).TextColor(t.Danger).LineHeight(kit.LhBody).Selectable().FillWidth()
		}
	})
}

func (a *View) recordWhere(r workspace.Record) string {
	if r.Talk != "" {
		if title, ok := a.talkTitle(r.Talk); ok {
			return title
		}
		return locales.SnapAITalkGone()
	}
	if n, ok := a.host.ChapterTitle(r.Chapter); ok {
		return n
	}
	return aitext.SettingsRecordChapterGone()
}

func (a *View) recordReplyLabel(name, effort string) string {
	ref, _ := workspace.ParseModelRef(name)
	name = ref.Model
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if effort != "" && name != "" {
		name += " · " + a.ai.EffortLabel(effort)
	}
	return name
}

var partNames = map[string]func() string{
	workspace.PartRules:    locales.ChatPartRules,
	workspace.PartIndex:    locales.ChatPartCatalog,
	workspace.PartDigest:   locales.ChatPartDigest,
	workspace.PartOutline:  locales.ChatPartOutline,
	workspace.PartCards:    locales.ChatPartCards,
	workspace.PartOutlines: locales.ChatPartPrevOutlines,
	workspace.PartPrevious: locales.ChatPartPrevChapter,
	workspace.PartChapter:  locales.ChatPartThisChapter,
	workspace.PartRecap:    locales.ChatPartRecap,
	workspace.PartLooked:   locales.ChatPartLook,
	workspace.PartTalk:     locales.ChatPartBefore,
	workspace.PartProse:    locales.ChatPartProse,
	workspace.PartInput:    locales.ChatPartSaid,
}

// View owns the usage summary and records list on the frame thread.
type View struct {
	revision atomic.Uint64
	loaded   uint64
	current  atomic.Pointer[logRun]
	Record   RecordView
	pal      *kit.Palette
	ai       backend.Backend
	book     *book.Book
	host     modules.Host
	store    *workspace.Store
}

func (a *View) talkTitle(id string) (string, bool) {
	if a.store == nil {
		return "", false
	}
	events, err := a.store.Events(id)
	title := workspace.TalkTitle(events, func(id string) string { t, _ := a.host.ChapterTitle(id); return t })
	if err != nil {
		return "", false
	}
	switch title.Kind {
	case workspace.AIDraft:
		text := title.Text
		if text == "" {
			text = locales.AppChapterDeleted()
		}
		return locales.SideDraftTitle(text), true
	case workspace.AIRewrite:
		return locales.SideRewriteTitle(title.Text), true
	case workspace.TitleWords:
		return title.Text, true
	default:
		return locales.SideNewTalk(), true
	}
}
