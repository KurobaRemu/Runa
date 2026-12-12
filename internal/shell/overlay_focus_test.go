package shell

import (
	"errors"
	"testing"
)

func TestOverlayFocusRestoresExactPane(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "overlay-doc")
	if err != nil {
		t.Fatal(err)
	}
	left := tab.FocusedPaneID
	right, err := app.SplitPane(win.ID, tab.ID, left, SplitHorizontal, "overlay-doc", PaneSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, left); err != nil {
		t.Fatal(err)
	}
	if err := app.PushOverlayFocus(); err != nil {
		t.Fatalf("PushOverlayFocus: %v", err)
	}
	if got := app.OverlayFocusDepth(); got != 1 {
		t.Fatalf("depth = %d, want 1", got)
	}
	if err := app.FocusPane(win.ID, tab.ID, right); err != nil {
		t.Fatal(err)
	}
	target, err := app.PopOverlayFocus()
	if err != nil {
		t.Fatalf("PopOverlayFocus: %v", err)
	}
	if target.WindowID != win.ID || target.TabID != tab.ID || target.PaneID != left {
		t.Fatalf("target = %+v, want %s/%s/%s", target, win.ID, tab.ID, left)
	}
	if got := tab.FocusedPaneID; got != left {
		t.Fatalf("focused pane = %s, want %s", got, left)
	}
	if got := app.OverlayFocusDepth(); got != 0 {
		t.Fatalf("depth after pop = %d", got)
	}
}

func TestOverlayFocusNestedStack(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "nested")
	if err != nil {
		t.Fatal(err)
	}
	left := tab.FocusedPaneID
	right, err := app.SplitPane(win.ID, tab.ID, left, SplitHorizontal, "nested", PaneSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, left); err != nil {
		t.Fatal(err)
	}
	if err := app.PushOverlayFocusNamed("palette"); err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, right); err != nil {
		t.Fatal(err)
	}
	if err := app.PushOverlayFocusNamed("settings"); err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, left); err != nil {
		t.Fatal(err)
	}
	target, err := app.PopOverlayFocus()
	if err != nil || target.PaneID != right || target.Overlay != "settings" {
		t.Fatalf("first pop = %+v, %v", target, err)
	}
	target, err = app.PopOverlayFocus()
	if err != nil || target.PaneID != left || target.Overlay != "palette" {
		t.Fatalf("second pop = %+v, %v", target, err)
	}
	if _, err := app.PopOverlayFocus(); err == nil {
		t.Fatal("pop from empty stack succeeded")
	}
}

func TestOverlayFocusTargetGone(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "gone")
	if err != nil {
		t.Fatal(err)
	}
	left := tab.FocusedPaneID
	right, err := app.SplitPane(win.ID, tab.ID, left, SplitHorizontal, "gone", PaneSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.FocusPane(win.ID, tab.ID, left); err != nil {
		t.Fatal(err)
	}
	if err := app.PushOverlayFocus(); err != nil {
		t.Fatal(err)
	}
	if err := app.ClosePane(win.ID, tab.ID, left); err != nil {
		t.Fatal(err)
	}
	if got := tab.FocusedPaneID; got != right {
		t.Fatalf("focus = %s, want sibling %s", got, right)
	}
	target, err := app.PopOverlayFocus()
	if !errors.Is(err, ErrFocusTargetGone) {
		t.Fatalf("PopOverlayFocus = %v, want ErrFocusTargetGone", err)
	}
	if target.PaneID != left {
		t.Fatalf("returned target = %+v", target)
	}
}
