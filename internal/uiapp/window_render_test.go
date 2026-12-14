package uiapp

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/workspace"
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
	enabled := map[keymap.CommandID]bool{
		keymap.CmdQuickOpen: true, keymap.CmdJumpHeading: true,
		keymap.CmdCommandPalette: true, keymap.CmdGlobalSearch: true,
		keymap.CmdFind: true, keymap.CmdFindReplace: true,
		keymap.CmdPreferences: true,
	}
	seen := map[keymap.CommandID]bool{}
	var tour, install bool
	var walk func(items []*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if len(item.Submenu) > 0 {
				walk(item.Submenu)
			}
			if item.Type == mygo.MenuItemSeparator {
				continue
			}
			tour = tour || item.Label == i18n.T(i18n.LangEN, i18n.EmptyTour)
			install = install || item.Label == i18n.T(i18n.LangEN, i18n.InstallCLI)
			if item.Disabled {
				t.Errorf("menu item %q is disabled", item.Label)
			}
			if item.ID == "" {
				if (item.Label == i18n.T(i18n.LangEN, i18n.EmptyTour) ||
					item.Label == i18n.T(i18n.LangEN, i18n.InstallCLI)) && item.Click == nil {
					t.Errorf("menu item %q has no handler", item.Label)
				}
				continue
			}
			id := keymap.CommandID(item.ID)
			seen[id] = true
			if _, ok := keymap.Default().Command(id); !ok {
				t.Errorf("menu item %q does not name a keymap command", item.ID)
			}
			if enabled[id] && item.Accelerator == "" {
				t.Errorf("navigation command %q has no accelerator", item.ID)
			}
			if item.Click == nil {
				t.Errorf("implemented command %q has no handler", item.ID)
			}
		}
	}
	walk(app.buildMenu().Items())
	for id := range enabled {
		if !seen[id] {
			t.Errorf("navigation command %q is missing from the menu", id)
		}
	}
	if !tour {
		t.Error("Help menu has no Runa Tour item")
	}
	if !install {
		t.Error("Runa menu has no CLI installation item")
	}
}

func TestPaletteModesPrefixAndEscFocusReturn(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("palette fixture has no active pane")
	}
	leaf := win.ActiveTab().FocusedLeaf()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	layout := host.layoutRev.Peek()
	app.command(keymap.CmdQuickOpen)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !host.paletteOpen.Peek() || host.effectivePaletteMode() != paletteQuickOpen {
		t.Fatalf("quick open mode = %v open=%v", host.effectivePaletteMode(), host.paletteOpen.Peek())
	}
	if !tester.Focused(i18n.T(i18n.LangEN, i18n.PaletteQuickOpenPlaceholder)) {
		t.Fatal("quick-open query input did not take focus")
	}
	if len(host.palette.results.Peek()) == 0 {
		t.Fatal("quick open returned no open or workspace file")
	}

	host.palette.query.Set("@")
	tester.Frame()
	tester.Frame()
	if host.effectivePaletteMode() != paletteHeading {
		t.Fatalf("prefix @ mode = %v, want heading", host.effectivePaletteMode())
	}
	if got := host.paletteDebug()["mode"]; got != "heading" {
		t.Fatalf("debug palette mode = %v, want heading", got)
	}
	if len(host.palette.results.Peek()) < 2 {
		t.Fatalf("heading palette results = %d, want sample headings", len(host.palette.results.Peek()))
	}
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if host.palette.selected.Peek() != 1 {
		t.Fatalf("palette selection = %d, want 1 after Down", host.palette.selected.Peek())
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if host.palette.selected.Peek() != 0 {
		t.Fatalf("palette selection = %d, want 0 after Up", host.palette.selected.Peek())
	}

	host.palette.query.Set(">")
	tester.Frame()
	tester.Frame()
	if host.effectivePaletteMode() != paletteCommand {
		t.Fatalf("prefix > mode = %v, want command", host.effectivePaletteMode())
	}
	results := host.palette.results.Peek()
	if len(results) == 0 {
		t.Fatal("command palette returned no commands")
	}
	hasShortcut := false
	for _, result := range results {
		hasShortcut = hasShortcut || result.shortcut != ""
	}
	if !hasShortcut {
		t.Fatal("command palette rendered no keycaps")
	}
	findIndex := -1
	for i, result := range results {
		if result.command == keymap.CmdFind {
			findIndex = i
			break
		}
	}
	if findIndex < 0 {
		t.Fatal("command palette did not list Find")
	}
	host.palette.selected.Set(findIndex)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if host.paletteOpen.Peek() || !host.findOpen.Peek() {
		t.Fatalf("command Enter palette=%v find=%v, want find open", host.paletteOpen.Peek(), host.findOpen.Peek())
	}

	host.closePalette(false)
	app.command(keymap.CmdGlobalSearch)
	tester.Frame()
	if host.effectivePaletteMode() != paletteSearch || host.paletteWidth() != host.metrics.SearchModalWidth {
		t.Fatalf("global search mode=%v width=%v", host.effectivePaletteMode(), host.paletteWidth())
	}
	host.palette.query.Set("Runa")
	deadline := time.Now().Add(2 * time.Second)
	for len(host.palette.results.Peek()) == 0 && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(2 * time.Millisecond)
		tester.Frame()
	}
	if len(host.palette.results.Peek()) == 0 {
		t.Fatal("global search returned no Runa matches")
	}
	if host.palette.total <= 0 {
		t.Fatal("global search did not report its total")
	}

	tester.Key(0, ui.KeyEscape)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if host.paletteOpen.Peek() {
		t.Fatal("Esc did not close the palette")
	}
	if ed, ok := host.editors[leaf.PaneID]; !ok || !ed.Focused() {
		t.Fatal("palette Esc did not return focus to the active editor")
	}
	if host.layoutRev.Peek() != layout {
		t.Fatal("opening or closing the palette rebuilt the layout")
	}
}

func waitFindCount(t *testing.T, host *windowHost, tester *ui.Tester, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for host.findBar.count < want && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(2 * time.Millisecond)
		tester.Frame()
	}
	if host.findBar.count < want {
		t.Fatalf("find count = %d, want at least %d", host.findBar.count, want)
	}
}

func TestFindBarWYSIWYGAndSourceReplaceAndEscFocusReturn(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("find fixture has no active pane")
	}
	key := win.ActiveTab().FocusedLeaf().DocKey
	md := app.ctrl.Document(key)
	if md == nil || md.Doc == nil {
		t.Fatal("find fixture has no document")
	}
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	layout := host.layoutRev.Peek()
	app.command(keymap.CmdFindReplace)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !host.findOpen.Peek() || !host.findBar.replaceShown.Peek() {
		t.Fatalf("find bar open=%v replace=%v", host.findOpen.Peek(), host.findBar.replaceShown.Peek())
	}
	if !tester.Focused(i18n.T(i18n.LangEN, i18n.CommandFind)) {
		t.Fatal("find query input did not take focus")
	}

	const findText = "纸面是阅读的主场"
	const replaceText = "纸面是阅读的核心"
	host.findBar.query.Set(findText)
	waitFindCount(t, host, tester, 1)
	host.findBar.replacement.Set(replaceText)
	before := md.Doc.Source()
	host.replaceFind(false)
	tester.Frame()
	after := md.Doc.Source()
	if before == after || !strings.Contains(after, replaceText) {
		t.Fatalf("WYSIWYG replace did not rewrite the document: %q", after)
	}

	tester.Key(0, ui.KeyEscape)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if host.findOpen.Peek() {
		t.Fatal("Esc did not close the find bar")
	}
	if ed, ok := host.editors[win.ActiveTab().FocusedLeaf().PaneID]; !ok || !ed.Focused() {
		t.Fatal("WYSIWYG find Esc did not return focus to the editor")
	}
	if host.layoutRev.Peek() != layout {
		t.Fatal("WYSIWYG find bar open/close rebuilt the layout")
	}

	app.ctrl.ToggleSourceMode()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if win.ActiveTab().FocusedLeaf() == nil || win.ActiveTab().FocusedLeaf().Mode != shell.PaneSource {
		t.Fatal("source-mode fixture did not switch the active pane")
	}
	layout = host.layoutRev.Peek()
	app.command(keymap.CmdFindReplace)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !host.findOpen.Peek() || !host.findBar.source {
		t.Fatalf("source find open=%v source=%v", host.findOpen.Peek(), host.findBar.source)
	}
	host.findBar.query.Set("Runa")
	waitFindCount(t, host, tester, 1)
	host.findBar.replacement.Set("RunaSource")
	host.replaceFind(true)
	tester.Frame()
	session := md.SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session is not active")
	}
	if !strings.Contains(session.Buffer.String(), "RunaSource") {
		t.Fatalf("source replace did not rewrite the buffer: %q", session.Buffer.String())
	}
	if session.Buffer.String() != md.Doc.Source() {
		t.Fatal("source replace did not sync back to the rich document")
	}

	tester.Key(0, ui.KeyEscape)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if host.findOpen.Peek() {
		t.Fatal("source find Esc did not close the find bar")
	}
	if ed, ok := host.editors[win.ActiveTab().FocusedLeaf().PaneID]; !ok || !ed.Focused() {
		t.Fatal("source find Esc did not return focus to the source editor")
	}
	if host.layoutRev.Peek() != layout {
		t.Fatal("find bar open/close rebuilt the layout")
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

func TestSourceFindIgnoresWYSIWYGRegex(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	app.command(keymap.CmdFind)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	host.findBar.regex.Set(true)
	host.findBar.query.Set("Runa")
	waitFindCount(t, host, tester, 1)
	app.ctrl.ToggleSourceMode()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !host.findOpen.Peek() || !host.findBar.source || host.findBar.regex.Peek() {
		t.Fatalf("mode switch did not migrate find: open=%v source=%v regex=%v", host.findOpen.Peek(), host.findBar.source,
			host.findBar.regex.Peek())
	}
	if host.findBar.err != "" {
		t.Fatalf("source find carried a regex error: %v", host.findBar.err)
	}
	waitFindCount(t, host, tester, 1)
}

func TestQuickOpenRefreshesAfterFolderChange(t *testing.T) {
	var first, second string
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		first, second = t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(first, "alpha.md"), []byte("# Alpha\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(second, "beta.md"), []byte("# Beta\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenFolder(first); err != nil {
			t.Fatal(err)
		}
	})
	waitFile := func(name string) {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			for _, file := range host.palette.files {
				if filepath.Base(file) == name {
					return
				}
			}
			tester.Frame()
			time.Sleep(2 * time.Millisecond)
		}
		t.Fatalf("quick open did not refresh %s (root %q)", name, host.palette.filesRoot)
	}
	app.command(keymap.CmdQuickOpen)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	waitFile("alpha.md")
	host.closePalette(false)
	if err := app.ctrl.OpenFolder(second); err != nil {
		t.Fatal(err)
	}
	app.command(keymap.CmdQuickOpen)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	waitFile("beta.md")
	if root := app.ctrl.Tree().Root(); host.palette.filesRoot != root {
		t.Fatalf("quick open root = %q, want %q", host.palette.filesRoot, root)
	}
}

func TestPrefsLiveUpdateAppliesThemeAndTypography(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, nil)
	prefs := app.ensurePrefs()
	tester.SetReduceMotion(true)
	next := app.ctrl.Config()
	next.Appearance = settings.AppearanceDark
	next.LightTheme = theme.IDCatppuccinLatte
	next.DarkTheme = theme.IDCatppuccinMocha
	next.FontSize = 21
	next.LineHeight = 1.9
	next.MaxContentWidth = 860
	beforeLayout := host.layoutRev.Peek()
	app.applySettings(next)
	tester.Frame()
	if got := app.ctrl.Config(); got != next {
		t.Fatalf("settings were not persisted: %+v", got)
	}
	if got := app.ctrl.Typography(); got.FontSize != 21 || got.LineHeight != 1.9 || got.MaxContentWidth != 860 {
		t.Fatalf("typography did not update live: %+v", got)
	}
	app.mu.Lock()
	activeID, lightID, darkID := app.theme.ID, app.pair.Light.ID, app.pair.Dark.ID
	app.mu.Unlock()
	if activeID != theme.IDCatppuccinMocha || lightID != theme.IDCatppuccinLatte || darkID != theme.IDCatppuccinMocha {
		t.Fatalf("live theme ids active=%s light=%s dark=%s", activeID, lightID, darkID)
	}
	if app.rt.CodeFont == "" || app.rt.Padding[0] == 0 {
		t.Fatal("richtext theme was not rebuilt from typography")
	}
	if app.rt.LineHeight != 1.9 {
		t.Fatalf("richtext line height = %v, want 1.9", app.rt.LineHeight)
	}
	if host.layoutRev.Peek() <= beforeLayout {
		t.Fatal("settings change did not bump window layout")
	}
	if prefs.cfg.Peek() != next {
		t.Fatal("preferences controls were not synchronized")
	}
	data, err := os.ReadFile(app.ctrl.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(theme.IDCatppuccinMocha)) {
		t.Fatalf("settings.json did not persist the dark theme: %s", data)
	}
}

func TestPrefsLineHeightStepperUpdatesRichtextLive(t *testing.T) {
	app, host, _ := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		cfg := controller.Config()
		cfg.Appearance = settings.AppearanceLight
		if err := controller.UpdateSettings(cfg); err != nil {
			t.Fatal(err)
		}
	})
	prefs := app.ensurePrefs()
	tester := ui.NewTester(app.prefsView, prefsWidth, prefsHeight)
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SettingsTypography)); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	increment := fmt.Sprintf(i18n.T(i18n.LangEN, i18n.SettingsIncreaseItem), i18n.T(i18n.LangEN, i18n.SettingsLineHeight))
	beforeLayout := host.layoutRev.Peek()
	if err := tester.Click(increment); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := app.ctrl.Config().LineHeight; got != 1.70 {
		t.Fatalf("line height = %v, want 1.70", got)
	}
	if got := app.rt.LineHeight; got != 1.70 {
		t.Fatalf("richtext line height = %v, want 1.70", got)
	}
	if host.layoutRev.Peek() <= beforeLayout {
		t.Fatal("line height change did not bump window layout")
	}
	if got := prefs.cfg.Peek().LineHeight; got != 1.70 {
		t.Fatalf("preferences line height signal = %v, want 1.70", got)
	}
	assertCleanGraph(t, tester)
}

func TestPrefsViewTabsReactive(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	prefs := app.ensurePrefs()
	cfg := app.ctrl.Config()
	cfg.Appearance = settings.AppearanceLight
	if err := app.ctrl.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	prefs.cfg.Set(cfg)
	tester := ui.NewTester(app.prefsView, prefsWidth, prefsHeight)
	assertCleanGraph(t, tester)

	for _, key := range []i18n.Key{i18n.SettingsAppearance, i18n.SettingsTypography,
		i18n.SettingsImagesExport, i18n.SettingsShortcuts, i18n.SettingsGeneral} {
		if err := tester.Click(i18n.T(i18n.LangEN, key)); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		assertCleanGraph(t, tester)
	}
	if prefs.tab.Peek() != 0 {
		t.Fatalf("preferences tab = %d, want General", prefs.tab.Peek())
	}

	want := !app.ctrl.Config().AutoSave
	for i := 0; i < 2; i++ {
		if err := tester.Click(i18n.T(i18n.LangEN, i18n.SettingsAutoSave)); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if got := app.ctrl.Config().AutoSave; got != want {
			t.Fatalf("Auto Save = %v, want %v", got, want)
		}
		if got := prefs.cfg.Peek().AutoSave; got != want {
			t.Fatalf("preferences signal Auto Save = %v, want %v", got, want)
		}
		assertCleanGraph(t, tester)
		want = !want
	}
}

func TestTypographyResolvesFontPreset(t *testing.T) {
	cfg := settings.DefaultSettings()
	if got := typography(cfg).FontFamily; got != theme.SerifFontStack {
		t.Fatalf("default serif family = %q, want %q", got, theme.SerifFontStack)
	}
	cfg.FontPreset = settings.FontSans
	if got := typography(cfg).FontFamily; got != theme.SansFontStack {
		t.Fatalf("sans family = %q, want %q", got, theme.SansFontStack)
	}
	cfg.FontPreset = settings.FontSerif
	if got := typography(cfg).FontFamily; got != theme.SerifFontStack {
		t.Fatalf("serif family = %q, want %q", got, theme.SerifFontStack)
	}
	cfg.FontPreset, cfg.CustomFontFamily = settings.FontCustom, ""
	if got := typography(cfg).FontFamily; got != theme.DefaultTypography().FontFamily {
		t.Fatalf("blank custom family = %q, want default fallback", got)
	}
	cfg.CustomFontFamily = "Iowan Old Style"
	if got := typography(cfg).FontFamily; got != cfg.CustomFontFamily {
		t.Fatalf("custom family = %q, want %q", got, cfg.CustomFontFamily)
	}
}

func TestWordStatsPopoverToggleAndMetrics(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, nil)
	win := app.ctrl.App().ActiveWindow()
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil {
		t.Fatal("word stats fixture has no document")
	}
	const source = "你好 hello\nworld\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
		t.Fatal(err)
	}
	host.bump(host.metaRev)
	tester.Frame()
	badge := wordBadgeText(i18n.LangEN, source)
	if err := tester.Click(badge); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !host.statsOpen.Peek() {
		t.Fatal("word badge did not open the statistics card")
	}
	for _, text := range []string{
		i18n.T(i18n.LangEN, i18n.StatsTitle), i18n.T(i18n.LangEN, i18n.StatsCJK),
		i18n.T(i18n.LangEN, i18n.StatsEnglish), i18n.T(i18n.LangEN, i18n.StatsCharacters),
		i18n.T(i18n.LangEN, i18n.StatsLines), i18n.T(i18n.LangEN, i18n.StatsLineEnding), "LF",
	} {
		if !tester.HasText(text) {
			t.Errorf("statistics card lacks %q", text)
		}
	}
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.StatsEditSource)); err != nil {
		t.Fatal(err)
	}
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil || leaf.Mode != shell.PaneSource {
		t.Fatal("statistics card source toggle did not switch the active pane")
	}
	tester.Key(0, ui.KeyEscape)
	if host.statsOpen.Peek() {
		t.Fatal("Escape did not close the statistics card")
	}
	tester.Click(badge)
	tester.ClickAt(ui.Point{X: 300, Y: 300})
	if host.statsOpen.Peek() {
		t.Fatal("outside press did not close the statistics card")
	}
}

func TestRailHoverBreadcrumbAndJump(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	tester.Frame()
	win := app.ctrl.App().ActiveWindow()
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil {
		t.Fatal("rail fixture has no document")
	}
	headings := md.Doc.Outline()
	if len(headings) < 3 || host.railH <= 0 {
		t.Fatalf("rail fixture headings=%d height=%v", len(headings), host.railH)
	}
	ticks := railTicks(headings, md.Doc.Source(), host.railH,
		activeHeading(headings, md.Doc.Source(), md.Doc.SourceSelection().Caret.Offset))
	index := 1
	if got := railTickWidth(ticks[index].width, index, index); got <= ticks[index].width {
		t.Fatalf("hovered tick width %v is not widened from %v", got, ticks[index].width)
	}
	rect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.SidebarOutline))
	if !ok {
		t.Fatal("tick rail is not laid out")
	}
	point := ui.Point{X: rect.X + 12, Y: rect.Y + ticks[index].y + 1}
	tester.MoveTo(point)
	tester.Frame()
	if host.railHover.Peek() != index {
		t.Fatalf("rail hover index = %d, want %d (point %v rect %v height %v tick %v)",
			host.railHover.Peek(), index, point, rect, host.railH, ticks[index])
	}
	crumb := railBreadcrumb(headings, index)
	if !tester.HasText(crumb) {
		t.Fatalf("rail card does not show breadcrumb %q", crumb)
	}
	tester.ClickAt(point)
	if got := md.Doc.SourceSelection().Caret.Offset; got != headings[index].SourceStart {
		t.Fatalf("rail jump caret = %d, want %d", got, headings[index].SourceStart)
	}
}

func TestSidebarContextMenuFileOps(t *testing.T) {
	var tree *workspace.Tree
	var root, trash string
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		root, trash = t.TempDir(), filepath.Join(t.TempDir(), "trash")
		if err := os.WriteFile(filepath.Join(root, "notes.md"), []byte("# Notes\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "drafts"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "drafts", "inside.md"), []byte("# Inside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var err error
		tree, err = workspace.NewTreeWithOptions(root, workspace.TreeOptions{TrashDir: trash})
		if err != nil {
			t.Fatal(err)
		}
		if err := tree.Expand(""); err != nil {
			t.Fatal(err)
		}
		controller.mu.Lock()
		controller.tree = tree
		controller.mu.Unlock()
		if err := controller.OpenPath(filepath.Join(root, "drafts", "inside.md")); err != nil {
			t.Fatal(err)
		}
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarFiles
		controller.Touch()
	})
	tester.Frame()
	menu := func() {
		t.Helper()
		if err := tester.RightClick("notes.md"); err != nil {
			t.Fatal(err)
		}
	}
	menu()
	for _, key := range []i18n.Key{i18n.SidebarNewFile, i18n.SidebarNewFolder, i18n.SidebarRename,
		i18n.SidebarDelete, i18n.SidebarCopyRelativePath, i18n.SidebarCopyAbsolutePath,
		i18n.SidebarCopyMarkdownPath, i18n.SidebarReveal} {
		if !tester.HasText(i18n.T(i18n.LangEN, key)) {
			t.Errorf("tree context menu lacks %q", i18n.T(i18n.LangEN, key))
		}
	}
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarCopyRelativePath)); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != "notes.md" {
		t.Fatalf("relative path clipboard = %q", got)
	}
	menu()
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarCopyAbsolutePath)); err != nil {
		t.Fatal(err)
	}
	if got, want := tester.Clipboard(), filepath.Join(tree.Root(), "notes.md"); got != want {
		t.Fatalf("absolute path clipboard = %q, want %q", got, want)
	}
	menu()
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarCopyMarkdownPath)); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != "[notes](<notes.md>)" {
		t.Fatalf("markdown path clipboard = %q", got)
	}
	menu()
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarNewFile)); err != nil {
		t.Fatal(err)
	}
	created := filepath.Join(root, "Untitled.md")
	if _, err := os.Stat(created); err != nil {
		t.Fatalf("New File did not create %s: %v", created, err)
	}
	host.cancelTreeRename()
	menu()
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarNewFolder)); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "New Folder")); err != nil || !info.IsDir() {
		t.Fatalf("New Folder did not create a folder: %v", err)
	}
	host.cancelTreeRename()
	menu()
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarRename)); err != nil {
		t.Fatal(err)
	}
	if host.treeRenameRel.Peek() != "notes.md" {
		t.Fatalf("inline rename target = %q", host.treeRenameRel.Peek())
	}
	host.treeRename.Set("renamed.md")
	host.commitTreeRename()
	tester.Frame()
	if _, err := os.Stat(filepath.Join(root, "renamed.md")); err != nil {
		t.Fatalf("inline rename did not move notes.md: %v", err)
	}
	host.beginTreeRename(tree.Node("renamed.md"))
	host.treeRename.Set("../escape.md")
	host.commitTreeRename()
	if _, err := os.Stat(filepath.Join(root, "renamed.md")); err != nil {
		t.Fatalf("invalid rename moved the source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape.md")); !os.IsNotExist(err) {
		t.Fatalf("invalid rename escaped the workspace: %v", err)
	}
	oldKey := filepath.Join(tree.Root(), "drafts", "inside.md")
	if app.ctrl.Document(oldKey) == nil {
		t.Fatal("folder fixture document is not open")
	}
	tester.RightClick("drafts")
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarRename)); err != nil {
		t.Fatal(err)
	}
	host.treeRename.Set("archive")
	host.commitTreeRename()
	tester.Frame()
	newKey := filepath.Join(tree.Root(), "archive", "inside.md")
	if _, err := os.Stat(newKey); err != nil {
		t.Fatalf("folder rename did not move inside.md: %v", err)
	}
	if app.ctrl.Document(oldKey) != nil || app.ctrl.Document(newKey) == nil {
		t.Fatal("folder rename did not migrate the open document")
	}
	if got := app.ctrl.ActiveKey(); got != newKey {
		t.Fatalf("active document key after folder rename = %q, want %q", got, newKey)
	}
	canceled := false
	app.ctrl.mu.Lock()
	app.ctrl.watches[newKey] = func() { canceled = true }
	app.ctrl.mu.Unlock()
	tester.RightClick("archive")
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarDelete)); err != nil {
		t.Fatal(err)
	}
	if !canceled {
		t.Fatal("folder delete left the open document watcher running")
	}
	if md := app.ctrl.Document(newKey); md == nil || !md.ExternallyDeleted() {
		t.Fatal("folder delete did not mark the open document externally deleted")
	}
	if got := app.ctrl.Notice(); got != i18n.StatusDeleted {
		t.Fatalf("folder delete notice = %q, want %q", got, i18n.StatusDeleted)
	}
	if err := tester.RightClick("renamed.md"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SidebarDelete)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.md")); !os.IsNotExist(err) {
		t.Fatalf("Move to Trash left the source behind: %v", err)
	}
	entries, err := os.ReadDir(trash)
	if err != nil || len(entries) == 0 {
		t.Fatalf("Move to Trash did not use the isolated trash: %v %v", entries, err)
	}
	wantRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if host.ctrl.Tree() != tree || app.ctrl.Tree().Root() != wantRoot {
		t.Fatal("tree context menu did not reuse the active workspace")
	}
}
