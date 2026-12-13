package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/ui/richtext"
)

func testController(t *testing.T) *Controller {
	t.Helper()
	controller, err := NewController(Options{StateDir: t.TempDir(), Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	return controller
}

func TestDualPaneLiveSyncController(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	if key == "" {
		t.Fatal("no active draft key")
	}
	controller.SplitDual()
	if _, err := controller.EnsureSource(key); err != nil {
		t.Fatal(err)
	}
	if err := controller.BindSource(key, nil); err != nil {
		t.Fatal(err)
	}
	doc := controller.Document(key)
	if doc == nil {
		t.Fatal("active document missing")
	}
	source := doc.SourceSession()

	source.Buffer.Set("source line\n")
	if got := doc.Doc.Source(); got != "source line\n" {
		t.Fatalf("source edit did not reach rich document: %q", got)
	}

	rich := doc.Doc.Source() + "rich line\n"
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), rich); err != nil {
		t.Fatal(err)
	}
	controller.RichChanged(key)
	if got := source.Buffer.String(); got != rich {
		t.Fatalf("rich edit did not reach source pane: %q", got)
	}

	doc.Doc.Undo()
	controller.RichChanged(key)
	if got := source.Buffer.String(); got != "source line\n" {
		t.Fatalf("rich undo did not sync back: %q", got)
	}

	doc.Doc.Redo()
	controller.RichChanged(key)
	if got := source.Buffer.String(); got != rich {
		t.Fatalf("rich redo did not sync back: %q", got)
	}

	second := rich + "second source line\n"
	source.Buffer.Set(second)
	if got := doc.Doc.Source(); got != second {
		t.Fatalf("second source edit did not reach rich document: %q", got)
	}
	if !source.Buffer.Undo() {
		t.Fatal("source undo reported no step")
	}
	if got := doc.Doc.Source(); got != rich {
		t.Fatalf("source undo did not sync back: %q", got)
	}
}

func TestHotExitCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	controller, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	key := controller.ActiveKey()
	doc := controller.Document(key)
	if doc == nil {
		t.Fatal("active draft missing")
	}
	const want = "# Draft\n\nunsaved text\n"
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), want); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}

	restored, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close() }()
	win := restored.App().ActiveWindow()
	if win == nil || len(win.Tabs) != 1 {
		t.Fatalf("restored tabs = %d, want 1", len(win.Tabs))
	}
	if got := restored.ActiveKey(); got != key {
		t.Fatalf("restored key = %q, want %q", got, key)
	}
	recovered := restored.Document(key)
	if recovered == nil {
		t.Fatal("restored draft missing")
	}
	if got := recovered.Doc.Source(); got != want {
		t.Fatalf("restored content = %q, want %q", got, want)
	}
	if !recovered.Dirty() {
		t.Fatal("restored unsaved draft is not dirty")
	}
}

func TestExternalReloadAndDeleteHandling(t *testing.T) {
	controller := testController(t)
	file := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(file, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(file); err != nil {
		t.Fatal(err)
	}
	key := controller.ActiveKey()
	doc := controller.Document(key)
	if doc == nil {
		t.Fatal("opened document missing")
	}

	if err := os.WriteFile(file, []byte("new from disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !controller.CheckExternal() {
		t.Fatal("external rewrite was not detected")
	}
	if got := doc.Doc.Source(); got != "new from disk\n" {
		t.Fatalf("reloaded source = %q", got)
	}
	if doc.Dirty() {
		t.Fatal("external reload falsely marked the clean document dirty")
	}
	if controller.Notice() != i18n.StatusExternallyUpdated {
		t.Fatalf("reload notice = %q", controller.Notice())
	}

	const rescue = "dirty rescue text\n"
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), rescue); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if !controller.CheckExternal() {
		t.Fatal("external delete was not detected")
	}
	if !doc.ExternallyDeleted() || !doc.Dirty() {
		t.Fatalf("deleted doc state: deleted=%v dirty=%v", doc.ExternallyDeleted(), doc.Dirty())
	}
	if got := doc.Doc.Source(); got != rescue {
		t.Fatalf("deleted doc lost content: %q", got)
	}
	saveAs := func(string) (string, error) { return "", errors.New("save-as must not run") }
	if err := controller.SaveActive(saveAs); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != rescue {
		t.Fatalf("rescued file = %q, want %q", data, rescue)
	}
	if doc.ExternallyDeleted() || doc.Dirty() {
		t.Fatal("rescue save did not clear deleted/dirty state")
	}
}

func TestSavedRecoveredDraftDoesNotResurrect(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(file, []byte("disk version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	if err := first.OpenPath(file); err != nil {
		t.Fatal(err)
	}
	key := first.ActiveKey()
	doc := first.Document(key)
	if doc == nil {
		t.Fatal("opened document missing")
	}
	const recovered = "recovered draft body\n"
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), recovered); err != nil {
		t.Fatal(err)
	}
	first.MarkEdited(key)
	if err := first.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	restored := second.Document(key)
	if restored == nil || restored.Doc.Source() != recovered {
		t.Fatal("hot-exit draft was not restored")
	}
	if err := second.SaveActive(func(string) (string, error) { return "", errors.New("unexpected save-as") }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("fresh disk after save\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second.CloseTab(second.ActiveTab().ID)
	if err := second.OpenPath(file); err != nil {
		t.Fatal(err)
	}
	reopened := second.Document(second.ActiveKey())
	if reopened == nil {
		t.Fatal("reopened document missing")
	}
	if got := reopened.Doc.Source(); got != "fresh disk after save\n" {
		t.Fatalf("reopened source = %q, want the saved disk content", got)
	}
}

func TestSaveAsRebindsObserverAndClosePrunes(t *testing.T) {
	controller := testController(t)
	oldKey := controller.ActiveKey()
	controller.SplitDual()
	if err := controller.BindSource(oldKey, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "renamed.md")
	if err := controller.SaveActiveAs(path); err != nil {
		t.Fatal(err)
	}
	newKey := controller.ActiveKey()
	if newKey == oldKey || newKey == "" {
		t.Fatalf("save-as key = %q, old = %q", newKey, oldKey)
	}
	if _, ok := controller.observers[oldKey]; ok {
		t.Fatal("old observer survived save-as")
	}
	if _, ok := controller.observers[newKey]; !ok {
		t.Fatal("new observer was not bound under the saved-as key")
	}
	controller.CloseTab(controller.ActiveTab().ID)
	if len(controller.observers) != 0 {
		t.Fatalf("observers after closing the last tab = %d", len(controller.observers))
	}
}

func TestMultiWindowControllerWrappers(t *testing.T) {
	controller := testController(t)
	second, err := controller.NewWindow()
	if err != nil {
		t.Fatal(err)
	}
	if second == nil || len(second.Tabs) != 1 || len(controller.App().Snapshot()) != 2 {
		t.Fatal("new window did not get its own draft tab")
	}
	third, err := controller.MoveTabToNewWindow(second.ID, second.ActiveTab().ID)
	if err != nil || third == nil {
		t.Fatal(err)
	}
	if windows := controller.App().Snapshot(); len(windows) != 2 {
		t.Fatalf("windows after moving the only tab = %d, want 2", len(windows))
	}
	merged, err := controller.MergeAllWindows()
	if err != nil || merged == nil {
		t.Fatal(err)
	}
	if windows := controller.App().Snapshot(); len(windows) != 1 {
		t.Fatalf("windows after merge = %d, want 1", len(windows))
	}
	if len(merged.Tabs) != 2 {
		t.Fatalf("merged tabs = %d, want 2", len(merged.Tabs))
	}
}

func TestOpenFolderCreatesWindowWhenZeroWindows(t *testing.T) {
	controller := testController(t)
	for _, win := range controller.Snapshot() {
		if err := controller.CloseWindow(win.ID); err != nil {
			t.Fatal(err)
		}
	}
	if windows := controller.Snapshot(); len(windows) != 0 {
		t.Fatalf("windows before opening the folder = %d, want 0", len(windows))
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenFolder(dir); err != nil {
		t.Fatal(err)
	}
	windows := controller.Snapshot()
	if len(windows) != 1 {
		t.Fatalf("windows after opening the folder = %d, want 1", len(windows))
	}
	win := windows[0]
	if !win.Sidebar.Visible {
		t.Fatal("window opened without the default sidebar")
	}
	if tab := win.ActiveTab(); tab == nil || !tab.Hydrated {
		t.Fatal("window has no active hydrated tab")
	}
	tree := controller.Tree()
	if tree == nil {
		t.Fatal("folder tree not populated")
	}
	wantRoot, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := tree.Root(); got != wantRoot {
		t.Fatalf("tree root = %q, want %q", got, wantRoot)
	}
}

func TestFlushPrunesClosedDirtyDraft(t *testing.T) {
	dir := t.TempDir()
	controller, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	closedKey := controller.ActiveKey()
	doc := controller.Document(closedKey)
	if doc == nil {
		t.Fatal("active draft missing")
	}
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), "closed dirty draft\n"); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(closedKey)
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.drafts.Load(closedKey); err != nil {
		t.Fatalf("draft was not saved before close: %v", err)
	}
	controller.CloseTab(controller.ActiveTab().ID)
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close() }()
	for _, win := range restored.Snapshot() {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				if key == closedKey {
					t.Fatalf("closed draft %q resurrected", key)
				}
			}
		}
	}
	if _, err := restored.drafts.Load(closedKey); err == nil {
		t.Fatal("closed draft file survived Flush")
	}
}

func TestActivateHydratedTabKeepsLiveCaret(t *testing.T) {
	controller := testController(t)
	first := controller.ActiveTab()
	key := controller.ActiveKey()
	doc := controller.Document(key)
	if first == nil || doc == nil {
		t.Fatal("active tab missing")
	}
	if err := doc.Doc.ReplaceSource(0, len(doc.Doc.Source()), "alpha beta gamma\n"); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	doc.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: richtext.SourcePoint{Offset: 2}, Caret: richtext.SourcePoint{Offset: 2}})
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	doc.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: richtext.SourcePoint{Offset: 9}, Caret: richtext.SourcePoint{Offset: 9}})
	window := controller.App().ActiveWindow()
	if window == nil {
		t.Fatal("no active window")
	}
	if _, err := controller.NewTab(); err != nil {
		t.Fatal(err)
	}
	controller.ActivateTabIn(window.ID, first.ID)
	if got := doc.Doc.SourceSelection().Caret.Offset; got != 9 {
		t.Fatalf("caret = %d, want live offset 9", got)
	}
}

func TestSessionRestoreHydratesEveryWindow(t *testing.T) {
	dir := t.TempDir()
	controller, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	first := controller.App().ActiveWindow()
	if first == nil {
		t.Fatal("first window missing")
	}
	if _, err := controller.NewWindow(); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.NewWindow(); err != nil {
		t.Fatal(err)
	}
	if err := controller.App().SetActiveWindow(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := NewController(Options{StateDir: dir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close() }()
	windows := restored.Snapshot()
	if len(windows) != 3 {
		t.Fatalf("restored windows = %d, want 3", len(windows))
	}
	for _, win := range windows {
		tab := win.ActiveTab()
		if tab == nil || !tab.Hydrated {
			t.Fatalf("window %s active tab not hydrated", win.ID)
		}
		for _, key := range tab.DocKeys() {
			if restored.Document(key) == nil {
				t.Fatalf("window %s document %q not loaded", win.ID, key)
			}
		}
	}
	if got := restored.App().ActiveWindowID(); got != first.ID {
		t.Fatalf("active window = %q, want %q", got, first.ID)
	}
}

func TestSessionPersistsAfterOpenWithoutEdit(t *testing.T) {
	stateDir := t.TempDir()
	docsDir := t.TempDir()
	hello := filepath.Join(docsDir, "hello.md")
	cjk := filepath.Join(docsDir, "笔记.md")
	if err := os.WriteFile(hello, []byte("# Hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cjk, []byte("# 笔记\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c1, err := NewController(Options{StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c1.Close() })
	if err := c1.OpenPath(hello); err != nil {
		t.Fatal(err)
	}
	if err := c1.OpenPath(cjk); err != nil {
		t.Fatal(err)
	}
	helloKey, err := shell.CanonicalPath(hello)
	if err != nil {
		t.Fatal(err)
	}
	cjkKey, err := shell.CanonicalPath(cjk)
	if err != nil {
		t.Fatal(err)
	}
	if got := c1.ActiveKey(); got != cjkKey {
		t.Fatalf("active key after open = %q, want %q", got, cjkKey)
	}

	sessionPath := filepath.Join(stateDir, "session.json")
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(sessionPath)
		if err == nil && strings.Contains(string(data), helloKey) && strings.Contains(string(data), cjkKey) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("debounced session.json did not persist both opened tabs: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	c2, err := NewController(Options{StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c2.Close() })

	windows := c2.Snapshot()
	if len(windows) != 1 {
		t.Fatalf("restored windows = %d, want 1", len(windows))
	}
	if len(windows[0].Tabs) != 2 {
		t.Fatalf("restored tabs = %d, want 2", len(windows[0].Tabs))
	}
	gotKeys := map[string]bool{}
	for _, tab := range windows[0].Tabs {
		for _, key := range tab.DocKeys() {
			gotKeys[key] = true
		}
	}
	if !gotKeys[helloKey] || !gotKeys[cjkKey] {
		t.Fatalf("restored documents = %v, want %q and %q", gotKeys, helloKey, cjkKey)
	}
	if got := c2.ActiveKey(); got != cjkKey {
		t.Fatalf("restored active key = %q, want %q", got, cjkKey)
	}
}

func TestRenameSavedFileOnDisk(t *testing.T) {
	controller := testController(t)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "note.md")
	const body = "# Note\n\nsaved body\n"
	if err := os.WriteFile(oldPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(oldPath); err != nil {
		t.Fatal(err)
	}
	tree := controller.Tree()
	if tree == nil || tree.Node("note.md") == nil {
		t.Fatal("file tree did not load the original filename")
	}
	oldKey, err := shell.CanonicalPath(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	doc := controller.Document(oldKey)
	if doc == nil {
		t.Fatal("opened document missing")
	}

	if err := controller.RenameSavedFile(oldKey, "renamed"); err != nil {
		t.Fatalf("RenameSavedFile: %v", err)
	}
	newPath := filepath.Join(dir, "renamed.md")
	newKey, err := shell.CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old path still exists: %v", err)
	}
	data, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatalf("renamed file: %v", err)
	}
	if string(data) != body {
		t.Fatalf("renamed content = %q, want %q", data, body)
	}
	if controller.Document(oldKey) != nil {
		t.Fatal("old document key still maps a document")
	}
	migrated := controller.Document(newKey)
	if migrated == nil || migrated != doc {
		t.Fatal("document was not migrated to the renamed key")
	}
	if migrated.Path != newKey {
		t.Fatalf("migrated path = %q, want %q", migrated.Path, newKey)
	}
	if tree := controller.Tree(); tree == nil || tree.Node("renamed.md") == nil || tree.Node("note.md") != nil {
		t.Fatalf("file tree did not refresh to renamed.md: %+v", tree)
	}
	if got := migrated.Doc.Source(); got != body {
		t.Fatalf("migrated source = %q, want %q", got, body)
	}
	tab := controller.App().ActiveWindow().ActiveTab()
	if tab == nil || tab.FocusedLeaf() == nil || tab.FocusedLeaf().DocKey != newKey {
		t.Fatal("tab was not migrated to the renamed key")
	}
}

func TestGitStatusParsing(t *testing.T) {
	const output = " M modified.md\n" +
		"A  added.md\n" +
		"?? untracked.md\n" +
		"R  old.md -> renamed.md\n" +
		" M 文档/笔记.md\n"
	got := parseGitStatus(output)
	want := map[string]workspace.GitStatus{
		"modified.md":  workspace.GitModified,
		"added.md":     workspace.GitAdded,
		"untracked.md": workspace.GitUntracked,
		"renamed.md":   workspace.GitModified,
		"文档/笔记.md":     workspace.GitModified,
	}
	for file, status := range want {
		if got[file] != status {
			t.Errorf("status[%q] = %v, want %v", file, got[file], status)
		}
	}
	if len(got) != len(want) {
		t.Errorf("parsed %d entries, want %d: %v", len(got), len(want), got)
	}
}
