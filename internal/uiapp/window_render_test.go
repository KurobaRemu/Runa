package uiapp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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

func TestWordBadgeEmptyOmitsMinutes(t *testing.T) {
	zero := wordBadgeText(i18n.LangEN, " \n\t ")
	if zero != "0 words" {
		t.Fatalf("empty badge = %q, want 0 words", zero)
	}
	if strings.Contains(zero, "min") {
		t.Fatalf("empty badge invented reading time: %q", zero)
	}
	if got := wordBadgeText(i18n.LangZH, ""); got != "0 字" {
		t.Fatalf("empty Chinese badge = %q, want 0 字", got)
	}
	one := wordBadgeText(i18n.LangEN, "hello")
	if !strings.Contains(one, "1 words") || !strings.Contains(one, "1 min") {
		t.Fatalf("one-word badge = %q, want words and minutes", one)
	}
}

func TestSourceEditorAppliesRunaThemeAndNoWhitespaceDots(t *testing.T) {
	app, _, _ := mountRenderedApp(t, 1200, 800, configureWide)
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil {
		t.Fatal("wide shell has no active tab")
	}
	tab := win.ActiveTab()
	var key string
	for _, id := range tab.Root.PaneIDs() {
		if leaf := tab.Leaf(id); leaf != nil && leaf.Mode == shell.PaneSource {
			key = leaf.DocKey
			break
		}
	}
	if key == "" {
		t.Fatal("wide shell has no source pane")
	}
	session := app.ctrl.Document(key).SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session is not active")
	}
	if session.State.Whitespace != editor.WhitespaceNone {
		t.Fatalf("source whitespace = %v, want none", session.State.Whitespace)
	}
	if session.State.Theme == nil {
		t.Fatal("source editor has no Runa theme")
	}
	typ := app.ctrl.Typography()
	wantSize := max(typ.FontSize*0.88, 12)
	if diff := session.State.Font.Size - wantSize; diff > 0.001 || diff < -0.001 {
		t.Fatalf("source font size = %v, want %v", session.State.Font.Size, wantSize)
	}

	app.zoom(1)
	zoomed := app.ctrl.Typography()
	if zoomed.FontSize != typ.FontSize+1 {
		t.Fatalf("zoom font size = %v, want %v", zoomed.FontSize, typ.FontSize+1)
	}
	wantSize = max(zoomed.FontSize*0.88, 12)
	if diff := session.State.Font.Size - wantSize; diff > 0.001 || diff < -0.001 {
		t.Fatalf("zoomed source font size = %v, want %v", session.State.Font.Size, wantSize)
	}
}

func TestSplitRatioPersists(t *testing.T) {
	controller := testController(t)
	app := NewApp(controller, AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(controller.App().ActiveWindowID())
	node := shell.Branch(shell.SplitHorizontal, 0.5,
		shell.Leaf("pane-a", "doc-a", shell.PaneWYSIWYG),
		shell.Leaf("pane-b", "doc-a", shell.PaneSource))
	ratio := ui.NewSignal(float32(50))
	tester := ui.NewTester(func() {
		host.persistSplitRatio(node, ratio)
		ui.Box()
	}, 120, 120)
	if node.Ratio != 0.5 {
		t.Fatalf("initial ratio = %v, want 0.5", node.Ratio)
	}
	ratio.Set(5)
	tester.Frame()
	if node.Ratio != 0.15 {
		t.Fatalf("low ratio = %v, want 0.15", node.Ratio)
	}
	ratio.Set(95)
	tester.Frame()
	if node.Ratio != 0.85 {
		t.Fatalf("high ratio = %v, want 0.85", node.Ratio)
	}
	ratio.Set(60)
	tester.Frame()
	if node.Ratio != 0.6 {
		t.Fatalf("middle ratio = %v, want 0.6", node.Ratio)
	}
}

func TestEveryEnabledMenuCommandIsHandled(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	deferred := map[keymap.CommandID]bool{
		keymap.CmdFind: true, keymap.CmdFindReplace: true, keymap.CmdQuickOpen: true,
		keymap.CmdCommandPalette: true, keymap.CmdGlobalSearch: true,
		keymap.CmdJumpHeading: true, keymap.CmdPreferences: true,
	}
	seen := map[keymap.CommandID]bool{}
	var walk func(items []*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if len(item.Submenu) > 0 {
				walk(item.Submenu)
			}
			if item.Type == mygo.MenuItemSeparator || item.ID == "" {
				continue
			}
			id := keymap.CommandID(item.ID)
			seen[id] = true
			if _, ok := keymap.Default().Command(id); !ok {
				t.Errorf("menu item %q does not name a keymap command", item.ID)
			}
			if deferred[id] {
				if !item.Disabled {
					t.Errorf("deferred command %q is enabled", item.ID)
				}
				if item.Accelerator != "" {
					t.Errorf("deferred command %q has accelerator %q", item.ID, item.Accelerator)
				}
				continue
			}
			if item.Disabled {
				t.Errorf("implemented command %q is disabled", item.ID)
			}
			if item.Click == nil {
				t.Errorf("implemented command %q has no handler", item.ID)
			}
		}
	}
	walk(app.buildMenu().Items())
	for id := range deferred {
		if !seen[id] {
			t.Errorf("deferred command %q is missing from the menu", id)
		}
	}
}

func TestHeadlessTitleBarAlignment(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.Sidebar.Visible {
		t.Fatal("title bar fixture must render the collapsed sidebar")
	}
	tester.SetTitleBar(ui.TitleBar{Height: 52, Left: 79})
	if got := host.titleBarHeight()(); got < 52 {
		t.Fatalf("top bar height = %v, want >= 52", got)
	}
	rect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.ToolbarToggleSidebar))
	if !ok {
		t.Fatal("collapsed sidebar button is not rendered")
	}
	if rect.X < 79+8 {
		t.Fatalf("collapsed sidebar button starts at %v, want >= 87", rect.X)
	}
	if center := rect.Y + rect.H/2; center < 25 {
		t.Fatalf("collapsed sidebar button centers at %v, want the 52pt top bar", center)
	}
}

func TestHeadlessInlineRenameDoesNotSelfCancel(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("rename fixture has no active document")
	}
	tab := win.ActiveTab()
	key := tab.FocusedLeaf().DocKey
	host.beginRename(key, app.ctrl.Title(tab))
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if !host.renaming.Peek() {
		t.Fatal("inline rename self-cancelled after the editor auto-focused")
	}
	if got := host.renameKey.Peek(); got != key {
		t.Fatalf("rename key = %q, want %q", got, key)
	}
}

func headlessDoubleClick(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	rect, ok := tester.Find(label)
	if !ok {
		t.Fatalf("double-click target %q is not rendered", label)
	}
	tester.PressButton(rect.Center(), 0, 2)
	tester.ReleaseButton(rect.Center(), 0)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
}

func TestHeadlessDoubleClickSingleTitleEntersRename(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || len(win.Tabs) != 1 || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("single-title fixture must have one active document")
	}
	tab := win.ActiveTab()
	key := tab.FocusedLeaf().DocKey
	headlessDoubleClick(t, tester, app.ctrl.Title(tab))
	if !host.renaming.Peek() {
		t.Fatal("double-click on the single title did not enter inline rename")
	}
	if got := host.renameKey.Peek(); got != key {
		t.Fatalf("rename key = %q, want %q", got, key)
	}
}

func TestHeadlessDoubleClickActiveTabEntersRename(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "README.md", "notes.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || len(win.Tabs) < 2 || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("tab-pill fixture must have an active document among multiple tabs")
	}
	tab := win.ActiveTab()
	key := tab.FocusedLeaf().DocKey
	headlessDoubleClick(t, tester, app.ctrl.Title(tab))
	if !host.renaming.Peek() {
		t.Fatal("double-click on the active tab did not enter inline rename")
	}
	if got := host.renameKey.Peek(); got != key {
		t.Fatalf("rename key = %q, want %q", got, key)
	}
	if got := win.ActiveTabID; got != tab.ID {
		t.Fatalf("active tab = %q, want %q", got, tab.ID)
	}
}

func TestHeadlessSourceFocusKeepsCaret(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SplitDual()
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil {
		t.Fatal("source-focus fixture has no active tab")
	}
	tab := win.ActiveTab()
	var sourceID, otherID string
	for _, id := range tab.Root.PaneIDs() {
		leaf := tab.Leaf(id)
		if leaf != nil && leaf.Mode == shell.PaneSource {
			sourceID = id
		} else if leaf != nil {
			otherID = id
		}
	}
	if sourceID == "" || otherID == "" {
		t.Fatal("source-focus fixture has no dual source pane")
	}
	view, ok := host.editors[sourceID]
	if !ok {
		t.Fatal("source pane has no editor element")
	}
	other, ok := host.editors[otherID]
	if !ok {
		t.Fatal("other pane has no editor element")
	}
	session := app.ctrl.Document(tab.Leaf(sourceID).DocKey).SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session is not active")
	}
	other.Focus()
	tester.Frame()
	tester.Frame()
	if !other.Focused() || tab.FocusedPaneID != otherID {
		t.Fatalf("other pane did not take focus: focused=%v pane=%q", other.Focused(), tab.FocusedPaneID)
	}
	const caret = 7
	session.State.SetSelectionsNoReveal(editor.Selection{Anchor: caret, Head: caret})
	tester.Frame()
	view.Focus()
	tester.Frame()
	tester.Frame()
	if !view.Focused() {
		t.Fatal("source editor lost its internal focus")
	}
	if tab.FocusedPaneID != sourceID {
		t.Fatalf("focused pane = %q, want %q", tab.FocusedPaneID, sourceID)
	}
	if sel := session.State.Selection(); sel.Anchor != caret || sel.Head != caret {
		t.Fatalf("source selection = %+v, want caret %d", sel, caret)
	}
}

func TestHeadlessRenameRefreshesTree(t *testing.T) {
	var dir string
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		dir = t.TempDir()
		path := filepath.Join(dir, "note.md")
		if err := os.WriteFile(path, []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenFolder(dir); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(path); err != nil {
			t.Fatal(err)
		}
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil {
		t.Fatal("rename fixture has no active tab")
	}
	headlessDoubleClick(t, tester, app.ctrl.Title(win.ActiveTab()))
	if !host.renaming.Peek() {
		t.Fatal("inline rename did not open")
	}
	host.rename.Set("renamed")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if _, err := os.Stat(filepath.Join(dir, "renamed.md")); err != nil {
		t.Fatalf("renamed file is missing: %v", err)
	}
	tree := app.ctrl.Tree()
	if tree == nil || tree.Node("renamed.md") == nil || tree.Node("note.md") != nil {
		t.Fatalf("file tree did not refresh to renamed.md: %+v", tree)
	}
}
