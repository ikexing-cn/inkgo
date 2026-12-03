// Package storytest provides shared test implementations of modules.ToolBook
// and modules.ToolShared for modules/story unit tests.
package storytest

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	"writer/internal/textclip"
	"writer/modules"
	"writer/workspace"
)

// ToolBook implements modules.ToolBook over a workspace.Tree for unit tests.
type ToolBook struct {
	tree   workspace.Tree
	docs   []*workspace.Node
	name   map[string]string
	names  []string
	byName map[string]*workspace.Node
}

// NewToolBook constructs a ToolBook for tree.
func NewToolBook(tree workspace.Tree) *ToolBook {
	b := &ToolBook{tree: tree, name: map[string]string{}, byName: map[string]*workspace.Node{}}
	count := map[string]int{}
	tree.Walk(func(n *workspace.Node, _ int) {
		count[n.Title]++
		if !n.Folder {
			b.docs = append(b.docs, n)
		}
	})
	tree.Walk(func(n *workspace.Node, _ int) {
		name := n.Title
		if count[name] > 1 && n.Parent != nil && n.Parent.Title != "" {
			name = n.Parent.Title + "/" + name
		}
		b.name[n.ID] = name
		if _, taken := b.byName[name]; !taken {
			b.byName[name] = n
			b.names = append(b.names, name)
		}
	})
	return b
}

func (b *ToolBook) Tree() workspace.Tree  { return b.tree }
func (b *ToolBook) Docs() []*workspace.Node { return b.docs }
func (b *ToolBook) Name(id string) string   { return b.name[id] }

func (b *ToolBook) Find(name string) (*workspace.Node, string) {
	name = strings.Trim(strings.TrimSpace(name), "「」《》")
	if n, ok := b.byName[name]; ok {
		return n, ""
	}
	key := loose(name)
	var same, begins, has []string
	for _, s := range b.names {
		switch k := loose(s); {
		case key == "":
		case k == key:
			same = append(same, s)
		case strings.HasPrefix(k, key):
			begins = append(begins, s)
		case strings.Contains(k, key):
			has = append(has, s)
		}
	}
	for _, found := range [][]string{same, begins, has} {
		switch {
		case len(found) == 1:
			return b.byName[found[0]], ""
		case len(found) > 1:
			return nil, "「" + name + "」对得上好几章：" + quoted(found[:min(len(found), 5)]) + "；写全章名。"
		}
	}
	if near := b.near(key); len(near) > 0 {
		return nil, "没有叫「" + name + "」的章；相近的有" + quoted(near) + "。"
	}
	return nil, "没有叫「" + name + "」的章；章名要和搜全书的结果里写的一样。"
}

func (b *ToolBook) Named(name string) string {
	if n, _ := b.Find(name); n != nil {
		return b.name[n.ID]
	}
	return strings.TrimSpace(name)
}

func (b *ToolBook) CardLine(p workspace.Plan, i int) string {
	c := p.Cards[i]
	parts := []string{fmt.Sprintf("#%d", i+1)}
	if when := oneLine(c.When); when != "" {
		parts = append(parts, "时间："+when)
	}
	parts = append(parts, "发生："+oneLine(c.Title))
	chapter := "未放进章节"
	if n, ok := b.tree.Node(c.Chapter); ok && !n.Folder {
		if name := b.name[c.Chapter]; name != "" {
			chapter = "「" + oneLine(name) + "」"
		}
	}
	parts = append(parts, chapter)
	for _, l := range p.Lines {
		if l.ID == c.Line {
			parts = append(parts, "情节线："+oneLine(l.Name))
			break
		}
	}
	if about := oneLine(c.About); about != "" {
		parts = append(parts, "说明："+textclip.Clip(about, 200))
	}
	return strings.Join(parts, "｜")
}

func (b *ToolBook) Changes(set workspace.Setting) map[string][]string {
	o := b.tree.Order()
	out := map[string][]string{}
	for _, e := range set.Entries {
		for _, g := range e.Holding(o) {
			out[e.ID] = append(out[e.ID], "「"+b.name[g.From]+"」起："+oneLine(g.Text))
		}
		for _, g := range e.Changes {
			if _, ok := o[g.From]; ok && g.Place == workspace.PlaceOpen {
				out[e.ID] = append(out[e.ID], "「"+b.name[g.From]+"」起（悬而未决）："+oneLine(g.Text))
			}
		}
	}
	return out
}

func (b *ToolBook) near(key string) []string {
	type closeHit struct {
		name string
		run  int
	}
	var found []closeHit
	for _, s := range b.names {
		if run := common([]rune(loose(s)), []rune(key)); run >= 2 {
			found = append(found, closeHit{s, run})
		}
	}
	slices.SortStableFunc(found, func(x, y closeHit) int { return y.run - x.run })
	var out []string
	for _, c := range found[:min(len(found), 5)] {
		out = append(out, c.name)
	}
	return out
}

func loose(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

func common(a, b []rune) int {
	best, prev := 0, make([]int, len(b)+1)
	for _, x := range a {
		cur := make([]int, len(b)+1)
		for k, y := range b {
			if x == y {
				cur[k+1] = prev[k] + 1
				best = max(best, cur[k+1])
			}
		}
		prev = cur
	}
	return best
}

func quoted(names []string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("「" + strings.TrimSpace(n) + "」")
	}
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ToolShared implements modules.ToolShared for unit tests.
type ToolShared struct {
	store             *workspace.Store
	bookOnce, setOnce sync.Once
	book              *ToolBook
	bookErr           error
	set               workspace.Setting
	setErr            error
}

// NewToolShared constructs a ToolShared backed by s for unit tests.
func NewToolShared(s *workspace.Store) *ToolShared { return &ToolShared{store: s} }

func (s *ToolShared) Book() (modules.ToolBook, error) {
	s.bookOnce.Do(func() {
		var t workspace.Tree
		t, s.bookErr = s.store.Chapters()
		if s.bookErr == nil {
			s.book = NewToolBook(t)
		}
	})
	return s.book, s.bookErr
}

func (s *ToolShared) Setting() (workspace.Setting, error) {
	s.setOnce.Do(func() { s.set, s.setErr = s.store.Setting() })
	return s.set, s.setErr
}

func (s *ToolShared) Named(n string) string {
	if n == "" {
		return ""
	}
	b, err := s.Book()
	if err != nil {
		return n
	}
	return b.Named(n)
}
