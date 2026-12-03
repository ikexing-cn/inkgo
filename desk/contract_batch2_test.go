package desk

import (
	"context"
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"writer/modules"
	"writer/modules/ai/backend"
)

type testWorkerMod struct {
	id      string
	onStart func(modules.Host)
	onStop  func()
	host    modules.Host
}

func (m *testWorkerMod) Meta() modules.Meta { return modules.Meta{ID: m.id} }
func (m *testWorkerMod) Init(h modules.Host) error {
	m.host = h
	return nil
}
func (m *testWorkerMod) Start(*modules.Session) error {
	if m.onStart != nil {
		m.onStart(m.host)
	}
	return nil
}
func (m *testWorkerMod) Stop() {
	if m.onStop != nil {
		m.onStop()
	}
}
func (m *testWorkerMod) SaveState() {}

func TestFrameCallbackFailuresSettle(t *testing.T) {
	for _, kind := range []string{"guard", "session"} {
		t.Run(kind, func(t *testing.T) {
			var session *modules.Session
			done := make(chan struct{})
			mod := &testWorkerMod{
				id: "worker",
			}
			a := newTestApp(backend.New(""), &testModule{
				meta: modules.Meta{ID: "worker"},
				startFn: func(s *modules.Session) error {
					session = s
					return nil
				},
			})
			defer a.Close()
			_ = mod
			if kind == "guard" {
				_ = a.modules.Guard("worker", "callback", func() { panic("callback") })
			} else {
				session.Go(func(context.Context) {
					defer close(done)
					panic("worker")
				})
				<-done
			}
			stillTester(func(c *ui.Context) { a.moduleFrame(c); a.poll() }, 64, 64)
			if len(a.modules.Errors("worker")) == 0 || a.errorText() == "" {
				t.Fatal("failure not recorded", a.modules.Errors("worker"), a.errorText())
			}
		})
	}
}

func TestRequestCompletionClearsOwnershipBeforeApply(t *testing.T) {
	var host modules.Host
	mod := &testWorkerMod{
		id:      "worker",
		onStart: func(h modules.Host) { host = h },
	}
	a := newTestApp(backend.New(""), mod)
	defer a.Close()
	applied := false
	host.Request(ui.Services{}, "request", func(context.Context) (func(), error) {
		return func() {
			if a.busy != "" || a.cancel != nil {
				t.Error("ownership retained during apply")
			}
			applied = true
		}, nil
	})
	awaitJob(t, a)
	a.poll()
	if !applied || a.busy != "" {
		t.Fatal("completion not applied")
	}
}

func TestCloseSettlesExtensionRequestAndClosesStore(t *testing.T) {
	var host modules.Host
	mod := &testWorkerMod{
		id:      "worker",
		onStart: func(h modules.Host) { host = h },
	}
	a := newTestApp(backend.New(""), mod)
	requireExtension(t, a.Open(extensionBook(t)))
	store := a.Store
	started := make(chan struct{})
	stopped := make(chan struct{})
	host.Request(ui.Services{}, "request", func(ctx context.Context) (func(), error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return func() { t.Error("closed request applied") }, nil
	})
	<-started
	requireExtension(t, a.Close())
	select {
	case <-stopped:
	default:
		t.Fatal("worker not joined")
	}
	awaitJob(t, a)
	a.poll()
	if a.busy != "" || a.cancel != nil {
		t.Fatal("request not settled")
	}
	if _, err := store.Chapters(); err == nil {
		t.Fatal("store remains open")
	}
}

func TestExtensionHelpOrderSurvivesLocaleChange(t *testing.T) {
	a, _, _ := fixture(t)
	tag := "zh-Hans"
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(testLocale) })
	var before []string
	var texts []string
	for _, locale := range []string{"zh-Hans", "en", "zh-Hans"} {
		tag = locale
		a.LocaleChanged()
		a.syncModules()
		var ids, labels []string
		for _, row := range a.modViews.help {
			ids = append(ids, row.id)
			labels = append(labels, row.does())
		}
		for _, pair := range [][2]string{{"save", "find"}, {"continue", "accept-drop"}} {
			left, right := slices.Index(ids, pair[0]), slices.Index(ids, pair[1])
			if left < 0 || right != left+1 {
				t.Fatalf("%s: %v not adjacent in %v", locale, pair, ids)
			}
		}
		if before != nil && !slices.Equal(before, ids) {
			t.Fatal("locale reordered help", ids)
		}
		if locale == "en" && slices.Equal(texts, labels) {
			t.Fatal("locale did not change help text")
		}
		before, texts = ids, labels
	}
}
