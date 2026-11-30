// Package ai is the part of the writing software that sends: it keeps the
// services of models this machine has, and makes model handles and the pen
// of a work with them. It draws nothing; the interface reaches
// it through aiapi alone.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"writer/config"
	"writer/ext/ai/aiapi"
	"writer/inference"
	"writer/model"
	"writer/workspace"
	"writer/writing"
)

// Service is the AI of this machine, on the services configured in one
// file. Its methods but those of what it gives run on the interface's
// thread.
type Service struct {
	life       context.Context
	cancel     context.CancelFunc
	file       string
	cfg        model.Config
	recovery   *config.Recovery
	on         func() bool
	selections func(*workspace.Store) (discussion, writing workspace.Selection)
	// Trace, when set, is a folder that gets the whole of each request
	// and its reply, a file for each; it is for tuning the prompts, and
	// no work is written to.
	Trace string
	// Calls captures a completion observer at each request start on its worker.
	Calls func() func(aiapi.Call)
	// ErrorText words a failed request for the AI record, which keeps it
	// as the author saw it; unset, the error's own text.
	ErrorText func(error) string
	// Open is the model sel names for the work st, as the services are
	// now: each request to it goes into the AI record of st. Tests replace
	// it.
	Open func(sel workspace.Selection, st *workspace.Store) (inference.Model, error)
}

var (
	_ aiapi.Settings  = (*Service)(nil)
	_ aiapi.Assistant = (*Service)(nil)
)

// ConfigPath is where this machine configures its services.
func ConfigPath() (string, error) { return model.ConfigPath() }

// New is the AI on the services configured in file, or on none for an
// empty file; Reload reads them.
func New(file string) *Service {
	life, cancel := context.WithCancel(context.Background())
	s := &Service{file: file, life: life, cancel: cancel}
	s.Open = s.open
	return s
}

func (s *Service) ConfigFile() string { return s.file }

// BindSwitch supplies the machine's switch, read on the interface's
// thread while Catalog, Talk or Pen builds. Unset or nil means on for
// standalone use; desk.New binds it for every desk. Background requests
// never read it.
func (s *Service) BindSwitch(on func() bool) { s.on = on }

// BindSelections supplies a book's machine-local discussion and writing model
// selections, read on the interface's thread when Model or Pen is called.
func (s *Service) BindSelections(fn func(*workspace.Store) (discussion, writing workspace.Selection)) {
	s.selections = fn
}

// WritingSelection resolves the effective writing selection, falling back to
// discussion's provider and model when writing leaves its provider empty.
func WritingSelection(discussion, writing workspace.Selection) workspace.Selection {
	if writing.Provider == "" {
		writing.Provider, writing.Model = discussion.Provider, discussion.Model
	}
	return writing
}

func (s *Service) Providers() []aiapi.Provider {
	out := make([]aiapi.Provider, len(s.cfg.Providers))
	for i, p := range s.cfg.Providers {
		out[i] = aiapi.Provider{ID: p.ID, Name: p.Name, BaseURL: p.BaseURL, Protocol: string(p.Protocol), Env: p.Env, Models: make([]aiapi.Model, len(p.Models))}
		for j, m := range p.Models {
			out[i].Models[j] = aiapi.Model(m)
		}
	}
	return out
}

// provider is p as package model has it.
func provider(p aiapi.Provider) model.Provider {
	out := model.Provider{ID: p.ID, Name: p.Name, BaseURL: p.BaseURL, Protocol: model.Protocol(p.Protocol), Env: p.Env, Models: make([]model.Model, len(p.Models))}
	for i, m := range p.Models {
		out.Models[i] = model.Model(m)
	}
	return out
}

func (s *Service) Limits(id string) (aiapi.Model, bool) {
	m, ok := model.Lookup(id)
	return aiapi.Model(m), ok
}

func (s *Service) Reload() error {
	cfg, _, rec, err := model.LoadConfig(s.file)
	if err != nil {
		s.cfg = cfg
		s.recovery = rec
		return setupError(err)
	}
	s.cfg = cfg
	s.recovery = nil
	return nil
}

func (s *Service) Check(p aiapi.Provider) aiapi.Problems {
	got := model.Check(provider(p))
	return aiapi.Problems{ID: got.ID, Name: got.Name, Protocol: got.Protocol, BaseURL: got.BaseURL, Env: got.Env, Models: got.Models}
}

func (s *Service) SaveProvider(p aiapi.Provider) error {
	cfg := s.cfg
	cfg.Providers = append([]model.Provider(nil), cfg.Providers...)
	replaced := false
	for i, old := range cfg.Providers {
		if old.ID == p.ID {
			cfg.Providers[i] = provider(p)
			replaced = true
			break
		}
	}
	if !replaced {
		cfg.Providers = append(cfg.Providers, provider(p))
	}
	if err := model.SaveConfig(s.file, cfg, s.recovery); err != nil {
		return setupError(err)
	}
	s.cfg = cfg
	s.recovery = nil
	return nil
}

func (s *Service) SetKey(providerID, key string) error {
	return setupError(model.SetKey(providerID, key))
}

func (s *Service) Catalog(providerID string) (aiapi.Catalog, error) {
	if s.on != nil && !s.on() {
		return nil, ErrOff
	}
	client, err := model.NewClient(s.cfg, providerID, "")
	if err != nil {
		return nil, setupError(err)
	}
	return catalog{client, s.life}, nil
}

func setupError(err error) error {
	if err == nil {
		return nil
	}
	return &aiapi.SetupError{Err: err}
}

func requestError(err error) error {
	var port *aiapi.SetupError
	if errors.As(err, &port) {
		return err
	}
	var setup *model.SetupError
	if errors.As(err, &setup) {
		return setupError(err)
	}
	return err
}

type catalog struct {
	aiapi.Catalog
	life context.Context
}

func (c catalog) ListModels(ctx context.Context) ([]string, error) {
	ctx, cancel := linkedContext(ctx, c.life)
	defer cancel()
	ids, err := c.Catalog.ListModels(ctx)
	return ids, requestError(err)
}

func (s *Service) Efforts() []string {
	out := make([]string, len(model.Efforts))
	for i, e := range model.Efforts {
		out[i] = string(e)
	}
	return out
}

func (s *Service) EffortLabel(effort string) string { return model.Effort(effort).Label() }

func (s *Service) bookSelections(st *workspace.Store) (discussion, writingSel workspace.Selection) {
	if s.selections == nil {
		return workspace.Selection{}, workspace.Selection{}
	}
	return s.selections(st)
}

// Model selects a model using the bound selection provider and returns its recorded, traced completer.
func (s *Service) Model(st *workspace.Store, role aiapi.Role) (aiapi.Handle, error) {
	discussion, writingSel := s.bookSelections(st)
	sel := discussion
	if role == aiapi.RoleWriting {
		sel = WritingSelection(discussion, writingSel)
	}
	return s.ModelFor(st, sel, role)
}

// ModelFor selects an explicitly provided model selection for role and returns its recorded, traced completer.
func (s *Service) ModelFor(st *workspace.Store, sel workspace.Selection, role aiapi.Role) (aiapi.Handle, error) {
	if s.on != nil && !s.on() {
		return aiapi.Handle{}, ErrOff
	}
	var missingErr error
	switch role {
	case aiapi.RoleTalk:
		missingErr = ErrChatModel
	case aiapi.RoleWriting:
		missingErr = writing.ErrNoModel
	default:
		return aiapi.Handle{}, setupError(fmt.Errorf("unknown model role %q", role))
	}
	if sel.Provider == "" || sel.Model == "" {
		return aiapi.Handle{}, setupError(missingErr)
	}
	m, err := s.Open(sel, st)
	return aiapi.Handle{Model: aiapi.Model(m.Model), Name: m.Name, Effort: m.Effort, Completer: m}, err
}

// open is the model sel names, with its limits as the services have
// them; each request to it is a line of the AI record of the work st.
func (s *Service) open(sel workspace.Selection, st *workspace.Store) (inference.Model, error) {
	client, err := model.NewClient(s.cfg, sel.Provider, sel.Model)
	if err != nil {
		return inference.Model{}, setupError(err)
	}
	name := (workspace.ModelRef{Provider: sel.Provider, Model: sel.Model}).String()
	return inference.Model{Completer: counted{client, st, name, s.life, s.Trace, s.ErrorText, s.Calls}, Model: s.cfg.Model(sel.Provider, sel.Model),
		Name: name, Effort: model.Effort(sel.Effort)}, nil
}

// counted is a model whose every request goes into the AI record of a
// work, for the purpose its context carries;
// with a trace folder, it also saves full traces.
type counted struct {
	model.Completer
	st    *workspace.Store
	name  string
	life  context.Context
	trace string
	words func(error) string
	calls func() func(aiapi.Call)
}

func (c counted) Complete(ctx context.Context, req model.Request, on func(model.Delta)) (model.Reply, error) {
	var observe func(aiapi.Call)
	if c.calls != nil {
		observe = c.calls()
	}
	start := time.Now()
	ctx, cancel := linkedContext(ctx, c.life)
	defer cancel()
	reply, err := c.Completer.Complete(ctx, req, on)
	p := workspace.PurposeOf(ctx)
	r := workspace.Record{At: start.UTC(), Took: time.Since(start).Milliseconds(), Feature: p.Feature, Chapter: p.Chapter, Talk: p.Talk,
		Model: c.name, Effort: string(req.Effort), Parts: p.Parts, Usage: workspace.Usage(reply.Usage), Outcome: workspace.OutcomeDone}
	switch {
	case err == nil || errors.Is(context.Cause(ctx), workspace.ErrEnough):
	case ctx.Err() != nil:
		r.Outcome = workspace.OutcomeCancelled
	default:
		r.Outcome, r.Error = workspace.OutcomeFailed, err.Error()
		if c.words != nil {
			r.Error = c.words(err)
		}
	}
	// The record is for the author to look at: failing to keep it does
	// not fail the request.
	if observe != nil {
		observe(aiapi.Call{Store: c.st, Record: r})
	}
	if c.trace != "" {
		_ = traced(c.trace, r, req, reply, err)
	}
	return reply, requestError(err)
}

// traced writes request req, its reply and the line r of the record into
// a file of the folder dir, named by its time and feature.
func traced(dir string, r workspace.Record, req model.Request, reply model.Reply, err error) error {
	whole := struct {
		Record  workspace.Record
		Request model.Request
		Reply   model.Reply
		Error   string `json:",omitempty"`
	}{Record: r, Request: req, Reply: reply}
	if err != nil {
		whole.Error = err.Error()
	}
	b, err := json.MarshalIndent(whole, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := r.At.Local().Format("20060102-150405.000000000") + "-" + r.Feature
	for n := 1; ; n++ {
		p := filepath.Join(dir, name+".json")
		if n > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s-%d.json", name, n))
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		return errors.Join(err, f.Close())
	}
}

// writer builds the writer of st with the given effective selection.
func (s *Service) writer(st *workspace.Store, sel workspace.Selection) (*writing.Writer, error) {
	if sel.Provider == "" || sel.Model == "" {
		return nil, setupError(writing.ErrNoModel)
	}
	m, err := s.Open(sel, st)
	if err != nil {
		return nil, err
	}
	return &writing.Writer{Store: st, Model: m}, nil
}

// pen is a writer as aiapi has it.
type pen struct{ w *writing.Writer }

func (p pen) Name() string   { return p.w.Model.Name }
func (p pen) Effort() string { return string(p.w.Model.Effort) }

func (p pen) Predict(ctx context.Context, scene aiapi.Scene) (string, error) {
	text, err := p.w.Predict(ctx, writing.Scene(scene))
	return text, requestError(err)
}

func (p pen) Check(ctx context.Context, chapter string) (workspace.Check, error) {
	check, err := p.w.Check(ctx, chapter)
	return check, requestError(err)
}

func (s *Service) Pen(st *workspace.Store, material aiapi.Material) (aiapi.Pen, error) {
	discussion, writingSel := s.bookSelections(st)
	return s.PenFor(st, WritingSelection(discussion, writingSel), material)
}

// PenFor builds a pen for st using an explicit model selection.
func (s *Service) PenFor(st *workspace.Store, sel workspace.Selection, material aiapi.Material) (aiapi.Pen, error) {
	if s.on != nil && !s.on() {
		return nil, ErrOff
	}
	w, err := s.writer(st, sel)
	if err != nil {
		return nil, err
	}
	w.Material = material
	return pen{w}, nil
}

func (s *Service) MinCheck() int { return writing.MinCheck }

// Close stops requests built by this activation. A stopped service is not reused.
func (s *Service) Close() { s.cancel() }

func linkedContext(ctx, life context.Context) (context.Context, context.CancelFunc) {
	if life == nil {
		return context.WithCancel(ctx)
	}
	linked, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(life, cancel)
	if life.Err() != nil {
		cancel()
	}
	return linked, func() { stop(); cancel() }
}

// BindCalls installs the request observer factory before publishing the service.
// The factory and returned observer run on the calling worker.
func (s *Service) BindCalls(fn func() func(aiapi.Call)) { s.Calls = fn }

// Writer adapts a selected public handle to the internal writing implementation.
func (s *Service) Writer(st *workspace.Store, h aiapi.Handle, material aiapi.Material) aiapi.Pen {
	return pen{&writing.Writer{Store: st, Model: inference.Model{Model: model.Model(h.Model), Name: h.Name, Effort: h.Effort, Completer: h.Completer}, Material: material}}
}
