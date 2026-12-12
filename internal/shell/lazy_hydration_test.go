package shell

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestLazyTabHydrationFifteenRestoredTabs(t *testing.T) {
	loads := 0
	pool := NewDocumentPool()
	app := NewAppState(pool, func(key string) (*richtext.Document, error) {
		loads++
		return richtext.NewMarkdownDocument("# " + key), nil
	})
	win := app.NewWindow()
	tabs := make([]*TabState, 0, 15)
	for i := 0; i < 15; i++ {
		tab, err := app.AddTab(win.ID, fmt.Sprintf("restored-doc-%02d", i), false)
		if err != nil {
			t.Fatalf("AddTab %d: %v", i, err)
		}
		tabs = append(tabs, tab)
		if tab.Hydrated {
			t.Fatalf("tab %d hydrated before activation", i)
		}
	}
	if loads != 0 {
		t.Fatalf("loader ran %d times for inactive tabs, want 0", loads)
	}
	if keys := pool.Keys(); len(keys) != 0 {
		t.Fatalf("pool has %d documents before activation: %v", len(keys), keys)
	}
	last := tabs[len(tabs)-1]
	if err := app.ActivateTab(win.ID, last.ID); err != nil {
		t.Fatalf("ActivateTab: %v", err)
	}
	if loads != 1 {
		t.Fatalf("loader ran %d times, want exactly 1 for the active tab", loads)
	}
	if !last.Hydrated {
		t.Fatal("active tab is not hydrated")
	}
	hydrated := 0
	for _, tab := range tabs {
		if tab.Hydrated {
			hydrated++
		}
	}
	if hydrated != 1 {
		t.Fatalf("%d tabs hydrated, want 1", hydrated)
	}
	if win.ActiveTabID != last.ID {
		t.Fatalf("active tab = %s, want %s", win.ActiveTabID, last.ID)
	}
	if keys := pool.Keys(); len(keys) != 1 || keys[0] != "restored-doc-14" {
		t.Fatalf("pool keys = %v, want only restored-doc-14", keys)
	}
	// Re-activating does not load again.
	if err := app.ActivateTab(win.ID, last.ID); err != nil {
		t.Fatal(err)
	}
	if loads != 1 {
		t.Fatalf("re-activation loaded again: %d", loads)
	}
	// Activating another restored tab loads exactly that one.
	if err := app.ActivateTab(win.ID, tabs[0].ID); err != nil {
		t.Fatal(err)
	}
	if loads != 2 {
		t.Fatalf("second activation loads = %d, want 2", loads)
	}
}

func TestLazyTabHydrationRollbackOnFailure(t *testing.T) {
	pool := NewDocumentPool()
	app := NewAppState(pool, func(key string) (*richtext.Document, error) {
		if key == "bad" {
			return nil, fmt.Errorf("cannot load")
		}
		return richtext.NewMarkdownDocument("ok"), nil
	})
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "good")
	if err != nil {
		t.Fatal(err)
	}
	pane := tab.FocusedPaneID
	if _, err := app.SplitPane(win.ID, tab.ID, pane, SplitHorizontal, "bad", PaneWYSIWYG); err == nil {
		t.Fatal("SplitPane with a failing loader succeeded")
	}
	if got := pool.RefCount("good"); got != 1 {
		t.Fatalf("good refs = %d, want 1 after rollback", got)
	}
	if pool.Get("bad") != nil {
		t.Fatal("failed document was left open")
	}
}
