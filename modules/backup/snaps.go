package backup

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/modules"
	"writer/modules/backup/backuptext"
	"writer/modules/backup/textdiff"
	"writer/workspace"
)

// SnapsView owns chapter snapshot dialog state on the frame thread.
type SnapsView struct {
	host      modules.Host
	SnapsOpen bool
	Snaps     []workspace.Snapshot
	Snap      string
	SnapText  string
	Compare   bool
	SnapShown snapView
}

func (a *SnapsView) reset(h modules.Host) {
	*a = SnapsView{host: h}
}

func (a *SnapsView) editor() *editor.Editor { _, ed, _ := a.host.Chapter(); return ed }
func (a *SnapsView) node() string           { id, _, _ := a.host.Selected(); return id }
func (a *SnapsView) lost() bool             { _, b, _ := a.host.Selected(); return b }
func (a *SnapsView) paused() bool {
	_, _, b := a.host.Selected()
	return b || a.host.ChapterExternal()
}
func (a *SnapsView) title() string { s, _ := a.host.ChapterTitle(a.node()); return s }
func (a *SnapsView) aiOn() bool    { return a.host != nil && a.host.AI() != nil }

// Reason returns the localized snapshot reason on the frame thread.
func (a *SnapsView) Reason(s string) string { return a.snapReason(s) }

var snapReasons = map[string]func() string{
	workspace.SnapOpen:     backuptext.SnapKindOpening,
	workspace.SnapInterval: backuptext.SnapKindWriting,
	workspace.SnapRestore:  backuptext.SnapKindRestore,
	workspace.SnapExternal: backuptext.SnapKindOutside,
	workspace.SnapAI:       backuptext.SnapKindAI,
	workspace.SnapReplace:  backuptext.SnapKindSwap,
}

func (a *SnapsView) snapReason(reason string) string {
	if reason == workspace.SnapAI && !a.aiOn() {
		return backuptext.SnapKindEdit()
	}
	if label := snapReasons[reason]; label != nil {
		return label()
	}
	return ""
}

// OpenSnapshots opens the snapshot comparison dialog for the selected chapter.
func (a *SnapsView) OpenSnapshots() {
	a.host.Notices().Warn(a.host.SaveText())
	snaps, err := a.host.Store().Snapshots(a.node())
	if err != nil {
		a.host.Notices().Warn(err)
		return
	}
	a.Snaps, a.SnapsOpen, a.Compare = snaps, true, false
	a.Snap, a.SnapText = "", ""
	if len(snaps) > 0 {
		a.pickSnapshot(snaps[0].Name)
	}
}

func (a *SnapsView) pickSnapshot(name string) {
	text, err := a.host.Store().SnapshotText(a.node(), name)
	if err != nil {
		a.host.Notices().Warn(err)
		return
	}
	a.Snap, a.SnapText = name, text
}

type snapView struct {
	key   [5]any
	Same  bool
	Paras [][]ui.Span
	Long  bool
	List  ui.ListState
}

const snapWhole, snapWholeParas = 90_000, 1000

func (a *SnapsView) snapView() *snapView {
	t := a.host.Colors().Theme
	v := &a.SnapShown
	key := [5]any{a.Snap, a.Compare, a.editor(), a.editor().Doc.Version(), [2]ui.Color{t.Danger, t.Success}}
	if v.key == key {
		return v
	}
	now := a.editor().Doc.String()
	*v = snapView{key: key, Same: a.Snap != "" && a.SnapText == now}
	if a.Snap == "" {
		return v
	}
	pieces := []textdiff.Piece{{Kind: textdiff.Same, Text: a.SnapText}}
	if a.Compare {
		pieces = textdiff.Compare(a.SnapText, now)
	}
	size := 0
	for _, p := range pieces {
		size += len(p.Text)
	}
	paras := textdiff.Paragraphs(pieces)
	v.Long = size > snapWhole || len(paras) > snapWholeParas
	for _, para := range paras {
		spans := make([]ui.Span, len(para))
		for i, p := range para {
			switch p.Kind {
			case textdiff.Removed:
				spans[i] = ui.Span{Text: p.Text, Color: t.Danger, Strikethrough: true, Background: t.Danger.Alpha(0.12)}
			case textdiff.Added:
				spans[i] = ui.Span{Text: p.Text, Color: t.Success, Background: t.Success.Alpha(0.12)}
			default:
				spans[i] = ui.Span{Text: p.Text}
			}
		}
		v.Paras = append(v.Paras, spans)
	}
	return v
}

func (a *SnapsView) snapshots(c *ui.Context) {
	pal := a.host.Colors()
	t := pal.Theme
	pal.Modal(c, &a.SnapsOpen, func() {
		shown := a.snapView()
		same := shown.Same
		ui.Column(c).Width(kit.DialogWide).Height(kit.DialogTall).Padding(kit.DialogPad).Gap(16).Children(func() {
			ai := ""
			if a.aiOn() {
				ai = backuptext.SnapAboutAI()
			}
			pal.DialogHead(c, backuptext.SnapTitle(a.title()), backuptext.SnapAbout(ai))
			if len(a.Snaps) == 0 {
				ui.Box(c).FillWidth().Padding(20, 10).Children(func() {
					ui.Text(c, backuptext.SnapNone()).FontSize(kit.FsBody)
				})
			} else {
				ui.Row(c).FillWidth().Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
					ui.Scroll(c.Key("snaps")).Width(200).FillHeight().Shrink(0).Children(func() {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							for _, sn := range a.Snaps {
								on := sn.Name == a.Snap
								at := kit.When(sn.At, time.Now())
								b := ui.ButtonBase(c.Key("s-"+sn.Name)).Column().FillWidth().AlignItems(ui.Start).Gap(2).Padding(8, 10).Radius(kit.RControl).Label("快照-" + at)
								if on {
									b.Background(t.SurfacePressed)
								} else if b.Hovered() {
									b.Background(t.SurfaceHover)
								}
								b.Children(func() {
									ui.Text(c, at).FontSize(kit.FsControl)
									ui.Text(c, backuptext.SnapRowInfo(a.snapReason(sn.Reason), sn.Count, a.host.Store().Work().Language.Unit())).FontSize(kit.FsNote).TextColor(t.TextMuted)
								})
								if b.Clicked() {
									a.pickSnapshot(sn.Name)
								}
							}
						})
					})
					ui.Column(c).Grow(1).Shrink(1).FillHeight().Gap(10).Children(func() {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Checkbox(c, &a.Compare, backuptext.SnapCompare())
							if same {
								ui.Text(c, backuptext.SnapSame()).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).Shrink(1)
							} else if a.Compare {
								ui.Text(c, backuptext.SnapDiffHint()).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).Shrink(1)
							}
						})
						if i := slices.IndexFunc(a.Snaps, func(s workspace.Snapshot) bool { return s.Name == a.Snap }); i >= 0 && a.aiOn() {
							switch sn := a.Snaps[i]; {
							case len(sn.Talks) > 0:
								a.talkRecord(c, sn.Sources)
							case sn.AI != nil:
								a.aiRecord(c, sn.AI)
							}
						}
						para := func(i int) {
							switch spans := shown.Paras[i]; {
							case len(spans) == 0:
								ui.Text(c, "").FontSize(kit.FsRead).LineHeight(kit.LhRead).FillWidth()
							case len(spans) == 1 && spans[0] == (ui.Span{Text: spans[0].Text}):
								ui.Text(c, spans[0].Text).FontSize(kit.FsRead).LineHeight(kit.LhRead).FillWidth()
							default:
								ui.RichText(c, spans...).FontSize(kit.FsRead).LineHeight(kit.LhRead).FillWidth()
							}
						}
						if shown.Long {
							ui.Box(c).FillWidth().Grow(1).Background(pal.Canvas).Border(1, pal.Line).Radius(kit.RControl).Selectable().Children(func() {
								ui.List(c, &shown.List, len(shown.Paras), para).Fill().Padding(12, 16)
							})
						} else {
							ui.Scroll(c.Key("Snap-text")).FillWidth().Grow(1).Background(pal.Canvas).Border(1, pal.Line).Radius(kit.RControl).Children(func() {
								ui.Column(c).FillWidth().Padding(12, 16).Selectable().Children(func() {
									for i := range shown.Paras {
										para(i)
									}
								})
							})
						}
					})
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if pal.Secondary(c, locales.CommonClose()).Clicked() {
					a.SnapsOpen = false
				}
				if pal.Primary(c, backuptext.SnapRestore()).Disabled(a.Snap == "" || same || a.lost() || a.paused()).Clicked() {
					a.restoreSnapshot()
				}
			})
		})
	})
}

func (a *SnapsView) restoreSnapshot() {
	i := slices.IndexFunc(a.Snaps, func(s workspace.Snapshot) bool { return s.Name == a.Snap })
	if i < 0 {
		return
	}
	if err := a.host.RestoreSnapshot(a.Snaps[i], a.SnapText); err != nil {
		a.host.Notices().Warn(err)
		return
	}
	a.SnapsOpen = false
	a.host.Notices().Did(backuptext.SnapRestored(kit.When(a.Snaps[i].At, time.Now())))
}
