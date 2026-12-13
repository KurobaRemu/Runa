// Package shell holds Runa's headless application topology: windows, tabs,
// recursive split trees, pane focus, closed-tab recovery and the global
// document pool. It has no UI dependency, so every state machine here is
// exercised with plain Go tests.
package shell

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// ErrWindowNotFound is returned when an operation names a window that does
// not exist.
var ErrWindowNotFound = errors.New("shell: window not found")

// ErrTabNotFound is returned when an operation names a tab that does not
// exist in the window.
var ErrTabNotFound = errors.New("shell: tab not found")

// ErrPaneNotFound is returned when an operation names a pane that is not in
// the tab's split tree.
var ErrPaneNotFound = errors.New("shell: pane not found")

// ErrNoActiveWindow is returned when an operation needs an active window and
// the app has none.
var ErrNoActiveWindow = errors.New("shell: no active window")

// ErrReopenStackEmpty is returned by ReopenClosedTab when nothing was closed.
var ErrReopenStackEmpty = errors.New("shell: reopen stack is empty")

// ErrFocusTargetGone is returned when an overlay tries to restore focus to a
// pane that was closed while the overlay was open.
var ErrFocusTargetGone = errors.New("shell: previous focus target is gone")

// ErrNoFocusTarget is returned when directional focus finds no pane in that
// direction.
var ErrNoFocusTarget = errors.New("shell: no pane in that direction")

// PaneMode says which editor a pane shows.
type PaneMode int

const (
	// PaneWYSIWYG is the rich Markdown editor.
	PaneWYSIWYG PaneMode = iota
	// PaneSource is the plain source editor that can share its document with
	// a WYSIWYG pane through a SourceModeSession.
	PaneSource
)

// String returns a stable name for JSON, logs and tests.
func (m PaneMode) String() string {
	switch m {
	case PaneSource:
		return "source"
	default:
		return "wysiwyg"
	}
}

// MarshalJSON writes the stable name, "wysiwyg" or "source".
func (m PaneMode) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

// UnmarshalJSON accepts the stable names and the legacy integer values, so
// sessions written before PaneMode had a name still restore.
func (m *PaneMode) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "null" {
		*m = PaneWYSIWYG
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return fmt.Errorf("shell: pane mode: %w", err)
		}
		switch name {
		case "wysiwyg":
			*m = PaneWYSIWYG
		case "source":
			*m = PaneSource
		default:
			return fmt.Errorf("shell: unknown pane mode %q", name)
		}
		return nil
	}
	var value int
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("shell: pane mode: %w", err)
	}
	if value == int(PaneSource) {
		*m = PaneSource
		return nil
	}
	*m = PaneWYSIWYG
	return nil
}

// SplitAxis is the direction a branch lays its two children out.
type SplitAxis int

const (
	// SplitHorizontal puts First left of Second.
	SplitHorizontal SplitAxis = iota
	// SplitVertical puts First above Second.
	SplitVertical
)

// String returns a stable name for a split axis.
func (a SplitAxis) String() string {
	if a == SplitVertical {
		return "vertical"
	}
	return "horizontal"
}

// SplitNode is one node of a tab's recursive binary split tree. A node with
// no children is a leaf pane; a node with two children is a branch. Keeping
// both shapes in one struct makes session JSON compact and stable.
type SplitNode struct {
	PaneID string     `json:"paneId,omitempty"`
	DocKey string     `json:"docKey,omitempty"`
	Mode   PaneMode   `json:"mode,omitempty"`
	Axis   SplitAxis  `json:"axis,omitempty"`
	Ratio  float32    `json:"ratio,omitempty"`
	First  *SplitNode `json:"first,omitempty"`
	Second *SplitNode `json:"second,omitempty"`
}

// Leaf returns a leaf node for one pane.
func Leaf(paneID, docKey string, mode PaneMode) *SplitNode {
	return &SplitNode{PaneID: paneID, DocKey: docKey, Mode: mode}
}

// Branch returns a split node with two children. A ratio outside (0, 1) is
// replaced by 0.5.
func Branch(axis SplitAxis, ratio float32, first, second *SplitNode) *SplitNode {
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}
	return &SplitNode{Axis: axis, Ratio: ratio, First: first, Second: second}
}

// IsLeaf reports whether n is a pane leaf.
func (n *SplitNode) IsLeaf() bool { return n != nil && n.First == nil && n.Second == nil }

// IsBranch reports whether n has both children.
func (n *SplitNode) IsBranch() bool { return n != nil && n.First != nil && n.Second != nil }

// Clone deep copies a split tree.
func (n *SplitNode) Clone() *SplitNode {
	if n == nil {
		return nil
	}
	out := *n
	out.First = n.First.Clone()
	out.Second = n.Second.Clone()
	return &out
}

// PaneIDs returns the leaves' pane IDs in tree order.
func (n *SplitNode) PaneIDs() []string {
	if n == nil {
		return nil
	}
	if n.IsLeaf() {
		return []string{n.PaneID}
	}
	ids := n.First.PaneIDs()
	ids = append(ids, n.Second.PaneIDs()...)
	return ids
}

// Validate reports malformed split trees: a pane with no ID or doc key, a
// branch with one child, an invalid ratio, or duplicate pane IDs.
func (n *SplitNode) Validate() error {
	seen := map[string]bool{}
	var walk func(*SplitNode) error
	walk = func(node *SplitNode) error {
		if node == nil {
			return errors.New("shell: nil split node")
		}
		if node.IsLeaf() {
			if strings.TrimSpace(node.PaneID) == "" {
				return errors.New("shell: leaf pane has no ID")
			}
			if strings.TrimSpace(node.DocKey) == "" {
				return fmt.Errorf("shell: pane %s has no document key", node.PaneID)
			}
			if seen[node.PaneID] {
				return fmt.Errorf("shell: duplicate pane ID %s", node.PaneID)
			}
			seen[node.PaneID] = true
			return nil
		}
		if node.First == nil || node.Second == nil {
			return errors.New("shell: branch needs both children")
		}
		if node.Ratio <= 0 || node.Ratio >= 1 {
			return fmt.Errorf("shell: branch ratio %.3f is outside (0, 1)", node.Ratio)
		}
		if err := walk(node.First); err != nil {
			return err
		}
		return walk(node.Second)
	}
	return walk(n)
}

// SidebarPanel names the sidebar's visible panel.
type SidebarPanel string

const (
	SidebarFiles   SidebarPanel = "files"
	SidebarOutline SidebarPanel = "outline"
)

// SidebarState is the per-window sidebar presentation state.
type SidebarState struct {
	Visible bool         `json:"visible"`
	Width   float32      `json:"width"`
	Panel   SidebarPanel `json:"panel"`
}

// DefaultSidebar returns the spec defaults: visible, 240pt wide, Files.
func DefaultSidebar() SidebarState {
	return SidebarState{Visible: true, Width: 240, Panel: SidebarFiles}
}

// TabState is one editor tab: a split tree plus which pane has keyboard focus.
type TabState struct {
	ID            string     `json:"id"`
	Title         string     `json:"title,omitempty"`
	Root          *SplitNode `json:"root"`
	FocusedPaneID string     `json:"focusedPaneId"`
	// Hydrated is false for tabs restored from a session or added in the
	// background. ActivateTab is the only place that loads their documents.
	Hydrated bool `json:"hydrated"`
}

// Leaf returns the leaf with paneID.
func (t *TabState) Leaf(paneID string) *SplitNode {
	if t == nil || t.Root == nil {
		return nil
	}
	var find func(*SplitNode) *SplitNode
	find = func(n *SplitNode) *SplitNode {
		if n == nil {
			return nil
		}
		if n.IsLeaf() {
			if n.PaneID == paneID {
				return n
			}
			return nil
		}
		if got := find(n.First); got != nil {
			return got
		}
		return find(n.Second)
	}
	return find(t.Root)
}

// FocusedLeaf returns the focused pane, falling back to the first leaf.
func (t *TabState) FocusedLeaf() *SplitNode {
	if t == nil || t.Root == nil {
		return nil
	}
	if leaf := t.Leaf(t.FocusedPaneID); leaf != nil {
		return leaf
	}
	if ids := t.Root.PaneIDs(); len(ids) > 0 {
		return t.Leaf(ids[0])
	}
	return nil
}

// DocKeys returns the distinct document keys referenced by the tab.
func (t *TabState) DocKeys() []string {
	if t == nil || t.Root == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range t.Root.PaneIDs() {
		leaf := t.Leaf(id)
		if leaf == nil || leaf.DocKey == "" || seen[leaf.DocKey] {
			continue
		}
		seen[leaf.DocKey] = true
		out = append(out, leaf.DocKey)
	}
	return out
}

// PaneDocKeys returns one document key per pane, in tree order. Unlike
// DocKeys it keeps duplicates, so reference counting releases exactly what
// hydration acquired.
func (t *TabState) PaneDocKeys() []string {
	if t == nil || t.Root == nil {
		return nil
	}
	keys := make([]string, 0, len(t.Root.PaneIDs()))
	for _, id := range t.Root.PaneIDs() {
		leaf := t.Leaf(id)
		if leaf == nil {
			continue
		}
		keys = append(keys, leaf.DocKey)
	}
	return keys
}

// Clone deep copies a tab.
func (t *TabState) Clone() *TabState {
	if t == nil {
		return nil
	}
	out := *t
	out.Root = t.Root.Clone()
	return &out
}

// FindPane returns the tab with paneID in the window.
func (w *WindowState) FindPane(paneID string) (*TabState, *SplitNode) {
	if w == nil {
		return nil, nil
	}
	for _, tab := range w.Tabs {
		if leaf := tab.Leaf(paneID); leaf != nil {
			return tab, leaf
		}
	}
	return nil, nil
}

// ActiveTab returns the window's active tab.
func (w *WindowState) ActiveTab() *TabState {
	if w == nil {
		return nil
	}
	for _, tab := range w.Tabs {
		if tab.ID == w.ActiveTabID {
			return tab
		}
	}
	if len(w.Tabs) > 0 {
		return w.Tabs[0]
	}
	return nil
}

// ClosedTab is one entry of a window's ⌘⇧T stack. A hydrated tab keeps its
// document references while it sits here, so reopening never loses unsaved
// text or undo history.
type ClosedTab struct {
	Tab       *TabState `json:"tab"`
	Index     int       `json:"index"`
	WasActive bool      `json:"wasActive"`
	ClosedAt  time.Time `json:"closedAt"`
}

// WindowState is one native window.
type WindowState struct {
	ID          string       `json:"id"`
	Tabs        []*TabState  `json:"tabs"`
	ActiveTabID string       `json:"activeTabId"`
	Sidebar     SidebarState `json:"sidebar"`
	ReopenStack []*ClosedTab `json:"reopenStack,omitempty"`
}

// Clone deep copies a window, including its reopen stack.
func (w *WindowState) Clone() *WindowState {
	if w == nil {
		return nil
	}
	out := *w
	out.Tabs = make([]*TabState, 0, len(w.Tabs))
	for _, tab := range w.Tabs {
		out.Tabs = append(out.Tabs, tab.Clone())
	}
	out.ReopenStack = make([]*ClosedTab, 0, len(w.ReopenStack))
	for _, closed := range w.ReopenStack {
		c := *closed
		c.Tab = closed.Tab.Clone()
		out.ReopenStack = append(out.ReopenStack, &c)
	}
	return &out
}

// DisplayName returns a tab title for a document key when no pool title is
// available.
func DisplayName(docKey string) string {
	if strings.HasPrefix(docKey, "draft:") {
		return "Untitled"
	}
	base := filepath.Base(docKey)
	if base == "." || base == "/" || base == "" {
		return docKey
	}
	return base
}

// FocusDirection is a directional pane focus move.
type FocusDirection int

const (
	FocusLeft FocusDirection = iota
	FocusRight
	FocusUp
	FocusDown
)

// String returns a stable name for tests and logs.
func (d FocusDirection) String() string {
	switch d {
	case FocusLeft:
		return "left"
	case FocusRight:
		return "right"
	case FocusUp:
		return "up"
	case FocusDown:
		return "down"
	}
	return "left"
}

// FocusTarget is an exact pane to return keyboard focus to.
type FocusTarget struct {
	WindowID string `json:"windowId"`
	TabID    string `json:"tabId"`
	PaneID   string `json:"paneId"`
	Overlay  string `json:"overlay,omitempty"`
}
