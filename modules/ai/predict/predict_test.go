package predict

import (
	"context"
	"errors"
	"testing"

	"writer/internal/testtmp"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type stubPen struct {
	name, effort string
	text         string
	err          error
	seen         backend.Scene
}

func (p *stubPen) Name() string   { return p.name }
func (p *stubPen) Effort() string { return p.effort }
func (p *stubPen) Predict(_ context.Context, scene backend.Scene) (string, error) {
	p.seen = scene
	return p.text, p.err
}
func (p *stubPen) Check(context.Context, string) (workspace.Check, error) {
	return workspace.Check{}, nil
}

type stubBackend struct {
	backend.Backend
	providers []backend.Provider
	pen       backend.Pen
	penErr    error
	lastMat   backend.Material
}

func (b *stubBackend) Providers() []backend.Provider { return b.providers }
func (b *stubBackend) Pen(_ *workspace.Store, mat backend.Material) (backend.Pen, error) {
	b.lastMat = mat
	if b.penErr != nil {
		return nil, b.penErr
	}
	return b.pen, nil
}

type stubHost struct {
	modules.Host
	st         *workspace.Store
	discussion workspace.Selection
	writing    workspace.Selection
	story      modules.StoryAPI
}

func (h *stubHost) Store() *workspace.Store { return h.st }
func (h *stubHost) ModelSelections() (workspace.Selection, workspace.Selection) {
	return h.discussion, h.writing
}
func (h *stubHost) SaveModelSelections(d, w workspace.Selection) error {
	h.discussion, h.writing = d, w
	return nil
}
func (h *stubHost) Story() modules.StoryAPI { return h.story }

func TestKeepPenAndPredictWithNilStoryAndStop(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	sp := &stubPen{name: "ds/chat", text: "接下来的句子。"}
	sb := &stubBackend{providers: []backend.Provider{{ID: "ds"}}, pen: sp}
	sh := &stubHost{
		st:         st,
		discussion: workspace.Selection{Provider: "ds", Model: "chat"},
		writing:    workspace.Selection{Provider: "ds", Model: "chat", Effort: "low"},
	}

	auto := false
	var v View
	v.Init(sh, sb, func() bool { return auto }, func(val bool) { auto = val })
	v.Start()
	if got := v.Choices(); got.PenProvider != "ds" || got.PenModel != "chat" || got.PenEffort != "low" {
		t.Fatalf("choices = %+v", got)
	}

	v.KeepPen()
	if sb.lastMat != (backend.Material{}) {
		t.Fatalf("material with nil story = %+v", sb.lastMat)
	}
	prov := v.Prediction()
	if prov.Note() != "ds/chat" || !prov.OnDemand() {
		t.Fatalf("prediction note=%q ondemand=%v", prov.Note(), prov.OnDemand())
	}
	auto = true
	if prov.OnDemand() {
		t.Fatal("OnDemand should be false when auto is true")
	}

	got, err := v.Predict(context.Background(), "ch1", "雨停了。")
	if err != nil || got != "接下来的句子。" || sp.seen.Chapter != "ch1" || sp.seen.Before != "雨停了。" {
		t.Fatalf("predict = (%q, %v), seen=%+v", got, err, sp.seen)
	}

	v.Stop()
	got, err = v.Predict(context.Background(), "ch1", "雨停了。")
	if err != nil || got != "" {
		t.Fatalf("after Stop predict = (%q, %v)", got, err)
	}
	if prov.Note() != "" {
		t.Fatalf("note after Stop = %q", prov.Note())
	}

	v.Choices().PenProvider = "kimi"
	v.Choices().PenModel = "k3"
	if err := v.SaveChoices(); err != nil {
		t.Fatal(err)
	}
	if sh.writing.Provider != "kimi" || sh.writing.Model != "k3" {
		t.Fatalf("saved writing = %+v", sh.writing)
	}

	sb.penErr = errors.New("off")
	v.Invalidate()
	v.KeepPen()
	if v.Writer.Load() != nil || v.Err == nil {
		t.Fatal("expected cleared Writer on pen error")
	}
}
