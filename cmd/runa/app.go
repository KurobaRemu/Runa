package main
import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"github.com/KurobaRemu/Runa/internal/uiapp"
	"github.com/egoist/mygo"
)
type runOptions struct {
	stateDir, debugHTTP, captureDir string
	captureMatrix, exitAfterCapture bool
	docs []string
}
func runApp(opts runOptions) error {
	mygo.App.SetName("Runa")
	mygo.App.SetOpenFileExtensions(".md", ".markdown", ".mdown", ".txt")
	if opts.captureMatrix { mygo.Theme.SetSource(mygo.ThemeLight) }
	if opts.captureMatrix && opts.stateDir == "" { if dir, err := os.MkdirTemp("", "runa-capture-state-*"); err == nil { opts.stateDir = dir } }
	var mu sync.Mutex; var pending []string; var ready bool; var app *uiapp.App
	open := func(paths ...string) {
		mu.Lock()
		if !ready { pending = append(pending, paths...); mu.Unlock(); return }
		current := app; mu.Unlock()
		for _, path := range paths { current.OpenPath(path) }
	}
	mygo.App.OnOpenFile(func(path string) { open(path) })
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		open(resolvePaths(args, workingDir)...)
		mu.Lock(); current := app; mu.Unlock()
		if current != nil { current.EnsureWindow(); current.Focus() }
	})
	if !opts.captureMatrix {
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnActivate(func(visible bool) { mu.Lock(); current := app; mu.Unlock(); if !visible && current != nil { current.EnsureWindow() } })
	}
	if !opts.captureMatrix && !mygo.App.RequestSingleInstanceLock() { return nil }
	mygo.App.WhenReady(func() {
		controller, err := uiapp.NewController(uiapp.Options{StateDir: opts.stateDir, Watch: true})
		if err != nil {
			fmt.Fprintf(os.Stderr, "runa: start: %v\n", err); mygo.App.Quit(); return
		}
		created := uiapp.NewApp(controller, uiapp.AppOptions{CaptureProxy: opts.captureMatrix,
			CaptureDir: opts.captureDir, ExitAfter: opts.exitAfterCapture, ForceLight: opts.captureMatrix})
		mu.Lock()
		app = created
		ready = true
		paths := append(append([]string(nil), pending...), opts.docs...); pending = nil; mu.Unlock()
		created.Show()
		if opts.debugHTTP != "" { _ = created.ServeDebug(opts.debugHTTP) }
		for _, path := range paths { _ = controller.OpenPath(path) }
		if opts.captureMatrix {
			go func() {
				if err := created.RunCaptureMatrix(opts.captureDir); err != nil { fmt.Fprintf(os.Stderr, "runa: capture: %v\n", err); os.Exit(1) }
				if opts.exitAfterCapture { mygo.App.Quit() }
			}()
		}
	})
	err := mygo.App.Run()
	mu.Lock(); current := app; mu.Unlock()
	if current != nil { current.Close() }
	return err
}
func resolvePaths(args []string, wd string) []string {
	var paths []string
	flags := map[string]bool{"--state-dir": true, "--debug-http": true, "--capture-dir": true,
		"-state-dir": true, "-debug-http": true, "-capture-dir": true}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if flags[arg] { i++; continue }
		if arg == "" || strings.HasPrefix(arg, "-") { continue }
		path := arg; if !filepath.IsAbs(path) { path = filepath.Join(wd, path) }
		if info, err := os.Stat(path); err == nil && (info.IsDir() || markdownExt(path)) { paths = append(paths, path) }
	}
	return paths
}
func markdownExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) { case ".md", ".markdown", ".mdown", ".txt": return true }
	return false
}
