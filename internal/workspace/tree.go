// Package workspace implements Runa's strictly lazy folder tree, its
// lightweight .gitignore matcher, git status parsing and workspace-safe file
// operations. It never writes metadata inside the user's folder.
package workspace

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Node is one file or folder in the lazily loaded tree. Children is empty
// until the node is expanded for the first time.
type Node struct {
	RelPath  string
	Name     string
	IsDir    bool
	Loaded   bool
	Expanded bool
	Ignored  bool
	Status   GitStatus
	Children []*Node
}

// Tree is a lazy view of one folder. ReadDir runs only in Expand, and only
// for the directory being expanded; nested folders stay unread until their
// own Expand call.
type Tree struct {
	mu          sync.Mutex
	root        string
	trashDir    string
	rootNode    *Node
	nodes       map[string]*Node
	showIgnored bool
	rules       []ignoreRule
	ignoredDirs map[string]bool
}

// TreeOptions configures optional tree behavior. TrashDir overrides the
// process-wide cache trash folder, which keeps tests from touching the host.
type TreeOptions struct {
	TrashDir string
}

// NewTree opens root without reading its entries. It reads only the root
// .gitignore so later ReadDir calls can filter immediately.
func NewTree(root string) (*Tree, error) {
	return NewTreeWithOptions(root, TreeOptions{})
}

// NewTreeWithOptions opens root with explicit optional settings.
func NewTreeWithOptions(root string, options TreeOptions) (*Tree, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("workspace: root: %w", err)
	}
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = filepath.Clean(resolved)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("workspace: root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace: %s is not a folder", abs)
	}
	trashDir := ""
	if strings.TrimSpace(options.TrashDir) != "" {
		trashDir = filepath.Clean(options.TrashDir)
	}
	t := &Tree{
		root:        abs,
		trashDir:    trashDir,
		nodes:       map[string]*Node{},
		ignoredDirs: map[string]bool{},
	}
	t.rootNode = &Node{RelPath: "", Name: filepath.Base(abs), IsDir: true}
	t.nodes[""] = t.rootNode
	t.loadIgnoreRulesLocked("")
	return t, nil
}

// Root returns the canonical workspace folder.
func (t *Tree) Root() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.root
}

// ShowIgnored reports whether ignored files are visible.
func (t *Tree) ShowIgnored() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.showIgnored
}

// SetShowIgnored hides or shows ignored entries. Loaded directories are
// invalidated; an expanded root is read again right away.
func (t *Tree) SetShowIgnored(show bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.showIgnored == show {
		return
	}
	t.showIgnored = show
	rootExpanded := t.rootNode != nil && t.rootNode.Expanded
	t.resetLoadedLocked()
	if rootExpanded {
		_ = t.expandLocked("")
	}
}

// Node returns the node at relPath, nil when it has not been loaded.
func (t *Tree) Node(relPath string) *Node {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.nodes[normalizeRel(relPath)]
}

// Entries returns the loaded children of relPath. A directory that has never
// been expanded returns nil, not a disk read.
func (t *Tree) Entries(relPath string) []*Node {
	t.mu.Lock()
	defer t.mu.Unlock()
	node := t.nodes[normalizeRel(relPath)]
	if node == nil {
		return nil
	}
	return append([]*Node(nil), node.Children...)
}

// Expand reads exactly one directory and marks it expanded. Its parent must
// already be loaded.
func (t *Tree) Expand(relPath string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.expandLocked(relPath)
}

// Collapse hides a directory and all of its descendants from the expanded
// set without reading anything.
func (t *Tree) Collapse(relPath string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	rel := normalizeRel(relPath)
	node := t.nodes[rel]
	if node == nil {
		return fmt.Errorf("workspace: %s is not loaded", rel)
	}
	collapseNode(node)
	return nil
}

// Refresh clears a loaded directory and reads it again when it is expanded.
// It is the only way to observe files created outside the app.
func (t *Tree) Refresh(relPath string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	rel := normalizeRel(relPath)
	node := t.nodes[rel]
	if node == nil {
		return fmt.Errorf("workspace: %s is not loaded", rel)
	}
	return t.refreshDirLocked(rel)
}

// ExpandedDirs returns the absolute paths of every expanded directory.
func (t *Tree) ExpandedDirs() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, node := range t.nodes {
		if node.IsDir && node.Expanded {
			out = append(out, t.absLocked(node.RelPath))
		}
	}
	sort.Strings(out)
	return out
}

// WatchedDirs returns the deduplicated sorted union of expanded workspace
// folders and the parent folders of open files. Event watchers use it so a
// large repository never exhausts kqueue descriptors.
func (t *Tree) WatchedDirs(openFilePaths []string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	set := map[string]bool{}
	for _, node := range t.nodes {
		if node.IsDir && node.Expanded {
			set[t.absLocked(node.RelPath)] = true
		}
	}
	for _, file := range openFilePaths {
		if strings.TrimSpace(file) == "" {
			continue
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			continue
		}
		dir := filepath.Clean(filepath.Dir(abs))
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			dir = filepath.Clean(resolved)
		}
		set[dir] = true
	}
	out := make([]string, 0, len(set))
	for dir := range set {
		out = append(out, dir)
	}
	sort.Strings(out)
	return out
}

// SetGitStatus paints loaded nodes with a parsed `git status --porcelain`
// map.
func (t *Tree) SetGitStatus(status map[string]GitStatus) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for rel, node := range t.nodes {
		if node.IsDir {
			continue
		}
		if st, ok := status[rel]; ok {
			node.Status = st
		} else {
			node.Status = GitNone
		}
	}
}

// Status returns a loaded node's git status.
func (t *Tree) Status(relPath string) GitStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	node := t.nodes[normalizeRel(relPath)]
	if node == nil {
		return GitNone
	}
	return node.Status
}

func (t *Tree) expandLocked(relPath string) error {
	rel := normalizeRel(relPath)
	node := t.nodes[rel]
	if node == nil {
		return fmt.Errorf("workspace: %s is not loaded; expand its parent first", rel)
	}
	if !node.IsDir {
		return fmt.Errorf("workspace: %s is not a folder", rel)
	}
	if !node.Loaded {
		t.loadIgnoreRulesLocked(rel)
		entries, err := os.ReadDir(t.absLocked(rel))
		if err != nil {
			return fmt.Errorf("workspace: read %s: %w", rel, err)
		}
		children := make([]*Node, 0, len(entries))
		for _, entry := range entries {
			name := entry.Name()
			if name == ".git" {
				continue
			}
			childRel := joinRel(rel, name)
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				if info, err := os.Stat(t.absLocked(childRel)); err == nil {
					isDir = info.IsDir()
				}
			}
			ignored := t.ignoredLocked(childRel, isDir)
			if ignored && !t.showIgnored {
				continue
			}
			child := &Node{
				RelPath: childRel,
				Name:    name,
				IsDir:   isDir,
				Ignored: ignored,
			}
			children = append(children, child)
			t.nodes[childRel] = child
		}
		sort.SliceStable(children, func(i, j int) bool {
			if children[i].IsDir != children[j].IsDir {
				return children[i].IsDir
			}
			left, right := strings.ToLower(children[i].Name), strings.ToLower(children[j].Name)
			if left == right {
				return children[i].Name < children[j].Name
			}
			return left < right
		})
		node.Children = children
		node.Loaded = true
	}
	node.Expanded = true
	return nil
}

func (t *Tree) refreshDirLocked(rel string) error {
	node := t.nodes[rel]
	if node == nil {
		return fmt.Errorf("workspace: %s is not loaded", rel)
	}
	wasExpanded := node.Expanded
	node.Loaded = false
	node.Children = nil
	node.Expanded = false
	for key := range t.nodes {
		if key != "" && isUnder(key, rel) {
			delete(t.nodes, key)
		}
	}
	if wasExpanded {
		return t.expandLocked(rel)
	}
	return nil
}

func (t *Tree) resetLoadedLocked() {
	t.nodes = map[string]*Node{}
	t.ignoredDirs = map[string]bool{}
	t.rootNode.Loaded = false
	t.rootNode.Children = nil
	t.nodes[""] = t.rootNode
	t.rules = nil
	t.loadIgnoreRulesLocked("")
}

func (t *Tree) loadIgnoreRulesLocked(rel string) {
	if t.ignoredDirs == nil {
		t.ignoredDirs = map[string]bool{}
	}
	if t.ignoredDirs[rel] {
		return
	}
	t.ignoredDirs[rel] = true
	file := filepath.Join(t.absLocked(rel), ".gitignore")
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	t.rules = append(t.rules, parseGitignore(rel, string(data))...)
}

func (t *Tree) ignoredLocked(rel string, isDir bool) bool {
	ignored := false
	for _, rule := range t.rules {
		if !underBase(rel, rule.base) {
			continue
		}
		if rule.matches(rel, isDir) {
			ignored = !rule.negate
		}
	}
	return ignored
}

func (t *Tree) absLocked(rel string) string {
	if rel == "" {
		return t.root
	}
	return filepath.Join(t.root, filepath.FromSlash(rel))
}

func normalizeRel(rel string) string {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "." {
		return ""
	}
	return strings.Trim(strings.TrimSpace(path.Clean("/"+rel)), "/")
}

func joinRel(base, name string) string {
	if base == "" {
		return name
	}
	return base + "/" + name
}

func isUnder(rel, base string) bool {
	if base == "" {
		return rel != ""
	}
	return strings.HasPrefix(rel, base+"/")
}

func collapseNode(node *Node) {
	node.Expanded = false
	for _, child := range node.Children {
		collapseNode(child)
	}
}
