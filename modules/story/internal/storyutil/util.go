// Package storyutil provides shared internal helpers for modules/story.
package storyutil

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"writer/modules"
	"writer/workspace"
)

// Cached keeps the last value built for a comparable key and rebuilds only when
// the key changes. Callers must copy returned slices before mutating them.
type Cached[K comparable, V any] struct {
	key    K
	val    V
	ok     bool
	Builds int
}

// Get returns the cached value for key, building it if key changed.
func (c *Cached[K, V]) Get(key K, build func() V) V {
	if c.ok && c.key == key {
		return c.val
	}
	c.key, c.val, c.ok = key, build(), true
	c.Builds++
	return c.val
}

// Reset clears the cached value and key.
func (c *Cached[K, V]) Reset() {
	var zeroK K
	var zeroV V
	c.key, c.val, c.ok = zeroK, zeroV, false
}

// copyMarks are characters a model drops or adds when quoting text.
const copyMarks = "*_`#>\"'“”‘’「」"

// Locate finds quote in text verbatim or ignoring whitespace and copy marks,
// returning the matched slice from text.
func Locate(text, quote string) (string, bool) {
	skip := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(copyMarks, r) }
	q := []rune(strings.Map(func(r rune) rune {
		if skip(r) {
			return -1
		}
		return r
	}, quote))
	if len(q) == 0 {
		return "", false
	}
	if strings.Contains(text, quote) {
		return quote, true
	}
	var kept []rune
	var at []int
	for i, r := range text {
		if !skip(r) {
			kept, at = append(kept, r), append(at, i)
		}
	}
	for i := 0; i+len(q) <= len(kept); i++ {
		if slices.Equal(kept[i:i+len(q)], q) {
			last := i + len(q) - 1
			return text[at[i] : at[last]+utf8.RuneLen(kept[last])], true
		}
	}
	return "", false
}

// OneLine collapses whitespace runs, including line breaks, to a single space.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// EntryText formats an entry's text on one line, appending any author question context.
func EntryText(e workspace.Entry) string {
	if e.Asked == "" {
		return OneLine(e.Text)
	}
	return OneLine(e.Text) + "（回答：" + OneLine(e.Asked) + "）"
}

// Quoted wraps each name in 「」.
func Quoted(names []string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("「" + strings.TrimSpace(n) + "」")
	}
	return b.String()
}

// ChapterCards returns formatted outline card lines for chapter in story order.
func ChapterCards(p workspace.Plan, b modules.ToolBook, chapter string) []string {
	var rows []string
	for i, c := range p.Cards {
		if c.Chapter == chapter {
			rows = append(rows, b.CardLine(p, i))
		}
	}
	return rows
}
