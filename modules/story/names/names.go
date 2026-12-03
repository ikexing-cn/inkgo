// Package names supplies setting name completion and highlights.
package names

import (
	"slices"

	"writer/desk/book"
	"writer/editor"
	"writer/modules"
	"writer/workspace"
)

// Provider caches completion items and clickable setting links from lore entries.
type Provider struct {
	host       modules.Host
	highlights func() bool
	open       func(string)
	cache      nameCache
}

// Init binds the provider to the host, highlights toggle, and entry opener.
func (p *Provider) Init(h modules.Host, highlights func() bool, open func(string)) {
	p.host = h
	p.highlights = highlights
	p.open = open
	p.cache = nameCache{open: open}
}

// Reset clears cached name data.
func (p *Provider) Reset() {
	p.cache = nameCache{open: p.open}
}

// Names returns the current completion items and name links on the frame thread.
func (p *Provider) Names() modules.Names {
	var b *book.Book
	if p.host != nil {
		b = p.host.Content()
	}
	show := true
	if p.highlights != nil {
		show = p.highlights()
	}
	return p.cache.get(b, show)
}

// namesKey covers the borrowed setting, including reloads without a new revision.
type namesKey struct {
	book                *book.Book
	version, revisions  int
	highlights, entries bool
}

type nameCache struct {
	key    namesKey
	value  modules.Names
	open   func(string)
	builds uint64
}

func (c *nameCache) get(b *book.Book, highlights bool) modules.Names {
	key := namesKey{book: b, highlights: highlights}
	if b != nil {
		key.version, key.revisions = b.Version(), len(b.Setting().Revisions)
		key.entries = len(b.Setting().Entries) != 0
	}
	if c.builds != 0 && c.key == key {
		return c.value
	}
	c.key, c.builds = key, c.builds+1
	out := modules.Names{Revision: c.builds, Open: c.open}
	if b != nil {
		for _, e := range b.Setting().Entries {
			if e.Place != workspace.PlaceBody {
				continue
			}
			for i, n := range e.Names {
				if slices.Contains(workspace.NameCategories, e.Category) {
					en := editor.CompletionItem{Label: n, Kind: e.Category}
					if i > 0 {
						en.Detail = e.Names[0]
					}
					out.Entities = append(out.Entities, en)
				}
				if highlights {
					out.Links = append(out.Links, modules.NameLink{Name: n, Entry: e.ID})
				}
			}
		}
	}
	c.value = out
	return out
}
