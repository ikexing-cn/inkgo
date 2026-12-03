package backend

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"writer/modules"
	"writer/modules/ai/talkbook"
	"writer/workspace"
)

// ModelLabel formats a model reference using configured provider names.
func ModelLabel(b Backend, name string) string {
	if b == nil {
		return name
	}
	if ref, ok := workspace.ParseModelRef(name); ok {
		for _, p := range b.Providers() {
			if p.ID == ref.Provider && p.Name != "" {
				ref.Provider = p.Name
				return ref.String()
			}
		}
	}
	return name
}

// RecordLabel formats historical model metadata in the current interface language.
func RecordLabel(b Backend, r workspace.AIRecord) string {
	return ModelLabel(b, r.Model) + " · " + b.EffortLabel(r.Effort)
}

// copyMarks are what a model drops or adds copying words: spaces, Markdown
// marks and quotation marks.
const copyMarks = "*_`#>\"'“”‘’「」"

// Locate finds quote in text verbatim or, failing that, ignoring spaces
// and the marks a model drops or adds copying words, and returns the
// text's own words for it.
func Locate(text, quote string) (string, bool) {
	skip := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(copyMarks, r) }
	q := []rune(strings.Map(func(r rune) rune {
		if skip(r) {
			return -1
		}
		return r
	}, quote))
	if len(q) == 0 {
		return "", false // no words to find
	}
	if strings.Contains(text, quote) {
		return quote, true
	}
	var kept []rune
	var at []int // the byte offset in text of each rune kept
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

// PlaceProposal validates and locates a proposed edit against stored prose.
func PlaceProposal(st *workspace.Store, b modules.ToolBook, chapter, at, quote string) (workspace.Proposal, string) {
	if at != workspace.ProposeReplace && at != workspace.ProposeAfter && at != workspace.ProposeEnd && at != workspace.ProposeAll {
		return workspace.Proposal{}, "at 只能是 replace、after、end、all"
	}
	n, missing := b.Find(chapter)
	if n == nil {
		return workspace.Proposal{}, missing
	}
	name := b.Name(n.ID)
	if n.Folder {
		return workspace.Proposal{}, "「" + name + "」是一卷，没有正文；提议改它下面的章。"
	}
	p := workspace.Proposal{Chapter: n.ID, Title: name, At: at}
	if at != workspace.ProposeReplace && at != workspace.ProposeAfter {
		return p, ""
	}
	if strings.TrimSpace(quote) == "" {
		return p, at + " 要在 quote 里逐字复制「" + name + "」里的原文"
	}
	ch, err := st.ReadChapter(n.ID)
	if err != nil {
		return p, fmt.Sprintf("读不出「%s」：%v", name, err)
	}
	words, ok := Locate(ch.Text, strings.TrimSpace(quote))
	if !ok {
		return p, "「" + name + "」里找不到 quote 这段原文；要逐字复制，可以先用 read_prose 读一下。"
	}
	if k := strings.Count(ch.Text, words); k > 1 {
		return p, fmt.Sprintf("quote 这段原文在「%s」里出现了 %d 次；多引几个字，让它只出现一次。", name, k)
	}
	p.Quote = words
	return p, ""
}

// CleanProposalText normalizes generated prose while retaining an append boundary.
func CleanProposalText(s string, lead bool) string {
	var b strings.Builder
	started := false
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if started {
			b.WriteByte('\n')
		}
		b.WriteString(line)
		started = true
	}
	out := b.String()
	if lead && strings.HasPrefix(strings.TrimLeft(s, " \t　\r"), "\n") && out != "" {
		out = "\n" + out
	}
	return out
}

type toolBook struct{ talkbook.Book }

func (b toolBook) Tree() workspace.Tree                          { return b.Book.Tree }
func (b toolBook) Docs() []*workspace.Node                       { return b.Book.Docs }
func (b toolBook) Name(id string) string                         { return b.Book.Name[id] }
func (b toolBook) CardLine(plan workspace.Plan, idx int) string  { return talkbook.CardLine(plan, b.Book, idx) }
func (b toolBook) Changes(set workspace.Setting) map[string][]string {
	return talkbook.Changes(set, b.Book.Tree)
}

// ToolBook adapts tree into a modules.ToolBook.
func ToolBook(t workspace.Tree) modules.ToolBook { return toolBook{talkbook.Of(t)} }

// ToolShared lazily reads book documents and setting once per reply.
// Values returned are read-only; writers use Store.Revise for fresh state.
type ToolShared struct {
	store             *workspace.Store
	bookOnce, setOnce sync.Once
	book              talkbook.Book
	bookErr           error
	set               workspace.Setting
	setErr            error
}

var _ modules.ToolShared = (*ToolShared)(nil)

// NewToolShared creates the shared reads for one reply.
func NewToolShared(s *workspace.Store) *ToolShared { return &ToolShared{store: s} }

// Book returns documents with their names as modules.ToolBook for the model.
func (s *ToolShared) Book() (modules.ToolBook, error) {
	b, err := s.TalkBook()
	if err != nil {
		return nil, err
	}
	return toolBook{b}, nil
}

// TalkBook returns documents with their names for internal callers.
func (s *ToolShared) TalkBook() (talkbook.Book, error) {
	s.bookOnce.Do(func() {
		var t workspace.Tree
		t, s.bookErr = s.store.Chapters()
		if s.bookErr == nil {
			s.book = talkbook.Of(t)
		}
	})
	return s.book, s.bookErr
}

// Setting returns the setting as first read during this reply.
func (s *ToolShared) Setting() (workspace.Setting, error) {
	s.setOnce.Do(func() { s.set, s.setErr = s.store.Setting() })
	return s.set, s.setErr
}

// Named resolves a model's chapter name for a label.
func (s *ToolShared) Named(n string) string {
	if n == "" {
		return ""
	}
	b, err := s.TalkBook()
	if err != nil {
		return n
	}
	return b.Named(n)
}
