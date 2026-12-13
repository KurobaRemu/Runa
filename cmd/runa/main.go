// Command runa is the Runa entry point. Ticket 326 ships the headless
// foundation only: every command here prints or checks state and never opens
// a window. The native UI arrives in Ticket 327.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/workspace"
)

// Version is the Runa app version.
const Version = "0.2.0-m9-core"

func main() {
	flags := flag.NewFlagSet("runa", flag.ContinueOnError)
	showVersion := flags.Bool("version", false, "print the Runa version")
	dumpKeymap := flags.Bool("dump-keymap", false, "print commands and shortcuts")
	listThemes := flags.Bool("themes", false, "print the built-in themes")
	showDefaults := flags.Bool("defaults", false, "print default settings")
	selfCheck := flags.Bool("self-check", false, "run a headless state-machine smoke test")
	stateDir := flags.String("state-dir", "", "override the Application Support state directory")
	debugHTTP := flags.String("debug-http", "", "read-only QA bridge address, e.g. 127.0.0.1:7788")
	captureDir := flags.String("capture-dir", "", "write deterministic capture PNGs here")
	captureMatrix := flags.Bool("capture-matrix", false, "capture Light/Dark x Wide/Narrow frames")
	exitAfterCapture := flags.Bool("exit-after-capture", false, "quit after the capture matrix")
	if err := flags.Parse(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "runa: %v\n", err)
		os.Exit(2)
	}

	switch {
	case *showVersion:
		fmt.Printf("Runa %s\n", Version)
	case *captureMatrix:
		if *captureDir == "" {
			fmt.Fprintln(os.Stderr, "runa: --capture-matrix requires --capture-dir")
			os.Exit(2)
		}
		if err := runApp(runOptions{stateDir: *stateDir, debugHTTP: *debugHTTP, captureDir: *captureDir,
			captureMatrix: true, exitAfterCapture: *exitAfterCapture, docs: flags.Args()}); err != nil {
			fmt.Fprintf(os.Stderr, "runa: %v\n", err)
			os.Exit(1)
		}
	case *dumpKeymap:
		for _, command := range keymap.Default().Commands() {
			shortcut := command.Shortcut
			if shortcut == "" {
				shortcut = "-"
			}
			fmt.Printf("%-28s %-12s %s\n", command.ID, shortcut, command.Title)
		}
	case *listThemes:
		for _, entry := range theme.Themes() {
			fmt.Printf("%-20s %-18s dark=%v\n", entry.ID, entry.Name, entry.Dark)
		}
	case *showDefaults:
		fmt.Printf("%+v\n", settings.DefaultSettings())
	case *selfCheck:
		if err := runSelfCheck(); err != nil {
			fmt.Fprintf(os.Stderr, "runa: self-check failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("runa %s: headless self-check ok\n", Version)
	default:
		if err := runApp(runOptions{stateDir: *stateDir, debugHTTP: *debugHTTP, docs: flags.Args()}); err != nil {
			fmt.Fprintf(os.Stderr, "runa: %v\n", err)
			os.Exit(1)
		}
	}
}

func runSelfCheck() error {
	app := shell.NewAppState(nil, nil)
	win := app.NewWindow()
	tab, err := app.NewTab(win.ID, "draft:self-check")
	if err != nil {
		return err
	}
	if len(win.Tabs) != 1 || win.ActiveTabID != tab.ID || !tab.Hydrated {
		return fmt.Errorf("window/tab state is inconsistent")
	}
	trash, err := workspace.TrashDir()
	if err != nil {
		return err
	}
	store := settings.NewStore("")
	fmt.Printf("config: %s\ntrash: %s\n", store.BaseDir(), trash)
	return nil
}
