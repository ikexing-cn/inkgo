package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/modules"
	"writer/modules/backup/archive"
	"writer/modules/backup/backuptext"
	"writer/workspace"
)

// Choices stores per-folder backup settings on this machine only.
type Choices map[string]archive.Settings

// Get finds a folder using the host's platform identity rules; frame thread only.
func (v Choices) Get(dir string, same func(string, string) bool) (archive.Settings, bool) {
	for path, s := range v {
		if same(path, dir) {
			return s, true
		}
	}
	return archive.Settings{}, false
}

// Put updates a folder without duplicating equivalent paths; frame thread only.
func (v Choices) Put(dir string, s archive.Settings, same func(string, string) bool) {
	for path := range v {
		if same(path, dir) {
			v[path] = s
			return
		}
	}
	v[dir] = s
}

// State holds activation UI and task state; frame thread only.
type State struct {
	Running                bool
	Done                   chan struct{}
	Policy                 archive.Policy
	Open, Chip, Ask        bool
	Place                  string
	OnClose, Daily, Hourly bool
	List                   []archive.Info
	Listed                 bool
	KeepChoice             string
	Places                 []Place
	workerMu               sync.Mutex
	workerPanic            any
}

// WorkerPanic returns any panic recovered from the last background backup task.
func (s *State) WorkerPanic() any {
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	return s.workerPanic
}

// BackupView owns automatic archive backup state on the frame thread.
type BackupView struct {
	State       State
	generation  uint64
	host        modules.Host
	loadChoices func() Choices
	saveChoices func(Choices)
}

func (a *BackupView) reset(h modules.Host, load func() Choices, save func(Choices)) {
	*a = BackupView{
		generation:  a.generation + 1,
		host:        h,
		loadChoices: load,
		saveChoices: save,
	}
}

// Settings returns this work's local backup configuration.
func (a *BackupView) Settings() (archive.Settings, bool) {
	if a.host == nil || a.host.Store() == nil || a.loadChoices == nil {
		return archive.Settings{}, false
	}
	return a.loadChoices().Get(a.host.Dir(), a.host.SameFolder)
}

// Configure persists this work's local backup settings on the frame thread.
func (a *BackupView) Configure(s archive.Settings) {
	if a.host == nil || a.host.Store() == nil || a.loadChoices == nil || a.saveChoices == nil {
		return
	}
	choices := a.loadChoices()
	if choices == nil {
		choices = Choices{}
	}
	choices.Put(a.host.Dir(), s, a.host.SameFolder)
	a.saveChoices(choices)
}

// Place is a detected local backup destination.
type Place struct {
	Dir  string
	Name func() string
}

// SyncFolders discovers destinations when the dialog opens.
var SyncFolders = func() []Place {
	home, _ := os.UserHomeDir()
	var out []Place
	add := func(name func() string, dir string) {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			out = append(out, Place{Dir: filepath.Join(dir, "写作备份"), Name: name})
		}
	}
	if d := os.Getenv("OneDrive"); d != "" {
		add(func() string { return backuptext.BackupSyncFolder("OneDrive") }, d)
	}
	if ds, _ := filepath.Glob(filepath.Join(home, "Nutstore", "*", "我的坚果云")); len(ds) > 0 {
		add(backuptext.BackupNutstore, ds[0])
	}
	add(func() string { return backuptext.BackupSyncFolder("Dropbox") }, filepath.Join(home, "Dropbox"))
	add(backuptext.BackupICloud, filepath.Join(home, "iCloudDrive"))
	return out
}

func (a *BackupView) askBackup() {
	if a.host == nil || a.host.Store() == nil {
		return
	}
	s, _ := a.Settings()
	if a.State.Policy.Ask(s, time.Now()) {
		a.OpenAsk()
	}
}

// OpenAsk opens the destination question on the frame thread.
func (a *BackupView) OpenAsk() {
	a.State.Ask, a.State.Place = true, ""
	a.State.OnClose, a.State.Daily, a.State.Hourly = true, true, false
	a.State.Places = SyncFolders()
	if len(a.State.Places) > 0 {
		a.State.Place = a.State.Places[0].Dir
	}
}

func (a *BackupView) startBackups(c *ui.Context) {
	s, _ := a.Settings()
	s.Dir, s.OnClose, s.Daily, s.Hourly, s.Later = a.State.Place, a.State.OnClose, a.State.Daily, a.State.Hourly, time.Time{}
	a.Configure(s)
	a.State.Ask, a.State.Listed = false, false
	a.State.Policy.ForgetFailure()
	a.Run(c.Services())
}

func readWork(st *workspace.Store) (archive.Files, error) {
	var fl archive.Files
	err := st.Hold(func(root string) (err error) {
		fl, err = archive.Read(root)
		return err
	})
	return fl, err
}

// Run backs the work up off the view thread, waking sv when finished.
func (a *BackupView) Run(sv ui.Services) {
	s, ok := a.Settings()
	if !ok || s.Dir == "" || a.State.Running {
		return
	}
	a.host.Flush()
	st := a.host.Store()
	root, work := st.Root(), st.Work()
	a.State.Running = true
	done := make(chan struct{})
	a.State.Done = done
	state := &a.State
	a.host.StartJob(sv, func(ctx context.Context) func() {
		var fl archive.Files
		var err error
		// Register close(done) first so panic recovery records workerPanic before Done closes.
		defer close(done)
		defer func() {
			if v := recover(); v != nil {
				state.workerMu.Lock()
				state.workerPanic = v
				state.workerMu.Unlock()
				err = fmt.Errorf("backup worker panic: %v", v)
			}
		}()
		err = ctx.Err()
		if err == nil {
			fl, err = readWork(st)
		}
		if err == nil {
			_, _, err = archive.MakeContext(ctx, fl, s.Dir, work.Name, fl.Meta(work.ID, work.Language), s.Kept(), time.Now())
		}
		return func() {
			if a.State.Done != done {
				return
			}
			a.State.Running = false
			a.State.Done = nil
			if a.host.Store() != nil && a.host.SameFolder(a.host.Store().Root(), root) {
				a.RecordResult(s, err)
			}
		}
	})
}

func (a *BackupView) backupNow() {
	if a.State.Running && a.State.Done != nil {
		<-a.State.Done
		a.State.Running = false
		a.State.Done = nil
	}
	s, ok := a.Settings()
	if !ok || s.Dir == "" || !s.OnClose {
		return
	}
	a.host.Flush()
	st := a.host.Store()
	work := st.Work()
	fl, err := readWork(st)
	if err == nil {
		_, _, err = archive.MakeContext(context.Background(), fl, s.Dir, work.Name, fl.Meta(work.ID, work.Language), s.Kept(), time.Now())
	}
	a.RecordResult(s, err)
}

// RecordResult updates failure state and clears a successful backup's ignore key.
func (a *BackupView) RecordResult(s archive.Settings, err error) {
	a.State.Listed = false
	a.State.Policy.RecordResult(s.Dir, err, time.Now())
	if err != nil {
		return
	}
	a.host.ClearIgnored(pendBackup)
	if cur, ok := a.Settings(); ok {
		cur.Last = time.Now()
		a.Configure(cur)
	}
}

func (a *BackupView) backupDue(c *ui.Context) {
	now := time.Now()
	if a.host == nil || a.host.Store() == nil || a.State.Running {
		return
	}
	s, _ := a.Settings()
	if a.State.Policy.Due(s, a.host.Writing(), now) {
		a.Run(c.Services())
	}
}

const pendBackup = "备份/没成功"

func (a *BackupView) backupPending() (modules.PendingGroup, bool) {
	s, ok := a.Settings()
	if !ok || !a.State.Policy.Failed() {
		return modules.PendingGroup{}, false
	}
	short, _, _ := TroubleText(a.State.Policy.Trouble(s.Dir))
	sub := backuptext.BackupRetryHint()
	if !s.Last.IsZero() {
		sub = backuptext.StatusRetryBackup(kit.When(s.Last, time.Now()))
	}
	it := modules.PendingItem{Key: pendBackup, Text: backuptext.StatusBackupWhy(short), Sub: sub, Open: a.Run}
	return modules.PendingGroup{ID: "backup", Name: backuptext.ModBackup(), Color: a.host.Colors().Amber, Items: []modules.PendingItem{it}}, true
}

func lastSaid(s archive.Settings, now time.Time) string {
	if s.Last.IsZero() {
		return backuptext.BackupNoneYet()
	}
	days := int(now.Sub(s.Last).Hours() / 24)
	if days >= 1 {
		return backuptext.BackupLastDays(days)
	}
	return backuptext.BackupLastAt(kit.When(s.Last, now))
}

// Kept summarizes the latest archive and total copies kept.
func Kept(list []archive.Info, now time.Time, language workspace.Language) string {
	note := backuptext.BackupSummary(kit.Words(list[0].Words, language), list[0].Chapters, len(list))
	if len(list) > 1 {
		note = backuptext.BackupSummaryOldest(note, kit.DayOf(list[len(list)-1].At, now))
	}
	return note
}

func next(s archive.Settings, now time.Time) string {
	switch {
	case s.Hourly:
		return backuptext.BackupAround(s.Last.Add(time.Hour).Format("15:04"))
	case s.OnClose:
		return backuptext.BackupWhenClose()
	case s.Daily:
		return backuptext.BackupNextDay()
	}
	return backuptext.BackupNextManual()
}

func (a *BackupView) backupText() string {
	s, _ := a.Settings()
	switch {
	case a.State.Running:
		return backuptext.BackupBusy()
	case a.State.Policy.Failed():
		return backuptext.BackupFailed()
	case s.Dir == "" || s.Last.IsZero():
		return backuptext.BackupNone()
	default:
		return backuptext.StatusBackupOK()
	}
}

func (a *BackupView) backupLine(c *ui.Context) {
	s, _ := a.Settings()
	if a.host == nil || a.host.Store() == nil {
		return
	}
	pal := a.host.Colors()
	t := pal.Theme
	text, dot := a.backupText(), pal.Faint
	tip := backuptext.StatusBackedUpAt(kit.When(s.Last, time.Now()))
	if !a.State.Running && (a.State.Policy.Failed() || s.Dir == "" || s.Last.IsZero()) {
		dot = pal.Amber
	}
	if a.State.Running || a.State.Policy.Failed() || s.Dir == "" || s.Last.IsZero() {
		tip = text
	}
	b := ui.ButtonBase(c).Row().Height(kit.HControlSm).AlignItems(ui.Center).Gap(6).Shrink(0).Label("备份状态").Tooltip(tip).KeepFocus()
	a.host.SlideEdge(b)
	color := pal.Faint
	if b.Hovered() {
		color = t.Text
	}
	b.Children(func() {
		kit.Dot(c, dot, 6)
		ui.Text(c, text).FontSize(kit.FsNote).TextColor(color).SingleLine()
	})
	if b.Clicked() {
		a.State.Open = !a.State.Open
	}
	kit.Popover(c, b, &a.State.Open, 1, 1, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorTopRight, ui.AnchorBottomRight).Margin(0, 0, 4, 0)
		a.backupCard(c, panel, s)
	})
}

func (a *BackupView) backupChip(c *ui.Context) {
	s, ok := a.Settings()
	if !ok || !a.State.Policy.Failed() || s.Hushed(time.Now()) {
		return
	}
	short, _, _ := TroubleText(a.State.Policy.Trouble(s.Dir))
	pal := a.host.Colors()
	t := pal.Theme
	b := ui.ButtonBase(c).Row().Height(kit.HControlSm).Gap(6).AlignItems(ui.Center).Padding(0, 8).Radius(kit.RControl).Shrink(1).MinWidth(40).
		Background(pal.WarnBg).Border(1, pal.WarnBd).Label("备份提示").Tooltip(backuptext.StatusBackupWarn(short)).KeepFocus()
	if b.Hovered() {
		b.Background(pal.WarnBd.Alpha(0.55))
	}
	b.Children(func() {
		kit.Dot(c, pal.Amber, 6)
		ui.Text(c, backuptext.StatusBackupWarn(short)).FontSize(kit.FsNote).TextColor(t.Warning).SingleLine().Ellipsis("…").Shrink(1)
	})
	if b.Clicked() {
		a.State.Chip = !a.State.Chip
	}
	kit.Popover(c, b, &a.State.Chip, 1, 0, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(4, 0, 0, 0)
		a.backupCard(c, panel, s)
	})
}

func (a *BackupView) backupCard(c *ui.Context, panel ui.Element, s archive.Settings) {
	pal := a.host.Colors()
	t := pal.Theme
	now := time.Now()
	bg := pal.Canvas
	if a.State.Policy.Failed() && c.Theme().Dark {
		bg = pal.Bubble
	}
	pal.Pop.On(panel.MaxWidth(300).Radius(kit.RCard).Padding(12).Gap(8).Background(bg).Border(1, t.Border))
	panel.Children(func() {
		if s.Dir == "" {
			ui.Text(c, backuptext.BackupNone()).FontSize(kit.FsBody).FontWeight(600)
			ui.Text(c, backuptext.BackupLocalOnly()).FontSize(kit.FsNote).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if pal.Primary(c, backuptext.BackupChoose()).Clicked() {
					a.State.Open = false
					a.OpenAsk()
				}
			})
			return
		}
		if a.State.Policy.Failed() && !a.State.Running {
			_, title, body := TroubleText(a.State.Policy.Trouble(s.Dir))
			ui.Text(c, title).FontSize(kit.FsBody).FontWeight(600)
			ui.Text(c, backuptext.BackupFailureDetails(body, lastSaid(s, now))).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				if pal.Ghost(c, backuptext.BackupHushToday(), ui.Color{}).Clicked() {
					s.Hush = now
					a.Configure(s)
					a.State.Open, a.State.Chip = false, false
				}
				if a.host.CanPickFolder() && pal.Secondary(c, backuptext.BackupChangePlace()).Clicked() {
					a.State.Open, a.State.Chip = false, false
					a.pickBackupFolder(c)
				}
				if pal.Primary(c, backuptext.BackupRetry()).Disabled(a.State.Running).Clicked() {
					a.State.Open, a.State.Chip = false, false
					a.Run(c.Services())
				}
			})
			return
		}
		title := backuptext.BackupDone(kit.When(s.Last, now))
		if kit.SameDay(s.Last, now) {
			title = backuptext.BackupDone(s.Last.Local().Format("15:04"))
		}
		if s.Last.IsZero() {
			title = backuptext.BackupNone()
		}
		ui.Text(c, title).FontSize(kit.FsBody).FontWeight(600)
		ui.Column(c).Children(func() {
			ui.Text(c, backuptext.BackupTo(s.Dir)).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
			ui.Text(c, backuptext.BackupNextAt(next(s, now))).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
		})
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			if pal.Secondary(c, backuptext.BackupSettings()).Clicked() {
				a.State.Open = false
				a.host.OpenSettings("backup.settings")
			}
			label := backuptext.BackupRunNow()
			if a.State.Running {
				label = backuptext.BackupBusy()
			}
			if pal.Primary(c, label).Label("立即备份").Disabled(a.State.Running).Clicked() {
				a.Run(c.Services())
			}
		})
	})
}

func (a *BackupView) pickBackupFolder(c *ui.Context) {
	sv := c.Services()
	generation := a.generation
	a.host.PickInto(c, backuptext.DialogOsBackupFolder(), func(path string) {
		if generation != a.generation {
			return
		}
		if a.State.Ask {
			a.State.Place = path
			return
		}
		s, _ := a.Settings()
		s.Dir = path
		a.Configure(s)
		a.State.Policy.ForgetFailure()
		a.State.Listed = false
		a.Run(sv)
	})
}

func (a *BackupView) askView(c *ui.Context) {
	pal := a.host.Colors()
	t := pal.Theme
	open := a.State.Ask
	pal.Modal(c, &a.State.Ask, func() {
		ui.Column(c).Width(kit.DialogSmall).Padding(kit.DialogPad).Gap(16).Children(func() {
			pal.DialogHead(c, backuptext.BackupDialogTitle(), backuptext.BackupDialogAbout())
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				places := a.State.Places
				own := true
				for _, p := range places {
					if p.Dir == a.State.Place {
						own = false
					}
					a.placeRow(c, p.Name(), backuptext.BackupDetected(p.Dir), p.Dir == a.State.Place, func() { a.State.Place = p.Dir })
				}
				if a.host.CanPickFolder() {
					sub := backuptext.BackupOtherFolderNote()
					if own && a.State.Place != "" {
						sub = a.State.Place
					}
					a.placeRow(c, backuptext.BackupOtherFolder(), sub, own && a.State.Place != "", func() { a.pickBackupFolder(c) })
				}
			})
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, backuptext.BackupTiming()).FontSize(kit.FsNote).TextColor(t.TextMuted)
				ui.Column(c).Gap(8).Children(func() {
					for _, o := range whenChoices(&a.State.OnClose, &a.State.Daily, &a.State.Hourly) {
						ui.Checkbox(c, o.on, o.label)
					}
				})
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if pal.Ghost(c, backuptext.BackupLater(), ui.Color{}).Clicked() {
					a.State.Ask = false
				}
				ui.Spacer(c)
				if pal.Primary(c, backuptext.BackupStart()).Disabled(a.State.Place == "").Clicked() {
					a.startBackups(c)
				}
			})
		})
	})
	if open && !a.State.Ask {
		if s, _ := a.Settings(); s.Dir == "" {
			s.Later = time.Now()
			a.Configure(s)
		}
	}
}

func (a *BackupView) placeRow(c *ui.Context, label, sub string, on bool, pick func()) {
	pal := a.host.Colors()
	t := pal.Theme
	bd, ring := t.Border, pal.Faint
	if on {
		bd, ring = pal.Ink, pal.Ink
	}
	b := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Start).Gap(10).Padding(10, 12).Radius(kit.RControl).Border(1, bd).Label(label)
	if b.Hovered() && !on {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Box(c).Size(14, 14).Margin(4, 0, 0, 0).Radius(kit.RRound).Border(1.5, ring).Center().Shrink(0).Children(func() {
			if on {
				kit.Dot(c, pal.Ink, 6)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, label).FontSize(kit.FsBody).LineHeight(kit.LhBody)
			if sub != "" {
				ui.Text(c, sub).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody).SingleLine().Ellipsis("…")
			}
		})
	})
	if b.Clicked() {
		pick()
	}
}

type whenChoice struct {
	label string
	on    *bool
}

func whenChoices(onClose, daily, hourly *bool) []whenChoice {
	return []whenChoice{{backuptext.BackupWhenClose(), onClose}, {backuptext.BackupTickDaily(), daily}, {backuptext.BackupTickHourly(), hourly}}
}

func (a *BackupView) backups(s archive.Settings) []archive.Info {
	if !a.State.Listed {
		a.State.List, _ = archive.List(s.Dir, a.host.Store().Work().ID)
		a.State.Listed = true
	}
	return a.State.List
}

func size(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", max(1, (n+512)>>10))
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<20)), ".0") + " MB"
}

var keepChoices = []int{10, 30, 90}

func (a *BackupView) backupSettingsView(c *ui.Context) {
	pal := a.host.Colors()
	t := pal.Theme
	s, _ := a.Settings()
	now := time.Now()
	if s.Dir == "" {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(14, 16).Radius(kit.RCard).Border(1, pal.Line).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, backuptext.BackupNone()).FontSize(kit.FsGroup).FontWeight(600)
				ui.Text(c, backuptext.BackupLocalOnly()).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
			})
			if pal.Primary(c, backuptext.BackupChoose()).Clicked() {
				a.OpenAsk()
			}
		})
		return
	}
	list := a.backups(s)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(14, 16).Radius(kit.RCard).Border(1, pal.Line).Children(func() {
		again := backuptext.BackupRunNow()
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			title, note := backuptext.BackupDone(kit.When(s.Last, now)), ""
			if len(list) > 0 {
				note = Kept(list, now, a.host.Store().Work().Language)
			}
			switch {
			case a.State.Running:
				title = backuptext.BackupBusy()
			case a.State.Policy.Failed():
				short, _, why := TroubleText(a.State.Policy.Trouble(s.Dir))
				title, note, again = backuptext.BackupFailed(), backuptext.BackupFailNote(short, why), backuptext.BackupRetry()
			case s.Last.IsZero():
				title = backuptext.BackupNone()
			}
			ui.Text(c, title).FontSize(kit.FsGroup).FontWeight(600)
			if note != "" {
				ui.Text(c, note).FontSize(kit.FsNote).TextColor(t.TextMuted).LineHeight(kit.LhBody)
			}
		})
		if pal.Primary(c, again).Label("立即备份").Disabled(a.State.Running).Clicked() {
			a.Run(c.Services())
		}
	})
	prefsRow(c, backuptext.BackupDestLabel(), func() {
		ui.Text(c, s.Dir).FontSize(kit.FsBody).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
		if a.host.CanPickFolder() && pal.Secondary(c, backuptext.BackupChange()).Clicked() {
			a.pickBackupFolder(c)
		}
	})
	prefsRow(c, backuptext.BackupTiming(), func() {
		ui.Column(c).Gap(8).Children(func() {
			on := []bool{s.OnClose, s.Daily, s.Hourly}
			for _, o := range whenChoices(&on[0], &on[1], &on[2]) {
				if ui.Checkbox(c, o.on, o.label).Changed() {
					s.OnClose, s.Daily, s.Hourly = on[0], on[1], on[2]
					a.Configure(s)
				}
			}
		})
	})
	prefsRow(c, backuptext.BackupKeep(), func() {
		keeps := keepChoices
		if !slices.Contains(keeps, s.Kept()) {
			keeps = append(slices.Clone(keeps), s.Kept())
			slices.Sort(keeps)
		}
		counts := make([]string, len(keeps))
		for i, k := range keeps {
			counts[i] = strconv.Itoa(k)
		}
		a.State.KeepChoice = strconv.Itoa(s.Kept())
		keepName := func(n string) string {
			k, _ := strconv.Atoi(n)
			switch k {
			case 10:
				return backuptext.BackupKeep10()
			case 30:
				return backuptext.BackupKeep30()
			case 90:
				return backuptext.BackupKeep90()
			}
			return backuptext.BackupKeepCount(k)
		}
		if pal.SelectNamedSize(c, &a.State.KeepChoice, counts, keepName, kit.FsBody).Label("保留份数").Width(140).Changed() {
			s.Keep, _ = strconv.Atoi(a.State.KeepChoice)
			a.Configure(s)
		}
		if len(list) > 0 {
			var all int64
			for _, b := range list {
				all += b.Size
			}
			ui.Text(c, backuptext.BackupSizes(size(list[0].Size), size(all))).FontSize(kit.FsNote).TextColor(t.TextMuted)
		}
	})
}

func prefsRow(c *ui.Context, label string, fn func()) {
	ui.Row(c).FillWidth().MinHeight(kit.HControl).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(kit.FsBody).FontWeight(500).Width(120).Shrink(0)
		fn()
	})
}
