package shell

import (
	"errors"
	"testing"
)

func TestReopenClosedTabRestoresContentAndIndex(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	a, err := app.NewTab(win.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := app.NewTab(win.ID, "b")
	if err != nil {
		t.Fatal(err)
	}
	c, err := app.NewTab(win.ID, "c")
	if err != nil {
		t.Fatal(err)
	}
	docBefore := app.DocumentPool().Get("b").Doc
	if err := app.CloseTab(win.ID, b.ID); err != nil {
		t.Fatalf("CloseTab: %v", err)
	}
	if win.ActiveTabID != c.ID {
		t.Fatalf("active tab = %s, want %s", win.ActiveTabID, c.ID)
	}
	reopened, err := app.ReopenClosedTab(win.ID)
	if err != nil {
		t.Fatalf("ReopenClosedTab: %v", err)
	}
	if reopened.ID != b.ID {
		t.Fatalf("reopened = %s, want %s", reopened.ID, b.ID)
	}
	if got := app.DocumentPool().Get("b"); got == nil || got.Doc != docBefore {
		t.Fatal("reopened tab lost its document or undo history")
	}
	if win.Tabs[1].ID != b.ID {
		t.Fatalf("reopened index = %d, want 1", 1)
	}
	if win.ActiveTabID != b.ID {
		t.Fatalf("active tab after reopen = %s, want %s", win.ActiveTabID, b.ID)
	}
	_ = a
	_ = c
}

func TestReopenClosedTabFromClosedWindow(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "last")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CloseTab(win.ID, tab.ID); err != nil {
		t.Fatal(err)
	}
	if len(app.Windows()) != 0 {
		t.Fatal("closing the last tab did not close the window")
	}
	reopened, err := app.ReopenClosedTab("")
	if err != nil {
		t.Fatalf("ReopenClosedTab after window close: %v", err)
	}
	if reopened.ID != tab.ID {
		t.Fatalf("reopened = %s, want %s", reopened.ID, tab.ID)
	}
	if len(app.Windows()) != 1 {
		t.Fatalf("windows = %d, want 1", len(app.Windows()))
	}
	if got := app.ActiveWindow().ActiveTabID; got != tab.ID {
		t.Fatalf("active tab = %s, want %s", got, tab.ID)
	}
	if _, err := app.ReopenClosedTab(""); !errors.Is(err, ErrReopenStackEmpty) {
		t.Fatalf("empty reopen = %v, want ErrReopenStackEmpty", err)
	}
}

func TestReopenClosedTabEvictsOldEntries(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	if _, err := app.NewTab(win.ID, "keeper"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < reopenStackLimit+3; i++ {
		tab, err := app.NewTab(win.ID, "evict")
		if err != nil {
			t.Fatal(err)
		}
		if err := app.CloseTab(win.ID, tab.ID); err != nil {
			t.Fatal(err)
		}
	}
	// One tab stays open, so the window survives.
	if len(win.ReopenStack) > reopenStackLimit {
		t.Fatalf("reopen stack = %d, want <= %d", len(win.ReopenStack), reopenStackLimit)
	}
}
