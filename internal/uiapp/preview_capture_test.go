package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func previewWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"spec.md": "testdata/sample.md", "README.md": "testdata/README.md", "notes/2026-12-12.md": "testdata/notes.md"}
	for target, source := range files {
		data, err := samples.ReadFile(source)
		if err != nil { t.Fatal(err) }
		path := filepath.Join(root, target)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { t.Fatal(err) }
		if err := os.WriteFile(path, data, 0o644); err != nil { t.Fatal(err) }
	}
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil { t.Fatal(err) }
	return root
}

func previewWide(t *testing.T, dark bool) *ui.Tester {
	t.Helper()
	controller := testController(t)
	root := previewWorkspace(t)
	if err := controller.OpenFolder(root); err != nil { t.Fatal(err) }
	for _, name := range []string{"spec.md", "README.md"} {
		if err := controller.OpenPath(filepath.Join(root, name)); err != nil { t.Fatal(err) }
	}
	if tree := controller.Tree(); tree != nil {
		_ = tree.Expand("notes")
		tree.SetGitStatus(map[string]workspace.GitStatus{"spec.md": workspace.GitModified,
			"README.md": workspace.GitAdded, "notes/2026-12-12.md": workspace.GitUntracked})
	}
	app := NewApp(controller, AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	win := controller.App().ActiveWindow()
	win.Sidebar.Visible, win.Sidebar.Panel = true, shell.SidebarFiles
	controller.ActivateTab(win.Tabs[0].ID)
	controller.SplitDual()
	if tab := win.ActiveTab(); tab != nil { if leaf := tab.FocusedLeaf(); leaf != nil { if md := controller.Document(leaf.DocKey); md != nil { md.Doc.SetSourceSelection(richtext.SourceSelection{}); md.Doc.ScrollToParagraph(0, richtext.ScrollStart) } } }
	host := app.newHost(win.ID)
	tester := ui.NewTester(host.view, 1200, 800)
	if dark {
		host.ctx.Post(func() { app.toggleTheme() })
		tester.Frame()
		for i := 0; i < 80 && app.tr != nil; i++ { tester.Advance(10 * time.Millisecond) }
	}
	tester.Frame()
	return tester
}

func previewNarrow(t *testing.T, dark bool) *ui.Tester {
	t.Helper()
	controller := testController(t)
	root := previewWorkspace(t)
	if err := controller.OpenFolder(root); err != nil { t.Fatal(err) }
	if err := controller.OpenPath(filepath.Join(root, "spec.md")); err != nil { t.Fatal(err) }
	app := NewApp(controller, AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	win := controller.App().ActiveWindow()
	controller.SetSidebarVisible(win.ID, false)
	if tab := win.ActiveTab(); tab != nil { if leaf := tab.FocusedLeaf(); leaf != nil { if md := controller.Document(leaf.DocKey); md != nil { md.Doc.SetSourceSelection(richtext.SourceSelection{}); md.Doc.ScrollToParagraph(0, richtext.ScrollStart) } } }
	host := app.newHost(win.ID)
	tester := ui.NewTester(host.view, 900, 640)
	if dark {
		host.ctx.Post(func() { app.toggleTheme() })
		tester.Frame()
		for i := 0; i < 80 && app.tr != nil; i++ { tester.Advance(10 * time.Millisecond) }
	}
	tester.Frame()
	return tester
}

func TestPreviewCaptureFrames(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name string; tester *ui.Tester }{
		{"01-light-wide.png", previewWide(t, false)},
		{"02-light-narrow.png", previewNarrow(t, false)},
		{"03-dark-wide.png", previewWide(t, true)},
		{"04-dark-narrow.png", previewNarrow(t, true)},
	}
	for _, tc := range cases {
		file, err := os.Create(filepath.Join(dir, tc.name))
		if err != nil { t.Fatal(err) }
		if err := png.Encode(file, tc.tester.Image()); err != nil { t.Fatal(err) }
		if err := file.Close(); err != nil { t.Fatal(err) }
	}
}
