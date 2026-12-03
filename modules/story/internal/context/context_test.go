package context_test

import (
	"testing"

	storyctx "writer/modules/story/internal/context"
	"writer/workspace"
)

func TestLibraryDistinguishesMissingProviderFromPresentEmptyOutline(t *testing.T) {
	on := true
	lib := storyctx.New(storyctx.Sources{
		Outlines: func() (func(string) string, bool) {
			if !on {
				return nil, false
			}
			return func(string) string { return "" }, true
		},
	})
	if value, present := lib.Outline("chapter"); value != "" || !present {
		t.Fatal(value, present)
	}
	on = false
	if value, present := lib.Outline("chapter"); value != "" || present {
		t.Fatal(value, present)
	}
}

func TestLibraryDistinguishesMissingEntryProviderFromPresentEmptyEntries(t *testing.T) {
	on := true
	lib := storyctx.New(storyctx.Sources{
		Entries: func() ([]workspace.Entry, bool) {
			if !on {
				return nil, false
			}
			return nil, true
		},
	})
	if entries, present := lib.Entries(); entries == nil || len(entries) != 0 || !present {
		t.Fatal(entries, present)
	}
	on = false
	if entries, present := lib.Entries(); entries != nil || present {
		t.Fatal(entries, present)
	}
}

func TestHasOutlinesAsksOnlyForProviderPresence(t *testing.T) {
	calls := 0
	on := true
	lib := storyctx.New(storyctx.Sources{
		Outlines: func() (func(string) string, bool) {
			if !on {
				return nil, false
			}
			return func(string) string { calls++; return "" }, true
		},
	})
	if !lib.HasOutlines() || calls != 0 {
		t.Fatal(calls)
	}
	on = false
	if lib.HasOutlines() || calls != 0 {
		t.Fatal(calls)
	}
}

func TestHooksDistinguishesAbsentProviderFromPresentEmpty(t *testing.T) {
	on := true
	lib := storyctx.New(storyctx.Sources{
		Hooks: func() ([]workspace.Foreshadow, bool) {
			if !on {
				return nil, false
			}
			return nil, true
		},
	})
	if hooks, present := lib.Hooks(); hooks == nil || !present {
		t.Fatal(hooks, present)
	}
	on = false
	if hooks, present := lib.Hooks(); hooks != nil || present {
		t.Fatal(hooks, present)
	}
}
