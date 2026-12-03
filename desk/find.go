package desk

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/locales"
	"writer/workspace"
)

type findBookHit struct {
	ID, Title string
	Count     int
	Matches   []findBookMatch
}

type findBookMatch struct {
	Start, End int
	Snippet    string
}

type findBookRow struct{ Chapter, Match int }

type findView struct {
	Finding   bool
	FindAgain bool // the caret goes to the find box, its words selected
	Query     string
	With      string
	Current   int
	Wide      bool // Finding in the whole book
	Sure      bool // asking before replacing through the book
	Texts     map[string]string
	Hits      []findBookHit
	hitRows   []findBookRow
	hitTotal  int
	hitList   ui.ListState
	HitsFor   [3]any // the Query, chapter and edit the Hits were found for

	// Test hooks for isolating safety signals without covering modals.
	lostGate, pausedGate, externalGate bool
}

var cmdFind = &command{
	label:   locales.CmdFind,
	key:     ui.KeyF,
	mods:    modCmd,
	onMac:   true,
	macKey:  ui.KeyF,
	macMods: ui.Super,
	page:    pageAny,
	by:      byDesk,
	can: func(a *App) bool {
		_, ed, ok := (appHost{a}).Chapter()
		return ok && !ed.ReadOnly() && !a.write.cur().lost && a.write.cur().external == nil
	},
	when: func(a *App) bool {
		_, ed, ok := (appHost{a}).Chapter()
		return ok && !ed.ReadOnly() && !a.write.cur().lost && a.write.cur().external == nil
	},
	run: func(a *App) {
		if a.page == pageWrite {
			a.openFind()
		}
	},
}

func (a *App) findEditor() *editor.Editor { return a.write.cur().ed }
func (a *App) findLost() bool             { return a.write.cur().lost || a.find.lostGate }
func (a *App) findPaused() bool {
	return len(a.write.closing) > 0 || a.write.cur().external != nil || a.find.pausedGate || a.find.externalGate
}

// openFind shows the find bar, or puts the caret back in it, its words
// selected to be typed over.
func (a *App) openFind() {
	ed := a.findEditor()
	if ed == nil {
		return
	}
	w := &a.find
	if s, e := ed.Selection(); s != e {
		if q := ed.Doc.Slice(s, e); !strings.Contains(q, "\n") {
			w.Query, w.Current = q, 0
			for i, f := range ed.Doc.Find(q) {
				if f[0] == s {
					w.Current = i
				}
			}
		}
	}
	w.Finding, w.FindAgain = true, true
}

// closeFindBar puts the find bar away and clears its editor decorations.
func (a *App) closeFindBar() {
	w := &a.find
	w.Finding, w.Wide, w.Texts, w.Sure = false, false, nil, false
	if ed := a.findEditor(); ed != nil {
		ed.SetDecorations("find", nil)
	}
}

func (a *App) findEscape() bool {
	if !a.find.Finding {
		return false
	}
	a.closeFindBar()
	if ed := a.findEditor(); ed != nil {
		ed.Focus()
	}
	return true
}

func (a *App) findHideSelection() bool {
	ed := a.findEditor()
	return a.find.Finding && ed != nil && !ed.Focused()
}

func (a *App) findTool(c *ui.Context) {
	col := ui.Color{}
	if a.find.Finding {
		col = a.pal.Ink
	}
	_, ed, ok := (appHost{a}).Chapter()
	busy := ok && (ed.ReadOnly() || a.write.cur().lost || a.write.cur().external != nil)
	key := "Ctrl+F"
	if runtime.GOOS == "darwin" {
		key = "⌘F"
	}
	if kit.IconButton(c, kit.IcSearch, locales.CmdFind(), col).Tooltip(locales.TabFindTip(key)).Disabled(!ok || busy).KeepFocus().Clicked() {
		if a.find.Finding {
			a.closeFindBar()
		} else {
			a.openFind()
		}
	}
}

func (a *App) findBar(c *ui.Context) {
	t := a.pal.Theme
	w := &a.find
	ed := a.findEditor()
	if w.Wide {
		a.refreshBookHits()
	}
	found := ed.Doc.Find(w.Query)
	if w.Current >= len(found) {
		w.Current = 0
	}
	var decos []editor.Decoration
	if len(found) > 0 {
		decos = make([]editor.Decoration, len(found))
		for i, f := range found {
			var color ui.Color
			if i == w.Current {
				color = ui.RGB(240, 190, 40).Alpha(0.55)
			}
			decos[i] = editor.Decoration{
				ID:        fmt.Sprintf("find-%d", i),
				Start:     f[0],
				End:       f[1],
				Style:     editor.DecoHighlight,
				Color:     color,
				Layer:     10,
				Exclusive: true,
			}
		}
	}
	ed.SetDecorations("find", decos)
	show := func() {
		if len(found) > 0 {
			ed.Select(found[w.Current][0], found[w.Current][1])
		}
	}
	bar := ui.Column(c).FillWidth().Padding(8, 24).Gap(6).Shrink(0).Background(a.pal.Canvas)
	none := len(found) == 0
	replaceOne := func() {
		if none {
			return
		}
		ed.Replace(found[w.Current][0], found[w.Current][1], w.With)
		if next := ed.Doc.Find(w.Query); len(next) > 0 {
			if w.Current >= len(next) {
				w.Current = 0
			}
			ed.Select(next[w.Current][0], next[w.Current][1])
		}
	}
	input := func(value *string, label string, search bool) ui.Element {
		box := ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Height(kit.HControl).Gap(8).Padding(0, 10).AlignItems(ui.Center).Radius(kit.RControl).Background(a.pal.Canvas).Border(1, t.Border)
		if box.FocusWithin() {
			box.Border(1, a.pal.Ink)
		}
		var field ui.Element
		box.Children(func() {
			if search {
				kit.Glyph(c, kit.IcSearch, kit.IconSm, a.pal.Faint).Label("find-query-icon")
			}
			field = ui.TextInputBase(c, value).Label(label).Placeholder(label).Grow(1).Shrink(1).MinWidth(0).FontSize(kit.FsBody).PlaceholderColor(a.pal.Faint)
		})
		return field
	}
	queryInput := func() {
		q := input(&w.Query, locales.FindBox(), true).AutoFocus()
		if q.Changed() {
			w.Current = 0
		}
		if w.FindAgain {
			q.Focus().SetTextSelection(0, utf8.RuneCountInString(w.Query))
			w.FindAgain = false
		}
		if q.Submitted() && !none {
			w.Current = (w.Current + 1) % len(found)
			show()
		}
	}
	withInput := func() {
		if input(&w.With, locales.FindReplaceWith(), false).Submitted() && !a.findLost() && !a.findPaused() {
			replaceOne()
		}
	}
	count := func() {
		text := ""
		if w.Query != "" {
			switch {
			case w.Wide && w.hitTotal > 0:
				text = locales.FindBookCount(len(w.Hits), w.hitTotal)
			case w.Wide:
				text = locales.FindNoneBook()
			case none:
				text = locales.FindNone()
			default:
				text = fmt.Sprintf("%d / %d", w.Current+1, len(found))
			}
		}
		ui.Row(c).MinWidth(64).Shrink(0).Justify(ui.End).Label("find-count").Children(func() {
			ui.Text(c, text).FontSize(kit.FsNote).TextColor(t.TextMuted).SingleLine()
		})
	}
	move := func() {
		if kit.IconButton(c, kit.IcChevronUp, locales.FindPrev(), ui.Color{}).Clicked() && !none {
			w.Current = (w.Current + len(found) - 1) % len(found)
			show()
		}
		if kit.IconButton(c, kit.IcChevronDown, locales.FindNext(), ui.Color{}).Clicked() && !none {
			w.Current = (w.Current + 1) % len(found)
			show()
		}
	}
	replace := func() {
		if w.Wide {
			if a.pal.Secondary(c, locales.FindReplaceBook()).KeepFocus().Disabled(w.hitTotal == 0 || a.findLost() || a.findPaused()).Clicked() {
				w.Sure = true
			}
			return
		}
		if a.pal.Secondary(c, locales.FindReplace()).Disabled(none || a.findLost()).Clicked() {
			replaceOne()
		}
		if a.pal.Secondary(c, locales.FindReplaceAll()).Disabled(none || a.findLost()).Clicked() {
			n := ed.ReplaceAll(w.Query, w.With)
			a.status.Did(locales.FindReplaced(n))
		}
	}
	wideBtn := func() {
		if a.pal.Chip(c, locales.FindBook(), w.Wide).Tooltip(locales.FindAllTip()).Clicked() {
			w.Wide, w.Texts, w.Sure, w.Current = !w.Wide, nil, false, 0
		}
	}
	closer := func() {
		if kit.IconButton(c, kit.IcX, locales.FindClose(), ui.Color{}).Clicked() {
			a.closeFindBar()
		}
	}
	line := func(fn func()) { ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(fn) }
	bar.Children(func() {
		line(func() {
			queryInput()
			count()
			if !w.Wide {
				move()
			}
			wideBtn()
			closer()
		})
		line(func() { withInput(); replace() })
		if w.Wide {
			a.bookResults(c)
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(a.pal.Line).Shrink(0)
}

// ReviewReplacement opens whole-book replacement for review without changing prose.
func (a *App) ReviewReplacement(old, new string) {
	id := a.write.node
	if a.findEditor() == nil && a.book != nil {
		if _, ok := a.book.Tree().Node(id); !ok {
			id = ""
			a.book.Tree().Walk(func(n *workspace.Node, _ int) {
				if id == "" && !n.Folder {
					id = n.ID
				}
			})
		}
	}
	if id == "" {
		return
	}
	(appHost{a}).OpenWriting(id)
	if a.findEditor() == nil {
		return
	}
	a.openFind()
	w := &a.find
	w.Query, w.With, w.Wide, w.Sure = old, new, true, false
	w.Texts, w.HitsFor = nil, [3]any{}
}

func (a *App) bookHits(q string) []findBookHit {
	w := &a.find
	if q == "" || a.Store == nil || a.book == nil {
		return nil
	}
	if w.Texts == nil {
		texts, err := a.Store.Texts()
		if a.status.Warn(err); texts == nil {
			texts = map[string]string{}
		}
		w.Texts = texts
	}
	if ed := a.findEditor(); ed != nil {
		w.Texts[a.write.node] = ed.Doc.String()
	}
	var hits []findBookHit
	a.book.Tree().Walk(func(n *workspace.Node, _ int) {
		if n.Folder {
			return
		}
		text, ok := w.Texts[n.ID]
		if !ok {
			ch, err := a.Store.ReadChapter(n.ID)
			if err != nil {
				return
			}
			text = ch.Text
			w.Texts[n.ID] = text
		}
		if k := strings.Count(text, q); k > 0 {
			h := findBookHit{ID: n.ID, Title: n.Title, Count: k}
			offset, runes := 0, 0
			chars := []rune(text)
			queryLen := utf8.RuneCountInString(q)
			for {
				at := strings.Index(text[offset:], q)
				if at < 0 {
					break
				}
				at += offset
				runes += utf8.RuneCountInString(text[offset:at])
				left := runes
				for left > 0 && runes-left < 6 && chars[left-1] != '\n' {
					left--
				}
				prefix := ""
				if left > 0 && chars[left-1] != '\n' {
					prefix = "…"
				}
				right := runes + queryLen
				for right < len(chars) && right-runes-queryLen < 14 && chars[right] != '\n' {
					right++
				}
				h.Matches = append(h.Matches, findBookMatch{runes, runes + queryLen, prefix + string(chars[left:right])})
				offset = at + len(q)
				runes += utf8.RuneCountInString(q)
			}
			hits = append(hits, h)
		}
	})
	return hits
}

func (a *App) refreshBookHits() {
	w := &a.find
	key := [3]any{w.Query, a.write.node, -1}
	if ed := a.findEditor(); ed != nil {
		key[2] = ed.Doc.Version()
	}
	if w.Texts != nil && key == w.HitsFor {
		return
	}
	w.Hits, w.HitsFor = a.bookHits(w.Query), key
	w.hitRows, w.hitTotal = nil, 0
	w.hitList = ui.ListState{}
	for i, h := range w.Hits {
		w.hitRows = append(w.hitRows, findBookRow{i, -1})
		w.hitTotal += h.Count
		for j := range h.Matches {
			w.hitRows = append(w.hitRows, findBookRow{i, j})
		}
	}
}

func (a *App) bookResults(c *ui.Context) {
	w := &a.find
	if len(w.hitRows) == 0 {
		return
	}
	pal := a.pal
	ui.List(c.Key("bookhits"), &w.hitList, len(w.hitRows), func(i int) {
		r := w.hitRows[i]
		h := w.Hits[r.Chapter]
		if r.Match < 0 {
			ui.Text(c, locales.FindChapterHead(h.Title, h.Count)).FontSize(kit.FsSmall).TextColor(pal.Faint).Padding(14, 10, 4, 10)
			return
		}
		m := h.Matches[r.Match]
		row := ui.ButtonBase(c.Key(i)).Row().FillWidth().Height(kit.HControl).AlignItems(ui.Center).Justify(ui.Start).Padding(0, 10).Radius(kit.RControl).Label(fmt.Sprintf("全书结果-%s-%d", h.Title, r.Match+1))
		if row.Hovered() {
			row.Background(pal.Theme.SurfaceHover)
		}
		kit.PressRow(c, row)
		row.Children(func() {
			ui.RichText(c, kit.Marked(m.Snippet, w.Query, pal.Ink)...).FontSize(kit.FsNote).TextColor(pal.Theme.TextMuted).SingleLine().Ellipsis("…").Shrink(1)
		})
		if row.Clicked() {
			a.openHit(h.ID, r.Match)
		}
	}).FillWidth().Height(min(float32(len(w.hitRows)*kit.HControl), 190))
}

func (a *App) openHit(id string, index int) {
	if id != a.write.node {
		(appHost{a}).OpenWriting(id)
	}
	ed := a.findEditor()
	if ed == nil {
		return
	}
	w := &a.find
	w.Wide = false
	w.Current = index
	if found := ed.Doc.Find(w.Query); index < len(found) {
		ed.Select(found[index][0], found[index][1])
	}
}

func (a *App) confirmBookReplace(c *ui.Context) {
	w := &a.find
	a.pal.Modal(c, &w.Sure, func() {
		ui.Column(c).Width(kit.DialogAsk).Padding(kit.DialogPad).Gap(20).Children(func() {
			with := locales.DialogSwapTo(w.With)
			if w.With == "" {
				with = locales.DialogSwapNone()
			}
			a.pal.DialogHead(c, locales.DialogSwapTitle(), locales.DialogSwapAbout(len(w.Hits), w.hitTotal, w.Query, with))
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if a.pal.Secondary(c, locales.CommonCancel()).Clicked() {
					w.Sure = false
				}
				if a.pal.Primary(c, locales.DialogSwapConfirm()).Clicked() {
					a.replaceInBook()
				}
			})
		})
	})
}

func (a *App) replaceInBook() {
	w := &a.find
	w.Sure = false
	if err := a.saveText(); err != nil {
		a.status.Warn(err)
		return
	}
	w.Texts = nil
	chapters, total, here, err := (deskHost{a}).ReplaceBookText(w.Query, w.With)
	a.status.Warn(err)
	w.Texts, w.Hits = nil, nil
	w.HitsFor = [3]any{}
	notice := locales.FindReplacedBook(chapters, total)
	if here {
		notice = locales.FindReplacedBookUndo(chapters, total)
	}
	a.status.Did(notice)
}

// around is the first q in text with up to n runes on each side, on one line.
func around(text, q string, n int) string {
	at := strings.Index(text, q)
	if at < 0 {
		return ""
	}
	before, after := text[:at], text[at+len(q):]
	s := tailRunes(before, n) + q + clipRunes(after, n)
	return strings.Join(strings.Fields(s), " ")
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func tailRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return "…" + string(r[len(r)-n:])
	}
	return s
}
