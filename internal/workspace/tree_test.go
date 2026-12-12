package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func entryNames(nodes []*Node) []string {
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node.Name)
	}
	sort.Strings(names)
	return names
}

func TestLazyTreeLargeDirReadsTopLevelOnly(t *testing.T) {
	root := t.TempDir()
	// 5000 files spread through 50 nested folders. Only the 50 folder
	// entries are in the root directory itself.
	for dir := 0; dir < 50; dir++ {
		for file := 0; file < 100; file++ {
			path := filepath.Join(root, fmt.Sprintf("folder-%02d", dir), fmt.Sprintf("file-%03d.md", file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("# x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	start := time.Now()
	tree, err := NewTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	if elapsed >= 50*time.Millisecond {
		t.Fatalf("opening a 5000-file workspace took %v, want < 50ms", elapsed)
	}
	rootEntries := tree.Entries("")
	if len(rootEntries) != 50 {
		t.Fatalf("root entries = %d, want 50 top-level folders", len(rootEntries))
	}
	for _, node := range rootEntries {
		if !node.IsDir {
			t.Fatalf("top-level entry %q is not a folder", node.Name)
		}
		if node.Loaded {
			t.Fatalf("folder %q was read eagerly", node.Name)
		}
		if tree.Node(node.RelPath+"/file-000.md") != nil {
			t.Fatalf("nested file under %q was loaded eagerly", node.Name)
		}
	}
	if err := tree.Expand("folder-00"); err != nil {
		t.Fatal(err)
	}
	if got := len(tree.Entries("folder-00")); got != 100 {
		t.Fatalf("folder-00 entries = %d, want 100", got)
	}
	if tree.Node("folder-01/file-000.md") != nil {
		t.Fatal("expanding folder-00 loaded folder-01")
	}
}

func TestGitIgnoreRootAndNestedPatterns(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".gitignore"), strings.Join([]string{
		"*.log",
		"!important.log",
		"build/",
		"docs/**/*.tmp",
		"/root-only.md",
		"",
	}, "\n"))
	writeFile(t, filepath.Join(root, "a.log"), "x")
	writeFile(t, filepath.Join(root, "important.log"), "x")
	writeFile(t, filepath.Join(root, "notes.md"), "x")
	writeFile(t, filepath.Join(root, "root-only.md"), "x")
	writeFile(t, filepath.Join(root, "sub", "root-only.md"), "x")
	writeFile(t, filepath.Join(root, "build", "secret.md"), "x")
	writeFile(t, filepath.Join(root, "docs", "x", "y.tmp"), "x")
	writeFile(t, filepath.Join(root, "docs", "x", "keep.md"), "x")
	writeFile(t, filepath.Join(root, "sub", ".gitignore"), "local.txt\n")
	writeFile(t, filepath.Join(root, "sub", "local.txt"), "x")
	writeFile(t, filepath.Join(root, "sub", "visible.md"), "x")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	tree, err := NewTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	names := entryNames(tree.Entries(""))
	if contains(names, "a.log") || contains(names, "build") || contains(names, "root-only.md") {
		t.Fatalf("ignored root entries visible: %v", names)
	}
	if contains(names, ".git") {
		t.Fatalf(".git must always be hidden: %v", names)
	}
	if !contains(names, "important.log") || !contains(names, "sub") || !contains(names, "docs") {
		t.Fatalf("visible root entries missing: %v", names)
	}
	if tree.Node("a.log") != nil {
		t.Fatal("ignored file was put in the loaded node map")
	}
	if err := tree.Expand("build"); err == nil {
		t.Fatal("ignored folder can be expanded while hidden")
	}
	if err := tree.Expand("sub"); err != nil {
		t.Fatal(err)
	}
	subNames := entryNames(tree.Entries("sub"))
	if contains(subNames, "local.txt") {
		t.Fatalf("nested .gitignore did not hide local.txt: %v", subNames)
	}
	if !contains(subNames, "visible.md") || !contains(subNames, "root-only.md") {
		t.Fatalf("nested visible entries missing: %v", subNames)
	}
	if err := tree.Expand("docs"); err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand("docs/x"); err != nil {
		t.Fatal(err)
	}
	docsNames := entryNames(tree.Entries("docs/x"))
	if contains(docsNames, "y.tmp") {
		t.Fatalf("** pattern did not hide y.tmp: %v", docsNames)
	}
	if !contains(docsNames, "keep.md") {
		t.Fatalf("docs/x keep.md missing: %v", docsNames)
	}

	tree.SetShowIgnored(true)
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	names = entryNames(tree.Entries(""))
	if !contains(names, "a.log") || !contains(names, "build") {
		t.Fatalf("ignored entries missing after toggle: %v", names)
	}
	if contains(names, ".git") {
		t.Fatalf(".git became visible: %v", names)
	}
	if node := tree.Node("a.log"); node == nil || !node.Ignored {
		t.Fatalf("a.log node = %+v, want Ignored", node)
	}
	if err := tree.Expand("build"); err != nil {
		t.Fatalf("show ignored should allow expanding build: %v", err)
	}
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func TestGitStatusPorcelain(t *testing.T) {
	output := strings.Join([]string{
		" M docs/readme.md",
		"M  staged.md",
		"A  added.md",
		"AM both.md",
		"?? untracked.md",
		"?? space name.md",
		"R  old.md -> renamed.md",
		`?? "quoted name.md"`,
		"",
	}, "\n")
	got := ParseGitStatusPorcelain(output)
	want := map[string]GitStatus{
		"docs/readme.md": GitModified,
		"staged.md":      GitModified,
		"added.md":       GitAdded,
		"both.md":        GitAdded,
		"untracked.md":   GitUntracked,
		"space name.md":  GitUntracked,
		"renamed.md":     GitModified,
		"quoted name.md": GitUntracked,
	}
	if len(got) != len(want) {
		t.Fatalf("statuses = %#v, want %#v", got, want)
	}
	for path, status := range want {
		if got[path] != status {
			t.Fatalf("%s = %v, want %v (all: %#v)", path, got[path], status, got)
		}
	}
	if ParseGitStatusPorcelain("") == nil {
		t.Fatal("empty output should return an empty non-nil map")
	}
}

func TestWatchedDirsExpandedAndOpenParents(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a", "one.md"), "x")
	writeFile(t, filepath.Join(root, "b", "two.md"), "x")
	writeFile(t, filepath.Join(root, "three.md"), "x")
	tree, err := NewTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand("a"); err != nil {
		t.Fatal(err)
	}
	canonicalRoot := tree.Root()
	dirs := tree.WatchedDirs([]string{
		filepath.Join(root, "b", "two.md"),
		filepath.Join(root, "three.md"),
		filepath.Join(root, "b", "two.md"),
	})
	want := []string{canonicalRoot, filepath.Join(canonicalRoot, "a"), filepath.Join(canonicalRoot, "b")}
	if len(dirs) != len(want) {
		t.Fatalf("watched dirs = %v, want %v", dirs, want)
	}
	for i := range want {
		if dirs[i] != want[i] {
			t.Fatalf("watched dirs = %v, want %v", dirs, want)
		}
	}
	if err := tree.Collapse("a"); err != nil {
		t.Fatal(err)
	}
	dirs = tree.WatchedDirs(nil)
	if len(dirs) != 1 || dirs[0] != canonicalRoot {
		t.Fatalf("watched dirs after collapse = %v, want only root", dirs)
	}
}

func TestWorkspaceCRUDNeverCreatesRunaMetadata(t *testing.T) {
	root := t.TempDir()
	tree, err := NewTreeWithOptions(root, TreeOptions{TrashDir: filepath.Join(t.TempDir(), "trash")})
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Expand(""); err != nil {
		t.Fatal(err)
	}
	if err := tree.CreateFile("notes/today.md", "# Today\n"); err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "notes", "today.md")); err != nil || string(data) != "# Today\n" {
		t.Fatalf("created file = %q, %v", data, err)
	}
	if err := tree.CreateFile("notes/today.md", "again"); err == nil {
		t.Fatal("CreateFile overwrote an existing file")
	}
	if err := tree.CreateDir("drafts"); err != nil {
		t.Fatalf("CreateDir: %v", err)
	}
	if err := tree.Rename("notes/today.md", "notes/tomorrow.md"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "notes", "tomorrow.md")); err != nil {
		t.Fatal(err)
	}
	if err := tree.Delete("notes/tomorrow.md"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "notes", "tomorrow.md")); !os.IsNotExist(err) {
		t.Fatalf("deleted file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".runa")); !os.IsNotExist(err) {
		t.Fatalf(".runa was created in the workspace: %v", err)
	}
	if err := tree.CreateFile("../escape.md", "x"); err == nil {
		t.Fatal("path traversal accepted")
	}
	if err := tree.CreateFile(".runa/state.json", "x"); err == nil {
		t.Fatal(".runa path accepted")
	}
}
