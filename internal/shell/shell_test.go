package shell

import (
	"encoding/json"
	"testing"
)

func TestTogglePaneModeAndJSON(t *testing.T) {
	app := testApp(t)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "doc-a")
	if err != nil {
		t.Fatalf("NewTab: %v", err)
	}
	paneID := tab.FocusedPaneID

	mode, err := app.TogglePaneMode(win.ID, tab.ID, paneID)
	if err != nil {
		t.Fatalf("TogglePaneMode to source: %v", err)
	}
	if mode != PaneSource {
		t.Fatalf("mode = %v, want source", mode)
	}
	if !tab.Root.IsLeaf() || tab.Root.PaneID != paneID {
		t.Fatalf("toggle split the tab: %+v", tab.Root)
	}
	if got := tab.FocusedPaneID; got != paneID {
		t.Fatalf("focus = %q, want %q", got, paneID)
	}
	if wins := app.Windows(); len(wins) != 1 || len(wins[0].Tabs) != 1 {
		t.Fatalf("toggle changed the window topology: %d windows", len(wins))
	}

	mode, err = app.TogglePaneMode(win.ID, tab.ID, paneID)
	if err != nil {
		t.Fatalf("TogglePaneMode back to wysiwyg: %v", err)
	}
	if mode != PaneWYSIWYG {
		t.Fatalf("mode = %v, want wysiwyg", mode)
	}
	if !tab.Root.IsLeaf() || tab.Root.PaneID != paneID {
		t.Fatalf("toggle back split the tab: %+v", tab.Root)
	}

	for _, tc := range []struct {
		mode PaneMode
		want string
	}{
		{PaneWYSIWYG, `"wysiwyg"`},
		{PaneSource, `"source"`},
	} {
		data, err := json.Marshal(tc.mode)
		if err != nil {
			t.Fatalf("Marshal(%v): %v", tc.mode, err)
		}
		if string(data) != tc.want {
			t.Fatalf("Marshal(%v) = %s, want %s", tc.mode, data, tc.want)
		}
	}

	for _, tc := range []struct {
		input string
		want  PaneMode
	}{
		{`"wysiwyg"`, PaneWYSIWYG},
		{`"source"`, PaneSource},
		{`0`, PaneWYSIWYG},
		{`1`, PaneSource},
		{`null`, PaneWYSIWYG},
	} {
		var mode PaneMode
		if err := json.Unmarshal([]byte(tc.input), &mode); err != nil {
			t.Fatalf("Unmarshal(%s): %v", tc.input, err)
		}
		if mode != tc.want {
			t.Fatalf("Unmarshal(%s) = %v, want %v", tc.input, mode, tc.want)
		}
	}
}
