package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSearchFolderRespectsGitignore(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".gitignore", "ignored/\n*.secret\n")
	writeFile(t, root, "keep.md", "needle in the open\n")
	writeFile(t, root, "ignored/hit.md", "needle in an ignored folder\n")
	writeFile(t, root, "hidden.secret", "needle in an ignored file\n")

	result, err := SearchFolder(context.Background(), root, "needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatches != 1 || len(result.Items) != 1 {
		t.Fatalf("gitignore result = %+v, want one visible match", result)
	}
	if result.Items[0].RelPath != "keep.md" {
		t.Fatalf("visible match = %q, want keep.md", result.Items[0].RelPath)
	}
}

func TestSearchFolderSkipsBinaryFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "text.md", "needle text\n")
	binary := append([]byte("needle\x00binary\n"), make([]byte, 520)...)
	path := filepath.Join(root, "binary.dat")
	if err := os.WriteFile(path, binary, 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := SearchFolder(context.Background(), root, "needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatches != 1 || len(result.Items) != 1 || result.Items[0].RelPath != "text.md" {
		t.Fatalf("binary result = %+v, want only text.md", result)
	}
}

func TestSearchFolderSkipsFilesOverTenMegabytes(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "small.md", "needle\n")
	path := filepath.Join(root, "huge.md")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("needle\n" + strings.Repeat(" ", 520)); err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxFileSize + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := SearchFolder(context.Background(), root, "needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatches != 1 || len(result.Items) != 1 || result.Items[0].RelPath != "small.md" {
		t.Fatalf("size result = %+v, want only small.md", result)
	}
}

func TestSearchFolderStopsOnContextCancel(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 20; i++ {
		writeFile(t, root, filepath.Join("dir", strings.Repeat("x", i+1)+".md"), "needle\n")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := SearchFolder(ctx, root, "needle", Options{Workers: 8})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search error = %v, want context.Canceled", err)
	}
}

func TestSearchFolderOrdersFilenameHeadingBody(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "needle.md", "# Other\n\n## needle heading\n\nbody needle\n")

	result, err := SearchFolder(context.Background(), root, "needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatches != 3 || len(result.Items) != 3 {
		t.Fatalf("ordering result = %+v, want three matches", result)
	}
	want := []MatchKind{MatchFilename, MatchHeading, MatchBody}
	for i, kind := range want {
		if result.Items[i].Kind != kind {
			t.Fatalf("item %d kind = %v, want %v (all: %+v)", i, result.Items[i].Kind, kind, result.Items)
		}
	}
	if result.Items[1].Line != 3 || result.Items[2].Line != 5 {
		t.Fatalf("match lines = %d,%d, want 3,5", result.Items[1].Line, result.Items[2].Line)
	}
}

func TestSearchFolderTruncatesAtFiveHundred(t *testing.T) {
	root := t.TempDir()
	var body strings.Builder
	for i := 0; i < 620; i++ {
		body.WriteString("needle ")
		body.WriteString(strings.Repeat("x", 3))
		body.WriteByte('\n')
	}
	writeFile(t, root, "big.md", body.String())

	result, err := SearchFolder(context.Background(), root, "needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatches != 620 {
		t.Fatalf("total matches = %d, want 620", result.TotalMatches)
	}
	if len(result.Items) != defaultMaxItems {
		t.Fatalf("returned items = %d, want %d", len(result.Items), defaultMaxItems)
	}
	if !result.Truncated {
		t.Fatal("truncation flag is false")
	}
}

func TestMatchFilesDeduplicatesAndWeighsRecent(t *testing.T) {
	files := []string{"/work/notes.md", "/work/src/notes.md", "/work/readme.md"}
	recent := []string{"/work/src/notes.md", "/work/notes.md"}
	matches := MatchFiles(files, recent, "note")
	if len(matches) != 2 {
		t.Fatalf("file matches = %+v, want two unique notes", matches)
	}
	if matches[0].Path != "/work/src/notes.md" || !matches[0].Recent {
		t.Fatalf("first file match = %+v, want recent /work/src/notes.md", matches[0])
	}
	for _, match := range matches {
		if match.Path == "/work/readme.md" {
			t.Fatalf("non-match readme returned: %+v", matches)
		}
	}
}

func TestMatchHeadingsFuzzyScoresBestFirst(t *testing.T) {
	headings := []string{"Introduction", "Install", "Intro deep dive", "Appendix"}
	matches := MatchHeadings(headings, "intro")
	if len(matches) != 2 {
		t.Fatalf("heading matches = %+v, want two intro headings", matches)
	}
	if matches[0].Index != 0 || matches[1].Index != 2 {
		t.Fatalf("heading match order = %+v, want indices 0 then 2", matches)
	}
	if got := MatchHeadings(headings, ""); len(got) != len(headings) {
		t.Fatalf("empty query returned %d headings, want %d", len(got), len(headings))
	}
}

func TestScanFileKeepsHeadingsUnderBodySaturation(t *testing.T) {
	root := t.TempDir()
	var body strings.Builder
	for i := 0; i < defaultMaxItems+100; i++ {
		body.WriteString("needle body\n")
	}
	body.WriteString("# needle heading\n")
	path := writeFile(t, root, "big.md", body.String())
	items, total := scanFile(context.Background(), path, root, "needle", defaultMaxItems)
	if total != defaultMaxItems+101 {
		t.Fatalf("total = %d, want %d", total, defaultMaxItems+101)
	}
	for _, item := range items {
		if item.Kind == MatchHeading {
			return
		}
	}
	t.Fatalf("heading match was starved by %d body matches", defaultMaxItems)
}
