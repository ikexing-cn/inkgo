package usage

import (
	"testing"
	"time"

	"writer/desk/book"
	"writer/desk/kit"
	"writer/internal/testtmp"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type stubHost struct {
	modules.Host
	st *workspace.Store
}

func (h *stubHost) Store() *workspace.Store           { return h.st }
func (h *stubHost) Content() *book.Book               { return nil }
func (h *stubHost) Colors() *kit.Palette              { return &kit.Palette{} }
func (h *stubHost) ChapterTitle(id string) (string, bool) {
	return id, true
}

func TestRecordCallAndFilter(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var v View
	v.Init(&stubHost{st: st}, nil)
	v.Start()

	rec := workspace.Record{
		At:      time.Now().UTC(),
		Feature: workspace.FeatureTalk,
		Model:   "ds/chat",
		Outcome: workspace.OutcomeDone,
		Usage:   workspace.Usage{Input: 100, Output: 20},
	}
	v.RecordCall(backend.Call{Store: st, Record: rec})

	got, err := st.Records()
	if err != nil || len(got) != 1 || got[0].Model != "ds/chat" {
		t.Fatalf("records = (%+v, %v)", got, err)
	}

	v.Record.load(append(got, workspace.Record{Feature: workspace.FeatureCheck, Model: "ds/chat", Outcome: workspace.OutcomeDone}))
	if rows := v.Record.filtered(); len(rows) != 2 {
		t.Fatalf("all rows = %v", rows)
	}
	v.Record.Only = 1 // talk
	if rows := v.Record.filtered(); len(rows) != 1 || rows[0] != 0 {
		t.Fatalf("filtered talk rows = %v", rows)
	}

	v.Stop()
	v.RecordCall(backend.Call{Store: st, Record: rec})
	gotAfterStop, err := st.Records()
	if err != nil || len(gotAfterStop) != 1 {
		t.Fatalf("records after Stop = (%+v, %v)", gotAfterStop, err)
	}
}
