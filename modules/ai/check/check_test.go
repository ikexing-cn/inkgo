package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/book"
	"writer/desk/kit"
	"writer/editor"
	"writer/internal/testtmp"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/modules/ai/inference"
	"writer/modules/ai/model"
	"writer/modules/ai/writing"
	"writer/workspace"
)

func TestMain(m *testing.M) { testtmp.Main(m) }

type checkFunc func(context.Context, string) (workspace.Check, error)

func (c checkFunc) Check(ctx context.Context, chapter string) (workspace.Check, error) {
	return c(ctx, chapter)
}

type stubJobs struct {
	modules.Host
	st      *workspace.Store
	content *book.Book
	story   modules.StoryAPI
	chID    string
	ed      *editor.Editor
	writing bool
}

func (s *stubJobs) Store() *workspace.Store               { return s.st }
func (s *stubJobs) Content() *book.Book                   { return s.content }
func (s *stubJobs) Story() modules.StoryAPI               { return s.story }
func (s *stubJobs) Colors() *kit.Palette                  { return &kit.Palette{Theme: &ui.Theme{}} }
func (s *stubJobs) Selected() (string, bool, bool)        { return s.chID, false, false }
func (s *stubJobs) Writing() bool                         { return s.writing }
func (s *stubJobs) Chapter() (string, *editor.Editor, bool) { return s.chID, s.ed, s.ed != nil }
func (s *stubJobs) ChapterState() modules.ChapterState    { return modules.ChapterState{} }
func (s *stubJobs) Run(work func(context.Context))        { go work(context.Background()) }

type requestBackend struct {
	backend.Backend
	handle inference.Model
	roles  []backend.Role
}

func (b *requestBackend) Model(_ *workspace.Store, role backend.Role) (backend.Handle, error) {
	b.roles = append(b.roles, role)
	return backend.Handle{Model: backend.Model(b.handle.Model), Name: b.handle.Name, Effort: b.handle.Effort, Completer: b.handle}, nil
}

type requestStory struct {
	modules.StoryAPI
	entries []workspace.Entry
}

func (requestStory) LoreEnabled() bool                        { return true }
func (m requestStory) Entries() ([]workspace.Entry, bool)     { return m.entries, true }
func (requestStory) HasOutlines() bool                        { return true }
func (requestStory) Outline(string) (string, bool)            { return "", true }
func (requestStory) Hooks() ([]workspace.Foreshadow, bool)    { return nil, false }

type requestCapture struct{ requests []model.Request }

func (c *requestCapture) Complete(_ context.Context, r model.Request, on func(model.Delta)) (model.Reply, error) {
	c.requests = append(c.requests, r)
	if on != nil {
		on(model.Delta{Text: `{"findings":[]}`})
	}
	return model.Reply{Text: `{"findings":[]}`}, nil
}

func TestCheckRunnerKeepsItsMailboxAndCancellation(t *testing.T) {
	started := make(chan context.Context, 1)
	release := make(chan struct{})
	old := make(chan checkDone, 1)
	c := checkRunner{host: &stubJobs{}, Done: old}
	store := new(workspace.Store)
	c.start(checkFunc(func(ctx context.Context, chapter string) (workspace.Check, error) {
		started <- ctx
		<-release
		return workspace.Check{Of: chapter}, nil
	}), store, "chapter", ui.Services{})
	var ctx context.Context
	select {
	case ctx = <-started:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("check did not start")
	}
	c.Done = make(chan checkDone, 1)
	c.stop()
	close(release)
	select {
	case got := <-old:
		if got.Chapter != "chapter" || got.Store != store || got.Check.Of != "chapter" || !errors.Is(got.Err, context.Canceled) || ctx.Err() != context.Canceled {
			t.Fatal(got, ctx.Err())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("check did not return to its original mailbox")
	}
	select {
	case got := <-c.Done:
		t.Fatal("a running check used a replacement mailbox", got)
	default:
	}
}

func TestCheckRunnerReturnsItsResult(t *testing.T) {
	wantErr := errors.New("model failed")
	for _, err := range []error{nil, wantErr} {
		c := checkRunner{host: &stubJobs{}}
		contexts := make(chan context.Context, 1)
		c.start(checkFunc(func(ctx context.Context, chapter string) (workspace.Check, error) {
			contexts <- ctx
			return workspace.Check{Of: chapter}, err
		}), nil, "chapter", ui.Services{})
		select {
		case got := <-c.Done:
			if got.Check.Of != "chapter" || got.Err != err || (<-contexts).Err() != context.Canceled {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			c.stop()
			t.Fatal("check did not return")
		}
	}
}

func TestCheckRunnerFinishedDoesNotBlock(t *testing.T) {
	c := checkRunner{host: &stubJobs{}}
	c.stop()
	if got, ok := c.finished(); ok || got.Chapter != "" || got.Store != nil || got.Err != nil {
		t.Fatal("an idle runner returned a result", got, ok)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Cancel = cancel
	c.Done = make(chan checkDone, 1)
	c.Done <- checkDone{Chapter: "old-work"}
	if got, ok := c.finished(); !ok || got.Chapter != "old-work" || c.Cancel != nil || ctx.Err() != nil {
		t.Fatal("the runner did not hand back its result", got, ok)
	}
	if _, ok := c.finished(); ok {
		t.Fatal("a result was returned twice")
	}
}

func TestAlikeHoldToOneSentence(t *testing.T) {
	const text = "主角，二十六岁，旧城电力局的路灯维修工。怕黑，天黑以后不进没有灯的巷子。左撇子。"
	for _, c := range []struct {
		x, y string
		want bool
	}{
		{"怕黑", "天黑以后不进没有灯的巷子", true},
		{"怕黑", "怕黑，天黑以后", true},
		{"怕黑", "左撇子", false},
		{"路灯维修工", "左撇子", false},
		{"左撇子", "", true},
		{"左撇子", "右撇子", true},
	} {
		if got := overlap(text, c.x, c.y); got != c.want {
			t.Errorf("%s / %s: %v", c.x, c.y, got)
		}
	}
}

func TestQuotedMeasure(t *testing.T) {
	a := &Panel{host: &stubJobs{}}
	spans := a.quoted(strings.Repeat("甲", 121)+"关键"+strings.Repeat("a", 121), "关键")
	if len(spans) != 3 || spans[0].Text != "…"+strings.Repeat("甲", 120) || spans[1].Text != "关键" || spans[2].Text != strings.Repeat("a", 120)+"…" {
		t.Fatalf("quoted = %+v", spans)
	}
}

func TestAllOnCheckUsesWritingModelAndPreservesRequestBytes(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "book", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.NewChapter("", "第一章", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.WriteChapter(id, strings.Repeat("她蹲下去拧开灯座。", 30), nil); err != nil {
		t.Fatal(err)
	}
	if _, err = st.Revise(workspace.Revision{By: workspace.ByAuthor, Ops: []workspace.Op{{Op: workspace.OpAdd, Place: workspace.PlaceBody, Category: "人物", Names: []string{"林晚"}, Text: "林晚怕黑"}}}); err != nil {
		t.Fatal(err)
	}
	capture := &requestCapture{}
	handle := inference.Model{Completer: capture, Model: model.Builtin("deepseek-flash"), Name: "deepseek/deepseek-flash", Effort: model.EffortHigh}
	b := &requestBackend{Backend: backend.New(""), handle: handle}
	setting, err := st.Setting()
	if err != nil {
		t.Fatal(err)
	}
	p := Panel{}
	p.Init(&stubJobs{st: st, content: book.Open(st), story: requestStory{entries: setting.Entries}}, b)
	p.Start()
	legacy := &writing.Writer{Store: st, Model: handle, Material: backend.Material{Setting: true, Outline: true}}
	if _, err = legacy.Check(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	next, err := p.pen()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = next.Check(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(b.roles) != 1 || b.roles[0] != backend.RoleWriting {
		t.Fatal(b.roles)
	}
	before, _ := json.Marshal(capture.requests[0])
	after, _ := json.Marshal(capture.requests[1])
	if !bytes.Equal(before, after) {
		t.Fatalf("request bytes changed\nbefore: %s\nafter: %s", before, after)
	}
}

func TestNilStoryDisablesChecksGracefully(t *testing.T) {
	st, err := workspace.Create(t.TempDir(), "book", "网文", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := Panel{}
	p.Init(&stubJobs{st: st, content: book.Open(st), story: nil}, backend.New(""))
	p.Start()
	if p.checksOn() {
		t.Fatal("expected checksOn() = false when StoryAPI is nil")
	}
	if _, ok := p.PendingGroup(); ok {
		t.Fatal("expected no pending group when StoryAPI is nil")
	}
	if got := p.MarginSource().Notes("ch1", "text"); len(got) != 0 {
		t.Fatalf("expected no margin items when StoryAPI is nil, got %+v", got)
	}
}
