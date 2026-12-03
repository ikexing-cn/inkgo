package outline

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/modules/story/storytext"
)

// Draft returns the live chapter draft, including unsaved edits, on the frame thread.
func (p *Page) Draft(id string) *book.OutlineDraft {
	if p.drafts == nil {
		p.drafts = map[string]*book.OutlineDraft{}
	}
	if d := p.drafts[id]; d != nil {
		return d
	}
	text := ""
	if p.Host != nil {
		if b := p.Host.Content(); b != nil {
			text = b.Outlines()[id]
			if id != "" {
				if ch, err := p.Host.Store().ReadChapter(id); err == nil {
					text = ch.Outline
				}
			}
		}
	}
	d := &book.OutlineDraft{Node: id, Text: text, Saved: text, Seen: text}
	p.drafts[id] = d
	return d
}

// ChapterDirty reports whether node id has unsaved outline edits.
func (p *Page) ChapterDirty(id string) bool {
	d := p.Draft(id)
	return d.Text != d.Saved
}

// DiscardChapter resets unsaved outline edits for node id.
func (p *Page) DiscardChapter(id string) {
	d := p.Draft(id)
	d.Text, d.Seen = d.Saved, d.Saved
}

// SetExpanded changes the writing header's disclosure state on the frame thread.
func (p *Page) SetExpanded(open bool) { p.chapterExpanded = open }

// SaveChapter flushes the writing draft through the host save lifecycle.
func (p *Page) SaveChapter() error {
	if p.Host == nil || p.Host.Content() == nil {
		return nil
	}
	id, lost, _ := p.Host.Selected()
	if lost || id == "" {
		return nil
	}
	if _, ok := p.Host.Content().Tree().Node(id); !ok {
		return nil
	}
	return p.Draft(id).Save(p.Host.Content())
}

// WatchChapter saves the writing draft after its normal debounce, before page drawing.
func (p *Page) WatchChapter(c *ui.Context) {
	if p.Host == nil || p.Host.Content() == nil {
		return
	}
	id, lost, paused := p.Host.Selected()
	if lost || paused || !p.Host.Writing() || id == "" {
		return
	}
	d := p.Draft(id)
	if !p.checksPaused {
		every := p.Host.Content().Timing.CheckEvery
		if time.Since(p.chapterChecked) >= every {
			p.chapterChecked = time.Now()
			if d.Text == d.Saved {
				out, err := p.Host.Store().OutlinesOf(id)
				p.Host.Notices().Warn(err)
				if err == nil {
					d.Text, d.Saved, d.Seen = out[id], out[id], out[id]
				}
			}
		}
		c.After(every - time.Since(p.chapterChecked))
	}

	d.Change(time.Now())
	if wait, due := d.Waits(p.Host.Content().Timing.SaveAfter, time.Now()); due {
		if wait > 0 {
			c.After(wait)
		} else {
			p.Host.Notices().Warn(p.SaveChapter())
		}
	}
}

// ChapterHead draws the chapter outline and story time below the writing title.
func (p *Page) ChapterHead(c *ui.Context) {
	id, _, _ := p.Host.Chapter()
	n, ok := p.Host.Content().Tree().Node(id)
	if ok && n.Folder {
		ui.Text(c, storytext.EditorVolumeOutline()).FontSize(kit.FsControl).FontWeight(600).TextColor(p.Host.Colors().Theme.TextMuted)
		p.chapterBox(c, storytext.EditorVolumeOutline(), 160)
		return
	}
	label := storytext.EditorOutline()
	if strings.TrimSpace(p.Draft(id).Text) == "" {
		label = storytext.EditorOutlineBlank()
	}
	var parts ui.CollapsibleParts
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() { parts = p.disclosure(c, label, &p.chapterExpanded); p.ChapterStory(c) })
	parts.Panel(func() {
		ui.Box(c).FillWidth().Padding(2, 0, 4, 0).Children(func() { p.chapterBox(c, storytext.EditorOutline(), 96) })
	})
}

func (p *Page) chapterBox(c *ui.Context, label string, height float32) {
	id, _, _ := p.Host.Chapter()
	_, exists := p.Host.Content().Tree().Node(id)
	ui.TextAreaBase(c, &p.Draft(id).Text).Label(label).Placeholder(storytext.EditorOutlineHint()).FillWidth().Height(height).
		FontSize(kit.FsBody).LineHeight(kit.LhLoose).Padding(10, 12).Radius(kit.RControl).Background(p.Host.Colors().Side).Disabled(!exists)
}

func (p *Page) disclosure(c *ui.Context, label string, open *bool) ui.CollapsibleParts {
	t := p.Host.Colors().Theme
	parts := ui.CollapsibleBase(c, open)
	color := t.TextMuted
	if parts.Trigger.Hovered() || *open {
		color = t.Text
	}
	arrow := " ▾"
	if *open {
		arrow = " ▴"
	}
	parts.Trigger.Label(label).Padding(2, 0).Children(func() {
		ui.Text(c, label+arrow).FontSize(kit.FsNote).TextColor(color).SingleLine()
	})
	return parts
}

// ChapterOutline returns the live draft for model context, including unsaved edits.
func (p *Page) ChapterOutline(id string) string {
	if p.outlineDraft.Node == id {
		return p.outlineDraft.Text
	}
	return p.Draft(id).Text
}

// OpenChapter resets the writing draft to the freshly read tab content.
func (p *Page) OpenChapter(id string) {
	if p.Host == nil || p.Host.Content() == nil {
		return
	}
	text := p.Host.Content().Outlines()[id]
	if ch, err := p.Host.Store().ReadChapter(id); err == nil {
		text = ch.Outline
	}
	d := p.Draft(id)
	d.Text, d.Saved, d.Seen = text, text, text
}
