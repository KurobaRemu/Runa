package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func cmdMod() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Cmd
	}
	return ui.Ctrl
}

// typeLinkTarget moves the caret into the empty destination Cmd+K leaves, so
// the text typed next is the URL rather than the label, since Cmd+K keeps the
// link label selected after insertion.
func typeLinkTarget(t *testing.T, s *shell) {
	t.Helper()
	at := strings.Index(s.doc.Source(), "](")
	if at < 0 {
		t.Fatalf("no link target in %q", s.doc.Source())
	}
	point := richtext.SourcePoint{Offset: at + 2, Affinity: richtext.BoundaryDownstream}
	s.doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
}

func TestShellZeroNormalizationSaveAndSourceModeToggle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.md")
	orig := "# Title\r\n\r\n*   loose item\r\n\r\nParagraph with **bold** and [link](https://example.com).\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newShell(path, "")
	if err := s.openFile(path); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(s.view, 900, 640)
	tt.Frame()

	mod := cmdMod()
	tt.Key(mod, ui.KeyS)
	tt.Frame()
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != orig {
		t.Fatalf("save without edit changed bytes:\ngot  %q\nwant %q", string(saved), orig)
	}

	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if !s.source.Active() {
		t.Fatal("Cmd+/ did not enter source mode")
	}
	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if s.source.Active() {
		t.Fatal("second Cmd+/ did not leave source mode")
	}
	if got := s.doc.Source(); got != orig {
		t.Fatalf("round-trip Cmd+/ changed source: %q", got)
	}
}

func TestShellShortcutsUndoRedoAndLinkClick(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	orig := "hello world\n\n[go](https://go.dev)\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newShell(path, orig)
	tt := ui.NewTester(s.view, 900, 640)
	tt.Frame()

	mod := cmdMod()
	s.doc.SetSelection(0, 5)
	tt.Frame()
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if got := s.doc.Source(); !strings.HasPrefix(got, "**hello** world") {
		t.Fatalf("Cmd+B produced %q", got)
	}

	s.doc.SetSelection(6, 11)
	tt.Frame()
	tt.Key(mod, ui.KeyI)
	tt.Frame()
	if got := s.doc.Source(); !strings.HasPrefix(got, "**hello** *world*") {
		t.Fatalf("Cmd+I produced %q", got)
	}

	tt.Key(mod, ui.KeyZ)
	tt.Frame()
	if got := s.doc.Source(); !strings.HasPrefix(got, "**hello** world") {
		t.Fatalf("Cmd+Z produced %q", got)
	}
	tt.Key(mod|ui.Shift, ui.KeyZ)
	tt.Frame()
	if got := s.doc.Source(); !strings.HasPrefix(got, "**hello** *world*") {
		t.Fatalf("Cmd+Shift+Z produced %q", got)
	}

	s.doc.SetSelection(6, 11)
	tt.Frame()
	tt.Key(mod, ui.KeyK)
	tt.Frame()
	// Typora's Cmd+K wraps the selected source bytes and leaves the markers
	// around them to their own element, so the link lands inside the italic
	// (record 2026-11-08, p0/selection/format/link: "alpha **bold** omega"
	// formats the selection to "alpha **[bold]()** omega").
	if got := s.doc.Source(); !strings.Contains(got, "*[world]()*") {
		t.Fatalf("Cmd+K produced %q", got)
	}

	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if !s.source.Active() {
		t.Fatal("expected source mode active")
	}
	tt.Key(mod, ui.KeyZ)
	tt.Frame()
	if got := s.doc.Source(); strings.Contains(got, "*[world]()*") {
		t.Fatalf("source mode Cmd+Z did not undo Cmd+K: %q", got)
	}
	tt.Key(mod, ui.KeySlash)
	tt.Frame()

	tt.Key(mod, ui.KeyS)
	tt.Frame()
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != s.doc.Source() {
		t.Fatalf("disk %q != doc %q", string(disk), s.doc.Source())
	}
}

func TestM0SixUserTasksWorkflow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.md")
	initial := strings.Join([]string{
		"# M0 Daily Note",
		"",
		"First paragraph.",
		"",
		"- item one",
		"- item two",
		"",
		"Visit Go.",
		"",
		"```go",
		"fmt.Println(1)",
		"```",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newShell(path, initial)
	tt := ui.NewTester(s.view, 960, 720)
	tt.Frame()
	mod := cmdMod()

	p1End := strings.Index(s.doc.Text().String(), "First paragraph.") + len("First paragraph.")
	s.doc.SetSelection(p1End, p1End)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Type("Continued paragraph.")
	tt.Frame()
	if !strings.Contains(s.doc.Source(), "First paragraph.\n\nContinued paragraph.") {
		t.Fatalf("Task 1 (continue paragraph) failed:\n%s", s.doc.Source())
	}

	item2End := strings.Index(s.doc.Text().String(), "item two") + len("item two")
	s.doc.SetSelection(item2End, item2End)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyTab)
	tt.Type("nested item")
	tt.Frame()
	if !strings.Contains(s.doc.Source(), "- item two\n  - nested item") {
		t.Fatalf("Task 2 (modify list structure) failed:\n%s", s.doc.Source())
	}

	goStart := strings.Index(s.doc.Text().String(), "Go")
	s.doc.SetSelection(goStart, goStart+2)
	tt.Frame()
	tt.Key(mod, ui.KeyK)
	tt.Frame()
	typeLinkTarget(t, s)
	tt.Frame()
	tt.Type("https://go.dev")
	tt.Frame()
	if !strings.Contains(s.doc.Source(), "Visit [Go](https://go.dev).") {
		t.Fatalf("Task 3 (add link) failed:\n%s", s.doc.Source())
	}

	codeEnd := strings.Index(s.doc.Text().String(), "fmt.Println(1)") + len("fmt.Println(1)")
	s.doc.SetSelection(codeEnd, codeEnd)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Type("fmt.Println(2)")
	tt.Key(mod, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(s.doc.Source(), "```go\nfmt.Println(1)\nfmt.Println(2)\n```") {
		t.Fatalf("Task 4 (edit code block) failed:\n%s", s.doc.Source())
	}

	tt.Type("这是一段中文长段输入，包含**粗体中文**与标点符号，测试源字节写回。")
	tt.Frame()
	if !strings.Contains(s.doc.Source(), "这是一段中文长段输入，包含**粗体中文**与标点符号，测试源字节写回。") {
		t.Fatalf("Task 5 (long Chinese paragraph) failed:\n%s", s.doc.Source())
	}

	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if !s.source.Active() {
		t.Fatal("Task 6 failed to enter source mode")
	}
	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if s.source.Active() {
		t.Fatal("Task 6 failed to leave source mode")
	}

	tt.Key(mod, ui.KeyS)
	tt.Frame()
	if err := s.doc.CheckSource(); err != nil {
		t.Fatalf("CheckSource after 6 tasks failed: %v", err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != s.doc.Source() {
		t.Fatalf("saved file mismatch")
	}
	if !strings.HasPrefix(string(saved), "# M0 Daily Note\n\nFirst paragraph.\n\nContinued paragraph.") {
		t.Fatalf("untouched heading mutated:\n%s", string(saved))
	}
}

func TestShellMenuToggleSourceModeBeforeModifiersRelease(t *testing.T) {
	orig := "- 第一项\n- 第二项\n  - 子项 A\n"
	s := newShell("", orig)
	tt := ui.NewTester(s.view, 900, 640)
	tt.Frame()
	mod := cmdMod()

	tt.HoldModifiers(mod)
	if err := s.toggleSourceMode(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !s.source.Active() {
		t.Fatal("expected source mode active")
	}
	tt.HoldModifiers(0)

	tt.HoldModifiers(mod)
	if err := s.toggleSourceMode(); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	if s.source.Active() {
		t.Fatal("expected source mode inactive after second toggle")
	}
	if got := s.doc.Source(); got != orig {
		t.Fatalf("source mutated after toggle:\ngot  %q\nwant %q", got, orig)
	}
}

func TestShellListEnterBeforeExistingNestedSubitem(t *testing.T) {
	orig := "- 第一项\n- 第二项\n  - 子项 A\n"

	s1 := newShell("", orig)
	tt1 := ui.NewTester(s1.view, 900, 640)
	tt1.Frame()
	end2 := len([]rune("第一项\n第二项"))
	s1.doc.SetSelection(end2, end2)
	tt1.Frame()
	tt1.Key(0, ui.KeyEnter)
	tt1.Type("新条目")
	tt1.Frame()
	wantSibling := "- 第一项\n- 第二项\n- 新条目\n  - 子项 A\n"
	if got := s1.doc.Source(); got != wantSibling {
		t.Fatalf("sibling insert before subitem:\ngot:\n%s\nwant:\n%s", got, wantSibling)
	}
	if err := s1.doc.CheckSource(); err != nil {
		t.Fatal(err)
	}

	s2 := newShell("", orig)
	tt2 := ui.NewTester(s2.view, 900, 640)
	tt2.Frame()
	s2.doc.SetSelection(end2, end2)
	tt2.Frame()
	tt2.Key(0, ui.KeyEnter)
	tt2.Key(0, ui.KeyTab)
	tt2.Type("新条目")
	tt2.Frame()
	wantNested := "- 第一项\n- 第二项\n  - 新条目\n  - 子项 A\n"
	if got := s2.doc.Source(); got != wantNested {
		t.Fatalf("nested subitem insert before existing subitem:\ngot:\n%s\nwant:\n%s", got, wantNested)
	}
	if err := s2.doc.CheckSource(); err != nil {
		t.Fatal(err)
	}
}

func TestShellCloseSavesEditedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.md")
	if err := os.WriteFile(path, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newShell(path, "one\n")
	if err := s.doc.PastePlain(3, 3, "x"); err != nil {
		t.Fatal(err)
	}
	e := &mygo.CloseEvent{}
	s.confirmClose(e)
	if e.DefaultPrevented() {
		t.Fatal("close was held")
	}
	if b, _ := os.ReadFile(path); string(b) != "onex\n" {
		t.Fatalf("disk %q", b)
	}
}
