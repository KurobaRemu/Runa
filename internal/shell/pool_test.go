package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentPoolCanonicalizesAndShares(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	pool := NewDocumentPool()
	a, err := pool.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if a.Refs() != 1 {
		t.Fatalf("refs = %d, want 1", a.Refs())
	}
	b, err := pool.Open(link)
	if err != nil {
		t.Fatalf("Open symlink: %v", err)
	}
	if b != a || b.Doc != a.Doc {
		t.Fatal("symlink resolved to a second document")
	}
	if b.Refs() != 2 {
		t.Fatalf("refs after symlink open = %d, want 2", b.Refs())
	}
	if !strings.Contains(a.Doc.Source(), "# Note") {
		t.Fatalf("content = %q", a.Doc.Source())
	}
	if err := pool.Release(a.Key); err != nil {
		t.Fatal(err)
	}
	if a.Refs() != 1 {
		t.Fatalf("refs after release = %d, want 1", a.Refs())
	}
	if err := pool.Release(a.Key); err != nil {
		t.Fatal(err)
	}
	if pool.Get(a.Key) != nil {
		t.Fatal("document still open after last release")
	}
}

func TestDocumentPoolDraftsAndRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "draft.md")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	pool := NewDocumentPool()
	md, err := pool.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := md.Doc
	newPath := filepath.Join(dir, "renamed.md")
	wantKey, err := CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	newKey, err := pool.RenamePath(path, newPath)
	if err != nil {
		t.Fatalf("RenamePath: %v", err)
	}
	if newKey != wantKey || pool.Get(path) != nil {
		t.Fatalf("rename did not move key: %q", newKey)
	}
	got := pool.Get(wantKey)
	if got == nil || got.Doc != doc {
		t.Fatal("rename lost the document")
	}
	wantDir, err := CanonicalPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != wantKey || got.BaseDir != wantDir {
		t.Fatalf("metadata = %q/%q", got.Path, got.BaseDir)
	}
	if err := pool.Save(newKey); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data, err := os.ReadFile(wantKey); err != nil || string(data) != "hello" {
		t.Fatalf("saved bytes = %q, %v", data, err)
	}

	draft, err := pool.NewDraft("untitled text")
	if err != nil {
		t.Fatal(err)
	}
	if !IsDraftKey(draft.Key) || !strings.HasPrefix(draft.Key, "draft:") {
		t.Fatalf("draft key = %q", draft.Key)
	}
	if draft.Title() != "Untitled" || !draft.Draft() {
		t.Fatalf("draft metadata = %q draft=%v", draft.Title(), draft.Draft())
	}
	if err := pool.Save(draft.Key); !errors.Is(err, ErrNoDocumentPath) {
		t.Fatalf("Save draft = %v, want ErrNoDocumentPath", err)
	}
}

func TestDocumentPoolExternalDeletionRescue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gone.md")
	if err := os.WriteFile(path, []byte("# keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pool := NewDocumentPool()
	md, err := pool.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := pool.MarkExternallyDeleted(md.Key); err != nil {
		t.Fatal(err)
	}
	if !md.ExternallyDeleted() || !md.Dirty() {
		t.Fatalf("deleted/dirty = %v/%v, want true/true", md.ExternallyDeleted(), md.Dirty())
	}
	if !strings.Contains(md.Doc.Source(), "keep me") {
		t.Fatal("in-memory document was dropped")
	}
	if err := pool.Save(md.Key); err != nil {
		t.Fatalf("rescue save: %v", err)
	}
	if md.ExternallyDeleted() || md.Dirty() {
		t.Fatalf("after save deleted/dirty = %v/%v", md.ExternallyDeleted(), md.Dirty())
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "keep me") {
		t.Fatalf("rescued file = %q, %v", data, err)
	}
}

func TestDocumentPoolSharedSourceSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.md")
	if err := os.WriteFile(path, []byte("# Source\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pool := NewDocumentPool()
	md, err := pool.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first := md.SourceSession()
	second := md.SourceSession()
	if first == nil || first != second {
		t.Fatal("source session is not shared")
	}
	if err := pool.SyncSource(md.Key); err != nil {
		t.Fatalf("SyncSource: %v", err)
	}
	if !first.Active() {
		t.Fatal("source session did not enter")
	}
	if err := first.Leave(); err != nil {
		t.Fatalf("Leave: %v", err)
	}
}
