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

func tabIDs(win *WindowState) []string {
	ids := make([]string, 0, len(win.Tabs))
	for _, tab := range win.Tabs {
		ids = append(ids, tab.ID)
	}
	return ids
}

func TestMoveTabToWindowSameWindowSlots(t *testing.T) {
	cases := []struct {
		name  string
		tab   string
		index int
		want  []int
	}{
		{name: "left half of a rightward tab inserts before it", tab: "a", index: 1, want: []int{0, 1, 2}},
		{name: "right half of a rightward tab inserts after it", tab: "a", index: 2, want: []int{1, 0, 2}},
		{name: "moving leftward uses the slot as is", tab: "c", index: 0, want: []int{2, 0, 1}},
		{name: "the trailing slot appends", tab: "a", index: 3, want: []int{1, 2, 0}},
		{name: "a slot past the end clamps", tab: "a", index: 99, want: []int{1, 2, 0}},
		{name: "a negative slot clamps", tab: "c", index: -5, want: []int{2, 0, 1}},
		{name: "the left half of itself stays", tab: "b", index: 1, want: []int{0, 1, 2}},
		{name: "the right half of itself stays", tab: "b", index: 2, want: []int{0, 1, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := testApp(t)
			win := app.NewWindow()
			tabs := make([]*TabState, 3)
			for i, key := range []string{"a", "b", "c"} {
				tab, err := app.NewTab(win.ID, key)
				if err != nil {
					t.Fatal(err)
				}
				tabs[i] = tab
			}
			moved, err := app.MoveTabToWindow(win.ID, tabs[map[string]int{"a": 0, "b": 1, "c": 2}[tc.tab]].ID, win.ID, tc.index)
			if err != nil {
				t.Fatalf("MoveTabToWindow: %v", err)
			}
			if moved == nil || moved.ID != win.ID {
				t.Fatalf("moved window = %+v, want %s", moved, win.ID)
			}
			got := tabIDs(win)
			for i, want := range tc.want {
				if got[i] != tabs[want].ID {
					t.Fatalf("order = %v at %d, want tab %c there", got, i, "abc"[want])
				}
			}
		})
	}
}

func TestMoveTabToWindowCrossWindowPreservesTab(t *testing.T) {
	app := testApp(t)
	src := app.NewWindow()
	stale, err := app.NewTab(src.ID, "src-a")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := app.NewTab(src.ID, "src-b")
	if err != nil {
		t.Fatal(err)
	}
	pane := tab.FocusedPaneID
	if _, err := app.SplitPane(src.ID, tab.ID, pane, SplitHorizontal, "src-b-source", PaneSource); err != nil {
		t.Fatal(err)
	}
	doc := app.DocumentPool().Get("src-b")
	if doc == nil {
		t.Fatal("source document not pooled")
	}
	original := doc.Doc.Source()
	if err := doc.Doc.ReplaceSource(0, len(original), "edited\n"); err != nil {
		t.Fatal(err)
	}
	if err := app.DocumentPool().SetDirty("src-b", true); err != nil {
		t.Fatal(err)
	}
	dst := app.NewWindow()
	first, err := app.NewTab(dst.ID, "dst-a")
	if err != nil {
		t.Fatal(err)
	}
	last, err := app.NewTab(dst.ID, "dst-b")
	if err != nil {
		t.Fatal(err)
	}
	panes := tab.Root.PaneIDs()
	moved, err := app.MoveTabToWindow(src.ID, tab.ID, dst.ID, 1)
	if err != nil {
		t.Fatalf("MoveTabToWindow: %v", err)
	}
	if moved == nil || moved.ID != dst.ID {
		t.Fatalf("moved window = %+v, want %s", moved, dst.ID)
	}
	got := tabIDs(dst)
	want := []string{first.ID, tab.ID, last.ID}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("destination order = %v, want %v", got, want)
		}
	}
	if dst.ActiveTabID != tab.ID || app.ActiveWindowID() != dst.ID {
		t.Fatalf("active tab/window = %s/%s, want %s/%s", dst.ActiveTabID, app.ActiveWindowID(), tab.ID, dst.ID)
	}
	if src.ActiveTabID != stale.ID {
		t.Fatalf("source active tab = %s, want %s", src.ActiveTabID, stale.ID)
	}
	if !tab.Root.IsBranch() || len(tab.Root.PaneIDs()) != 2 {
		t.Fatalf("split tree changed: %+v", tab.Root)
	}
	for i, paneID := range panes {
		if tab.Root.PaneIDs()[i] != paneID {
			t.Fatalf("panes = %v, want %v", tab.Root.PaneIDs(), panes)
		}
	}
	again := app.DocumentPool().Get("src-b")
	if again == nil || again != doc {
		t.Fatal("moving the tab replaced its pooled document")
	}
	if !again.Dirty() || again.Doc.Source() != "edited\n" || !again.Doc.CanUndo() {
		t.Fatalf("document state lost: dirty=%v source=%q undo=%v", again.Dirty(), again.Doc.Source(), again.Doc.CanUndo())
	}
	again.Doc.Undo()
	if again.Doc.Source() != original {
		t.Fatalf("undo after move = %q, want %q", again.Doc.Source(), original)
	}
}

func TestMoveTabToWindowClosesEmptySourceAndKeepsReopenStack(t *testing.T) {
	app := testApp(t)
	src := app.NewWindow()
	remaining, err := app.NewTab(src.ID, "remaining")
	if err != nil {
		t.Fatal(err)
	}
	closed, err := app.NewTab(src.ID, "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CloseTab(src.ID, closed.ID); err != nil {
		t.Fatal(err)
	}
	dst := app.NewWindow()
	if _, err := app.NewTab(dst.ID, "destination"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.MoveTabToWindow(src.ID, remaining.ID, dst.ID, 99); err != nil {
		t.Fatalf("MoveTabToWindow: %v", err)
	}
	if len(app.Windows()) != 1 || app.Window(src.ID) != nil {
		t.Fatalf("source window survived: %d windows", len(app.Windows()))
	}
	reopened, err := app.ReopenClosedTab(dst.ID)
	if err != nil {
		t.Fatalf("ReopenClosedTab: %v", err)
	}
	if reopened.ID != closed.ID {
		t.Fatalf("reopened %s, want %s", reopened.ID, closed.ID)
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
