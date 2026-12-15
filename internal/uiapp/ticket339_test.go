package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/export"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func pngClipboard(t *testing.T, formats ...transfer.Format) (transfer.Data, []byte) {
	t.Helper()
	data := controllerTestPNG(t, 6, 4)
	reps := []transfer.Representation{transfer.Bytes(transfer.PNG, data)}
	for _, format := range formats {
		reps = append(reps, transfer.Bytes(format, []byte("hello from text")))
	}
	return transfer.New(transfer.NewItem(reps...)), data
}

func waitFindCurrent(t *testing.T, host *windowHost, tester *ui.Tester, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for host.findBar.current != want && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(2 * time.Millisecond)
		tester.Frame()
	}
	if host.findBar.current != want {
		t.Fatalf("find current = %d, want %d", host.findBar.current, want)
	}
}

func TestFindBarIncrementalTypingKeepsFirstMatch(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("find fixture has no focused pane")
	}
	md := app.ctrl.Document(leaf.DocKey)
	if md == nil || md.Doc == nil {
		t.Fatal("find fixture has no document")
	}
	start := strings.Index(md.Doc.Source(), "Ru")
	if start < 0 {
		t.Fatal("find fixture has no Ru match")
	}
	host.openFind(false)
	tester.Frame()
	host.findBar.query.Set("R")
	waitFindCount(t, host, tester, 2)
	waitFindCurrent(t, host, tester, 1)
	if sel := md.Doc.SourceSelection(); sel.Anchor.Offset != start || sel.Caret.Offset != start+1 {
		t.Fatalf("first R selection = %d..%d, want %d..%d", sel.Anchor.Offset, sel.Caret.Offset, start, start+1)
	}

	host.findBar.query.Set("Ru")
	waitFindCount(t, host, tester, 2)
	waitFindCurrent(t, host, tester, 1)
	if sel := md.Doc.SourceSelection(); sel.Anchor.Offset != start || sel.Caret.Offset != start+2 {
		t.Fatalf("incremental Ru selection = %d..%d, want %d..%d",
			sel.Anchor.Offset, sel.Caret.Offset, start, start+2)
	}
}

func TestFindBarDoesNotHijackWYSIWYGCaretOnEdit(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("find fixture has no focused pane")
	}
	md := app.ctrl.Document(leaf.DocKey)
	if md == nil || md.Doc == nil {
		t.Fatal("find fixture has no document")
	}
	host.openFind(false)
	tester.Frame()
	host.findBar.query.Set("Runa")
	waitFindCount(t, host, tester, 2)
	waitFindCurrent(t, host, tester, 1)

	source := md.Doc.Source()
	at := strings.Index(source, "Write plainly")
	if at < 0 {
		t.Fatal("find fixture lacks the writing paragraph")
	}
	at += len("Write plainly")
	md.Doc.SetSourceSelection(richtext.SourceSelection{
		Anchor: richtext.SourcePoint{Offset: at}, Caret: richtext.SourcePoint{Offset: at},
	})
	ed := host.editors[leaf.PaneID]
	if !ed.Valid() {
		t.Fatal("WYSIWYG editor is not rendered")
	}
	ed.Focus()
	tester.Frame()
	tester.Type("Z")
	for i := 0; i < 3; i++ {
		tester.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	host.refreshFindStatus()
	tester.Frame()
	if sel := md.Doc.SourceSelection(); sel.Anchor.Offset != at+1 || sel.Caret.Offset != at+1 {
		t.Fatalf("caret after edit = %d..%d, want %d; find moved the user's caret",
			sel.Anchor.Offset, sel.Caret.Offset, at+1)
	}
	if !ed.Focused() {
		t.Fatal("find refresh stole focus from the WYSIWYG editor")
	}
}

func TestPasteImageCommandWYSIWYGAndSource(t *testing.T) {
	folder := t.TempDir()
	sample, err := os.ReadFile(filepath.Join(testFolder(t), "sample.md"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "sample.md")
	if err := os.WriteFile(path, sample, 0o644); err != nil {
		t.Fatal(err)
	}
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		if err := controller.OpenFolder(folder); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(path); err != nil {
			t.Fatal(err)
		}
	})
	tester.Frame()
	leaf := app.ctrl.App().ActiveWindow().ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("paste fixture has no focused pane")
	}
	md := app.ctrl.Document(leaf.DocKey)
	if md == nil || md.Doc == nil {
		t.Fatal("paste fixture has no document")
	}

	pure, png := pngClipboard(t)
	clipboard := &fakeClipboard{formats: []transfer.Format{transfer.PNG}, image: png}
	app.ctrl.clipboard = clipboard
	tester.SetClipboardData(pure)
	if err := tester.Focus(i18n.T(i18n.LangEN, i18n.SettingsTypography)); err != nil {
		t.Fatal(err)
	}
	if !tester.Command("paste") {
		t.Fatal("WYSIWYG paste command did not take the image")
	}
	source := md.Doc.Source()
	start := strings.Index(source, "![](")
	if start < 0 {
		t.Fatalf("WYSIWYG paste did not insert Markdown:\n%s", source)
	}
	end := start + strings.IndexByte(source[start:], ')') + 1
	if got, want := md.Doc.SourceSelection().Caret.Offset, end; got != want {
		t.Fatalf("WYSIWYG caret = %d, want %d after the image", got, want)
	}
	if clipboard.imageReads != 1 {
		t.Fatalf("WYSIWYG image reads = %d, want 1", clipboard.imageReads)
	}

	if _, err := app.ctrl.NewTab(); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Focus(i18n.T(i18n.LangEN, i18n.SettingsTypography)); err != nil {
		t.Fatal(err)
	}
	mixed, png := pngClipboard(t, transfer.Text)
	textClipboard := &fakeClipboard{formats: []transfer.Format{transfer.PNG, transfer.Text}, image: png}
	app.ctrl.clipboard = textClipboard
	tester.SetClipboardData(mixed)
	if !tester.Command("paste") {
		t.Fatal("mixed clipboard paste was not consumed by the text editor")
	}
	textLeaf := app.ctrl.App().ActiveWindow().ActiveTab().FocusedLeaf()
	textDoc := app.ctrl.Document(textLeaf.DocKey)
	if textDoc == nil {
		t.Fatal("text paste draft missing")
	}
	if got := textDoc.Doc.Source(); !strings.Contains(got, "hello from text") || strings.Contains(got, "![](") {
		t.Fatalf("mixed clipboard paste = %q, want text only", got)
	}
	if textClipboard.imageReads != 0 {
		t.Fatalf("mixed clipboard read the image %d times", textClipboard.imageReads)
	}

	if _, err := app.ctrl.NewTab(); err != nil {
		t.Fatal(err)
	}
	app.ctrl.ToggleSourceMode()
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	sourceLeaf := app.ctrl.App().ActiveWindow().ActiveTab().FocusedLeaf()
	if sourceLeaf == nil || sourceLeaf.Mode != shell.PaneSource {
		t.Fatal("source paste fixture did not switch to source mode")
	}
	sourceDoc := app.ctrl.Document(sourceLeaf.DocKey)
	session := sourceDoc.SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session is not active")
	}
	sourceClipboard := &fakeClipboard{formats: []transfer.Format{transfer.PNG}, image: png}
	app.ctrl.clipboard = sourceClipboard
	tester.SetClipboardData(pure)
	if ed, ok := host.editors[sourceLeaf.PaneID]; ok {
		ed.Focus()
		tester.Frame()
	}
	if !tester.Command("paste") {
		t.Fatal("source paste command did not take the image")
	}
	sourceText := sourceDoc.Doc.Source()
	start = strings.Index(sourceText, "![](")
	if start < 0 {
		t.Fatalf("source paste did not insert Markdown:\n%s", sourceText)
	}
	end = start + strings.IndexByte(sourceText[start:], ')') + 1
	if got := session.State.Cursor(); got != end {
		t.Fatalf("source caret = %d, want %d after the image", got, end)
	}
	if sourceClipboard.imageReads != 1 {
		t.Fatalf("source image reads = %d, want 1", sourceClipboard.imageReads)
	}
}

func TestEscapeClosesOverlaysWithEditorFocus(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	tester.Frame()
	focusEditor := func() {
		t.Helper()
		leaf := app.ctrl.App().ActiveWindow().ActiveTab().FocusedLeaf()
		if leaf == nil {
			t.Fatal("Esc fixture has no focused pane")
		}
		if ed, ok := host.editors[leaf.PaneID]; ok {
			ed.Focus()
			tester.Frame()
		}
	}

	host.statsOpen.Set(true)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.statsOpen.Peek() {
		t.Fatal("Esc in a focused WYSIWYG editor did not close statistics")
	}

	host.openFind(false)
	host.findBar.query.Set("Runa")
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.findOpen.Peek() {
		t.Fatal("Esc in a focused WYSIWYG editor did not close find")
	}

	app.cliOpen.Set(true)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if app.cliOpen.Peek() {
		t.Fatal("Esc in a focused WYSIWYG editor did not close the CLI modal")
	}

	host.openPalette(paletteQuickOpen)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.palette.open.Peek() {
		t.Fatal("Esc in a focused WYSIWYG editor did not close the palette")
	}
}

func TestSourceModeEscapeClosesOverlays(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	win := app.ctrl.App().ActiveWindow()
	app.ctrl.ToggleSourceMode()
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil || leaf.Mode != shell.PaneSource {
		t.Fatal("Esc fixture did not enter source mode")
	}
	focusEditor := func() {
		t.Helper()
		if ed, ok := host.editors[leaf.PaneID]; ok {
			ed.Focus()
			tester.Frame()
		}
	}

	host.statsOpen.Set(true)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.statsOpen.Peek() {
		t.Fatal("Esc in a focused source editor did not close statistics")
	}

	host.openFind(false)
	host.findBar.query.Set("Runa")
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.findOpen.Peek() {
		t.Fatal("Esc in a focused source editor did not close find")
	}

	app.cliOpen.Set(true)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if app.cliOpen.Peek() {
		t.Fatal("Esc in a focused source editor did not close the CLI modal")
	}

	host.openPalette(paletteQuickOpen)
	tester.Frame()
	focusEditor()
	tester.Key(0, ui.KeyEscape)
	if host.palette.open.Peek() {
		t.Fatal("Esc in a focused source editor did not close the palette")
	}
}

func TestStatsDismissOnNavigationAndOverlays(t *testing.T) {
	controller := testController(t)
	openTestFolder(t, controller, "sample.md")
	app := NewApp(controller, AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(controller.App().ActiveWindowID())
	tester := ui.NewTester(host.view, 1200, 800)
	tester.Frame()
	openStats := func() {
		t.Helper()
		host.statsOpen.Set(true)
		tester.Frame()
		if !host.statsOpen.Peek() {
			t.Fatal("statistics did not open")
		}
	}
	assertClosed := func(label string) {
		t.Helper()
		for i := 0; i < 3; i++ {
			tester.Frame()
		}
		if host.statsOpen.Peek() {
			t.Fatalf("%s did not dismiss statistics", label)
		}
	}

	openStats()
	host.openPalette(paletteQuickOpen)
	assertClosed("opening the palette")
	host.closePalette(false)

	openStats()
	host.openFind(false)
	assertClosed("opening find")
	host.closeFind(false)

	openStats()
	app.command(keymap.CmdNewTab)
	assertClosed("a new tab")

	openStats()
	if err := app.ctrl.OpenPath(filepath.Join(testFolder(t), "notes.md")); err != nil {
		t.Fatal(err)
	}
	assertClosed("opening a file")

	app.ctrl.Split(shell.SplitHorizontal)
	openStats()
	app.command(keymap.CmdClosePaneOrTab)
	assertClosed("closing a split pane")

	if _, err := app.ctrl.NewTab(); err != nil {
		t.Fatal(err)
	}
	app.command(keymap.CmdClosePaneOrTab)
	openStats()
	app.command(keymap.CmdReopenClosedTab)
	assertClosed("reopening a closed tab")

	win := app.ctrl.App().ActiveWindow()
	if len(win.Tabs) > 1 {
		other := win.Tabs[0]
		if other.ID == win.ActiveTabID {
			other = win.Tabs[1]
		}
		openStats()
		app.ctrl.ActivateTabIn(win.ID, other.ID)
		assertClosed("activating another tab")
	}
}

func TestPreferencesDismissStats(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(app.ctrl.App().ActiveWindowID())
	host.statsOpen.Set(true)
	app.command(keymap.CmdPreferences)
	if host.statsOpen.Peek() {
		t.Fatal("opening preferences did not dismiss statistics")
	}
}

func TestFindBarMigratesAcrossSourceMode(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	app.command(keymap.CmdFindReplace)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	host.findBar.query.Set("纸面")
	host.findBar.regex.Set(true)
	waitFindCount(t, host, tester, 1)
	if host.findBar.current != 1 {
		t.Fatalf("initial find current = %d, want 1/1", host.findBar.current)
	}

	app.command(keymap.CmdToggleSourceMode)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if !host.findOpen.Peek() || !host.findBar.source {
		t.Fatalf("find after source toggle open=%v source=%v", host.findOpen.Peek(), host.findBar.source)
	}
	if host.findBar.query.Peek() != "纸面" || host.findBar.regex.Peek() {
		t.Fatalf("migrated find query=%q regex=%v", host.findBar.query.Peek(), host.findBar.regex.Peek())
	}
	waitFindCount(t, host, tester, 1)
	if host.findBar.current != 1 {
		t.Fatalf("source find current = %d, want 1", host.findBar.current)
	}

	app.command(keymap.CmdToggleSourceMode)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if !host.findOpen.Peek() || host.findBar.source {
		t.Fatalf("find after WYSIWYG toggle open=%v source=%v", host.findOpen.Peek(), host.findBar.source)
	}
	waitFindCount(t, host, tester, 1)

	if _, err := app.ctrl.NewTab(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if host.findOpen.Peek() {
		t.Fatal("switching documents did not close find")
	}
}

func TestRepaintDocEditorsAcrossWindows(t *testing.T) {
	ctrl := testController(t)
	if err := ctrl.OpenFolder(testFolder(t)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(testFolder(t), "sample.md")
	if err := ctrl.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	app := NewApp(ctrl, AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })

	win1 := ctrl.App().Window(ctrl.App().ActiveWindowID())
	leaf := win1.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("repaint fixture has no focused pane")
	}
	key := leaf.DocKey
	host1 := app.newHost(win1.ID)
	tester1 := ui.NewTester(host1.view, 900, 640)
	tester1.Frame()

	win2, err := ctrl.NewWindow()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.App().NewTab(win2.ID, key); err != nil {
		t.Fatal(err)
	}
	host2 := app.newHost(win2.ID)
	tester2 := ui.NewTester(host2.view, 900, 640)
	tester2.Frame()

	if got := host1.repaintDocEditors(key); got != 2 {
		t.Fatalf("repainted editors = %d, want both windows", got)
	}
}

func TestPDFMarginResolutionAndExportWiring(t *testing.T) {
	for _, tc := range []struct {
		choice int
		want   float64
	}{{0, 0.25}, {1, 0.4}, {2, 0.75}, {99, 0.4}} {
		if got := pdfMarginInches(tc.choice); got != tc.want {
			t.Fatalf("pdfMarginInches(%d) = %v, want %v", tc.choice, got, tc.want)
		}
	}
	dir := t.TempDir()
	if got := loadPrefsExtra(dir); got != 1 {
		t.Fatalf("missing ui-prefs margin = %d, want Normal fallback", got)
	}
	savePrefsExtra(dir, prefsExtra{PDFMargin: 2})
	if got := loadPrefsExtra(dir); got != 2 {
		t.Fatalf("saved margin = %d, want 2", got)
	}
	if err := os.WriteFile(prefsExtraPath(dir), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefsExtra(dir); got != 1 {
		t.Fatalf("malformed ui-prefs margin = %d, want Normal fallback", got)
	}

	app := NewApp(testController(t), AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	prefs := app.ensurePrefs()
	prefs.margin.Set(2)
	if got := app.pdfMarginInches(); got != 0.75 {
		t.Fatalf("app PDF margin = %v, want wide 0.75", got)
	}
	app.exports.save = func(i18n.Key, string, string) (string, error) {
		return filepath.Join(t.TempDir(), "out.pdf"), nil
	}
	margins := make(chan float64, 1)
	app.exports.pdf = func(html string, headings []export.Heading, paper settings.PDFPaperSize, margin float64, outPath string) error {
		margins <- margin
		return nil
	}
	app.command(keymap.CmdExportPDF)
	select {
	case got := <-margins:
		if got != 0.75 {
			t.Fatalf("export margin = %v, want 0.75", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("PDF export did not reach the service")
	}
}

func TestPrefsTextFieldsCommitOnBlurTabAndClose(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	prefs := app.ensurePrefs()
	cfg := app.ctrl.Config()
	cfg.Appearance, cfg.FontPreset = settings.AppearanceLight, settings.FontCustom
	if err := app.ctrl.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	prefs.cfg.Set(cfg)
	tester := ui.NewTester(app.prefsView, prefsWidth, prefsHeight)

	clickTab := func(key i18n.Key) {
		t.Helper()
		if err := tester.Click(i18n.T(i18n.LangEN, key)); err != nil {
			t.Fatal(err)
		}
		tester.Advance(260 * time.Millisecond)
		tester.Frame()
	}
	replaceField := func(key i18n.Key, text string) {
		t.Helper()
		rect, ok := tester.Find(i18n.T(i18n.LangEN, key))
		if !ok {
			t.Fatalf("preferences field %q is not rendered", i18n.T(i18n.LangEN, key))
		}
		tester.ClickAt(ui.Point{X: rect.X + rect.W + 80, Y: rect.Y + rect.H/2})
		tester.Frame()
		tester.Command("selectAll")
		tester.Type(text)
	}
	focusField := func(key i18n.Key) {
		t.Helper()
		rect, ok := tester.Find(i18n.T(i18n.LangEN, key))
		if !ok {
			t.Fatalf("preferences field %q is not rendered", i18n.T(i18n.LangEN, key))
		}
		tester.ClickAt(ui.Point{X: rect.X + rect.W + 80, Y: rect.Y + rect.H/2})
		tester.Frame()
	}

	clickTab(i18n.SettingsTypography)
	replaceField(i18n.SettingsCustomFont, "Iowan Old Style")
	clickTab(i18n.SettingsAppearance)
	if got := app.ctrl.Config().CustomFontFamily; got != "Iowan Old Style" {
		t.Fatalf("custom font after tab switch = %q", got)
	}

	clickTab(i18n.SettingsTypography)
	replaceField(i18n.SettingsCodeFont, "JetBrains Mono")
	focusField(i18n.SettingsCustomFont)
	if got := app.ctrl.Config().CodeFont; got != "JetBrains Mono" {
		t.Fatalf("code font after blur = %q", got)
	}

	replaceField(i18n.SettingsCustomFont, "Charter")
	app.mu.Lock()
	app.prefsFocused = true
	app.closePrefsFn = func() {}
	app.mu.Unlock()
	if !app.closePreferencesIfFocused() {
		t.Fatal("preferences close was not handled")
	}
	if got := app.ctrl.Config().CustomFontFamily; got != "Charter" {
		t.Fatalf("custom font after close = %q", got)
	}
	data, err := os.ReadFile(app.ctrl.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Charter") || !strings.Contains(string(data), "JetBrains Mono") {
		t.Fatalf("settings.json did not persist font edits: %s", data)
	}
}

func TestPrefsFontFieldsSwitchWithoutLosingFocus(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	prefs := app.ensurePrefs()
	cfg := app.ctrl.Config()
	cfg.Appearance, cfg.FontPreset = settings.AppearanceLight, settings.FontCustom
	if err := app.ctrl.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	prefs.cfg.Set(cfg)
	tester := ui.NewTester(app.prefsView, prefsWidth, prefsHeight)
	if err := tester.Click(i18n.T(i18n.LangEN, i18n.SettingsTypography)); err != nil {
		t.Fatal(err)
	}
	tester.Advance(260 * time.Millisecond)
	tester.Frame()

	clickField := func(key i18n.Key) {
		t.Helper()
		rect, ok := tester.Find(i18n.T(i18n.LangEN, key))
		if !ok {
			t.Fatalf("preferences field %q is not rendered", i18n.T(i18n.LangEN, key))
		}
		tester.ClickAt(ui.Point{X: rect.X + rect.W + 80, Y: rect.Y + rect.H/2})
		tester.Frame()
	}
	clickField(i18n.SettingsCustomFont)
	tester.Command("selectAll")
	tester.Type("Iowan Old Style")

	clickField(i18n.SettingsCodeFont)
	if !tester.Focused(i18n.T(i18n.LangEN, i18n.SettingsCodeFont)) {
		t.Fatal("switching from custom font to code font dropped focus")
	}
	if got := app.ctrl.Config().CustomFontFamily; got != "Iowan Old Style" {
		t.Fatalf("custom font after field switch = %q", got)
	}
	tester.Command("selectAll")
	tester.Type("JetBrains Mono")
	app.commitPrefsEdits()
	if got := app.ctrl.Config().CodeFont; got != "JetBrains Mono" {
		t.Fatalf("code font after field switch = %q", got)
	}
	if got := prefs.custom.Peek(); got != "Iowan Old Style" {
		t.Fatalf("custom font signal = %q", got)
	}
}

func TestPaletteResultsTextPluralization(t *testing.T) {
	if got := paletteResultsText(i18n.LangEN, 1, false); got != "1 result" {
		t.Fatalf("English singular = %q", got)
	}
	if got := paletteResultsText(i18n.LangEN, 3, false); got != "3 results" {
		t.Fatalf("English plural = %q", got)
	}
	if got := paletteResultsText(i18n.LangZH, 1, false); got != "1 条结果" {
		t.Fatalf("Chinese singular = %q", got)
	}
	if got := paletteResultsText(i18n.LangZH, 3, true); got != "3 条结果+" {
		t.Fatalf("Chinese truncated plural = %q", got)
	}
}

func TestSourceModeNavigationJumps(t *testing.T) {
	run := func(t *testing.T, folder, name string) {
		app, host, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
			if err := controller.OpenFolder(folder); err != nil {
				t.Fatal(err)
			}
			if err := controller.OpenPath(filepath.Join(folder, name)); err != nil {
				t.Fatal(err)
			}
		})
		win := app.ctrl.App().ActiveWindow()
		app.ctrl.ToggleSourceMode()
		for i := 0; i < 4; i++ {
			tester.Frame()
		}
		leaf := win.ActiveTab().FocusedLeaf()
		if leaf == nil || leaf.Mode != shell.PaneSource {
			t.Fatal("navigation fixture did not enter source mode")
		}
		md := app.ctrl.Document(leaf.DocKey)
		session := md.SourceSession()
		if session == nil || !session.Active() {
			t.Fatal("navigation fixture has no active source session")
		}
		headings := md.Doc.Outline()
		if len(headings) < 3 {
			t.Fatal("navigation fixture has too few headings")
		}
		heading := headings[2]
		wantLine := strings.Count(md.Doc.Source()[:heading.SourceStart], "\n")

		host.jumpToHeading(heading)
		if got := session.State.CursorPos().Line; got != wantLine {
			t.Fatalf("heading jump line = %d, want %d", got, wantLine)
		}
		if ed, ok := host.editors[leaf.PaneID]; !ok || !ed.Focused() {
			t.Fatal("heading jump did not focus the source editor")
		}

		host.jumpToLine(5)
		if got := session.State.CursorPos().Line; got != 4 {
			t.Fatalf("line jump line = %d, want 4", got)
		}

		host.jumpRail(win, heading)
		if got := session.State.CursorPos().Line; got != wantLine {
			t.Fatalf("rail jump line = %d, want %d", got, wantLine)
		}

		host.jumpToLine(5)
		app.ctrl.SetPanelIn(win.ID, shell.SidebarFiles)
		tester.Frame()
		app.ctrl.SetPanelIn(win.ID, shell.SidebarOutline)
		tester.Frame()
		rect, ok := tester.Find(headingTitle(heading))
		if !ok {
			t.Fatalf("outline heading %q is not rendered", headingTitle(heading))
		}
		tester.ClickAt(rect.Center())
		if got := session.State.CursorPos().Line; got != wantLine {
			t.Fatalf("outline jump line = %d, want %d", got, wantLine)
		}
	}
	t.Run("LF", func(t *testing.T) {
		run(t, testFolder(t), "sample.md")
	})
	t.Run("CRLF", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(testFolder(t), "sample.md"))
		if err != nil {
			t.Fatal(err)
		}
		crlf := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n", "\r\n")
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "sample.md"), []byte(crlf), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, dir, "sample.md")
	})
}
