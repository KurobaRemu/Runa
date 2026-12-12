package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestReopenClosedTabRenameUpdatesClosedStackAndReleases(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "closed.md")
	newPath := filepath.Join(dir, "renamed.md")
	if err := os.WriteFile(oldPath, []byte("# closed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pool := NewDocumentPool()
	app := NewAppState(pool, nil)
	win := app.NewWindow()
	if _, err := app.NewTab(win.ID, "keeper"); err != nil {
		t.Fatal(err)
	}
	tab, err := app.NewTab(win.ID, oldPath)
	if err != nil {
		t.Fatal(err)
	}
	oldKey, err := CanonicalPath(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CloseTab(win.ID, tab.ID); err != nil {
		t.Fatal(err)
	}
	if len(win.ReopenStack) != 1 {
		t.Fatalf("reopen stack = %d, want 1", len(win.ReopenStack))
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	newKey, err := app.RenameDocument(oldPath, newPath)
	if err != nil {
		t.Fatalf("RenameDocument: %v", err)
	}
	closed := win.ReopenStack[0].Tab
	if leaf := closed.FocusedLeaf(); leaf == nil || leaf.DocKey != newKey {
		t.Fatalf("closed pane key = %+v, want %s", leaf, newKey)
	}
	if closed.Title != "renamed.md" {
		t.Fatalf("closed title = %q, want renamed.md", closed.Title)
	}
	if refs := pool.RefCount(newKey); refs != 1 {
		t.Fatalf("renamed refs before reopen = %d, want 1", refs)
	}

	reopened, err := app.ReopenClosedTab(win.ID)
	if err != nil {
		t.Fatalf("ReopenClosedTab: %v", err)
	}
	if reopened != tab {
		t.Fatal("reopen did not restore the closed tab")
	}
	if leaf := tab.FocusedLeaf(); leaf == nil || leaf.DocKey != newKey {
		t.Fatalf("reopened pane key = %+v, want %s", leaf, newKey)
	}
	if refs := pool.RefCount(newKey); refs != 1 {
		t.Fatalf("renamed refs after reopen = %d, want 1", refs)
	}
	if err := app.CloseTab(win.ID, tab.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < reopenStackLimit+3; i++ {
		evict, err := app.NewTab(win.ID, fmt.Sprintf("evict-rename-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if err := app.CloseTab(win.ID, evict.ID); err != nil {
			t.Fatal(err)
		}
	}
	if refs := pool.RefCount(newKey); refs != 0 {
		t.Fatalf("renamed refs after eviction = %d, want 0", refs)
	}
	if pool.Get(oldKey) != nil {
		t.Fatalf("old key %s is still open", oldKey)
	}
}

func TestSplitTreeRenameDoesNotCorruptUnrelatedTitles(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "dirA")
	dirB := filepath.Join(dir, "dirB")
	for _, path := range []string{filepath.Join(dirA, "README.md"), filepath.Join(dirB, "README.md")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# readme\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := NewAppState(NewDocumentPool(), nil)
	win := app.NewWindow()
	tabA, err := app.NewTab(win.ID, filepath.Join(dirA, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	tabB, err := app.NewTab(win.ID, filepath.Join(dirB, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if tabA.Title != "README.md" || tabB.Title != "README.md" {
		t.Fatalf("initial titles = %q / %q", tabA.Title, tabB.Title)
	}
	renamedPath := filepath.Join(dirA, "GUIDE.md")
	if err := os.Rename(filepath.Join(dirA, "README.md"), renamedPath); err != nil {
		t.Fatal(err)
	}
	if _, err := app.RenameDocument(filepath.Join(dirA, "README.md"), renamedPath); err != nil {
		t.Fatal(err)
	}
	if tabA.Title != "GUIDE.md" {
		t.Fatalf("renamed tab title = %q, want GUIDE.md", tabA.Title)
	}
	if tabB.Title != "README.md" {
		t.Fatalf("unrelated README title changed to %q", tabB.Title)
	}

	firstDraft, err := app.DocumentPool().NewDraft("first")
	if err != nil {
		t.Fatal(err)
	}
	secondDraft, err := app.DocumentPool().NewDraft("second")
	if err != nil {
		t.Fatal(err)
	}
	untitledA, err := app.AddTab(win.ID, firstDraft.Key, true)
	if err != nil {
		t.Fatal(err)
	}
	untitledB, err := app.AddTab(win.ID, secondDraft.Key, true)
	if err != nil {
		t.Fatal(err)
	}
	if untitledA.Title != "Untitled" || untitledB.Title != "Untitled" {
		t.Fatalf("untitled titles = %q / %q", untitledA.Title, untitledB.Title)
	}
	if _, err := app.RenameDocument(firstDraft.Key, filepath.Join(dir, "saved-draft.md")); err != nil {
		t.Fatal(err)
	}
	if untitledA.Title != "saved-draft.md" {
		t.Fatalf("saved draft title = %q", untitledA.Title)
	}
	if untitledB.Title != "Untitled" {
		t.Fatalf("unrelated Untitled title changed to %q", untitledB.Title)
	}
}

func TestReopenClosedTabEmptyStackCreatesNoWindow(t *testing.T) {
	app := NewAppState(NewDocumentPool(), nil)
	if _, err := app.ReopenClosedTab(""); !errors.Is(err, ErrReopenStackEmpty) {
		t.Fatalf("ReopenClosedTab error = %v, want ErrReopenStackEmpty", err)
	}
	if windows := app.Windows(); len(windows) != 0 {
		t.Fatalf("windows after empty reopen = %d, want 0", len(windows))
	}
}

func TestReopenClosedTabFailureRollsBackCreatedWindow(t *testing.T) {
	fail := false
	pool := NewDocumentPool()
	app := NewAppState(pool, func(key string) (*richtext.Document, error) {
		if fail && key == "bad-restored" {
			return nil, errors.New("cannot restore")
		}
		return richtext.NewMarkdownDocument("ok"), nil
	})
	win := app.NewWindow()
	tab, err := app.AddTab(win.ID, "bad-restored", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CloseTab(win.ID, tab.ID); err != nil {
		t.Fatal(err)
	}
	if len(app.Windows()) != 0 {
		t.Fatal("closing the only tab did not close the window")
	}
	fail = true
	if _, err := app.ReopenClosedTab(""); err == nil {
		t.Fatal("ReopenClosedTab with failing loader succeeded")
	}
	if windows := app.Windows(); len(windows) != 0 {
		t.Fatalf("windows after failed reopen = %d, want 0", len(windows))
	}
	fail = false
	reopened, err := app.ReopenClosedTab("")
	if err != nil {
		t.Fatalf("retry ReopenClosedTab: %v", err)
	}
	if reopened.ID != tab.ID {
		t.Fatalf("reopened tab = %s, want %s", reopened.ID, tab.ID)
	}
	if len(app.Windows()) != 1 {
		t.Fatalf("windows after retry = %d, want 1", len(app.Windows()))
	}
}

func TestDocumentPoolConcurrentActivateAndRename(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "race-old.md")
	newPath := filepath.Join(dir, "race-new.md")
	pool := NewDocumentPool()
	anchor, err := pool.OpenContent(oldPath, "# race\n")
	if err != nil {
		t.Fatal(err)
	}
	oldKey := anchor.CanonicalKey()
	newKey, err := CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	app := NewAppState(pool, nil)
	win := app.NewWindow()
	tab, err := app.AddTab(win.ID, oldKey, false)
	if err != nil {
		t.Fatal(err)
	}

	const iterations = 250
	errs := make(chan error, iterations*2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < iterations; i++ {
			app.mu.Lock()
			tab.Hydrated = false
			app.mu.Unlock()
			_ = app.ActivateTab(win.ID, tab.ID)
		}
	}()
	go func() {
		defer wg.Done()
		current := oldKey
		for i := 0; i < iterations; i++ {
			target := newKey
			if current == newKey {
				target = oldKey
			}
			if _, err := pool.RenamePath(current, target); err != nil {
				errs <- err
				return
			}
			current = target
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent activate/rename: %v", err)
	}
	if err := pool.Release(anchor.CanonicalKey()); err != nil {
		t.Fatal(err)
	}
}

func TestDocumentPoolAliasHydrationRollbackReleasesCanonicalKey(t *testing.T) {
	dir := t.TempDir()
	actual := filepath.Join(dir, "actual.md")
	alias := filepath.Join(dir, "alias.md")
	if err := os.WriteFile(actual, []byte("# alias\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(actual, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	pool := NewDocumentPool()
	anchor, err := pool.Open(actual)
	if err != nil {
		t.Fatal(err)
	}
	actualKey := anchor.CanonicalKey()
	app := NewAppState(pool, func(key string) (*richtext.Document, error) {
		if key == "bad-restored" {
			return nil, errors.New("cannot load")
		}
		return richtext.NewMarkdownDocument("ok"), nil
	})
	win := &WindowState{
		ID:          "win-20",
		ActiveTabID: "tab-20",
		Sidebar:     DefaultSidebar(),
		Tabs: []*TabState{{
			ID: "tab-20",
			Root: Branch(SplitHorizontal, 0.5,
				Leaf("pane-20", alias, PaneWYSIWYG),
				Leaf("pane-21", "bad-restored", PaneWYSIWYG)),
			FocusedPaneID: "pane-20",
		}},
	}
	if err := app.InsertWindow(win); err != nil {
		t.Fatal(err)
	}
	if err := app.ActivateTab(win.ID, "tab-20"); err == nil {
		t.Fatal("activation with failing pane succeeded")
	}
	if refs := pool.RefCount(actualKey); refs != 1 {
		t.Fatalf("canonical refs after rollback = %d, want anchor ref 1", refs)
	}
	if err := pool.Release(actualKey); err != nil {
		t.Fatal(err)
	}
	if pool.Get(actualKey) != nil {
		t.Fatal("canonical document leaked after rollback")
	}
}

func TestDocumentPoolHardLinkSplitPaneReleasesCanonicalKey(t *testing.T) {
	dir := t.TempDir()
	actual := filepath.Join(dir, "actual.md")
	alias := filepath.Join(dir, "alias.md")
	if err := os.WriteFile(actual, []byte("# alias\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(actual, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	pool := NewDocumentPool()
	anchor, err := pool.Open(actual)
	if err != nil {
		t.Fatal(err)
	}
	actualKey := anchor.CanonicalKey()
	app := NewAppState(pool, nil)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, alias)
	if err != nil {
		t.Fatal(err)
	}
	basePane := tab.FocusedPaneID
	sourcePane, err := app.SplitPane(win.ID, tab.ID, basePane, SplitHorizontal, alias, PaneSource)
	if err != nil {
		t.Fatalf("SplitPane: %v", err)
	}
	if leaf := tab.Leaf(sourcePane); leaf == nil || leaf.DocKey != actualKey {
		t.Fatalf("split pane key = %+v, want canonical %s", leaf, actualKey)
	}
	if refs := pool.RefCount(actualKey); refs != 3 {
		t.Fatalf("refs after split = %d, want anchor + two panes = 3", refs)
	}
	if err := app.ClosePane(win.ID, tab.ID, sourcePane); err != nil {
		t.Fatal(err)
	}
	if refs := pool.RefCount(actualKey); refs != 2 {
		t.Fatalf("refs after ClosePane = %d, want 2", refs)
	}
	if err := app.CloseWindow(win.ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.Release(actualKey); err != nil {
		t.Fatal(err)
	}
	if refs := pool.RefCount(actualKey); refs != 0 {
		t.Fatalf("refs after closing alias tab = %d, want 0", refs)
	}
}

func TestDocumentPoolOpaqueDraftAndRenameClearMetadata(t *testing.T) {
	pool := NewDocumentPool()
	pool.SetLoader(func(key string) (*richtext.Document, error) {
		return richtext.NewMarkdownDocument("opaque"), nil
	})
	opaque, err := pool.Acquire("draft:opaque-regression")
	if err != nil {
		t.Fatal(err)
	}
	if !opaque.Draft() || opaque.Title() != "Untitled" {
		t.Fatalf("opaque draft metadata = draft:%v title:%q", opaque.Draft(), opaque.Title())
	}
	if err := pool.Release(opaque.CanonicalKey()); err != nil {
		t.Fatal(err)
	}

	draft, err := pool.NewDraft("body")
	if err != nil {
		t.Fatal(err)
	}
	if !draft.Draft() {
		t.Fatal("new draft lost its draft flag")
	}
	target := filepath.Join(t.TempDir(), "saved.md")
	newKey, err := pool.RenamePath(draft.Key, target)
	if err != nil {
		t.Fatalf("RenamePath draft: %v", err)
	}
	if draft.Draft() || draft.Title() != "saved.md" || draft.CanonicalKey() != newKey {
		t.Fatalf("renamed draft metadata = draft:%v title:%q key:%q", draft.Draft(), draft.Title(), draft.CanonicalKey())
	}
	if err := pool.Save(newKey); err != nil {
		t.Fatalf("Save renamed draft: %v", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "body" {
		t.Fatalf("saved draft bytes = %q, %v", data, err)
	}
	if err := pool.Release(newKey); err != nil {
		t.Fatal(err)
	}
}

func TestSplitTreeClosePaneFocusesCollapsedSibling(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "sibling-doc")
	if err != nil {
		t.Fatal(err)
	}
	left := tab.FocusedPaneID
	middle, err := app.SplitPane(win.ID, tab.ID, left, SplitVertical, "sibling-doc", PaneWYSIWYG)
	if err != nil {
		t.Fatal(err)
	}
	right, err := app.SplitPane(win.ID, tab.ID, middle, SplitHorizontal, "sibling-doc", PaneSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, right); err != nil {
		t.Fatal(err)
	}
	if err := app.ClosePane(win.ID, tab.ID, right); err != nil {
		t.Fatal(err)
	}
	if got := app.FocusedPane(win.ID, tab.ID); got != middle {
		t.Fatalf("focus after closing right pane = %s, want collapsed sibling %s (leftmost is %s)", got, middle, left)
	}
}

func TestSplitTreeDualModeReturnsTargetTabFocus(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	target, err := app.NewTab(win.ID, "target-doc")
	if err != nil {
		t.Fatal(err)
	}
	wysiwyg := target.FocusedPaneID
	source, err := app.SplitSameDocDualMode(win.ID, target.ID, wysiwyg)
	if err != nil {
		t.Fatal(err)
	}
	other, err := app.NewTab(win.ID, "other-doc")
	if err != nil {
		t.Fatal(err)
	}
	focused, err := app.SplitSameDocDualMode(win.ID, target.ID, source)
	if err != nil {
		t.Fatal(err)
	}
	if focused != wysiwyg {
		t.Fatalf("dual-mode focus = %s, want target tab pane %s", focused, wysiwyg)
	}
	if focused == other.FocusedPaneID {
		t.Fatal("dual-mode returned the active window tab instead of the target tab")
	}
	if win.ActiveTabID != other.ID {
		t.Fatalf("active tab = %s, want unrelated %s to remain active", win.ActiveTabID, other.ID)
	}
}

func TestSplitTreeAddTabFailureRestoresActiveTab(t *testing.T) {
	pool := NewDocumentPool()
	app := NewAppState(pool, func(key string) (*richtext.Document, error) {
		if key == "bad-add" {
			return nil, errors.New("cannot load")
		}
		return richtext.NewMarkdownDocument("ok"), nil
	})
	win := app.NewWindow()
	first, err := app.AddTab(win.ID, "first", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.AddTab(win.ID, "bad-add", true); err == nil {
		t.Fatal("AddTab with failing loader succeeded")
	}
	if win.ActiveTabID != first.ID {
		t.Fatalf("active tab after rollback = %s, want %s", win.ActiveTabID, first.ID)
	}
	if len(win.Tabs) != 1 || win.Tabs[0].ID != first.ID {
		t.Fatalf("tabs after rollback = %+v", win.Tabs)
	}
}

func TestSplitTreeBumpCountersIncludesClosedStacks(t *testing.T) {
	app := NewAppState(NewDocumentPool(), nil)
	restored := &WindowState{
		ID:          "win-40",
		ActiveTabID: "tab-50",
		Sidebar:     DefaultSidebar(),
		Tabs: []*TabState{{
			ID:            "tab-50",
			Root:          Leaf("pane-60", "restored", PaneWYSIWYG),
			FocusedPaneID: "pane-60",
		}},
		ReopenStack: []*ClosedTab{{
			Tab: &TabState{
				ID:            "tab-70",
				Root:          Leaf("pane-80", "closed", PaneWYSIWYG),
				FocusedPaneID: "pane-80",
			},
		}},
	}
	app.orphanReopen = []*ClosedTab{{
		Tab: &TabState{
			ID:            "tab-95",
			Root:          Leaf("pane-99", "orphan", PaneWYSIWYG),
			FocusedPaneID: "pane-99",
		},
	}}
	if err := app.InsertWindow(restored); err != nil {
		t.Fatal(err)
	}
	win := app.NewWindow()
	if win.ID != "win-41" {
		t.Fatalf("new window ID = %s, want win-41", win.ID)
	}
	tab, err := app.NewTab(win.ID, "fresh")
	if err != nil {
		t.Fatal(err)
	}
	if tab.ID != "tab-96" {
		t.Fatalf("new tab ID = %s, want tab-96", tab.ID)
	}
	if tab.FocusedPaneID != "pane-100" {
		t.Fatalf("new pane ID = %s, want pane-100", tab.FocusedPaneID)
	}
}
