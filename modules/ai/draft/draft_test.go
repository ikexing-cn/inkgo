package draft

import (
	"testing"

	"writer/desk/book"
	"writer/editor"
	"writer/internal/testtmp"
	"writer/modules"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type stubStory struct {
	modules.StoryAPI
	outlines bool
}

func (s stubStory) OutlinesEnabled() bool { return s.outlines }

type stubHost struct {
	modules.Host
	st      *workspace.Store
	content *book.Book
	story   modules.StoryAPI
	chID    string
	ed      *editor.Editor
	flushed bool
}

func (h *stubHost) Store() *workspace.Store               { return h.st }
func (h *stubHost) Content() *book.Book                   { return h.content }
func (h *stubHost) Story() modules.StoryAPI               { return h.story }
func (h *stubHost) Chapter() (string, *editor.Editor, bool) { return h.chID, h.ed, h.ed != nil }
func (h *stubHost) Flush()                                { h.flushed = true }

func TestDraftNoteAndCommandAvailability(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "Book", "Novel", workspace.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chID, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.WriteOutline(chID, "雨夜开端。"); err != nil {
		t.Fatal(err)
	}
	b := book.Open(st)

	sh := &stubHost{
		st:      st,
		content: b,
		story:   stubStory{outlines: true},
		chID:    chID,
		ed:      editor.New(editor.NewDoc("正文"), editor.Options{}),
	}
	var v View
	v.Init(sh, nil)
	v.DraftContext = func() (ContextInfo, error) {
		return ContextInfo{Tokens: 1200, Previous: true, VolumeChapters: true, Cards: 2}, nil
	}

	if !v.Command().Can() {
		t.Fatal("expected draft command enabled with outline")
	}
	v.OpenDraft()
	if !v.Open || !sh.flushed || v.Note == "" {
		t.Fatalf("OpenDraft state: open=%v flushed=%v note=%q", v.Open, sh.flushed, v.Note)
	}

	// Graceful nil StoryAPI disables draft command.
	sh.story = nil
	if v.Command().Can() {
		t.Fatal("expected draft command disabled when StoryAPI is nil")
	}
	v.Stop()
	if v.Open || v.Note != "" {
		t.Fatal("expected Stop to reset dialog")
	}
}
