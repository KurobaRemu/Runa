package uiapp

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/assets"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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
	recent := controller.RecentFiles()
	if len(recent) == 0 || recent[0] != newKey {
		t.Fatalf("recent files after rename = %v, want %q first", recent, newKey)
	}
	for _, item := range recent {
		if item == oldKey {
			t.Fatalf("recent files kept the old renamed path %q", oldKey)
		}
	}
}

func TestRecentFilesFollowTreeRenameAndTrash(t *testing.T) {
	controller := testController(t)
	root, trash := t.TempDir(), filepath.Join(t.TempDir(), "trash")
	for _, rel := range []string{"drafts/one.md", "drafts/two.md", "keep.md"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := workspace.NewTreeWithOptions(root, workspace.TreeOptions{TrashDir: trash})
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	controller.mu.Lock()
	controller.tree = tree
	controller.mu.Unlock()
	for _, rel := range []string{"drafts/one.md", "drafts/two.md", "keep.md"} {
		if err := controller.OpenPath(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	canonical := func(rel string) string {
		t.Helper()
		path, err := shell.CanonicalPath(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	check := func(want ...string) {
		t.Helper()
		got := controller.RecentFiles()
		if len(got) != len(want) {
			t.Fatalf("recent files = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("recent files = %v, want %v", got, want)
			}
		}
	}
	one, two, keep := canonical("drafts/one.md"), canonical("drafts/two.md"), canonical("keep.md")
	check(keep, two, one)

	if err := controller.RenameTreeEntry(tree, "drafts", "archive"); err != nil {
		t.Fatal(err)
	}
	check(keep, canonical("archive/two.md"), canonical("archive/one.md"))

	if err := controller.TrashTreeEntry(tree, "archive"); err != nil {
		t.Fatal(err)
	}
	check(keep)
	if err := controller.TrashTreeEntry(tree, "keep.md"); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestSaveAsExistingFileKeepsBothRecentEntries(t *testing.T) {
	controller := testController(t)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.md")
	if err := os.WriteFile(oldPath, []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(oldPath); err != nil {
		t.Fatal(err)
	}
	oldKey, err := shell.CanonicalPath(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, "copy.md")
	if err := controller.SaveActiveAs(newPath); err != nil {
		t.Fatal(err)
	}
	newKey, err := shell.CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("save-as removed the original file: %v", err)
	}
	got := controller.RecentFiles()
	if len(got) != 2 || got[0] != newKey || got[1] != oldKey {
		t.Fatalf("recent files after save-as = %v, want [%q %q]", got, newKey, oldKey)
	}
}

func TestRecentSiblingPrefixIsolation(t *testing.T) {
	controller := testController(t)
	root, trash := t.TempDir(), filepath.Join(t.TempDir(), "trash")
	for _, rel := range []string{"drafts/one.md", "drafts2/a.md"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := workspace.NewTreeWithOptions(root, workspace.TreeOptions{TrashDir: trash})
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"drafts/one.md", "drafts2/a.md"} {
		if err := controller.OpenPath(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	canonical := func(rel string) string {
		t.Helper()
		path, err := shell.CanonicalPath(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	sibling := canonical("drafts2/a.md")
	if err := controller.RenameTreeEntry(tree, "drafts", "archive"); err != nil {
		t.Fatal(err)
	}
	got := controller.RecentFiles()
	if len(got) != 2 || got[0] != sibling || got[1] != canonical("archive/one.md") {
		t.Fatalf("recent files after folder rename = %v, want [%q %q]", got, sibling, canonical("archive/one.md"))
	}
	if err := controller.TrashTreeEntry(tree, "archive"); err != nil {
		t.Fatal(err)
	}
	got = controller.RecentFiles()
	if len(got) != 1 || got[0] != sibling {
		t.Fatalf("recent files after trashing the renamed folder = %v, want [%q]", got, sibling)
	}
}

func TestRenameTreeEntryClosedFileAndDeduplicatesRecent(t *testing.T) {
	controller := testController(t)
	root, trash := t.TempDir(), filepath.Join(t.TempDir(), "trash")
	for _, rel := range []string{"closed.md", "stale.md", "open.md"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte("# "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := workspace.NewTreeWithOptions(root, workspace.TreeOptions{TrashDir: trash})
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	openAndClose := func(rel string) {
		t.Helper()
		if err := controller.OpenPath(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
		tab := controller.ActiveTab()
		if tab == nil {
			t.Fatal("opened file has no active tab")
		}
		controller.CloseTab(tab.ID)
	}
	canonical := func(rel string) string {
		t.Helper()
		path, err := shell.CanonicalPath(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}

	openAndClose("closed.md")
	if err := controller.RenameTreeEntry(tree, "closed.md", "moved.md"); err != nil {
		t.Fatal(err)
	}
	if tree.Node("moved.md") == nil || tree.Node("closed.md") != nil {
		t.Fatal("tree did not reflect the closed-file rename")
	}
	got := controller.RecentFiles()
	if len(got) != 1 || got[0] != canonical("moved.md") {
		t.Fatalf("recent files after closed-file rename = %v, want [%q]", got, canonical("moved.md"))
	}

	openAndClose("stale.md")
	stalePath := filepath.Join(root, "stale.md")
	if err := os.Remove(stalePath); err != nil {
		t.Fatal(err)
	}
	if err := controller.RenameTreeEntry(tree, "moved.md", "stale.md"); err != nil {
		t.Fatal(err)
	}
	got = controller.RecentFiles()
	if len(got) != 1 || got[0] != canonical("stale.md") {
		t.Fatalf("recent files after renaming onto a stale recent path = %v, want [%q]", got, canonical("stale.md"))
	}

	if err := controller.OpenPath(filepath.Join(root, "open.md")); err != nil {
		t.Fatal(err)
	}
	openKey := canonical("open.md")
	doc := controller.Document(openKey)
	if doc == nil {
		t.Fatal("open file has no document")
	}
	changes := 0
	unsubscribe := controller.Subscribe(func() { changes++ })
	defer unsubscribe()
	if err := controller.RenameTreeEntry(tree, "open.md", "opened.md"); err != nil {
		t.Fatal(err)
	}
	if changes == 0 {
		t.Fatal("renaming an open file did not notify subscribers")
	}
	openedKey := canonical("opened.md")
	if controller.Document(openKey) != nil || controller.Document(openedKey) != doc {
		t.Fatal("open document was not migrated to the renamed file")
	}
	if controller.ActiveKey() != openedKey {
		t.Fatalf("active key after renaming an open file = %q, want %q", controller.ActiveKey(), openedKey)
	}
	got = controller.RecentFiles()
	if len(got) != 2 || got[0] != openedKey || got[1] != canonical("stale.md") {
		t.Fatalf("recent files after renaming an open file = %v, want [%q %q]", got, openedKey, canonical("stale.md"))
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

func controllerTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(20 + x*20), G: 90, B: uint8(200 - y*10), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDraftImageStagingAndSaveAsMigration(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	result, err := assets.SaveBytes("", key, controller.stateDir, controller.Config().ImageAssetPolicy,
		controllerTestPNG(t, 4, 3), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	source := "# Draft\n\n![](" + result.MarkdownPath + ")\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	controller.SplitDual()
	session, err := controller.EnsureSource(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.BindSource(key, nil); err != nil {
		t.Fatal(err)
	}
	session.State.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	target := filepath.Join(t.TempDir(), "saved.md")
	if err := controller.SaveActiveAs(target); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "draft-assets") {
		t.Fatalf("saved Markdown still points into draft staging:\n%s", saved)
	}
	if !strings.Contains(string(saved), "![](assets/") {
		t.Fatalf("saved Markdown lacks a migrated link:\n%s", saved)
	}
	newKey := controller.ActiveKey()
	if newKey == key || newKey == "" {
		t.Fatalf("save-as key = %q, old = %q", newKey, key)
	}
	migrated := filepath.Join(filepath.Dir(target), "assets", filepath.Base(result.Path))
	if _, err := os.Stat(migrated); err != nil {
		t.Fatalf("migrated picture: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(result.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("draft staging folder survived save-as: %v", err)
	}
	if got, want := session.Buffer.String(), md.Doc.Source(); got != want {
		t.Fatalf("Source Mode buffer after save-as = %q, want %q", got, want)
	} else if strings.Contains(got, "draft-assets") || !strings.Contains(got, "assets/") {
		t.Fatalf("Source Mode buffer kept a staging link after save-as:\n%s", got)
	}
	imageSource := controller.ImageSource(newKey)
	if imageSource == nil {
		t.Fatal("saved document has no image source")
	}
	url := "assets/" + filepath.Base(result.Path)
	deadline := time.Now().Add(3 * time.Second)
	for {
		imageResult := imageSource.LoadImage(richtext.ImageRequest{URL: url}, nil)
		switch imageResult.Status {
		case richtext.ImageReady:
			if imageResult.Width != 4 || imageResult.Height != 3 {
				t.Fatalf("loaded picture size = %dx%d", imageResult.Width, imageResult.Height)
			}
			return
		case richtext.ImageFailed:
			t.Fatalf("saved picture failed to load: %v", imageResult.Err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("saved picture did not load: %v", imageResult.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFileDropInsertsImageAndOpensMarkdown(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	otherPath := filepath.Join(dir, "other.md")
	imagePath := filepath.Join(dir, "picked.png")
	if err := os.WriteFile(docPath, []byte("# Doc\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherPath, []byte("# Other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, controllerTestPNG(t, 5, 4), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _, tester := mountRenderedApp(t, 1200, 800, func(t *testing.T, controller *Controller) {
		if err := controller.OpenFolder(dir); err != nil {
			t.Fatal(err)
		}
		if err := controller.OpenPath(docPath); err != nil {
			t.Fatal(err)
		}
	})
	tester.Frame()
	if !tester.DropFiles(ui.Point{X: 600, Y: 300}, imagePath, otherPath) {
		t.Fatal("the window did not take the file drop")
	}
	tester.Frame()
	docKey, err := shell.CanonicalPath(docPath)
	if err != nil {
		t.Fatal(err)
	}
	md := app.ctrl.Document(docKey)
	if md == nil {
		t.Fatal("dropped picture lost its document")
	}
	source := md.Doc.Source()
	if !strings.Contains(source, "![](assets/") {
		t.Fatalf("dropped picture was not inserted:\n%s", source)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("asset folder has %d entries, want 1", len(entries))
	}
	otherKey, err := shell.CanonicalPath(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	if app.ctrl.Document(otherKey) == nil {
		t.Fatal("dropped Markdown did not open")
	}
}

func TestImagePasteUndoIsSingleStep(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	const before = "# Undo\n\ntext\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), before); err != nil {
		t.Fatal(err)
	}
	caret := len(before)
	point := richtext.SourcePoint{Offset: caret, Affinity: richtext.BoundaryDownstream}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})

	controller.clipboard = &fakeClipboard{
		formats: []transfer.Format{transfer.PNG},
		image:   controllerTestPNG(t, 4, 3),
	}
	if !controller.HandleImagePasteKey(key, shell.PaneWYSIWYG, ui.KeyV, ui.Cmd) {
		t.Fatal("picture paste was not handled")
	}
	if got := md.Doc.Source(); !strings.Contains(got, "![](") {
		t.Fatalf("picture paste did not insert Markdown:\n%s", got)
	}
	md.Doc.Undo()
	if got := md.Doc.Source(); got != before {
		t.Fatalf("one undo did not remove the whole picture paste: %q", got)
	}
}

func TestDualModeWysiwygPasteUsesRichCaret(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	const before = "# Dual\n\nleft right\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), before); err != nil {
		t.Fatal(err)
	}
	controller.SplitDual()
	session, err := controller.EnsureSource(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.BindSource(key, nil); err != nil {
		t.Fatal(err)
	}
	session.State.SetSelections(editor.Selection{Anchor: 0, Head: 0})

	win := controller.App().ActiveWindow()
	if win == nil || win.ActiveTab() == nil {
		t.Fatal("dual-mode window missing")
	}
	tab := win.ActiveTab()
	richPane := ""
	for _, paneID := range tab.Root.PaneIDs() {
		if leaf := tab.Leaf(paneID); leaf != nil && leaf.Mode == shell.PaneWYSIWYG {
			richPane = leaf.PaneID
			break
		}
	}
	if richPane == "" {
		t.Fatal("dual mode has no WYSIWYG pane")
	}
	if err := controller.App().FocusPane(win.ID, tab.ID, richPane); err != nil {
		t.Fatal(err)
	}
	caret := strings.Index(before, "right")
	point := richtext.SourcePoint{Offset: caret, Affinity: richtext.BoundaryDownstream}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})

	docKey, mode := controller.activePane()
	if docKey != key || mode != shell.PaneWYSIWYG {
		t.Fatalf("active pane = %q %v, want the WYSIWYG half", docKey, mode)
	}
	controller.clipboard = &fakeClipboard{
		formats: []transfer.Format{transfer.PNG},
		image:   controllerTestPNG(t, 3, 2),
	}
	if !controller.HandleImagePasteKey(docKey, mode, ui.KeyV, ui.Cmd) {
		t.Fatal("picture paste was not handled")
	}
	after := md.Doc.Source()
	inserted := strings.Index(after, "![](")
	if inserted != caret {
		t.Fatalf("picture inserted at %d, want the WYSIWYG caret %d:\n%s", inserted, caret, after)
	}
	if got := session.Buffer.String(); got != after {
		t.Fatalf("Source Mode buffer did not follow the WYSIWYG paste:\n%s", got)
	}
}

func TestImageSourcePrunedOnTabClose(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	source := controller.ImageSource(key)
	if source == nil {
		t.Fatal("active draft has no image source")
	}
	tab := controller.ActiveTab()
	if tab == nil {
		t.Fatal("active tab missing")
	}
	controller.CloseTab(tab.ID)
	controller.mu.Lock()
	_, cached := controller.images[key]
	controller.mu.Unlock()
	if cached {
		t.Fatalf("image source for closed tab %q survived pruning", key)
	}
	result := source.LoadImage(richtext.ImageRequest{URL: "closed.png"}, nil)
	if result.Status != richtext.ImageFailed || result.Err == nil ||
		!strings.Contains(result.Err.Error(), "closed") {
		t.Fatalf("pruned image source is still open: %+v", result)
	}
}

func TestDocumentImageSourceDecodesEscapedLocalPath(t *testing.T) {
	dir := t.TempDir()
	const name = "图表 with space.png"
	if err := os.WriteFile(filepath.Join(dir, name), controllerTestPNG(t, 7, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	source := newDocumentImageSource(dir, nil, nil)
	t.Cleanup(func() { _ = source.Close() })
	deadline := time.Now().Add(3 * time.Second)
	for {
		result := source.LoadImage(richtext.ImageRequest{URL: url.PathEscape(name)}, nil)
		switch result.Status {
		case richtext.ImageReady:
			if result.Width != 7 || result.Height != 3 {
				t.Fatalf("escaped local picture size = %dx%d", result.Width, result.Height)
			}
			return
		case richtext.ImageFailed:
			t.Fatalf("escaped local picture failed to load: %v", result.Err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("escaped local picture did not load: %v", result.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSaveAsRejectsOpenTargetBeforeStaging(t *testing.T) {
	controller := testController(t)
	target := filepath.Join(t.TempDir(), "existing.md")
	const original = "# Existing\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := controller.OpenPath(target); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.NewTab(); err != nil {
		t.Fatal(err)
	}
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	result, err := assets.SaveBytes("", key, controller.stateDir, controller.Config().ImageAssetPolicy,
		controllerTestPNG(t, 2, 2), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	source := "![](" + result.MarkdownPath + ")\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	if err := controller.SaveActiveAs(target); !errors.Is(err, shell.ErrDocExists) {
		t.Fatalf("save-as over an open document = %v, want ErrDocExists", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != original {
		t.Fatalf("conflicting target changed to %q, %v", data, err)
	}
	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("conflicting save moved the draft picture: %v", err)
	}
	if !md.Draft() {
		t.Fatal("conflicting save turned the draft into a saved document")
	}
}

func TestFailedSaveAsRestoresDraftImageSource(t *testing.T) {
	controller := testController(t)
	key := controller.ActiveKey()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	result, err := assets.SaveBytes("", key, controller.stateDir, controller.Config().ImageAssetPolicy,
		controllerTestPNG(t, 2, 2), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	source := "# Draft\n\n![](" + result.MarkdownPath + ")\n"
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
		t.Fatal(err)
	}
	controller.MarkEdited(key)
	controller.SplitDual()
	session, err := controller.EnsureSource(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.BindSource(key, nil); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "unwritable-target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := controller.SaveActiveAs(target); err == nil {
		t.Fatal("save-as over an existing directory unexpectedly succeeded")
	}
	if !md.Draft() || controller.ActiveKey() != key {
		t.Fatalf("failed save-as committed the draft: draft=%t key=%q", md.Draft(), controller.ActiveKey())
	}
	if got := md.Doc.Source(); got != source {
		t.Fatalf("failed save-as did not restore the draft source:\n%s", got)
	}
	if got := session.Buffer.String(); got != source {
		t.Fatalf("failed save-as did not restore Source Mode:\n%s", got)
	}
	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("failed save-as lost the staged picture: %v", err)
	}
	targetCopy := filepath.Join(filepath.Dir(target), "assets", filepath.Base(result.Path))
	if _, err := os.Stat(targetCopy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed save-as left a copied picture behind: %v", err)
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		t.Fatalf("failed save-as changed the conflicting directory: %v, %v", info, err)
	}
	valid := filepath.Join(filepath.Dir(target), "valid.md")
	if err := controller.SaveActiveAs(valid); err != nil {
		t.Fatalf("retry save-as: %v", err)
	}
	saved, err := os.ReadFile(valid)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "draft-assets") || !strings.Contains(string(saved), "![](assets/") {
		t.Fatalf("retry did not migrate the draft image:\n%s", saved)
	}
	migrated := filepath.Join(filepath.Dir(valid), "assets", filepath.Base(result.Path))
	if _, err := os.Stat(migrated); err != nil {
		t.Fatalf("retry migration: %v", err)
	}
	canonical, err := shell.CanonicalPath(valid)
	if err != nil {
		t.Fatal(err)
	}
	if md.Draft() || controller.ActiveKey() != canonical {
		t.Fatalf("retry did not commit the draft: draft=%t key=%q", md.Draft(), controller.ActiveKey())
	}
}

type fakeClipboard struct {
	formats    []transfer.Format
	image      []byte
	imageReads int
}

func (f *fakeClipboard) Formats() []transfer.Format { return f.formats }

func (f *fakeClipboard) ReadFormat(format transfer.Format) ([]byte, error) {
	if format == transfer.PNG {
		f.imageReads++
		if f.image != nil {
			return f.image, nil
		}
	}
	return nil, transfer.ErrFormat
}

func TestPasteImageGuardRespectsTextPriority(t *testing.T) {
	app, _, tester := mountRenderedApp(t, 1200, 800, nil)
	controller := app.ctrl
	tester.Frame()
	if err := tester.Focus("Typography & Writing"); err != nil {
		t.Fatal(err)
	}
	data := controllerTestPNG(t, 6, 4)
	imageOnly := &fakeClipboard{formats: []transfer.Format{transfer.PNG}, image: data}
	controller.clipboard = imageOnly
	key := controller.ActiveKey()
	tester.Key(ui.Cmd, ui.KeyV)
	tester.Frame()
	md := controller.Document(key)
	if md == nil {
		t.Fatal("active draft missing")
	}
	source := md.Doc.Source()
	if !strings.Contains(source, "![](") {
		t.Fatalf("picture paste did not insert Markdown:\n%s", source)
	}
	if imageOnly.imageReads != 1 {
		t.Fatalf("clipboard picture reads = %d, want 1", imageOnly.imageReads)
	}
	if count := countDraftAssets(t, controller.stateDir); count == 0 {
		t.Fatal("pasted picture was not staged under draft-assets")
	}

	if _, err := controller.NewTab(); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Focus("Typography & Writing"); err != nil {
		t.Fatal(err)
	}
	withText := &fakeClipboard{formats: []transfer.Format{transfer.PNG, transfer.Text}, image: data}
	controller.clipboard = withText
	tester.SetClipboard("hello from text")
	textKey := controller.ActiveKey()
	tester.Key(ui.Cmd, ui.KeyV)
	tester.Frame()
	textDoc := controller.Document(textKey)
	if textDoc == nil {
		t.Fatal("text-priority draft missing")
	}
	textSource := textDoc.Doc.Source()
	if !strings.Contains(textSource, "hello from text") {
		t.Fatalf("native text paste did not run:\n%s", textSource)
	}
	if strings.Contains(textSource, "![](") {
		t.Fatalf("image paste took priority over text:\n%s", textSource)
	}
	if withText.imageReads != 0 {
		t.Fatalf("clipboard picture read %d times despite text", withText.imageReads)
	}
}

func countDraftAssets(t *testing.T, stateDir string) int {
	t.Helper()
	count := 0
	root := filepath.Join(stateDir, "draft-assets")
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	}); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return count
}
