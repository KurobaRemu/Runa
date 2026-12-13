package uiapp

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo/ui"
)

func mountRenderedApp(t *testing.T, width, height float32, configure func(*testing.T, *Controller)) (*App, *windowHost, *ui.Tester) {
	t.Helper()
	controller := testController(t)
	if configure != nil {
		configure(t, controller)
	}
	app := NewApp(controller, AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(controller.App().ActiveWindowID())
	tester := ui.NewTester(host.view, width, height)
	assertCleanGraph(t, tester)
	return app, host, tester
}

func assertCleanGraph(t *testing.T, tester *ui.Tester) {
	t.Helper()
	if reads := tester.Untracked(); len(reads) > 0 {
		t.Fatalf("signals read outside a binding: %v", reads)
	}
	if writes := tester.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("signals written in a component body: %v", writes)
	}
}

func testFolder(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func openTestFolder(t *testing.T, controller *Controller, names ...string) {
	t.Helper()
	root := testFolder(t)
	if err := controller.OpenFolder(root); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := controller.OpenPath(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func configureWide(t *testing.T, controller *Controller) {
	t.Helper()
	openTestFolder(t, controller, "README.md", "notes.md", "sample.md")
	win := controller.App().ActiveWindow()
	win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarFiles
	controller.Touch()
	controller.SplitDual()
}

func TestWindowRendersLightWide(t *testing.T) {
	app, _, tester := mountRenderedApp(t, 1200, 800, configureWide)
	win := app.ctrl.App().ActiveWindow()
	if win == nil || !win.Sidebar.Visible {
		t.Fatal("wide shell has no open sidebar")
	}
	if len(win.Tabs) < 2 {
		t.Fatalf("wide shell tabs = %d, want multiple", len(win.Tabs))
	}
	if tab := win.ActiveTab(); tab == nil || len(tab.Root.PaneIDs()) < 2 {
		t.Fatal("wide shell has no dual-pane split")
	}
	tester.MoveTo(ui.Point{X: 600, Y: 120})
	tester.Frame()
	assertCleanGraph(t, tester)
}

func TestWindowRendersLightNarrowTickRail(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.Sidebar.Visible {
		t.Fatal("narrow shell still shows the sidebar")
	}
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil || len(md.Doc.Outline()) < 2 {
		t.Fatal("narrow shell has too few headings to paint the tick rail")
	}
	tester.Frame()
	assertCleanGraph(t, tester)
}

func TestWindowRendersLightOutline(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.Sidebar.Panel != shell.SidebarOutline {
		t.Fatal("outline shell is not showing the outline panel")
	}
	if md := host.activeDoc(win); md == nil || md.Doc == nil || len(md.Doc.Outline()) < 2 {
		t.Fatal("outline shell has too few headings")
	}
	tester.Frame()
	assertCleanGraph(t, tester)
}

func TestWindowRendersDarkWideAfterTransition(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, configureWide)
	host.ctx.Post(func() { app.toggleTheme() })
	tester.Frame()
	if app.tr == nil {
		t.Fatal("theme transition did not start")
	}
	for i := 0; i < 80 && app.tr != nil; i++ {
		tester.Advance(10 * time.Millisecond)
	}
	if app.tr != nil {
		t.Fatal("theme transition did not finish")
	}
	if !app.theme.Dark {
		t.Fatalf("theme = %q, want the dark pair", app.theme.ID)
	}
	tester.Frame()
	assertCleanGraph(t, tester)
}

func TestWindowUpdatesAfterMount(t *testing.T) {
	controller := testController(t)
	app := NewApp(controller, AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	winID := controller.App().ActiveWindowID()
	host := app.newHost(winID)
	tester := ui.NewTester(host.view, 900, 640)
	before := append([]byte(nil), tester.Image().Pix...)
	root := testFolder(t)
	if err := controller.OpenFolder(root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sample.md", "README.md"} {
		if err := controller.OpenPath(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	controller.SplitDual()
	controller.SetSidebarVisible(winID, false)
	tester.Frame()
	structural := append([]byte(nil), tester.Image().Pix...)
	if bytes.Equal(before, structural) {
		t.Fatal("post-mount structural mutations did not change the frame")
	}
	win := controller.App().Window(winID)
	if win == nil || len(win.Tabs) != 2 || win.Sidebar.Visible {
		t.Fatalf("window state after mutation: tabs=%d sidebar=%v", len(win.Tabs), win.Sidebar.Visible)
	}
	if tab := win.ActiveTab(); tab == nil || len(tab.Root.PaneIDs()) != 2 {
		t.Fatal("post-mount split did not reach the rendered tree")
	}
	if _, ok := tester.Find("sample.md"); !ok {
		t.Fatal("post-mount tab did not render")
	}
	app.toggleTheme()
	for i := 0; i < 80 && app.tr != nil; i++ {
		tester.Advance(10 * time.Millisecond)
	}
	if app.tr != nil {
		t.Fatal("post-mount theme transition did not finish")
	}
	tester.Frame()
	final := tester.Image().Pix
	if bytes.Equal(structural, final) {
		t.Fatal("post-mount theme switch did not change the frame")
	}
	if !app.theme.Dark {
		t.Fatal("post-mount theme switch did not reach dark")
	}
	assertCleanGraph(t, tester)
}
