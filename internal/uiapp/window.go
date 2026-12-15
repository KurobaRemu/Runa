package uiapp

import (
	"fmt"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var appName = "Runa"

type AppOptions struct {
	CaptureProxy          bool
	CaptureDir            string
	ExitAfter, ForceLight bool
	Headless              bool
	SpellChecker          SpellChecker
	ConfirmUnsaved        func(parent *mygo.Window, target DirtyCloseTarget) UnsavedChoice
	SaveAs                func(key string) (string, error)
}

type UnsavedChoice int

const (
	UnsavedSave UnsavedChoice = iota
	UnsavedDiscard
	UnsavedCancel
)

type App struct {
	mu                sync.Mutex
	hosts             map[string]*windowHost
	pendingPos        map[string]mygo.Point
	ctrl              *Controller
	win               *mygo.Window
	prefsWin          *mygo.Window
	prefsState        *prefsState
	prefsCtx          *ui.Context
	prefsFocused      bool
	closePrefsFn      func()
	metrics           theme.Metrics
	pair              theme.Pair
	theme             theme.Theme
	rt                *richtext.Theme
	pal               *ui.Signal[theme.Palette]
	typewriter, focus *ui.Signal[bool]
	cliOpen           *ui.Signal[bool]
	cliTitle          *ui.Signal[string]
	cliBody           *ui.Signal[string]
	tr                *theme.Transition
	trStart           time.Time
	trDone            chan struct{}
	flipped, capture  bool
	captureDir        string
	exitAfter         bool
	headless          bool
	frames            atomic.Int64
	subs              []func()
	spelling          *spellingService
	exports           *exportService
	confirmUnsavedFn  func(parent *mygo.Window, target DirtyCloseTarget) UnsavedChoice
	saveAsHook        func(key string) (string, error)
	closing           atomic.Bool
	confirming        atomic.Bool
	offBeforeQuit     func()
	offQuitCanceled   func()
}

type windowHost struct {
	*App
	id                 string
	win                *mygo.Window
	allowClose         atomic.Bool
	confirming         atomic.Bool
	ctx                *ui.Context
	loop               *ui.FrameLoop
	layoutRev, metaRev *ui.Signal[int]
	gitRev             *ui.Signal[int]
	renaming           *ui.Signal[bool]
	rename, renameKey  *ui.Signal[string]
	sidebarW           *ui.Signal[float32]
	scrolled           *ui.Signal[bool]
	scrollSpyOffset    int
	scrollSpyHeading   int
	scrollSpyRev       *ui.Signal[int]
	scrollSpyTarget    string
	scrollPostPending  bool
	scrollPending      bool
	scrollPendingOff   int
	scrollPendingHead  int
	scrollGeneration   int
	lastViewportH      float32
	statsOpen          *ui.Signal[bool]
	railHover          *ui.Signal[int]
	railY              *ui.Signal[float32]
	railH              float32
	treeRenameRel      *ui.Signal[string]
	treeRename         *ui.Signal[string]
	dropInsertIdx      *ui.Signal[int]
	draggingTab        *ui.Signal[string]
	fallbackDropPoint  ui.Point
	editors            map[string]ui.Element
	sourceEditors      map[string]bool
	palette            paletteState
	findBar            findBarState
	paletteOpen        *ui.Signal[bool]
	findOpen           *ui.Signal[bool]
	lastActiveTabID    string
	lastActivePaneID   string
	lastActiveMode     shell.PaneMode
	finders            map[string]finderSlot
	debugMu            sync.Mutex
}

func NewApp(ctrl *Controller, opts AppOptions) *App {
	cfg := ctrl.Config()
	pair := pairFor(cfg)
	dark := cfg.Appearance == settings.AppearanceDark
	if opts.ForceLight {
		dark = false
	} else if cfg.Appearance == settings.AppearanceSystem {
		dark = mygo.Theme.IsDark()
	}
	initial := pair.Light
	if dark {
		initial = pair.Dark
	}
	a := &App{ctrl: ctrl, hosts: map[string]*windowHost{}, pendingPos: map[string]mygo.Point{}, metrics: theme.DefaultMetrics(), pair: pair, theme: initial,
		pal: ui.NewSignal(initial.Palette), typewriter: ui.NewSignal(cfg.TypewriterMode), focus: ui.NewSignal(cfg.FocusMode),
		cliOpen: ui.NewSignal(false), cliTitle: ui.NewSignal(""), cliBody: ui.NewSignal(""),
		capture: opts.CaptureProxy, captureDir: opts.CaptureDir, exitAfter: opts.ExitAfter, headless: opts.Headless}
	a.confirmUnsavedFn = opts.ConfirmUnsaved
	a.saveAsHook = opts.SaveAs
	a.offBeforeQuit = mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.closing.Store(true) })
	a.offQuitCanceled = mygo.App.OnQuitCanceled(func() { a.closing.Store(false) })
	a.exports = newExportService(a)
	a.rt = initial.ToRichtextTheme(ctrl.Typography())
	checker := opts.SpellChecker
	if checker == nil {
		checker = systemSpellChecker{}
	}
	a.spelling = newSpellingService(checker, cfg.SpellCheck, cfg.GrammarCheck, a.updateFor, a.spellingMarksChanged)
	a.subs = append(a.subs, ctrl.Subscribe(a.bumpMeta), ctrl.SubscribeLayout(a.bumpLayout), ctrl.SubscribeGit(a.bumpGit))
	ctrl.SetPostUI(a.updateFor)
	ctrl.SetRichChangeHook(a.scheduleSpelling)
	return a
}

func pairFor(cfg settings.Settings) theme.Pair {
	pair := theme.DefaultPair()
	if light, ok := theme.ByID(cfg.LightTheme); ok {
		pair.Light = light
	}
	if dark, ok := theme.ByID(cfg.DarkTheme); ok {
		pair.Dark = dark
	}
	return pair
}

func (a *App) hostsList() []*windowHost {
	a.mu.Lock()
	defer a.mu.Unlock()
	hosts := make([]*windowHost, 0, len(a.hosts))
	for _, host := range a.hosts {
		hosts = append(hosts, host)
	}
	return hosts
}

func (h *windowHost) bump(sig *ui.Signal[int]) {
	run := func() {
		if sig == h.layoutRev {
			h.reconcileFind()
			h.syncActiveTab()
		}
		sig.Set(sig.Peek() + 1)
	}
	if h.win != nil {
		h.win.Update(run)
		return
	}
	run()
}

func (a *App) bumpLayout() {
	if a.spelling != nil {
		a.pruneSpelling()
	}
	for _, host := range a.hostsList() {
		host.bump(host.layoutRev)
	}
}

func (a *App) bumpMeta() {
	for _, host := range a.hostsList() {
		host.bump(host.metaRev)
	}
}

func (a *App) bumpGit() {
	for _, host := range a.hostsList() {
		host.bump(host.gitRev)
	}
}

func (a *App) newHost(id string) *windowHost {
	a.mu.Lock()
	defer a.mu.Unlock()
	if host := a.hosts[id]; host != nil {
		return host
	}
	width := a.metrics.SidebarDefaultW
	lastActive := ""
	lastPane, lastMode := "", shell.PaneWYSIWYG
	if win := a.ctrl.App().Window(id); win != nil {
		lastActive = win.ActiveTabID
		if tab := win.ActiveTab(); tab != nil {
			if leaf := tab.FocusedLeaf(); leaf != nil {
				lastPane, lastMode = leaf.PaneID, leaf.Mode
			}
		}
		if win.Sidebar.Width > 0 { width = win.Sidebar.Width }
	}
	width = max(a.metrics.SidebarMinW, min(a.metrics.SidebarMaxW, width))
	host := &windowHost{App: a, id: id, layoutRev: ui.NewSignal(0), metaRev: ui.NewSignal(0),
		gitRev: ui.NewSignal(0), renaming: ui.NewSignal(false), rename: ui.NewSignal(""), renameKey: ui.NewSignal(""),
		sidebarW: ui.NewSignal(width), scrolled: ui.NewSignal(false),
		scrollSpyOffset: -1, scrollSpyHeading: -1, scrollPendingHead: -1,
		scrollSpyRev: ui.NewSignal(0), editors: map[string]ui.Element{},
		sourceEditors: map[string]bool{},
		statsOpen:     ui.NewSignal(false), railHover: ui.NewSignal(-1), railY: ui.NewSignal(float32(0)),
		treeRenameRel: ui.NewSignal(""), treeRename: ui.NewSignal(""),
		dropInsertIdx: ui.NewSignal(-1), draggingTab: ui.NewSignal(""),
		lastActiveTabID: lastActive, lastActivePaneID: lastPane, lastActiveMode: lastMode,
		palette: newPaletteState(), findBar: newFindBarState(), finders: map[string]finderSlot{}}
	host.paletteOpen, host.findOpen = host.palette.open, host.findBar.open
	host.publishPalette()
	host.publishFind()
	a.hosts[id] = host
	return host
}

func (a *App) openHost(id string) *windowHost {
	host := a.newHost(id)
	if host.win != nil || a.headless || a.ctrl.App().Window(id) == nil {
		return host
	}
	win := mygo.NewWindow(mygo.WindowOptions{Title: appName, Width: 1200, Height: 800,
		MinWidth: 720, MinHeight: 480, TitleBarStyle: mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 14},
		TitleBarHeight:       int(a.metrics.TitleBarHeight), Transparent: true,
		Vibrancy: mygo.VibrancySidebar, VibrancyTint: cssColor(a.theme.Palette.SidebarTint), Content: ui.View(host.view)})
	if pos, ok := a.takePendingWindowPos(id); ok {
		win.SetPosition(pos.X, pos.Y)
	}
	win.OnClose(func(ev *mygo.CloseEvent) { a.handleWindowClose(host, ev) })
	win.OnClosed(func() { a.windowClosed(id) })
	win.OnFocus(func() {
		a.closeTransientStats()
		a.mu.Lock()
		a.prefsFocused = false
		a.mu.Unlock()
		_ = a.ctrl.App().SetActiveWindow(id)
	})
	win.Show()
	a.mu.Lock()
	host.win = win
	if a.win == nil || id == a.ctrl.App().ActiveWindowID() {
		a.win = win
	}
	a.mu.Unlock()
	host.syncNative(a.ctrl.App().Window(id))
	return host
}

func (a *App) windowClosed(id string) {
	a.mu.Lock()
	host := a.hosts[id]
	delete(a.hosts, id)
	if host != nil && a.win == host.win {
		a.win = nil
	}
	a.mu.Unlock()
	if host != nil {
		host.cancelPaletteSearch()
		host.closeFinders()
	}
	_ = a.ctrl.CloseWindow(id)
}

func (a *App) syncWindows() {
	wanted := map[string]bool{}
	for _, win := range a.ctrl.Snapshot() {
		wanted[win.ID] = true
		a.openHost(win.ID)
	}
	a.mu.Lock()
	var stale []*windowHost
	for id, host := range a.hosts {
		if !wanted[id] {
			stale = append(stale, host)
			delete(a.hosts, id)
		}
	}
	if host := a.hosts[a.ctrl.App().ActiveWindowID()]; host != nil {
		a.win = host.win
	}
	a.mu.Unlock()
	for _, host := range stale {
		if host.win != nil {
			host.allowClose.Store(true)
			host.win.Close()
		}
	}
}

// syncWindowsNative syncs native windows only when this app has one. A
// headless test host has frames and state but no window to open or close.
func (a *App) syncWindowsNative() {
	for _, host := range a.hostsList() {
		if host.win != nil {
			a.syncWindows()
			return
		}
	}
}

func (a *App) hostFor(id string) *windowHost {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hosts[id]
}

func (a *App) setPendingWindowPos(id string, pos mygo.Point) {
	a.mu.Lock()
	if a.pendingPos == nil {
		a.pendingPos = map[string]mygo.Point{}
	}
	a.pendingPos[id] = pos
	a.mu.Unlock()
}

func (a *App) takePendingWindowPos(id string) (mygo.Point, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	pos, ok := a.pendingPos[id]
	delete(a.pendingPos, id)
	return pos, ok
}

func (a *App) activeHost() *windowHost {
	id := a.ctrl.App().ActiveWindowID()
	a.mu.Lock()
	defer a.mu.Unlock()
	if host := a.hosts[id]; host != nil {
		return host
	}
	for _, host := range a.hosts {
		return host
	}
	return nil
}

func (a *App) closeTransientStats() {
	for _, host := range a.hostsList() {
		if host.statsOpen.Peek() {
			host.statsOpen.Set(false)
		}
	}
}

func (h *windowHost) syncActiveTab() {
	win := h.ctrl.App().Window(h.id)
	if win == nil {
		return
	}
	tabID := win.ActiveTabID
	paneID, mode := "", shell.PaneWYSIWYG
	if tab := win.ActiveTab(); tab != nil {
		if leaf := tab.FocusedLeaf(); leaf != nil {
			paneID, mode = leaf.PaneID, leaf.Mode
		}
	}
	if tabID == h.lastActiveTabID && paneID == h.lastActivePaneID && mode == h.lastActiveMode {
		return
	}
	if tabID != h.lastActiveTabID && h.statsOpen.Peek() {
		h.statsOpen.Set(false)
	}
	h.lastActiveTabID, h.lastActivePaneID, h.lastActiveMode = tabID, paneID, mode
	h.resetScrollState()
}

const (
	scrollSpyHysteresis float32 = 8
	scrollSpyEps        float32 = 0.001
)

func (h *windowHost) resetScrollState() {
	h.scrollGeneration++
	h.scrollPostPending = false
	h.scrollPending = false
	h.scrollPendingOff = 0
	h.scrollPendingHead = -1
	h.scrollSpyOffset = -1
	h.scrollSpyHeading = -1
	h.scrollSpyTarget = ""
	h.lastViewportH = 0
	if h.scrollSpyRev != nil {
		h.scrollSpyRev.Set(h.scrollSpyRev.Peek() + 1)
	}
	if h.scrolled != nil && h.scrolled.Peek() {
		h.scrolled.Set(false)
	}
}

func (h *windowHost) isFocusedLeaf(winID, tabID, paneID string) bool {
	win := h.ctrl.App().Window(winID)
	if win == nil || win.ActiveTab() == nil {
		return false
	}
	tab := win.ActiveTab()
	if tab.ID != tabID {
		return false
	}
	leaf := tab.FocusedLeaf()
	return leaf != nil && leaf.PaneID == paneID
}

func (h *windowHost) scheduleScrollState(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode, scrolled bool, offset, heading int) {
	if win == nil || tab == nil || leaf == nil || !h.isFocusedLeaf(win.ID, tab.ID, leaf.PaneID) {
		return
	}
	offset = max(offset, 0)
	if h.scrollPostPending {
		h.scrollPending, h.scrollPendingOff, h.scrollPendingHead = scrolled, offset, heading
		return
	}
	if h.scrolled != nil && h.scrolled.Peek() == scrolled &&
		h.scrollSpyTarget == leaf.PaneID && h.scrollSpyOffset == offset && h.scrollSpyHeading == heading {
		return
	}
	h.scrollPostPending = true
	h.scrollPending = scrolled
	h.scrollPendingOff = offset
	h.scrollPendingHead = heading
	generation := h.scrollGeneration
	apply := func() {
		if generation != h.scrollGeneration {
			return
		}
		if !h.isFocusedLeaf(win.ID, tab.ID, leaf.PaneID) {
			h.scrollPostPending = false
			return
		}
		h.scrollPostPending = false
		nextScrolled, nextOffset, nextHeading := h.scrollPending, h.scrollPendingOff, h.scrollPendingHead
		if h.scrolled != nil && h.scrolled.Peek() != nextScrolled {
			h.scrolled.Set(nextScrolled)
		}
		if h.scrollSpyTarget != leaf.PaneID || h.scrollSpyOffset != nextOffset || h.scrollSpyHeading != nextHeading {
			h.scrollSpyTarget, h.scrollSpyOffset, h.scrollSpyHeading = leaf.PaneID, nextOffset, nextHeading
			if h.scrollSpyRev != nil {
				h.scrollSpyRev.Set(h.scrollSpyRev.Peek() + 1)
			}
		}
	}
	if h.ctx != nil {
		h.ctx.Post(apply)
	} else {
		h.postUI(apply)
	}
}

func clampSourceOffset(offset, length int) int {
	if offset < 0 {
		return 0
	}
	if offset > length {
		return length
	}
	return offset
}

func sourceCursorOffset(source string, line, col int) int {
	offset := lineOffset(source, max(line, 0)+1) + max(col, 0)
	return clampSourceOffset(offset, len(source))
}

func scrollSpyResolveHeading(headings []richtext.HeadingItem, prevIdx int, readY, hysteresis float32, topY func(int) float32) int {
	if len(headings) == 0 || topY == nil {
		return -1
	}
	if prevIdx < 0 || prevIdx >= len(headings) {
		active := 0
		for i := range headings {
			if topY(i) <= readY+scrollSpyEps {
				active = i
			}
		}
		return active
	}
	downIdx, upIdx := 0, 0
	for i := range headings {
		y := topY(i)
		if y <= readY-hysteresis+scrollSpyEps {
			downIdx = i
		}
		if y <= readY+hysteresis+scrollSpyEps {
			upIdx = i
		}
	}
	if prevIdx < downIdx {
		return downIdx
	}
	if prevIdx > upIdx {
		return upIdx
	}
	return prevIdx
}

func scrollSpyViewportHeading(headings []richtext.HeadingItem, prevIdx int, v richtext.Viewport) int {
	if len(headings) == 0 || v.Rect.H <= 0 || len(v.Paragraphs) == 0 {
		return -1
	}
	firstIdx, firstStart := v.Paragraphs[0].Index, v.Paragraphs[0].SourceStart
	lastIdx, lastEnd := v.Paragraphs[0].Index, v.Paragraphs[0].SourceEnd
	for _, paragraph := range v.Paragraphs[1:] {
		if paragraph.Index < firstIdx {
			firstIdx = paragraph.Index
		}
		if paragraph.SourceStart < firstStart {
			firstStart = paragraph.SourceStart
		}
		if paragraph.Index > lastIdx {
			lastIdx = paragraph.Index
		}
		if paragraph.SourceEnd > lastEnd {
			lastEnd = paragraph.SourceEnd
		}
	}
	readY := v.Rect.Y + v.Rect.H*theme.DefaultMotion().ScrollSpyRatio
	topY := func(i int) float32 {
		heading := headings[i]
		for _, paragraph := range v.Paragraphs {
			if paragraph.Index == heading.Paragraph ||
				(paragraph.SourceStart <= heading.SourceStart && heading.SourceStart < paragraph.SourceEnd) {
				return paragraph.Rect.Y
			}
		}
		if heading.Paragraph < firstIdx || heading.SourceStart < firstStart {
			return float32(math.Inf(-1))
		}
		if heading.Paragraph > lastIdx || heading.SourceStart >= lastEnd {
			return float32(math.Inf(1))
		}
		return float32(math.Inf(1))
	}
	return scrollSpyResolveHeading(headings, prevIdx, readY, scrollSpyHysteresis, topY)
}

func scrollSpySourceHeading(headings []richtext.HeadingItem, prevIdx int, source string, scrollY, viewportHeight float64, lineTop func(int) float64) int {
	if len(headings) == 0 || viewportHeight <= 0 || lineTop == nil {
		return -1
	}
	readY := float32(scrollY + viewportHeight*float64(theme.DefaultMotion().ScrollSpyRatio))
	topY := func(i int) float32 {
		line0, _ := sourceLineColumn(source, headings[i].SourceStart)
		return float32(lineTop(line0))
	}
	return scrollSpyResolveHeading(headings, prevIdx, readY, scrollSpyHysteresis, topY)
}

func (h *windowHost) activePaneID() string {
	win := h.ctrl.App().Window(h.id)
	if win == nil || win.ActiveTab() == nil {
		return ""
	}
	if leaf := win.ActiveTab().FocusedLeaf(); leaf != nil {
		return leaf.PaneID
	}
	return ""
}

func (h *windowHost) scrollSpyOffsetFor(md *shell.ManagedDoc) int {
	if md == nil || md.Doc == nil {
		return 0
	}
	source := md.Doc.Source()
	if h.scrolled.Peek() && h.scrollSpyOffset >= 0 && h.scrollSpyTarget == h.activePaneID() {
		return clampSourceOffset(h.scrollSpyOffset, len(source))
	}
	if win := h.ctrl.App().Window(h.id); win != nil && win.ActiveTab() != nil {
		if leaf := win.ActiveTab().FocusedLeaf(); leaf != nil && leaf.DocKey == md.CanonicalKey() &&
			leaf.Mode == shell.PaneSource {
			if session := md.SourceSession(); session != nil && session.Active() {
				pos := session.State.CursorPos()
				return sourceCursorOffset(source, pos.Line, pos.Col)
			}
		}
	}
	return clampSourceOffset(md.Doc.SourceSelection().Caret.Offset, len(source))
}

func (h *windowHost) syncScrollSpy(md *shell.ManagedDoc, paneID string, sourceOffset int, headings []richtext.HeadingItem) {
	if md == nil || md.Doc == nil {
		return
	}
	source := md.Doc.Source()
	sourceOffset = clampSourceOffset(sourceOffset, len(source))
	h.scrollGeneration++
	h.scrollPostPending = false
	h.scrollPending = false
	h.scrollPendingOff = 0
	h.scrollPendingHead = -1
	h.scrollSpyHeading = activeHeading(headings, source, sourceOffset)
	h.scrollSpyOffset = sourceOffset
	if paneID != "" {
		h.scrollSpyTarget = paneID
	}
	if h.scrollSpyRev != nil {
		h.scrollSpyRev.Set(h.scrollSpyRev.Peek() + 1)
	}
}

func (a *App) window() *mygo.Window { a.mu.Lock(); defer a.mu.Unlock(); return a.win }

func (a *App) updateFor(key string, fn func()) {
	id := a.ctrl.WindowForKey(key)
	active := a.ctrl.App().ActiveWindowID()
	a.mu.Lock()
	host := a.hosts[id]
	if host == nil {
		host = a.hosts[active]
	}
	if host == nil {
		for _, candidate := range a.hosts {
			host = candidate
			break
		}
	}
	if host == nil {
		a.mu.Unlock()
		return
	}
	win, ctx := host.win, host.ctx
	a.mu.Unlock()
	if win != nil {
		win.Update(fn)
		return
	}
	if ctx != nil {
		ctx.Post(fn)
	}
}

func (a *App) Show() {
	mygo.App.SetMenu(a.buildMenu())
	a.EnsureWindow()
}

func (a *App) EnsureWindow() {
	if len(a.ctrl.Snapshot()) == 0 {
		_, _ = a.ctrl.NewWindow()
	}
	a.syncWindows()
}

func (h *windowHost) view() {
	ctx := ui.Current()
	h.App.mu.Lock()
	h.ctx = ctx
	h.App.mu.Unlock()
	ctx.SetTheme(h.theme.ToUITheme())
	h.loop = ui.OnFrame(h.onFrame)
	win := h.ctrl.App().Window(h.id)
	if win == nil {
		win = h.ctrl.App().ActiveWindow()
	}
	if win == nil {
		return
	}
	ui.Effect(func() { _ = h.metaRev.Get(); h.syncNative(win) })
	ui.Dynamic(func() {
		_ = h.layoutRev.Get()
		h.editors = map[string]ui.Element{}
		ui.ZStack().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip)).
			OnFileDrop(func(files []string) { h.ctrl.HandleFileDrop(files) }).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				if win.Sidebar.Visible { h.sidebar(win) }
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
					style.Background(h.canvasColor())).Children(func() { h.topBar(win); h.workspaceZ(win) })
			})
			h.paletteOverlay()
		})
	})
}

func (a *App) canvasColor() func() style.Color {
	return func() style.Color { return a.pal.Get().Canvas }
}

func (a *App) sidebarColor() func() style.Color {
	return func() style.Color {
		p := a.pal.Get()
		if a.capture {
			return p.SidebarOverlayTint.Over(p.SidebarTint.Over(p.Canvas))
		}
		return p.SidebarOverlayTint
	}
}

func (a *App) docFor(win *shell.WindowState) *shell.ManagedDoc {
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		return nil
	}
	return a.ctrl.Document(win.ActiveTab().FocusedLeaf().DocKey)
}

func (h *windowHost) activeDoc(win *shell.WindowState) *shell.ManagedDoc { return h.App.docFor(win) }

func (h *windowHost) topBar(win *shell.WindowState) {
	tabs := len(win.Tabs) > 1 || !h.ctrl.Config().HideSingleTabBar
	var pills []ui.Element
	bar := ui.ZStack().Style(style.Width(style.Fill), style.Height(h.titleBarHeight()), style.Shrink(0),
		style.BorderWidth(0, 0, 1, 0), style.BorderColor(func() style.Color {
			if h.scrolled.Get() {
				return h.pal.Get().BorderSubtle
			}
			return style.Transparent
		})).
		DragWindow()
	slotAt := func(at ui.Point) int { return tabDropSlotAt(pills, len(win.Tabs), at) }
	h.tabDrop(bar, slotAt, func() int { return slotAt(h.dataDropPoint()) })
	bar.Children(func() {
		if tabs {
			h.tabStrip(win, &pills)
		} else {
			h.singleTitle(win)
		}
		if !win.Sidebar.Visible {
			h.collapsedChrome()
		}
		h.topActions(win)
	})
}

// titleBarHeight follows the system title bar as it changes with full screen
// and macOS releases, with the spec height as the headless fallback.
func (h *windowHost) titleBarHeight() func() float32 {
	return func() float32 {
		return max(h.ctx.TitleBar().Get().Height, h.metrics.TitleBarHeight)
	}
}

// chromeLeft leaves the traffic lights their room plus a breathing gap. The
// fallback keeps headless renders and full screen from reserving dead space.
func (h *windowHost) chromeLeft(extra, fallback float32) func() float32 {
	return func() float32 {
		bar := h.ctx.TitleBar().Get()
		if bar.Left > 0 {
			return bar.Left + extra
		}
		return fallback
	}
}

func (h *windowHost) syncNative(win *shell.WindowState) {
	if h.win == nil || win == nil {
		return
	}
	title := h.ctrl.Title(win.ActiveTab())
	if title == "" {
		title = appName
	}
	h.win.SetTitle(title)
	if md := h.activeDoc(win); md != nil {
		h.win.SetDocumentEdited(md.Dirty())
		h.win.SetRepresentedFile(md.Path)
	} else {
		h.win.SetDocumentEdited(false)
		h.win.SetRepresentedFile("")
	}
}

func (h *windowHost) singleTitle(win *shell.WindowState) {
	key := ""
	if tab := win.ActiveTab(); tab != nil {
		if leaf := tab.FocusedLeaf(); leaf != nil {
			key = leaf.DocKey
		}
	}
	md, title := h.activeDoc(win), h.ctrl.Title(win.ActiveTab())
	deleted := md != nil && md.ExternallyDeleted()
	row := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
		style.Justify(style.Center), style.Align(style.Center))
	appendAtEnd := func(ui.Point) int { return len(win.Tabs) }
	h.tabDrop(row, appendAtEnd, func() int { return len(win.Tabs) })
	row.Children(func() {
		btn := ui.ButtonBase().Label(title).KeepFocus().Style(style.Height(26), style.Padding(0, 8, 0, 8), style.Radius(h.metrics.RadiusInner),
			style.Align(style.Center), style.Gap(6))
		btn.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks >= 2 {
				h.startTitleEdit(win, key, md)
			}
		}).Children(func() {
			ui.Dynamic(func() {
				renaming, renameKey := h.renaming.Get(), h.renameKey.Get()
				if renaming && renameKey == key {
					h.renameField()
					return
				}
				ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Medium),
					style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }), style.NoWrap(true), style.Strikethrough(deleted))
			})
			ui.Dynamic(func() {
				_ = h.metaRev.Get()
				if md != nil && md.Dirty() {
					ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Shrink(0),
						style.Background(func() style.Color { return h.pal.Get().Accent.Alpha(0.78) }))
				}
			})
			h.tabInsertLine(len(win.Tabs), false)
		})
	})
}

func (h *windowHost) tabStrip(win *shell.WindowState, pills *[]ui.Element) {
	left := func() float32 { return 10 }
	if !win.Sidebar.Visible {
		left = h.chromeLeft(10+26+8, 10+26+8)
	}
	strip := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0),
		style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.NoShrink(true))
	strip.Children(func() {
		ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Gap(4), style.NoShrink(true),
			style.PaddingTop(0), style.PaddingBottom(0), style.PaddingRight(104), style.PaddingLeft(left)).Children(func() {
			for index, tab := range win.Tabs {
				*pills = append(*pills, h.tabPill(win, tab, index, tab.ID == win.ActiveTabID))
			}
			h.iconButton(iconPlus, i18n.CommandNewTab, 15, 15, func() { _, _ = h.ctrl.NewTab() })
		})
	})
}

func (h *windowHost) tabPill(win *shell.WindowState, tab *shell.TabState, index int, active bool) ui.Element {
	key := h.ctrl.firstKey(tab)
	if leaf := tab.FocusedLeaf(); leaf != nil {
		key = leaf.DocKey
	}
	md, title := h.ctrl.Document(key), h.ctrl.Title(tab)
	deleted := md != nil && md.ExternallyDeleted()
	btn := ui.ButtonBase().Label(title).KeepFocus().Style(
		style.Height(26), style.Padding(0, 8, 0, 8), style.Radius(h.metrics.RadiusInner),
		style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(6), style.NoShrink(true),
		style.Opacity(func() float32 {
			if h.draggingTab.Get() == tab.ID {
				return 0.55
			}
			return 1
		}))
	if !active {
		btn.OnClick(func() {
			h.statsOpen.Set(false)
			h.ctrl.ActivateTabIn(h.id, tab.ID)
		})
	}
	if active {
		btn.Style(style.Background(func() style.Color { return h.pal.Get().ActiveTabBg }), style.BorderWidth(1),
			style.BorderColor(func() style.Color { return h.pal.Get().ActiveTabBorder }),
			style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationControl) }))
	} else {
		btn.Style(style.Background(style.Transparent),
			style.Dynamic(func() style.Attr {
				return style.Of(
					style.Hover(style.Background(h.pal.Get().StateHover)),
					style.Pressed(style.Background(h.pal.Get().StatePressed)),
				)
			}))
	}
	payload := tabDragPayload{SrcWinID: h.id, TabID: tab.ID, Title: title}
	btn.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks >= 2 && active {
			h.startTitleEdit(win, key, md)
		}
	}).Drag(payload).
		DragDataFrom(func() transfer.Data { return tabDragData(payload) }, h.tabDragOptions(payload)).
		OnDragging(func(dragging bool) {
			if dragging {
				h.draggingTab.Set(tab.ID)
			} else if h.draggingTab.Peek() == tab.ID {
				h.draggingTab.Set("")
			}
		})
	btn = h.tabDrop(btn,
		func(at ui.Point) int { return tabInsertionSlot(btn.Bounds(), index, at) },
		func() int { return tabInsertionSlot(btn.Bounds(), index, h.dataDropPoint()) })
	btn.Children(func() {
		ui.Dynamic(func() {
			renaming, renameKey := h.renaming.Get(), h.renameKey.Get()
			if active && renaming && renameKey == key {
				h.renameField()
				return
			}
			ui.Text(title).Style(style.FontSize(12.5), style.NoWrap(true), style.Strikethrough(deleted),
				style.TextColor(func() style.Color {
					if active {
						return h.pal.Get().Text
					}
					return h.pal.Get().TextMuted
				}),
				style.FontWeight(func() style.Weight {
					if active {
						return style.Medium
					}
					return style.Regular
				}))
		})
		ui.Dynamic(func() {
			_ = h.metaRev.Get()
			if md != nil && md.Dirty() {
				ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Shrink(0),
					style.Background(func() style.Color { return h.pal.Get().Accent.Alpha(0.72) }))
			}
		})
		tip := i18n.T(h.ctrl.Language(), i18n.CommandClosePaneOrTab)
		closeBtn := ui.ButtonBase().Label(tip).Tooltip(tip).OnClick(func() { h.closeTab(tab.ID) }).KeepFocus().Style(
			style.Width(16), style.Height(16), style.Radius(4), style.Shrink(0),
			style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center),
			style.Background(style.Transparent),
			style.Dynamic(func() style.Attr {
				return style.Of(
					style.Hover(style.Background(h.pal.Get().StateHover)),
					style.Pressed(style.Background(h.pal.Get().StatePressed)),
				)
			}))
		closeBtn.Children(func() {
			ui.Icon(iconClose).Style(style.Width(8), style.Height(8),
				style.TextColor(func() style.Color {
					if active {
						return h.pal.Get().TextSecondary
					}
					return h.pal.Get().TextMuted
				}))
		})
		h.tabInsertLine(index, true)
		if index == len(win.Tabs)-1 {
			h.tabInsertLine(index+1, false)
		}
	})
	return btn
}

func (h *windowHost) closeTab(id string) {
	if !h.confirmCloseTargets(h, h.ctrl.DirtyTargetsForCloseTab(h.id, id)) { return }
	h.ctrl.CloseTabIn(h.id, id); h.syncWindowsNative()
}

func (h *windowHost) closePane(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode) {
	if win == nil || tab == nil || leaf == nil { return }
	if !h.confirmCloseTargets(h, h.ctrl.DirtyTargetsForClosePane(win.ID, tab.ID, leaf.PaneID)) { return }
	h.ctrl.ClosePaneIn(win.ID, tab.ID, leaf.PaneID); h.syncWindowsNative()
}

func (h *windowHost) startTitleEdit(win *shell.WindowState, key string, md *shell.ManagedDoc) {
	if h.renaming.Peek() {
		return
	}
	if md == nil || key == "" {
		return
	}
	if md.Draft() || shell.IsDraftKey(key) {
		if path, err := h.saveAs(""); err == nil && path != "" {
			_ = h.ctrl.SaveActiveAs(path)
		}
		return
	}
	h.beginRename(key, h.ctrl.Title(win.ActiveTab()))
}

func (h *windowHost) beginRename(key, title string) {
	h.renameKey.Set(key)
	h.rename.Set(title)
	h.renaming.Set(true)
}

func (h *windowHost) cancelRename() { h.renaming.Set(false) }

func (h *windowHost) renameField() {
	input := ui.TextInput(h.rename).Placeholder(i18n.T(h.ctrl.Language(), i18n.DialogRename)).
		OnSubmit(h.commitRename).OnTextKey(func(key ui.TextKey) bool {
		if key.Key == ui.KeyEscape {
			h.cancelRename()
			return true
		}
		return false
	}).OnFocus(func(focused bool) {
		if !focused {
			h.cancelRename()
		}
	})
	input.AutoFocus().Style(style.Width(160), style.Height(22), style.FontSize(12.5), style.Padding(0, 6, 0, 6),
		style.Radius(h.metrics.RadiusInner), style.Background(func() style.Color { return h.pal.Get().Surface }))
}

func (h *windowHost) commitRename() {
	name, key := strings.TrimSpace(h.rename.Get()), h.renameKey.Get()
	h.renaming.Set(false)
	if name != "" && key != "" {
		_ = h.ctrl.RenameSavedFile(key, name)
	}
}

func (h *windowHost) collapsedChrome() {
	ui.Row().Style(style.Position(style.Absolute), style.Left(h.chromeLeft(10, 10)), style.Top(0), style.Bottom(0),
		style.Align(style.Center)).Children(func() {
		h.iconButton(iconSidebar, i18n.ToolbarToggleSidebar, 15, 15, func() { h.ctrl.ToggleSidebarIn(h.id) })
	})
}

func (h *windowHost) topActions(win *shell.WindowState) {
	ui.Dynamic(func() {
		_ = h.metaRev.Get()
		tab := win.ActiveTab()
		source, multi := false, false
		if tab != nil && tab.Root != nil {
			ids := tab.Root.PaneIDs()
			multi = len(ids) > 1
			for _, id := range ids {
				if leaf := tab.Leaf(id); leaf != nil && leaf.Mode == shell.PaneSource {
					source = true
				}
			}
		}
		ui.Row().Style(style.Position(style.Absolute), style.Right(11), style.Top(0), style.Bottom(0),
			style.Align(style.Center), style.Gap(2)).Children(func() {
			h.iconButtonSelected(iconSource, i18n.ToolbarSourceMode, 15, 15, source, h.ctrl.ToggleSourceMode)
			h.iconButtonSelected(iconSplit, i18n.ToolbarSplitView, 15, 15, multi, h.ctrl.SplitDual)
			icon := iconMoon
			if h.theme.Dark {
				icon = iconSun
			}
			h.iconButton(icon, i18n.SettingsAppearance, 15, 15, h.toggleTheme)
		})
	})
}

func (a *App) iconButton(icon *ui.SVG, key i18n.Key, w, h float32, fn func()) {
	a.iconButtonSelected(icon, key, w, h, false, fn)
}

func (a *App) iconButtonSelected(icon *ui.SVG, key i18n.Key, w, h float32, selected bool, fn func()) {
	tip := i18n.T(a.ctrl.Language(), key)
	b := ui.ButtonBase().Label(tip).Tooltip(tip).OnClick(fn).KeepFocus().Group().Style(style.Width(26), style.Height(24),
		style.Radius(a.metrics.RadiusInner), style.Direction(style.Horizontal), style.Align(style.Center),
		style.Justify(style.Center), style.Shrink(0),
		style.Dynamic(func() style.Attr {
			pal := a.pal.Get()
			background := style.Transparent
			if selected {
				background = pal.StateSelected
			}
			hover := pal.StateHover
			if selected {
				hover = pal.StateSelected
			}
			return style.Of(
				style.Background(background),
				style.Hover(style.Background(hover)),
				style.Pressed(style.Background(pal.StatePressed)),
			)
		}))
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(w), style.Height(h),
			style.TextColor(func() style.Color {
				if selected {
					return a.pal.Get().Text
				}
				return a.pal.Get().TopBarIconRest
			}),
			style.Dynamic(func() style.Attr {
				if selected {
					return style.GroupHover(style.TextColor(a.pal.Get().Text))
				}
				return style.GroupHover(style.TextColor(a.pal.Get().TopBarIconHover))
			}))
	})
}

func (h *windowHost) workspaceZ(win *shell.WindowState) {
	ui.ZStack().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
			h.workspace(win, win.ActiveTab())
		})
		ui.Dynamic(func() { _ = h.metaRev.Get(); _ = h.scrollSpyRev.Get(); h.rail(win) })
		ui.Dynamic(func() {
			_ = h.metaRev.Get()
			md := h.activeDoc(win)
			source := ""
			if md != nil && md.Doc != nil {
				source = md.Doc.Source()
			}
			h.wordBadge(source)
		})
		ui.Dynamic(func() {
			if h.statsOpen.Get() {
				h.statsScrim()
				h.statsCard(win)
			}
		})
		ui.Dynamic(func() { _ = h.metaRev.Get(); h.toast() })
		ui.Dynamic(func() {
			if h.findBar.open.Get() {
				h.findOverlay()
			}
		})
		ui.Dynamic(func() {
			if h.cliOpen.Get() {
				h.cliOverlay()
			}
		})
	})
}

func (h *windowHost) postUI(fn func()) {
	if h.win != nil {
		h.win.Update(fn)
		return
	}
	if h.ctx != nil {
		h.ctx.Post(fn)
		return
	}
	fn()
}

func (h *windowHost) overlayOpen() bool {
	return h.renaming.Peek() || h.paletteOpen.Peek() || h.findOpen.Peek() || h.statsOpen.Peek() || h.cliOpen.Peek() ||
		h.treeRenameRel.Peek() != ""
}

func (h *windowHost) focusActiveEditor() {
	win := h.ctrl.App().Window(h.id)
	if win == nil {
		win = h.ctrl.App().ActiveWindow()
	}
	if win == nil || win.ActiveTab() == nil {
		return
	}
	if leaf := win.ActiveTab().FocusedLeaf(); leaf != nil {
		if ed, ok := h.editors[leaf.PaneID]; ok {
			ed.Focus()
		}
	}
}

func (a *App) toggleTheme() {
	target := a.pair.Dark
	if a.theme.Dark {
		target = a.pair.Light
	}
	a.startTransition(target)
}

func (a *App) startTransition(target theme.Theme) {
	if a.theme.ID == target.ID {
		return
	}
	reduce := false
	for _, host := range a.hostsList() {
		if host.ctx != nil && host.ctx.Preferences().ReduceMotion {
			reduce = true
		}
	}
	a.tr = theme.NewTransition(a.theme, target, reduce)
	a.trStart, a.flipped = time.Time{}, false
	if a.trDone != nil {
		select {
		case <-a.trDone:
		default:
			close(a.trDone)
		}
	}
	a.trDone = make(chan struct{})
	if reduce {
		a.applyTheme(target)
		a.setNativeTheme(target)
		a.finishTransition()
		return
	}
	for _, host := range a.hostsList() {
		if host.loop != nil {
			host.loop.Start()
		}
	}
}

func (a *App) setNativeTheme(target theme.Theme) {
	native := false
	for _, host := range a.hostsList() {
		native = native || host.win != nil
	}
	if !native {
		return
	}
	if target.Dark {
		mygo.Theme.SetSource(mygo.ThemeDark)
		return
	}
	mygo.Theme.SetSource(mygo.ThemeLight)
}

func (a *App) finishTransition() {
	if a.tr == nil {
		return
	}
	tr, done := a.tr, a.trDone
	a.tr, a.trDone = nil, nil
	a.applyTheme(tr.To)
	a.setNativeTheme(tr.To)
	for _, host := range a.hostsList() {
		if host.loop != nil && !a.capture {
			host.loop.Stop()
		}
	}
	a.bumpLayout()
	if done != nil {
		close(done)
	}
}

func (a *App) onFrame(f ui.Frame) bool {
	a.frames.Add(1)
	if a.tr == nil {
		return a.capture
	}
	if a.trStart.IsZero() {
		a.trStart = f.Now
	}
	progress := min(float32(f.Now.Sub(a.trStart))/float32(theme.TransitionDuration), 1)
	a.applyTheme(a.tr.Frame(f.Now.Sub(a.trStart)))
	if !a.flipped && progress >= 0.5 {
		a.flipped = true
		a.setNativeTheme(a.tr.To)
	}
	if progress >= 1 {
		a.finishTransition()
		return false
	}
	return true
}

func (a *App) applyTheme(t theme.Theme) {
	a.mu.Lock()
	a.theme = t
	prefsCtx := a.prefsCtx
	a.mu.Unlock()
	a.pal.Set(t.Palette)
	*a.rt = *t.ToRichtextTheme(a.ctrl.Typography())
	a.refreshSourceSessions()
	for _, host := range a.hostsList() {
		if host.ctx != nil {
			host.ctx.SetTheme(t.ToUITheme())
		}
		if host.win != nil {
			_ = host.win.SetVibrancyTint(cssColor(t.Palette.SidebarTint))
		}
	}
	if prefsCtx != nil {
		prefsCtx.SetTheme(t.ToUITheme())
	}
	a.bumpMeta()
}

func (a *App) WaitTransition() <-chan struct{} {
	if a.trDone != nil {
		return a.trDone
	}
	done := make(chan struct{})
	close(done)
	return done
}

func (a *App) Controller() *Controller { return a.ctrl }

func (a *App) Focus() {
	if host := a.activeHost(); host != nil && host.win != nil {
		host.win.Focus()
	}
}

func (a *App) Close() {
	a.closing.Store(true)
	a.mu.Lock()
	offBefore, offCanceled := a.offBeforeQuit, a.offQuitCanceled
	a.offBeforeQuit, a.offQuitCanceled = nil, nil
	a.mu.Unlock()
	if offBefore != nil { offBefore() }
	if offCanceled != nil { offCanceled() }
	a.commitPrefsEdits()
	a.mu.Lock()
	prefs := a.prefsWin
	a.prefsWin, a.prefsCtx, a.prefsFocused = nil, nil, false
	a.mu.Unlock()
	if prefs != nil {
		prefs.Close()
	}
	for _, host := range a.hostsList() {
		host.cancelPaletteSearch()
		host.closeFinders()
	}
	for _, sub := range a.subs {
		sub()
	}
	a.subs = nil
	if a.spelling != nil {
		a.spelling.Close()
	}
	a.ctrl.SetRichChangeHook(nil)
	_ = a.ctrl.Close()
}

func (a *App) buildMenu() *mygo.Menu {
	zh := a.ctrl.Language() == i18n.LangZH
	installLabel := i18n.T(a.ctrl.Language(), i18n.InstallCLI)
	menus := []*mygo.MenuItem{{Label: appName, Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleAbout}, mygo.Separator(),
		a.menuCommand(keymap.CmdPreferences, zh), mygo.Separator(),
		{Label: installLabel, Click: func(*mygo.MenuItem, *mygo.Window) { a.installCLI() }},
		mygo.Separator(),
		{Role: mygo.RoleServices}, mygo.Separator(),
		{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	}}}
	for _, descriptor := range keymap.Default().Menu() {
		if descriptor.ID == "menu.app" {
			continue
		}
		title := descriptor.Title
		if zh {
			title = descriptor.TitleZH
		}
		items := make([]*mygo.MenuItem, 0, len(descriptor.Items)+8)
		if descriptor.ID == "menu.edit" {
			items = append(items, &mygo.MenuItem{Role: mygo.RoleUndo}, &mygo.MenuItem{Role: mygo.RoleRedo},
				mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleCut}, &mygo.MenuItem{Role: mygo.RoleCopy},
				&mygo.MenuItem{Role: mygo.RolePaste}, &mygo.MenuItem{Role: mygo.RoleSelectAll}, mygo.Separator())
		}
		for _, item := range descriptor.Items {
			if item.Separator {
				items = append(items, mygo.Separator())
				continue
			}
			items = append(items, a.menuCommand(item.Command, zh))
			if item.Command == keymap.CmdZoomIn {
				items = append(items, a.menuAlternate(keymap.CmdZoomIn, "CmdOrCtrl+Plus"),
					a.menuAlternate(keymap.CmdQuickOpen, "Shift+CmdOrCtrl+O"),
					a.menuAlternate(keymap.CmdZoomIn, "Shift+CmdOrCtrl+Plus"))
			}
		}
		if descriptor.ID == "menu.view" {
			items = append(items, mygo.Separator(), &mygo.MenuItem{
				Label: i18n.T(a.ctrl.Language(), i18n.SettingsAppearance),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleTheme() }})
		}
		menus = append(menus, &mygo.MenuItem{Label: title, Submenu: items})
	}
	menus = append(menus, &mygo.MenuItem{Label: i18n.T(a.ctrl.Language(), i18n.MenuHelp),
		Submenu: []*mygo.MenuItem{{Label: i18n.T(a.ctrl.Language(), i18n.EmptyTour),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.openTour() }}}})
	return mygo.NewMenu(menus)
}

func (a *App) menuCommand(id keymap.CommandID, zh bool) *mygo.MenuItem {
	cmd, _ := keymap.Default().Command(id)
	label := cmd.Title
	if zh {
		label = cmd.TitleZH
	}
	return &mygo.MenuItem{ID: string(id), Label: label, Accelerator: accelerator(id),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.command(id) }}
}

func (a *App) menuAlternate(id keymap.CommandID, acc string) *mygo.MenuItem {
	cmd, _ := keymap.Default().Command(id)
	label := cmd.Title
	if a.ctrl.Language() == i18n.LangZH {
		label = cmd.TitleZH
	}
	return &mygo.MenuItem{Label: label, Accelerator: acc, Hidden: true,
		Click: func(*mygo.MenuItem, *mygo.Window) { a.command(id) }}
}

func accelerator(id keymap.CommandID) string {
	text := strings.NewReplacer("⌘", "CmdOrCtrl+", "⌃", "Ctrl+", "⌥", "Alt+", "⇧", "Shift+").
		Replace(keymap.Default().FormatCommand(id))
	if strings.HasSuffix(text, "++") {
		text = strings.TrimSuffix(text, "+") + "Plus"
	} else if strings.HasSuffix(text, "+") {
		text += "Plus"
	}
	return text
}

func (a *App) command(id keymap.CommandID) { a.dispatchCommand(id) }

func (a *App) dispatchCommand(id keymap.CommandID) {
	if id == keymap.CmdClosePaneOrTab || id == keymap.CmdCloseWindow {
		if a.closePreferencesIfFocused() {
			return
		}
	}
	switch id {
	case keymap.CmdNewTab:
		if a.activeHost() == nil {
			_, _ = a.ctrl.NewWindow()
		} else {
			_, _ = a.ctrl.NewTab()
		}
		a.syncWindows()
	case keymap.CmdNewWindow:
		_, _ = a.ctrl.NewWindow()
		a.syncWindows()
	case keymap.CmdMoveTabToNewWindow:
		if host := a.activeHost(); host != nil {
			if win := a.ctrl.App().Window(host.id); win != nil && win.ActiveTab() != nil {
				_, _ = a.ctrl.MoveTabToNewWindow(host.id, win.ActiveTab().ID)
				a.syncWindows()
			}
		}
	case keymap.CmdMergeAllWindows:
		_, _ = a.ctrl.MergeAllWindows()
		a.syncWindows()
	case keymap.CmdOpenFile:
		a.openFile()
	case keymap.CmdOpenFolder:
		a.openFolder()
	case keymap.CmdSave:
		_ = a.ctrl.SaveActive(a.saveAs)
	case keymap.CmdSaveAs:
		if path, err := a.saveAs(a.ctrl.ActiveKey()); err == nil && path != "" {
			_ = a.ctrl.SaveActiveAs(path)
		}
	case keymap.CmdExportHTML:
		a.exportHTML()
	case keymap.CmdExportPDF:
		a.exportPDF()
	case keymap.CmdClosePaneOrTab:
		if host := a.activeHost(); host != nil { host.statsOpen.Set(false) }
		id := a.ctrl.App().ActiveWindowID()
		if !a.confirmCloseTargets(a.hostFor(id), a.ctrl.DirtyTargetsForCloseActivePane(id)) { return }
		a.ctrl.ClosePaneOrTab()
		a.syncWindows()
	case keymap.CmdCloseWindow:
		host := a.activeHost()
		if host == nil { return }
		if !a.confirmCloseTargets(host, a.ctrl.DirtyTargetsForCloseWindow(host.id)) { return }
		if host.win != nil {
			host.allowClose.Store(true)
			host.win.Close()
		} else {
			_ = a.ctrl.CloseWindow(host.id)
			a.syncWindows()
		}
	case keymap.CmdReopenClosedTab:
		a.ctrl.ReopenClosed()
		a.syncWindows()
	case keymap.CmdSplitRight:
		a.ctrl.Split(shell.SplitHorizontal)
	case keymap.CmdSplitDown:
		a.ctrl.Split(shell.SplitVertical)
	case keymap.CmdSplitDualMode:
		a.ctrl.SplitDual()
	case keymap.CmdToggleSourceMode:
		a.ctrl.ToggleSourceMode()
	case keymap.CmdToggleSidebar:
		a.ctrl.ToggleSidebar()
	case keymap.CmdSidebarFiles:
		a.ctrl.SetPanel(shell.SidebarFiles)
	case keymap.CmdSidebarOutline:
		a.ctrl.SetPanel(shell.SidebarOutline)
	case keymap.CmdToggleShowIgnored:
		if tree := a.ctrl.Tree(); tree != nil {
			tree.SetShowIgnored(!tree.ShowIgnored())
			a.ctrl.Touch()
		}
	case keymap.CmdToggleTypewriter:
		a.typewriter.Set(!a.typewriter.Peek())
		a.bumpLayout()
	case keymap.CmdToggleFocusMode:
		a.focus.Set(!a.focus.Peek())
		a.bumpLayout()
	case keymap.CmdQuickOpen:
		if host := a.activeHost(); host != nil {
			host.openPalette(paletteQuickOpen)
		}
	case keymap.CmdJumpHeading:
		if host := a.activeHost(); host != nil {
			host.openPalette(paletteHeading)
		}
	case keymap.CmdCommandPalette:
		if host := a.activeHost(); host != nil {
			host.openPalette(paletteCommand)
		}
	case keymap.CmdGlobalSearch:
		if host := a.activeHost(); host != nil {
			host.openPalette(paletteSearch)
		}
	case keymap.CmdFind:
		if host := a.activeHost(); host != nil {
			host.openFind(false)
		}
	case keymap.CmdFindReplace:
		if host := a.activeHost(); host != nil {
			host.openFind(true)
		}
	case keymap.CmdZoomIn:
		a.zoom(1)
	case keymap.CmdZoomOut:
		a.zoom(-1)
	case keymap.CmdZoomReset:
		a.zoom(0)
	case keymap.CmdPreferences:
		a.openPreferences()
	}
}

func (a *App) zoom(direction int) {
	cfg := a.ctrl.Config()
	if direction == 1 {
		cfg.FontSize = min(cfg.FontSize+1, 24)
	} else if direction == -1 {
		cfg.FontSize = max(cfg.FontSize-1, 12)
	} else {
		cfg.FontSize = 16
	}
	_ = a.ctrl.UpdateSettings(cfg)
	a.syncPrefs()
	*a.rt = *a.theme.ToRichtextTheme(a.ctrl.Typography())
	a.refreshSourceSessions()
	a.bumpLayout()
}

func (a *App) parent() *mygo.Window {
	if host := a.activeHost(); host != nil {
		return host.win
	}
	return nil
}

func (a *App) OpenPath(path string) {
	_ = a.ctrl.OpenPath(path)
	a.syncWindows()
}

func (a *App) openFile() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.parent(), Title: i18n.T(a.ctrl.Language(), i18n.CommandOpenFile),
		Multiple: true, Filters: []mygo.FileFilter{{Name: i18n.T(a.ctrl.Language(), i18n.CommandOpenFile), Extensions: []string{"md", "markdown", "mdown", "txt"}}}})
	if err == nil {
		for _, path := range paths {
			_ = a.ctrl.OpenPath(path)
		}
	}
	a.syncWindows()
}

func (a *App) openFolder() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.parent(), Title: i18n.T(a.ctrl.Language(), i18n.CommandOpenFolder), Directory: true})
	if err == nil && len(paths) > 0 {
		_ = a.ctrl.OpenFolder(paths[0])
	}
	a.syncWindows()
}

func (a *App) saveAs(old string) (string, error) {
	a.mu.Lock(); hook := a.saveAsHook; a.mu.Unlock()
	if hook != nil { return hook(old) }
	def := "Untitled.md"
	if old != "" && !shell.IsDraftKey(old) {
		def = filepath.Base(old)
	}
	return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.parent(), Title: i18n.T(a.ctrl.Language(), i18n.CommandSaveAs), DefaultPath: def,
		Filters: []mygo.FileFilter{{Name: i18n.T(a.ctrl.Language(), i18n.CommandSaveAs), Extensions: []string{"md", "markdown", "mdown"}}}})
}

func (a *App) confirmCloseTargets(host *windowHost, targets []DirtyCloseTarget) bool {
	guard := &a.confirming
	if host != nil { guard = &host.confirming }
	if !guard.CompareAndSwap(false, true) { return false }
	defer guard.Store(false)
	var parent *mygo.Window
	if host != nil { parent = host.win }
	for _, target := range targets {
		switch a.confirmUnsaved(parent, target) {
		case UnsavedSave:
			saved, err := a.ctrl.SaveKey(target.Key, a.saveAs)
			if err != nil || !saved { return false }
		case UnsavedDiscard:
			a.ctrl.DiscardKey(target.Key)
		case UnsavedCancel:
			return false
		default:
			return false
		}
	}
	return true
}

func (a *App) confirmUnsaved(parent *mygo.Window, target DirtyCloseTarget) UnsavedChoice {
	a.mu.Lock(); fn := a.confirmUnsavedFn; a.mu.Unlock()
	if fn != nil { return fn(parent, target) }
	return a.defaultConfirmUnsaved(parent, target)
}

func (a *App) defaultConfirmUnsaved(parent *mygo.Window, target DirtyCloseTarget) UnsavedChoice {
	lang := a.ctrl.Language()
	title := target.Title
	if title == "" { title = i18n.T(lang, i18n.DialogUntitled) }
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Type: mygo.MessageWarning,
		Title: i18n.T(lang, i18n.DialogUnsavedTitle),
		Message: fmt.Sprintf(i18n.T(lang, i18n.DialogUnsavedMessage), title),
		Detail: i18n.T(lang, i18n.DialogUnsavedDetail),
		Buttons: []string{i18n.T(lang, i18n.DialogSave), i18n.T(lang, i18n.DialogCancel), i18n.T(lang, i18n.DialogDontSave)},
		DefaultButton: 0, CancelButton: 1, DestructiveButtons: []int{2},
	})
	if err != nil { return UnsavedCancel }
	return unsavedChoiceFromButton(res.Button)
}

func unsavedChoiceFromButton(button int) UnsavedChoice {
	switch button {
	case 0:
		return UnsavedSave
	case 2:
		return UnsavedDiscard
	default:
		return UnsavedCancel
	}
}

func (a *App) handleWindowClose(host *windowHost, ev *mygo.CloseEvent) {
	if host == nil || host.allowClose.Load() || a.closing.Load() {
		_ = a.ctrl.Flush()
		return
	}
	if !a.confirmCloseTargets(host, a.ctrl.DirtyTargetsForCloseWindow(host.id)) {
		ev.PreventDefault()
		return
	}
	host.allowClose.Store(true)
	_ = a.ctrl.Flush()
}

func cssColor(c style.Color) string {
	return fmt.Sprintf("rgba(%d, %d, %d, %.4f)", c.R, c.G, c.B, float64(c.A)/255)
}
