package talk

import (
	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
)

// Markdown renders finished Markdown using the panel's renderer.
func (a *Panel) Markdown(c *ui.Context, text string, style kit.MdStyle) ui.Element {
	return a.renderer.Draw(c, text, style)
}

// LiveMarkdown renders streaming Markdown using the panel's renderer.
func (a *Panel) LiveMarkdown(c *ui.Context, text string, style kit.MdStyle) ui.Element {
	return a.renderer.Stream(c, text, style)
}

// DigestMarkdown resolves setting entry mentions inside digest Markdown.
func (a *Panel) DigestMarkdown(text string) string { return a.renderer.Digest(text) }
