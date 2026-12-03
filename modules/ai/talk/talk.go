// Package talk owns conversations, their model engine, and their UI.
package talk

import (
	"context"

	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/engine"
	"writer/modules/ai/model"
	"writer/modules/ai/propose"
	"writer/workspace"
)

// Progress describes live streamed output or tool proposals from a discussion turn.
type Progress struct {
	Call      string
	Reasoning string
	Text      string
	Proposal  *workspace.Proposal
}

// Talk drives a single discussion turn or retry on a worker thread.
type Talk interface {
	Say(ctx context.Context, session string, words workspace.Event) (saved bool, err error)
	Retry(ctx context.Context, session, userID string) error
}

// Suggestions connects streamed proposal updates back to the prose editor view.
type Suggestions interface {
	Begin()
	Follow(propose.ProposalFrame)
	Finish(session string)
	Drop()
	State(session, call string) (ok, writing bool)
	ShowProposal(session, call string)
}

// OutlineScope describes which outlines a preloaded chapter context includes.
type OutlineScope uint8

const (
	NoOutlines OutlineScope = iota
	BookVolumes
	VolumeChapters
)

// Preload summarizes fixed draft/rewrite context before a model request runs.
type Preload struct {
	Tokens   int
	Cards    int
	Previous bool
	Outlines OutlineScope
}

type talk struct{ e *engine.Engine }

func (t talk) Say(ctx context.Context, session string, words workspace.Event) (bool, error) {
	turn, err := t.e.Say(ctx, session, words)
	return turn.User.ID != "", err
}

func (t talk) Retry(ctx context.Context, session, userID string) error {
	_, err := t.e.Retry(ctx, session, userID)
	return err
}

// Build constructs a conversation engine on the frame thread. Callbacks run
// on the request worker; they must not retain frame objects.
func Build(s backend.Assistant, st *workspace.Store, material backend.Material, tools []modules.AITool, beside *engine.Writing, progress func(Progress), step func(workspace.Event)) (Talk, error) {
	m, err := s.Model(st, backend.RoleTalk)
	if err != nil {
		return nil, err
	}
	e := &engine.Engine{Store: st, Talk: m, Step: step, Material: material, Tools: tools}
	if progress != nil {
		e.Progress = func(d model.Delta) { progress(Progress{Reasoning: d.Reasoning, Text: d.Text}) }
		e.Proposing = func(call string, p workspace.Proposal) { progress(Progress{Call: call, Proposal: &p}) }
	}
	if beside != nil {
		w := *beside
		e.Beside = &w
	}
	return talk{e}, nil
}

// Preloaded describes fixed draft and rewrite context without calling a model.
func Preloaded(st *workspace.Store, material backend.Material, origin, chapter string, tools ...modules.AITool) (Preload, error) {
	n, err := engine.Preloaded(st, material, origin, chapter, tools...)
	if err != nil {
		return Preload{}, err
	}
	out := Preload{Tokens: n.Tokens, Cards: n.Cards, Previous: n.Previous, Outlines: BookVolumes}
	if !material.Outline {
		out.Outlines = NoOutlines
	} else if n.InVolume {
		out.Outlines = VolumeChapters
	}
	return out, nil
}

// Extract saves selected conversation text as a reference entry.
func Extract(st *workspace.Store, session, message string, start, end int, category string) (workspace.Entry, error) {
	return (&engine.Engine{Store: st}).Extract(session, message, start, end, category)
}
