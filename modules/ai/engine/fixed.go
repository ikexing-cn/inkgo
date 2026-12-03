package engine

import (
	"fmt"
	"strings"

	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/talkbook"
	"writer/workspace"
)

type Fixed struct {
	Origin  string
	Chapter string
	Title   string
	Pieces  []Piece
	preload Preload
}

type Piece struct {
	Part, Text, Item string
}

type Preload struct {
	Tokens, Cards int
	Previous      bool
	InVolume      bool
}

func originOf(events []workspace.Event) (origin, chapter string) {
	for _, e := range events {
		if e.Role == workspace.RoleUser {
			return e.Origin, e.Chapter
		}
	}
	return "", ""
}

var errGone = ErrChapterGone

func fixedOf(st *workspace.Store, material backend.Material, tree workspace.Tree, origin, chapter string) (*Fixed, error) {
	n, ok := tree.Node(chapter)
	if !ok || n.Folder {
		return nil, errGone
	}
	b := talkbook.Of(tree)
	f := &Fixed{Origin: origin, Chapter: chapter, Title: b.Name[n.ID]}
	add := func(part, text, item string) {
		f.Pieces = append(f.Pieces, Piece{part, text, item})
	}
	ch, err := st.ReadChapter(chapter)
	if err != nil {
		return nil, err
	}
	what := map[string]string{workspace.AIDraft: "起草", workspace.AIRewrite: "改写"}[origin]
	head := "【这段讨论" + what + "的章：" + f.Title + "】"
	if material.Outline {
		if o := strings.TrimSpace(ch.Outline); o != "" {
			add(workspace.PartOutline, head+"\n章纲：\n"+o, "章纲："+f.Title)
		} else {
			add(workspace.PartOutline, head+"\n（这一章没有章纲）", what+"的章："+f.Title)
		}
	} else {
		add(workspace.PartChapter, head, what+"的章："+f.Title)
	}
	vol := n.Volume()
	f.preload.InVolume = vol != nil
	var ids []string
	if vol != nil {
		ids = append(ids, vol.ID)
	}
	var volumes, chapters []*workspace.Node
	ahead := true
	tree.Walk(func(m *workspace.Node, _ int) {
		if m == n {
			ahead = false
		}
		if origin == workspace.AIRewrite || !ahead {
			return
		}
		switch {
		case m.Folder && (n == m || !n.Within(m)):
			volumes = append(volumes, m)
		case !m.Folder && vol != nil && m.Parent == vol:
			chapters = append(chapters, m)
		default:
			return
		}
		ids = append(ids, m.ID)
	})
	var outlines map[string]string
	if material.Outline {
		outlines, _ = st.OutlinesOf(ids...)
	}
	if vol != nil {
		if o := strings.TrimSpace(outlines[vol.ID]); o != "" {
			add(workspace.PartOutline, "【所在卷："+b.Name[vol.ID]+"】卷纲：\n"+o, "卷纲："+b.Name[vol.ID])
		}
	}
	if material.Outline {
		if p, err := st.Plan(); err == nil {
			if rows := talkbook.ChapterCards(p, b, chapter); len(rows) > 0 {
				f.preload.Cards = len(rows)
				add(workspace.PartCards, "【本章的卡片】\n"+strings.Join(rows, "\n"), fmt.Sprintf("本章的卡片 %d 张", len(rows)))
			}
		}
	}
	if origin == workspace.AIRewrite {
		add(workspace.PartChapter, "【本章全文】\n"+ch.Text, fmt.Sprintf("本章全文 %d %s", st.Work().Language.Count(ch.Text), countUnit(st.Work().Language)))
		return f, nil
	}
	outlineRows := func(nodes []*workspace.Node) []string {
		var rows []string
		for _, m := range nodes {
			if o := strings.TrimSpace(outlines[m.ID]); o != "" {
				rows = append(rows, b.Name[m.ID]+"：\n"+o)
			}
		}
		return rows
	}
	vols, chapterRows := outlineRows(volumes), outlineRows(chapters)
	if len(vols) > 0 {
		add(workspace.PartOutline, "【前面各卷的卷纲】\n"+strings.Join(vols, "\n\n"), fmt.Sprintf("前面各卷的卷纲 %d 卷", len(vols)))
	}
	if len(chapterRows) > 0 {
		add(workspace.PartOutlines, "【本卷前面各章的章纲】\n"+strings.Join(chapterRows, "\n\n"), fmt.Sprintf("本卷前面各章的章纲 %d 章", len(chapterRows)))
	}
	if p, ok := tree.Previous(n); ok {
		if pc, err := st.ReadChapter(p.ID); err == nil && strings.TrimSpace(pc.Text) != "" {
			f.preload.Previous = true
			add(workspace.PartPrevious, "【上一章全文："+b.Name[p.ID]+"】\n"+pc.Text, fmt.Sprintf("上一章全文：%s %d %s", b.Name[p.ID], st.Work().Language.Count(pc.Text), countUnit(st.Work().Language)))
		}
	}
	if strings.TrimSpace(ch.Text) != "" {
		add(workspace.PartChapter, "【本章已有的正文】\n"+ch.Text, fmt.Sprintf("本章已有正文 %d %s", st.Work().Language.Count(ch.Text), countUnit(st.Work().Language)))
	}
	return f, nil
}

func Preloaded(st *workspace.Store, material backend.Material, origin, chapter string, tools ...modules.AITool) (Preload, error) {
	tree, err := st.Chapters()
	if err != nil {
		return Preload{}, err
	}
	var set workspace.Setting
	if material.Setting {
		set, err = st.Setting()
	}
	if err != nil {
		return Preload{}, err
	}
	f, err := fixedOf(st, material, tree, origin, chapter)
	if err != nil {
		return Preload{}, err
	}
	asked, _, err := lay(st.Work(), 1<<30, set, tree, talk{fixed: f, material: material, tools: tools})
	if err != nil {
		return Preload{}, err
	}
	out := f.preload
	for _, p := range asked.Sent.Parts {
		out.Tokens += p.Tokens
	}
	return out, nil
}

func cleanProse(s string, lead bool) string { return backend.CleanProposalText(s, lead) }
