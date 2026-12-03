package engine

import (
	"context"
	"math"
	"slices"
	"strings"

	"writer/modules/ai/model"
	"writer/modules/ai/prompt"
	"writer/workspace"
)

const keepPercent = 20

func (e *Engine) compact(ctx context.Context, session string, before int, user workspace.Event) error {
	w := e.Store.Work()
	set, events, err := e.read(session, before)
	if err != nil {
		return err
	}
	tree, err := e.Store.Chapters()
	if err != nil {
		return err
	}
	along, err := e.along(tree, events, user)
	if err != nil {
		return err
	}
	probe, err := Assemble(w, math.MaxInt32, set, tree, events, user.Said(), along)
	if err != nil {
		return err
	}
	_, turns := uncompacted(events)
	index := 0
	if e.Material.Setting {
		index = prompt.Estimate(talkIndex(w, set, viewOf(set, tree, along.Fixed), along.Tools), w.Language)
	}
	n := due(model.Model(e.Talk.Model), probe.Sent, measured(events, probe.Sent), index, turns, w.Language)
	if n == 0 {
		return nil
	}
	through := events[turns[n-1].at].ID
	for {
		digest, turns := uncompacted(events)
		n := slices.IndexFunc(turns, func(x exchange) bool { return events[x.at].ID == through }) + 1
		if n == 0 {
			return nil
		}
		asked, took, err := lay(w, e.Talk.Input(), set, tree, talk{material: e.Material, tools: e.Tools, digest: digest.Text, turns: turns[:n], input: digestAskFor(e.Material), near: along.Beside != nil, fixed: along.Fixed, oldest: true})
		if err != nil {
			return err
		}
		if took == 0 {
			return &model.SetupError{Err: &model.ContextLimitError{Part: "turn"}}
		}
		asked.Request.NoCalls = true
		if e.Step != nil {
			e.Step(workspace.Event{Role: workspace.RoleDigest})
		}
		reply, err := ask(e.purpose(ctx, session, asked.Sent, along.Fixed), e.Talk, asked.Request, nil)
		if err != nil {
			return err
		}
		if strings.TrimSpace(reply.Text) == "" {
			return ErrEmptyDigest
		}
		d, err := e.Store.Append(session, workspace.Event{
			Role: workspace.RoleDigest, Text: strings.TrimSpace(reply.Text), Through: events[turns[took-1].at].ID, Sent: asked.Sent,
			Model: e.Talk.Name, Effort: string(e.Talk.Effort), Reasoning: strings.TrimSpace(reply.Reasoning), Usage: (*workspace.Usage)(&reply.Usage),
		})
		if err != nil {
			return err
		}
		if e.Step != nil {
			e.Step(d)
		}
		if set, events, err = e.read(session, before); err != nil {
			return err
		}
	}
}

func due(m model.Model, sent *workspace.Sent, shift, index int, turns []exchange, language workspace.Language) int {
	limit := min(m.Window*m.CompactAt/100, m.Input())
	keep := m.Window * keepPercent / 100
	setting, talk := sent.Part(workspace.PartSetting), sent.Part(workspace.PartTalk)
	rest := prompt.Size(sent) - setting - talk
	if rest+setting+keep > limit {
		setting, shift = index, 0
	}
	if rest+setting+talk+shift <= limit {
		return 0
	}
	n := 0
	for ; n < len(turns)-1 && talk > keep; n++ {
		talk -= prompt.Estimate(turns[n].text(), language)
	}
	return n
}

func measured(events []workspace.Event, sent *workspace.Sent) int {
	for n := len(events) - 1; n >= 0; n-- {
		switch ev := events[n]; ev.Role {
		case workspace.RoleDigest:
			return 0
		case workspace.RoleAssistant:
			if ev.Usage == nil || ev.Usage.Input == 0 || ev.Sent == nil || ev.Sent.Setting != sent.Setting ||
				(ev.Sent.Part(workspace.PartIndex) > 0) != (sent.Part(workspace.PartIndex) > 0) {
				return 0
			}
			return ev.Usage.Input - prompt.Size(ev.Sent)
		}
	}
	return 0
}
