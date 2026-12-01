package editor

import (
	"strings"
	"unicode"
)

// CompletionItem is a generic completion candidate offered at the caret.
type CompletionItem struct {
	Label  string // primary inserted text
	Detail string // optional secondary inline hint
	Kind   string // optional right-aligned category badge
}

// maxCandidates bounds the completions offered at once.
const maxCandidates = 6

// maxNameRunes bounds how far back completion looks for a typed prefix.
const maxNameRunes = 8

// candidates returns the items whose Labels start with the longest run
// of letters typed before the caret, and how many runes of the label are
// typed already. A label typed in full proposes nothing.
func candidates(before []rune, items []CompletionItem) ([]CompletionItem, int) {
	run := 0
	for run < len(before) && run < maxNameRunes && unicode.IsLetter(before[len(before)-1-run]) {
		run++
	}
	for k := run; k >= 1; k-- {
		prefix := string(before[len(before)-k:])
		var out []CompletionItem
		for _, item := range items {
			if strings.HasPrefix(item.Label, prefix) && len([]rune(item.Label)) > k {
				out = append(out, item)
			}
		}
		if len(out) > 0 {
			return out[:min(len(out), maxCandidates)], k
		}
	}
	return nil, 0
}
