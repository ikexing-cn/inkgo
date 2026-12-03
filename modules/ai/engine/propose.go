package engine

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"writer/internal/textclip"
	"writer/modules/ai/backend"
	"writer/modules/ai/model"
	"writer/workspace"
)

const toolPropose = workspace.ProposeTool

var atNames = map[string]string{
	workspace.ProposeReplace: "换掉一段",
	workspace.ProposeAfter:   "接在一句之后",
	workspace.ProposeEnd:     "接在章末",
	workspace.ProposeAll:     "换掉全章",
}

type proposeArgs struct {
	Chapter string `json:"chapter"`
	At      string `json:"at"`
	Quote   string `json:"quote"`
	Text    string `json:"text"`
}

func (p proposeArgs) trim() proposeArgs {
	p.Chapter = strings.TrimSpace(p.Chapter)
	return p
}

var fateWords = map[string]string{
	workspace.FateTaken:   "已采纳",
	workspace.FateDropped: "被作者放弃",
	workspace.FateVoid:    "作者改动了它要换掉的原文，已作废",
	workspace.FateClosed:  "作者关闭作品时丢弃了",
	workspace.FateOff:     "作者关闭 AI 时丢弃了",
}

func told(events []workspace.Event) string {
	since := 0
	for n, e := range events {
		if e.Role == workspace.RoleUser {
			since = n + 1
		}
	}
	proposed := map[string]workspace.Proposal{}
	for _, e := range events {
		if e.Role == workspace.RoleResult && e.Proposal != nil {
			proposed[e.Call] = *e.Proposal
		}
	}
	var lines []string
	for _, e := range events[since:] {
		p, ok := proposed[e.Call]
		if e.Role != workspace.RoleFate || !ok || fateWords[e.Fate] == "" {
			continue
		}
		where := atNames[p.At]
		switch p.At {
		case workspace.ProposeReplace:
			where = "换掉「" + textclip.Clip(p.Quote, 12) + "」"
		case workspace.ProposeAfter:
			where = "接在「" + textclip.Clip(p.Quote, 12) + "」之后"
		}
		lines = append(lines, "「"+p.Title+"」"+where+"的提议："+fateWords[e.Fate]+"。")
	}
	return strings.Join(lines, "\n")
}

type proposing struct {
	store *workspace.Store
	tell  func(call string, p workspace.Proposal)
	calls map[string]*streaming
}

type streaming struct {
	name  string
	input partialObject
	prose streamedProse
	found *workspace.Proposal
	tried string
	told  *string
}

func (s *proposing) feed(d model.CallDelta) {
	if s.calls == nil {
		s.calls = map[string]*streaming{}
	}
	c := s.calls[d.ID]
	if c == nil {
		c = &streaming{}
		s.calls[d.ID] = c
	}
	if d.Name != "" {
		c.name = d.Name
	}
	c.input.feed(d.Input)
	if c.name != toolPropose || s.tell == nil {
		return
	}
	got := c.input.fields()
	chapter, at, quote := got["chapter"], got["at"], got["quote"]
	if c.found == nil {
		quoted := at.value == workspace.ProposeReplace || at.value == workspace.ProposeAfter
		if !chapter.done || !at.done || quoted && !quote.done {
			return
		}
		key := chapter.value + "\x00" + at.value + "\x00" + quote.value
		if key == c.tried {
			return
		}
		c.tried = key
		tree, err := s.store.Chapters()
		if err != nil {
			return
		}
		p, why := backend.PlaceProposal(s.store, backend.ToolBook(tree), strings.TrimSpace(chapter.value), at.value, quote.value)
		if why != "" {
			return
		}
		c.found = &p
	}
	text := c.prose.clean(got["text"].value, c.input.textVersion, at.value == workspace.ProposeAfter)
	if c.told != nil && *c.told == text {
		return
	}
	c.told = &text
	p := *c.found
	p.Text = text
	s.tell(d.ID, p)
}

type field struct {
	value string
	done  bool
}

type objectState uint8

const (
	objectStart objectState = iota
	objectKey
	objectColon
	objectValue
	objectAfter
	objectSkip
	objectStopped
)

type stringKind uint8

const (
	noString stringKind = iota
	keyString
	valueString
	skippedString
)

type pendingEscape struct {
	active  bool
	unicode bool
	digits  []byte
}

type partialObject struct {
	state       objectState
	out         map[string]field
	key         string
	text        strings.Builder
	stringKind  stringKind
	escape      pendingEscape
	depth       int
	textVersion int
}

func (p *partialObject) fields() map[string]field {
	if p.stringKind == valueString {
		p.out[p.key] = field{p.text.String(), false}
	}
	return p.out
}

func (p *partialObject) feed(s string) {
	if p.out == nil {
		p.out = map[string]field{}
	}
	for i := 0; i < len(s); {
		c := s[i]
		if p.stringKind != noString {
			i++
			if p.escape.active {
				if !p.escape.unicode && c == 'u' {
					p.escape.unicode = true
					continue
				}
				if p.escape.unicode {
					p.escape.digits = utf8.AppendRune(p.escape.digits, rune(c))
					if len(p.escape.digits) < 4 {
						continue
					}
					var r rune
					if _, err := fmt.Sscanf(string(p.escape.digits), "%04x", &r); err == nil && utf8.ValidRune(r) {
						p.text.WriteRune(r)
					}
				} else {
					switch c {
					case 'n':
						p.text.WriteByte('\n')
					case 'r':
						p.text.WriteByte('\r')
					case 't':
						p.text.WriteByte('\t')
					case 'b', 'f':
					default:
						p.text.WriteByte(c)
					}
				}
				p.escape = pendingEscape{}
				continue
			}
			switch c {
			case '\\':
				p.escape.active = true
			case '"':
				switch p.stringKind {
				case keyString:
					p.key, p.state = p.text.String(), objectColon
				case valueString:
					p.out[p.key], p.state = field{p.text.String(), true}, objectAfter
				}
				p.stringKind = noString
			default:
				p.text.WriteByte(c)
			}
			continue
		}
		if p.state != objectSkip && strings.IndexByte(" \t\r\n", c) >= 0 {
			i++
			continue
		}
		switch p.state {
		case objectStart:
			if c != '{' {
				p.state = objectStopped
				return
			}
			p.state = objectKey
		case objectKey:
			if c != '"' {
				p.state = objectStopped
				return
			}
			p.text.Reset()
			p.stringKind = keyString
		case objectColon:
			if c != ':' {
				p.state = objectStopped
				return
			}
			p.state = objectValue
		case objectValue:
			if c == '"' {
				p.text.Reset()
				p.stringKind = valueString
				if p.key == "text" {
					p.textVersion++
				}
			} else {
				p.state, p.depth = objectSkip, 0
				continue
			}
		case objectAfter:
			if c != ',' {
				p.state = objectStopped
				return
			}
			p.state = objectKey
		case objectSkip:
			switch c {
			case '"':
				p.stringKind = skippedString
				p.text.Reset()
			case '{', '[':
				p.depth++
			case '}', ']':
				if p.depth == 0 {
					p.state = objectAfter
					continue
				}
				p.depth--
			case ',':
				if p.depth == 0 {
					p.state = objectAfter
					continue
				}
			}
		case objectStopped:
			return
		}
		i++
	}
}

type streamedProse struct {
	version, read int
	done, pending strings.Builder
}

func (p *streamedProse) clean(raw string, version int, lead bool) string {
	if version != p.version {
		*p = streamedProse{version: version}
	}
	more := raw[p.read:]
	p.read = len(raw)
	for {
		line, rest, newline := strings.Cut(more, "\n")
		p.pending.WriteString(line)
		if !newline {
			break
		}
		if line := backend.CleanProposalText(p.pending.String(), false); line != "" {
			if p.done.Len() > 0 {
				p.done.WriteByte('\n')
			}
			p.done.WriteString(line)
		}
		p.pending.Reset()
		more = rest
	}
	text := p.done.String()
	if tail := backend.CleanProposalText(p.pending.String(), false); tail != "" {
		if text != "" {
			text += "\n"
		}
		text += tail
	}
	if lead && strings.HasPrefix(strings.TrimLeft(raw, " \t　\r"), "\n") && text != "" {
		text = "\n" + text
	}
	return text
}
