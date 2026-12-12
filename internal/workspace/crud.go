package workspace

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// CreateFile creates a new file under the workspace. It never overwrites an
// existing path and never creates .runa metadata.
func (t *Tree) CreateFile(relPath, content string) error {
	rel, err := t.validateRel(relPath)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	abs := t.absLocked(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return fmt.Errorf("workspace: create parent: %w", err)
	}
	file, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("workspace: create %s: %w", rel, err)
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		_ = os.Remove(abs)
		return fmt.Errorf("workspace: write %s: %w", rel, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("workspace: close %s: %w", rel, err)
	}
	t.refreshParentLocked(rel)
	return nil
}

// CreateDir creates a folder under the workspace, including missing parents.
func (t *Tree) CreateDir(relPath string) error {
	rel, err := t.validateRel(relPath)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	abs := t.absLocked(rel)
	if _, err := os.Lstat(abs); err == nil {
		return fmt.Errorf("workspace: %s already exists", rel)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return fmt.Errorf("workspace: create folder %s: %w", rel, err)
	}
	t.refreshParentLocked(rel)
	return nil
}

// Rename moves a file or folder inside the workspace without overwriting.
func (t *Tree) Rename(oldRel, newRel string) error {
	oldPath, err := t.validateRel(oldRel)
	if err != nil {
		return err
	}
	newPath, err := t.validateRel(newRel)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	oldAbs := t.absLocked(oldPath)
	newAbs := t.absLocked(newPath)
	if oldAbs == newAbs {
		return nil
	}
	if _, err := os.Lstat(oldAbs); err != nil {
		return fmt.Errorf("workspace: rename source: %w", err)
	}
	if _, err := os.Lstat(newAbs); err == nil {
		return fmt.Errorf("workspace: %s already exists", newPath)
	}
	if err := os.MkdirAll(filepath.Dir(newAbs), 0o755); err != nil {
		return fmt.Errorf("workspace: rename parent: %w", err)
	}
	if err := os.Rename(oldAbs, newAbs); err != nil {
		return fmt.Errorf("workspace: rename %s: %w", oldPath, err)
	}
	t.refreshParentLocked(oldPath)
	t.refreshParentLocked(newPath)
	return nil
}

// Delete moves a file or folder to Runa's trash folder in the user cache,
// never deleting it recursively inside the workspace.
func (t *Tree) Delete(relPath string) error {
	rel, err := t.validateRel(relPath)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	abs := t.absLocked(rel)
	if _, err := os.Lstat(abs); err != nil {
		return fmt.Errorf("workspace: delete: %w", err)
	}
	trash := t.trashDir
	if trash == "" {
		var err error
		trash, err = TrashDir()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return fmt.Errorf("workspace: make trash: %w", err)
	}
	name := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(abs))
	if err := moveToTrash(abs, filepath.Join(trash, name)); err != nil {
		return fmt.Errorf("workspace: move %s to trash: %w", rel, err)
	}
	t.refreshParentLocked(rel)
	return nil
}

// TrashDir returns the app's trash folder outside every workspace.
func TrashDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	return filepath.Join(cache, "Runa", "Trash"), nil
}

func (t *Tree) validateRel(relPath string) (string, error) {
	raw := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	if raw == "" || strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("workspace: invalid path %q", relPath)
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("workspace: path escapes the workspace: %q", relPath)
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == ".runa" || segment == ".git" {
			return "", fmt.Errorf("workspace: path uses reserved folder %q", segment)
		}
	}
	parentRel := path.Dir(clean)
	if parentRel == "." {
		parentRel = ""
	}
	ancestor, err := deepestExistingAncestor(t.absLocked(parentRel))
	if err != nil {
		return "", fmt.Errorf("workspace: inspect path %q: %w", relPath, err)
	}
	resolved, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve path %q: %w", relPath, err)
	}
	if !pathWithinRoot(t.root, resolved) {
		return "", fmt.Errorf("workspace: path escapes the workspace through a symlink: %q", relPath)
	}
	return clean, nil
}

func deepestExistingAncestor(path string) (string, error) {
	for {
		if _, err := os.Lstat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", os.ErrNotExist
		}
		path = parent
	}
}

func pathWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func moveToTrash(src, dst string) error {
	return movePath(src, dst, os.Rename)
}

func movePath(src, dst string, rename func(string, string) error) error {
	if err := rename(src, dst); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if err := copyForTrash(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	if err := os.RemoveAll(src); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return nil
}

func copyForTrash(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case info.IsDir():
		if err := os.Mkdir(dst, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyForTrash(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	case info.Mode().IsRegular():
		source, err := os.Open(src)
		if err != nil {
			return err
		}
		defer source.Close()
		target, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(target, source); err != nil {
			target.Close()
			return err
		}
		return target.Close()
	default:
		return fmt.Errorf("workspace: unsupported trash entry %s", src)
	}
}

func (t *Tree) refreshParentLocked(rel string) {
	parent := rel
	for {
		parent = path.Dir(parent)
		if parent == "." {
			parent = ""
		}
		if node := t.nodes[parent]; node != nil && node.Loaded {
			_ = t.refreshDirLocked(parent)
			return
		}
		if parent == "" {
			return
		}
	}
}
