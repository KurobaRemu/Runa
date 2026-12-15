package uiapp

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/search"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestTicket365PaletteFuzzyIconsOverlayAndNavigation(t *testing.T) {
	matched := paletteFuzzyMatches("smp", "Sample.md")
	want := map[int]bool{0: true, 2: true, 3: true}
	for index, got := range matched {
		if got != want[index] {
			t.Fatalf("fuzzy highlight at %d = %v, want %v (all=%v)", index, got, want[index], matched)
		}
	}
	for _, got := range paletteFuzzyMatches("xyz", "Sample.md") {
		if got {
			t.Fatalf("non-matching fuzzy query highlighted a rune: %v", matched)
		}
	}
	if paletteModeIcon(paletteQuickOpen) != iconDoc || paletteModeIcon(paletteHeading) != iconHeading ||
		paletteModeIcon(paletteCommand) != iconCommand || paletteModeIcon(paletteSearch) != iconSearch {
		t.Fatal("palette mode icon mapping is incomplete")
	}
	if paletteResultIcon(paletteCommand, paletteResult{tag: i18n.PaletteTagCommand}) != iconCommand ||
		paletteResultIcon(paletteHeading, paletteResult{tag: i18n.PaletteTagHeading}) != iconHeading ||
		paletteResultIcon(paletteQuickOpen, paletteResult{tag: i18n.PaletteTagFile}) != iconDoc ||
		paletteResultIcon(paletteSearch, paletteResult{kind: search.MatchBody}) != iconSearch {
		t.Fatal("palette result icon mapping is incomplete")
	}

	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md", "notes.md")
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	topBefore := ticket365RegionLuma(tester.Image(), 1000, 700, ui.Rect{X: 430, Y: 3, W: 180, H: 14})
	sideBefore := ticket365RegionLuma(tester.Image(), 1000, 700, ui.Rect{X: 12, Y: 100, W: 24, H: 300})
	host.openPalette(paletteCommand)
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	if !host.paletteOpen.Peek() {
		t.Fatal("command palette did not open")
	}
	topAfter := ticket365RegionLuma(tester.Image(), 1000, 700, ui.Rect{X: 430, Y: 3, W: 180, H: 14})
	sideAfter := ticket365RegionLuma(tester.Image(), 1000, 700, ui.Rect{X: 12, Y: 100, W: 24, H: 300})
	if topAfter >= topBefore-1 || sideAfter >= sideBefore-1 {
		t.Fatalf("palette scrim did not cover the whole window: top %.2f->%.2f sidebar %.2f->%.2f",
			topBefore, topAfter, sideBefore, sideAfter)
	}
	if !tester.HasText(i18n.T(i18n.LangEN, i18n.PaletteNavHint)) {
		t.Fatal("palette footer does not show the bilingual navigation hint")
	}
	results := host.palette.results.Peek()
	if len(results) < 4 {
		t.Fatalf("command palette results = %d, want at least 4", len(results))
	}
	base := host.palette.selected.Peek()
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != base+1 {
		t.Fatalf("Ctrl+N selected %d, want %d", got, base+1)
	}
	tester.Key(ui.Ctrl, ui.KeyJ)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != base+2 {
		t.Fatalf("Ctrl+J selected %d, want %d", got, base+2)
	}
	tester.Key(ui.Ctrl, ui.KeyP)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != base+1 {
		t.Fatalf("Ctrl+P selected %d, want %d", got, base+1)
	}
	tester.Key(ui.Ctrl, ui.KeyK)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != base {
		t.Fatalf("Ctrl+K selected %d, want %d", got, base)
	}
	assertCleanGraph(t, tester)
}

func TestTicket365PaletteDialogBaseFocusAndDismiss(t *testing.T) {
	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := host.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("palette fixture has no focused pane")
	}
	placeholder := i18n.T(i18n.LangEN, i18n.PaletteQuickOpenPlaceholder)
	openChecked := func() {
		t.Helper()
		host.openPalette(paletteCommand)
		for i := 0; i < 3; i++ {
			tester.Frame()
		}
		if !host.paletteOpen.Peek() {
			t.Fatal("DialogBase palette did not open")
		}
		if len(host.palette.results.Peek()) == 0 {
			t.Fatal("DialogBase palette has no command results")
		}
		if !tester.Focused(placeholder) {
			t.Fatal("DialogBase palette query input did not take focus")
		}
	}
	assertClosed := func(label string) {
		t.Helper()
		if host.paletteOpen.Peek() {
			t.Fatalf("%s: palette remained open", label)
		}
		if got := host.palette.results.Peek(); len(got) != 0 {
			t.Fatalf("%s: palette results not cleared: %d", label, len(got))
		}
		if host.palette.loading.Peek() || host.palette.total != 0 || host.palette.trunc {
			t.Fatalf("%s: palette cleanup incomplete loading=%v total=%d trunc=%v",
				label, host.palette.loading.Peek(), host.palette.total, host.palette.trunc)
		}
		if snap := host.paletteDebug(); snap["open"] != false {
			t.Fatalf("%s: palette snapshot open = %v", label, snap["open"])
		}
		if ed, ok := host.editors[leaf.PaneID]; !ok || !ed.Focused() {
			t.Fatalf("%s: palette dismissal did not restore editor focus", label)
		}
	}

	openChecked()
	if inputRect, ok := tester.Find(placeholder); ok {
		tester.ClickAt(inputRect.Center())
	} else {
		tester.ClickAt(ui.Point{X: 500, Y: 150})
	}
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	if !host.paletteOpen.Peek() {
		t.Fatal("clicking inside the DialogBase panel dismissed the palette")
	}
	tester.Key(0, ui.KeyEscape)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	assertClosed("escape")

	openChecked()
	tester.ClickAt(ui.Point{X: 20, Y: 660})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	assertClosed("outside click")
	assertCleanGraph(t, tester)
}

func TestTicket365FindBarLayoutErrorAndReplaceToggle(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	_ = app
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	host.openFind(false)
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	host.findBar.query.Set("no-such-ticket365-match")
	ticket365WaitFindDone(t, host, tester)
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	if host.findBar.count != 0 || !host.findCountError() || !host.findNavDisabled() {
		t.Fatalf("zero-match state count=%d error=%v disabled=%v",
			host.findBar.count, host.findCountError(), host.findNavDisabled())
	}
	prev := ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindPrevious))
	next := ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindNext))
	if !prev.Disabled || !next.Disabled {
		t.Fatalf("zero-match navigation enabled: prev=%v next=%v", prev.Disabled, next.Disabled)
	}
	if prev.Bounds.X >= next.Bounds.X {
		t.Fatalf("find order must be ↑ left of ↓: prev=%+v next=%+v", prev.Bounds, next.Bounds)
	}
	countRect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.FindCountZero))
	if !ok {
		t.Fatal("zero-match count is not rendered")
	}
	if !ticket365RectHasColor(tester.Image(), 1100, 700, countRect, host.pal.Get().SpellError, 48) {
		t.Fatalf("zero-match count %v does not use SpellError %v", countRect, host.pal.Get().SpellError)
	}

	replacePlaceholder := i18n.T(i18n.LangEN, i18n.FindReplacePlaceholder)
	if _, ok := tester.AccessNamed(replacePlaceholder); ok {
		t.Fatal("replace row is shown before toggling it")
	}
	toggle := ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindToggleReplace))
	tester.ClickAt(toggle.Bounds.Center())
	tester.Frame()
	if !host.findBar.replaceShown.Peek() {
		t.Fatal("replace toggle did not expand the replace row")
	}
	if _, ok := tester.AccessNamed(replacePlaceholder); !ok {
		t.Fatal("replace input is not rendered after expanding")
	}
	for _, key := range []i18n.Key{i18n.DialogReplace, i18n.DialogReplaceAll} {
		_ = ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, key))
	}
	toggle = ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindToggleReplace))
	tester.ClickAt(toggle.Bounds.Center())
	tester.Frame()
	if host.findBar.replaceShown.Peek() {
		t.Fatal("replace toggle did not collapse the replace row")
	}

	host.findBar.query.Set("Runa")
	waitFindCount(t, host, tester, 1)
	tester.Frame()
	if host.findCountError() || host.findNavDisabled() {
		t.Fatalf("matching state error=%v disabled=%v", host.findCountError(), host.findNavDisabled())
	}
	if got := ticket365ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindPrevious)); got.Disabled {
		t.Fatal("previous navigation stayed disabled with a match")
	}

	host.findBar.query.Set("[")
	host.findBar.regex.Set(true)
	host.applyFind()
	host.refreshFindStatus()
	tester.Frame()
	if host.findBar.err != i18n.FindBadPattern || !host.findCountError() {
		t.Fatalf("invalid regex error=%q countError=%v", host.findBar.err, host.findCountError())
	}
	errRect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.FindBadPattern))
	if !ok {
		t.Fatal("invalid regex error text is not rendered")
	}
	if !ticket365RectHasColor(tester.Image(), 1100, 700, errRect, host.pal.Get().SpellError, 48) {
		t.Fatalf("find error text %v does not use SpellError", errRect)
	}
	assertCleanGraph(t, tester)
}

func TestTicket365FindCountErrorWaitsForDone(t *testing.T) {
	controller := testController(t)
	openTestFolder(t, controller, "sample.md")
	app := NewApp(controller, AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(controller.App().ActiveWindowID())
	host.findBar.query.Set("needle")
	host.findBar.source, host.findBar.count, host.findBar.done = false, 0, false
	if host.findCountError() {
		t.Fatal("pending WYSIWYG zero-count finder must not be marked as an error")
	}
	host.findBar.done = true
	if !host.findCountError() {
		t.Fatal("finished WYSIWYG zero-count finder must be marked as an error")
	}
	host.findBar.done, host.findBar.source = false, true
	if !host.findCountError() {
		t.Fatal("synchronous source zero-count finder must be marked as an error")
	}
	host.findBar.query.Set("")
	if host.findCountError() {
		t.Fatal("empty find query must not be marked as an error")
	}
}

func ticket365WaitFindDone(t *testing.T, host *windowHost, tester *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if host.findBar.done && host.findBar.query.Peek() != "" {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("find did not finish: count=%d done=%v", host.findBar.count, host.findBar.done)
}

type ticket365SplitFixture struct {
	winID, tabID string
	keyA, keyB   string
	paneA, paneB string
}

func ticket365SetupTwoDocSplit(t *testing.T, controller *Controller, axis shell.SplitAxis) ticket365SplitFixture {
	t.Helper()
	root := t.TempDir()
	pathA := filepath.Join(root, "alpha.md")
	pathB := filepath.Join(root, "beta.md")
	if err := os.WriteFile(pathA, []byte("# Alpha\n\nAlpha body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("# Beta\n\nBeta body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenFolder(root); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(pathA); err != nil {
		t.Fatal(err)
	}
	win := controller.App().ActiveWindow()
	tabA := win.ActiveTab()
	keyA := tabA.DocKeys()[0]
	if err := controller.OpenPath(pathB); err != nil {
		t.Fatal(err)
	}
	win = controller.App().ActiveWindow()
	tabB := win.ActiveTab()
	keyB := tabB.DocKeys()[0]
	controller.mu.Lock()
	_, err := controller.app.SplitPane(win.ID, tabB.ID, tabB.FocusedPaneID, axis, keyA, shell.PaneWYSIWYG)
	controller.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	controller.CloseTabIn(win.ID, tabA.ID)
	win = controller.App().ActiveWindow()
	tab := win.ActiveTab()
	if tab == nil || !tab.Root.IsBranch() || len(tab.Root.PaneIDs()) != 2 {
		t.Fatal("two-document split fixture did not produce two panes")
	}
	tab.Root.Ratio = 0.72
	var paneA, paneB string
	for _, id := range tab.Root.PaneIDs() {
		leaf := tab.Leaf(id)
		if leaf == nil {
			continue
		}
		switch leaf.DocKey {
		case keyA:
			paneA = id
		case keyB:
			paneB = id
		}
	}
	if paneA == "" || paneB == "" {
		t.Fatalf("split fixture panes: alpha=%q beta=%q", paneA, paneB)
	}
	win.Sidebar.Visible = false
	controller.Touch()
	return ticket365SplitFixture{winID: win.ID, tabID: tab.ID, keyA: keyA, keyB: keyB, paneA: paneA, paneB: paneB}
}

func TestTicket365PaneHeadersSplitResetAndSpecificClose(t *testing.T) {
	axes := []struct {
		name   string
		axis   shell.SplitAxis
		cursor style.CursorShape
	}{
		{"horizontal", shell.SplitHorizontal, style.CursorResizeEW},
		{"vertical", shell.SplitVertical, style.CursorResizeNS},
	}
	for _, tc := range axes {
		t.Run(tc.name, func(t *testing.T) {
			var fixture ticket365SplitFixture
			app, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
				fixture = ticket365SetupTwoDocSplit(t, controller, tc.axis)
			})
			for i := 0; i < 3; i++ {
				tester.Frame()
			}
			win := app.ctrl.App().ActiveWindow()
			tab := win.ActiveTab()
			if tab == nil || !tab.Root.IsBranch() || math.Abs(float64(tab.Root.Ratio-0.72)) > 0.01 {
				t.Fatalf("split fixture ratio = %v", tab.Root.Ratio)
			}
			closeName := i18n.T(i18n.LangEN, i18n.PaneClose)
			closes := ticket365ButtonsNamed(tester, closeName)
			if len(closes) != 2 {
				t.Fatalf("pane close buttons = %d, want 2", len(closes))
			}
			seenTitles := map[string]bool{}
			for _, close := range closes {
				closeY := close.Bounds.Y + close.Bounds.H/2
				for _, info := range tester.AccessAll() {
					if info.Role != ui.RoleText || (info.Name != "alpha.md" && info.Name != "beta.md") {
						continue
					}
					y := info.Bounds.Y + info.Bounds.H/2
					if math.Abs(float64(y-closeY)) < 4 && info.Bounds.X < close.Bounds.X {
						seenTitles[info.Name] = true
					}
				}
			}
			if !seenTitles["alpha.md"] || !seenTitles["beta.md"] {
				t.Fatalf("pane headers did not show per-pane document titles: %v", seenTitles)
			}

			barH := host.titleBarHeight()()
			var divider ui.Point
			found := false
			if tc.axis == shell.SplitHorizontal {
				expected := float32(1000) * 0.72
				midY := barH + (700-barH)/2
				for dx := float32(-24); dx <= 24; dx++ {
					point := ui.Point{X: expected + dx, Y: midY}
					tester.MoveTo(point)
					tester.Frame()
					if tester.Cursor() == tc.cursor {
						divider, found = point, true
						break
					}
				}
			} else {
				expected := barH + (700-barH)*0.72
				for dy := float32(-24); dy <= 24; dy++ {
					point := ui.Point{X: 500, Y: expected + dy}
					tester.MoveTo(point)
					tester.Frame()
					if tester.Cursor() == tc.cursor {
						divider, found = point, true
						break
					}
				}
			}
			if !found {
				t.Fatalf("could not locate %s split divider (cursor=%v)", tc.name, tester.Cursor())
			}
			tester.ClickCount(divider, 2)
			tester.Frame()
			tester.Frame()
			if math.Abs(float64(tab.Root.Ratio-0.5)) > 0.02 {
				t.Fatalf("double-click reset ratio = %v, want 0.5", tab.Root.Ratio)
			}

			closes = ticket365ButtonsNamed(tester, closeName)
			if len(closes) != 2 {
				t.Fatalf("pane close buttons after reset = %d, want 2", len(closes))
			}
			target := closes[0]
			for _, close := range closes[1:] {
				if (tc.axis == shell.SplitHorizontal && close.Bounds.X < target.Bounds.X) ||
					(tc.axis == shell.SplitVertical && close.Bounds.Y < target.Bounds.Y) {
					target = close
				}
			}
			tester.ClickAt(target.Bounds.Center())
			for i := 0; i < 2; i++ {
				tester.Frame()
			}
			liveWin := app.ctrl.App().ActiveWindow()
			liveTab := liveWin.ActiveTab()
			if liveTab == nil || len(liveTab.Root.PaneIDs()) != 1 || liveTab.Root.DocKey != fixture.keyA {
				t.Fatalf("closing inactive pane left panes=%v doc=%q, want focused alpha %q",
					liveTab.Root.PaneIDs(), liveTab.Root.DocKey, fixture.keyA)
			}
			assertCleanGraph(t, tester)
		})
	}
}

func TestTicket365PaneCloseConfirmProtection(t *testing.T) {
	choice := UnsavedCancel
	_, controller, host, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice {
		return choice
	}, nil)
	key1 := controller.ActiveKey()
	tab2, err := controller.NewTab()
	if err != nil {
		t.Fatal(err)
	}
	key2 := controller.ActiveKey()
	if key1 == key2 {
		t.Fatal("new tab reused the first draft key")
	}
	win := controller.App().ActiveWindow()
	controller.mu.Lock()
	_, err = controller.app.SplitPane(win.ID, tab2.ID, tab2.FocusedPaneID, shell.SplitHorizontal, key1, shell.PaneWYSIWYG)
	controller.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	var firstTabID string
	for _, tab := range win.Tabs {
		if tab.ID != tab2.ID {
			firstTabID = tab.ID
			break
		}
	}
	if firstTabID == "" {
		t.Fatal("fixture did not retain the original tab")
	}
	controller.CloseTabIn(win.ID, firstTabID)
	win = controller.App().ActiveWindow()
	tab := win.ActiveTab()
	var leaf1 *shell.SplitNode
	for _, id := range tab.Root.PaneIDs() {
		if leaf := tab.Leaf(id); leaf != nil && leaf.DocKey == key1 {
			leaf1 = leaf
			break
		}
	}
	if leaf1 == nil {
		t.Fatal("fixture did not place the first draft in a pane")
	}
	editTestDoc(t, controller, key1, "unsaved pane content\n")

	host.closePane(win, tab, leaf1)
	if len(*calls) != 1 || (*calls)[0].Key != key1 {
		t.Fatalf("close confirmation calls = %+v, want dirty pane %q", *calls, key1)
	}
	if len(tab.Root.PaneIDs()) != 2 {
		t.Fatal("cancel closed the dirty pane")
	}
	choice = UnsavedDiscard
	host.closePane(win, tab, leaf1)
	if len(*calls) != 2 {
		t.Fatalf("discard confirmation calls = %d, want 2", len(*calls))
	}
	liveTab := controller.App().ActiveWindow().ActiveTab()
	if liveTab == nil || len(liveTab.Root.PaneIDs()) != 1 || liveTab.Root.DocKey != key2 {
		t.Fatalf("discard left panes=%v doc=%q, want %q", liveTab.Root.PaneIDs(), liveTab.Root.DocKey, key2)
	}
}

func TestTicket365ScrollSpyHeadingResolution(t *testing.T) {
	headings := []richtext.HeadingItem{
		{Paragraph: 0, SourceStart: 0, SourceEnd: 5, Level: 1},
		{Paragraph: 1, SourceStart: 10, SourceEnd: 15, Level: 2},
		{Paragraph: 2, SourceStart: 20, SourceEnd: 25, Level: 2},
		{Paragraph: 3, SourceStart: 30, SourceEnd: 35, Level: 1},
	}
	viewport := richtext.Viewport{
		Rect:   ui.Rect{X: 0, Y: 0, W: 300, H: 100},
		Scroll: 50,
		Paragraphs: []richtext.ViewportParagraph{
			{Index: 1, SourceStart: 10, SourceEnd: 15, Rect: ui.Rect{X: 0, Y: 8, W: 300, H: 20}},
			{Index: 2, SourceStart: 20, SourceEnd: 25, Rect: ui.Rect{X: 0, Y: 50, W: 300, H: 20}},
		},
	}
	if got := scrollSpyViewportHeading(headings, -1, viewport); got != 1 {
		t.Fatalf("exact viewport heading = %d, want 1 (headings above/below fold use infinities)", got)
	}
	overlap := viewport
	overlap.Paragraphs = []richtext.ViewportParagraph{
		{Index: 9, SourceStart: 9, SourceEnd: 19, Rect: ui.Rect{X: 0, Y: 8, W: 300, H: 20}},
		{Index: 10, SourceStart: 19, SourceEnd: 29, Rect: ui.Rect{X: 0, Y: 50, W: 300, H: 20}},
	}
	overlapHeadings := []richtext.HeadingItem{
		{Paragraph: -1, SourceStart: 10, SourceEnd: 15, Level: 2},
		{Paragraph: -1, SourceStart: 20, SourceEnd: 25, Level: 2},
	}
	if got := scrollSpyViewportHeading(overlapHeadings, -1, overlap); got != 0 {
		t.Fatalf("source-overlap viewport heading = %d, want 0", got)
	}
	if got := scrollSpyViewportHeading(headings, -1, richtext.Viewport{Rect: ui.Rect{H: 100}, Scroll: 50}); got != -1 {
		t.Fatalf("empty viewport heading = %d, want -1", got)
	}
	if got := scrollSpyViewportHeading(nil, -1, viewport); got != -1 {
		t.Fatalf("no-headings viewport heading = %d, want -1", got)
	}

	source := "a\nbb\nccc\ndddd\neeeee\n"
	sourceHeadings := []richtext.HeadingItem{
		{SourceStart: 0, Level: 1},
		{SourceStart: 2, Level: 2},
	}
	lineTop := func(line int) float64 { return float64(line * 20) }
	if got := scrollSpySourceHeading(sourceHeadings, -1, source, 20, 100, lineTop); got != 1 {
		t.Fatalf("exact source heading = %d, want 1", got)
	}
	if got := scrollSpySourceHeading(sourceHeadings, 0, source, 12, 100, lineTop); got != 0 {
		t.Fatalf("source heading inside deadband = %d, want 0", got)
	}
	if got := scrollSpySourceHeading(sourceHeadings, -1, source, 20, 0, lineTop); got != -1 {
		t.Fatalf("zero-height source heading = %d, want -1", got)
	}
}

func TestTicket365ScrollSpyHysteresisDeadband(t *testing.T) {
	headings := []richtext.HeadingItem{
		{Paragraph: 0, SourceStart: 0, SourceEnd: 10, Level: 1},
		{Paragraph: 1, SourceStart: 10, SourceEnd: 20, Level: 2},
	}
	ratio := theme.DefaultMotion().ScrollSpyRatio
	viewport := richtext.Viewport{
		Rect:   ui.Rect{X: 0, Y: 0, W: 300, H: 100},
		Scroll: 50,
		Paragraphs: []richtext.ViewportParagraph{
			{Index: 0, SourceStart: 0, SourceEnd: 10, Rect: ui.Rect{X: 0, Y: 0, W: 300, H: 20}},
			{Index: 1, SourceStart: 10, SourceEnd: 20, Rect: ui.Rect{X: 0, Y: 0, W: 300, H: 20}},
		},
	}
	readLineY := viewport.Rect.Y + viewport.Rect.H*ratio
	steps := []struct {
		offset       float32
		prev, expect int
	}{
		{-4, 0, 0},
		{-9, 0, 1},
		{5, 1, 1},
		{9, 1, 0},
	}
	for _, step := range steps {
		viewport.Paragraphs[1].Rect.Y = readLineY + step.offset
		if got := scrollSpyViewportHeading(headings, step.prev, viewport); got != step.expect {
			t.Fatalf("WYSIWYG heading offset %+vpt from read line: got %d, want %d",
				step.offset, got, step.expect)
		}
	}
	viewport.Paragraphs[1].Rect.Y = readLineY - 1
	if got := scrollSpyViewportHeading(headings, -1, viewport); got != 1 {
		t.Fatalf("WYSIWYG initial exact pick = %d, want 1", got)
	}

	source := "# A\n## B\n"
	sourceHeadings := []richtext.HeadingItem{
		{SourceStart: 0, Level: 1},
		{SourceStart: 4, Level: 2},
	}
	lineTop := func(line int) float64 { return 100 + float64(line)*100 }
	viewportHeight := 100.0
	baseReadY := lineTop(1)
	readYOffset := viewportHeight * float64(ratio)
	for _, step := range steps {
		scrollY := baseReadY - float64(step.offset) - readYOffset
		if got := scrollSpySourceHeading(sourceHeadings, step.prev, source, scrollY, viewportHeight, lineTop); got != step.expect {
			t.Fatalf("Source heading offset %+vpt from read line (scroll %.2f): got %d, want %d",
				step.offset, scrollY, got, step.expect)
		}
	}
	if got := scrollSpySourceHeading(sourceHeadings, -1, source, baseReadY+1-readYOffset, viewportHeight, lineTop); got != 1 {
		t.Fatalf("Source initial exact pick = %d, want 1", got)
	}
}

func TestTicket365WYSIWYGScrollSpyAndReset(t *testing.T) {
	var resetTabID string
	var resetKey string
	app, host, tester := mountRenderedApp(t, 1200, 700, func(t *testing.T, controller *Controller) {
		root := t.TempDir()
		first := ticket365WriteLongDoc(t, root, "one.md")
		second := ticket365WriteLongDoc(t, root, "two.md")
		third := ticket365WriteLongDoc(t, root, "three.md")
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(first); err != nil {
			t.Fatal(err)
		}
		resetTabID = controller.App().ActiveWindow().ActiveTab().ID
		resetKey = controller.App().ActiveWindow().ActiveTab().FocusedLeaf().DocKey
		if err := controller.OpenPath(second); err != nil {
			t.Fatal(err)
		}
		keySecond := controller.App().ActiveWindow().ActiveTab().FocusedLeaf().DocKey
		if err := controller.OpenPath(third); err != nil {
			t.Fatal(err)
		}
		win := controller.App().ActiveWindow()
		tab := win.ActiveTab()
		controller.mu.Lock()
		_, err := controller.app.SplitPane(win.ID, tab.ID, tab.FocusedPaneID,
			shell.SplitHorizontal, keySecond, shell.PaneWYSIWYG)
		controller.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := app.ctrl.App().ActiveWindow()
	tab := win.ActiveTab()
	if tab == nil || len(tab.Root.PaneIDs()) != 2 {
		t.Fatal("scroll-spy fixture did not split into two panes")
	}
	ids := tab.Root.PaneIDs()
	focused := tab.FocusedLeaf()
	md := app.ctrl.Document(focused.DocKey)
	var leftLeaf *shell.SplitNode
	for _, id := range ids {
		if leaf := tab.Leaf(id); leaf != nil && leaf.PaneID != focused.PaneID {
			leftLeaf = leaf
			break
		}
	}
	if leftLeaf == nil {
		t.Fatal("split fixture has no sibling pane")
	}
	leftMD := app.ctrl.Document(leftLeaf.DocKey)
	if leftMD == nil {
		t.Fatal("sibling pane document is missing")
	}
	leftPoint := richtext.SourcePoint{Offset: 17}
	leftMD.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: leftPoint, Caret: leftPoint})
	headings := md.Doc.Outline()
	if len(headings) < 3 {
		t.Fatalf("scroll-spy fixture headings = %d", len(headings))
	}
	rightPoint := ui.Point{X: 900, Y: 350}
	for i := 0; i < 14; i++ {
		tester.Scroll(rightPoint, 0, 240)
		for j := 0; j < 3; j++ {
			tester.Frame()
		}
		if host.scrolled.Peek() && host.activeOutlineHeading(md, headings) > 0 {
			break
		}
	}
	if !host.scrolled.Peek() {
		t.Fatal("WYSIWYG scrolling did not raise the top-bar hairline")
	}
	if host.scrollSpyOffset <= 0 || host.scrollSpyOffsetFor(md) <= 0 {
		t.Fatalf("WYSIWYG scroll spy offset = %d effective=%d", host.scrollSpyOffset, host.scrollSpyOffsetFor(md))
	}
	if host.scrollSpyTarget != focused.PaneID {
		t.Fatalf("scroll spy target = %q, want focused pane %q", host.scrollSpyTarget, focused.PaneID)
	}
	if active := host.activeOutlineHeading(md, headings); active <= 0 {
		t.Fatalf("outline/rail scroll spy stayed on heading %d after scrolling", active)
	}

	host.focusLeaf(win, tab, leftLeaf)
	if host.scrolled.Peek() || host.scrollSpyOffset != -1 {
		t.Fatalf("pane switch did not reset scroll state: scrolled=%v offset=%d",
			host.scrolled.Peek(), host.scrollSpyOffset)
	}
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	if host.scrolled.Peek() || host.scrollSpyOffsetFor(leftMD) != 17 {
		t.Fatalf("scrolled pane leaked state into unscrolled sibling: scrolled=%v offset=%d",
			host.scrolled.Peek(), host.scrollSpyOffsetFor(leftMD))
	}
	leftScroll := ui.Point{X: 420, Y: 350}
	for i := 0; i < 14 && !host.scrolled.Peek(); i++ {
		tester.Scroll(leftScroll, 0, 240)
		for j := 0; j < 3; j++ {
			tester.Frame()
		}
	}
	if !host.scrolled.Peek() {
		t.Fatal("left pane did not scroll after focus switch")
	}
	resetMD := app.ctrl.Document(resetKey)
	if resetMD == nil {
		t.Fatal("reset tab document is missing")
	}
	resetPoint := richtext.SourcePoint{Offset: 23}
	resetMD.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: resetPoint, Caret: resetPoint})
	app.ctrl.ActivateTabIn(win.ID, resetTabID)
	if host.scrolled.Peek() || host.scrollSpyOffset != -1 {
		t.Fatalf("tab switch did not reset scroll state: scrolled=%v offset=%d",
			host.scrolled.Peek(), host.scrollSpyOffset)
	}
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	liveWin := app.ctrl.App().ActiveWindow()
	liveMD := app.ctrl.Document(liveWin.ActiveTab().FocusedLeaf().DocKey)
	if host.scrolled.Peek() || host.scrollSpyOffsetFor(liveMD) != 23 {
		t.Fatalf("tab switch did not fall back to caret: scrolled=%v offset=%d",
			host.scrolled.Peek(), host.scrollSpyOffsetFor(liveMD))
	}
	assertCleanGraph(t, tester)
}

func TestTicket365SourceScrollSpyAndHairline(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		root := t.TempDir()
		path := ticket365WriteLongDoc(t, root, "source.md")
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(path); err != nil {
			t.Fatal(err)
		}
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
		controller.ToggleSourceMode()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := app.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil || leaf.Mode != shell.PaneSource {
		t.Fatal("source-mode fixture is not in source mode")
	}
	md := app.ctrl.Document(leaf.DocKey)
	session := md.SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source-mode session is not active")
	}
	target := session.State.LineTop(35)
	if target < 300 {
		target = 300
	}
	session.State.SetScrollY(target)
	for i := 0; i < 8 && !host.scrolled.Peek(); i++ {
		tester.Frame()
	}
	if !host.scrolled.Peek() {
		t.Fatal("source-mode scrolling did not raise the top-bar hairline")
	}
	if host.scrollSpyOffset <= 0 || host.scrollSpyOffsetFor(md) <= 0 {
		t.Fatalf("source scroll spy offset = %d effective=%d",
			host.scrollSpyOffset, host.scrollSpyOffsetFor(md))
	}
	headings := md.Doc.Outline()
	if len(headings) < 3 || host.activeOutlineHeading(md, headings) <= 0 {
		t.Fatalf("source scroll spy did not advance outline: headings=%d offset=%d",
			len(headings), host.scrollSpyOffset)
	}
	assertCleanGraph(t, tester)
}

func TestTicket365JumpActiveDocumentAlignsReadingLine(t *testing.T) {
	_, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		root := t.TempDir()
		path := ticket365WriteLongDoc(t, root, "jump.md")
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(path); err != nil {
			t.Fatal(err)
		}
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := host.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("jump fixture has no focused pane")
	}
	md := host.ctrl.Document(leaf.DocKey)
	headings := md.Doc.Outline()
	if len(headings) < 4 {
		t.Fatalf("jump fixture headings = %d, want at least 4", len(headings))
	}
	if host.lastViewportH <= 0 {
		t.Fatal("WYSIWYG viewport height was not recorded")
	}
	target := len(headings) - 2
	host.jumpActiveDocument(md.CanonicalKey(), headings[target].SourceStart, headings[target].Paragraph, 0)
	if host.scrollSpyHeading != target || host.scrollSpyOffset != headings[target].SourceStart {
		t.Fatalf("WYSIWYG jump scroll spy heading=%d offset=%d, want heading %d offset %d",
			host.scrollSpyHeading, host.scrollSpyOffset, target, headings[target].SourceStart)
	}
	if got := host.activeOutlineHeading(md, headings); got != target {
		t.Fatalf("WYSIWYG jump active outline heading = %d, want %d", got, target)
	}

	host.ctrl.ToggleSourceMode()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win = host.ctrl.App().ActiveWindow()
	leaf = win.ActiveTab().FocusedLeaf()
	if leaf == nil || leaf.Mode != shell.PaneSource {
		t.Fatal("jump fixture did not switch to source mode")
	}
	md = host.ctrl.Document(leaf.DocKey)
	session := md.SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session is not active")
	}
	session.State.SetScrollY(0)
	tester.Frame()
	tester.Frame()
	headings = md.Doc.Outline()
	target = len(headings) - 2
	heading := headings[target]
	host.jumpActiveDocument(md.CanonicalKey(), heading.SourceStart, heading.Paragraph, 0)
	tester.Frame()
	vh := session.State.ViewportHeight()
	if vh <= 0 {
		t.Fatal("source viewport height is zero")
	}
	line0, _ := sourceLineColumn(md.Doc.Source(), heading.SourceStart)
	wantY := max(float64(0), session.State.LineTop(line0)-vh*float64(theme.DefaultMotion().ScrollSpyRatio))
	if wantY <= 0 {
		t.Fatalf("source jump target line %d did not require non-zero alignment: y=%v", line0, wantY)
	}
	if got := session.State.ScrollY(); math.Abs(got-wantY) > 0.5 {
		t.Fatalf("source jump scrollY = %v, want %v", got, wantY)
	}
	if host.scrollSpyHeading != target || host.scrollSpyOffset != heading.SourceStart {
		t.Fatalf("source jump scroll spy heading=%d offset=%d, want heading %d offset %d",
			host.scrollSpyHeading, host.scrollSpyOffset, target, heading.SourceStart)
	}
	if got := host.activeOutlineHeading(md, headings); got != target {
		t.Fatalf("source jump active outline heading = %d, want %d", got, target)
	}
	assertCleanGraph(t, tester)
}

func TestTicket365WYSIWYGCaretMoveRefreshesScrollSpy(t *testing.T) {
	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		root := t.TempDir()
		path := filepath.Join(root, "caret.md")
		source := "# One\n\nalpha\n\n## Two\n\nbeta\n\n### Three\n\ngamma\n"
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenFolder(root); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(path); err != nil {
			t.Fatal(err)
		}
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := host.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("caret fixture has no focused pane")
	}
	md := host.ctrl.Document(leaf.DocKey)
	headings := md.Doc.Outline()
	if len(headings) < 3 {
		t.Fatalf("caret fixture headings = %d, want 3", len(headings))
	}
	target := 2
	point := richtext.SourcePoint{Offset: headings[target].SourceStart}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
	if ed, ok := host.editors[leaf.PaneID]; ok {
		ed.Repaint()
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if host.scrollSpyHeading == target && host.scrollSpyOffset == headings[target].SourceStart {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if host.scrolled.Peek() {
		t.Fatal("caret-only move at the top should not raise the scrolled state")
	}
	if host.scrollSpyHeading != target || host.scrollSpyOffset != headings[target].SourceStart {
		t.Fatalf("WYSIWYG caret move did not refresh scroll spy: heading=%d offset=%d, want heading %d offset %d",
			host.scrollSpyHeading, host.scrollSpyOffset, target, headings[target].SourceStart)
	}
	if got := host.activeOutlineHeading(md, headings); got != target {
		t.Fatalf("WYSIWYG caret move active outline heading = %d, want %d", got, target)
	}
	assertCleanGraph(t, tester)
}

func TestTicket365OutlineZeroShiftAndRailLadder(t *testing.T) {
	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		win := controller.App().ActiveWindow()
		win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarOutline
		controller.Touch()
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	win := host.ctrl.App().ActiveWindow()
	md := host.docFor(win)
	headings := md.Doc.Outline()
	md.Doc.ScrollToParagraph(0, richtext.ScrollStart)
	for i := 0; i < 6 && host.scrolled.Peek(); i++ {
		tester.Frame()
	}
	if host.scrolled.Peek() {
		t.Fatal("outline fixture could not reset the WYSIWYG viewport to the top")
	}
	var sameLevel []int
	for index, heading := range headings {
		if heading.Level == 2 {
			sameLevel = append(sameLevel, index)
		}
	}
	if len(sameLevel) < 2 {
		t.Fatalf("outline fixture level-2 headings = %d", len(sameLevel))
	}
	activeHeadingIndex := sameLevel[0]
	point := richtext.SourcePoint{Offset: headings[activeHeadingIndex].SourceStart}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
	host.bump(host.metaRev)
	tester.Frame()
	if got := host.activeOutlineHeading(md, headings); got != activeHeadingIndex {
		t.Fatalf("outline active heading = %d, want %d (scrolled=%v spy=%d caret=%d headings=%+v)",
			got, activeHeadingIndex, host.scrolled.Peek(), host.scrollSpyOffset,
			md.Doc.SourceSelection().Caret.Offset, headings)
	}
	activeInfo := ticket365ButtonNamed(t, tester, headingTitle(headings[activeHeadingIndex]))
	inactiveInfo := ticket365ButtonNamed(t, tester, headingTitle(headings[sameLevel[1]]))
	indent := float32(8 + (min(headings[activeHeadingIndex].Level, 3)-1)*12)
	scanFrom := activeInfo.Bounds.X + indent + 4
	activeTextX := ticket365RegionTextStartX(tester.Image(), 1000, 700, activeInfo.Bounds, scanFrom)
	inactiveTextX := ticket365RegionTextStartX(tester.Image(), 1000, 700, inactiveInfo.Bounds, scanFrom)
	if math.Abs(float64(activeTextX-inactiveTextX)) > 1 {
		t.Fatalf("outline text shifted between active/inactive: active=%v inactive=%v",
			activeTextX, inactiveTextX)
	}
	tester.MoveTo(activeInfo.Bounds.Center())
	tester.Frame()
	if got := tester.Cursor(); got != style.CursorPointer {
		t.Fatalf("outline row cursor = %v, want pointer", got)
	}

	railHeadings := []richtext.HeadingItem{{Level: 2}, {Level: 3}, {Level: 4}, {Level: 3}, {Level: 5}, {Level: 2}}
	ticks := railTicks(railHeadings, "", 200, 1)
	if len(ticks) != len(railHeadings) {
		t.Fatalf("rail ticks = %d, want %d", len(ticks), len(railHeadings))
	}
	wantWidths := []float32{18, 12, 8, 12, 8, 18}
	for i := range ticks {
		if ticks[i].width != wantWidths[i] {
			t.Fatalf("tick %d width = %v, want %v", i, ticks[i].width, wantWidths[i])
		}
		if i > 0 && math.Abs(float64(ticks[i].y-ticks[i-1].y-10)) > 0.01 {
			t.Fatalf("tick step %d = %v, want 10", i, ticks[i].y-ticks[i-1].y)
		}
	}
	ladderHeight := ticks[len(ticks)-1].y + railTickHeight - ticks[0].y
	ladderCenter := ticks[0].y + ladderHeight/2
	if math.Abs(float64(ladderCenter-100)) > 0.01 {
		t.Fatalf("rail ladder center = %v, want 100", ladderCenter)
	}
	dense := make([]richtext.HeadingItem, 12)
	for i := range dense {
		dense[i].Level = 1 + i%3
	}
	compressed := railTicks(dense, "", 80, 0)
	for i := 1; i < len(compressed); i++ {
		step := compressed[i].y - compressed[i-1].y
		if step < railMinStep || step < railTickHeight {
			t.Fatalf("compressed rail step %d = %v, want >= %v without overlap", i, step, railMinStep)
		}
	}
	overflow := railTicks(make([]richtext.HeadingItem, 30), "", 60, 0)
	for i, tick := range overflow {
		if tick.y < 0 || tick.y+railTickHeight > 60 {
			t.Fatalf("overflow rail tick %d y=%v height=%v exceeds height 60", i, tick.y, railTickHeight)
		}
		if i > 0 && tick.y < overflow[i-1].y {
			t.Fatalf("overflow rail tick %d y=%v moved backward from %v", i, tick.y, overflow[i-1].y)
		}
	}
	assertCleanGraph(t, tester)
}

func TestTicket365RailTicksBoundedForExtremeHeadingCount(t *testing.T) {
	const height float32 = 160
	headings := make([]richtext.HeadingItem, 80)
	for i := range headings {
		headings[i].Level = 1 + i%3
	}
	ticks := railTicks(headings, "", height, 10)
	if len(ticks) != len(headings) {
		t.Fatalf("extreme rail ticks = %d, want %d", len(ticks), len(headings))
	}
	for i, tick := range ticks {
		if tick.y < 0 || tick.y+railTickHeight > height {
			t.Fatalf("extreme rail tick %d y=%v height=%v exceeds [0,%v]", i, tick.y, railTickHeight, height)
		}
		if i > 0 && tick.y < ticks[i-1].y {
			t.Fatalf("extreme rail tick %d y=%v moved backward from %v", i, tick.y, ticks[i-1].y)
		}
		if tick.active != (i == 10) {
			t.Fatalf("extreme rail tick %d active=%v, want %v", i, tick.active, i == 10)
		}
	}
	if short := railTicks(headings, "", railTickHeight, 0); len(short) != len(headings) {
		t.Fatalf("single-height rail ticks = %d, want %d", len(short), len(headings))
	} else {
		for i, tick := range short {
			if tick.y != 0 {
				t.Fatalf("single-height rail tick %d y=%v, want 0", i, tick.y)
			}
		}
	}
}

func ticket365WriteLongDoc(t *testing.T, dir, name string) string {
	t.Helper()
	var builder strings.Builder
	for section := 0; section < 5; section++ {
		fmt.Fprintf(&builder, "## Section %d\n\n", section)
		for paragraph := 0; paragraph < 10; paragraph++ {
			fmt.Fprintf(&builder, "Paragraph %d in section %d keeps the reading line moving with enough wrapping text.\n\n",
				paragraph, section)
		}
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func ticket365ButtonsNamed(tester *ui.Tester, name string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, info := range tester.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name && !info.Offscreen {
			out = append(out, info)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Bounds.Y != out[j].Bounds.Y {
			return out[i].Bounds.Y < out[j].Bounds.Y
		}
		return out[i].Bounds.X < out[j].Bounds.X
	})
	return out
}

func ticket365ButtonNamed(t *testing.T, tester *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	buttons := ticket365ButtonsNamed(tester, name)
	if len(buttons) == 0 {
		t.Fatalf("button %q is not rendered", name)
	}
	return buttons[0]
}

func ticket365RegionLuma(img *image.RGBA, width, height float32, rect ui.Rect) float64 {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 {
		return 0
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x0 := max(int(rect.X*scaleX), img.Bounds().Min.X)
	y0 := max(int(rect.Y*scaleY), img.Bounds().Min.Y)
	x1 := min(int((rect.X+rect.W)*scaleX), img.Bounds().Max.X)
	y1 := min(int((rect.Y+rect.H)*scaleY), img.Bounds().Max.Y)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	var sum float64
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			at := img.RGBAAt(x, y)
			sum += 0.2126*float64(at.R) + 0.7152*float64(at.G) + 0.0722*float64(at.B)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func ticket365RectHasColor(img *image.RGBA, width, height float32, rect ui.Rect, want style.Color, tolerance int) bool {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 {
		return false
	}
	rect = ui.Rect{X: rect.X - 2, Y: rect.Y - 2, W: rect.W + 4, H: rect.H + 4}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x0 := max(int(rect.X*scaleX), img.Bounds().Min.X)
	y0 := max(int(rect.Y*scaleY), img.Bounds().Min.Y)
	x1 := min(int((rect.X+rect.W)*scaleX), img.Bounds().Max.X)
	y1 := min(int((rect.Y+rect.H)*scaleY), img.Bounds().Max.Y)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			at := img.RGBAAt(x, y)
			if ticket365AbsInt(int(at.R)-int(want.R)) <= tolerance &&
				ticket365AbsInt(int(at.G)-int(want.G)) <= tolerance &&
				ticket365AbsInt(int(at.B)-int(want.B)) <= tolerance {
				return true
			}
		}
	}
	return false
}

func ticket365RegionTextStartX(img *image.RGBA, width, height float32, row ui.Rect, scanFrom float32) float32 {
	if img == nil || img.Bounds().Empty() || width <= 0 || height <= 0 || row.W <= 0 || row.H <= 0 {
		return -1
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	bgX := max(int((row.X+4)*scaleX), img.Bounds().Min.X)
	bgY := max(int((row.Y+row.H/2)*scaleY), img.Bounds().Min.Y)
	background := img.RGBAAt(bgX, bgY)
	x0 := max(int(scanFrom*scaleX), img.Bounds().Min.X)
	x1 := min(int((row.X+min(row.W, 90))*scaleX), img.Bounds().Max.X)
	y0 := max(int((row.Y+4)*scaleY), img.Bounds().Min.Y)
	y1 := min(int((row.Y+row.H-4)*scaleY), img.Bounds().Max.Y)
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			at := img.RGBAAt(x, y)
			diff := max(ticket365AbsInt(int(at.R)-int(background.R)),
				max(ticket365AbsInt(int(at.G)-int(background.G)),
					ticket365AbsInt(int(at.B)-int(background.B))))
			if diff > 24 {
				return float32(x) / scaleX
			}
		}
	}
	return -1
}

func ticket365AbsInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
