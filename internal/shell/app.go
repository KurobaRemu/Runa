package shell

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const reopenStackLimit = 20

// AppState is the whole headless app: windows, their tabs, the shared
// document pool and the overlay focus stack. Every method is safe for
// concurrent use; long-lived UI work should copy snapshots from Windows.
type AppState struct {
	mu             sync.Mutex
	windows        []*WindowState
	activeWindowID string
	pool           *DocumentPool
	nextWindow     int
	nextTab        int
	nextPane       int
	overlays       []FocusTarget
	orphanReopen   []*ClosedTab
}

// NewAppState creates an empty app. A nil pool gets a fresh DocumentPool; a
// non-nil loader replaces the pool's loader before any tab is hydrated.
func NewAppState(pool *DocumentPool, loader Loader) *AppState {
	if pool == nil {
		pool = NewDocumentPool()
	}
	if loader != nil {
		pool.SetLoader(loader)
	}
	a := &AppState{pool: pool}
	pool.AddRenameHook(a.renameHook)
	return a
}

// DocumentPool returns the app's global document pool.
func (a *AppState) DocumentPool() *DocumentPool { return a.pool }

// Windows returns the windows in order. The slice is a copy; the windows are
// the live objects, guarded by AppState methods.
func (a *AppState) Windows() []*WindowState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]*WindowState(nil), a.windows...)
}

// Snapshot returns deep copies of every window, suitable for session saving.
func (a *AppState) Snapshot() []*WindowState {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*WindowState, 0, len(a.windows))
	for _, win := range a.windows {
		out = append(out, win.Clone())
	}
	return out
}

// ActiveWindowID returns the active window's ID, empty when there is none.
func (a *AppState) ActiveWindowID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activeWindowID
}

// Window returns the window with id, nil when absent.
func (a *AppState) Window(id string) *WindowState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.windowLocked(id)
}

// ActiveWindow returns the active window, nil when the app has none.
func (a *AppState) ActiveWindow() *WindowState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activeWindowLocked()
}

// SetActiveWindow makes id the active window.
func (a *AppState) SetActiveWindow(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.windowLocked(id) == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, id)
	}
	a.activeWindowID = id
	return nil
}

// NewWindow creates an empty window and makes it active.
func (a *AppState) NewWindow() *WindowState {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.newWindowLocked()
	a.activeWindowID = win.ID
	return win
}

// InsertWindow adds a restored window. An empty ID is generated; the first
// window becomes active.
func (a *AppState) InsertWindow(win *WindowState) error {
	if win == nil {
		return fmt.Errorf("%w: nil window", ErrWindowNotFound)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if win.ID == "" {
		win.ID = a.newWindowID()
	}
	for _, existing := range a.windows {
		if existing.ID == win.ID {
			return fmt.Errorf("shell: duplicate window ID: %s", win.ID)
		}
	}
	a.bumpCounters(win)
	NormalizeWindow(win)
	a.windows = append(a.windows, win)
	if a.activeWindowID == "" {
		a.activeWindowID = win.ID
	}
	return nil
}

// CloseWindow closes one window and its tabs. Its ⌘⇧T stack survives at the
// app level so a closed tab can still come back.
func (a *AppState) CloseWindow(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closeWindowLocked(id, true)
}

// NewTab adds a tab and activates it, hydrating its document immediately.
func (a *AppState) NewTab(winID, docKey string) (*TabState, error) {
	return a.AddTab(winID, docKey, true)
}

// AddTab adds a tab. When activate is false its documents stay unloaded until
// ActivateTab, which is how 15 restored tabs cost one document load.
func (a *AppState) AddTab(winID, docKey string, activate bool) (*TabState, error) {
	if strings.TrimSpace(docKey) == "" {
		return nil, fmt.Errorf("shell: tab needs a document key")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return nil, fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	previousActive := win.ActiveTabID
	tab := a.newTabLocked(docKey)
	win.Tabs = append(win.Tabs, tab)
	if win.ActiveTabID == "" {
		win.ActiveTabID = tab.ID
	}
	if activate {
		if err := a.activateTabLocked(win, tab); err != nil {
			win.Tabs = win.Tabs[:len(win.Tabs)-1]
			win.ActiveTabID = previousActive
			return nil, err
		}
	}
	return tab, nil
}

// ActivateTab makes tabID active and hydrates it if this is its first
// activation.
func (a *AppState) ActivateTab(winID, tabID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	a.activeWindowID = win.ID
	return a.activateTabLocked(win, tab)
}

// TabTitle returns the current title of a tab.
func (a *AppState) TabTitle(winID, tabID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return ""
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return ""
	}
	return tab.Title
}

// ReorderTab moves a tab to index, clamped to the window's range.
func (a *AppState) ReorderTab(winID, tabID string, index int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	_, err := a.reorderTabLocked(win, tabID, index)
	return err
}

// reorderTabLocked moves tabID to index, a position in the window after the
// tab is taken out, clamped to the window's range.
func (a *AppState) reorderTabLocked(win *WindowState, tabID string, index int) (*TabState, error) {
	from := -1
	for i, tab := range win.Tabs {
		if tab.ID == tabID {
			from = i
			break
		}
	}
	if from < 0 {
		return nil, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	index = max(0, min(index, len(win.Tabs)-1))
	tab := win.Tabs[from]
	win.Tabs = append(win.Tabs[:from], win.Tabs[from+1:]...)
	win.Tabs = append(win.Tabs, nil)
	copy(win.Tabs[index+1:], win.Tabs[index:])
	win.Tabs[index] = tab
	return tab, nil
}

// MoveTabToWindow moves a tab to an insertion slot of another window, or
// reorders it within its own. index is the slot in the destination list
// before the tab is taken out (0..len(Tabs)), as a drop between two tabs
// names it: dropping on the right half of a tab names the slot after it, so
// moving rightward subtracts one before the clamped reorder. The tab keeps
// its split tree and its pooled document, including unsaved state and undo
// history. A source window left without tabs closes and its reopen stack
// moves to the app.
func (a *AppState) MoveTabToWindow(srcWinID, tabID, dstWinID string, index int) (*WindowState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	src := a.windowLocked(srcWinID)
	if src == nil {
		return nil, fmt.Errorf("%w: %s", ErrWindowNotFound, srcWinID)
	}
	if srcWinID == dstWinID {
		from := -1
		for i, tab := range src.Tabs {
			if tab.ID == tabID {
				from = i
				break
			}
		}
		if from < 0 {
			return nil, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
		}
		slot := max(0, min(index, len(src.Tabs)))
		target := slot
		if from < slot {
			target--
		}
		if _, err := a.reorderTabLocked(src, tabID, target); err != nil {
			return nil, err
		}
		return src, nil
	}
	dst := a.windowLocked(dstWinID)
	if dst == nil {
		return nil, fmt.Errorf("%w: %s", ErrWindowNotFound, dstWinID)
	}
	from := -1
	for i, tab := range src.Tabs {
		if tab.ID == tabID {
			from = i
			break
		}
	}
	if from < 0 {
		return nil, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	tab := src.Tabs[from]
	wasActive := src.ActiveTabID == tab.ID
	previousActiveWindow := a.activeWindowID
	dstActive := dst.ActiveTabID
	slot := max(0, min(index, len(dst.Tabs)))

	src.Tabs = append(src.Tabs[:from], src.Tabs[from+1:]...)
	dst.Tabs = append(dst.Tabs, nil)
	copy(dst.Tabs[slot+1:], dst.Tabs[slot:])
	dst.Tabs[slot] = tab
	dst.ActiveTabID = tab.ID
	a.activeWindowID = dst.ID
	if err := a.activateTabLocked(dst, tab); err != nil {
		dst.Tabs = append(dst.Tabs[:slot], dst.Tabs[slot+1:]...)
		dst.ActiveTabID = dstActive
		src.Tabs = append(src.Tabs, nil)
		copy(src.Tabs[from+1:], src.Tabs[from:])
		src.Tabs[from] = tab
		a.activeWindowID = previousActiveWindow
		return nil, err
	}
	if len(src.Tabs) == 0 {
		a.orphanReopen = append(a.orphanReopen, src.ReopenStack...)
		src.ReopenStack = nil
		a.removeWindowLocked(src.ID)
	} else if wasActive {
		next := src.Tabs[min(from, len(src.Tabs)-1)]
		if err := a.activateTabLocked(src, next); err != nil {
			return dst, err
		}
	}
	return dst, nil
}

// CloseTab closes a tab and pushes it onto the window's ⌘⇧T stack. Closing
// the last tab closes the window.
func (a *AppState) CloseTab(winID, tabID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	return a.closeTabLocked(win, tabID)
}

// ReopenClosedTab restores the most recently closed tab. An empty winID uses
// the active window; a window is created only when an app-level closed tab
// actually exists.
func (a *AppState) ReopenClosedTab(winID string) (*TabState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var win *WindowState
	if winID != "" {
		win = a.windowLocked(winID)
		if win == nil {
			return nil, fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
		}
	} else {
		win = a.activeWindowLocked()
	}
	var closed *ClosedTab
	fromWindow := false
	if win != nil {
		if n := len(win.ReopenStack); n > 0 {
			closed = win.ReopenStack[n-1]
			fromWindow = true
		}
	}
	if closed == nil {
		fromWindow = false
		if n := len(a.orphanReopen); n > 0 {
			closed = a.orphanReopen[n-1]
		}
	}
	if closed == nil || closed.Tab == nil {
		return nil, ErrReopenStackEmpty
	}

	previousActiveWindow := a.activeWindowID
	createdWindow := false
	if win == nil {
		win = a.newWindowLocked()
		createdWindow = true
		a.activeWindowID = win.ID
	}
	previousActiveTab := win.ActiveTabID
	if fromWindow {
		n := len(win.ReopenStack)
		closed = win.ReopenStack[n-1]
		win.ReopenStack = win.ReopenStack[:n-1]
	} else {
		n := len(a.orphanReopen)
		closed = a.orphanReopen[n-1]
		a.orphanReopen = a.orphanReopen[:n-1]
	}
	tab := closed.Tab
	index := max(0, min(closed.Index, len(win.Tabs)))
	win.Tabs = append(win.Tabs, nil)
	copy(win.Tabs[index+1:], win.Tabs[index:])
	win.Tabs[index] = tab
	if err := a.activateTabLocked(win, tab); err != nil {
		win.Tabs = append(win.Tabs[:index], win.Tabs[index+1:]...)
		win.ActiveTabID = previousActiveTab
		if fromWindow {
			win.ReopenStack = append(win.ReopenStack, closed)
		} else {
			a.orphanReopen = append(a.orphanReopen, closed)
		}
		if createdWindow {
			a.removeWindowLocked(win.ID)
			a.activeWindowID = previousActiveWindow
		}
		return nil, err
	}
	a.activeWindowID = win.ID
	return tab, nil
}

// MoveTabToNewWindow detaches a tab into a fresh window. A source window left
// without tabs closes.
func (a *AppState) MoveTabToNewWindow(winID, tabID string) (*WindowState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	src := a.windowLocked(winID)
	if src == nil {
		return nil, fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	index := -1
	for i, tab := range src.Tabs {
		if tab.ID == tabID {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	tab := src.Tabs[index]
	wasActive := src.ActiveTabID == tab.ID
	src.Tabs = append(src.Tabs[:index], src.Tabs[index+1:]...)
	dst := a.newWindowLocked()
	dst.Tabs = append(dst.Tabs, tab)
	dst.ActiveTabID = tab.ID
	dst.Sidebar = src.Sidebar
	a.activeWindowID = dst.ID
	if err := a.activateTabLocked(dst, tab); err != nil {
		return nil, err
	}
	if len(src.Tabs) == 0 {
		a.orphanReopen = append(a.orphanReopen, src.ReopenStack...)
		a.removeWindowLocked(src.ID)
	} else if wasActive {
		next := src.Tabs[min(index, len(src.Tabs)-1)]
		if err := a.activateTabLocked(src, next); err != nil {
			return dst, err
		}
	}
	return dst, nil
}

// MergeAllWindows moves every tab into the active window and closes the rest.
func (a *AppState) MergeAllWindows() (*WindowState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.windows) == 0 {
		return nil, ErrNoActiveWindow
	}
	target := a.activeWindowLocked()
	if target == nil {
		target = a.windows[0]
	}
	for _, win := range append([]*WindowState(nil), a.windows...) {
		if win.ID == target.ID {
			continue
		}
		target.Tabs = append(target.Tabs, win.Tabs...)
		target.ReopenStack = append(target.ReopenStack, win.ReopenStack...)
		win.Tabs = nil
		win.ReopenStack = nil
		a.removeWindowLocked(win.ID)
	}
	a.activeWindowID = target.ID
	if target.ActiveTab() == nil && len(target.Tabs) > 0 {
		if err := a.activateTabLocked(target, target.Tabs[0]); err != nil {
			return target, err
		}
	}
	return target, nil
}

// SplitPane splits paneID in two along axis and focuses the new pane. An
// empty docKey reuses the pane's document.
func (a *AppState) SplitPane(winID, tabID, paneID string, axis SplitAxis, docKey string, mode PaneMode) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return "", fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return "", fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	leaf := tab.Leaf(paneID)
	if leaf == nil {
		return "", fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	if docKey == "" {
		docKey = leaf.DocKey
	}
	if normalized, err := a.pool.NormalizeKey(docKey); err == nil {
		docKey = normalized
	}
	if err := a.ensureHydratedLocked(tab); err != nil {
		return "", err
	}
	md, err := a.pool.Acquire(docKey)
	if err != nil {
		return "", err
	}
	if md != nil {
		if key := md.CanonicalKey(); key != "" {
			docKey = key
		}
	}
	newPaneID := a.newPaneID()
	if !splitLeaf(tab.Root, paneID, newPaneID, docKey, mode, axis) {
		_ = a.pool.Release(docKey)
		return "", fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	tab.FocusedPaneID = newPaneID
	if md != nil && tab.Title == "" {
		tab.Title = md.Title()
	}
	return newPaneID, nil
}

// SplitSameDocDualMode toggles the same-document WYSIWYG+source pair. A
// WYSIWYG pane without a source sibling splits right; a source sibling
// closes; a lone source pane turns back into WYSIWYG.
func (a *AppState) SplitSameDocDualMode(winID, tabID, paneID string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return "", fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return "", fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	leaf := tab.Leaf(paneID)
	if leaf == nil {
		return "", fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	if err := a.ensureHydratedLocked(tab); err != nil {
		return "", err
	}
	if leaf.Mode == PaneSource {
		if rich := a.paneWithDocModeLocked(tab, leaf.DocKey, PaneWYSIWYG); rich != nil && rich.PaneID != leaf.PaneID {
			if err := a.closePaneLocked(win, tab, leaf.PaneID); err != nil {
				return "", err
			}
			return focusedPaneInTab(tab), nil
		}
		leaf.Mode = PaneWYSIWYG
		tab.FocusedPaneID = leaf.PaneID
		return leaf.PaneID, nil
	}
	if source := a.paneWithDocModeLocked(tab, leaf.DocKey, PaneSource); source != nil {
		if err := a.closePaneLocked(win, tab, source.PaneID); err != nil {
			return "", err
		}
		return focusedPaneInTab(tab), nil
	}
	md, err := a.pool.Acquire(leaf.DocKey)
	if err != nil {
		return "", err
	}
	newPaneID := a.newPaneID()
	if !splitLeaf(tab.Root, leaf.PaneID, newPaneID, leaf.DocKey, PaneSource, SplitHorizontal) {
		_ = a.pool.Release(leaf.DocKey)
		return "", fmt.Errorf("%w: %s", ErrPaneNotFound, leaf.PaneID)
	}
	tab.FocusedPaneID = newPaneID
	if md != nil && tab.Title == "" {
		tab.Title = md.Title()
	}
	return newPaneID, nil
}

// TogglePaneMode flips one pane between WYSIWYG and Source in place, without
// splitting or closing anything. The pane keeps the keyboard focus.
func (a *AppState) TogglePaneMode(winID, tabID, paneID string) (PaneMode, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return PaneWYSIWYG, fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return PaneWYSIWYG, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	leaf := tab.Leaf(paneID)
	if leaf == nil {
		return PaneWYSIWYG, fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	if err := a.ensureHydratedLocked(tab); err != nil {
		return leaf.Mode, err
	}
	if leaf.Mode == PaneSource {
		leaf.Mode = PaneWYSIWYG
	} else {
		leaf.Mode = PaneSource
	}
	tab.FocusedPaneID = paneID
	a.activeWindowID = win.ID
	win.ActiveTabID = tab.ID
	return leaf.Mode, nil
}

// ClosePane collapses a pane into its sibling and focuses the sibling. The
// last pane closes its tab, and the last tab closes its window.
func (a *AppState) ClosePane(winID, tabID, paneID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	return a.closePaneLocked(win, tab, paneID)
}

// FocusPane puts keyboard focus on paneID.
func (a *AppState) FocusPane(winID, tabID, paneID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	if tab.Leaf(paneID) == nil {
		return fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	tab.FocusedPaneID = paneID
	a.activeWindowID = win.ID
	win.ActiveTabID = tab.ID
	return nil
}

// FocusedPane returns the focused pane of a tab.
func (a *AppState) FocusedPane(winID, tabID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return ""
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return ""
	}
	if leaf := tab.FocusedLeaf(); leaf != nil {
		return leaf.PaneID
	}
	return ""
}

// FocusDirection moves focus to the nearest pane left, right, above or below
// the focused pane, using the split tree's geometry.
func (a *AppState) FocusDirection(winID, tabID string, dir FocusDirection) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	win := a.windowLocked(winID)
	if win == nil {
		return "", fmt.Errorf("%w: %s", ErrWindowNotFound, winID)
	}
	tab := a.tabLocked(win, tabID)
	if tab == nil {
		return "", fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	current := tab.FocusedLeaf()
	if current == nil {
		return "", fmt.Errorf("%w: empty tab", ErrPaneNotFound)
	}
	rects := map[string]paneRect{}
	layoutPane(tab.Root, paneRect{x: 0, y: 0, w: 1, h: 1}, rects)
	cur, ok := rects[current.PaneID]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrPaneNotFound, current.PaneID)
	}
	bestID := ""
	bestPrimary, bestSecondary := math.Inf(1), math.Inf(1)
	for paneID, candidate := range rects {
		if paneID == current.PaneID {
			continue
		}
		primary, secondary, ok := directionScore(cur, candidate, dir)
		if !ok {
			continue
		}
		better := primary < bestPrimary-1e-9 ||
			(math.Abs(primary-bestPrimary) <= 1e-9 && secondary < bestSecondary-1e-9) ||
			(math.Abs(primary-bestPrimary) <= 1e-9 && math.Abs(secondary-bestSecondary) <= 1e-9 && (bestID == "" || paneID < bestID))
		if better {
			bestID, bestPrimary, bestSecondary = paneID, primary, secondary
		}
	}
	if bestID == "" {
		return "", ErrNoFocusTarget
	}
	tab.FocusedPaneID = bestID
	return bestID, nil
}

// PushOverlayFocus records the exact current pane so Esc can restore it.
func (a *AppState) PushOverlayFocus() error { return a.PushOverlayFocusNamed("") }

// PushOverlayFocusNamed is PushOverlayFocus with a label for diagnostics.
func (a *AppState) PushOverlayFocusNamed(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	target, ok := a.focusTargetLocked()
	if !ok {
		return ErrNoActiveWindow
	}
	target.Overlay = name
	a.overlays = append(a.overlays, target)
	return nil
}

// PopOverlayFocus restores the pane recorded by the matching push. It
// returns ErrFocusTargetGone if that pane or tab was closed meanwhile.
func (a *AppState) PopOverlayFocus() (FocusTarget, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.overlays); n > 0 {
		target := a.overlays[n-1]
		a.overlays = a.overlays[:n-1]
		win := a.windowLocked(target.WindowID)
		if win == nil {
			return target, ErrFocusTargetGone
		}
		tab := a.tabLocked(win, target.TabID)
		if tab == nil || tab.Leaf(target.PaneID) == nil {
			return target, ErrFocusTargetGone
		}
		a.activeWindowID = win.ID
		win.ActiveTabID = tab.ID
		tab.FocusedPaneID = target.PaneID
		return target, nil
	}
	return FocusTarget{}, ErrFocusTargetGone
}

// OverlayFocusDepth returns how many overlays are on the focus stack.
func (a *AppState) OverlayFocusDepth() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.overlays)
}

// RenameDocument renames an open document and updates every pane key through
// the pool's rename hook.
func (a *AppState) RenameDocument(oldKey, newPath string) (string, error) {
	return a.pool.RenamePath(oldKey, newPath)
}

// NormalizeWindow repairs zero-value sidebar fields, empty tab IDs and stale
// focus pointers in a restored window.
func NormalizeWindow(win *WindowState) {
	if win == nil {
		return
	}
	if win.Sidebar.Width <= 0 {
		win.Sidebar.Width = 240
	}
	if win.Sidebar.Panel != SidebarFiles && win.Sidebar.Panel != SidebarOutline {
		win.Sidebar.Panel = SidebarFiles
	}
	for _, tab := range win.Tabs {
		if tab == nil {
			continue
		}
		if tab.ID == "" {
			tab.ID = "tab"
		}
		if tab.Root == nil {
			tab.Root = Leaf(tab.ID+"-pane", "draft:"+tab.ID, PaneWYSIWYG)
		}
		if len(tab.Root.PaneIDs()) == 0 {
			tab.Root = Leaf(tab.ID+"-pane", "draft:"+tab.ID, PaneWYSIWYG)
		}
		if tab.Leaf(tab.FocusedPaneID) == nil {
			tab.FocusedPaneID = tab.Root.PaneIDs()[0]
		}
		if tab.Title == "" {
			if leaf := tab.FocusedLeaf(); leaf != nil {
				tab.Title = DisplayName(leaf.DocKey)
			}
		}
	}
	if win.ActiveTab() == nil && len(win.Tabs) > 0 {
		win.ActiveTabID = win.Tabs[0].ID
	}
}

func (a *AppState) activateTabLocked(win *WindowState, tab *TabState) error {
	if err := a.ensureHydratedLocked(tab); err != nil {
		return err
	}
	win.ActiveTabID = tab.ID
	if tab.FocusedLeaf() == nil {
		if ids := tab.Root.PaneIDs(); len(ids) > 0 {
			tab.FocusedPaneID = ids[0]
		}
	}
	return nil
}

func (a *AppState) ensureHydratedLocked(tab *TabState) error {
	if tab == nil || tab.Hydrated {
		return nil
	}
	if tab.Root == nil {
		return fmt.Errorf("%w: empty tab", ErrTabNotFound)
	}
	acquired := make([]string, 0, len(tab.Root.PaneIDs()))
	for _, paneID := range tab.Root.PaneIDs() {
		leaf := tab.Leaf(paneID)
		if leaf == nil {
			continue
		}
		if leaf.DocKey == "" {
			for _, key := range acquired {
				_ = a.pool.Release(key)
			}
			return fmt.Errorf("shell: pane %s has no document key", paneID)
		}
		md, err := a.pool.Acquire(leaf.DocKey)
		if err != nil {
			for _, key := range acquired {
				_ = a.pool.Release(key)
			}
			return err
		}
		key := leaf.DocKey
		if md != nil {
			if canonical := md.CanonicalKey(); canonical != "" {
				key = canonical
				leaf.DocKey = canonical
			}
		}
		acquired = append(acquired, key)
		if md != nil && tab.Title == "" {
			tab.Title = md.Title()
		}
	}
	tab.Hydrated = true
	return nil
}

func (a *AppState) closeTabLocked(win *WindowState, tabID string) error {
	index := -1
	for i, tab := range win.Tabs {
		if tab.ID == tabID {
			index = i
			break
		}
	}
	if index < 0 {
		return fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}
	tab := win.Tabs[index]
	wasActive := win.ActiveTabID == tab.ID
	win.Tabs = append(win.Tabs[:index], win.Tabs[index+1:]...)
	a.pushClosedTabLocked(win, tab, index, wasActive)
	if len(win.Tabs) == 0 {
		return a.closeWindowLocked(win.ID, false)
	}
	if wasActive {
		next := win.Tabs[min(index, len(win.Tabs)-1)]
		return a.activateTabLocked(win, next)
	}
	return nil
}

func (a *AppState) closePaneLocked(win *WindowState, tab *TabState, paneID string) error {
	leaf := tab.Leaf(paneID)
	if leaf == nil {
		return fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	wasFocused := tab.FocusedPaneID == paneID
	sibling := siblingOf(tab.Root, paneID)
	replacement, ok := removeLeaf(tab.Root, paneID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrPaneNotFound, paneID)
	}
	if replacement == nil {
		return a.closeTabLocked(win, tab.ID)
	}
	tab.Root = replacement
	if tab.Hydrated {
		_ = a.pool.Release(leaf.DocKey)
	}
	if wasFocused || tab.Leaf(tab.FocusedPaneID) == nil {
		if siblingID := firstLeafID(sibling); siblingID != "" {
			tab.FocusedPaneID = siblingID
		} else {
			tab.FocusedPaneID = firstLeafID(replacement)
		}
	}
	return nil
}

func (a *AppState) pushClosedTabLocked(win *WindowState, tab *TabState, index int, wasActive bool) {
	win.ReopenStack = append(win.ReopenStack, &ClosedTab{
		Tab:       tab,
		Index:     index,
		WasActive: wasActive,
		ClosedAt:  time.Now(),
	})
	for len(win.ReopenStack) > reopenStackLimit {
		evicted := win.ReopenStack[0]
		win.ReopenStack = win.ReopenStack[1:]
		a.releaseClosedTabLocked(evicted)
	}
}

func (a *AppState) releaseClosedTabLocked(closed *ClosedTab) {
	if closed == nil || closed.Tab == nil || !closed.Tab.Hydrated {
		return
	}
	for _, key := range closed.Tab.PaneDocKeys() {
		_ = a.pool.Release(key)
	}
}

func (a *AppState) closeWindowLocked(id string, releaseTabs bool) error {
	win := a.windowLocked(id)
	if win == nil {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, id)
	}
	if releaseTabs {
		for _, tab := range win.Tabs {
			if tab == nil || !tab.Hydrated {
				continue
			}
			for _, key := range tab.PaneDocKeys() {
				_ = a.pool.Release(key)
			}
		}
	}
	a.orphanReopen = append(a.orphanReopen, win.ReopenStack...)
	win.ReopenStack = nil
	a.removeWindowLocked(id)
	return nil
}

func (a *AppState) removeWindowLocked(id string) {
	for i, win := range a.windows {
		if win.ID != id {
			continue
		}
		a.windows = append(a.windows[:i], a.windows[i+1:]...)
		break
	}
	if a.activeWindowID == id {
		a.activeWindowID = ""
		if len(a.windows) > 0 {
			a.activeWindowID = a.windows[len(a.windows)-1].ID
		}
	}
}

func (a *AppState) newWindowLocked() *WindowState {
	win := &WindowState{
		ID:      a.newWindowID(),
		Sidebar: DefaultSidebar(),
	}
	a.windows = append(a.windows, win)
	return win
}

func (a *AppState) newTabLocked(docKey string) *TabState {
	if normalized, err := a.pool.NormalizeKey(docKey); err == nil {
		docKey = normalized
	}
	paneID := a.newPaneID()
	tab := &TabState{
		ID:            a.newTabID(),
		Title:         a.titleForLocked(docKey),
		Root:          Leaf(paneID, docKey, PaneWYSIWYG),
		FocusedPaneID: paneID,
	}
	return tab
}

func (a *AppState) titleForLocked(docKey string) string {
	if md := a.pool.Get(docKey); md != nil {
		return md.Title()
	}
	return DisplayName(docKey)
}

func (a *AppState) focusedPaneLocked(win *WindowState) string {
	tab := win.ActiveTab()
	if tab == nil {
		return ""
	}
	return focusedPaneInTab(tab)
}

func focusedPaneInTab(tab *TabState) string {
	if tab == nil {
		return ""
	}
	if leaf := tab.FocusedLeaf(); leaf != nil {
		return leaf.PaneID
	}
	return ""
}

func (a *AppState) paneWithDocModeLocked(tab *TabState, docKey string, mode PaneMode) *SplitNode {
	for _, paneID := range tab.Root.PaneIDs() {
		leaf := tab.Leaf(paneID)
		if leaf != nil && leaf.DocKey == docKey && leaf.Mode == mode {
			return leaf
		}
	}
	return nil
}

func (a *AppState) focusTargetLocked() (FocusTarget, bool) {
	win := a.activeWindowLocked()
	if win == nil {
		return FocusTarget{}, false
	}
	tab := win.ActiveTab()
	if tab == nil {
		return FocusTarget{}, false
	}
	leaf := tab.FocusedLeaf()
	if leaf == nil {
		return FocusTarget{}, false
	}
	return FocusTarget{WindowID: win.ID, TabID: tab.ID, PaneID: leaf.PaneID}, true
}

func (a *AppState) windowLocked(id string) *WindowState {
	for _, win := range a.windows {
		if win.ID == id {
			return win
		}
	}
	return nil
}

func (a *AppState) activeWindowLocked() *WindowState {
	if a.activeWindowID != "" {
		if win := a.windowLocked(a.activeWindowID); win != nil {
			return win
		}
	}
	if len(a.windows) > 0 {
		return a.windows[0]
	}
	return nil
}

func (a *AppState) tabLocked(win *WindowState, id string) *TabState {
	for _, tab := range win.Tabs {
		if tab.ID == id {
			return tab
		}
	}
	return nil
}

func (a *AppState) newWindowID() string {
	a.nextWindow++
	return fmt.Sprintf("win-%d", a.nextWindow)
}

func (a *AppState) newTabID() string {
	a.nextTab++
	return fmt.Sprintf("tab-%d", a.nextTab)
}

func (a *AppState) newPaneID() string {
	a.nextPane++
	return fmt.Sprintf("pane-%d", a.nextPane)
}

func (a *AppState) bumpCounters(win *WindowState) {
	a.nextWindow = max(a.nextWindow, numericSuffix(win.ID, "win-"))
	for _, tab := range win.Tabs {
		a.bumpTabCounters(tab)
	}
	for _, closed := range win.ReopenStack {
		if closed != nil {
			a.bumpTabCounters(closed.Tab)
		}
	}
	for _, closed := range a.orphanReopen {
		if closed != nil {
			a.bumpTabCounters(closed.Tab)
		}
	}
}

func (a *AppState) bumpTabCounters(tab *TabState) {
	if tab == nil {
		return
	}
	a.nextTab = max(a.nextTab, numericSuffix(tab.ID, "tab-"))
	if tab.Root == nil {
		return
	}
	for _, paneID := range tab.Root.PaneIDs() {
		a.nextPane = max(a.nextPane, numericSuffix(paneID, "pane-"))
	}
}

func numericSuffix(id, prefix string) int {
	if !strings.HasPrefix(id, prefix) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, prefix))
	if err != nil {
		return 0
	}
	return n
}

func (a *AppState) renameHook(oldKey, newKey string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	newTitle := DisplayName(newKey)
	seen := map[*TabState]bool{}
	renameTab := func(tab *TabState) {
		if tab == nil || seen[tab] {
			return
		}
		seen[tab] = true
		matched := false
		if tab.Root != nil {
			for _, paneID := range tab.Root.PaneIDs() {
				leaf := tab.Leaf(paneID)
				if leaf != nil && leaf.DocKey == oldKey {
					leaf.DocKey = newKey
					matched = true
				}
			}
		}
		if matched {
			tab.Title = newTitle
		}
	}
	for _, win := range a.windows {
		for _, tab := range win.Tabs {
			renameTab(tab)
		}
		for _, closed := range win.ReopenStack {
			if closed != nil {
				renameTab(closed.Tab)
			}
		}
	}
	for _, closed := range a.orphanReopen {
		if closed != nil {
			renameTab(closed.Tab)
		}
	}
}

type paneRect struct {
	x, y, w, h float64
}

func (r paneRect) centerX() float64 { return r.x + r.w/2 }
func (r paneRect) centerY() float64 { return r.y + r.h/2 }

func layoutPane(node *SplitNode, area paneRect, out map[string]paneRect) {
	if node == nil {
		return
	}
	if node.IsLeaf() {
		out[node.PaneID] = area
		return
	}
	ratio := float64(node.Ratio)
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}
	if node.Axis == SplitVertical {
		layoutPane(node.First, paneRect{x: area.x, y: area.y, w: area.w, h: area.h * ratio}, out)
		layoutPane(node.Second, paneRect{x: area.x, y: area.y + area.h*ratio, w: area.w, h: area.h * (1 - ratio)}, out)
		return
	}
	layoutPane(node.First, paneRect{x: area.x, y: area.y, w: area.w * ratio, h: area.h}, out)
	layoutPane(node.Second, paneRect{x: area.x + area.w*ratio, y: area.y, w: area.w * (1 - ratio), h: area.h}, out)
}

func directionScore(cur, candidate paneRect, dir FocusDirection) (primary, secondary float64, ok bool) {
	const eps = 1e-9
	switch dir {
	case FocusLeft:
		if candidate.centerX() >= cur.centerX()-eps {
			return 0, 0, false
		}
		primary = cur.x - (candidate.x + candidate.w)
		secondary = math.Abs(candidate.centerY() - cur.centerY())
	case FocusRight:
		if candidate.centerX() <= cur.centerX()+eps {
			return 0, 0, false
		}
		primary = candidate.x - (cur.x + cur.w)
		secondary = math.Abs(candidate.centerY() - cur.centerY())
	case FocusUp:
		if candidate.centerY() >= cur.centerY()-eps {
			return 0, 0, false
		}
		primary = cur.y - (candidate.y + candidate.h)
		secondary = math.Abs(candidate.centerX() - cur.centerX())
	case FocusDown:
		if candidate.centerY() <= cur.centerY()+eps {
			return 0, 0, false
		}
		primary = candidate.y - (cur.y + cur.h)
		secondary = math.Abs(candidate.centerX() - cur.centerX())
	default:
		return 0, 0, false
	}
	primary = max(primary, 0)
	return primary, secondary, true
}

func splitLeaf(node *SplitNode, paneID, newPaneID, docKey string, mode PaneMode, axis SplitAxis) bool {
	if node == nil {
		return false
	}
	if node.IsLeaf() {
		if node.PaneID != paneID {
			return false
		}
		old := *node
		node.PaneID = ""
		node.DocKey = ""
		node.Mode = PaneWYSIWYG
		node.Axis = axis
		node.Ratio = 0.5
		node.First = &old
		node.Second = Leaf(newPaneID, docKey, mode)
		return true
	}
	return splitLeaf(node.First, paneID, newPaneID, docKey, mode, axis) ||
		splitLeaf(node.Second, paneID, newPaneID, docKey, mode, axis)
}

func removeLeaf(node *SplitNode, paneID string) (*SplitNode, bool) {
	if node == nil {
		return nil, false
	}
	if node.IsLeaf() {
		if node.PaneID == paneID {
			return nil, true
		}
		return node, false
	}
	if replacement, ok := removeLeaf(node.First, paneID); ok {
		if replacement == nil {
			return node.Second, true
		}
		node.First = replacement
		return node, true
	}
	if replacement, ok := removeLeaf(node.Second, paneID); ok {
		if replacement == nil {
			return node.First, true
		}
		node.Second = replacement
		return node, true
	}
	return node, false
}

func siblingOf(node *SplitNode, paneID string) *SplitNode {
	if node == nil || !node.IsBranch() {
		return nil
	}
	if node.First.IsLeaf() && node.First.PaneID == paneID {
		return node.Second
	}
	if node.Second.IsLeaf() && node.Second.PaneID == paneID {
		return node.First
	}
	if sibling := siblingOf(node.First, paneID); sibling != nil {
		return sibling
	}
	return siblingOf(node.Second, paneID)
}

func firstLeafID(node *SplitNode) string {
	if node == nil {
		return ""
	}
	if node.IsLeaf() {
		return node.PaneID
	}
	if id := firstLeafID(node.First); id != "" {
		return id
	}
	return firstLeafID(node.Second)
}

// SortedPaneIDs is a small helper for deterministic UI iteration.
func SortedPaneIDs(node *SplitNode) []string {
	ids := node.PaneIDs()
	sort.Strings(ids)
	return ids
}
