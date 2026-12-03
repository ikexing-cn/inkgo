package extras

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/internal/atomicfile"
	"writer/locales"
	"writer/modules"
	"writer/modules/extras/extrastext"
)

// GoalPage owns the daily word counter and its footer popover for one book session.
type GoalPage struct {
	host    modules.Host
	Counter Counter
	Text    string
	Open    bool
}

func (a *GoalPage) reset(h modules.Host) {
	*a = GoalPage{host: h}
}

func (a *GoalPage) total() int {
	n := 0
	for _, k := range a.host.Content().Counts() {
		n += k
	}
	return n
}

func (a *GoalPage) unit() string { return a.host.Store().Work().Language.Unit() }

func (a *GoalPage) path() (string, error) {
	dir, err := a.host.Store().LocalExtDir("goal")
	return filepath.Join(dir, "counter.json"), err
}

func (a *GoalPage) load() error {
	path, err := a.path()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &a.Counter); err != nil {
		return err
	}
	if a.Counter.Goal > 0 {
		a.Text = strconv.Itoa(a.Counter.Goal)
	}
	return nil
}

func (a *GoalPage) persist() {
	path, err := a.path()
	if err == nil {
		err = a.Counter.save(path)
	}
	if err != nil && a.host != nil {
		a.host.Notices().SetError(err)
	}
}

func (c Counter) save(path string) error {
	b, err := json.Marshal(c)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0755)
	}
	if err == nil {
		err = atomicfile.Write(path, b, 0644)
	}
	return err
}

func (a *GoalPage) rollAndPersist() {
	if a.host != nil && a.host.Store() != nil && a.Counter.Day != "" && a.RollDay(time.Now()) {
		a.persist()
	}
}

// Today returns today's word delta without rolling an unread book.
func (a *GoalPage) Today(now time.Time) int {
	if a.host == nil || a.host.Content() == nil || a.host.Content().Counts() == nil {
		return 0
	}
	return a.Counter.Today(a.total(), now)
}

// LastDays returns daily changes ending today.
func (a *GoalPage) LastDays(now time.Time, n int) []int {
	days := a.Counter.LastDays(a.total(), now, n)
	if a.host.Content().Counts() == nil {
		days[n-1] = 0
	}
	return days
}

// SetGoal updates and persists a valid daily goal.
func (a *GoalPage) SetGoal(text string) {
	if a.Counter.SetGoal(text) {
		a.persist()
	}
}

// RollDay rolls the baseline when book counts are loaded.
func (a *GoalPage) RollDay(now time.Time) bool {
	if a.host == nil || a.host.Content() == nil || a.host.Content().Counts() == nil {
		return false
	}
	return a.Counter.Roll(a.total(), now)
}

func (a *GoalPage) lastWeek(c *ui.Context) {
	now := time.Now()
	days := a.LastDays(now, 7)
	pal := a.host.Colors()
	ui.Text(c, extrastext.StatusLast7()).FontSize(kit.FsSmall).TextColor(pal.Faint).Padding(6, 10, 2, 10)
	for i := len(days) - 1; i >= 0; i-- {
		day, k := now.AddDate(0, 0, i-len(days)+1), days[i]
		got := locales.StatusWords(0, a.unit())
		if k != 0 {
			got = extrastext.StatusSignedWords(k, kit.Signed(k), a.unit())
		}
		ui.Row(c.Key(i)).FillWidth().Padding(4, 10).Label(extrastext.StatusDayWritten(kit.DayOf(day, now), k, a.unit())).Children(func() {
			ui.Text(c, kit.DayOf(day, now)).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).Grow(1)
			ui.Text(c, got).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted)
		})
	}
}

func (a *GoalPage) suffix(book string) (string, string) {
	if a.RollDay(time.Now()) {
		a.persist()
	}
	today := ""
	k := a.Today(time.Now())
	tip := extrastext.StatusCountTip(book, k, kit.Signed(k), a.unit())
	if a.Counter.Goal > 0 {
		today = extrastext.StatusTodayGoal(k, a.Counter.Goal)
		tip = extrastext.StatusCountGoalTip(book, k, kit.Signed(k), a.Counter.Goal, a.unit())
	}
	return today, tip
}

func (a *GoalPage) popover(c *ui.Context, counts ui.Element, clicked bool) {
	pal := a.host.Colors()
	t := pal.Theme
	if clicked {
		a.Open = !a.Open
	}
	kit.Popover(c, counts, &a.Open, 1, 1, func(panel ui.Element) {
		panel.AttachTo(counts, ui.AnchorTopRight, ui.AnchorBottomRight).Margin(0, 0, 4, 0).Width(250).Radius(kit.RCard).Padding(8).Gap(2).
			Background(pal.Raised).Border(1, t.Border)
		pal.Pop.On(panel)
		a.lastWeek(c)
		ui.Box(c).FillWidth().Height(1).Margin(4, 0).Background(pal.Line).Shrink(0)
		ui.Column(c).FillWidth().Gap(6).Padding(4, 6).Children(func() {
			ui.Text(c, extrastext.StatusDailyGoal()).FontSize(kit.FsNote).TextColor(t.TextMuted)
			in := ui.TextInput(c, &a.Text).Label(extrastext.StatusGoalLabel(a.unit())).Placeholder(extrastext.StatusGoalHint()).FillWidth().AutoFocus()
			if in.Changed() {
				a.SetGoal(a.Text)
			}
			if in.Submitted() {
				a.Open = false
			}
		})
		note, ink := extrastext.StatusGoalNote(a.unit()), t.TextMuted
		if _, ok := CountOrNone(a.Text); !ok {
			note, ink = extrastext.StatusGoalError(), t.Danger
		}
		ui.Text(c, note).FontSize(kit.FsNote).TextColor(ink).LineHeight(kit.LhBody).FillWidth().Padding(0, 6, 4, 6)
	})
}
