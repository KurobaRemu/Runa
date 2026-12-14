package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/egoist/mygo"
)

func newCloseConfirmApp(t *testing.T, choice func(DirtyCloseTarget) UnsavedChoice, saveAs func(string) (string, error)) (*App, *Controller, *windowHost, *[]DirtyCloseTarget) {
	t.Helper()
	ctrl := testController(t)
	var calls []DirtyCloseTarget
	confirm := func(_ *mygo.Window, target DirtyCloseTarget) UnsavedChoice {
		calls = append(calls, target)
		if choice == nil {
			return UnsavedCancel
		}
		return choice(target)
	}
	app := NewApp(ctrl, AppOptions{ForceLight: true, Headless: true, ConfirmUnsaved: confirm, SaveAs: saveAs})
	t.Cleanup(func() { app.Close() })
	host := app.newHost(ctrl.App().ActiveWindowID())
	return app, ctrl, host, &calls
}

func editTestDoc(t *testing.T, ctrl *Controller, key, content string) {
	t.Helper()
	md := ctrl.Document(key)
	if md == nil {
		t.Fatalf("document %q is not open", key)
	}
	if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), content); err != nil {
		t.Fatal(err)
	}
	ctrl.MarkEdited(key)
}

func writeTestMarkdown(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func draftKeys(t *testing.T, ctrl *Controller) map[string]bool {
	t.Helper()
	drafts, err := ctrl.drafts.List()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, draft := range drafts {
		out[draft.Key] = true
	}
	return out
}

func TestUnsavedCloseUntitledChoices(t *testing.T) {
	t.Run("cancel keeps tab open", func(t *testing.T) {
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "unsaved text\n")
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 {
			t.Fatalf("confirmation calls = %d, want 1", len(*calls))
		}
		if !(*calls)[0].Draft || (*calls)[0].Title != "Untitled" || (*calls)[0].Key != key {
			t.Fatalf("confirm target = %+v", (*calls)[0])
		}
		if ctrl.App().ActiveWindow() == nil {
			t.Fatal("cancel closed the window")
		}
		doc := ctrl.Document(key)
		if doc == nil || !doc.Dirty() {
			t.Fatal("cancel cleared the draft or its dirty state")
		}
	})

	t.Run("dont save closes and clears draft artifacts", func(t *testing.T) {
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedDiscard }, nil)
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "discard me\n")
		assetDir, err := ctrl.drafts.AssetDir(key)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assetDir, "image.png"), []byte("png"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := ctrl.Flush(); err != nil {
			t.Fatal(err)
		}
		if !draftKeys(t, ctrl)[key] {
			t.Fatal("dirty draft was not snapshotted before close")
		}
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 {
			t.Fatalf("confirmation calls = %d, want 1", len(*calls))
		}
		if ctrl.App().ActiveWindow() != nil || len(ctrl.Snapshot()) != 0 {
			t.Fatal("discarded Untitled tab did not close")
		}
		if doc := ctrl.Document(key); doc != nil && doc.Dirty() {
			t.Fatal("discard left the draft dirty")
		}
		if draftKeys(t, ctrl)[key] {
			t.Fatal("discard left the Hot Exit draft snapshot behind")
		}
		if _, err := os.Stat(assetDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("discard left draft assets behind: %v", err)
		}
	})

	t.Run("save with canceled save-as aborts close", func(t *testing.T) {
		var saveAsCalls []string
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedSave },
			func(key string) (string, error) {
				saveAsCalls = append(saveAsCalls, key)
				return "", nil
			})
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "keep me\n")
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 || len(saveAsCalls) != 1 || saveAsCalls[0] != key {
			t.Fatalf("confirm=%d saveAs=%v", len(*calls), saveAsCalls)
		}
		if ctrl.App().ActiveWindow() == nil {
			t.Fatal("canceled save-as closed the tab")
		}
		doc := ctrl.Document(key)
		if doc == nil || !doc.Dirty() || doc.Doc.Source() != "keep me\n" {
			t.Fatal("canceled save-as changed the draft")
		}
		if draftKeys(t, ctrl)[key] {
			t.Fatal("canceled save-as wrote a draft snapshot")
		}
	})

	t.Run("save with path writes atomically and closes", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "saved-draft.md")
		var saveAsKey string
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedSave },
			func(key string) (string, error) {
				saveAsKey = key
				return out, nil
			})
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "# Saved draft\n")
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 || saveAsKey != key {
			t.Fatalf("confirm=%d saveAsKey=%q want %q", len(*calls), saveAsKey, key)
		}
		if got := readTestFile(t, out); got != "# Saved draft\n" {
			t.Fatalf("saved content = %q", got)
		}
		if ctrl.App().ActiveWindow() != nil {
			t.Fatal("saved Untitled tab did not close")
		}
		if ctrl.Document(key) != nil {
			t.Fatal("saved draft kept its Untitled key")
		}
		if draftKeys(t, ctrl)[key] {
			t.Fatal("saved draft left a Hot Exit snapshot behind")
		}
	})

	t.Run("save error aborts close", func(t *testing.T) {
		app, ctrl, _, _ := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedSave },
			func(string) (string, error) { return "", errors.New("disk unavailable") })
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "keep on error\n")
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if ctrl.App().ActiveWindow() == nil {
			t.Fatal("save error closed the tab")
		}
		if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
			t.Fatal("save error lost the draft")
		}
	})
}

func TestUnsavedCloseSavedFileAllPathsAndChoices(t *testing.T) {
	paths := []struct {
		name string
		run  func(t *testing.T, app *App, host *windowHost, tabID string)
	}{
		{"cmdW", func(t *testing.T, app *App, host *windowHost, tabID string) {
			app.dispatchCommand(keymap.CmdClosePaneOrTab)
		}},
		{"tabX", func(t *testing.T, app *App, host *windowHost, tabID string) {
			host.closeTab(tabID)
		}},
		{"cmdShiftW", func(t *testing.T, app *App, host *windowHost, tabID string) {
			app.dispatchCommand(keymap.CmdCloseWindow)
		}},
		{"windowClose", func(t *testing.T, app *App, host *windowHost, tabID string) {
			ev := &mygo.CloseEvent{}
			app.handleWindowClose(host, ev)
			if !ev.DefaultPrevented() {
				app.windowClosed(host.id)
			}
		}},
	}
	choices := []struct {
		name   string
		choice UnsavedChoice
	}{
		{"save", UnsavedSave},
		{"dontSave", UnsavedDiscard},
		{"cancel", UnsavedCancel},
	}
	for _, path := range paths {
		for _, option := range choices {
			t.Run(path.name+"/"+option.name, func(t *testing.T) {
				dir := t.TempDir()
				file := writeTestMarkdown(t, dir, "note.md", "old\n")
				var saveAsCalls atomic.Int64
				app, ctrl, host, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return option.choice },
					func(string) (string, error) {
						saveAsCalls.Add(1)
						return "", errors.New("saved files must not open Save As")
					})
				if err := ctrl.OpenPath(file); err != nil {
					t.Fatal(err)
				}
				key := ctrl.ActiveKey()
				editTestDoc(t, ctrl, key, "new\n")
				win := ctrl.App().ActiveWindow()
				winID, tabID := win.ID, win.ActiveTabID

				path.run(t, app, host, tabID)

				if len(*calls) != 1 {
					t.Fatalf("confirmation calls = %d, want 1", len(*calls))
				}
				target := (*calls)[0]
				if target.Key != key || target.Title != "note.md" || target.Draft {
					t.Fatalf("confirm target = %+v", target)
				}
				if saveAsCalls.Load() != 0 {
					t.Fatal("saved file close opened Save As")
				}
				closed := ctrl.App().Window(winID) == nil
				switch option.choice {
				case UnsavedCancel:
					if closed {
						t.Fatal("cancel closed the window")
					}
					if got := readTestFile(t, file); got != "old\n" {
						t.Fatalf("cancel changed disk content to %q", got)
					}
					if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
						t.Fatal("cancel cleared dirty state")
					}
				case UnsavedSave:
					if !closed {
						t.Fatal("save did not close the window")
					}
					if got := readTestFile(t, file); got != "new\n" {
						t.Fatalf("saved content = %q", got)
					}
					if doc := ctrl.Document(key); doc != nil && doc.Dirty() {
						t.Fatal("save left the document dirty")
					}
				case UnsavedDiscard:
					if !closed {
						t.Fatal("don't save did not close the window")
					}
					if got := readTestFile(t, file); got != "old\n" {
						t.Fatalf("don't save changed disk content to %q", got)
					}
					if doc := ctrl.Document(key); doc != nil && doc.Dirty() {
						t.Fatal("don't save left the document dirty")
					}
				}
			})
		}
	}
}

func TestUnsavedCloseDuplicateViewsNoPromptUntilLast(t *testing.T) {
	t.Run("split panes", func(t *testing.T) {
		file := writeTestMarkdown(t, t.TempDir(), "split.md", "base\n")
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		if err := ctrl.OpenPath(file); err != nil {
			t.Fatal(err)
		}
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "changed\n")
		ctrl.SplitDual()
		win := ctrl.App().ActiveWindow()
		tab := win.ActiveTab()
		if tab == nil || len(tab.Root.PaneIDs()) != 2 {
			t.Fatalf("split dual panes = %d, want 2", len(tab.Root.PaneIDs()))
		}

		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 0 {
			t.Fatalf("closing one of two split panes prompted %d time(s)", len(*calls))
		}
		tab = ctrl.App().ActiveWindow().ActiveTab()
		if tab == nil || len(tab.Root.PaneIDs()) != 1 {
			t.Fatal("closing one split pane did not keep the remaining pane")
		}
		if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
			t.Fatal("remaining split view lost dirty state")
		}

		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 {
			t.Fatalf("closing the last split view prompted %d time(s), want 1", len(*calls))
		}
		if ctrl.App().ActiveWindow() == nil || ctrl.App().ActiveWindow().ActiveTab() == nil {
			t.Fatal("cancel did not keep the last view open")
		}
		if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
			t.Fatal("cancel cleared the dirty last view")
		}
	})

	t.Run("dual tabs", func(t *testing.T) {
		file := writeTestMarkdown(t, t.TempDir(), "tabs.md", "base\n")
		app, ctrl, host, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		if err := ctrl.OpenPath(file); err != nil {
			t.Fatal(err)
		}
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "changed\n")
		win := ctrl.App().ActiveWindow()
		if _, err := ctrl.App().NewTab(win.ID, key); err != nil {
			t.Fatal(err)
		}
		win = ctrl.App().ActiveWindow()
		if len(win.Tabs) != 2 {
			t.Fatalf("tabs = %d, want 2", len(win.Tabs))
		}
		inactiveID := ""
		for _, tab := range win.Tabs {
			if tab.ID != win.ActiveTabID {
				inactiveID = tab.ID
			}
		}
		if inactiveID == "" {
			t.Fatal("dual-tab fixture has no inactive duplicate tab")
		}

		host.closeTab(inactiveID)
		if len(*calls) != 0 {
			t.Fatalf("closing one duplicate tab prompted %d time(s)", len(*calls))
		}
		win = ctrl.App().ActiveWindow()
		if win == nil || len(win.Tabs) != 1 {
			t.Fatal("closing one duplicate tab did not leave the other")
		}
		if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
			t.Fatal("remaining tab lost dirty state")
		}

		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 1 {
			t.Fatalf("closing the last duplicate tab prompted %d time(s), want 1", len(*calls))
		}
		if ctrl.App().ActiveWindow() == nil {
			t.Fatal("cancel closed the last duplicate tab")
		}
	})

	t.Run("dual windows", func(t *testing.T) {
		file := writeTestMarkdown(t, t.TempDir(), "windows.md", "base\n")
		app, ctrl, host1, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		if err := ctrl.OpenPath(file); err != nil {
			t.Fatal(err)
		}
		key := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key, "changed\n")
		win1 := ctrl.App().ActiveWindow()
		win2, err := ctrl.NewWindow()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ctrl.App().NewTab(win2.ID, key); err != nil {
			t.Fatal(err)
		}
		host2 := app.newHost(win2.ID)

		ev1 := &mygo.CloseEvent{}
		app.handleWindowClose(host1, ev1)
		if ev1.DefaultPrevented() {
			t.Fatal("closing a window with a duplicate view in another window prompted")
		}
		app.windowClosed(win1.ID)
		if len(*calls) != 0 {
			t.Fatalf("duplicate window close prompted %d time(s)", len(*calls))
		}
		if doc := ctrl.Document(key); doc == nil || !doc.Dirty() {
			t.Fatal("closing the duplicate window lost dirty state")
		}

		ev2 := &mygo.CloseEvent{}
		app.handleWindowClose(host2, ev2)
		if !ev2.DefaultPrevented() || len(*calls) != 1 {
			t.Fatalf("last window close prevented=%v calls=%d", ev2.DefaultPrevented(), len(*calls))
		}
		if ctrl.App().Window(win2.ID) == nil {
			t.Fatal("cancel closed the last window")
		}
	})
}

func TestUnsavedCloseCleanDocsDoNotPrompt(t *testing.T) {
	t.Run("unedited untitled cmdW", func(t *testing.T) {
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		if len(*calls) != 0 {
			t.Fatalf("clean Untitled prompted %d time(s)", len(*calls))
		}
		if ctrl.App().ActiveWindow() != nil {
			t.Fatal("clean Untitled did not close")
		}
	})

	for _, path := range []struct {
		name string
		run  func(t *testing.T, app *App, host *windowHost, tabID string)
	}{
		{"cmdW", func(t *testing.T, app *App, host *windowHost, tabID string) {
			app.dispatchCommand(keymap.CmdClosePaneOrTab)
		}},
		{"tabX", func(t *testing.T, app *App, host *windowHost, tabID string) {
			host.closeTab(tabID)
		}},
		{"cmdShiftW", func(t *testing.T, app *App, host *windowHost, tabID string) {
			app.dispatchCommand(keymap.CmdCloseWindow)
		}},
	} {
		t.Run("clean saved "+path.name, func(t *testing.T) {
			file := writeTestMarkdown(t, t.TempDir(), "clean.md", "unchanged\n")
			app, ctrl, host, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
			if err := ctrl.OpenPath(file); err != nil {
				t.Fatal(err)
			}
			win := ctrl.App().ActiveWindow()
			winID, tabID := win.ID, win.ActiveTabID
			path.run(t, app, host, tabID)
			if len(*calls) != 0 {
				t.Fatalf("clean saved doc prompted %d time(s)", len(*calls))
			}
			if ctrl.App().Window(winID) != nil {
				t.Fatal("clean saved doc did not close")
			}
			if got := readTestFile(t, file); got != "unchanged\n" {
				t.Fatalf("clean close changed disk content to %q", got)
			}
		})
	}
}

func TestUnsavedCloseWindowMultiDirtyCancelSecond(t *testing.T) {
	t.Run("second tab cancels", func(t *testing.T) {
		dir := t.TempDir()
		a := writeTestMarkdown(t, dir, "a.md", "a0\n")
		b := writeTestMarkdown(t, dir, "b.md", "b0\n")
		index := 0
		var order []string
		app, ctrl, _, calls := newCloseConfirmApp(t, func(target DirtyCloseTarget) UnsavedChoice {
			order = append(order, target.Title)
			index++
			if index == 1 {
				return UnsavedSave
			}
			return UnsavedCancel
		}, nil)
		if err := ctrl.OpenPath(a); err != nil {
			t.Fatal(err)
		}
		if err := ctrl.OpenPath(b); err != nil {
			t.Fatal(err)
		}
		win := ctrl.App().ActiveWindow()
		if len(win.Tabs) != 2 {
			t.Fatalf("tabs = %d, want 2", len(win.Tabs))
		}
		keyA, keyB := win.Tabs[0].Root.DocKey, win.Tabs[1].Root.DocKey
		editTestDoc(t, ctrl, keyA, "a1\n")
		editTestDoc(t, ctrl, keyB, "b1\n")

		app.dispatchCommand(keymap.CmdCloseWindow)
		if len(*calls) != 2 {
			t.Fatalf("confirmation calls = %d, want 2", len(*calls))
		}
		if strings.Join(order, ",") != "a.md,b.md" {
			t.Fatalf("prompt order = %v, want deterministic tab order [a.md b.md]", order)
		}
		if ctrl.App().Window(win.ID) == nil {
			t.Fatal("second-tab cancel closed the window")
		}
		if got := ctrl.App().Window(win.ID); got == nil || len(got.Tabs) != 2 {
			t.Fatal("second-tab cancel dropped tabs from the window")
		}
		if got := readTestFile(t, a); got != "a1\n" {
			t.Fatalf("first tab save content = %q, want a1", got)
		}
		if got := readTestFile(t, b); got != "b0\n" {
			t.Fatalf("second tab disk content = %q, want b0", got)
		}
		if doc := ctrl.Document(keyB); doc == nil || !doc.Dirty() {
			t.Fatal("second-tab cancel lost its dirty state")
		}
	})

	t.Run("first tab cancels before second prompt", func(t *testing.T) {
		dir := t.TempDir()
		a := writeTestMarkdown(t, dir, "a.md", "a0\n")
		b := writeTestMarkdown(t, dir, "b.md", "b0\n")
		app, ctrl, _, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
		if err := ctrl.OpenPath(a); err != nil {
			t.Fatal(err)
		}
		if err := ctrl.OpenPath(b); err != nil {
			t.Fatal(err)
		}
		win := ctrl.App().ActiveWindow()
		for i, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				editTestDoc(t, ctrl, key, "changed "+string(rune('a'+i))+"\n")
			}
		}
		app.dispatchCommand(keymap.CmdCloseWindow)
		if len(*calls) != 1 {
			t.Fatalf("first cancel prompted %d time(s), want 1", len(*calls))
		}
		if ctrl.App().Window(win.ID) == nil {
			t.Fatal("first cancel closed the window")
		}
	})
}

func TestHotExitQuitDoesNotPromptAndRecovers(t *testing.T) {
	stateDir := t.TempDir()
	ctrl, err := NewController(Options{StateDir: stateDir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	var prompts atomic.Int64
	app := NewApp(ctrl, AppOptions{ForceLight: true, Headless: true,
		ConfirmUnsaved: func(*mygo.Window, DirtyCloseTarget) UnsavedChoice {
			prompts.Add(1)
			return UnsavedCancel
		}})
	key := ctrl.ActiveKey()
	editTestDoc(t, ctrl, key, "hot exit body\n")
	app.Close()
	if got := prompts.Load(); got != 0 {
		t.Fatalf("App.Close prompted %d time(s), want 0", got)
	}

	restored, err := NewController(Options{StateDir: stateDir, Language: i18n.LangEN})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close() }()
	doc := restored.Document(key)
	if doc == nil {
		t.Fatalf("restored hot-exit draft %q is missing", key)
	}
	if got := doc.Doc.Source(); got != "hot exit body\n" {
		t.Fatalf("restored content = %q", got)
	}
	if !doc.Dirty() {
		t.Fatal("restored hot-exit draft is not dirty")
	}
}

func TestWindowCloseSkipsConfirmationWhileQuitting(t *testing.T) {
	app, ctrl, host, calls := newCloseConfirmApp(t, func(DirtyCloseTarget) UnsavedChoice { return UnsavedCancel }, nil)
	key := ctrl.ActiveKey()
	editTestDoc(t, ctrl, key, "quit body\n")
	app.closing.Store(true)
	ev := &mygo.CloseEvent{}
	app.handleWindowClose(host, ev)
	if ev.DefaultPrevented() {
		t.Fatal("quit closed window confirmation was prevented")
	}
	if len(*calls) != 0 {
		t.Fatalf("quit prompted %d time(s), want 0", len(*calls))
	}
	if len(draftKeys(t, ctrl)) == 0 {
		t.Fatal("quit window close did not flush the Hot Exit draft")
	}
}

func TestUnsavedCloseCopyAndButtonMapping(t *testing.T) {
	for _, key := range []i18n.Key{i18n.DialogUnsavedTitle, i18n.DialogUnsavedMessage, i18n.DialogUnsavedDetail,
		i18n.DialogUnsavedMultiple, i18n.DialogDontSave, i18n.DialogSave, i18n.DialogCancel} {
		if !i18n.Has(key) {
			t.Fatalf("i18n key %s missing from one dictionary", key)
		}
		if strings.TrimSpace(i18n.T(i18n.LangEN, key)) == "" || strings.TrimSpace(i18n.T(i18n.LangZH, key)) == "" {
			t.Fatalf("i18n key %s has an empty translation", key)
		}
	}
	for _, lang := range []i18n.Lang{i18n.LangEN, i18n.LangZH} {
		if got := i18n.T(lang, i18n.DialogUnsavedMessage); !strings.Contains(got, "%s") {
			t.Fatalf("%s unsaved message lacks document placeholder: %q", lang, got)
		}
	}
	if got := unsavedChoiceFromButton(0); got != UnsavedSave {
		t.Fatalf("button 0 = %v, want Save", got)
	}
	if got := unsavedChoiceFromButton(2); got != UnsavedDiscard {
		t.Fatalf("button 2 = %v, want Discard", got)
	}
	for _, button := range []int{1, -1, 99} {
		if got := unsavedChoiceFromButton(button); got != UnsavedCancel {
			t.Fatalf("button %d = %v, want Cancel", button, got)
		}
	}
}

func TestUnsavedCloseReentrantEntriesBlocked(t *testing.T) {
	type capture struct {
		windowOpen     bool
		tabCount       int
		dirtyTabOpen   bool
		cleanTabOpen   bool
		dirtyDoc       bool
		eventPrevented bool
	}
	tests := []struct {
		name           string
		wantPrevented  bool
		postCloseClean bool
		reenter        func(app *App, host *windowHost, cleanTabID string, cap *capture)
	}{
		{
			name: "cmdW",
			reenter: func(app *App, _ *windowHost, _ string, _ *capture) {
				app.dispatchCommand(keymap.CmdClosePaneOrTab)
			},
		},
		{
			name: "cmdShiftW",
			reenter: func(app *App, _ *windowHost, _ string, _ *capture) {
				app.dispatchCommand(keymap.CmdCloseWindow)
			},
		},
		{
			name:           "closeTabClean",
			postCloseClean: true,
			reenter: func(_ *App, host *windowHost, cleanTabID string, _ *capture) {
				host.closeTab(cleanTabID)
			},
		},
		{
			name:          "handleWindowClose",
			wantPrevented: true,
			reenter: func(app *App, host *windowHost, _ string, cap *capture) {
				ev := &mygo.CloseEvent{}
				app.handleWindowClose(host, ev)
				cap.eventPrevented = ev.DefaultPrevented()
				if !cap.eventPrevented {
					app.windowClosed(host.id)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cleanPath := writeTestMarkdown(t, dir, "clean.md", "clean\n")
			dirtyPath := writeTestMarkdown(t, dir, "dirty.md", "old\n")

			var (
				app        *App
				ctrl       *Controller
				host       *windowHost
				calls      *[]DirtyCloseTarget
				cleanTabID string
				dirtyTabID string
				dirtyKey   string
			)
			var reentered atomic.Bool
			var cap capture
			choice := func(DirtyCloseTarget) UnsavedChoice {
				if reentered.CompareAndSwap(false, true) {
					tc.reenter(app, host, cleanTabID, &cap)
					if win := ctrl.App().Window(host.id); win != nil {
						cap.windowOpen = true
						cap.tabCount = len(win.Tabs)
						cap.dirtyTabOpen = tabByID(win, dirtyTabID) != nil
						cap.cleanTabOpen = tabByID(win, cleanTabID) != nil
					}
					if doc := ctrl.Document(dirtyKey); doc != nil && doc.Dirty() {
						cap.dirtyDoc = true
					}
					return UnsavedCancel
				}
				return UnsavedDiscard
			}
			app, ctrl, host, calls = newCloseConfirmApp(t, choice, func(string) (string, error) {
				return "", errors.New("unexpected save-as")
			})
			if err := ctrl.OpenPath(cleanPath); err != nil {
				t.Fatal(err)
			}
			cleanWin := ctrl.App().ActiveWindow()
			if cleanWin == nil {
				t.Fatal("no active window after opening clean tab")
			}
			cleanTabID = cleanWin.ActiveTabID
			if err := ctrl.OpenPath(dirtyPath); err != nil {
				t.Fatal(err)
			}
			win := ctrl.App().ActiveWindow()
			if win == nil {
				t.Fatal("no active window after opening dirty tab")
			}
			if len(win.Tabs) != 2 || win.ActiveTabID == cleanTabID {
				t.Fatalf("fixture tabs = %d, active=%q clean=%q", len(win.Tabs), win.ActiveTabID, cleanTabID)
			}
			dirtyTabID = win.ActiveTabID
			dirtyKey = ctrl.ActiveKey()
			editTestDoc(t, ctrl, dirtyKey, "new\n")

			app.dispatchCommand(keymap.CmdClosePaneOrTab)

			if len(*calls) != 1 {
				t.Fatalf("confirmation calls = %d, want 1", len(*calls))
			}
			if !cap.windowOpen || cap.tabCount != 2 || !cap.dirtyTabOpen || !cap.cleanTabOpen || !cap.dirtyDoc {
				t.Fatalf("re-entrant close mutated window during confirmation: %+v", cap)
			}
			if tc.wantPrevented && !cap.eventPrevented {
				t.Fatal("re-entrant window close was not prevented")
			}
			if host.confirming.Load() || app.confirming.Load() {
				t.Fatal("close guard remained held after confirmation")
			}
			if host.allowClose.Load() {
				t.Fatal("re-entrant close marked the window allowed to close")
			}
			gotWin := ctrl.App().Window(host.id)
			if gotWin == nil || tabByID(gotWin, dirtyTabID) == nil || tabByID(gotWin, cleanTabID) == nil {
				t.Fatal("re-entrant close closed a tab or the window")
			}
			if doc := ctrl.Document(dirtyKey); doc == nil || !doc.Dirty() {
				t.Fatal("dirty document lost its dirty state")
			}
			if got := readTestFile(t, dirtyPath); got != "old\n" {
				t.Fatalf("dirty file changed to %q", got)
			}
			if got := readTestFile(t, cleanPath); got != "clean\n" {
				t.Fatalf("clean file changed to %q", got)
			}
			if tc.postCloseClean {
				host.closeTab(cleanTabID)
				gotWin = ctrl.App().Window(host.id)
				if gotWin == nil || tabByID(gotWin, cleanTabID) != nil {
					t.Fatal("clean tab did not close after confirmation guard released")
				}
			}
		})
	}
}

func TestUnsavedCloseSaveAsReentryBlocked(t *testing.T) {
	out := filepath.Join(t.TempDir(), "saved.md")
	var (
		app          *App
		ctrl         *Controller
		host         *windowHost
		calls        *[]DirtyCloseTarget
		windowID     string
		tabID        string
		confirmCalls int
		saveAsCalls  int
		promptsInSA  int
		reentered    bool
		tabOpen      bool
		docDirty     bool
	)
	choice := func(DirtyCloseTarget) UnsavedChoice {
		confirmCalls++
		if confirmCalls > 1 {
			return UnsavedCancel
		}
		return UnsavedSave
	}
	saveAs := func(key string) (string, error) {
		saveAsCalls++
		reentered = true
		app.dispatchCommand(keymap.CmdClosePaneOrTab)
		promptsInSA = confirmCalls
		win := ctrl.App().Window(windowID)
		tabOpen = win != nil && tabByID(win, tabID) != nil
		doc := ctrl.Document(key)
		docDirty = doc != nil && doc.Dirty()
		return out, nil
	}
	app, ctrl, host, calls = newCloseConfirmApp(t, choice, saveAs)
	key := ctrl.ActiveKey()
	win := ctrl.App().ActiveWindow()
	if win == nil {
		t.Fatal("no active window")
	}
	windowID, tabID = win.ID, win.ActiveTabID
	editTestDoc(t, ctrl, key, "# reentry during save as\n")

	app.dispatchCommand(keymap.CmdClosePaneOrTab)

	if !reentered || saveAsCalls != 1 {
		t.Fatalf("saveAs reentry=%v calls=%d, want invoked once", reentered, saveAsCalls)
	}
	if confirmCalls != 1 || promptsInSA != 1 || len(*calls) != 1 {
		t.Fatalf("confirmation calls total=%d duringSaveAs=%d recorded=%d, want 1", confirmCalls, promptsInSA, len(*calls))
	}
	if !tabOpen || !docDirty {
		t.Fatalf("re-entrant close mutated tab during save-as: tabOpen=%v dirty=%v", tabOpen, docDirty)
	}
	if got := readTestFile(t, out); got != "# reentry during save as\n" {
		t.Fatalf("saved content = %q", got)
	}
	if ctrl.App().Window(windowID) != nil || ctrl.Document(key) != nil {
		t.Fatal("save-and-close flow did not finish closing the tab")
	}
	if draftKeys(t, ctrl)[key] {
		t.Fatal("save-and-close left a draft snapshot behind")
	}
	if host.confirming.Load() || app.confirming.Load() {
		t.Fatal("close confirmation guard remained held")
	}
}

func TestUnsavedCloseGuardReleasesAfterChoice(t *testing.T) {
	tests := []struct {
		name  string
		first UnsavedChoice
	}{
		{"cancel", UnsavedCancel},
		{"dontSave", UnsavedDiscard},
		{"save", UnsavedSave},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pathA := writeTestMarkdown(t, dir, "a.md", "a0\n")
			pathB := writeTestMarkdown(t, dir, "b.md", "b0\n")
			confirmCalls := 0
			saveAsCalls := 0
			choice := func(DirtyCloseTarget) UnsavedChoice {
				confirmCalls++
				if confirmCalls == 1 {
					return tc.first
				}
				return UnsavedDiscard
			}
			saveAs := func(string) (string, error) {
				saveAsCalls++
				return "", errors.New("unexpected save-as")
			}
			app, ctrl, host, calls := newCloseConfirmApp(t, choice, saveAs)
			if err := ctrl.OpenPath(pathA); err != nil {
				t.Fatal(err)
			}
			if err := ctrl.OpenPath(pathB); err != nil {
				t.Fatal(err)
			}
			win := ctrl.App().ActiveWindow()
			if win == nil || len(win.Tabs) != 2 {
				t.Fatal("fixture did not open two tabs")
			}
			winID := win.ID
			tabA, tabB := win.Tabs[0].ID, win.Tabs[1].ID
			keyA, keyB := win.Tabs[0].Root.DocKey, win.Tabs[1].Root.DocKey
			editTestDoc(t, ctrl, keyA, "a1\n")
			editTestDoc(t, ctrl, keyB, "b1\n")

			app.dispatchCommand(keymap.CmdClosePaneOrTab)
			if confirmCalls != 1 || len(*calls) != 1 {
				t.Fatalf("first close confirmations = %d/%d, want 1", confirmCalls, len(*calls))
			}
			if host.confirming.Load() || app.confirming.Load() {
				t.Fatal("guard remained held after first confirmation")
			}
			gotWin := ctrl.App().Window(winID)
			switch tc.first {
			case UnsavedCancel:
				if gotWin == nil || len(gotWin.Tabs) != 2 || tabByID(gotWin, tabA) == nil || tabByID(gotWin, tabB) == nil {
					t.Fatal("cancel did not keep both tabs open")
				}
				if doc := ctrl.Document(keyB); doc == nil || !doc.Dirty() {
					t.Fatal("cancel cleared the active draft")
				}
				if got := readTestFile(t, pathB); got != "b0\n" {
					t.Fatalf("cancel changed disk content to %q", got)
				}
			case UnsavedDiscard:
				if gotWin == nil || len(gotWin.Tabs) != 1 || tabByID(gotWin, tabA) == nil || tabByID(gotWin, tabB) != nil {
					t.Fatal("don't save did not close only the active tab")
				}
				if doc := ctrl.Document(keyB); doc != nil && doc.Dirty() {
					t.Fatal("don't save left the discarded tab dirty")
				}
				if got := readTestFile(t, pathB); got != "b0\n" {
					t.Fatalf("don't save changed disk content to %q", got)
				}
			case UnsavedSave:
				if gotWin == nil || len(gotWin.Tabs) != 1 || tabByID(gotWin, tabA) == nil || tabByID(gotWin, tabB) != nil {
					t.Fatal("save did not close only the active tab")
				}
				if got := readTestFile(t, pathB); got != "b1\n" {
					t.Fatalf("saved content = %q", got)
				}
			}
			if saveAsCalls != 0 {
				t.Fatalf("saved file close opened Save As %d time(s)", saveAsCalls)
			}

			app.dispatchCommand(keymap.CmdClosePaneOrTab)
			if confirmCalls != 2 || len(*calls) != 2 {
				t.Fatalf("second close confirmations = %d/%d, want 2", confirmCalls, len(*calls))
			}
			if host.confirming.Load() || app.confirming.Load() {
				t.Fatal("guard remained held after second confirmation")
			}
			gotWin = ctrl.App().Window(winID)
			if tc.first == UnsavedCancel {
				if (*calls)[1].Key != keyB {
					t.Fatalf("second confirmation key = %q, want %q", (*calls)[1].Key, keyB)
				}
				if gotWin == nil || len(gotWin.Tabs) != 1 || tabByID(gotWin, tabA) == nil || tabByID(gotWin, tabB) != nil {
					t.Fatal("second Cmd+W did not close the active tab after cancel")
				}
				if doc := ctrl.Document(keyA); doc == nil || !doc.Dirty() || doc.Doc.Source() != "a1\n" {
					t.Fatal("second Cmd+W unexpectedly discarded the other tab")
				}
				if got := readTestFile(t, pathA); got != "a0\n" {
					t.Fatalf("other tab disk content = %q, want a0", got)
				}
			} else {
				if (*calls)[1].Key != keyA {
					t.Fatalf("second confirmation key = %q, want %q", (*calls)[1].Key, keyA)
				}
				if gotWin != nil {
					t.Fatal("second Cmd+W did not close the last tab/window")
				}
				if got := readTestFile(t, pathA); got != "a0\n" {
					t.Fatalf("second Cmd+W changed disk content to %q", got)
				}
			}
		})
	}
}

func TestUnsavedCloseGuardIsPerWindow(t *testing.T) {
	t.Run("nested confirmation", func(t *testing.T) {
		ctrl := testController(t)
		win1 := ctrl.App().ActiveWindow()
		if win1 == nil {
			t.Fatal("no initial window")
		}
		key1 := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key1, "window one\n")
		win2, err := ctrl.NewWindow()
		if err != nil {
			t.Fatal(err)
		}
		key2 := ctrl.ActiveKey()
		editTestDoc(t, ctrl, key2, "window two\n")
		if key1 == key2 {
			t.Fatalf("windows share draft key %q", key1)
		}

		var (
			app         *App
			host1       *windowHost
			host2       *windowHost
			order       []string
			nestedEvent *mygo.CloseEvent
			nested      bool
		)
		confirm := func(_ *mygo.Window, target DirtyCloseTarget) UnsavedChoice {
			order = append(order, target.Key)
			if target.Key == key1 && !nested {
				nested = true
				nestedEvent = &mygo.CloseEvent{}
				app.handleWindowClose(host2, nestedEvent)
			}
			return UnsavedDiscard
		}
		app = NewApp(ctrl, AppOptions{ForceLight: true, Headless: true, ConfirmUnsaved: confirm,
			SaveAs: func(string) (string, error) { return "", errors.New("unexpected save-as") }})
		t.Cleanup(func() { app.Close() })
		host1 = app.newHost(win1.ID)
		host2 = app.newHost(win2.ID)

		ev1 := &mygo.CloseEvent{}
		app.handleWindowClose(host1, ev1)
		if ev1.DefaultPrevented() {
			t.Fatal("outer window close was prevented")
		}
		if nestedEvent == nil || nestedEvent.DefaultPrevented() {
			t.Fatal("nested window confirmation was blocked")
		}
		if len(order) != 2 || order[0] != key1 || order[1] != key2 {
			t.Fatalf("confirmation order = %v, want [%s %s]", order, key1, key2)
		}
		if !host1.allowClose.Load() || !host2.allowClose.Load() {
			t.Fatal("nested window close did not finish confirmation")
		}
		if host1.confirming.Load() || host2.confirming.Load() {
			t.Fatal("window guard remained held after nested confirmations")
		}
		app.windowClosed(win1.ID)
		app.windowClosed(win2.ID)
		if len(ctrl.Snapshot()) != 0 {
			t.Fatalf("windows remain after nested close: %d", len(ctrl.Snapshot()))
		}
	})

	t.Run("concurrent confirmation", func(t *testing.T) {
		ctrl := testController(t)
		win1 := ctrl.App().ActiveWindow()
		if win1 == nil {
			t.Fatal("no initial window")
		}
		win2, err := ctrl.NewWindow()
		if err != nil {
			t.Fatal(err)
		}

		var enteredCount atomic.Int64
		entered := make(chan struct{}, 2)
		release := make(chan struct{})
		confirm := func(_ *mygo.Window, _ DirtyCloseTarget) UnsavedChoice {
			enteredCount.Add(1)
			entered <- struct{}{}
			<-release
			return UnsavedCancel
		}
		app := NewApp(ctrl, AppOptions{ForceLight: true, Headless: true, ConfirmUnsaved: confirm,
			SaveAs: func(string) (string, error) { return "", errors.New("unexpected save-as") }})
		t.Cleanup(func() { app.Close() })
		host1 := app.newHost(win1.ID)
		host2 := app.newHost(win2.ID)

		results := make(chan bool, 2)
		targets := []DirtyCloseTarget{{Key: "synthetic", Title: "synthetic"}}
		go func() { results <- app.confirmCloseTargets(host1, targets) }()
		go func() { results <- app.confirmCloseTargets(host2, targets) }()

		bothEntered := true
	waitEntered:
		for i := 0; i < 2; i++ {
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				bothEntered = false
				break waitEntered
			}
		}
		close(release)
		allReturned := true
	waitResults:
		for i := 0; i < 2; i++ {
			select {
			case got := <-results:
				if got {
					allReturned = false
				}
			case <-time.After(2 * time.Second):
				allReturned = false
				break waitResults
			}
		}
		if !bothEntered {
			t.Fatalf("concurrent confirmations entered = %d, want 2", enteredCount.Load())
		}
		if !allReturned {
			t.Fatal("concurrent confirmation did not return Cancel=false for both windows")
		}
		if enteredCount.Load() != 2 {
			t.Fatalf("confirmation calls = %d, want 2", enteredCount.Load())
		}
		if host1.confirming.Load() || host2.confirming.Load() {
			t.Fatal("window guard remained held after concurrent confirmations")
		}
		app.windowClosed(win1.ID)
		app.windowClosed(win2.ID)
	})
}

func TestUnsavedCloseNilHostGuardBlocksReentry(t *testing.T) {
	var (
		app         *App
		calls       *[]DirtyCloseTarget
		reentered   atomic.Bool
		nestedEmpty bool
		nestedDirty bool
	)
	choice := func(DirtyCloseTarget) UnsavedChoice {
		if reentered.CompareAndSwap(false, true) {
			nestedEmpty = app.confirmCloseTargets(nil, nil)
			nestedDirty = app.confirmCloseTargets(nil, []DirtyCloseTarget{{Key: "nested", Title: "nested"}})
		}
		return UnsavedCancel
	}
	app, _, _, calls = newCloseConfirmApp(t, choice, nil)
	targets := []DirtyCloseTarget{{Key: "outer", Title: "outer"}}

	if app.confirmCloseTargets(nil, targets) {
		t.Fatal("Cancel confirmation returned true")
	}
	if nestedEmpty || nestedDirty {
		t.Fatalf("nil-host re-entrant close passed: empty=%v dirty=%v", nestedEmpty, nestedDirty)
	}
	if len(*calls) != 1 {
		t.Fatalf("confirmation calls = %d, want 1", len(*calls))
	}
	if app.confirming.Load() {
		t.Fatal("app guard remained held after confirmation")
	}
	if !app.confirmCloseTargets(nil, nil) {
		t.Fatal("empty targets after confirmation should return true")
	}
	if app.confirming.Load() {
		t.Fatal("empty targets leaked the app guard")
	}
	if app.confirmCloseTargets(nil, targets) {
		t.Fatal("Cancel returned true after guard release")
	}
	if len(*calls) != 2 {
		t.Fatalf("confirmation calls after release = %d, want 2", len(*calls))
	}
}
