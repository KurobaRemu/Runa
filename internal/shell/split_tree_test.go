package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func testApp(t *testing.T) *AppState {
	t.Helper()
	pool := NewDocumentPool()
	pool.SetLoader(func(key string) (*richtext.Document, error) {
		return richtext.NewMarkdownDocument("# " + key), nil
	})
	return NewAppState(pool, nil)
}

func TestSplitTreeSplitCloseAndCollapse(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "doc-a")
	if err != nil {
		t.Fatalf("NewTab: %v", err)
	}
	first := tab.FocusedPaneID
	second, err := app.SplitPane(win.ID, tab.ID, first, SplitHorizontal, tab.Root.DocKey, PaneSource)
	if err != nil {
		t.Fatalf("SplitPane: %v", err)
	}
	if !tab.Root.IsBranch() || tab.Root.Axis != SplitHorizontal {
		t.Fatalf("root is not a horizontal branch: %+v", tab.Root)
	}
	if tab.Root.Ratio != 0.5 {
		t.Fatalf("split ratio = %v, want 0.5", tab.Root.Ratio)
	}
	if leaf := tab.Leaf(second); leaf == nil || leaf.Mode != PaneSource || leaf.DocKey != "doc-a" {
		t.Fatalf("new pane = %+v, want source doc-a", leaf)
	}
	if got := tab.FocusedPaneID; got != second {
		t.Fatalf("focus = %s, want new pane %s", got, second)
	}

	if err := app.FocusPane(win.ID, tab.ID, first); err != nil {
		t.Fatalf("FocusPane: %v", err)
	}
	third, err := app.SplitPane(win.ID, tab.ID, first, SplitVertical, "doc-b", PaneWYSIWYG)
	if err != nil {
		t.Fatalf("SplitPane down: %v", err)
	}
	if err := app.FocusPane(win.ID, tab.ID, first); err != nil {
		t.Fatal(err)
	}
	if got, err := app.FocusDirection(win.ID, tab.ID, FocusDown); err != nil || got != third {
		t.Fatalf("FocusDown = %q, %v; want %q", got, err, third)
	}
	if got, err := app.FocusDirection(win.ID, tab.ID, FocusRight); err != nil || got != second {
		t.Fatalf("FocusRight = %q, %v; want %q", got, err, second)
	}
	if got, err := app.FocusDirection(win.ID, tab.ID, FocusLeft); err != nil || got != first {
		t.Fatalf("FocusLeft = %q, %v; want %q", got, err, first)
	}

	if err := app.ClosePane(win.ID, tab.ID, third); err != nil {
		t.Fatalf("ClosePane %s: %v", third, err)
	}
	if leaf := tab.Leaf(first); leaf == nil {
		t.Fatal("first pane disappeared")
	}
	if tab.Leaf(third) != nil {
		t.Fatal("closed pane is still in the tree")
	}
	if got := app.FocusedPane(win.ID, tab.ID); got != first {
		t.Fatalf("focus after collapse = %s, want sibling %s", got, first)
	}

	if err := app.ClosePane(win.ID, tab.ID, second); err != nil {
		t.Fatalf("ClosePane %s: %v", second, err)
	}
	if !tab.Root.IsLeaf() || tab.Root.PaneID != first {
		t.Fatalf("root after collapse = %+v, want leaf %s", tab.Root, first)
	}

	if err := app.ClosePane(win.ID, tab.ID, first); err != nil {
		t.Fatalf("ClosePane last: %v", err)
	}
	if wins := app.Windows(); len(wins) != 0 {
		t.Fatalf("windows after closing last pane/tab = %d, want 0", len(wins))
	}
	reopened, err := app.ReopenClosedTab("")
	if err != nil {
		t.Fatalf("ReopenClosedTab: %v", err)
	}
	if reopened.ID != tab.ID {
		t.Fatalf("reopened tab = %s, want %s", reopened.ID, tab.ID)
	}

	// Session serialization must survive a recursive tree.
	win = app.NewWindow()
	if _, err := app.NewTab(win.ID, "doc-session"); err != nil {
		t.Fatal(err)
	}
	other := app.ActiveWindow().ActiveTab()
	if _, err := app.SplitPane(win.ID, other.ID, other.FocusedPaneID, SplitHorizontal, "doc-session", PaneSource); err != nil {
		t.Fatal(err)
	}
	if err := other.Root.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSplitTreeDualModeToggle(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "doc-dual")
	if err != nil {
		t.Fatal(err)
	}
	pane := tab.FocusedPaneID
	created, err := app.SplitSameDocDualMode(win.ID, tab.ID, pane)
	if err != nil {
		t.Fatalf("SplitSameDocDualMode on: %v", err)
	}
	if leaf := tab.Leaf(created); leaf == nil || leaf.Mode != PaneSource || leaf.DocKey != "doc-dual" {
		t.Fatalf("dual pane = %+v, want source same doc", leaf)
	}
	focused, err := app.SplitSameDocDualMode(win.ID, tab.ID, created)
	if err != nil {
		t.Fatalf("SplitSameDocDualMode off: %v", err)
	}
	if focused != pane || tab.Leaf(created) != nil || !tab.Root.IsLeaf() {
		t.Fatalf("dual mode did not toggle off: focus=%s root=%+v", focused, tab.Root)
	}
	if _, err := app.SplitSameDocDualMode(win.ID, tab.ID, pane); err != nil {
		t.Fatal(err)
	}
	// The shortcut pressed from the WYSIWYG side also closes the source pair.
	if _, err := app.SplitSameDocDualMode(win.ID, tab.ID, pane); err != nil {
		t.Fatal(err)
	}
	if !tab.Root.IsLeaf() {
		t.Fatalf("dual pair still present: %+v", tab.Root)
	}
}

func TestSplitTreeMoveAndMergeWindows(t *testing.T) {
	app := testApp(t)
	first := app.NewWindow()
	if _, err := app.NewTab(first.ID, "one"); err != nil {
		t.Fatal(err)
	}
	second, err := app.NewTab(first.ID, "two")
	if err != nil {
		t.Fatal(err)
	}
	moved, err := app.MoveTabToNewWindow(first.ID, second.ID)
	if err != nil {
		t.Fatalf("MoveTabToNewWindow: %v", err)
	}
	if len(app.Windows()) != 2 || len(moved.Tabs) != 1 || moved.Tabs[0].ID != second.ID {
		t.Fatalf("move result: windows=%d moved=%+v", len(app.Windows()), moved)
	}
	merged, err := app.MergeAllWindows()
	if err != nil {
		t.Fatalf("MergeAllWindows: %v", err)
	}
	if len(app.Windows()) != 1 || len(merged.Tabs) != 2 {
		t.Fatalf("merge result: windows=%d tabs=%d", len(app.Windows()), len(merged.Tabs))
	}
}

func TestSplitTreeRenameUpdatesPaneKeys(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.md")
	newPath := filepath.Join(dir, "new.md")
	if err := os.WriteFile(oldPath, []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pool := NewDocumentPool()
	app := NewAppState(pool, nil)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, oldPath)
	if err != nil {
		t.Fatalf("NewTab: %v", err)
	}
	oldKey, err := CanonicalPath(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatal(err)
	}
	md := pool.Get(oldKey)
	if md == nil {
		t.Fatal("document not pooled")
	}
	doc := md.Doc
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	newKey, err := app.RenameDocument(oldPath, newPath)
	if err != nil {
		t.Fatalf("RenameDocument: %v", err)
	}
	wantKey, err := CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if newKey != wantKey {
		t.Fatalf("new key = %q, want %q", newKey, wantKey)
	}
	if leaf := tab.Leaf(tab.FocusedPaneID); leaf == nil || leaf.DocKey != wantKey {
		t.Fatalf("pane key = %+v, want %q", leaf, wantKey)
	}
	renamed := pool.Get(wantKey)
	if renamed == nil || renamed.Doc != doc {
		t.Fatal("rename replaced the document and dropped undo history")
	}
	wantDir, err := CanonicalPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Path != wantKey || renamed.BaseDir != wantDir {
		t.Fatalf("path/baseDir = %q/%q", renamed.Path, renamed.BaseDir)
	}
	if tab.Title != "new.md" {
		t.Fatalf("tab title = %q, want new.md", tab.Title)
	}
}
