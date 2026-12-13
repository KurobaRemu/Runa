package uiapp
import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)
//go:embed testdata/*.md
var samples embed.FS
func (a *App) ServeDebug(addr string) error {
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { write(w, map[string]any{"ok": true, "app": appName}) })
	mux.HandleFunc("/state", func(w http.ResponseWriter, _ *http.Request) { write(w, a.debugState()) })
	mux.HandleFunc("/screenshot", func(w http.ResponseWriter, _ *http.Request) {
		host := a.activeHost()
		if host == nil || host.win == nil {
			http.Error(w, "window not ready", http.StatusServiceUnavailable)
			return
		}
		data, err := host.win.CapturePage()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		a.mu.Lock()
		backdrop := theme.CompositeOver(a.theme.Palette.SidebarTint, a.theme.Palette.Canvas)
		a.mu.Unlock()
		data, err = opaqueScreenshot(data, backdrop)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	})
	go func() { fmt.Printf("debug-http: listening on %s\n", addr); _ = http.ListenAndServe(addr, mux) }()
	return nil
}
// debugState reports the shell state plus the active window's title-bar
// geometry, so VM QA can assert the top bar clears the traffic lights.
func (a *App) debugState() map[string]any {
	state := a.ctrl.debugState()
	state["prefsOpen"] = a.preferencesOpen()
	state["spellCheck"] = a.ctrl.Config().SpellCheck
	state["statsOpen"] = false
	state["palette"] = emptyPaletteDebug()
	state["findBar"] = emptyFindDebug()
	if host := a.activeHost(); host != nil {
		state["statsOpen"] = host.statsOpen.Peek()
		state["palette"] = host.paletteDebug()
		state["findBar"] = host.findBarDebug()
		var bar ui.TitleBar
		if host.ctx != nil {
			bar = host.ctx.TitleBar().Peek()
		}
		state["titleBar"] = map[string]float32{
			"height": bar.Height, "left": bar.Left,
			"topBarHeight": max(bar.Height, a.metrics.TitleBarHeight),
		}
	}
	return state
}
func emptyPaletteDebug() map[string]any {
	return map[string]any{"open": false, "mode": "quick_open", "query": "", "selected": 0,
		"results": []map[string]any{}, "total": 0, "truncated": false, "loading": false}
}
func emptyFindDebug() map[string]any {
	return map[string]any{"open": false, "replace": false, "query": "", "count": 0, "current": 0, "source": false}
}

// opaqueScreenshot composites a captured page over an opaque backdrop so
// translucent window chrome, and the dark-mode sidebar in particular, reads
// clearly in QA screenshots.
func opaqueScreenshot(data []byte, backdrop style.Color) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("uiapp: decode screenshot: %w", err)
	}
	dst := image.NewRGBA(src.Bounds())
	bg := &image.Uniform{C: color.RGBA{R: backdrop.R, G: backdrop.G, B: backdrop.B, A: 255}}
	draw.Draw(dst, dst.Bounds(), bg, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, fmt.Errorf("uiapp: encode screenshot: %w", err)
	}
	return buf.Bytes(), nil
}
type frameMeta struct {
	Path         string  `json:"path"`
	Theme        string  `json:"theme"`
	WidthClass   string  `json:"width_class"`
	LogicalWidth float64 `json:"logical_width"`
	Scale        float64 `json:"scale"`
}
type captureState struct {
	name, theme, class string
	width, height      int
	setup, wait        func() error
}
func (a *App) RunCaptureMatrix(dir string) error {
	if dir == "" { return errors.New("uiapp: capture directory is required") }
	if err := os.MkdirAll(dir, 0o755); err != nil { return err }
	if a.window() == nil { return errors.New("uiapp: window not ready") }
	root, err := os.MkdirTemp("", "runa-capture-*")
	if err != nil { return err }
	for target, source := range map[string]string{"spec.md": "testdata/sample.md", "README.md": "testdata/README.md", "notes/2026-12-12.md": "testdata/notes.md"} {
		data, err := samples.ReadFile(source)
		if err != nil {
			return err
		}
		path := filepath.Join(root, target)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
	}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil { return err }
	spec, readme := filepath.Join(root, "spec.md"), filepath.Join(root, "README.md")
	if err := a.mutate(func() error {
		if err := a.ctrl.OpenFolder(root); err != nil { return err }
		if err := a.ctrl.OpenPath(spec); err != nil { return err }
		if err := a.ctrl.OpenPath(readme); err != nil { return err }
		if tree := a.ctrl.Tree(); tree != nil {
			_ = tree.Expand("notes")
			tree.SetGitStatus(map[string]workspace.GitStatus{"spec.md": workspace.GitModified,
				"README.md": workspace.GitAdded, "notes/2026-12-12.md": workspace.GitUntracked})
		}
		return nil
	}); err != nil { return err }
	win := a.ctrl.App().ActiveWindow()
	if win == nil { return errors.New("uiapp: no active window") }
	scrollTop := func() {
		if tab := win.ActiveTab(); tab != nil {
			if leaf := tab.FocusedLeaf(); leaf != nil {
				if md := a.ctrl.Document(leaf.DocKey); md != nil {
					md.Doc.SetSourceSelection(richtext.SourceSelection{})
					md.Doc.ScrollToParagraph(0, richtext.ScrollStart)
	}
			}
		}
	}
	wide := func() error {
		a.window().SetSize(1200, 800)
		a.ctrl.SetSidebarVisible(win.ID, true)
		a.ctrl.SetPanelIn(win.ID, shell.SidebarFiles)
		if len(win.Tabs) < 2 { if err := a.ctrl.OpenPath(readme); err != nil { return err } }
		if len(win.Tabs) == 0 { return errors.New("uiapp: no tabs") }
		a.ctrl.ActivateTab(win.Tabs[0].ID)
		if tab := win.ActiveTab(); tab != nil && len(tab.Root.PaneIDs()) == 1 { a.ctrl.SplitDual() }
		scrollTop()
		return nil
	}
	narrow := func() error {
		a.window().SetSize(900, 640)
		a.ctrl.SetSidebarVisible(win.ID, false)
		for len(win.Tabs) > 1 { a.ctrl.CloseTab(win.Tabs[len(win.Tabs)-1].ID) }
		if len(win.Tabs) == 0 { return errors.New("uiapp: no narrow tab") }
		a.ctrl.ActivateTab(win.Tabs[0].ID)
		if tab := win.ActiveTab(); tab != nil && len(tab.Root.PaneIDs()) > 1 { a.ctrl.SplitDual() }
		scrollTop()
		return nil
	}
	var darkDone <-chan struct{}
	darkWide := func() error {
		if err := wide(); err != nil { return err }
		a.startTransition(a.pair.Dark)
		darkDone = a.WaitTransition()
		if darkDone == nil { return errors.New("uiapp: dark transition did not start") }
		return nil
	}
	waitDark := func() error {
		select {
		case <-darkDone:
			return nil
		case <-time.After(4 * time.Second):
			return errors.New("uiapp: dark transition timed out")
		}
	}
	states := []captureState{{"01-light-wide.png", "light", "wide", 1200, 800, wide, nil}, {"02-light-narrow.png", "light", "narrow", 900, 640, narrow, nil},
		{"03-dark-wide.png", "dark", "wide", 1200, 800, darkWide, waitDark}, {"04-dark-narrow.png", "dark", "narrow", 900, 640, narrow, nil}}
	sheet := struct { Frames []frameMeta `json:"frames"` }{Frames: make([]frameMeta, 0, len(states))}
	for _, state := range states {
		if err := a.mutate(state.setup); err != nil {
			return err
		}
		if err := a.waitSize(state.width, state.height); err != nil {
			return err
		}
		if state.wait != nil { if err := state.wait(); err != nil { return err } }
		if err := a.settle(4); err != nil {
			return err
		}
		data, err := a.window().CapturePage()
		if err != nil {
			return err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return err
		}
		logicalW, logicalH := a.window().Size()
		scale := float64(cfg.Width) / float64(logicalW)
		if int(math.Round(float64(logicalW)*scale)) != cfg.Width {
			return fmt.Errorf("uiapp: scale %.4f does not map logical %d to png %d", scale, logicalW, cfg.Width)
		}
		if state.class == "wide" && logicalW < 1000 { return fmt.Errorf("uiapp: wide frame logical width %d < 1000", logicalW) }
		if state.class == "narrow" && logicalW > 960 { return fmt.Errorf("uiapp: narrow frame logical width %d > 960", logicalW) }
		if err := os.WriteFile(filepath.Join(dir, state.name), data, 0o644); err != nil { return err }
		sheet.Frames = append(sheet.Frames, frameMeta{state.name, state.theme, state.class, float64(logicalW), scale})
		fmt.Printf("capture %s logical=%dx%d png=%dx%d scale=%.3f theme=%s\n",
			state.name, logicalW, logicalH, cfg.Width, cfg.Height, scale, state.theme)
	}
	meta, err := json.MarshalIndent(sheet, "", "  ")
	if err != nil { return err }
	if err := os.WriteFile(filepath.Join(dir, "frames_meta.json"), append(meta, '\n'), 0o644); err != nil { return err }
	fmt.Printf("capture matrix complete: %d frames\n", len(sheet.Frames))
	return nil
}
func (a *App) mutate(fn func() error) error {
	done := make(chan error, 1)
	a.window().Update(func() { done <- fn() })
	return <-done
}
func (a *App) waitSize(width, height int) error {
	started, stable := time.Now(), time.Time{}
	for deadline := started.Add(3 * time.Second); ; {
		w, h := a.window().Size()
		if w == width && h == height { return nil }
		clamped := w == width && h >= 600 && h <= height
		if clamped {
			if stable.IsZero() {
				stable = time.Now()
			}
			if time.Since(stable) >= 150*time.Millisecond || time.Since(started) >= 300*time.Millisecond {
				return nil
			}
		} else {
			stable = time.Time{}
		}
		if time.Now().After(deadline) { return fmt.Errorf("uiapp: window size %dx%d, want %dx%d", w, h, width, height) }
		time.Sleep(5 * time.Millisecond)
	}
}
func (a *App) settle(frames int64) error {
	target, deadline := a.frames.Load()+frames, time.Now().Add(8*time.Second)
	// The theme transition ends by stopping OnFrame; restart it so idle captures can count frames.
	if host := a.activeHost(); host != nil && host.win != nil { host.win.Update(func() { if host.loop != nil { host.loop.Start() } }) }
	for a.frames.Load() < target {
		if time.Now().After(deadline) { return errors.New("uiapp: timed out waiting for frames") }
		time.Sleep(2 * time.Millisecond)
	}
	return nil
}
