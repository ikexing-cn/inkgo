package backend

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"writer/modules/ai/inference"
	"writer/modules/ai/model"
	"writer/workspace"
)

type replies []model.Reply

func (r *replies) Complete(ctx context.Context, req model.Request, on func(model.Delta)) (model.Reply, error) {
	next := (*r)[0]
	*r = (*r)[1:]
	if err := ctx.Err(); err != nil {
		return next, err
	}
	if next.Text == "" {
		return next, errors.New("服务不可用")
	}
	return next, nil
}

type failingRequest struct{ err error }

func (f failingRequest) Complete(context.Context, model.Request, func(model.Delta)) (model.Reply, error) {
	return model.Reply{}, f.err
}

func (f failingRequest) ListModels(context.Context) ([]string, error) { return nil, f.err }

func TestProblemsFirstKeepsErrorIdentityAndFieldOrder(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	for _, tc := range []struct {
		problems Problems
		want     error
	}{
		{Problems{}, nil},
		{Problems{ID: first, Name: second}, first},
		{Problems{Name: first, Protocol: second}, first},
		{Problems{Protocol: first, BaseURL: second}, first},
		{Problems{BaseURL: first, Env: second}, first},
		{Problems{Env: first, Models: second}, first},
		{Problems{Models: first}, first},
	} {
		if tc.problems.First() != tc.want {
			t.Errorf("%+v: %v", tc.problems, tc.problems.First())
		}
	}
}

func TestReplySharesBookAndSettingReadsAcrossCallsAndLabels(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "书", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Text: "林晚怕黑"}}}); err != nil {
		t.Fatal(err)
	}
	shared := NewToolShared(st)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			b, err := shared.Book()
			if err != nil || b.Name(id) != "第一章" {
				t.Error(b, err)
			}
			s, err := shared.Setting()
			if err != nil || len(s.Entries) != 1 {
				t.Error(s, err)
			}
			if shared.Named("第一") != "第一章" {
				t.Error("label lost book name")
			}
		})
	}
	wg.Wait()
	st.Close()
	if b, err := shared.Book(); err != nil || b.Name(id) != "第一章" {
		t.Fatal("reread closed store", err)
	}
	if s, err := shared.Setting(); err != nil || len(s.Entries) != 1 {
		t.Fatal("reread closed store", err)
	}
}

func TestSetupErrorsCrossThePort(t *testing.T) {
	st, err := workspace.Create(filepath.Join(t.TempDir(), "work"), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(filepath.Join(t.TempDir(), "bad.json"))
	s.cfg = model.DefaultConfig()
	if err = os.WriteFile(s.file, []byte(`{"schema": [`), 0600); err != nil {
		t.Fatal(err)
	}
	for name, request := range map[string]func() error{
		"config":          s.Reload,
		"service form":    func() error { return s.SaveProvider(Provider{}) },
		"key":             func() error { return s.SetKey("invalid id", "unused") },
		"catalog service": func() error { _, err := s.Catalog("missing"); return err },
		"talk model": func() error {
			_, err := s.Model(st, RoleTalk)
			return err
		},
		"writing model":    func() error { _, err := s.Pen(st, Material{Setting: true, Outline: true}); return err },
		"selected service": func() error { _, err := s.open(workspace.Selection{Provider: "missing", Model: "m"}, st); return err },
	} {
		t.Run(name, func(t *testing.T) {
			err := request()
			var setup *SetupError
			if !errors.As(err, &setup) || setup.Unwrap() == nil || setup.Error() != setup.Unwrap().Error() {
				t.Fatalf("configuration error lost its identity or text: %v", err)
			}
		})
	}
	for _, setup := range []bool{false, true} {
		cause := error(errors.New("模型请求失败"))
		if setup {
			cause = &model.SetupError{Err: cause}
		}
		for name, request := range map[string]func() error{
			"request": func() error {
				c := counted{Completer: failingRequest{cause}, st: st}
				_, err := c.Complete(context.Background(), model.Request{}, nil)
				return err
			},
			"catalog": func() error {
				_, err := (catalog{Catalog: failingRequest{cause}}).ListModels(context.Background())
				return err
			},
		} {
			err := request()
			var config *SetupError
			if errors.As(err, &config) != setup || !errors.Is(err, cause) || err.Error() != cause.Error() {
				t.Fatalf("%s: setup %v: %v", name, setup, err)
			}
		}
	}
	s.BindSwitch(func() bool { return false })
	_, err = s.Catalog("missing")
	var setup *SetupError
	if !errors.Is(err, ErrOff) || errors.As(err, &setup) {
		t.Fatal("turning AI off is not a setup failure", err)
	}
}

func TestModelHandleRecordsEveryOutcomeAndFullTraces(t *testing.T) {
	st, err := workspace.Create(filepath.Join(t.TempDir(), "work"), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	trace := filepath.Join(t.TempDir(), "trace")
	m := counted{&replies{
		{Text: "好。", Usage: model.Usage{Input: 1_000_000, CacheRead: 500_000, Output: 1000}},
		{Usage: model.Usage{Input: 1000}},
		{Text: "取消了。"},
		{Text: "够了。", Usage: model.Usage{Input: 10, Output: 2}},
	}, st, "deepseek/deepseek-flash", nil, trace, nil, func() func(Call) { return func(call Call) { _ = call.Store.Log(call.Record) } }}
	service := New("")
	service.BindSelections(func(*workspace.Store) (workspace.Selection, workspace.Selection) {
		return workspace.Selection{Provider: "deepseek", Model: "deepseek-flash"}, workspace.Selection{}
	})
	service.Open = func(workspace.Selection, *workspace.Store) (inference.Model, error) {
		return inference.Model{Completer: m}, nil
	}
	handle, err := service.Model(st, RoleTalk)
	if err != nil {
		t.Fatal(err)
	}
	parts := []workspace.Part{{Name: workspace.PartRules, Tokens: 900}, {Name: workspace.PartTalk, Tokens: 4000}}
	talk := workspace.WithPurpose(context.Background(), workspace.Purpose{Feature: workspace.FeatureTalk, Talk: "s1", Parts: parts})
	handle.Completer.Complete(talk, model.Request{System: "讨论的规则全文", Effort: model.EffortHigh}, nil)
	check := workspace.WithPurpose(context.Background(), workspace.Purpose{Feature: workspace.FeatureCheck, Chapter: "c1"})
	handle.Completer.Complete(check, model.Request{}, nil)
	gone, cancel := context.WithCancel(check)
	cancel()
	handle.Completer.Complete(gone, model.Request{}, nil)
	enough, stop := context.WithCancelCause(workspace.WithPurpose(context.Background(), workspace.Purpose{Feature: workspace.FeatureContinue, Chapter: "c1"}))
	stop(workspace.ErrEnough)
	handle.Completer.Complete(enough, model.Request{Effort: model.EffortNone}, nil)

	got, err := st.Records()
	if err != nil || len(got) != 4 {
		t.Fatalf("recorded %+v %v", got, err)
	}
	if r := got[0]; r.Feature != workspace.FeatureTalk || r.Talk != "s1" || r.Model != "deepseek/deepseek-flash" || r.Effort != "high" ||
		!slices.Equal(r.Parts, parts) || r.Usage.Input != 1_000_000 || r.Outcome != workspace.OutcomeDone || r.At.IsZero() {
		t.Errorf("the talk: %+v", r)
	}
	if r := got[1]; r.Feature != workspace.FeatureCheck || r.Chapter != "c1" || r.Outcome != workspace.OutcomeFailed || r.Error != "服务不可用" || r.Usage.Input != 1000 {
		t.Errorf("the failed check: %+v", r)
	}
	if r := got[2]; r.Outcome != workspace.OutcomeCancelled || r.Error != "" {
		t.Errorf("the cancelled check: %+v", r)
	}
	if r := got[3]; r.Feature != workspace.FeatureContinue || r.Outcome != workspace.OutcomeDone || r.Effort != "none" {
		t.Errorf("the sentence taken: %+v", r)
	}
	if b, err := os.ReadFile(filepath.Join(st.Root(), "ext/usage/ai-log.jsonl")); err != nil || strings.Contains(string(b), "规则全文") || strings.Contains(string(b), "好。") {
		t.Errorf("the record holds the text: %s %v", b, err)
	}
	files, err := os.ReadDir(trace)
	if err != nil || len(files) != 4 || !strings.HasSuffix(files[0].Name(), "-talk.json") {
		t.Fatalf("traced %v %v", files, err)
	}
	if b, _ := os.ReadFile(filepath.Join(trace, files[0].Name())); !strings.Contains(string(b), "讨论的规则全文") || !strings.Contains(string(b), "好。") {
		t.Errorf("the trace lacks the request or its reply: %s", b)
	}
	filepath.WalkDir(st.Root(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, "-talk.json") {
			t.Errorf("traced into the work: %s", p)
		}
		return err
	})
}

func TestOffBuildsNothing(t *testing.T) {
	st, err := workspace.Create(filepath.Join(t.TempDir(), "work"), "测试作品", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New("")
	s.BindSelections(func(*workspace.Store) (workspace.Selection, workspace.Selection) {
		return workspace.Selection{Provider: "deepseek", Model: "deepseek-flash"}, workspace.Selection{}
	})
	var built atomic.Int32
	s.Open = func(workspace.Selection, *workspace.Store) (inference.Model, error) {
		built.Add(1)
		return inference.Model{}, nil
	}
	on := false
	s.BindSwitch(func() bool { return on })
	if _, err := s.Catalog("deepseek"); !errors.Is(err, ErrOff) {
		t.Fatalf("catalog: %v", err)
	}
	if _, err := s.Model(st, RoleTalk); !errors.Is(err, ErrOff) {
		t.Fatalf("talk: %v", err)
	}
	if _, err := s.Pen(st, Material{Setting: true, Outline: true}); !errors.Is(err, ErrOff) {
		t.Fatalf("pen: %v", err)
	}
	if n := built.Load(); n != 0 {
		t.Fatalf("built %d with the AI off", n)
	}
	on = true
	if _, err := s.Pen(st, Material{Setting: true, Outline: true}); err != nil {
		t.Fatal(err)
	}
	if n := built.Load(); n != 1 {
		t.Fatalf("built %d with the AI on again", n)
	}
}

func TestFailedRequestIsRecordedInTheWordsTheAuthorSaw(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "Book", "Fantasy", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	words := func(err error) string { return "shown: " + err.Error() }
	c := counted{Completer: failingRequest{errors.New("model: refused")}, st: st, name: "deepseek/deepseek-flash", words: words, calls: func() func(Call) { return func(call Call) { _ = call.Store.Log(call.Record) } }}
	ctx := workspace.WithPurpose(context.Background(), workspace.Purpose{Feature: workspace.FeatureCheck, Chapter: "c1"})
	if _, err := c.Complete(ctx, model.Request{}, nil); err == nil {
		t.Fatal("the failure was lost")
	}
	records, err := st.Records()
	if err != nil || len(records) != 1 || records[0].Error != "shown: model: refused" {
		t.Fatal(records, err)
	}
}

func TestExplicitSelectionsAndCorruptConfigRecovery(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "Book", "Fantasy", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	gotSel := WritingSelection(
		workspace.Selection{Provider: "deepseek", Model: "deepseek-flash", Effort: "high"},
		workspace.Selection{Effort: "low"},
	)
	if gotSel != (workspace.Selection{Provider: "deepseek", Model: "deepseek-flash", Effort: "low"}) {
		t.Fatalf("WritingSelection fallback = %+v", gotSel)
	}
	explicit := workspace.Selection{Provider: "kimi", Model: "kimi-k3", Effort: "max"}
	if got := WritingSelection(workspace.Selection{Provider: "deepseek", Model: "deepseek-flash"}, explicit); got != explicit {
		t.Fatalf("WritingSelection explicit = %+v", got)
	}

	dir := t.TempDir()
	aiPath := filepath.Join(dir, "ai.json")
	corrupt := []byte(`{"schema":99}`)
	if err := os.WriteFile(aiPath, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	s := New(aiPath)
	if err := s.Reload(); err == nil {
		t.Fatal("expected error loading corrupt ai.json")
	}
	if err := s.SaveProvider(Provider{ID: "local", Name: "Local", BaseURL: "http://localhost:11434/v1", Protocol: "chat"}); err != nil {
		t.Fatalf("SaveProvider after corrupt Reload: %v", err)
	}
	if backup, err := os.ReadFile(aiPath + ".unreadable"); err != nil || string(backup) != string(corrupt) {
		t.Fatalf(".unreadable = (%q, %v), want %q", backup, err, corrupt)
	}

	var opened []workspace.Selection
	s.Open = func(sel workspace.Selection, _ *workspace.Store) (inference.Model, error) {
		opened = append(opened, sel)
		return inference.Model{Name: sel.Provider + "/" + sel.Model, Effort: model.Effort(sel.Effort)}, nil
	}
	if _, err := s.ModelFor(st, workspace.Selection{}, RoleTalk); err == nil {
		t.Fatal("expected error for empty talk selection")
	}
	if _, err := s.PenFor(st, workspace.Selection{}, Material{}); err == nil {
		t.Fatal("expected error for empty writing selection")
	}
	h, err := s.ModelFor(st, explicit, RoleTalk)
	if err != nil || h.Name != "kimi/kimi-k3" || h.Effort != model.EffortMax {
		t.Fatalf("ModelFor = (%+v, %v)", h, err)
	}
	p, err := s.PenFor(st, gotSel, Material{Setting: true})
	if err != nil || p.Name() != "deepseek/deepseek-flash" || p.Effort() != "low" {
		t.Fatalf("PenFor = (%v, %v)", p, err)
	}
	if len(opened) != 2 || opened[0] != explicit || opened[1] != gotSel {
		t.Fatalf("opened selections = %+v", opened)
	}
}
