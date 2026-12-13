package uiapp

import (
	"strings"
	"testing"

	"github.com/KurobaRemu/Runa/internal/keymap"
)

func editorTabKeys(controller *Controller) string {
	var parts []string
	for _, win := range controller.Snapshot() {
		for _, tab := range win.Tabs {
			parts = append(parts, win.ID+":"+tab.ID)
		}
	}
	return strings.Join(parts, ",")
}

func TestPreferencesFocusedCloseCommandsLeaveEditorsOpen(t *testing.T) {
	for _, id := range []keymap.CommandID{keymap.CmdClosePaneOrTab, keymap.CmdCloseWindow} {
		t.Run(string(id), func(t *testing.T) {
			controller := testController(t)
			app := NewApp(controller, AppOptions{ForceLight: true, Headless: true})
			t.Cleanup(func() { app.Close() })
			app.newHost(controller.App().ActiveWindowID())
			if _, err := controller.NewTab(); err != nil {
				t.Fatal(err)
			}
			before := editorTabKeys(controller)
			closed := 0
			app.mu.Lock()
			app.prefsFocused = true
			app.closePrefsFn = func() {
				closed++
				app.mu.Lock()
				app.prefsFocused = false
				app.mu.Unlock()
			}
			app.mu.Unlock()

			app.dispatchCommand(id)

			if closed != 1 {
				t.Fatalf("preferences close count = %d, want 1", closed)
			}
			if after := editorTabKeys(controller); after != before {
				t.Fatalf("editor tabs after %s = %q, want %q", id, after, before)
			}
		})
	}
}

func TestUnfocusedPreferencesDoNotBlockCloseTab(t *testing.T) {
	for _, hook := range []bool{false, true} {
		name := "closed"
		if hook {
			name = "unfocused"
		}
		t.Run(name, func(t *testing.T) {
			controller := testController(t)
			app := NewApp(controller, AppOptions{ForceLight: true, Headless: true})
			t.Cleanup(func() { app.Close() })
			app.newHost(controller.App().ActiveWindowID())
			if _, err := controller.NewTab(); err != nil {
				t.Fatal(err)
			}
			win := controller.App().ActiveWindow()
			before := len(win.Tabs)
			closed := false
			app.mu.Lock()
			app.prefsFocused = false
			if hook {
				app.closePrefsFn = func() { closed = true }
			}
			app.mu.Unlock()

			app.dispatchCommand(keymap.CmdClosePaneOrTab)

			if closed {
				t.Fatal("unfocused preferences were closed by the editor command")
			}
			if got := len(controller.App().ActiveWindow().Tabs); got != before-1 {
				t.Fatalf("editor tabs after close = %d, want %d", got, before-1)
			}
		})
	}
}
