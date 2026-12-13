// Package search holds Runa's headless folder search and fuzzy matchers.
package search

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/KurobaRemu/Runa/internal/workspace"
)

// MatchKind orders folder results filename > heading > body.
type MatchKind int
const (
	MatchFilename MatchKind = iota
	MatchHeading
	MatchBody
)
type Options struct{ Workers, MaxItems int }
type Item struct {
	Path    string    `json:"path"`
	RelPath string    `json:"rel_path"`
	Kind    MatchKind `json:"kind"`
	Line    int       `json:"line"`
	Text    string    `json:"text"`
}
type Result struct {
	Items        []Item `json:"items"`
	TotalMatches int    `json:"total_matches"`
	Truncated    bool   `json:"truncated"`
}
type FileMatch struct {
	Path   string `json:"path"`
	Recent bool   `json:"recent"`
	Score  int    `json:"score"`
}
type HeadingMatch struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
	Score int    `json:"score"`
}
const (
	defaultMaxItems = 500
	maxWorkers      = 8
	maxFileSize     = 10 << 20
	snippetRunes    = 200
)

// SearchFolder scans root concurrently for query, respecting .gitignore,
// skipping .git, binary files and files over 10 MB. It returns at most 500
// items grouped filename > heading > body while TotalMatches and Truncated
// describe the full result.
func SearchFolder(ctx context.Context, root, query string, opts Options) (Result, error) {
	query = strings.TrimSpace(query)
	if query == "" { return Result{}, nil }
	if ctx == nil { ctx = context.Background() }
	if err := ctx.Err(); err != nil { return Result{}, err }
	files, err := ListFiles(ctx, root)
	if err != nil { return Result{}, err }
	base, err := canonicalRoot(root)
	if err != nil { return Result{}, err }
	workers := opts.Workers
	if workers <= 0 { workers = min(maxWorkers, max(1, runtime.NumCPU())) }
	workers = min(maxWorkers, max(1, workers))
	maxItems := opts.MaxItems
	if maxItems <= 0 || maxItems > defaultMaxItems { maxItems = defaultMaxItems }
	fold := strings.ToLower(query)
	type fileResult struct{ items []Item; total int }
	jobs, results := make(chan string), make(chan fileResult, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range jobs {
				if ctx.Err() != nil { return }
				items, total := scanFile(ctx, path, base, fold, maxItems)
				select {
				case results <- fileResult{items: items, total: total}:
				case <-ctx.Done(): return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, path := range files {
			select {
			case jobs <- path:
			case <-ctx.Done(): return
			}
		}
	}()
	go func() { wg.Wait(); close(results) }()
	out := Result{Items: make([]Item, 0, maxItems)}
	for result := range results {
		out.TotalMatches += result.total
		out.Items = append(out.Items, result.items...)
	}
	if err := ctx.Err(); err != nil { return Result{}, err }
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Kind != b.Kind { return a.Kind < b.Kind }
		if a.RelPath != b.RelPath { return a.RelPath < b.RelPath }
		return a.Line < b.Line
	})
	if len(out.Items) > maxItems {
		out.Truncated, out.Items = true, out.Items[:maxItems]
	} else if out.TotalMatches > len(out.Items) { out.Truncated = true }
	return out, nil
}

// ListFiles returns the absolute paths of files under root that the
// workspace tree shows; .git and ignored entries are absent.
func ListFiles(ctx context.Context, root string) ([]string, error) {
	if ctx == nil { ctx = context.Background() }
	tree, err := workspace.NewTree(root)
	if err != nil { return nil, fmt.Errorf("search: %w", err) }
	base, seen := tree.Root(), map[string]bool{}
	var files []string
	var walk func(string) error
	walk = func(rel string) error {
		if err := ctx.Err(); err != nil { return err }
		path := base
		if rel != "" { path = filepath.Join(base, filepath.FromSlash(rel)) }
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil { resolved = filepath.Clean(path) }
		if seen[resolved] { return nil }
		seen[resolved] = true
		if err := tree.Expand(rel); err != nil { return err }
		for _, node := range tree.Entries(rel) {
			if node.IsDir {
				if err := walk(node.RelPath); err != nil { return err }
				continue
			}
			files = append(files, filepath.Join(base, filepath.FromSlash(node.RelPath)))
		}
		return nil
	}
	if err := walk(""); err != nil { return nil, err }
	sort.Strings(files)
	return files, nil
}

func scanFile(ctx context.Context, path, root, fold string, maxItems int) ([]Item, int) {
	if ctx.Err() != nil { return nil, 0 }
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > maxFileSize { return nil, 0 }
	file, err := os.Open(path)
	if err != nil { return nil, 0 }
	defer file.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF { return nil, 0 }
	if bytes.IndexByte(head[:n], 0) >= 0 { return nil, 0 }
	if _, err := file.Seek(0, io.SeekStart); err != nil { return nil, 0 }
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil || len(data) > maxFileSize { return nil, 0 }
	rel, err := filepath.Rel(root, path)
	if err != nil { rel = filepath.Base(path) }
	rel, base := filepath.ToSlash(rel), strings.ToLower(filepath.Base(rel))
	var items []Item
	total, filenames, headings, bodies := 0, 0, 0, 0
	add := func(item Item) {
		total++
		switch item.Kind {
		case MatchHeading:
			if headings < maxItems { items, headings = append(items, item), headings+1 }
		case MatchBody:
			if bodies < maxItems { items, bodies = append(items, item), bodies+1 }
		default:
			if filenames < maxItems { items, filenames = append(items, item), filenames+1 }
		}
	}
	if strings.Contains(base, fold) || strings.Contains(strings.ToLower(rel), fold) {
		add(Item{Path: path, RelPath: rel, Kind: MatchFilename, Line: 1, Text: rel})
	}
	lineNo := 0
	for len(data) > 0 {
		if lineNo%256 == 0 && ctx.Err() != nil { return items, total }
		lineNo++
		line := data
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else { data = nil }
		text := strings.TrimSuffix(string(line), "\r")
		if heading, ok := headingText(text); ok {
			if strings.Contains(strings.ToLower(heading), fold) {
				add(Item{Path: path, RelPath: rel, Kind: MatchHeading, Line: lineNo, Text: truncate(heading)})
			}
			continue
		}
		if strings.Contains(strings.ToLower(text), fold) {
			add(Item{Path: path, RelPath: rel, Kind: MatchBody, Line: lineNo,
				Text: truncate(strings.TrimSpace(text))})
		}
	}
	return items, total
}

func canonicalRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil { return "", fmt.Errorf("search: root: %w", err) }
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil { abs = filepath.Clean(resolved) }
	return abs, nil
}
func headingText(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 { return "", false }
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' { level++ }
	if level == 0 || level > 6 || level >= len(trimmed) ||
		(trimmed[level] != ' ' && trimmed[level] != '\t') { return "", false }
	return strings.TrimSpace(trimmed[level:]), true
}
func truncate(text string) string {
	if utf8.RuneCountInString(text) <= snippetRunes { return text }
	runes := []rune(text)
	return string(runes[:snippetRunes-1]) + "…"
}

// MatchFiles fuzzy-matches workspace and recent paths. Results are
// deduplicated; recent files lead an empty query and score higher.
func MatchFiles(files, recent []string, query string) []FileMatch {
	query = strings.TrimSpace(query)
	recentSet, recentRank := make(map[string]bool, len(recent)), make(map[string]int, len(recent))
	ordered := make([]string, 0, len(recent)+len(files))
	for i, path := range recent {
		path = cleanPath(path)
		if path == "" { continue }
		recentSet[path] = true
		if _, ok := recentRank[path]; !ok { recentRank[path] = i }
		ordered = append(ordered, path)
	}
	ordered = append(ordered, files...)
	seen := make(map[string]bool, len(ordered))
	var out []FileMatch
	for _, raw := range ordered {
		path := cleanPath(raw)
		if path == "" || seen[path] { continue }
		seen[path] = true
		score, ok := fileScore(query, path)
		if !ok { continue }
		if recentSet[path] { score += max(1, 12-recentRank[path]) }
		out = append(out, FileMatch{Path: path, Recent: recentSet[path], Score: score})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score { return out[i].Score > out[j].Score }
		if out[i].Recent != out[j].Recent { return out[i].Recent }
		return out[i].Path < out[j].Path
	})
	return out
}
func cleanPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" { return "" }
	return filepath.Clean(path)
}
func fileScore(query, path string) (int, bool) {
	if query == "" { return 0, true }
	base := filepath.Base(path)
	best, ok := fuzzyScore(query, base)
	if score, baseOK := fuzzyScore(query, path); baseOK && (!ok || score > best) { best, ok = score, true }
	lowerQuery, lowerBase := strings.ToLower(query), strings.ToLower(base)
	if strings.HasPrefix(lowerBase, lowerQuery) {
		best += 30
	} else if strings.Contains(lowerBase, lowerQuery) { best += 14 }
	return best, ok
}

// MatchHeadings fuzzy-matches heading texts, best first.
func MatchHeadings(headings []string, query string) []HeadingMatch {
	query = strings.TrimSpace(query)
	out := make([]HeadingMatch, 0, len(headings))
	for i, text := range headings {
		score, ok := fuzzyScore(query, text)
		if !ok { continue }
		if query == "" { score = 0 }
		out = append(out, HeadingMatch{Index: i, Text: text, Score: score})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score { return out[i].Score > out[j].Score }
		return out[i].Index < out[j].Index
	})
	return out
}
func fuzzyScore(query, target string) (int, bool) {
	if query == "" { return 0, true }
	q, t := []rune(strings.ToLower(query)), []rune(strings.ToLower(target))
	score, at, last := 0, 0, -2
	for _, want := range q {
		found := false
		for ; at < len(t); at++ {
			if t[at] != want { continue }
			score++
			if at == last+1 { score += 4 }
			if at == 0 || t[at-1] == '/' || t[at-1] == '.' || t[at-1] == '_' ||
				t[at-1] == '-' || t[at-1] == ' ' { score += 6 }
			last, at, found = at, at+1, true
			break
		}
		if !found { return 0, false }
	}
	if strings.HasPrefix(strings.ToLower(target), strings.ToLower(query)) { score += 20 }
	return score, true
}
