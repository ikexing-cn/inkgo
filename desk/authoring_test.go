package desk

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/editor"
	"writer/modules"
	"writer/modules/ai/backend"
	"writer/workspace"
)

func TestAuthoringDrawAndMenuPointsIsolateFailure(t *testing.T) {
	for _, point := range []string{"beside", "menu"} {
		t.Run(point, func(t *testing.T) {
			calls := 0
			fake := &testModule{meta: modules.Meta{ID: "fake"}}
			if point == "beside" {
				fake.beside = []modules.DrawItem{{ID: "body", Draw: func(c *ui.Context) { calls++; ui.Text(c, "partial"); panic("bad draw") }}}
			} else {
				fake.selMenus = []modules.SelectionMenu{{Actions: []modules.SelectionAction{{Label: "bad"}}}}
				// Fail inside pane button/menu builder using Guard directly via selection menu.
				_ = fake
			}
			a := newTestApp(backend.New(""), append(testModules(), fake)...)
			defer a.Close()
			requireExtension(t, a.Open(extensionBook(t)))
			if point == "beside" {
				tt := stillTester(func(c *ui.Context) { a.besideItems(c) }, 1266, 780)
				tt.Frame()
				tt.Frame()
				if calls == 0 || len(a.modules.Errors("fake")) != calls {
					t.Fatal(calls, a.modules.Errors("fake"))
				}
				if tt.HasText("partial") {
					t.Fatal("partial draw remained visible")
				}
			} else {
				failMod := &testMenuPanicMod{id: "fakemenu", calls: &calls}
				b := newTestApp(backend.New(""), append(testModules(), failMod)...)
				defer b.Close()
				requireExtension(t, b.Open(extensionBook(t)))
				tt := stillTester(func(c *ui.Context) {
					state := kit.MenuState{Owner: "fakemenu", X: 10, Y: 10}
					state.MenuAt(c, b.pal, "fakemenu", func(m *kit.Menu) { b.selectionMenus(m, "name") })
				}, 1266, 780)
				tt.Frame()
				if calls == 0 || len(b.modules.Errors("fakemenu")) != calls {
					t.Fatal(calls, b.modules.Errors("fakemenu"))
				}
			}
		})
	}
}

type testMenuPanicMod struct {
	testModule
	id    string
	calls *int
}

func (m *testMenuPanicMod) Meta() modules.Meta { return modules.Meta{ID: m.id} }
func (m *testMenuPanicMod) SelectionMenus(string) []modules.SelectionMenu {
	*m.calls++
	panic("bad menu")
}

func TestEntryNavigationIsOptional(t *testing.T) {
	a := &App{}
	if a.entryNavigation(func(modules.StoryAPI) { t.Fatal("missing service called") }) {
		t.Fatal("missing service available")
	}
}

func TestSearchBookAndRevisionServicesAreDirectFrameCapabilities(t *testing.T) {
	a, tt, _ := writingFixture(t, "林晚")
	h := deskHost{a}
	frame := stillTester(func(c *ui.Context) {
		if h.CountText("林晚") != 1 {
			t.Fatal("live text search")
		}
		h.Flashed("none")
		h.ClearFlash("none")
		if err := h.Refresh(); err != nil {
			t.Fatal(err)
		}
		h.FindInChapter(a.write.node, "林晚")
		ui.Text(c, "frame capability")
	}, 1266, 780)
	frame.Frame()
	tt.Frame()
}

type testMarksPanicMod struct {
	testModule
	calls *int
}

func (m *testMarksPanicMod) Decorations() *modules.ProseMarkProvider {
	return &modules.ProseMarkProvider{
		Revision: func() uint64 { return 1 },
		Marks: func(string, string) []editor.Decoration {
			*m.calls++
			panic("marks failed")
		},
	}
}

func TestProseDecorationsUseGuardAndIsolateFailures(t *testing.T) {
	calls := 0
	fake := &testMarksPanicMod{testModule: testModule{meta: modules.Meta{ID: "fakemarks"}}, calls: &calls}
	a := newTestApp(backend.New(""), append(testModules(), fake)...)
	defer a.Close()
	requireExtension(t, a.Open(extensionBook(t)))
	id, err := a.book.NewChapter("", "chapter", false)
	if err != nil {
		t.Fatal(err)
	}
	a.openNode(id)
	a.page = pageWrite
	tt := stillTester(func(c *ui.Context) {
		a.feedMarks()
		ui.Text(c, "host alive")
	}, 1266, 780)
	tt.Frame()
	if calls != 1 || len(a.modules.Errors("fakemarks")) != 1 {
		t.Fatal(calls, a.modules.Errors("fakemarks"))
	}
	if !tt.HasText("host alive") {
		t.Fatal("host stopped")
	}
}

type panicStoryMod struct {
	testModule
	modules.StoryAPI
}

func (m *panicStoryMod) Meta() modules.Meta            { return modules.Meta{ID: "story"} }
func (m *panicStoryMod) OpenEntry(workspace.Entry)     { panic("entry navigation failed") }
func (m *panicStoryMod) LoreEnabled() bool             { return true }
func (m *panicStoryMod) OutlinesEnabled() bool         { return false }
func (m *panicStoryMod) MarksEnabled() bool            { return false }

func TestEntryNavigationGuardsTheProvidersOwner(t *testing.T) {
	reg, err := modules.NewRegistry(modules.RegistryOptions{}, nil, &panicStoryMod{}, &testModule{meta: modules.Meta{ID: "healthy"}})
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	requireExtension(t, reg.Open(""))
	a := &App{modules: reg}
	tt := stillTester(func(c *ui.Context) {
		a.entryNavigation(func(s modules.StoryAPI) { s.OpenEntry(workspace.Entry{}) })
		ui.Text(c, "host alive")
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	if len(reg.Errors("story")) == 0 || !reg.Enabled("healthy") || !tt.HasText("host alive") {
		t.Fatal(reg.Errors("story"), reg.Enabled("healthy"))
	}
}

func TestPaneBadgeQueriesUseGuard(t *testing.T) {
	fake := &testModule{
		meta: modules.Meta{ID: "fakebadge"},
		panes: []modules.PaneTab{{
			ID: "tab", Title: func() string { return "fake badge" },
			Count: func() int { panic("badge failed") },
		}},
	}
	a := newTestApp(backend.New(""), append(testModules(), fake)...)
	defer a.Close()
	requireExtension(t, a.Open(extensionBook(t)))
	a.page = pageWrite
	tt := stillTester(a.View, 1266, 780)
	tt.Frame()
	tt.Frame()
	errs := a.modules.Errors("fakebadge")
	if len(errs) == 0 || errs[0].Stage != "Call" {
		t.Fatal(errs)
	}
}

func TestSelectionActionClickIsGuardedAfterMenuConstruction(t *testing.T) {
	calls := 0
	fake := &testModule{
		meta:     modules.Meta{ID: "fakeaction"},
		selMenus: []modules.SelectionMenu{{Actions: []modules.SelectionAction{{Label: "fake action", Run: func() { calls++; panic("action failed") }}}}},
	}
	a := newTestApp(backend.New(""), append(testModules(), fake)...)
	defer a.Close()
	requireExtension(t, a.Open(extensionBook(t)))
	state := kit.MenuState{Owner: "fake", X: 10, Y: 10}
	tt := stillTester(func(c *ui.Context) { state.MenuAt(c, a.pal, "fake", func(m *kit.Menu) { a.selectionMenus(m, "name") }) }, 1266, 780)
	tt.Frame()
	click(t, tt, "fake action")
	errs := a.modules.Errors("fakeaction")
	if calls != 1 || len(errs) != 1 || errs[0].Stage != "Call" {
		t.Fatal(calls, errs)
	}
}

func TestEntryActionsAreAbsentWithoutNavigationService(t *testing.T) {
	a := &App{}
	actions := checkActionsWithoutNavigation()
	if len(actions) != 2 {
		t.Fatal("entry edit action remained", actions)
	}
	a.showEntry(workspace.Entry{ID: "missing"})
	a.seeName("missing")
	if a.doc.hidden || a.doc.tab != "" || a.write.focus {
		t.Fatal("missing service changed presentation")
	}
}

func TestTalkAndAIServiceMethodsAreDirectFrameCalls(t *testing.T) {
	a, _, _ := writingFixture(t, "正文")
	aiSvc := a.modules.AI()
	if aiSvc == nil {
		t.Fatal("AI service missing")
	}
	id := talkOf(a).Session
	talkOf(a).Titles[id] = workspace.ConversationTitle{Kind: workspace.TitleWords, Text: "服务测试"}
	frame := stillTester(func(c *ui.Context) {
		if !aiSvc.Enabled() {
			t.Fatal("AI should be on")
		}
		a.setExtension("ai", false, false)
		if aiSvc.Enabled() {
			t.Fatal("AI state was cached")
		}
		a.setExtension("ai", true, false)
		id = talkOf(a).Session
		talkOf(a).Titles[id] = workspace.ConversationTitle{Kind: workspace.TitleWords, Text: "服务测试"}
		title, exists := aiSvc.TalkTitle(id)
		if !exists || title != "服务测试" {
			t.Fatal(title, exists)
		}
		aiSvc.OpenTalk(id)
		if a.page != pageTalk || talkOf(a).Session != id {
			t.Fatal("conversation not opened")
		}
		ui.Text(c, "direct services")
	}, 1266, 780)
	frame.Frame()
}

func TestExistingServicesOwnMenusPaneCategoriesAndContentFlashes(t *testing.T) {
	a, _, _ := writingFixture(t, "正文")
	h := deskHost{a}
	now := time.Now()
	frame := stillTester(func(c *ui.Context) {
		a.menu = kit.MenuState{Owner: "service-menu"}
		if !h.MenuOpen("service-menu") || h.MenuOpen("other") {
			t.Fatal("shared menu state")
		}
		a.flash["entry"] = now
		if at, ok := h.Flashed("entry"); !ok || at != now {
			t.Fatal(at, ok)
		}
		h.ClearFlash("entry")
		if _, ok := h.Flashed("entry"); ok {
			t.Fatal("flash remained")
		}
		h.ShowPage("cats.categories")
		if a.page != pageCategories {
			t.Fatal("category page missing")
		}
		a.page = pagePlan
		a.doc.hidden, talkOf(a).Talks, a.write.focus = true, true, true
		if a.paneOpen() {
			a.pages[pagePlan].togglePane()
		}
		h.RevealPane("setting")
		if !a.paneOpen() || a.doc.tab != paneSetting || talkOf(a).Talks || !a.write.focus {
			t.Fatal("reveal semantics")
		}
		a.page = pageWrite
		a.doc.hidden, talkOf(a).Talks, a.write.focus = true, true, true
		h.ShowPane("setting")
		if a.doc.hidden || talkOf(a).Talks || a.write.focus || a.doc.tab != paneSetting {
			t.Fatal("show semantics")
		}
		talkOf(a).Talks = true
		h.ShowPane("talk")
		if !talkOf(a).Talks {
			t.Fatal("talk list closed when selecting talk")
		}
		ui.Text(c, "existing service capabilities")
	}, 1266, 780)
	frame.Frame()
}

func TestSplitServicesUsedInsideCallKeepContributionFailureIsolated(t *testing.T) {
	for _, service := range []string{"talk", "search", "ai"} {
		t.Run(service, func(t *testing.T) {
			calls := 0
			var host modules.Host
			fake := &testModule{
				meta:   modules.Meta{ID: "serviceuser"},
				initFn: func(h modules.Host) error { host = h; return nil },
			}
			fake.beside = []modules.DrawItem{{ID: "body", Draw: func(c *ui.Context) {
				switch service {
				case "talk":
					if svc := host.AI(); svc != nil {
						svc.TalkTitle("missing")
					}
				case "search":
					host.CountText("正文")
				case "ai":
					if svc := host.AI(); svc != nil {
						svc.Enabled()
					}
				}
				calls++
				panic("consumer failed")
			}}}
			a := newTestApp(backend.New(""), append(testModules(), fake)...)
			defer a.Close()
			requireExtension(t, a.Open(extensionBook(t)))
			frame := stillTester(func(c *ui.Context) { a.besideItems(c); ui.Text(c, "host alive") }, 1266, 780)
			frame.Frame()
			frame.Frame()
			if calls == 0 || len(a.modules.Errors("serviceuser")) != calls || !frame.HasText("host alive") {
				t.Fatal(calls, a.modules.Errors("serviceuser"))
			}
		})
	}
}
