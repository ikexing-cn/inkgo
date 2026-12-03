// Package context owns the internal reference library connecting story
// sub-features (lore, hooks, outline) on the frame thread.
package context

import "writer/workspace"

// Sources supplies live reference material callbacks from story sub-features.
type Sources struct {
	Entries  func() ([]workspace.Entry, bool)
	Hooks    func() ([]workspace.Foreshadow, bool)
	Outlines func() (get func(id string) string, present bool)
}

// Library reads book reference material on the frame thread, distinguishing
// missing/disabled providers from present empty data.
type Library struct {
	sources Sources
}

// New constructs a reference library from sources.
func New(sources Sources) *Library {
	return &Library{sources: sources}
}

// Entries returns live setting entries and whether the lore provider is active.
func (l *Library) Entries() ([]workspace.Entry, bool) {
	if l == nil || l.sources.Entries == nil {
		return nil, false
	}
	entries, ok := l.sources.Entries()
	if !ok {
		return nil, false
	}
	if entries == nil {
		entries = []workspace.Entry{}
	}
	return entries, true
}

// Hooks returns live foreshadowings and whether the hooks provider is active.
func (l *Library) Hooks() ([]workspace.Foreshadow, bool) {
	if l == nil || l.sources.Hooks == nil {
		return nil, false
	}
	hooks, ok := l.sources.Hooks()
	if !ok {
		return nil, false
	}
	if hooks == nil {
		hooks = []workspace.Foreshadow{}
	}
	return hooks, true
}

// HasOutlines reports whether outlines are active without reading any node.
func (l *Library) HasOutlines() bool {
	if l == nil || l.sources.Outlines == nil {
		return false
	}
	_, ok := l.sources.Outlines()
	return ok
}

// Outline returns a node's live outline and whether outlines are active.
func (l *Library) Outline(id string) (string, bool) {
	if l == nil || l.sources.Outlines == nil {
		return "", false
	}
	get, ok := l.sources.Outlines()
	if !ok || get == nil {
		return "", false
	}
	return get(id), true
}
