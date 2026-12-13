package keymap

import (
	"strings"
	"testing"
)

func TestNoShortcutConflictsDefault(t *testing.T) {
	km := Default()
	if err := km.Validate(); err != nil {
		t.Fatalf("default keymap has conflicts: %v", err)
	}
	cases := []struct {
		key  Key
		want CommandID
	}{
		{K(ModCmd|ModShift, "T"), CmdReopenClosedTab},
		{K(ModCmd, "P"), CmdQuickOpen},
		{K(ModCmd|ModShift, "O"), CmdQuickOpen},
		{K(ModCmd|ModAlt, "/"), CmdSplitDualMode},
		{K(ModCmd, "\\"), CmdToggleSidebar},
		{K(ModCmd, ","), CmdPreferences},
	}
	for _, tc := range cases {
		got, ok := km.Lookup(tc.key, ScopeGlobal)
		if !ok || got != tc.want {
			t.Fatalf("Lookup(%s) = %s, %v; want %s", km.FormatKey(tc.key), got, ok, tc.want)
		}
	}
	if got := km.FormatKey(K(ModCmd|ModShift, "P")); got != "⌘⇧P" {
		t.Fatalf("FormatKey = %q, want ⌘⇧P", got)
	}
	if got := km.FormatCommand(CmdSplitDualMode); got != "⌘⌥/" {
		t.Fatalf("dual shortcut = %q, want ⌘⌥/", got)
	}
	if got := km.FormatCommand(CmdToggleSidebar); got != `⌘\` {
		t.Fatalf("sidebar shortcut = %q, want ⌘\\", got)
	}
	if err := New(nil).Validate(); err != nil {
		t.Fatalf("empty keymap: %v", err)
	}
}

func TestNoShortcutConflictsRejectsOverlaps(t *testing.T) {
	overlap := New([]Binding{
		{Command: CmdSave, Key: K(ModCmd, "S"), Scope: ScopeGlobal},
		{Command: CmdSaveAs, Key: K(ModCmd, "S"), Scope: ScopeEditor},
	})
	if err := overlap.Validate(); err == nil {
		t.Fatal("global/editor duplicate was accepted")
	}
	same := New([]Binding{
		{Command: CmdFind, Key: K(ModCmd, "F"), Scope: ScopeEditor},
		{Command: CmdFindReplace, Key: K(ModCmd, "F"), Scope: ScopeEditor},
	})
	if err := same.Validate(); err == nil {
		t.Fatal("same-scope duplicate was accepted")
	}
	separate := New([]Binding{
		{Command: CmdFind, Key: K(ModCmd, "F"), Scope: ScopeEditor},
		{Command: CmdCommandPalette, Key: K(ModCmd, "F"), Scope: ScopePalette},
	})
	if err := separate.Validate(); err != nil {
		t.Fatalf("non-overlapping scopes were rejected: %v", err)
	}
}

func TestFuzzySearchBilingual(t *testing.T) {
	km := Default()
	first := func(query, lang string) CommandID {
		results := km.Search(query, lang)
		if len(results) == 0 {
			return ""
		}
		return results[0].ID
	}
	if got := first("quick", "en"); got != CmdQuickOpen {
		t.Fatalf("search quick = %s, want %s", got, CmdQuickOpen)
	}
	if got := first("快速", "zh-Hans"); got != CmdQuickOpen {
		t.Fatalf("search 快速 = %s, want %s", got, CmdQuickOpen)
	}
	if got := first("split", "en"); got != CmdSplitDualMode && got != CmdSplitRight && got != CmdSplitDown {
		t.Fatalf("search split = %s", got)
	}
	if got := first("pref", "en"); got != CmdPreferences {
		t.Fatalf("search pref = %s, want %s", got, CmdPreferences)
	}
	if got := first("zzzz-no-such-command", "en"); got != "" {
		t.Fatalf("nonsense query matched %s", got)
	}
	if results := km.Search("", "zh-Hans"); len(results) != len(km.Commands()) {
		t.Fatalf("empty query = %d results, want %d", len(results), len(km.Commands()))
	}
	for _, result := range km.Search("split", "zh-Hans") {
		if !strings.Contains(result.TitleZH, "分屏") && !strings.Contains(result.Title, "Split") {
			t.Fatalf("split result has unrelated title: %+v", result)
		}
	}
}

func TestCommandRegistryAndMenus(t *testing.T) {
	km := Default()
	commands := km.Commands()
	if len(commands) < 25 {
		t.Fatalf("command catalog has %d entries", len(commands))
	}
	seen := map[CommandID]bool{}
	for _, command := range commands {
		if command.Title == "" || command.TitleZH == "" {
			t.Fatalf("command %s lacks a bilingual title", command.ID)
		}
		if seen[command.ID] {
			t.Fatalf("duplicate command %s", command.ID)
		}
		seen[command.ID] = true
	}
	for _, id := range []CommandID{
		CmdNewTab, CmdNewWindow, CmdOpenFile, CmdOpenFolder, CmdSave, CmdSaveAs, CmdExportHTML, CmdExportPDF,
		CmdClosePaneOrTab, CmdCloseWindow, CmdReopenClosedTab, CmdSplitRight,
		CmdSplitDown, CmdSplitDualMode, CmdQuickOpen, CmdJumpHeading,
		CmdCommandPalette, CmdGlobalSearch, CmdFind, CmdFindReplace,
		CmdToggleSidebar, CmdSidebarFiles, CmdSidebarOutline, CmdToggleSourceMode,
		CmdToggleTypewriter, CmdToggleFocusMode, CmdPreferences, CmdZoomIn,
		CmdZoomOut, CmdZoomReset,
	} {
		if !seen[id] {
			t.Fatalf("command %s missing from registry", id)
		}
	}
	menus := km.Menu()
	if len(menus) < 7 {
		t.Fatalf("menus = %d", len(menus))
	}
	total := 0
	for _, menu := range menus {
		if menu.Title == "" || menu.TitleZH == "" || len(menu.Items) == 0 {
			t.Fatalf("bad menu %+v", menu)
		}
		total += len(menu.Items)
	}
	if total < 20 {
		t.Fatalf("menu items = %d", total)
	}
	// Bindings are immutable: mutating the copy does not change the keymap.
	bindings := km.Bindings()
	if len(bindings) == 0 || len(km.Bindings()) == 0 {
		t.Fatal("no bindings")
	}
	bindings[0].Command = CmdQuickOpen
	if km.Bindings()[0].Command != CmdNewTab {
		t.Fatal("keymap bindings are not immutable")
	}
}
