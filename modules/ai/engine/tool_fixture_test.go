package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"writer/internal/textclip"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/model"
	"writer/modules/ai/prompt"
	"writer/workspace"
)

const (
	toolLookUp      = "look_up_setting"
	toolReadOutline = "read_outline"
	toolNote        = "note_setting"
)

const noteRules = `

记设定（note_setting）：
- 这次讨论里定下了故事的内容（人物、事件、地点、规则……），就用 note_setting 记进设定文档，一次一个操作；没有就不记。寒暄、对正文写法的评价和改稿建议不是设定；提问只记下面说的那一种。
- sources 和 author_said 都要逐字复制本次讨论里已经说过的话；你这次回复里的话还不能引用。
- 作者自己说出的设定 add 到 body，sources 引作者原话。你以前提过、作者这次明确接受的，add 到 body 或把 open 里那条 move 到 body，sources 引你以前的原话，author_said 引作者接受的话。
- 你以前提过、作者没表态、还值得记的点子，add 到 open，sources 引你以前的原话；需要作者裁决的矛盾也放 open。你在这次回复里提出的新点子，等作者下次开口后再记。
- 你以前问过作者、答案会定下故事内容、作者还没回答的问题，add 到 open，text 写成以“？”结尾的问句，sources 引你问的原话。作者答过的不要再问。
- 作者明确不要的：文档里有就 move 到 dropped，没有就 add 到 dropped，author_said 引作者的话。已放弃的不要换个说法加回来。
- 改动作者已经定下的条目（body、dropped 里的，以及作者自己改过的），必须在 author_said 里引作者明确改口或表态的原话。只是你推断出的矛盾，不要改原条目，新增一条 open 写清楚矛盾在哪。
- 设定里的事从某一章起变了（人物受了伤、换了身份、关系变了），不改原条目，用 change 记：entry 是那一条的编号，chapter 是从哪一章（或哪一卷）起，text 写从那以后这一条的完整内容，不是只写变了的那一句。作者说的放 body，sources 或 author_said 引作者原话；你推断的放 open，sources 引你以前的原话。条目下面「「某章」起：……」的几行是已经记下的变化，从那一章起，这一条就是那一行。
- 已有条目说过的不要重复新增，要补充就 edit。text 用简洁的陈述句，忠实于原话，不添加对话里没有的细节；category 拿不准用“其他”。
- names 只给人物、地点、组织、物品、力量体系这几类条目，第一个是正式名称，后面是别名；每个名字都要在条目或对话里逐字出现，一个名字只放在讲它本身的那一条里。已有条目缺了名字，用 name 给出完整的 names，原有名字原样排在前面。
- 作者的消息里，【引用正文《章名》】下面是作者从自己正文里引来的段落，可以引用；但只记作者借它说明或认定的设定，不要把情节逐句记成设定。
- 工具说没有记下时，按它说的改了再记，或者放弃。记下了不用在回复里告诉作者，作者看得到。`

const outlineRules = `- 大纲是作者排的卡片，先后是故事里发生的先后，可能和章节的先后不同。问到情节先后、某条线的进展、还没写的打算时，先用 read_outline 查。大纲和正文对不上时，以正文为准，并告诉作者哪里不一致。
`

const proposeRules = `

改正文（propose_edit）：
- 作者要你改正文、写正文时，用 propose_edit 提议，不要把正文写在回复里。提议显示在那一章里，作者采纳了才写进正文。作者只是问看法、要思路时不要提议。
- 一次提议一处：chapter 写章名；at 写位置：replace 换掉 quote 那段原文，after 接在 quote 之后，end 接在章末，all 换掉全章。replace 和 after 的 quote 要从那一章逐字复制，在那一章里只出现一次；手头没有原文就先用 read_prose 读。
- text 是新写的正文，一段一行，不要空行、不要缩进、不要加标题和说明。
- 同一处再提议，新的会换掉作者还没定的旧的。作者采纳、放弃了，或者改动了原文，作者下次说话时，前面的【之前的提议】会告诉你。
- 提议之后，回复只用一两句说改了什么、为什么，不要把提议的正文再抄一遍。`

var talkRules = talkIntro + talkManners + talkMust + settingRules + contentRule + lookupStart + lookupOutline + lookupSettingRule + lookupEnd + outlineRules + lookupStop + noteRules + proposeRules

const lookupStart = `

查阅：
- 回答要用到书里的具体内容而手头没有时，先查再说，不要凭印象编：search_book 搜正文，read_prose 读某章正文，`

const lookupOutline = `read_outline 查大纲的卡片和情节线，`

const lookupSettingRule = `look_up_setting 查设定的全文和出处，`

const lookupEnd = `search_talks 搜以前的讨论。
`

const indexNote = "设定较多，这里只列目录：每条的编号、分类、名字和第一句。要看全文和出处，用 look_up_setting 查。"

type lookUpArgs struct {
	Query string `json:"query"`
}

func (l lookUpArgs) trim() lookUpArgs {
	l.Query = strings.TrimSpace(l.Query)
	return l
}

type noteArgs struct {
	Op         string   `json:"op"`
	Entry      int      `json:"entry"`
	Chapter    string   `json:"chapter"`
	Place      string   `json:"place"`
	Category   string   `json:"category"`
	Text       string   `json:"text"`
	Names      []string `json:"names"`
	Sources    []string `json:"sources"`
	AuthorSaid string   `json:"author_said"`
}

func (n noteArgs) trim() noteArgs {
	n.Chapter = strings.TrimSpace(n.Chapter)
	return n
}

type outlineArgs struct {
	Line    string `json:"line"`
	Query   string `json:"query"`
	Chapter string `json:"chapter"`
	From    int    `json:"from"`
}

func (o outlineArgs) trim() outlineArgs {
	o.Line = strings.TrimSpace(o.Line)
	o.Query = strings.TrimSpace(o.Query)
	o.Chapter = strings.TrimSpace(o.Chapter)
	return o
}

var (
	fixturePlaceLabels    = map[string]string{workspace.PlaceBody: "正文", workspace.PlaceOpen: "待确认", workspace.PlaceDropped: "已删除"}
	fixtureToolPlaceNames = map[string]string{workspace.PlaceBody: "设定正文", workspace.PlaceOpen: "悬而未决", workspace.PlaceDropped: "已放弃"}
)

func fixtureNoteSchema(w workspace.Work) json.RawMessage {
	var categories []string
	for _, c := range w.Categories {
		categories = append(categories, c.Name)
	}
	cats, _ := json.Marshal(categories)
	return json.RawMessage(`{"type":"object","properties":{` +
		`"op":{"type":"string","enum":["add","edit","move","name","change"]},` +
		`"entry":{"type":"integer","minimum":1,"description":"edit、move、name、change 改的条目的编号，即设定里方括号中的数字"},` +
		`"chapter":{"type":"string","description":"change 从哪一章（或哪一卷）起，章名和搜全书结果里写的一样"},` +
		`"place":{"type":"string","enum":["body","open","dropped"],"description":"body 是设定正文，open 是悬而未决，dropped 是已放弃"},` +
		`"category":{"type":"string","enum":` + string(cats) + `},` +
		`"text":{"type":"string","description":"一句能独立成立的设定；change 写从那一章起这一条的全文"},` +
		`"names":{"type":"array","items":{"type":"string"},"description":"条目说的专有名词，第一个是正式名称"},` +
		`"sources":{"type":"array","items":{"type":"string"},"description":"这条出自的原话，逐字复制自本次讨论里已经说过的话"},` +
		`"author_said":{"type":"string","description":"作者拍板、接受、拒绝或改口的原话，逐字复制"}` +
		`},"required":["op"]}`)
}

func fixtureDescribe(in noteArgs, set workspace.Setting) string {
	text := strings.TrimSpace(in.Text)
	e, _ := set.EntryByNumber(in.Entry)
	switch in.Op {
	case workspace.OpAdd:
		return fixturePlaceLabels[in.Place] + " · " + in.Category + "：" + text
	case workspace.OpEdit:
		return "改写「" + textclip.Clip(e.Text, 16) + "」为：" + text
	case workspace.OpName:
		return "名称改为：" + strings.Join(workspace.CleanNames(in.Names), "、")
	case workspace.OpMove:
		if in.Place != "" {
			return "移到" + fixturePlaceLabels[in.Place] + "：" + textclip.Clip(e.Text, 24)
		}
		return "改归" + in.Category + "：" + textclip.Clip(e.Text, 24)
	case workspace.OpChange:
		return fixturePlaceLabels[in.Place] + " · 「" + strings.TrimSpace(in.Chapter) + "」起：" + text
	}
	return in.Op
}

func allTools() []modules.AITool {
	return []modules.AITool{
		{
			Name:        toolLookUp,
			Order:       30,
			Prompt:      modules.ToolPrompt{Order: 40, Lookup: "look_up_setting 查设定的全文和出处", SettingIndex: "要看全文和出处，用 look_up_setting 查。"},
			Description: "按名字或词查设定，返回条目的编号、位置、分类、名字、全文和出处。",
			Schema:      fixedSchema(`{"type":"object","properties":{` + queryArg + `},"required":["query"]}`),
			Run: func(_ context.Context, env modules.ToolEnv, raw json.RawMessage) modules.ToolResult {
				var in lookUpArgs
				if err := json.Unmarshal(raw, &in); err != nil {
					return modules.ToolResult{Text: fmt.Sprintf("参数不是约定的 JSON：%v", err), Failed: true}
				}
				in = in.trim()
				if in.Query == "" {
					return modules.ToolResult{Text: "query 不能为空", Failed: true}
				}
				set, err := env.Shared.Setting()
				if err != nil {
					return modules.ToolResult{Text: fmt.Sprintf("读不出设定：%v", err), Failed: true}
				}
				b, err := env.Shared.Book()
				if err != nil {
					return modules.ToolResult{Text: fmt.Sprintf("读不出章节：%v", err), Failed: true}
				}
				later := b.Changes(set)
				if env.At != "" {
					set, _ = set.At(b.Tree().Order(), env.At)
					later = nil
				}
				var named, said []int
				for n, e := range set.Entries {
					matchesName := slices.ContainsFunc(e.Names, func(name string) bool { return strings.Contains(name, in.Query) || strings.Contains(in.Query, name) })
					if !matchesName && !strings.Contains(prompt.Text(e), in.Query) && !slices.ContainsFunc(later[e.ID], func(c string) bool { return strings.Contains(c, in.Query) }) {
						continue
					}
					if matchesName {
						named = append(named, n)
					} else {
						said = append(said, n)
					}
				}
				matched := append(named, said...)
				numbers := set.EntryNumbers()
				var found []string
				for _, n := range matched[:min(len(matched), maxHits)] {
					e := set.Entries[n]
					head := workspace.EntryRef(numbers[e.ID]) + fmt.Sprintf("（%s｜%s", fixtureToolPlaceNames[e.Place], e.Category)
					if len(e.Names) > 0 {
						head += "｜" + strings.Join(e.Names, "、")
					}
					lines := []string{head + "）" + prompt.Text(e)}
					for _, c := range later[e.ID] {
						lines = append(lines, "  "+c)
					}
					found = append(found, strings.Join(lines, "\n"))
				}
				if len(found) == 0 {
					return modules.ToolResult{Text: "设定里没有「" + in.Query + "」。"}
				}
				return modules.ToolResult{Text: strings.Join(found, "\n")}
			},
			Label: func(_ modules.ToolEnv, raw json.RawMessage) string {
				var in lookUpArgs
				_ = json.Unmarshal(raw, &in)
				return "查了设定「" + in.trim().Query + "」"
			},
		},
		{
			Name:        toolReadOutline,
			Order:       50,
			Prompt:      modules.ToolPrompt{Order: 30, Lookup: "read_outline 查大纲的卡片和情节线", Notes: outlineRules},
			Description: "读作者在大纲里排的卡片和情节线，卡片按故事里发生的先后排，可能和章节先后不同。line 按情节线名查，chapter 按章名或卷名查并附对应的纲，query 按一个词搜发生了什么、说明和故事中的时间；都不给则先给概览再列全部卡片。多个筛选参数按 line > chapter > query 只用第一个。一次最多 200 张，from 跳过前面多少张接着查。查卷时按卷里各章的先后分组，各章内仍按故事先后；#序号始终是全书故事里的位置。",
			Schema:      fixedSchema(`{"type":"object","properties":{"line":{"type":"string","description":"情节线名"},"chapter":{"type":"string","description":"章名或卷名，和搜全书结果里写的一样"},` + queryArg + `,` + fromArg + `}}`),
			Run:         func(context.Context, modules.ToolEnv, json.RawMessage) modules.ToolResult { return modules.ToolResult{} },
			Label: func(env modules.ToolEnv, raw json.RawMessage) string {
				var in outlineArgs
				_ = json.Unmarshal(raw, &in)
				in = in.trim()
				chapter := env.Shared.Named(in.Chapter)
				switch {
				case in.Line != "":
					return "查了大纲「" + in.Line + "」这条线"
				case chapter != "":
					return "查了大纲「" + chapter + "」的卡片"
				case in.Query != "":
					return "查了大纲「" + in.Query + "」"
				}
				return "查了大纲"
			},
		},
		{
			Name:        toolNote,
			Order:       60,
			Prompt:      modules.ToolPrompt{Order: 60, Section: noteRules},
			Description: "把这次讨论里定下的东西记进设定文档，一次一个操作：add 新增，edit 改写，move 换位置或分类，name 补名字，change 记一条从某一章起的变化。规则见系统提示里的「记设定」。",
			Schema:      fixtureNoteSchema,
			Run:         fixtureNoteRun,
			Label: func(env modules.ToolEnv, raw json.RawMessage) string {
				var in noteArgs
				_ = json.Unmarshal(raw, &in)
				in = in.trim()
				in.Chapter = env.Shared.Named(in.Chapter)
				var set workspace.Setting
				if in.Op == workspace.OpEdit || in.Op == workspace.OpMove {
					set, _ = env.Shared.Setting()
				}
				return "记下：" + fixtureDescribe(in, set)
			},
		},
		{
			Name:        toolPropose,
			Order:       70,
			Prompt:      modules.ToolPrompt{Order: 70, Section: proposeRules},
			Description: "在正文里提议一处修改，显示在那一章里，作者采纳了才写进正文。一次提议一处。参数按 chapter、at、quote、text 的次序写。",
			Schema:      fixedSchema(`{"type":"object","properties":{"chapter":{"type":"string","description":"改哪一章，章名和搜全书结果里写的一样"},"at":{"type":"string","enum":["replace","after","end","all"],"description":"replace 换掉 quote 那段原文；after 接在 quote 之后，在同一段里接着写，text 以换行开头就另起一段；end 接在章末；all 换掉全章"},"quote":{"type":"string","description":"at 是 replace 或 after 时，逐字复制那一章里的原文，在那一章里只出现一次"},"text":{"type":"string","description":"新写的正文，一段一行"}},"required":["chapter","at","text"]}`),
			Run: func(_ context.Context, env modules.ToolEnv, raw json.RawMessage) modules.ToolResult {
				var in proposeArgs
				if err := json.Unmarshal(raw, &in); err != nil {
					return modules.ToolResult{Text: fmt.Sprintf("参数不是约定的 JSON：%v", err), Failed: true}
				}
				b, err := env.Shared.Book()
				if err != nil {
					return modules.ToolResult{Text: fmt.Sprintf("读不出章节：%v", err), Failed: true}
				}
				p, why := backend.PlaceProposal(env.Store, b, strings.TrimSpace(in.Chapter), in.At, in.Quote)
				if why != "" {
					return modules.ToolResult{Text: why, Failed: true}
				}
				p.Text = backend.CleanProposalText(in.Text, in.At == workspace.ProposeAfter)
				if strings.TrimSpace(p.Text) == "" {
					return modules.ToolResult{Text: "text 要写新的正文", Failed: true}
				}
				return modules.ToolResult{Text: "已在「" + p.Title + "」的正文里显示，等作者决定；作者采纳或放弃了，下次说话时会告诉你。", Proposal: &p}
			},
			Label: func(env modules.ToolEnv, raw json.RawMessage) string {
				var in proposeArgs
				_ = json.Unmarshal(raw, &in)
				return "提议修改「" + env.Shared.Named(strings.TrimSpace(in.Chapter)) + "」"
			},
		},
	}
}

func fixtureNoteRun(_ context.Context, env modules.ToolEnv, raw json.RawMessage) modules.ToolResult {
	var in noteArgs
	if err := json.Unmarshal(raw, &in); err != nil {
		return modules.ToolResult{Text: fmt.Sprintf("参数不是约定的 JSON：%v", err), Failed: true}
	}
	in = in.trim()
	set, err := env.Store.Setting()
	if err != nil {
		return modules.ToolResult{Text: fmt.Sprintf("读不出设定：%v", err), Failed: true}
	}
	events, err := env.Store.Events(env.Session)
	if err != nil {
		return modules.ToolResult{Text: fmt.Sprintf("读不出这次讨论：%v", err), Failed: true}
	}
	var said []workspace.Event
	for n := len(events) - 1; n >= 0; n-- {
		if r := events[n].Role; r == workspace.RoleUser || r == workspace.RoleAssistant {
			said = append(said, events[n])
		}
	}
	var bad []string
	source := func(q, field string, author bool) (workspace.Source, bool) {
		q = strings.TrimSpace(q)
		for _, m := range said {
			if author && m.Role != workspace.RoleUser {
				continue
			}
			text := m.Text
			if m.Role == workspace.RoleUser {
				text = m.Said()
			}
			words, ok := backend.Locate(text, q)
			if !ok {
				continue
			}
			src := workspace.Source{Session: env.Session, Message: m.ID, Quote: words}
			if i := strings.Index(text, words); i >= 0 && m.Role == workspace.RoleUser {
				start := utf8.RuneCountInString(text[:i])
				if qt, ok := m.QuoteAt(start, start+utf8.RuneCountInString(words)); ok {
					src.Chapter = qt.Chapter
				}
			}
			return src, true
		}
		where := "这次讨论里已经说过的话"
		if author {
			where = "作者在这次讨论里说过的话"
		}
		bad = append(bad, fmt.Sprintf("%s「%s」不是%s里逐字的原文；你这次回复里的话还不能引用", field, textclip.Clip(q, 40), where))
		return workspace.Source{}, false
	}
	out := workspace.Op{Op: in.Op, Place: in.Place, Category: in.Category, Text: strings.TrimSpace(in.Text), Names: workspace.CleanNames(in.Names)}
	cite := func(s workspace.Source) {
		if !slices.Contains(out.Sources, s) {
			out.Sources = append(out.Sources, s)
		}
	}
	fromAuthor := false
	for _, q := range in.Sources {
		if s, ok := source(q, "sources 里的", false); ok {
			cite(s)
			fromAuthor = fromAuthor || slices.ContainsFunc(said, func(m workspace.Event) bool { return m.ID == s.Message && m.Role == workspace.RoleUser })
		}
	}
	settled := func() {
		if strings.TrimSpace(in.AuthorSaid) == "" {
			bad = append(bad, "要在 author_said 里引作者拍板、接受、拒绝或改口的原话")
		} else if s, ok := source(in.AuthorSaid, "author_said", true); ok {
			cite(s)
		}
	}
	if in.Place != "" && fixtureToolPlaceNames[in.Place] == "" {
		bad = append(bad, fmt.Sprintf("没有 %q 这个位置", in.Place))
	}
	var e workspace.Entry
	switch in.Op {
	case workspace.OpAdd:
		if out.Text == "" || in.Category == "" || in.Place == "" || len(in.Sources) == 0 {
			bad = append(bad, "add 要有 place、category、text 和 sources")
		}
		if in.Place == workspace.PlaceDropped || in.Place == workspace.PlaceBody && !fromAuthor {
			settled()
		}
	case workspace.OpChange:
		var ok bool
		e, ok = set.EntryByNumber(in.Entry)
		if !ok {
			bad = append(bad, fmt.Sprintf("设定里没有编号 %d 的条目", in.Entry))
			break
		}
		out.Entry = e.ID
		if out.Text == "" || in.Category != "" || len(in.Sources) == 0 || in.Place != workspace.PlaceBody && in.Place != workspace.PlaceOpen {
			bad = append(bad, "change 要有 chapter、place（body 或 open）、text 和 sources，不带 category")
		}
		b, err := env.Shared.Book()
		if err != nil {
			return modules.ToolResult{Text: fmt.Sprintf("读不出章节：%v", err), Failed: true}
		}
		if strings.TrimSpace(in.Chapter) == "" {
			bad = append(bad, "change 要写从哪一章起（chapter）")
		} else if n, missing := b.Find(in.Chapter); n == nil {
			bad = append(bad, strings.TrimSuffix(missing, "。"))
		} else {
			out.From = n.ID
		}
		in.Chapter = b.Named(in.Chapter)
		if in.Place == workspace.PlaceBody {
			if !fromAuthor {
				settled()
			}
			if k := slices.IndexFunc(e.Changes, func(g workspace.Change) bool { return g.Place == workspace.PlaceBody && g.From == out.From }); k >= 0 {
				out = workspace.Op{Op: workspace.OpEditChange, Entry: e.ID, Change: e.Changes[k].ID, Text: out.Text, Sources: out.Sources}
			}
		}
	}
	if len(out.Names) > 0 && in.Op == workspace.OpChange {
		bad = append(bad, in.Op+" 不带 names")
	}
	if len(bad) > 0 {
		return modules.ToolResult{Text: fmt.Sprintf("没有记下：%s。", strings.Join(bad, "；")), Failed: true}
	}
	did := fixtureDescribe(in, set)
	r, err := env.Store.Revise(workspace.Revision{By: workspace.ByTalk, Session: env.Session, Turn: env.Turn,
		Model: env.Model, Effort: env.Effort, Ops: []workspace.Op{out}})
	if err != nil {
		return modules.ToolResult{Text: fmt.Sprintf("没有记下：%v", err), Failed: true}
	}
	n := in.Entry
	if in.Op == workspace.OpAdd {
		n = len(set.Entries) + 1
	}
	return modules.ToolResult{Text: fmt.Sprintf("已记下，编号 %d：%s", n, did), Revision: r.ID}
}

func materialTools(m backend.Material) []modules.AITool {
	var out []modules.AITool
	for _, tl := range allTools() {
		if (tl.Name == toolLookUp || tl.Name == toolNote) && !m.Setting || tl.Name == toolReadOutline && !m.Outline {
			continue
		}
		out = append(out, tl)
	}
	return out
}

func tools(w workspace.Work) []model.Tool { return toolsOf(w, combined(allTools())) }

func (t *toolbox) external(n string, in any) outcome {
	b, _ := json.Marshal(in)
	for _, tl := range allTools() {
		if tl.Name == n {
			r := tl.Run(context.Background(), t.env(), b)
			return outcome{r.Text, r.Failed, r.Revision, r.Proposal}
		}
	}
	panic(n)
}

func (t *toolbox) note(in noteArgs) outcome     { return t.external(toolNote, in) }
func (t *toolbox) lookUp(in lookUpArgs) outcome { return t.external(toolLookUp, in) }

func TestContributedToolPanicFailsCallAndTalkContinuesWithOwnerFailure(t *testing.T) {
	e, session := setup(t)
	e.Tools = []modules.AITool{{
		Name:   "panic",
		Schema: fixedSchema(`{"type":"object"}`),
		Run:    func(context.Context, modules.ToolEnv, json.RawMessage) modules.ToolResult { panic("tool broke") },
	}}
	f := &fake{steps: []model.Reply{{Calls: []model.Call{call("bad", "panic", map[string]any{})}}, {Text: "还可以继续。"}}}
	e.Talk = backend.Handle{Model: backend.Model(limits), Completer: f}
	got, err := e.Say(context.Background(), session, workspace.Event{Text: "你好"})
	if err != nil || got.Reply.Text != "还可以继续。" {
		t.Fatal(got, err)
	}
	events, err := e.Store.Events(session)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ev := range events {
		if ev.Role == workspace.RoleResult {
			found = ev.Failed && strings.Contains(ev.Text, "tool broke")
		}
	}
	if !found {
		t.Fatal(events)
	}
}

func TestToolPromptsFollowToolsIndependentlyOfMaterial(t *testing.T) {
	for _, m := range []backend.Material{{}, {Setting: true, Outline: true}} {
		off := rulesWith(m, combined(nil))
		on := rulesWith(m, combined(allTools()))
		for _, text := range []string{"记设定（note_setting）", "look_up_setting 查设定的全文和出处", "read_outline 查大纲的卡片和情节线", "- 大纲是作者排的卡片"} {
			if strings.Contains(off, text) || !strings.Contains(on, text) {
				t.Fatal(text)
			}
		}
	}
}
