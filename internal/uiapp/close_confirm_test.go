package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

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
