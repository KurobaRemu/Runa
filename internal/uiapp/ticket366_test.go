package uiapp

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func ticket366Settle(t *testing.T, tester *ui.Tester) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if !tester.Animating() {
			return
		}
		tester.Advance(16 * time.Millisecond)
	}
	t.Fatalf("animations did not settle")
}

func ticket366ButtonsNamed(tester *ui.Tester, name string) []ui.AccessInfo {
	var buttons []ui.AccessInfo
	for _, info := range tester.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name {
			buttons = append(buttons, info)
		}
	}
	return buttons
}

func ticket366ButtonNamed(t *testing.T, tester *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	buttons := ticket366ButtonsNamed(tester, name)
	if len(buttons) == 0 {
		t.Fatalf("button %q is not rendered", name)
	}
	return buttons[0]
}

func ticket366WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ticket366TabID(t *testing.T, app *App, win *shell.WindowState, title string) string {
	t.Helper()
	for _, tab := range win.Tabs {
		if app.ctrl.Title(tab) == title {
			return tab.ID
		}
	}
	t.Fatalf("tab %q is not open", title)
	return ""
}

func ticket366SlotRect(pill ui.Rect) ui.Rect {
	return ui.Rect{X: pill.X + pill.W - 24, Y: pill.Y + (pill.H-16)/2, W: 16, H: 16}
}

func ticket366Pixel(img *image.RGBA, width, height float32, point ui.Point) [3]uint8 {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 {
		return [3]uint8{}
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x := min(max(int(point.X*scaleX), img.Bounds().Min.X), img.Bounds().Max.X-1)
	y := min(max(int(point.Y*scaleY), img.Bounds().Min.Y), img.Bounds().Max.Y-1)
	at := img.RGBAAt(x, y)
	return [3]uint8{at.R, at.G, at.B}
}

func ticket366PixelDiff(left, right [3]uint8) int {
	return max(
		ticket366Abs(int(left[0])-int(right[0])),
		max(ticket366Abs(int(left[1])-int(right[1])), ticket366Abs(int(left[2])-int(right[2]))),
	)
}

func ticket366Abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func ticket366SlotPixels(img *image.RGBA, width, height float32, rect ui.Rect, background style.Color) (int, int) {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 {
		return 0, 0
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x0 := max(int(rect.X*scaleX), img.Bounds().Min.X)
	y0 := max(int(rect.Y*scaleY), img.Bounds().Min.Y)
	x1 := min(int((rect.X+rect.W)*scaleX), img.Bounds().Max.X)
	y1 := min(int((rect.Y+rect.H)*scaleY), img.Bounds().Max.Y)
	nonBackground, accent := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			at := img.RGBAAt(x, y)
			diff := max(
				ticket366Abs(int(at.R)-int(background.R)),
				max(ticket366Abs(int(at.G)-int(background.G)), ticket366Abs(int(at.B)-int(background.B))),
			)
			if diff > 22 {
				nonBackground++
			}
			if int(at.B)-int(at.R) >= 24 && int(at.B)-int(at.G) >= 10 {
				accent++
			}
		}
	}
	return nonBackground, accent
}

func ticket366InkPixels(img *image.RGBA, width, height float32, rect ui.Rect, background [3]uint8) int {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 {
		return 0
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x0 := max(int(rect.X*scaleX), img.Bounds().Min.X)
	y0 := max(int(rect.Y*scaleY), img.Bounds().Min.Y)
	x1 := min(int((rect.X+rect.W)*scaleX), img.Bounds().Max.X)
	y1 := min(int((rect.Y+rect.H)*scaleY), img.Bounds().Max.Y)
	ink := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			at := img.RGBAAt(x, y)
			diff := max(
				ticket366Abs(int(at.R)-int(background[0])),
				max(ticket366Abs(int(at.G)-int(background[1])), ticket366Abs(int(at.B)-int(background[2]))),
			)
			if diff > 22 {
				ink++
			}
		}
	}
	return ink
}

func ticket366TreeButton(tester *ui.Tester, name string) *ui.AccessInfo {
	for _, info := range tester.AccessAll() {
		if info.Role != ui.RoleButton || info.Name != name || info.Offscreen {
			continue
		}
		if info.Bounds.X >= 0 && info.Bounds.X < 240 && info.Bounds.Y > 64 && info.Bounds.W > 2 && info.Bounds.H > 2 {
			copy := info
			return &copy
		}
	}
	return nil
}

func ticket366SidebarGrip(t *testing.T, tester *ui.Tester, width float32, y float32) ui.Point {
	t.Helper()
	for dx := float32(-24); dx <= 16; dx++ {
		point := ui.Point{X: width + dx, Y: y}
		tester.MoveTo(point)
		tester.Frame()
		if tester.Cursor() == style.CursorResizeEW {
			return point
		}
	}
	t.Fatalf("could not locate sidebar grip near x=%.1f (cursor=%v)", width, tester.Cursor())
	return ui.Point{}
}

func TestTicket366FirstOpenFolderRefreshesSidebar(t *testing.T) {
	root := t.TempDir()
	ticket366WriteFile(t, filepath.Join(root, "fresh.md"), "# Fresh\n")
	app, host, tester := mountRenderedApp(t, 1000, 700, nil)
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	if win == nil || !win.Sidebar.Visible {
		t.Fatal("fixture does not start with a visible sidebar")
	}
	if host.treeSnap != nil {
		t.Fatal("host captured a tree snapshot before any folder opened")
	}
	noFolder := i18n.T(i18n.LangEN, i18n.SidebarNoFolder)
	if _, ok := tester.Find(noFolder); !ok {
		t.Fatal("empty workspace did not render the no-folder sidebar")
	}
	rev := host.treeRev.Peek()
	if err := app.ctrl.OpenFolder(root); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if host.treeRev.Peek() == rev {
		t.Fatal("first OpenFolder did not refresh the tree signal")
	}
	if _, ok := tester.Find(noFolder); ok {
		t.Fatal("No Folder Open remained after the first OpenFolder")
	}
	if row := ticket366TreeButton(tester, "fresh.md"); row == nil {
		t.Fatal("file tree did not appear after the first OpenFolder")
	}
	if !win.Sidebar.Visible || !host.sidebarVisible.Peek() {
		t.Fatal("first OpenFolder changed sidebar visibility")
	}
	ticket366Settle(t, tester)
	assertCleanGraph(t, tester)
}

func TestTicket366SidebarCollapsePreservesContentWidth(t *testing.T) {
	app, _, tester := mountRenderedApp(t, 900, 640, nil)
	ticket366Settle(t, tester)
	noFolder := i18n.T(i18n.LangEN, i18n.SidebarNoFolder)
	before, ok := tester.Find(noFolder)
	if !ok {
		t.Fatal("empty workspace did not render the no-folder sidebar")
	}
	background := ticket366Pixel(tester.Image(), 900, 640, ui.Point{X: 210, Y: before.Y + before.H/2})
	beforeInk := ticket366InkPixels(tester.Image(), 900, 640, before, background)
	if beforeInk < 20 {
		t.Fatalf("no-folder sidebar rendered too little text ink before collapse: %d", beforeInk)
	}
	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	midInk := ticket366InkPixels(tester.Image(), 900, 640, before, background)
	if midInk < beforeInk/2 {
		t.Fatalf("sidebar text reflowed during collapse: before=%d mid=%d", beforeInk, midInk)
	}
	ticket366Settle(t, tester)
	if _, ok := tester.Find(noFolder); ok {
		t.Fatal("sidebar content remained after collapse")
	}
	assertCleanGraph(t, tester)
}

func TestTicket366SidebarCollapseAndDoubleClickReset(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	tab := win.ActiveTab()
	if tab == nil || tab.FocusedLeaf() == nil {
		t.Fatal("sidebar fixture has no focused document")
	}
	leafID := tab.FocusedLeaf().PaneID
	editor, ok := host.editors[leafID]
	if !ok || !editor.Valid() {
		t.Fatal("sidebar fixture has no editor")
	}
	editorID := editor.ID()
	beforeX := editor.Bounds().X
	workspaceBefore := host.workspaceSig.Peek()
	defaultWidth := host.metrics.SidebarDefaultW
	if !win.Sidebar.Visible || host.sidebarW.Peek() != defaultWidth {
		t.Fatalf("sidebar fixture visible=%v width=%.1f", win.Sidebar.Visible, host.sidebarW.Peek())
	}

	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	if host.sidebarVisible.Peek() {
		t.Fatal("sidebar signal did not collapse")
	}
	if !tester.Animating() {
		t.Fatal("sidebar collapse did not start an animation")
	}
	tester.Advance(64 * time.Millisecond)
	midX := editor.Bounds().X
	ticket366Settle(t, tester)
	finalX := editor.Bounds().X
	if !(midX < beforeX && midX > finalX) {
		t.Fatalf("sidebar collapse was not mid-flight: before=%.1f mid=%.1f final=%.1f", beforeX, midX, finalX)
	}
	if win.Sidebar.Visible || host.sidebarVisible.Peek() {
		t.Fatal("sidebar did not reach its collapsed target")
	}
	if host.workspaceSig.Peek() != workspaceBefore {
		t.Fatal("collapsing the sidebar rebuilt the workspace shell")
	}
	if got, ok := host.editors[leafID]; !ok || !got.Valid() || got.ID() != editorID {
		t.Fatal("collapsing the sidebar replaced the workspace editor")
	}
	if host.sidebarW.Peek() != defaultWidth {
		t.Fatalf("collapsed sidebar width changed to %.1f", host.sidebarW.Peek())
	}
	if _, visible := tester.Find(i18n.T(i18n.LangEN, i18n.SidebarFiles)); visible {
		t.Fatal("sidebar content remained visible after collapse")
	}
	tester.Advance(400 * time.Millisecond)
	if tester.Animating() {
		t.Fatal("sidebar collapse left an animation loop running")
	}

	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	if !tester.Animating() {
		t.Fatal("sidebar expansion did not start an animation")
	}
	ticket366Settle(t, tester)
	if !win.Sidebar.Visible || !host.sidebarVisible.Peek() {
		t.Fatal("sidebar did not re-expand")
	}
	if math.Abs(float64(editor.Bounds().X-beforeX)) > 1.5 {
		t.Fatalf("editor did not return after sidebar expansion: before=%.1f after=%.1f", beforeX, editor.Bounds().X)
	}

	grip := ticket366SidebarGrip(t, tester, host.sidebarW.Peek(), 260)
	tester.PressButton(grip, 0, 1)
	tester.MoveTo(ui.Point{X: grip.X + 60, Y: grip.Y})
	tester.ReleaseButton(ui.Point{X: grip.X + 60, Y: grip.Y}, 0)
	tester.Frame()
	if host.sidebarW.Peek() <= defaultWidth {
		t.Fatalf("sidebar drag did not resize: %.1f", host.sidebarW.Peek())
	}
	if win.Sidebar.Width <= defaultWidth {
		t.Fatalf("sidebar drag did not update window state: %.1f", win.Sidebar.Width)
	}

	resetPoint := ticket366SidebarGrip(t, tester, host.sidebarW.Peek(), grip.Y)
	tester.ClickCount(resetPoint, 2)
	tester.Frame()
	if host.sidebarW.Peek() != defaultWidth {
		t.Fatalf("double-click reset width = %.1f, want %.1f", host.sidebarW.Peek(), defaultWidth)
	}
	if win.Sidebar.Width != defaultWidth {
		t.Fatalf("double-click reset model width = %.1f, want %.1f", win.Sidebar.Width, defaultWidth)
	}
	if err := app.ctrl.Flush(); err != nil {
		t.Fatal(err)
	}
	session, err := settings.NewSessionStore(app.ctrl.stateDir).Load()
	if err != nil {
		t.Fatal(err)
	}
	persisted := false
	for _, saved := range session.Windows {
		if saved != nil && saved.ID == win.ID {
			persisted = saved.Sidebar.Width == defaultWidth
		}
	}
	if !persisted {
		t.Fatalf("reset sidebar width was not persisted in session: %+v", session.Windows)
	}
	assertCleanGraph(t, tester)
}

func TestTicket366SegmentedMatchTransition(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	ticket366Settle(t, tester)
	if host.sidebarPanel.Peek() != shell.SidebarFiles {
		t.Fatalf("initial panel = %v, want files", host.sidebarPanel.Peek())
	}
	filesName := i18n.T(i18n.LangEN, i18n.SidebarFiles)
	outlineName := i18n.T(i18n.LangEN, i18n.SidebarOutline)
	filesBefore := ticket366ButtonNamed(t, tester, filesName)
	outlineBefore := ticket366ButtonNamed(t, tester, outlineName)
	tester.MoveTo(ui.Point{X: 650, Y: 360})
	ticket366Settle(t, tester)

	tester.ClickAt(outlineBefore.Bounds.Center())
	if host.sidebarPanel.Peek() != shell.SidebarOutline {
		t.Fatalf("panel did not switch to outline: %v", host.sidebarPanel.Peek())
	}
	if !tester.Animating() {
		t.Fatal("Files to Outline did not animate")
	}
	filesMid := ticket366ButtonNamed(t, tester, filesName)
	outlineMid := ticket366ButtonNamed(t, tester, outlineName)
	if math.Abs(float64(filesMid.Bounds.X-filesBefore.Bounds.X)) > 1 ||
		math.Abs(float64(outlineMid.Bounds.X-outlineBefore.Bounds.X)) > 1 {
		t.Fatal("segmented track moved while its Match thumb glided")
	}
	tester.Advance(64 * time.Millisecond)
	if !tester.Animating() {
		t.Fatal("segmented Match animation ended too early")
	}
	ticket366Settle(t, tester)
	if _, ok := tester.AccessByRole(ui.RoleButton, "排版与节奏 Typography"); !ok {
		t.Fatal("outline panel did not render its heading rows")
	}

	filesNow := ticket366ButtonNamed(t, tester, filesName)
	tester.ClickAt(filesNow.Bounds.Center())
	if host.sidebarPanel.Peek() != shell.SidebarFiles {
		t.Fatalf("panel did not switch back to files: %v", host.sidebarPanel.Peek())
	}
	if !tester.Animating() {
		t.Fatal("Outline to Files did not animate")
	}
	ticket366Settle(t, tester)
	filesAfter := ticket366ButtonNamed(t, tester, filesName)
	outlineAfter := ticket366ButtonNamed(t, tester, outlineName)
	if math.Abs(float64(filesAfter.Bounds.X-filesBefore.Bounds.X)) > 1 ||
		math.Abs(float64(outlineAfter.Bounds.X-outlineBefore.Bounds.X)) > 1 {
		t.Fatal("segmented track was rebuilt across panel changes")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "sample.md"); !ok {
		t.Fatal("file tree did not return after switching back")
	}
	if app.ctrl.ActiveTab() == nil {
		t.Fatal("panel switch cleared the active tab")
	}
	assertCleanGraph(t, tester)
}

func TestTicket366TabStripPositionMatchHoverAndMask(t *testing.T) {
	t.Run("hover_dirty_position", func(t *testing.T) {
		app, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
			openTestFolder(t, controller, "sample.md", "notes.md", "README.md")
		})
		ticket366Settle(t, tester)
		win := app.ctrl.App().ActiveWindow()
		if len(win.Tabs) != 3 {
			t.Fatalf("tab fixture = %d tabs, want 3", len(win.Tabs))
		}
		sampleID := ticket366TabID(t, app, win, "sample.md")
		notesID := ticket366TabID(t, app, win, "notes.md")
		readmeID := ticket366TabID(t, app, win, "README.md")
		canvas := host.pal.Get().Canvas
		away := ui.Point{X: 650, Y: 360}
		tester.MoveTo(away)
		ticket366Settle(t, tester)

		activeSlot := ticket366SlotRect(host.pillsByID[readmeID].Bounds())
		if nonBackground, _ := ticket366SlotPixels(tester.Image(), 1000, 700, activeSlot, canvas); nonBackground == 0 {
			t.Fatal("active clean tab does not show its close button at rest")
		}
		cleanSlot := ticket366SlotRect(host.pillsByID[notesID].Bounds())
		if nonBackground, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); nonBackground != 0 || accent != 0 {
			t.Fatalf("inactive clean tab shows controls at rest: nonBackground=%d accent=%d", nonBackground, accent)
		}
		cleanPill := host.pillsByID[notesID].Bounds()
		tester.MoveTo(ui.Point{X: cleanPill.X + 12, Y: cleanPill.Y + cleanPill.H/2})
		tester.Frame()
		if !tester.Animating() {
			t.Fatal("hovering a clean tab did not animate close reveal")
		}
		ticket366Settle(t, tester)
		if nonBackground, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); nonBackground == 0 || accent != 0 {
			t.Fatalf("hovered clean tab close state: nonBackground=%d accent=%d", nonBackground, accent)
		}
		tester.MoveTo(away)
		ticket366Settle(t, tester)
		if nonBackground, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); nonBackground != 0 || accent != 0 {
			t.Fatalf("inactive clean tab did not hide close after hover: nonBackground=%d accent=%d", nonBackground, accent)
		}

		notesTab := tabByID(win, notesID)
		if notesTab == nil || len(notesTab.DocKeys()) == 0 {
			t.Fatal("inactive notes tab has no document")
		}
		editTestDoc(t, app.ctrl, notesTab.DocKeys()[0], "# notes\n\nunsaved change\n")
		tester.Frame()
		ticket366Settle(t, tester)
		if !host.tabDirty(notesID) {
			t.Fatal("notes tab did not become dirty")
		}
		if nonBackground, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); nonBackground == 0 || accent == 0 {
			t.Fatalf("dirty tab does not show its dot at rest: nonBackground=%d accent=%d", nonBackground, accent)
		}
		tester.MoveTo(ui.Point{X: cleanPill.X + 12, Y: cleanPill.Y + cleanPill.H/2})
		tester.Frame()
		if !tester.Animating() {
			t.Fatal("hovering a dirty tab did not animate dot-close swap")
		}
		ticket366Settle(t, tester)
		if nonBackground, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); nonBackground == 0 || accent != 0 {
			t.Fatalf("dirty tab did not swap dot for close on hover: nonBackground=%d accent=%d", nonBackground, accent)
		}
		tester.MoveTo(away)
		ticket366Settle(t, tester)
		if _, accent := ticket366SlotPixels(tester.Image(), 1000, 700, cleanSlot, canvas); accent == 0 {
			t.Fatal("dirty tab dot did not return after hover")
		}

		app.ctrl.ActivateTabIn(win.ID, notesID)
		tester.Frame()
		if host.activeTabID.Peek() != notesID {
			t.Fatal("active tab signal did not switch")
		}
		if !tester.Animating() {
			t.Fatal("active tab Match switch did not animate")
		}
		ticket366Settle(t, tester)
		app.ctrl.ActivateTabIn(win.ID, sampleID)
		tester.Frame()
		if !tester.Animating() {
			t.Fatal("second active tab Match switch did not animate")
		}
		ticket366Settle(t, tester)
		if host.activeTabID.Peek() != sampleID {
			t.Fatal("active tab did not settle on the second switch")
		}

		tester.MoveTo(away)
		ticket366Settle(t, tester)
		beforeOrder := append([]string(nil), host.tabsSig.Peek()...)
		beforeIDs := map[string]uint64{}
		for _, tab := range win.Tabs {
			beforeIDs[tab.ID] = host.pillsByID[tab.ID].ID()
		}
		lastID := beforeOrder[len(beforeOrder)-1]
		movedBefore := host.pillsByID[lastID].Bounds().X
		if err := app.ctrl.ReorderTab(win.ID, lastID, 0); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if got := host.tabsSig.Peek(); len(got) == 0 || got[0] != lastID {
			t.Fatalf("reorder signal order = %v, want %q first", got, lastID)
		}
		if !tester.Animating() {
			t.Fatal("tab reorder Position transition did not run")
		}
		for id, before := range beforeIDs {
			if got := host.pillsByID[id]; !got.Valid() || got.ID() != before {
				t.Fatalf("tab %q was remounted during reorder", id)
			}
		}
		tester.Advance(80 * time.Millisecond)
		movedMid := host.pillsByID[lastID].Bounds().X
		ticket366Settle(t, tester)
		movedAfter := host.pillsByID[lastID].Bounds().X
		if !(movedAfter < movedBefore && movedMid < movedBefore && movedMid > movedAfter) {
			t.Fatalf("tab Position was not mid-flight: before=%.1f mid=%.1f after=%.1f", movedBefore, movedMid, movedAfter)
		}

		readmePill := host.pillsByID[readmeID].Bounds()
		tester.MoveTo(ui.Point{X: readmePill.X + 12, Y: readmePill.Y + readmePill.H/2})
		ticket366Settle(t, tester)
		readmeSlot := ticket366SlotRect(host.pillsByID[readmeID].Bounds())
		tester.ClickAt(readmeSlot.Center())
		if len(win.Tabs) != 2 {
			t.Fatalf("closing a tab left %d tabs, want 2", len(win.Tabs))
		}
		if !tester.Animating() {
			t.Fatal("tab close Position transition did not run")
		}
		if host.pillsByID[readmeID].Valid() {
			t.Fatal("closed tab pill remained mapped")
		}
		ticket366Settle(t, tester)
		tester.MoveTo(away)
		ticket366Settle(t, tester)
		assertCleanGraph(t, tester)
	})

	t.Run("overflow_mask_persistent_scroll", func(t *testing.T) {
		app, host, tester := mountRenderedApp(t, 680, 600, func(t *testing.T, controller *Controller) {
			openTestFolder(t, controller, "sample.md", "notes.md", "README.md")
		})
		ticket366Settle(t, tester)
		win := app.ctrl.App().ActiveWindow()
		if host.tabsOverflow.Peek() {
			t.Fatal("three normal tabs unexpectedly overflow at 680pt")
		}
		beforeIDs := map[string]uint64{}
		for _, tab := range win.Tabs {
			beforeIDs[tab.ID] = host.pillsByID[tab.ID].ID()
		}
		if _, err := app.ctrl.NewTab(); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if len(win.Tabs) != 4 {
			t.Fatalf("fourth tab was not added: %d tabs", len(win.Tabs))
		}
		if !tester.Animating() {
			t.Fatal("adding the fourth tab did not retain tab motion")
		}
		tester.Frame()
		if !host.tabsOverflow.Peek() {
			bounds := map[string]ui.Rect{}
			for _, tab := range win.Tabs {
				if pill := host.pillsByID[tab.ID]; pill.Valid() {
					bounds[tab.ID] = pill.Bounds()
				}
			}
			t.Fatalf("fourth tab did not cross the overflow mask threshold: bounds=%+v size=%+v", bounds, host.ctx.Size().Get())
		}
		for id, before := range beforeIDs {
			if got := host.pillsByID[id]; !got.Valid() || got.ID() != before {
				t.Fatalf("existing tab %q remounted across the mask threshold", id)
			}
		}
		ticket366Settle(t, tester)
		activeID := win.ActiveTabID
		activePillID := host.pillsByID[activeID].ID()
		pill := host.pillsByID[activeID].Bounds()
		if pill.X+pill.W <= 680-tabsRightReserve-4 {
			t.Fatalf("fourth tab does not cross the right-action overflow threshold: pill=%+v", pill)
		}
		if pill.X > 610 || pill.X+pill.W <= 638 {
			t.Fatalf("active tab does not cover the mask sample points: pill=%+v", pill)
		}

		tester.Resize(640, 600)
		tester.Frame()
		ticket366Settle(t, tester)
		if !host.tabsOverflow.Peek() {
			t.Fatal("overflow mask deactivated while narrowing into the viewport edge")
		}
		sampleY := pill.Y + 2
		maskedSolid := ticket366Pixel(tester.Image(), 640, 600, ui.Point{X: 610, Y: sampleY})
		maskedEdge := ticket366Pixel(tester.Image(), 640, 600, ui.Point{X: 636, Y: sampleY})
		maskedDiff := ticket366PixelDiff(maskedSolid, maskedEdge)

		tester.Resize(900, 600)
		tester.Frame()
		ticket366Settle(t, tester)
		if host.tabsOverflow.Peek() {
			t.Fatal("overflow mask stayed active after widening")
		}
		if got := host.pillsByID[activeID]; !got.Valid() || got.ID() != activePillID {
			t.Fatal("active tab pill remounted while crossing the mask threshold")
		}
		for id, before := range beforeIDs {
			if got := host.pillsByID[id]; !got.Valid() || got.ID() != before {
				t.Fatalf("existing tab %q remounted while crossing the mask threshold", id)
			}
		}
		wideSolid := ticket366Pixel(tester.Image(), 900, 600, ui.Point{X: 610, Y: sampleY})
		wideEdge := ticket366Pixel(tester.Image(), 900, 600, ui.Point{X: 636, Y: sampleY})
		wideDiff := ticket366PixelDiff(wideSolid, wideEdge)
		if maskedDiff <= wideDiff+2 {
			t.Fatalf("horizontal fade mask was not visible: maskedDiff=%d wideDiff=%d solid=%v edge=%v wide=%v/%v",
				maskedDiff, wideDiff, maskedSolid, maskedEdge, wideSolid, wideEdge)
		}
		assertCleanGraph(t, tester)
	})
}

func TestTicket366FolderChevronAndSubtreeCollapse(t *testing.T) {
	root := t.TempDir()
	ticket366WriteFile(t, filepath.Join(root, "docs", "child.md"), "# Child\n")
	ticket366WriteFile(t, filepath.Join(root, "docs", "other.md"), "# Other\n")
	ticket366WriteFile(t, filepath.Join(root, "root.md"), "# Root\n")
	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(filepath.Join(root, "root.md")); err != nil {
			t.Fatal(err)
		}
	})
	ticket366Settle(t, tester)
	if host.sidebarPanel.Peek() != shell.SidebarFiles {
		t.Fatal("folder fixture is not on the Files panel")
	}
	treeRev := host.treeRev.Peek()
	docsBefore := ticket366ButtonNamed(t, tester, "docs")
	rootBefore := ticket366ButtonNamed(t, tester, "root.md")
	if ticket366TreeButton(tester, "child.md") != nil {
		t.Fatal("collapsed folder rendered child rows before expansion")
	}

	tester.ClickAt(docsBefore.Bounds.Center())
	if host.treeRev.Peek() != treeRev {
		t.Fatal("expanding a folder rebuilt the whole tree")
	}
	if open := host.folderOpen["docs"]; open == nil || !open.Peek() {
		t.Fatal("folder expansion signal did not open")
	}
	if !tester.Animating() {
		t.Fatal("folder expansion did not animate")
	}
	tester.Advance(72 * time.Millisecond)
	expandingY := ticket366ButtonNamed(t, tester, "root.md").Bounds.Y
	ticket366Settle(t, tester)
	expandedY := ticket366ButtonNamed(t, tester, "root.md").Bounds.Y
	if !(expandedY > rootBefore.Bounds.Y+30 && expandingY > rootBefore.Bounds.Y && expandingY < expandedY) {
		t.Fatalf("folder subtree did not expand smoothly: before=%.1f mid=%.1f after=%.1f",
			rootBefore.Bounds.Y, expandingY, expandedY)
	}
	child := ticket366TreeButton(tester, "child.md")
	if child == nil || child.Bounds.H < 20 {
		t.Fatalf("expanded folder did not render its child row: %+v", child)
	}

	docsExpanded := ticket366ButtonNamed(t, tester, "docs")
	tester.ClickAt(docsExpanded.Bounds.Center())
	if host.treeRev.Peek() != treeRev {
		t.Fatal("collapsing a folder rebuilt the whole tree")
	}
	if open := host.folderOpen["docs"]; open == nil || open.Peek() {
		t.Fatal("folder expansion signal did not close")
	}
	if !tester.Animating() {
		t.Fatal("folder collapse did not animate")
	}
	tester.Advance(72 * time.Millisecond)
	collapsingY := ticket366ButtonNamed(t, tester, "root.md").Bounds.Y
	ticket366Settle(t, tester)
	collapsedY := ticket366ButtonNamed(t, tester, "root.md").Bounds.Y
	if !(collapsingY < expandedY && collapsingY > collapsedY && math.Abs(float64(collapsedY-rootBefore.Bounds.Y)) < 1.5) {
		t.Fatalf("folder subtree did not collapse smoothly: expanded=%.1f mid=%.1f collapsed=%.1f baseline=%.1f",
			expandedY, collapsingY, collapsedY, rootBefore.Bounds.Y)
	}
	if child := ticket366TreeButton(tester, "child.md"); child != nil {
		t.Fatalf("collapsed folder still shows child rows: %+v", child)
	}
	tester.MoveTo(ui.Point{X: 650, Y: 360})
	ticket366Settle(t, tester)
	assertCleanGraph(t, tester)
}

func TestTicket366SplitCollapseAndPressScale(t *testing.T) {
	motion := theme.DefaultMotion()
	for _, width := range []float32{16, 26, 120, 420, 800} {
		scale := theme.ClampedPressScale(width, motion.PressScale, motion.PressMaxInset)
		if scale < motion.PressScale || scale > 1 {
			t.Fatalf("press scale at width %.1f = %.4f, want [%.4f, 1]", width, scale, motion.PressScale)
		}
		inset := (1 - scale) * width / 2
		if inset > motion.PressMaxInset+0.0001 {
			t.Fatalf("press inset at width %.1f = %.4f, max %.4f", width, inset, motion.PressMaxInset)
		}
		rawInset := (1 - motion.PressScale) * width / 2
		if rawInset <= motion.PressMaxInset {
			if math.Abs(float64(scale-motion.PressScale)) > 0.0001 {
				t.Fatalf("unclamped press scale at width %.1f = %.4f, want %.4f", width, scale, motion.PressScale)
			}
		} else if math.Abs(float64(inset-motion.PressMaxInset)) > 0.01 {
			t.Fatalf("clamped press inset at width %.1f = %.4f, want %.4f", width, inset, motion.PressMaxInset)
		}
	}

	cases := []struct {
		name  string
		width float32
		cmd   keymap.CommandID
	}{
		{"split_right_wide", 1100, keymap.CmdSplitRight},
		{"split_dual_narrow", 780, keymap.CmdSplitDualMode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, host, tester := mountRenderedApp(t, tc.width, 700, func(t *testing.T, controller *Controller) {
				openTestFolder(t, controller, "sample.md")
			})
			ticket366Settle(t, tester)
			if got := host.pressScale(20); got != theme.ClampedPressScale(20, motion.PressScale, motion.PressMaxInset) {
				t.Fatalf("host narrow press scale = %.4f", got)
			}
			if got := host.pressScale(420); got != theme.ClampedPressScale(420, motion.PressScale, motion.PressMaxInset) {
				t.Fatalf("host wide press scale = %.4f", got)
			}
			win := app.ctrl.App().ActiveWindow()
			if got := len(win.ActiveTab().Root.PaneIDs()); got != 1 {
				t.Fatalf("split fixture starts with %d panes", got)
			}
			initialLeaf := win.ActiveTab().FocusedLeaf()
			if initialLeaf == nil {
				t.Fatal("split fixture has no focused leaf")
			}
			initialEditor, ok := host.editors[initialLeaf.PaneID]
			if !ok || !initialEditor.Valid() {
				t.Fatal("split fixture has no editor")
			}
			initialBounds := initialEditor.Bounds()
			app.command(tc.cmd)
			tester.Frame()
			if got := len(win.ActiveTab().Root.PaneIDs()); got != 2 {
				t.Fatalf("split command produced %d panes", got)
			}
			if !tester.Animating() {
				t.Fatal("split did not animate")
			}
			tester.Advance(72 * time.Millisecond)
			if !tester.Animating() {
				t.Fatal("split animation ended before mid-flight")
			}
			ticket366Settle(t, tester)
			closeName := i18n.T(i18n.LangEN, i18n.PaneClose)
			closes := ticket366ButtonsNamed(tester, closeName)
			if len(closes) != 2 {
				t.Fatalf("split pane close buttons = %d, want 2", len(closes))
			}
			tester.PressButton(closes[0].Bounds.Center(), 0, 1)
			if !tester.Animating() {
				t.Fatal("pane close press sink did not animate")
			}
			tester.CancelPress()
			ticket366Settle(t, tester)
			closes = ticket366ButtonsNamed(tester, closeName)
			tester.ClickAt(closes[0].Bounds.Center())
			tester.Frame()
			if got := len(win.ActiveTab().Root.PaneIDs()); got != 1 {
				t.Fatalf("closing a split pane left %d panes", got)
			}
			left := win.ActiveTab().FocusedLeaf()
			if left == nil {
				t.Fatal("closing a split pane left no focused leaf")
			}
			closedEditor, ok := host.editors[left.PaneID]
			if !ok || !closedEditor.Valid() {
				t.Fatal("closing a split pane left no editor")
			}
			immediate := closedEditor.Bounds()
			if immediate.H < initialBounds.H-1.5 || immediate.W < initialBounds.W-1.5 {
				t.Fatalf("closing a split pane truncated the surviving leaf: initial=%+v immediate=%+v", initialBounds, immediate)
			}
			ticket366Settle(t, tester)
			settled := host.editors[left.PaneID].Bounds()
			if math.Abs(float64(settled.H-immediate.H)) > 1.5 ||
				math.Abs(float64(settled.W-immediate.W)) > 1.5 {
				t.Fatalf("surviving leaf kept resizing after split close: immediate=%+v settled=%+v", immediate, settled)
			}
			assertCleanGraph(t, tester)
		})
	}
}

func TestTicket366FocusedSourceExit(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	app.headless = true
	ticket366Settle(t, tester)

	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("source exit fixture has no active leaf")
	}
	initialLeaf := win.ActiveTab().FocusedLeaf()
	initialEditor, ok := host.editors[initialLeaf.PaneID]
	if !ok || !initialEditor.Valid() {
		t.Fatal("source exit fixture has no editor")
	}
	initialBounds := initialEditor.Bounds()

	app.command(keymap.CmdSplitDualMode)
	tester.Frame()
	tester.Frame()
	tab := win.ActiveTab()
	if tab == nil || len(tab.Root.PaneIDs()) != 2 {
		t.Fatalf("split dual mode did not create two panes")
	}
	source := tab.FocusedLeaf()
	if source == nil || source.Mode != shell.PaneSource {
		t.Fatalf("split dual mode focused %+v, want a Source pane", source)
	}
	view, ok := host.editors[source.PaneID]
	if !ok || !view.Valid() {
		t.Fatal("Source pane has no editor")
	}
	if !view.Focused() {
		view.Focus()
		tester.Frame()
		tester.Frame()
	}
	if !view.Focused() {
		t.Fatal("Source editor did not receive keyboard focus")
	}
	ticket366Settle(t, tester)

	app.command(keymap.CmdToggleSourceMode)
	tester.Frame()
	ticket366Settle(t, tester)
	if left := win.ActiveTab().FocusedLeaf(); left == nil || left.Mode != shell.PaneWYSIWYG {
		t.Fatalf("toggling a focused Source pane left %+v, want WYSIWYG", left)
	}

	app.command(keymap.CmdToggleSourceMode)
	tester.Frame()
	tester.Frame()
	source = win.ActiveTab().FocusedLeaf()
	if source == nil || source.Mode != shell.PaneSource {
		t.Fatalf("second Source toggle focused %+v, want a Source pane", source)
	}
	view, ok = host.editors[source.PaneID]
	if !ok || !view.Valid() || !view.Focused() {
		t.Fatal("Source editor did not regain keyboard focus")
	}
	ticket366Settle(t, tester)

	app.command(keymap.CmdClosePaneOrTab)
	tester.Frame()
	if tab := win.ActiveTab(); tab == nil || len(tab.Root.PaneIDs()) != 1 {
		t.Fatalf("closing the focused Source pane did not leave one pane: tab=%+v", tab)
	}
	if left := win.ActiveTab().FocusedLeaf(); left == nil || left.Mode != shell.PaneWYSIWYG {
		t.Fatalf("closing the focused Source pane left %+v, want focused WYSIWYG", left)
	}
	left := win.ActiveTab().FocusedLeaf()
	closedEditor, ok := host.editors[left.PaneID]
	if !ok || !closedEditor.Valid() {
		t.Fatal("closing the focused Source pane left no WYSIWYG editor")
	}
	immediate := closedEditor.Bounds()
	if math.Abs(float64(immediate.H-initialBounds.H)) > 1.5 ||
		math.Abs(float64(immediate.W-initialBounds.W)) > 1.5 {
		t.Fatalf("closing the focused Source pane truncated the surviving leaf: initial=%+v immediate=%+v", initialBounds, immediate)
	}
	ticket366Settle(t, tester)
	settled := host.editors[left.PaneID].Bounds()
	if math.Abs(float64(settled.H-immediate.H)) > 1.5 ||
		math.Abs(float64(settled.W-immediate.W)) > 1.5 {
		t.Fatalf("surviving leaf resized after focused Source close: immediate=%+v settled=%+v", immediate, settled)
	}

	app.command(keymap.CmdToggleSourceMode)
	tester.Frame()
	tester.Frame()
	if left := win.ActiveTab().FocusedLeaf(); left == nil || left.Mode != shell.PaneSource {
		t.Fatalf("toggling the surviving pane left %+v, want Source", left)
	}
	if ed, ok := host.editors[win.ActiveTab().FocusedPaneID]; !ok || !ed.Valid() || !ed.Focused() {
		t.Fatal("surviving Source pane did not take keyboard focus")
	}
	ticket366Settle(t, tester)
	assertCleanGraph(t, tester)
}

func TestTicket366ReduceMotionSettlesImmediately(t *testing.T) {
	root := t.TempDir()
	ticket366WriteFile(t, filepath.Join(root, "docs", "child.md"), "# Child\n")
	ticket366WriteFile(t, filepath.Join(root, "a.md"), "# A\n")
	ticket366WriteFile(t, filepath.Join(root, "b.md"), "# B\n")
	app, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"a.md", "b.md"} {
			if err := controller.OpenPath(filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
		}
	})
	ticket366Settle(t, tester)
	tester.SetReduceMotion(true)
	tester.Frame()
	win := app.ctrl.App().ActiveWindow()

	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	if win.Sidebar.Visible || host.sidebarVisible.Peek() {
		t.Fatal("reduced-motion sidebar did not collapse")
	}
	if tester.Animating() {
		t.Fatalf("reduced-motion sidebar collapse left an animation (reduce=%v)", host.reduceMotion.Peek())
	}
	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	if !win.Sidebar.Visible || tester.Animating() {
		t.Fatal("reduced-motion sidebar did not snap back open")
	}

	app.command(keymap.CmdSidebarOutline)
	tester.Frame()
	if host.sidebarPanel.Peek() != shell.SidebarOutline || tester.Animating() {
		t.Fatalf("reduced-motion panel switch panel=%v animating=%v", host.sidebarPanel.Peek(), tester.Animating())
	}
	app.command(keymap.CmdSidebarFiles)
	tester.Frame()
	if host.sidebarPanel.Peek() != shell.SidebarFiles || tester.Animating() {
		t.Fatalf("reduced-motion files switch panel=%v animating=%v", host.sidebarPanel.Peek(), tester.Animating())
	}

	firstTab := win.Tabs[0].ID
	app.ctrl.ActivateTabIn(win.ID, firstTab)
	tester.Frame()
	if host.activeTabID.Peek() != firstTab || tester.Animating() {
		t.Fatalf("reduced-motion tab switch active=%q animating=%v", host.activeTabID.Peek(), tester.Animating())
	}

	docs := ticket366ButtonNamed(t, tester, "docs")
	tester.ClickAt(docs.Bounds.Center())
	if open := host.folderOpen["docs"]; open == nil || !open.Peek() {
		t.Fatal("reduced-motion folder did not open")
	}
	if ticket366TreeButton(tester, "child.md") == nil || tester.Animating() {
		t.Fatalf("reduced-motion folder expansion did not snap: child=%v animating=%v",
			ticket366TreeButton(tester, "child.md") != nil, tester.Animating())
	}
	docs = ticket366ButtonNamed(t, tester, "docs")
	tester.ClickAt(docs.Bounds.Center())
	if open := host.folderOpen["docs"]; open == nil || open.Peek() {
		t.Fatal("reduced-motion folder did not close")
	}
	if ticket366TreeButton(tester, "child.md") != nil || tester.Animating() {
		t.Fatalf("reduced-motion folder collapse did not snap: child=%v animating=%v",
			ticket366TreeButton(tester, "child.md") != nil, tester.Animating())
	}

	sourceBtn := ticket366ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.ToolbarSourceMode))
	tester.MoveTo(sourceBtn.Bounds.Center())
	tester.Frame()
	if tester.Animating() {
		t.Fatal("reduced-motion toolbar icon hover animated")
	}
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil {
		t.Fatal("reduced-motion fixture has no active document")
	}
	wordBtn := ticket366ButtonNamed(t, tester, wordBadgeText(i18n.LangEN, md.Doc.Source()))
	tester.MoveTo(wordBtn.Bounds.Center())
	tester.Frame()
	if tester.Animating() {
		t.Fatal("reduced-motion word badge hover animated")
	}
	app.command(keymap.CmdSplitDualMode)
	tester.Frame()
	if tester.Animating() {
		t.Fatal("reduced-motion split animated")
	}
	closeBtn := ticket366ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.PaneClose))
	tester.MoveTo(closeBtn.Bounds.Center())
	tester.Frame()
	if tester.Animating() {
		t.Fatal("reduced-motion pane close hover animated")
	}
	tester.Advance(400 * time.Millisecond)
	if tester.Animating() {
		t.Fatal("reduced-motion path stalled in an animation loop")
	}
	assertCleanGraph(t, tester)
}

func TestTicket366CaptureSettlesImmediately(t *testing.T) {
	controller := testController(t)
	openTestFolder(t, controller, "sample.md")
	app := NewApp(controller, AppOptions{ForceLight: true, CaptureProxy: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(controller.App().ActiveWindowID())
	tester := ui.NewTester(host.view, 1000, 700)
	tester.Frame()
	assertCleanGraph(t, tester)
	app.command(keymap.CmdToggleSidebar)
	tester.Frame()
	if host.sidebarVisible.Peek() {
		t.Fatal("capture sidebar did not collapse")
	}
	if _, visible := tester.Find(i18n.T(i18n.LangEN, i18n.SidebarFiles)); visible {
		t.Fatal("capture sidebar content remained after collapse")
	}
	win := app.ctrl.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		t.Fatal("capture fixture has no focused leaf")
	}
	leafID := win.ActiveTab().FocusedLeaf().PaneID
	editor, ok := host.editors[leafID]
	if !ok || !editor.Valid() {
		t.Fatal("capture fixture has no editor")
	}
	first := editor.Bounds()
	tester.Advance(64 * time.Millisecond)
	tester.Frame()
	second := host.editors[leafID].Bounds()
	if math.Abs(float64(second.X-first.X)) > 1.5 || math.Abs(float64(second.W-first.W)) > 1.5 {
		t.Fatalf("capture sidebar layout was still in flight: first=%+v second=%+v", first, second)
	}
	app.command(keymap.CmdSplitDualMode)
	tester.Frame()
	if got := len(win.ActiveTab().Root.PaneIDs()); got != 2 {
		t.Fatalf("capture split produced %d panes", got)
	}
	assertCleanGraph(t, tester)
}
