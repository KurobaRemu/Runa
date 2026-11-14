package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func clickMenuItem(t *testing.T, s *shell, menu, label string) {
	t.Helper()
	for _, item := range s.buildMenu().Items() {
		if item.Label != menu {
			continue
		}
		for _, sub := range item.Submenu {
			if sub.Label == label {
				if sub.Click == nil {
					t.Fatalf("%s > %s has no click handler", menu, label)
				}
				sub.Click(sub, nil)
				return
			}
		}
	}
	t.Fatalf("%s > %s is not in the menu", menu, label)
}

// TestMenuUndoRoutesLikeShortcut holds the menu item to the keyboard's
// result: undo after Enter must discard the pending paragraph and reveal it
// again, not take back the Enter itself.
func TestMenuUndoRoutesLikeShortcut(t *testing.T) {
	run := func(useMenu bool) string {
		s := newShell("", "alpha\n")
		tt := ui.NewTester(s.view, 900, 640)
		tt.Frame()
		point := richtext.SourcePoint{Offset: 6, Affinity: richtext.BoundaryDownstream}
		s.doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Type("X")
		tt.Frame()
		if useMenu {
			clickMenuItem(t, s, "Edit", "Undo")
		} else {
			tt.Key(cmdMod(), ui.KeyZ)
		}
		tt.Frame()
		tt.Type("Y")
		tt.Frame()
		return s.doc.Source()
	}
	shortcut := run(false)
	menu := run(true)
	if menu != shortcut {
		t.Fatalf("menu undo produced %q; Cmd+Z produced %q", menu, shortcut)
	}
	if !strings.Contains(menu, "alpha\n\nY") {
		t.Fatalf("Y went to the wrong paragraph: %q", menu)
	}
}

// TestMenuBoldRefusesInlineCode holds the Format menu to the view's
// judgement: a format is refused inside a code span, as Cmd+B does.
func TestMenuBoldRefusesInlineCode(t *testing.T) {
	s := newShell("", "alpha `code` omega\n")
	tt := ui.NewTester(s.view, 900, 640)
	tt.Frame()
	s.doc.SetSourceSelection(richtext.SourceSelection{
		Anchor: richtext.SourcePoint{Offset: 7, Affinity: richtext.BoundaryUpstream},
		Caret:  richtext.SourcePoint{Offset: 11, Affinity: richtext.BoundaryDownstream},
	})
	tt.Frame()
	clickMenuItem(t, s, "Format", "Bold")
	tt.Frame()
	if got := s.doc.Source(); got != "alpha `code` omega\n" {
		t.Fatalf("menu Bold formatted inside inline code: %q", got)
	}
}

// TestMenuLinkRoutesLikeShortcut checks the Hyperlink item against Cmd+K.
// Inserting the link is the view's decision, so both must produce the same
// bytes for the same selection.
func TestMenuLinkRoutesLikeShortcut(t *testing.T) {
	run := func(useMenu bool) string {
		s := newShell("", "alpha beta\n")
		tt := ui.NewTester(s.view, 900, 640)
		tt.Frame()
		s.doc.SetSourceSelection(richtext.SourceSelection{
			Anchor: richtext.SourcePoint{Offset: 0, Affinity: richtext.BoundaryUpstream},
			Caret:  richtext.SourcePoint{Offset: 5, Affinity: richtext.BoundaryDownstream},
		})
		tt.Frame()
		if useMenu {
			clickMenuItem(t, s, "Format", "Hyperlink")
		} else {
			tt.Key(cmdMod(), ui.KeyK)
		}
		tt.Frame()
		return s.doc.Source()
	}
	shortcut := run(false)
	menu := run(true)
	if menu != shortcut {
		t.Fatalf("menu Hyperlink produced %q; Cmd+K produced %q", menu, shortcut)
	}
	if !strings.HasPrefix(menu, "[alpha]()") {
		t.Fatalf("menu Hyperlink produced %q", menu)
	}
}

// TestMenuBoldRoutesLikeShortcut checks the positive path too: the menu item
// must format what Cmd+B formats.
func TestMenuBoldRoutesLikeShortcut(t *testing.T) {
	run := func(useMenu bool) string {
		s := newShell("", "alpha beta\n")
		tt := ui.NewTester(s.view, 900, 640)
		tt.Frame()
		s.doc.SetSourceSelection(richtext.SourceSelection{
			Anchor: richtext.SourcePoint{Offset: 0, Affinity: richtext.BoundaryUpstream},
			Caret:  richtext.SourcePoint{Offset: 5, Affinity: richtext.BoundaryDownstream},
		})
		tt.Frame()
		if useMenu {
			clickMenuItem(t, s, "Format", "Bold")
		} else {
			tt.Key(cmdMod(), ui.KeyB)
		}
		tt.Frame()
		return s.doc.Source()
	}
	shortcut := run(false)
	menu := run(true)
	if menu != shortcut {
		t.Fatalf("menu Bold produced %q; Cmd+B produced %q", menu, shortcut)
	}
	if !strings.HasPrefix(menu, "**alpha** beta") {
		t.Fatalf("menu Bold produced %q", menu)
	}
}

// TestFormatMenuTakesNoAccelerator keeps Format items off menu key
// equivalents so macOS routes the shortcut to the editor view instead of
// invoking editCommand directly before transient block preparation.
func TestFormatMenuTakesNoAccelerator(t *testing.T) {
	s := newShell("", "alpha\n")
	menu := s.buildMenu()
	var items []*mygo.MenuItem
	for _, item := range menu.Items() {
		if item.Label == "Format" {
			items = item.Submenu
		}
	}
	if len(items) == 0 {
		t.Fatal("Format is empty")
	}
	for _, it := range items {
		if it.Accelerator != "" {
			t.Errorf("Format > %s takes %q; the view's key must reach the view", it.Label, it.Accelerator)
		}
		if it.Click == nil {
			t.Errorf("Format > %s has no click handler", it.Label)
		}
	}
}

// TestCmdIKeepsTheEmptyParagraph verifies Cmd+I after an Enter that opens an
// empty paragraph above a code block materializes the paragraph and inserts
// italic markers inside it.
func TestCmdIKeepsTheEmptyParagraph(t *testing.T) {
	s := newShell("", "```go\nalpha\n```\n")
	tt := ui.NewTester(s.view, 900, 640)
	tt.Frame()
	s.doc.SetSelection(15, 15)
	tt.Frame()
	tt.Type("- ")
	tt.Type("pger")
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(cmdMod(), ui.KeyI)
	tt.Frame()
	if got, want := s.doc.Source(), "\n\n**\n\n```go\nalpha- pger\n```\n"; got != want {
		t.Fatalf("Cmd+I produced %q; want %q", got, want)
	}
}
