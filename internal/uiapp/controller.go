package uiapp

import (
	"context"
	"errors"
	"fmt"
	"github.com/KurobaRemu/Runa/internal/assets"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/search"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/richtext"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	hotExitDelay = 500 * time.Millisecond
	noticeTTL    = 1800 * time.Millisecond
)

type Options struct{ StateDir string; Language i18n.Lang; Watch bool }

type observer struct{ cancel, refresh func() }

// DirtyCloseTarget is a dirty document that would lose its last open pane
// reference when a pane, tab, or window closes.
type DirtyCloseTarget struct {
	Key   string
	Title string
	Draft bool
}

type Controller struct {
	mu          sync.Mutex
	app         *shell.AppState
	store       *settings.Store
	sessions    *settings.SessionStore
	drafts      *settings.DraftStore
	config      settings.Settings
	lang        i18n.Lang
	typography  theme.Typography
	tree        *workspace.Tree
	timer       *time.Timer
	closed      bool
	notice      i18n.Key
	noticeUntil time.Time
	noticeGen   int
	subs        map[int]func()
	layouts     map[int]func()
	gitSubs     map[int]func()
	nextSub     int
	watchOn     bool
	watches     map[string]context.CancelFunc
	observers   map[string]observer
	syncing     map[string]bool
	postUI      func(string, func())
	richChanged func(string)
	lastErr     error
	recent      []string
	stateDir    string
	imagePool   *richtext.AssetPool
	images      map[string]*documentImageSource
	clipboard   clipboardReader
}

func NewController(opts Options) (*Controller, error) {
	store := settings.NewStore(opts.StateDir)
	cfg, cfgErr := store.Load()
	if opts.Language != "" {
		cfg.Language = settings.Language(opts.Language)
	}
	drafts := settings.NewDraftStore(opts.StateDir)
	allDrafts, err := drafts.List()
	if err != nil {
		return nil, err
	}
	loader := func(key string) (*richtext.Document, error) {
		if draft, err := drafts.Load(key); err == nil {
			return richtext.NewMarkdownDocument(string(draft.Content)), nil
		}
		if shell.IsDraftKey(key) {
			return richtext.NewMarkdownDocument(""), nil
		}
		data, err := os.ReadFile(key)
		if err != nil {
			return nil, err
		}
		return richtext.NewMarkdownDocument(string(data)), nil
	}
	c := &Controller{app: shell.NewAppState(nil, loader), store: store, sessions: settings.NewSessionStore(opts.StateDir),
		drafts: drafts, config: cfg, lang: i18n.Lang(cfg.Language), typography: typography(cfg),
		subs: map[int]func(){}, layouts: map[int]func(){}, gitSubs: map[int]func(){}, watches: map[string]context.CancelFunc{},
		observers: map[string]observer{}, syncing: map[string]bool{}, watchOn: opts.Watch, lastErr: cfgErr,
		stateDir: store.BaseDir(), imagePool: richtext.NewAssetPool(), images: map[string]*documentImageSource{},
		clipboard: systemClipboard{}}
	session, err := c.sessions.Load()
	if err != nil {
		return nil, err
	}
	for _, win := range session.Windows {
		if win != nil {
			_ = c.app.InsertWindow(win)
		}
	}
	if session.ActiveWindowID != "" {
		_ = c.app.SetActiveWindow(session.ActiveWindowID)
	}
	win := c.app.ActiveWindow()
	if win == nil {
		win = c.newWindow()
	}
	referenced := map[string]bool{}
	for _, key := range c.openKeys() {
		referenced[key] = true
	}
	for _, draft := range allDrafts {
		if referenced[draft.Key] {
			continue
		}
		tab, err := c.app.AddTab(win.ID, draft.Key, false)
		if err != nil {
			continue
		}
		tab.Title, referenced[draft.Key] = shell.DisplayName(draft.Key), true
	}
	for _, w := range c.app.Windows() {
		if tab := w.ActiveTab(); tab != nil {
			_ = c.app.ActivateTab(w.ID, tab.ID)
			c.restoreTab(tab)
		} else if w.ID == win.ID {
			_, _ = c.newDraftIn(w.ID, "")
		}
	}
	_ = c.app.SetActiveWindow(win.ID)
	for _, key := range c.openKeys() {
		c.recordRecent(key)
	}
	return c, nil
}

func typography(cfg settings.Settings) theme.Typography {
	t := theme.DefaultTypography()
	t.FontPreset = string(cfg.FontPreset)
	switch cfg.FontPreset {
	case settings.FontSans:
		t.FontFamily = theme.SansFontStack
	case settings.FontSerif:
		t.FontFamily = theme.SerifFontStack
	case settings.FontCustom:
		t.FontFamily = theme.DefaultTypography().FontFamily
		if strings.TrimSpace(cfg.CustomFontFamily) != "" {
			t.FontFamily = cfg.CustomFontFamily
		}
	}
	t.CodeFont, t.FontSize = cfg.CodeFont, float32(cfg.FontSize)
	t.LineHeight, t.MaxContentWidth = float32(cfg.LineHeight), float32(cfg.MaxContentWidth)
	return t
}

func (c *Controller) newDraftIn(winID, content string) (*shell.TabState, error) {
	md, err := c.app.DocumentPool().NewDraft(content)
	if err != nil { return nil, err }
	key := md.CanonicalKey()
	tab, err := c.app.NewTab(winID, key)
	_ = c.app.DocumentPool().Release(key)
	return tab, err
}

func (c *Controller) restoreDraft(key string) {
	draft, err := c.drafts.Load(key)
	if err != nil { return }
	if draft.ExternallyDeleted { _ = c.app.DocumentPool().MarkExternallyDeleted(key)
	} else if draft.Dirty { _ = c.app.DocumentPool().SetDirty(key, true) }
	if md := c.Document(key); md != nil && md.Doc != nil {
		md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: richtext.SourcePoint{Offset: draft.Cursor.Anchor},
			Caret: richtext.SourcePoint{Offset: draft.Cursor.Caret}})
	}
}

func (c *Controller) restoreTab(tab *shell.TabState) {
	for _, key := range tab.DocKeys() { c.restoreDraft(key); c.watchPath(key) }
}

func tabByID(win *shell.WindowState, id string) *shell.TabState { for _, tab := range win.Tabs { if tab.ID == id { return tab } }; return nil }

func (c *Controller) activateTab(win *shell.WindowState, tab *shell.TabState) {
	wasHydrated := tab.Hydrated; if c.app.ActivateTab(win.ID, tab.ID) == nil { for _, key := range tab.DocKeys() { if !wasHydrated { c.restoreDraft(key) }; c.watchPath(key) } }
}

func (c *Controller) App() *shell.AppState { return c.app }

func (c *Controller) Config() settings.Settings { c.mu.Lock(); defer c.mu.Unlock(); return c.config }

func (c *Controller) Language() i18n.Lang { c.mu.Lock(); defer c.mu.Unlock(); return i18n.Resolve(c.lang) }

func (c *Controller) Typography() theme.Typography { c.mu.Lock(); defer c.mu.Unlock(); return c.typography }

func (c *Controller) Touch() { c.changed() }

// Tree returns the workspace tree, safe to call while OpenFolder is loading
// another folder on a background goroutine.
func (c *Controller) Tree() *workspace.Tree {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tree
}

func (c *Controller) Document(key string) *shell.ManagedDoc { return c.app.DocumentPool().Get(key) }

func (c *Controller) RecentFiles() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.recent...)
}

func (c *Controller) recordRecent(path string) {
	if strings.TrimSpace(path) == "" || shell.IsDraftKey(path) {
		return
	}
	canonical, err := shell.CanonicalPath(path)
	if err != nil { return }
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []string{canonical}
	for _, item := range c.recent {
		if item != canonical { out = append(out, item) }
	}
	if len(out) > 20 { out = out[:20] }
	c.recent = out
}

func (c *Controller) renameRecentLocked(oldPath, newPath string) {
	if strings.TrimSpace(oldPath) == "" || strings.TrimSpace(newPath) == "" {
		return
	}
	if shell.IsDraftKey(oldPath) || shell.IsDraftKey(newPath) {
		return
	}
	oldCanonical, err := shell.CanonicalPath(oldPath)
	if err != nil {
		return
	}
	newCanonical, err := shell.CanonicalPath(newPath)
	if err != nil {
		return
	}
	if oldCanonical == newCanonical {
		return
	}
	oldPrefix := oldCanonical + string(os.PathSeparator)
	out := make([]string, 0, len(c.recent))
	seen := make(map[string]bool, len(c.recent))
	for _, item := range c.recent {
		normalized, updated := filepath.Clean(item), filepath.Clean(item)
		if normalized == oldCanonical {
			updated = newCanonical
		} else if strings.HasPrefix(normalized, oldPrefix) {
			updated = filepath.Join(newCanonical, strings.TrimPrefix(normalized, oldPrefix))
		}
		if seen[updated] {
			continue
		}
		seen[updated] = true
		out = append(out, updated)
	}
	c.recent = out
}

func (c *Controller) removeRecentLocked(path string) {
	if strings.TrimSpace(path) == "" || shell.IsDraftKey(path) {
		return
	}
	target, err := shell.CanonicalPath(path)
	if err != nil {
		return
	}
	target = filepath.Clean(target)
	prefix := target + string(os.PathSeparator)
	out := make([]string, 0, len(c.recent))
	for _, item := range c.recent {
		normalized := filepath.Clean(item)
		if normalized == target || strings.HasPrefix(normalized, prefix) {
			continue
		}
		out = append(out, normalized)
	}
	c.recent = out
}

func (c *Controller) renameRecent(oldPath, newPath string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renameRecentLocked(oldPath, newPath)
}

func (c *Controller) removeRecent(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeRecentLocked(path)
}

func (c *Controller) OpenFiles() []string {
	var out []string
	seen := map[string]bool{}
	for _, win := range c.Snapshot() {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				md := c.Document(key)
				if md == nil || md.Draft() || md.Path == "" || seen[md.Path] { continue }
				seen[md.Path] = true
				out = append(out, md.Path)
			}
		}
	}
	return out
}

func (c *Controller) WorkspaceFiles(ctx context.Context) ([]string, error) {
	tree := c.Tree()
	if tree == nil { return nil, nil }
	return search.ListFiles(ctx, tree.Root())
}

func (c *Controller) Snapshot() []*shell.WindowState { c.mu.Lock(); defer c.mu.Unlock(); return c.app.Snapshot() }

func (c *Controller) Subscribe(fn func()) func() {
	c.mu.Lock(); id := c.nextSub; c.nextSub++; c.subs[id] = fn; c.mu.Unlock()
	return func() { c.mu.Lock(); delete(c.subs, id); c.mu.Unlock() }
}

func (c *Controller) SubscribeLayout(fn func()) func() {
	c.mu.Lock(); id := c.nextSub; c.nextSub++; c.layouts[id] = fn; c.mu.Unlock()
	return func() { c.mu.Lock(); delete(c.layouts, id); c.mu.Unlock() }
}

// SubscribeGit tells fn when the workspace's git status changed.
func (c *Controller) SubscribeGit(fn func()) func() {
	c.mu.Lock(); id := c.nextSub; c.nextSub++; c.gitSubs[id] = fn; c.mu.Unlock()
	return func() { c.mu.Lock(); delete(c.gitSubs, id); c.mu.Unlock() }
}

func (c *Controller) changed() {
	c.schedule()
	c.emit(c.subs); c.emit(c.layouts)
}

func (c *Controller) metaChanged() { c.emit(c.subs) }

func (c *Controller) gitChanged()  { c.emit(c.gitSubs) }

func (c *Controller) emit(subs map[int]func()) {
	c.mu.Lock(); fns := make([]func(), 0, len(subs)); for _, fn := range subs { fns = append(fns, fn) }
	c.mu.Unlock(); for _, fn := range fns { fn() }
}

func (c *Controller) SetPostUI(fn func(string, func())) { c.mu.Lock(); c.postUI = fn; c.mu.Unlock() }

func (c *Controller) SetRichChangeHook(fn func(string)) { c.mu.Lock(); c.richChanged = fn; c.mu.Unlock() }

// Persist schedules a Hot Exit session write without rebuilding any window.
func (c *Controller) Persist() { c.schedule() }

func (c *Controller) ActiveTab() *shell.TabState {
	if win := c.app.ActiveWindow(); win != nil { return win.ActiveTab() }
	return nil
}

func (c *Controller) ActiveKey() string {
	if tab := c.ActiveTab(); tab != nil { if leaf := tab.FocusedLeaf(); leaf != nil { return leaf.DocKey } }
	return ""
}

func (c *Controller) Title(tab *shell.TabState) string {
	if tab == nil { return "" }
	if tab.Title != "" { return tab.Title }
	if leaf := tab.FocusedLeaf(); leaf != nil {
		if md := c.Document(leaf.DocKey); md != nil { return md.Title() }
		return shell.DisplayName(leaf.DocKey)
	}
	return tab.Title
}

func (c *Controller) firstKey(tab *shell.TabState) string {
	if keys := tab.DocKeys(); len(keys) > 0 { return keys[0] }
	return ""
}

func (c *Controller) NewTab() (*shell.TabState, error) {
	win := c.app.ActiveWindow()
	if win == nil { win = c.newWindow() }
	tab, err := c.newDraftIn(win.ID, "")
	if err == nil { c.changed() }
	return tab, err
}

func (c *Controller) newWindow() *shell.WindowState { win := c.app.NewWindow(); c.mu.Lock(); win.Sidebar = shell.DefaultSidebar(); c.mu.Unlock(); return win }

func (c *Controller) NewWindow() (*shell.WindowState, error) {
	win := c.newWindow()
	_, err := c.newDraftIn(win.ID, ""); c.changed()
	return win, err
}

func (c *Controller) CloseWindow(id string) error {
	err := c.app.CloseWindow(id); c.Prune(); c.changed(); return err
}

func (c *Controller) OpenPath(path string) error {
	info, err := os.Stat(path)
	if err != nil { return err }
	if info.IsDir() { return c.OpenFolder(path) }
	canonical, err := shell.CanonicalPath(path)
	if err != nil { return err }
	c.recordRecent(canonical)
	for _, win := range c.app.Windows() {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				if key == canonical { c.activateTab(win, tab); c.changed(); return nil }
			}
		}
	}
	if md := c.app.DocumentPool().Get(canonical); md != nil && !md.Dirty() {
		if data, err := os.ReadFile(canonical); err == nil && string(data) != md.Doc.Source() {
			if md.Doc.Reload(string(data)) == nil { _ = c.app.DocumentPool().MarkSaved(canonical) }
		}
	}
	win := c.app.ActiveWindow()
	if win == nil { win = c.newWindow() }
	blankID := ""
	if len(win.Tabs) == 1 {
		if tab := win.ActiveTab(); tab != nil {
			if md := c.Document(c.firstKey(tab)); md != nil && md.Draft() && strings.TrimSpace(md.Doc.Source()) == "" {
				blankID = tab.ID
			}
		}
	}
	if _, err := c.app.NewTab(win.ID, canonical); err != nil { return err }
	if blankID != "" { _ = c.app.CloseTab(win.ID, blankID) }
	c.restoreDraft(canonical); c.watchPath(canonical); c.Prune(); c.changed()
	return nil
}

func (c *Controller) OpenFolder(path string) error {
	tree, err := workspace.NewTree(path)
	if err != nil { return err }
	c.mu.Lock(); c.tree = tree; c.mu.Unlock()
	_ = tree.Expand(""); c.changed()
	if c.app.ActiveWindow() == nil { _, _ = c.NewWindow() }
	go c.loadGitStatus(tree)
	return nil
}

// loadGitStatus fills the tree's status dots asynchronously. A folder outside
// a repository, or a missing git binary, is a silent no-op.
func (c *Controller) loadGitStatus(tree *workspace.Tree) {
	if tree == nil { return }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain")
	cmd.Dir = tree.Root()
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil { return }
	c.mu.Lock(); current, closed, post := c.tree == tree, c.closed, c.postUI; c.mu.Unlock()
	if !current { return }
	if closed { return }
	status := parseGitStatus(string(out))
	notify := func() { tree.SetGitStatus(status); c.gitChanged() }
	if post != nil { post(tree.Root(), notify) } else { notify() }
}

func parseGitStatus(output string) map[string]workspace.GitStatus {
	return workspace.ParseGitStatusPorcelain(output)
}

func (c *Controller) ToggleFolder(node *workspace.Node) {
	tree := c.Tree()
	if tree == nil || node == nil || !node.IsDir { return }
	if node.Expanded { _ = tree.Collapse(node.RelPath) } else { _ = tree.Expand(node.RelPath) }
	c.changed()
}

func (c *Controller) OpenNode(node *workspace.Node) error {
	tree := c.Tree()
	if tree == nil || node == nil || node.IsDir { return nil }
	return c.OpenPath(filepath.Join(tree.Root(), filepath.FromSlash(node.RelPath)))
}

func (c *Controller) ActivateTab(id string) { c.ActivateTabIn(c.app.ActiveWindowID(), id) }

func (c *Controller) ActivateTabIn(winID, id string) {
	win := c.app.Window(winID)
	if win == nil { return }
	tab := tabByID(win, id)
	if tab == nil { return }
	if win.ActiveTabID == id && tab.Hydrated && c.app.ActiveWindowID() == winID { return }
	c.activateTab(win, tab)
	c.changed()
}

func (c *Controller) CloseTab(id string) { c.CloseTabIn(c.app.ActiveWindowID(), id) }

func (c *Controller) CloseTabIn(winID, id string) {
	_ = c.app.CloseTab(winID, id); c.Prune(); c.changed()
}

func (c *Controller) ClosePaneOrTab() {
	win := c.app.ActiveWindow()
	if win == nil || win.ActiveTab() == nil { return }
	tab := win.ActiveTab()
	_ = c.app.ClosePane(win.ID, tab.ID, tab.FocusedPaneID); c.Prune(); c.changed()
}

// ClosePaneIn closes a specific pane, collapsing it into its sibling. The
// last pane closes its tab, and the last tab closes its window.
func (c *Controller) ClosePaneIn(winID, tabID, paneID string) {
	if err := c.app.ClosePane(winID, tabID, paneID); err != nil { return }
	c.Prune(); c.changed()
}

// DirtyTargetsForClosePane lists the dirty documents whose last open pane
// reference disappears when paneID closes in tabID.
func (c *Controller) DirtyTargetsForClosePane(winID, tabID, paneID string) []DirtyCloseTarget {
	return c.dirtyCloseTargets(winID, func(win *shell.WindowState) []string {
		tab := tabByID(win, tabID)
		if tab == nil || tab.Root == nil { return nil }
		if len(tab.Root.PaneIDs()) > 1 {
			if leaf := tab.Leaf(paneID); leaf != nil { return []string{leaf.DocKey} }
			return nil
		}
		return tab.PaneDocKeys()
	})
}

// DirtyTargetsForCloseActivePane lists the dirty documents whose last open
// pane reference disappears when ClosePaneOrTab runs in winID.
func (c *Controller) DirtyTargetsForCloseActivePane(winID string) []DirtyCloseTarget {
	return c.dirtyCloseTargets(winID, func(win *shell.WindowState) []string {
		tab := win.ActiveTab()
		if tab == nil || tab.Root == nil { return nil }
		if len(tab.Root.PaneIDs()) > 1 {
			if leaf := tab.FocusedLeaf(); leaf != nil { return []string{leaf.DocKey} }
			return nil
		}
		return tab.PaneDocKeys()
	})
}

// DirtyTargetsForCloseTab lists the dirty documents whose last open pane
// reference disappears when tabID closes in winID.
func (c *Controller) DirtyTargetsForCloseTab(winID, tabID string) []DirtyCloseTarget {
	return c.dirtyCloseTargets(winID, func(win *shell.WindowState) []string {
		if tab := tabByID(win, tabID); tab != nil { return tab.PaneDocKeys() }
		return nil
	})
}

// DirtyTargetsForCloseWindow lists the dirty documents whose last open pane
// reference disappears when every tab in winID closes.
func (c *Controller) DirtyTargetsForCloseWindow(winID string) []DirtyCloseTarget {
	return c.dirtyCloseTargets(winID, func(win *shell.WindowState) []string {
		var keys []string
		for _, tab := range win.Tabs { keys = append(keys, tab.PaneDocKeys()...) }
		return keys
	})
}

func (c *Controller) dirtyCloseTargets(winID string, affectedKeys func(*shell.WindowState) []string) []DirtyCloseTarget {
	wins := c.Snapshot()
	var win *shell.WindowState
	for _, candidate := range wins {
		if candidate.ID == winID { win = candidate; break }
	}
	if win == nil { return nil }
	affected := affectedKeys(win)
	if len(affected) == 0 { return nil }
	total, closing := map[string]int{}, map[string]int{}
	for _, w := range wins {
		for _, tab := range w.Tabs {
			for _, key := range tab.PaneDocKeys() { total[key]++ }
		}
	}
	for _, key := range affected { closing[key]++ }
	seen := map[string]bool{}
	var out []DirtyCloseTarget
	for _, key := range affected {
		if seen[key] { continue }
		seen[key] = true
		if total[key]-closing[key] > 0 { continue }
		md := c.Document(key)
		if md == nil || !md.Dirty() { continue }
		title := md.Title()
		if md.Draft() || md.Path == "" { title = i18n.T(c.Language(), i18n.DialogUntitled) }
		out = append(out, DirtyCloseTarget{Key: key, Title: title, Draft: md.Draft()})
	}
	return out
}

func (c *Controller) ReopenClosed() {
	if tab, err := c.app.ReopenClosedTab(""); err == nil && tab != nil { c.restoreTab(tab) }
	c.changed()
}

func (c *Controller) Split(axis shell.SplitAxis) {
	win := c.app.ActiveWindow()
	if win == nil || win.ActiveTab() == nil { return }
	tab := win.ActiveTab()
	_, _ = c.app.SplitPane(win.ID, tab.ID, tab.FocusedPaneID, axis, "", shell.PaneWYSIWYG)
	c.changed()
}

func (c *Controller) SplitDual() {
	win := c.app.ActiveWindow()
	if win == nil || win.ActiveTab() == nil { return }
	tab := win.ActiveTab()
	_, _ = c.app.SplitSameDocDualMode(win.ID, tab.ID, tab.FocusedPaneID); c.Prune(); c.changed()
}

// ToggleSourceMode flips the focused pane between WYSIWYG and Source in place.
func (c *Controller) ToggleSourceMode() {
	win := c.app.ActiveWindow()
	if win == nil || win.ActiveTab() == nil { return }
	tab := win.ActiveTab()
	if _, err := c.app.TogglePaneMode(win.ID, tab.ID, tab.FocusedPaneID); err != nil { return }
	c.Prune(); c.changed()
}

func (c *Controller) MoveTabToNewWindow(winID, tabID string) (*shell.WindowState, error) {
	dst, err := c.app.MoveTabToNewWindow(winID, tabID)
	if err == nil && dst != nil { if tab := dst.ActiveTab(); tab != nil && !tab.Hydrated { c.restoreTab(tab) } }
	c.Prune(); c.changed(); return dst, err
}

// ReorderTab moves a tab to a position in its window after the tab is taken
// out, clamped to the window's range, and keeps the Hot Exit session fresh.
func (c *Controller) ReorderTab(winID, tabID string, index int) error {
	c.mu.Lock()
	err := c.app.ReorderTab(winID, tabID, index)
	c.mu.Unlock()
	if err == nil { c.changed() }
	return err
}

// MoveTabToWindow moves a tab to an insertion slot of a window, or reorders
// it within its own, preserving its split tree, document and undo history.
func (c *Controller) MoveTabToWindow(srcWinID, tabID, dstWinID string, index int) (*shell.WindowState, error) {
	c.mu.Lock()
	dst, err := c.app.MoveTabToWindow(srcWinID, tabID, dstWinID, index)
	c.mu.Unlock()
	if err == nil && dst != nil { if tab := dst.ActiveTab(); tab != nil && !tab.Hydrated { c.restoreTab(tab) } }
	c.Prune(); c.changed(); return dst, err
}

func (c *Controller) MergeAllWindows() (*shell.WindowState, error) {
	dst, err := c.app.MergeAllWindows()
	if err == nil && dst != nil { if tab := dst.ActiveTab(); tab != nil && !tab.Hydrated { c.restoreTab(tab) } }
	c.Prune(); c.changed(); return dst, err
}

func (c *Controller) WindowForKey(key string) string {
	for _, win := range c.Snapshot() {
		for _, tab := range win.Tabs { for _, docKey := range tab.DocKeys() { if docKey == key { return win.ID } } }
	}
	return c.app.ActiveWindowID()
}

func (c *Controller) ToggleSidebar() { c.ToggleSidebarIn(c.app.ActiveWindowID()) }

func (c *Controller) ToggleSidebarIn(winID string) {
	if win := c.app.Window(winID); win != nil {
		c.mu.Lock(); win.Sidebar.Visible = !win.Sidebar.Visible; c.mu.Unlock(); c.changed()
	}
}

func (c *Controller) SetSidebarVisible(winID string, visible bool) {
	if win := c.app.Window(winID); win != nil {
		c.mu.Lock(); win.Sidebar.Visible = visible; c.mu.Unlock(); c.changed()
	}
}

// SetSidebarWidth persists a drag-resized sidebar width without rebuilding.
func (c *Controller) SetSidebarWidth(winID string, width float32) {
	if win := c.app.Window(winID); win != nil {
		metrics := theme.DefaultMetrics()
		width = max(metrics.SidebarMinW, min(metrics.SidebarMaxW, width))
		c.mu.Lock(); win.Sidebar.Width = width; c.mu.Unlock(); c.schedule()
	}
}

func (c *Controller) SetPanel(panel shell.SidebarPanel) { c.SetPanelIn(c.app.ActiveWindowID(), panel) }

func (c *Controller) SetPanelIn(winID string, panel shell.SidebarPanel) {
	if win := c.app.Window(winID); win != nil {
		c.mu.Lock(); win.Sidebar.Panel = panel; c.mu.Unlock(); c.changed()
	}
}

func (c *Controller) MarkEdited(key string) {
	if key == "" { return }
	_ = c.app.DocumentPool().SetDirty(key, true); c.schedule(); c.metaChanged()
}

func (c *Controller) RichChanged(key string) {
	if md := c.Document(key); md != nil && md.SourceSession().Active() { _ = c.app.DocumentPool().SyncSource(key) }
	c.MarkEdited(key)
	c.mu.Lock(); hook, closed := c.richChanged, c.closed; c.mu.Unlock()
	if hook != nil && !closed { hook(key) }
}

func (c *Controller) EnsureSource(key string) (*richtext.SourceModeSession, error) {
	md := c.Document(key)
	if md == nil { return nil, shell.ErrDocNotFound }
	session := md.SourceSession()
	if session == nil { return nil, errors.New("uiapp: document has no source session") }
	if !session.Active() { if err := session.Enter(); err != nil { return nil, err } }
	session.OnPasteImage = func() bool { return c.HandleImagePaste(key, shell.PaneSource) }
	return session, nil
}

func (c *Controller) BindSource(key string, refresh func()) error {
	session, err := c.EnsureSource(key)
	if err != nil { return err }
	c.mu.Lock()
	if _, ok := c.observers[key]; ok { c.mu.Unlock(); return nil }
	c.mu.Unlock()
	cancel := session.Buffer.Observe(func(edit bool) {
		if !edit { return }
		c.mu.Lock(); syncing := c.syncing[key]; c.mu.Unlock(); if syncing { return }
		if err := session.Sync(); err != nil { c.recordErr(err) }
		c.MarkEdited(key)
		if refresh != nil { refresh() }
	})
	c.mu.Lock()
	if _, ok := c.observers[key]; ok { c.mu.Unlock(); cancel(); return nil }
	c.observers[key] = observer{cancel: cancel, refresh: refresh}; c.mu.Unlock()
	return nil
}

func (c *Controller) recordErr(err error) { if err == nil { return }; c.mu.Lock(); c.lastErr = err; c.mu.Unlock() }

func (c *Controller) SaveActive(saveAs func(string) (string, error)) error {
	key, md := c.ActiveKey(), c.Document(c.ActiveKey())
	if md == nil { return shell.ErrDocNotFound }
	if md.Draft() || md.Path == "" {
		path, err := saveAs("")
		if err != nil { return err }
		return c.SaveActiveAs(path)
	}
	if err := c.app.DocumentPool().Save(key); err != nil { return err }
	_ = c.drafts.Delete(key); c.watchPath(key); c.changed()
	return nil
}

func (c *Controller) SaveActiveAs(path string) error {
	return c.saveKeyAs(c.ActiveKey(), path)
}

// SaveKey writes an already-saved document atomically, or routes an Untitled
// draft through saveAs and the draft-asset migration path. Canceling saveAs
// returns (false, nil) without touching dirty state.
func (c *Controller) SaveKey(key string, saveAs func(string) (string, error)) (bool, error) {
	md := c.Document(key)
	if md == nil { return false, shell.ErrDocNotFound }
	if md.Draft() || md.Path == "" {
		if saveAs == nil { return false, errors.New("uiapp: no save-as dialog") }
		path, err := saveAs(key)
		if err != nil { return false, err }
		if path == "" { return false, nil }
		if err := c.saveKeyAs(key, path); err != nil { return false, err }
		return true, nil
	}
	if err := c.app.DocumentPool().Save(key); err != nil { return false, err }
	_ = c.drafts.Delete(key); c.watchPath(key); c.changed()
	return true, nil
}

// DiscardKey clears the dirty flag and removes staged draft assets and the Hot
// Exit snapshot so discarded changes do not linger.
func (c *Controller) DiscardKey(key string) {
	md := c.Document(key)
	if md == nil { return }
	key = md.CanonicalKey()
	_ = c.app.DocumentPool().SetDirty(key, false)
	_ = c.drafts.Delete(key)
	c.metaChanged()
	c.schedule()
}

func (c *Controller) saveKeyAs(old, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("uiapp: empty save path")
	}
	md := c.Document(old)
	if md == nil {
		return shell.ErrDocNotFound
	}
	canonical, err := shell.CanonicalPath(path)
	if err != nil {
		return err
	}
	if canonical != old && c.app.DocumentPool().Get(canonical) != nil {
		return fmt.Errorf("%w: %s", shell.ErrDocExists, canonical)
	}
	var migration *assets.DraftAssetMigration
	source := ""
	syncSource := func() {
		if migration == nil || migration.Count == 0 {
			return
		}
		session := md.SourceSession()
		if session == nil || !session.Active() {
			return
		}
		c.mu.Lock()
		c.syncing[old] = true
		c.mu.Unlock()
		defer func() { c.mu.Lock(); delete(c.syncing, old); c.mu.Unlock() }()
		if err := session.Sync(); err != nil {
			c.recordErr(err)
		}
	}
	rollback := func() {
		if migration == nil {
			return
		}
		if err := migration.Rollback(); err != nil {
			c.recordErr(err)
		}
		if md.Doc.Source() != source {
			if err := md.Doc.ReplaceSource(0, len(md.Doc.Source()), source); err != nil {
				c.recordErr(err)
			}
		}
		syncSource()
	}
	if md.Draft() {
		source = md.Doc.Source()
		migration, err = assets.PrepareDraftAssets(source, old, c.stateDir, canonical, c.Config().ImageAssetPolicy)
		if err != nil {
			c.recordErr(err)
			c.setNotice(i18n.StatusImageSaveFailed)
			return err
		}
	}
	next := md.Doc.Source()
	if migration != nil && migration.Count > 0 { next = migration.Markdown }
	if err := writeFileAtomically(canonical, next); err != nil { rollback(); return err }
	if migration != nil && migration.Count > 0 {
		if err := md.Doc.ReplaceSource(0, len(source), migration.Markdown); err != nil {
			rollback(); c.recordErr(err); return err
		}
	}
	newKey, err := c.app.RenameDocument(old, canonical)
	if err != nil {
		rollback()
		return err
	}
	if err := c.app.DocumentPool().MarkSaved(newKey); err != nil {
		rollback()
		return err
	}
	if migration != nil && migration.Count > 0 {
		if err := migration.Commit(); err != nil {
			c.recordErr(err)
		}
		syncSource()
	}
	c.migrateKey(old, newKey)
	c.recordRecent(newKey)
	c.Prune()
	c.changed()
	return nil
}

func writeFileAtomically(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".runa-save-*")
	if err != nil { return err }
	name := tmp.Name()
	defer os.Remove(name)
	_, err = tmp.WriteString(content)
	if err == nil { err = tmp.Chmod(0o644) }
	if err == nil { err = tmp.Sync() }
	if closeErr := tmp.Close(); err == nil { err = closeErr }
	if err == nil { err = os.Rename(name, path) }
	return err
}

// RenameSavedFile renames an open file on disk atomically in its own folder,
// appends .md when the new name has no extension, and migrates the pool,
// watcher and source observer to the new key.
func (c *Controller) RenameSavedFile(key, name string) error {
	name = strings.TrimSpace(name)
	if name == "" { return nil }
	key = strings.TrimSpace(key)
	if shell.IsDraftKey(key) { return shell.ErrNoDocumentPath }
	if canonical, err := shell.CanonicalPath(key); err == nil { key = canonical }
	md := c.Document(key)
	if md == nil || md.Draft() || md.Path == "" { return shell.ErrNoDocumentPath }
	base := filepath.Base(name)
	if base == "." || base == string(filepath.Separator) || base == "" { return nil }
	if filepath.Ext(base) == "" { base += ".md" }
	oldPath := md.Path
	newPath := filepath.Join(filepath.Dir(oldPath), base)
	if newPath == oldPath { return nil }
	if _, err := os.Lstat(newPath); err == nil {
		c.setNotice(i18n.StatusRenameFailed)
		return fmt.Errorf("uiapp: rename target exists: %s", newPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		c.setNotice(i18n.StatusRenameFailed)
		return err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		c.setNotice(i18n.StatusRenameFailed)
		return err
	}
	newKey, err := c.app.RenameDocument(oldPath, newPath)
	if err != nil {
		_ = os.Rename(newPath, oldPath)
		c.setNotice(i18n.StatusRenameFailed)
		return err
	}
	if tree := c.Tree(); tree != nil {
		if rel, err := filepath.Rel(tree.Root(), oldPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			_ = tree.Refresh(filepath.Dir(rel)); go c.loadGitStatus(tree)
		}
	}
	c.migrateKey(oldPath, newKey)
	c.renameRecent(oldPath, newPath)
	c.Prune(); c.changed()
	return nil
}

func (c *Controller) migrateKey(old, newKey string) {
	c.mu.Lock()
	obs, observed := c.observers[old]
	if observed {
		delete(c.observers, old)
	}
	watch := c.watches[old]
	delete(c.watches, old)
	c.mu.Unlock()
	if obs.cancel != nil {
		obs.cancel()
	}
	if watch != nil {
		watch()
	}
	_ = c.drafts.Delete(old)
	_ = c.drafts.Delete(newKey)
	if observed {
		_ = c.BindSource(newKey, obs.refresh)
	}
	c.watchPath(newKey)
	c.rebindImageSource(old, newKey)
}

// migrateTreeRename keeps every open document under a renamed file or folder
// linked to its moved path.
func (c *Controller) migrateTreeRename(oldPath, newPath string) {
	for _, oldKey := range c.openKeys() {
		if !pathAtOrUnder(oldKey, oldPath) {
			continue
		}
		rel, err := filepath.Rel(oldPath, oldKey)
		if err != nil {
			c.recordErr(err)
			continue
		}
		newKey, err := c.app.RenameDocument(oldKey, filepath.Join(newPath, rel))
		if err != nil {
			c.recordErr(err)
			continue
		}
		c.migrateKey(oldKey, newKey)
	}
	c.renameRecent(oldPath, newPath)
	c.Prune()
	c.changed()
}

// RenameTreeEntry renames a workspace file or folder while keeping open
// documents and recent-file entries pointed at their new paths.
func (c *Controller) RenameTreeEntry(tree *workspace.Tree, oldRel, newRel string) error {
	if tree == nil {
		return errors.New("uiapp: no workspace tree")
	}
	node := tree.Node(oldRel)
	if node == nil {
		return errors.New("uiapp: tree entry not found")
	}
	oldPath := filepath.Join(tree.Root(), filepath.FromSlash(oldRel))
	newPath := filepath.Join(tree.Root(), filepath.FromSlash(newRel))
	if err := tree.Rename(oldRel, newRel); err != nil {
		return err
	}
	c.migrateTreeRename(oldPath, newPath)
	return nil
}

// TrashTreeEntry moves a workspace entry to the trash and drops it from recent files.
func (c *Controller) TrashTreeEntry(tree *workspace.Tree, rel string) error {
	if tree == nil {
		return errors.New("uiapp: no workspace tree")
	}
	path := filepath.Join(tree.Root(), filepath.FromSlash(rel))
	if err := tree.Delete(rel); err != nil {
		return err
	}
	c.removeRecent(path)
	return nil
}

// markTreeDeleted preserves open documents taken out with a folder. Their
// watchers stop so a queued filesystem event cannot replace the delete toast.
func (c *Controller) markTreeDeleted(deletedPath string) {
	var cancels []context.CancelFunc
	marked := false
	for _, key := range c.openKeys() {
		if !pathAtOrUnder(key, deletedPath) {
			continue
		}
		if c.Document(key) != nil {
			if err := c.app.DocumentPool().MarkExternallyDeleted(key); err == nil {
				marked = true
			}
		}
		c.mu.Lock()
		cancel := c.watches[key]
		delete(c.watches, key)
		c.mu.Unlock()
		if cancel != nil {
			cancels = append(cancels, cancel)
		}
	}
	for _, cancel := range cancels {
		cancel()
	}
	if marked {
		c.changed()
	}
}

func pathAtOrUnder(path, root string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (c *Controller) RenameActiveTab(name string) error {
	win := c.app.ActiveWindow()
	if win == nil || win.ActiveTab() == nil { return nil }
	return c.RenameTab(win.ID, win.ActiveTab().ID, name)
}

func (c *Controller) RenameTab(winID, tabID, name string) error {
	name = strings.TrimSpace(name); if name == "" { return nil }
	c.mu.Lock()
	if win := c.app.Window(winID); win != nil {
		for _, tab := range win.Tabs { if tab.ID == tabID { tab.Title = name; break } }
	}
	c.mu.Unlock(); c.changed(); return nil
}

func (c *Controller) OpenRelativeLink(raw, baseDir string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" { return nil }
	path, err := url.PathUnescape(parsed.Path)
	if err != nil { return err }
	if !markdownPath(path) { return nil }
	if baseDir == "" { if tree := c.Tree(); tree != nil { baseDir = tree.Root() } }
	return c.OpenPath(filepath.Join(baseDir, filepath.FromSlash(path)))
}

func markdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) { case ".md", ".markdown", ".mdown": return true }
	return false
}

func (c *Controller) CheckExternal() bool {
	changed := false
	for _, key := range c.openKeys() { if c.checkExternalKey(key) { changed = true } }
	return changed
}

func (c *Controller) checkExternalKey(key string) bool {
	md := c.Document(key)
	if md == nil || md.Path == "" { return false }
	data, err := os.ReadFile(md.Path)
	if errors.Is(err, os.ErrNotExist) {
		if md.ExternallyDeleted() { return false }
		c.mu.Lock(); if cancel := c.watches[key]; cancel != nil { delete(c.watches, key); cancel() }; c.mu.Unlock()
		_ = c.app.DocumentPool().MarkExternallyDeleted(key); c.setNotice(i18n.StatusExternallyDeleted); c.changed()
		return true
	}
	if err == nil && !md.Dirty() && string(data) != md.Doc.Source() {
		reload := func() { c.reloadExternal(key, string(data)) }
		c.mu.Lock(); post := c.postUI; c.mu.Unlock()
		if post != nil { post(key, reload) } else { reload() }
		return true
	}
	return false
}

func (c *Controller) reloadExternal(key, data string) {
	c.mu.Lock(); c.syncing[key] = true; c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.syncing, key); c.mu.Unlock() }()
	md := c.Document(key)
	if md == nil || md.Dirty() { return }; if md.Doc.Reload(data) != nil { return }
	if session := md.SourceSession(); session != nil && session.Active() { _ = session.Sync() }
	_ = c.app.DocumentPool().MarkSaved(key); _ = c.drafts.Delete(key)
	c.setNotice(i18n.StatusExternallyUpdated); c.changed()
}

func (c *Controller) openKeys() []string {
	wins := c.Snapshot()
	seen, keys := map[string]bool{}, []string{}
	for _, win := range wins { for _, tab := range win.Tabs { for _, key := range tab.DocKeys() {
		if !seen[key] { seen[key] = true; keys = append(keys, key) }
	} } }
	return keys
}

func (c *Controller) Prune() {
	c.mu.Lock()
	wins := c.app.Snapshot()
	open, source := map[string]bool{}, map[string]bool{}
	for _, win := range wins {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				open[key] = true
			}
			var walk func(*shell.SplitNode)
			walk = func(n *shell.SplitNode) {
				if n == nil {
					return
				}
				if n.IsLeaf() {
					if n.Mode == shell.PaneSource {
						source[n.DocKey] = true
					}
				} else {
					walk(n.First)
					walk(n.Second)
				}
			}
			walk(tab.Root)
		}
	}
	var fns []func()
	var images []*documentImageSource
	for key, obs := range c.observers {
		if !source[key] {
			fns = append(fns, obs.cancel)
			delete(c.observers, key)
		}
	}
	for key, cancel := range c.watches {
		if !open[key] {
			fns = append(fns, cancel)
			delete(c.watches, key)
		}
	}
	for key, image := range c.images {
		if !open[key] {
			images = append(images, image)
			delete(c.images, key)
		}
	}
	c.mu.Unlock()
	for _, fn := range fns {
		if fn != nil {
			fn()
		}
	}
	for _, image := range images {
		_ = image.Close()
	}
}

func (c *Controller) setNotice(key i18n.Key) {
	c.mu.Lock(); c.noticeGen++; gen := c.noticeGen; c.notice = key
	c.noticeUntil = time.Now().Add(noticeTTL); c.mu.Unlock()
	time.AfterFunc(noticeTTL, func() {
		c.mu.Lock(); if gen == c.noticeGen { c.notice, c.noticeUntil = "", time.Time{} }; c.mu.Unlock(); c.metaChanged()
	})
	c.metaChanged()
}

func (c *Controller) Notice() i18n.Key {
	c.mu.Lock(); defer c.mu.Unlock()
	if time.Now().After(c.noticeUntil) { return "" }
	return c.notice
}

func (c *Controller) NoticeState() (i18n.Key, int) {
	c.mu.Lock(); defer c.mu.Unlock()
	if time.Now().After(c.noticeUntil) { return "", c.noticeGen }
	return c.notice, c.noticeGen
}

func (c *Controller) schedule() {
	c.mu.Lock(); defer c.mu.Unlock()
	if c.closed || !c.config.HotExit { return }
	if c.timer != nil { c.timer.Stop() }
	c.timer = time.AfterFunc(hotExitDelay, func() { _ = c.Flush() })
}

func (c *Controller) Flush() error {
	c.mu.Lock()
	if c.timer != nil { c.timer.Stop(); c.timer = nil }
	hotExit := c.config.HotExit
	c.mu.Unlock()
	var firstErr error
	open := map[string]bool{}
	for _, key := range c.openKeys() { open[key] = true
		md := c.Document(key)
		if md == nil { continue }
		if !hotExit || (!md.Dirty() && !md.Draft()) {
			if err := c.drafts.Delete(key); err != nil && firstErr == nil && !errors.Is(err, os.ErrNotExist) { firstErr = err }
			continue
		}
		selection := md.Doc.SourceSelection()
		err := c.drafts.Save(settings.Draft{Key: key, Path: md.Path, BaseDir: md.BaseDir,
			Content: []byte(md.Doc.Source()), Dirty: md.Dirty(), ExternallyDeleted: md.ExternallyDeleted(),
			Untitled: md.Draft(), Cursor: settings.DraftCursor{Anchor: selection.Anchor.Offset,
				Caret: selection.Caret.Offset}, SavedAt: time.Now()})
		if err != nil && firstErr == nil { firstErr = err }
	}
	if all, err := c.drafts.List(); err == nil { for _, draft := range all { if !open[draft.Key] { if err := c.drafts.Delete(draft.Key); err != nil && firstErr == nil && !errors.Is(err, os.ErrNotExist) { firstErr = err } } } }
	session := settings.Session{Windows: c.Snapshot(), ActiveWindowID: c.app.ActiveWindowID()}
	if err := c.sessions.Save(session); err != nil && firstErr == nil { firstErr = err }
	c.recordErr(firstErr)
	return firstErr
}

func (c *Controller) watchPath(key string) {
	if !c.watchOn || key == "" || shell.IsDraftKey(key) { return }
	c.mu.Lock()
	if _, ok := c.watches[key]; ok { c.mu.Unlock(); return }
	c.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	watcher, err := mygo.WatchFiles(ctx, key, mygo.FileWatchOptions{Debounce: 80 * time.Millisecond})
	if err != nil { cancel(); return }
	c.mu.Lock()
	if _, ok := c.watches[key]; ok { c.mu.Unlock(); cancel(); _ = watcher.Close(); return }
	c.watches[key] = cancel; c.mu.Unlock()
	go func() {
		defer func() {
			_ = watcher.Close()
			if ctx.Err() == nil { c.mu.Lock(); delete(c.watches, key); c.mu.Unlock() }
		}()
		for {
			if _, err := watcher.Next(ctx); err != nil {
				if errors.Is(err, io.EOF) || ctx.Err() != nil { return }
				continue
			}
			c.checkExternalKey(key)
		}
	}()
}

func (c *Controller) UpdateSettings(next settings.Settings) error {
	if err := c.store.Save(next); err != nil { return err }
	c.mu.Lock(); c.config = next; c.lang = i18n.Lang(next.Language)
	c.typography = typography(next); c.mu.Unlock(); c.changed()
	return nil
}

func (c *Controller) Close() error {
	c.mu.Lock()
	c.closed = true
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	cancels := make([]context.CancelFunc, 0, len(c.watches))
	for _, cancel := range c.watches {
		cancels = append(cancels, cancel)
	}
	observers := make([]func(), 0, len(c.observers))
	for _, obs := range c.observers {
		observers = append(observers, obs.cancel)
	}
	c.watches, c.observers = map[string]context.CancelFunc{}, map[string]observer{}
	c.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	for _, cancel := range observers {
		cancel()
	}
	err := c.Flush()
	c.closeImageSources()
	return err
}

func (c *Controller) debugState() map[string]any {
	c.mu.Lock(); err := c.lastErr; c.mu.Unlock()
	return map[string]any{"language": c.Language(), "windows": c.Snapshot(),
		"active": c.app.ActiveWindowID(), "notice": c.Notice(), "error": fmt.Sprint(err)}
}
