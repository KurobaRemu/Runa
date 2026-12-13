package uiapp

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

type mockSpellChecker struct {
	mu        sync.Mutex
	calls     []string
	learned   map[string]bool
	learnedAt []string
	guesses   []string
	words     []string
}

func newMockSpellChecker() *mockSpellChecker {
	return &mockSpellChecker{learned: map[string]bool{}, guesses: []string{"world", "would"},
		words: []string{"wrold", "teh"}}
}

func (m *mockSpellChecker) Available() bool { return true }

func (m *mockSpellChecker) Check(text string, grammar bool) []mygo.TextIssue {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, text)
	var out []mygo.TextIssue
	for _, word := range m.words {
		if m.learned[word] {
			continue
		}
		for start := 0; ; {
			at := strings.Index(text[start:], word)
			if at < 0 {
				break
			}
			from := start + at
			out = append(out, mygo.TextIssue{From: from, To: from + len(word)})
			start = from + len(word)
		}
	}
	return out
}

func (m *mockSpellChecker) Guesses(text string, from, to int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.guesses...)
}

func (m *mockSpellChecker) Learn(word string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.learned[strings.ToLower(word)] = true
	m.learnedAt = append(m.learnedAt, word)
}

func (m *mockSpellChecker) callsSnapshot() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.calls...)
}

func (m *mockSpellChecker) learnedSnapshot() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.learnedAt...)
}

func waitSpell(t *testing.T, tester *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if tester != nil {
			tester.Frame()
		}
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func mountSpellApp(t *testing.T, checker SpellChecker, split bool) (*App, *windowHost, *ui.Tester, string) {
	t.Helper()
	controller := testController(t)
	cfg := controller.Config()
	cfg.Appearance = settings.AppearanceLight
	if err := controller.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if split {
		controller.SplitDual()
	}
	app := NewApp(controller, AppOptions{ForceLight: true, SpellChecker: checker})
	t.Cleanup(func() { app.Close() })
	app.spelling.debounce = 20 * time.Millisecond
	host := app.newHost(controller.App().ActiveWindowID())
	tester := ui.NewTester(host.view, 900, 640)
	assertCleanGraph(t, tester)
	win := controller.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("fixture has no focused pane")
	}
	return app, host, tester, leaf.DocKey
}

func setSpellFixture(t *testing.T, host *windowHost, key, source string) *shell.ManagedDoc {
	t.Helper()
	md := host.ctrl.Document(key)
	if md == nil || md.Doc == nil {
		t.Fatal("fixture document missing")
	}
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
		t.Fatal(err)
	}
	host.ctrl.RichChanged(key)
	host.scheduleSpelling(key, md)
	return md
}

func TestSpellingMaskSkipsCodeLinksAndURLs(t *testing.T) {
	source := "spell wrold\n\n```go\nwrold := 1\n```\n\ninline `wrold` and <span title=\"wrold\">x</span> " +
		"[link](https://wrold.example/path \"wrold\") and https://wrold.example/x\n"
	masked, blocked := maskMarkdownSource(source)
	if len(masked) != len(source) {
		t.Fatalf("masked length = %d, want %d", len(masked), len(source))
	}
	if got := strings.Count(masked, "wrold"); got != 1 {
		t.Fatalf("masked source keeps %d wrold words, want the prose one: %q", got, masked)
	}
	if len(blocked) == 0 {
		t.Fatal("mask reported no blocked spans")
	}
	checker := newMockSpellChecker()
	marks := computeSpellingMarks(checker, source, false, nil)
	if len(marks) != 1 {
		t.Fatalf("marks = %+v, want the single prose issue", marks)
	}
	if got := spellingTextAt(source, marks[0]); got != "wrold" || marks[0].From != len("spell ") {
		t.Fatalf("mark = %+v (%q), want the prose wrold", marks[0], got)
	}
}

func TestSpellingDebounceKeepsLastEdit(t *testing.T) {
	checker := newMockSpellChecker()
	applied := make(chan []richtext.SpellingMark, 4)
	service := newSpellingService(checker, true, false, nil, func(_ string, _ uint64, _ bool, marks []richtext.SpellingMark) {
		applied <- marks
	})
	t.Cleanup(service.Close)
	service.debounce = 30 * time.Millisecond
	service.Schedule("doc", "wrold first", 1)
	service.Schedule("doc", "wrold second", 2)
	select {
	case marks := <-applied:
		if len(marks) != 1 || marks[0].From != 0 {
			t.Fatalf("marks = %+v, want the one word", marks)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("debounced check did not run")
	}
	calls := checker.callsSnapshot()
	if len(calls) != 1 || calls[0] != "wrold second" {
		t.Fatalf("checker calls = %q, want only the last edit", calls)
	}
}

func TestSpellingIgnoreLearnAndPrune(t *testing.T) {
	checker := newMockSpellChecker()
	service := newSpellingService(checker, true, false, nil, nil)
	service.debounce = 5 * time.Millisecond
	service.Recheck("doc", "wrold teh wrold", 1)
	deadline := time.Now().Add(2 * time.Second)
	for len(service.Marks("doc")) != 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(service.Marks("doc")) != 3 {
		t.Fatalf("marks = %+v, want three issues", service.Marks("doc"))
	}
	if marks := service.Ignore("doc", "wrold"); len(marks) != 1 {
		t.Fatalf("marks after ignore = %+v, want only teh", marks)
	}
	options := service.Options("doc")
	if options.Marks[0] != (richtext.SpellingMark{From: 6, To: 9}) || options.Marks[1].From != 0 {
		t.Fatalf("arena does not hold the remaining teh mark: %+v", options.Marks[:2])
	}
	service.Learn("wrold")
	if got := checker.learnedSnapshot(); len(got) != 1 || got[0] != "wrold" {
		t.Fatalf("learned = %q, want wrold", got)
	}

	service.debounce = time.Hour
	service.Schedule("slow-a", "wrold", 1)
	service.Schedule("slow-b", "wrold", 1)
	if got := service.pendingTimers(); got != 2 {
		t.Fatalf("pending timers = %d, want 2", got)
	}
	service.Prune(map[string]bool{"slow-a": true})
	if got := service.pendingTimers(); got != 1 {
		t.Fatalf("pending timers after prune = %d, want 1", got)
	}
	service.Close()
	if got := service.pendingTimers(); got != 0 {
		t.Fatalf("pending timers after close = %d, want 0", got)
	}
}

func TestSpellingWYSIWYGMarksMenuReplaceAndUndo(t *testing.T) {
	checker := newMockSpellChecker()
	app, host, tester, key := mountSpellApp(t, checker, false)
	md := setSpellFixture(t, host, key, "Hello wrold\n")
	waitSpell(t, tester, "wysiwyg marks", func() bool { return len(app.spelling.Marks(key)) == 1 })

	target := app.pal.Peek().GitModified
	underlined := countColor(tester.Image(), target, 24)
	if underlined == 0 {
		t.Fatal("wavy underline did not paint after the async check")
	}

	mark := app.spelling.Marks(key)[0]
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: richtext.SourcePoint{Offset: mark.From},
		Caret: richtext.SourcePoint{Offset: mark.From + 2}})
	rect, ok := md.Doc.CaretRect()
	if !ok {
		t.Fatal("caret rect unavailable")
	}
	leaf := host.ctrl.App().ActiveWindow().ActiveTab().FocusedLeaf()
	editor, ok := host.editors[leaf.PaneID]
	if !ok {
		t.Fatal("rich editor element missing")
	}
	x, y := editor.LocalToWindow(rect.X+2, rect.Y+rect.H/2)
	tester.RightClickAt(ui.Point{X: x, Y: y})
	menu := tester.Menu()
	for _, label := range []string{"world", i18n.T(i18n.LangEN, i18n.SpellingLearn), i18n.T(i18n.LangEN, i18n.SpellingIgnore)} {
		if !containsLabel(menu, label) {
			t.Fatalf("spelling menu = %q, want %q", menu, label)
		}
	}
	if err := tester.ChooseMenuItem("world"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := md.Doc.Source(); got != "Hello world\n" {
		t.Fatalf("source after guess = %q", got)
	}
	md.Doc.Undo()
	if got := md.Doc.Source(); got != "Hello wrold\n" {
		t.Fatalf("source after one undo = %q, want the misspelling back", got)
	}
}

func TestSpellingSourceDiagnosticsToggleAndIgnore(t *testing.T) {
	checker := newMockSpellChecker()
	app, host, tester, key := mountSpellApp(t, checker, true)
	md := setSpellFixture(t, host, key, "Hello wrold and teh\n")
	waitSpell(t, tester, "source diagnostics", func() bool {
		session := md.SourceSession()
		return len(app.spelling.Marks(key)) == 2 && session != nil && len(session.State.Diagnostics()) == 2
	})
	off := app.ctrl.Config()
	off.SpellCheck = false
	app.applySettings(off)
	tester.Frame()
	if marks := app.spelling.Marks(key); len(marks) != 0 {
		t.Fatalf("marks after spell off = %+v", marks)
	}
	if session := md.SourceSession(); session != nil && len(session.State.Diagnostics()) != 0 {
		t.Fatalf("source diagnostics after spell off = %+v", session.State.Diagnostics())
	}
	if options := app.spelling.Options(key); len(options.Marks) != 0 || options.Version != 0 {
		t.Fatalf("wysiwyg options after spell off = %+v", options)
	}

	on := off
	on.SpellCheck = true
	app.applySettings(on)
	waitSpell(t, tester, "marks after spell on", func() bool {
		session := md.SourceSession()
		return len(app.spelling.Marks(key)) == 2 && session != nil && len(session.State.Diagnostics()) == 2
	})

	session := md.SourceSession()
	var sourcePane string
	win := host.ctrl.App().ActiveWindow()
	for _, id := range win.ActiveTab().Root.PaneIDs() {
		if leaf := win.ActiveTab().Leaf(id); leaf != nil && leaf.Mode == shell.PaneSource {
			sourcePane = leaf.PaneID
			break
		}
	}
	sourceEditor, ok := host.editors[sourcePane]
	if !ok {
		t.Fatal("source editor element missing")
	}
	start := strings.Index(session.Buffer.String(), "wrold")
	session.State.SetSelections(editor.Selection{Anchor: start, Head: start + 2})
	tester.Frame()
	rect, ok := session.State.Rect(start + 1)
	if !ok {
		t.Fatal("source caret rect unavailable")
	}
	x, y := sourceEditor.LocalToWindow(rect.X+1, rect.Y+rect.H/2)
	tester.RightClickAt(ui.Point{X: x, Y: y})
	if menu := tester.Menu(); !containsLabel(menu, "world") {
		t.Fatalf("source spelling menu = %q, want a guess", menu)
	}
	if err := tester.ChooseMenuItem("world"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := md.Doc.Source(); got != "Hello world and teh\n" {
		t.Fatalf("source after source-mode guess = %q", got)
	}

	host.ignoreSpelling(key, "teh")
	tester.Frame()
	if marks := app.spelling.Marks(key); len(marks) != 0 {
		t.Fatalf("marks after ignore = %+v", marks)
	}
	if session := md.SourceSession(); session != nil && len(session.State.Diagnostics()) != 0 {
		t.Fatalf("source diagnostics after ignore = %+v", session.State.Diagnostics())
	}
}

func TestSpellingLearnRechecks(t *testing.T) {
	checker := newMockSpellChecker()
	app, host, tester, key := mountSpellApp(t, checker, false)
	md := setSpellFixture(t, host, key, "Hello wrold\n")
	waitSpell(t, tester, "initial marks", func() bool { return len(app.spelling.Marks(key)) == 1 })
	host.learnSpelling(key, md, "wrold")
	if learned := checker.learnedSnapshot(); len(learned) != 1 || learned[0] != "wrold" {
		t.Fatalf("checker learned = %q, want wrold", learned)
	}
	waitSpell(t, tester, "marks cleared after learn", func() bool { return len(app.spelling.Marks(key)) == 0 })
}

func TestSpellingMenuActions(t *testing.T) {
	checker := newMockSpellChecker()
	app, host, tester, key := mountSpellApp(t, checker, false)
	md := setSpellFixture(t, host, key, "Hello wrold\n")
	waitSpell(t, tester, "marks", func() bool { return len(app.spelling.Marks(key)) == 1 })
	mark := app.spelling.Marks(key)[0]
	actions := host.spellingActions("wrold", checker.Guesses("Hello wrold\n", mark.From, mark.To),
		func(guess string) { host.replaceRichSpelling(key, md, mark, guess) },
		func() { host.learnSpelling(key, md, "wrold") },
		func() { host.ignoreSpelling(key, "wrold") })
	var guessAction *spellingAction
	var ignoreAction *spellingAction
	for i := range actions {
		switch actions[i].label {
		case "world":
			guessAction = &actions[i]
		case i18n.T(i18n.LangEN, i18n.SpellingIgnore):
			ignoreAction = &actions[i]
		}
	}
	if guessAction == nil || ignoreAction == nil {
		t.Fatalf("actions = %+v, want a guess and Ignore", actions)
	}
	guessAction.run()
	if got := md.Doc.Source(); got != "Hello world\n" {
		t.Fatalf("source after action = %q", got)
	}
	md.Doc.Undo()
	host.scheduleSpelling(key, md)
	waitSpell(t, tester, "marks after undo", func() bool { return len(app.spelling.Marks(key)) == 1 })
	ignoreAction.run()
	if marks := app.spelling.Marks(key); len(marks) != 0 {
		t.Fatalf("marks after Ignore = %+v", marks)
	}
}

func mountFreshSpellApp(t *testing.T, checker SpellChecker, source string) (*App, *windowHost, *ui.Tester, string, *shell.ManagedDoc) {
	t.Helper()
	controller := testController(t)
	cfg := controller.Config()
	cfg.Appearance = settings.AppearanceLight
	if err := controller.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fresh.md")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	controller.SplitDual()
	app := NewApp(controller, AppOptions{ForceLight: true, SpellChecker: checker})
	t.Cleanup(func() { app.Close() })
	app.spelling.debounce = 20 * time.Millisecond
	host := app.newHost(controller.App().ActiveWindowID())
	tester := ui.NewTester(host.view, 900, 640)
	assertCleanGraph(t, tester)
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil || md.Doc == nil {
		t.Fatal("fresh document missing")
	}
	return app, host, tester, key, md
}

func TestSpellingChecksFreshDocumentAtVersionZero(t *testing.T) {
	checker := newMockSpellChecker()
	app, _, tester, key, md := mountFreshSpellApp(t, checker, "Hello wrold\n")
	if got := md.Doc.SourceVersion(); got != 0 {
		t.Fatalf("fresh document version = %d, want 0", got)
	}
	waitSpell(t, tester, "fresh document marks", func() bool { return len(app.spelling.Marks(key)) == 1 })
	if calls := checker.callsSnapshot(); len(calls) == 0 || calls[0] != "Hello wrold\n" {
		t.Fatalf("checker calls = %q, want the fresh source", calls)
	}
}

func TestSpellingRejectsStaleVersionZeroMarks(t *testing.T) {
	checker := newMockSpellChecker()
	app, _, tester, key, md := mountFreshSpellApp(t, checker, "Hello wrold\n")
	waitSpell(t, tester, "initial version-zero marks", func() bool {
		session := md.SourceSession()
		return len(app.spelling.Marks(key)) == 1 && session != nil && len(session.State.Diagnostics()) == 1
	})
	session := md.SourceSession()
	marks := app.spelling.Marks(key)
	if err := md.Doc.ReplaceSource(0, 0, "x"); err != nil {
		t.Fatal(err)
	}
	if got := md.Doc.SourceVersion(); got != 1 {
		t.Fatalf("document version after edit = %d, want 1", got)
	}
	app.spellingMarksChanged(key, 0, true, marks)
	if got := app.spelling.Marks(key); len(got) != 0 {
		t.Fatalf("stale version-zero marks = %+v, want none", got)
	}
	if got := session.State.Diagnostics(); len(got) != 0 {
		t.Fatalf("stale version-zero diagnostics = %+v, want none", got)
	}
}

func TestSpellingUnchangedMarksSkipApply(t *testing.T) {
	checker := newMockSpellChecker()
	var mu sync.Mutex
	applies := 0
	service := newSpellingService(checker, true, false, nil,
		func(_ string, _ uint64, _ bool, _ []richtext.SpellingMark) {
			mu.Lock()
			applies++
			mu.Unlock()
		})
	t.Cleanup(service.Close)
	service.debounce = 5 * time.Millisecond
	service.Recheck("doc", "wrold", 1)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		count := applies
		mu.Unlock()
		if count == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	count := applies
	mu.Unlock()
	if count != 1 {
		t.Fatalf("first check applied %d times, want 1", count)
	}
	service.Recheck("doc", "wrold", 1)
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	count = applies
	mu.Unlock()
	if count != 1 {
		t.Fatalf("onMarks fired %d times for unchanged marks, want 1", count)
	}
}

func TestSpellingMaskingInlineCodeAndByteOffsets(t *testing.T) {
	t.Run("inline code backslash", func(t *testing.T) {
		source := "`C:\\` and wrold and `ok`\n"
		masked, _ := maskMarkdownSource(source)
		if len(masked) != len(source) {
			t.Fatalf("masked length = %d, want %d", len(masked), len(source))
		}
		if !strings.Contains(masked, "and wrold and") {
			t.Fatalf("inline code masked the prose: %q", masked)
		}
		marks := computeSpellingMarks(newMockSpellChecker(), source, false, nil)
		if len(marks) != 1 || marks[0].From != strings.Index(source, "wrold") {
			t.Fatalf("marks = %+v, want the prose wrold", marks)
		}
	})
	t.Run("CJK offsets", func(t *testing.T) {
		source := "说明\\中文 `代码` 和 wrold\n"
		masked, _ := maskMarkdownSource(source)
		if len(masked) != len(source) || !utf8.ValidString(masked) {
			t.Fatalf("masked CJK source is invalid or changed length: %q", masked)
		}
		marks := computeSpellingMarks(newMockSpellChecker(), source, false, nil)
		want := strings.Index(source, "wrold")
		if len(marks) != 1 || marks[0].From != want || marks[0].To != want+len("wrold") {
			t.Fatalf("marks = %+v, want byte offset %d", marks, want)
		}
	})
	t.Run("CRLF offsets", func(t *testing.T) {
		source := "Hello wrold\r\n\r\n```\r\nwrold\r\n```\r\n"
		masked, _ := maskMarkdownSource(source)
		if len(masked) != len(source) {
			t.Fatalf("masked length = %d, want %d", len(masked), len(source))
		}
		if strings.Count(masked, "\r\n") != strings.Count(source, "\r\n") {
			t.Fatalf("masked CRLF count = %d, want %d", strings.Count(masked, "\r\n"), strings.Count(source, "\r\n"))
		}
		marks := computeSpellingMarks(newMockSpellChecker(), source, false, nil)
		want := strings.Index(source, "wrold")
		if len(marks) != 1 || marks[0].From != want {
			t.Fatalf("marks = %+v, want byte offset %d", marks, want)
		}
	})
}

func TestSpellingMasksBrokenLinkCommentsAndMath(t *testing.T) {
	source := "[broken](\n\nwrold after\n<!--\nwrold hidden\n-->\n$$\nwrold = 1\n$$\nand $wrold$ then wrold\n"
	masked, _ := maskMarkdownSource(source)
	if len(masked) != len(source) {
		t.Fatalf("masked length = %d, want %d", len(masked), len(source))
	}
	if got := strings.Count(masked, "wrold"); got != 2 {
		t.Fatalf("masked source keeps %d wrold words, want the two prose ones: %q", got, masked)
	}
	if strings.Count(masked, "\n") != strings.Count(source, "\n") {
		t.Fatalf("masked newline count = %d, want %d", strings.Count(masked, "\n"), strings.Count(source, "\n"))
	}
	marks := computeSpellingMarks(newMockSpellChecker(), source, false, nil)
	if len(marks) != 2 {
		t.Fatalf("marks = %+v, want two prose issues", marks)
	}
}

func TestSpellingSourceSquigglesRepaintOnAsyncIgnoreAndClear(t *testing.T) {
	checker := newMockSpellChecker()
	app, host, tester, key := mountSpellApp(t, checker, true)
	app.spelling.Configure(false, false)
	md := setSpellFixture(t, host, key, "Hello wrold and teh\n")
	tester.Frame()
	session := md.SourceSession()
	if session == nil || !session.Active() {
		t.Fatal("source session missing")
	}
	var sourceEditor ui.Element
	win := host.ctrl.App().ActiveWindow()
	for _, id := range win.ActiveTab().Root.PaneIDs() {
		if leaf := win.ActiveTab().Leaf(id); leaf != nil && leaf.Mode == shell.PaneSource {
			sourceEditor = host.editors[id]
			break
		}
	}
	if !sourceEditor.Valid() {
		t.Fatal("source editor element missing")
	}
	if session.State.Theme == nil {
		t.Fatal("source editor theme missing")
	}
	target := session.State.Theme.Error
	before := spellingWordPixels(t, tester, sourceEditor, session, md.Doc.Source(), "wrold", target)

	app.spelling.Configure(true, false)
	app.spelling.Recheck(key, md.Doc.Source(), md.Doc.SourceVersion())
	waitSpell(t, tester, "source squiggles", func() bool {
		return len(app.spelling.Marks(key)) == 2 && len(session.State.Diagnostics()) == 2
	})
	tester.Frame()
	if got := spellingWordPixels(t, tester, sourceEditor, session, md.Doc.Source(), "wrold", target); got <= before {
		t.Fatalf("source spelling pixels after check = %d, want more than %d", got, before)
	}

	host.clearSpelling(key)
	tester.Frame()
	if got := spellingWordPixels(t, tester, sourceEditor, session, md.Doc.Source(), "wrold", target); got != before {
		t.Fatalf("source spelling pixels after clear = %d, want %d", got, before)
	}
	if got := session.State.Diagnostics(); len(got) != 0 {
		t.Fatalf("source diagnostics after clear = %+v, want none", got)
	}

	app.spelling.Recheck(key, md.Doc.Source(), md.Doc.SourceVersion())
	waitSpell(t, tester, "source squiggles after clear", func() bool { return len(session.State.Diagnostics()) == 2 })
	host.ignoreSpelling(key, "wrold")
	tester.Frame()
	if got := spellingWordPixels(t, tester, sourceEditor, session, md.Doc.Source(), "wrold", target); got != before {
		t.Fatalf("source spelling pixels after ignore = %d, want %d", got, before)
	}
	host.ignoreSpelling(key, "teh")
	tester.Frame()
	if got := session.State.Diagnostics(); len(got) != 0 {
		t.Fatalf("source diagnostics after ignore = %+v, want none", got)
	}
}

func countColor(img *image.RGBA, target style.Color, tolerance int) int {
	if img == nil {
		return 0
	}
	return countColorBounds(img, img.Bounds(), target, tolerance)
}

func countColorBounds(img *image.RGBA, bounds image.Rectangle, target style.Color, tolerance int) int {
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			at := img.RGBAAt(x, y)
			if abs(int(at.R)-int(target.R)) <= tolerance &&
				abs(int(at.G)-int(target.G)) <= tolerance &&
				abs(int(at.B)-int(target.B)) <= tolerance {
				count++
			}
		}
	}
	return count
}

func spellingWordPixels(t *testing.T, tester *ui.Tester, ed ui.Element, session *richtext.SourceModeSession,
	source, word string, target style.Color) int {
	t.Helper()
	at := strings.Index(source, word)
	if at < 0 {
		t.Fatalf("word %q missing from source", word)
	}
	rect, ok := session.State.Rect(at)
	if !ok {
		t.Fatalf("caret rect missing for %q", word)
	}
	x, y := ed.LocalToWindow(rect.X, rect.Y-2)
	area := ui.Rect{X: x, Y: y, W: 52, H: rect.H + 6}
	img := tester.Image()
	scale := float32(img.Bounds().Dx()) / 900
	bounds := image.Rect(int(area.X*scale), int(area.Y*scale),
		int((area.X+area.W)*scale), int((area.Y+area.H)*scale)).Intersect(img.Bounds())
	return countColorBounds(img, bounds, target, 8)
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func containsLabel(labels []string, want string) bool {
	for _, label := range labels {
		if label == want {
			return true
		}
	}
	return false
}
