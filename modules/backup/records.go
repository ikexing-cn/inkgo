package backup

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
	"writer/modules/backup/backuptext"
	"writer/workspace"
)

func (a *SnapsView) aiRecord(c *ui.Context, r *workspace.AIRecord) {
	t := a.host.Colors().Theme
	op := map[string]string{workspace.AIDraft: backuptext.DraftFromOutline(), workspace.AIRewrite: locales.SettingsFeatureRewrite()}[r.Op]
	ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(kit.RControl).Border(1, t.Border).Children(func() {
		label := ""
		if ai := a.host.AI(); ai != nil {
			label = ai.ModelLabel(*r)
		}
		line := op + " · " + label
		if r.Instruction != "" {
			line += " · " + r.Instruction
		}
		ui.Text(c, line).FontSize(kit.FsNote).FontWeight(600).FillWidth()
		shown := append([]string{backuptext.RecordsLoreCount(len(r.Setting))}, r.Shown...)
		ui.Text(c, backuptext.DraftReferenced(strings.Join(shown, locales.DraftListSep()))).FontSize(kit.FsNote).TextColor(t.TextMuted).FillWidth().LineHeight(kit.LhBody)
		if len(r.Omitted) > 0 {
			ui.Text(c, backuptext.DraftOmittedLore(len(r.Omitted))).FontSize(kit.FsNote).TextColor(t.Warning)
		}
	})
}

func (a *SnapsView) talkRecord(c *ui.Context, sources []workspace.SnapshotSource) {
	t := a.host.Colors().Theme
	var b strings.Builder
	for _, source := range sources {
		b.WriteString(backuptext.SnapAITalk(sourceTitle(source.Title)))
	}
	ui.Column(c).FillWidth().Padding(10, 12).Radius(kit.RControl).Border(1, t.Border).Children(func() {
		ui.Text(c, backuptext.SnapAIFrom(b.String())).FontSize(kit.FsNote).FontWeight(600).FillWidth()
	})
}

func sourceTitle(title workspace.ConversationTitle) string {
	switch title.Kind {
	case workspace.AIDraft:
		text := title.Text
		if text == "" {
			text = locales.AppChapterDeleted()
		}
		return locales.SideDraftTitle(text)
	case workspace.AIRewrite:
		return locales.SideRewriteTitle(title.Text)
	case workspace.TitleWords:
		return title.Text
	default:
		return locales.SideNewTalk()
	}
}
