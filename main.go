package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type shell struct {
	win       *mygo.Window
	doc       *richtext.Document
	source    *richtext.SourceModeSession
	path      string
	diskBytes string
	errText   string
	linkURL   string
	openedURL string
	onOpenURL func(string)
	closing   bool
	// pending holds the files the system asked for before the window
	// existed: the open event of a launch with a document arrives ahead of
	// the window WhenReady creates. Main thread only.
	pending []string
}

func newShell(path, content string) *shell {
	doc := richtext.NewMarkdownDocument(content)
	s := &shell{
		doc:       doc,
		source:    richtext.NewSourceModeSession(doc),
		path:      path,
		diskBytes: content,
	}
	return s
}

func (s *shell) openFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		s.errText = err.Error()
		return err
	}
	if s.source != nil && s.source.Active() {
		_ = s.source.Leave()
	}
	content := string(b)
	s.doc = richtext.NewMarkdownDocument(content)
	s.source = richtext.NewSourceModeSession(s.doc)
	s.path = path
	s.diskBytes = content
	s.errText = ""
	s.updateWindowTitle()
	return nil
}

// openFromSystem opens a file the system handed the app: open -a Runa.app
// file.md, a document opened in the Finder, or one dropped on the Dock icon.
func (s *shell) openFromSystem(path string) {
	if s.win == nil {
		s.pending = append(s.pending, path)
		return
	}
	s.win.Update(func() { _ = s.openFile(path) })
	// A document opened in the Finder or with open -a brings its window
	// forward, as other document apps do.
	s.win.Restore()
	s.win.Focus()
}

// openPending opens the files that arrived before the window: the first is
// the document the app was launched with, and replaces the shell's.
func (s *shell) openPending() {
	for _, path := range s.pending {
		_ = s.openFile(path)
	}
	s.pending = nil
}

func (s *shell) save() error {
	if s.source != nil && s.source.Active() {
		if err := s.source.Sync(); err != nil {
			s.errText = err.Error()
			return err
		}
	}
	if s.path == "" {
		return nil
	}
	s.doc.BreakUndoCoalescing()
	if err := s.doc.SaveMarkdown(s.path); err != nil {
		s.errText = err.Error()
		return err
	}
	s.diskBytes = s.doc.Source()
	s.errText = ""
	s.updateWindowTitle()
	return nil
}

func (s *shell) saveAs(path string) error {
	if path == "" {
		return nil
	}
	s.path = path
	return s.save()
}

func (s *shell) toggleSourceMode() error {
	if s.source == nil {
		s.source = richtext.NewSourceModeSession(s.doc)
	}
	if s.source.Active() {
		if err := s.source.Leave(); err != nil {
			s.errText = err.Error()
			return err
		}
		s.errText = ""
		return nil
	}
	if err := s.source.Enter(); err != nil {
		s.errText = err.Error()
		return err
	}
	s.errText = ""
	return nil
}

// perform runs an Edit or Format command through the active editor, as its
// keyboard shortcut does. Source mode has no view of its own in this shell,
// so undo and redo sync its buffer around the document's history; the rich
// view's other decisions, such as a transient block or inline code, only
// exist in WYSIWYG and must not be bypassed there.
func (s *shell) perform(command string) {
	if s.doc == nil {
		return
	}
	if s.source != nil && s.source.Active() {
		switch command {
		case "undo", "redo":
			_ = s.source.Sync()
			s.doc.BreakUndoCoalescing()
			if command == "undo" {
				s.doc.Undo()
			} else {
				s.doc.Redo()
			}
			_ = s.source.Sync()
		}
		return
	}
	s.doc.Perform(command)
}

const (
	closeSave = iota
	closeDiscard
	closeCancel
)

func (s *shell) closeAfter(choice int) bool {
	switch choice {
	case closeSave:
		if s.path == "" {
			s.promptSaveAs()
			return false
		}
		return s.save() == nil
	case closeDiscard:
		return true
	}
	return false
}

func (s *shell) confirmClose(e *mygo.CloseEvent) {
	if s.closing || !s.edited() {
		return
	}
	if s.path != "" {
		if s.save() != nil {
			e.PreventDefault()
		}
		return
	}
	e.PreventDefault()
	w := e.Window
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       w,
			Type:         mygo.MessageWarning,
			Message:      fmt.Sprintf("Do you want to save the changes made to %s?", strings.TrimSuffix(s.title(), " — Edited")),
			Detail:       "Your changes will be lost if you don't save them.",
			Buttons:      []string{"Save", "Don't Save", "Cancel"},
			CancelButton: closeCancel,
		})
		if err != nil {
			return
		}
		w.Update(func() {
			if s.closeAfter(r.Button) {
				s.closing = true
				w.Close()
			}
		})
	}()
}

func (s *shell) edited() bool {
	if s.doc == nil {
		return false
	}
	return s.doc.Source() != s.diskBytes
}

func (s *shell) title() string {
	name := "Untitled.md"
	if s.path != "" {
		name = filepath.Base(s.path)
	}
	if s.edited() {
		return name + " — Edited"
	}
	return name
}

func (s *shell) updateWindowTitle() {
	if s.win != nil {
		s.win.SetTitle(s.title())
	}
}

func (s *shell) handleShortcuts(c *ui.Context) {
	mod := ui.Cmd
	if runtime.GOOS != "darwin" {
		mod = ui.Ctrl
	}
	if c.Shortcut(mod, ui.KeySlash) {
		_ = s.toggleSourceMode()
		return
	}
	if c.Shortcut(mod, ui.KeyS) {
		if s.path != "" {
			_ = s.save()
		} else if s.win != nil {
			s.promptSaveAs()
		}
		return
	}
	if c.Shortcut(mod|ui.Shift, ui.KeyS) {
		if s.win != nil {
			s.promptSaveAs()
		}
		return
	}
	if c.Shortcut(mod, ui.KeyO) {
		if s.win != nil {
			s.promptOpen()
		}
		return
	}
}

func (s *shell) view(c *ui.Context) {
	s.handleShortcuts(c)
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		if s.source != nil && s.source.Active() {
			s.source.View(c).Grow(1).FillWidth().AutoFocus()
		} else {
			richtext.Editor(c.Key("wysiwyg"), s.doc, richtext.EditorOptions{
				Label:       "Markdown Editor",
				Placeholder: "Write Markdown...",
				OnLink: func(url string) {
					s.openedURL = url
					if s.onOpenURL != nil {
						s.onOpenURL(url)
						return
					}
					if ui.SafeToOpen(url) {
						c.OpenURL(url)
					}
				},
			}).Grow(1).FillWidth().AutoFocus()
		}
		s.statusBar(c)
	})
}

func (s *shell) statusBar(c *ui.Context) {
	t := c.Theme()
	mode := "WYSIWYG"
	if s.source != nil && s.source.Active() {
		mode = "Source Mode"
	}
	state := "Saved"
	if s.path == "" {
		if s.edited() {
			state = "Unsaved"
		} else {
			state = "New"
		}
	} else if s.edited() {
		state = "Edited"
	}
	src := s.doc.Source()
	lines := strings.Count(src, "\n") + 1
	ui.Row(c).Gap(12).Padding(4, 14).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, s.title()).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, fmt.Sprintf("%d B · %d lines", len(src), lines)).FontSize(12).TextColor(t.TextMuted)
		if s.errText != "" {
			ui.Text(c, s.errText).FontSize(12).TextColor(t.Danger)
		}
		ui.Box(c).Grow(1)
		ui.Text(c, state).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, mode).FontSize(12).TextColor(t.TextMuted)
	})
}

func (s *shell) promptOpen() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  s.win,
			Title:   "Open Markdown",
			Filters: []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md", "markdown", "txt"}}},
		})
		if err != nil {
			s.reportError(err)
			return
		}
		if len(paths) == 0 {
			return
		}
		s.win.Update(func() { _ = s.openFile(paths[0]) })
	}()
}

func (s *shell) promptSaveAs() {
	go func() {
		def := s.path
		if def == "" {
			// An absolute path: the app bundle starts with no working
			// directory of its own, and a relative default would open the
			// panel at the root of the disk.
			home, err := os.UserHomeDir()
			if err != nil {
				home = ""
			}
			def = filepath.Join(home, "Untitled.md")
		}
		target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      s.win,
			Title:       "Save Markdown",
			DefaultPath: def,
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md", "markdown", "txt"}}},
		})
		if err != nil {
			s.reportError(err)
			return
		}
		if target == "" {
			return
		}
		s.win.Update(func() { _ = s.saveAs(target) })
	}()
}

// reportError puts err in the status bar, so that a panel that failed is
// visible rather than a Save that did nothing.
func (s *shell) reportError(err error) {
	if s.win == nil {
		log.Print("runa: ", err)
		return
	}
	s.win.Update(func() { s.errText = err.Error() })
}

// commandItem is a Format menu item. It takes no Accelerator: macOS gives a
// menu key equivalent the key before the view sees it, and the menu's route
// into editCommand skips what the view decides first, such as materializing
// the empty paragraph an Enter opened. Leaving the key to the view keeps
// the two paths on one command; the click runs the same command the key does.
func (s *shell) commandItem(label, command string) *mygo.MenuItem {
	return &mygo.MenuItem{
		Label: label,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			s.perform(command)
			if s.win != nil {
				s.win.Invalidate()
			}
		},
	}
}

func (s *shell) buildMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{
			Label: "File",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "Open...",
					Accelerator: "CmdOrCtrl+O",
					Click:       func(*mygo.MenuItem, *mygo.Window) { s.promptOpen() },
				},
				{
					Label:       "Save",
					Accelerator: "CmdOrCtrl+S",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if s.path != "" {
							_ = s.save()
							if s.win != nil {
								s.win.Invalidate()
							}
						} else {
							s.promptSaveAs()
						}
					},
				},
				{
					Label:       "Save As...",
					Accelerator: "CmdOrCtrl+Shift+S",
					Click:       func(*mygo.MenuItem, *mygo.Window) { s.promptSaveAs() },
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleClose},
			},
		},
		{
			Label: "Edit",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "Undo",
					Accelerator: "CmdOrCtrl+Z",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						s.perform("undo")
						if s.win != nil {
							s.win.Invalidate()
						}
					},
				},
				{
					Label:       "Redo",
					Accelerator: "CmdOrCtrl+Shift+Z",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						s.perform("redo")
						if s.win != nil {
							s.win.Invalidate()
						}
					},
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleCut},
				{Role: mygo.RoleCopy},
				{Role: mygo.RolePaste},
				{Role: mygo.RolePasteAndMatchStyle},
				{Role: mygo.RoleSelectAll},
			},
		},
		{
			Label: "Format",
			Submenu: []*mygo.MenuItem{
				s.commandItem("Bold", "bold"),
				s.commandItem("Italic", "italic"),
				s.commandItem("Hyperlink", "link"),
			},
		},
		{
			Label: "View",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "Source Code Mode",
					Accelerator: "CmdOrCtrl+/",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						_ = s.toggleSourceMode()
						if s.win != nil {
							s.win.Invalidate()
						}
					},
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{Role: mygo.RoleWindowMenu},
	})
}

func main() {
	benchModes := flag.String("bench", "", "run real-window latency benchmark modes (type,scroll,ime,reveal)")
	benchRuns := flag.Int("bench-runs", 3, "number of benchmark runs per mode")
	benchChild := flag.String("bench-child", "", "internal single benchmark mode")
	startupProbe := flag.String("startup-probe", "", "startup probe scenario (empty, 100k, or path)")
	startupStart := flag.Int64("startup-start", 0, "parent launch timestamp ns")
	startupHold := flag.Int("startup-hold-ms", 0, "hold duration in ms after startup probe")
	flag.Parse()
	if *benchChild != "" {
		if err := runBenchChild(*benchChild); err != nil {
			fmt.Fprintln(os.Stderr, "runa bench:", err)
			os.Exit(1)
		}
		return
	}
	if *benchModes != "" {
		if err := runBench(*benchModes, *benchRuns); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *startupProbe != "" {
		if err := runStartupProbe(*startupProbe, *startupStart, *startupHold); err != nil {
			log.Fatal(err)
		}
		return
	}
	var path, content string
	if flag.NArg() > 0 {
		path = flag.Arg(0)
		if b, err := os.ReadFile(path); err == nil {
			content = string(b)
		} else if !os.IsNotExist(err) {
			log.Fatal(err)
		}
	}
	s := newShell(path, content)
	// open -a Runa.app file.md, and a document opened in the Finder: the
	// system hands the app the file itself, not an argument.
	mygo.App.OnOpenFile(s.openFromSystem)
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(s.buildMenu())
		s.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     s.title(),
			Width:     980,
			Height:    720,
			MinWidth:  560,
			MinHeight: 400,
			StateKey:  "runa",
			Content:   ui.View(s.view),
		})
		s.win.OnClose(s.confirmClose)
		s.openPending()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
