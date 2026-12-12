package workspace

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWorkspaceCRUDSymlinkEscapeRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "victim.md"), "outside")
	escape := filepath.Join(root, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	tree, err := NewTreeWithOptions(root, TreeOptions{TrashDir: filepath.Join(t.TempDir(), "trash")})
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.CreateFile("escape/created.md", "x"); err == nil {
		t.Fatal("CreateFile escaped through a symlink")
	}
	if err := tree.CreateDir("escape/new-dir"); err == nil {
		t.Fatal("CreateDir escaped through a symlink")
	}
	writeFile(t, filepath.Join(root, "ok.md"), "ok")
	if err := tree.Rename("ok.md", "escape/moved.md"); err == nil {
		t.Fatal("Rename escaped through a symlink")
	}
	if err := tree.Delete("escape/victim.md"); err == nil {
		t.Fatal("Delete followed a symlink outside the workspace")
	}
	if data, err := os.ReadFile(filepath.Join(outside, "victim.md")); err != nil || string(data) != "outside" {
		t.Fatalf("outside victim changed: %q, %v", data, err)
	}
	for _, name := range []string{"created.md", "new-dir", "moved.md"} {
		if _, err := os.Lstat(filepath.Join(outside, name)); !os.IsNotExist(err) {
			t.Fatalf("symlink escape created outside %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "ok.md")); err != nil {
		t.Fatalf("failed rename removed its source: %v", err)
	}

	if err := tree.Delete("escape"); err != nil {
		t.Fatalf("Delete symlink itself: %v", err)
	}
	if _, err := os.Lstat(escape); !os.IsNotExist(err) {
		t.Fatalf("symlink itself still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "victim.md")); err != nil {
		t.Fatalf("deleting symlink followed its target: %v", err)
	}
}

func TestWorkspaceDeleteCrossDeviceFallback(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "folder")
	writeFile(t, filepath.Join(source, "nested", "note.md"), "keep me")
	target := filepath.Join(t.TempDir(), "trashed-folder")
	exdev := func(oldPath, newPath string) error {
		return &os.LinkError{Op: "rename", Old: oldPath, New: newPath, Err: syscall.EXDEV}
	}
	if err := movePath(source, target, exdev); err != nil {
		t.Fatalf("cross-device fallback: %v", err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source still exists after fallback: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "nested", "note.md")); err != nil || string(data) != "keep me" {
		t.Fatalf("trash copy = %q, %v", data, err)
	}
}

func TestGitIgnoreNegatedParentsDoNotUnignoreChildren(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".gitignore"), "*.log\n!sub\ndocs/**\n!docs/keep\n")
	writeFile(t, filepath.Join(root, "sub", "a.log"), "x")
	writeFile(t, filepath.Join(root, "sub", "visible.md"), "x")
	writeFile(t, filepath.Join(root, "docs", "keep", "a.log"), "x")
	writeFile(t, filepath.Join(root, "docs", "keep", "visible.md"), "x")
	tree, err := NewTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	if !contains(entryNames(tree.Entries("")), "sub") {
		t.Fatal("negated parent sub is not visible")
	}
	if !tree.ignoredLocked("sub/a.log", false) {
		t.Fatal("negating parent sub incorrectly unignored sub/a.log")
	}
	if tree.ignoredLocked("sub/visible.md", false) {
		t.Fatal("negating parent sub hid an unrelated child")
	}
	if err := tree.Expand("sub"); err != nil {
		t.Fatal(err)
	}
	names := entryNames(tree.Entries("sub"))
	if contains(names, "a.log") || !contains(names, "visible.md") {
		t.Fatalf("sub entries after negation = %v", names)
	}
	if tree.ignoredLocked("docs/keep", true) {
		t.Fatal("exact negated directory docs/keep is still ignored")
	}
	if !tree.ignoredLocked("docs/keep/visible.md", false) {
		t.Fatal("negating docs/keep incorrectly unignored an ignored child")
	}
}
