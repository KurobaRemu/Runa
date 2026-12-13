package assets

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func markdownLink(baseDir, target string) string {
	rel, err := filepath.Rel(filepath.Clean(baseDir), filepath.Clean(target))
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return escapePath(filepath.ToSlash(rel))
	}
	return escapePath(filepath.ToSlash(filepath.Clean(target)))
}

func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts { parts[i] = url.PathEscape(part) }
	return strings.Join(parts, "/")
}

type imageRef struct{ start, end int; raw string }
type markdownSpan struct{ start, end int }

func markdownImageRefs(source string) []imageRef {
	var refs []imageRef
	code := markdownCodeSpans(source); codeAt := 0
	for i := 0; i+1 < len(source); i++ {
		for codeAt < len(code) && i >= code[codeAt].end { codeAt++ }
		if codeAt < len(code) && i >= code[codeAt].start { i = code[codeAt].end - 1; continue }
		if source[i] == '\\' { i++; continue }
		if source[i] != '!' || source[i+1] != '[' { continue }
		closeBracket := -1
		for j := i + 2; j < len(source); j++ {
			switch source[j] {
			case '\\': j++
			case ']': closeBracket = j
			}
			if closeBracket >= 0 { break }
		}
		if closeBracket < 0 || closeBracket+1 >= len(source) || source[closeBracket+1] != '(' { continue }
		k := closeBracket + 2
		for k < len(source) && (source[k] == ' ' || source[k] == '\t' || source[k] == '\n') { k++ }
		if k >= len(source) { continue }
		start := k
		var raw string
		end := k
		if source[k] == '<' {
			gt := strings.IndexByte(source[k+1:], '>')
			if gt < 0 { continue }
			raw = source[k+1 : k+1+gt]
			end = k + 2 + gt
		} else {
			depth := 0
			for k < len(source) {
				switch source[k] {
				case '\\': k++
				case '(': depth++
				case ')':
					if depth == 0 { goto destination }
					depth--
				case ' ', '\t', '\n':
					if depth == 0 { goto destination }
				}
				k++
			}
		destination:
			raw = source[start:k]
			end = k
		}
		if raw != "" { refs = append(refs, imageRef{start: start, end: end, raw: raw}) }
		i = end
	}
	return refs
}

func markdownCodeSpans(source string) []markdownSpan {
	var spans []markdownSpan
	for start := 0; start < len(source); {
		lineEnd := strings.IndexByte(source[start:], '\n')
		if lineEnd < 0 { lineEnd = len(source) - start }
		lineEnd += start
		fence, length, ok := openingFence(source[start:lineEnd])
		if !ok {
			if lineEnd == len(source) { break }
			start = lineEnd + 1
			continue
		}
		spanEnd := len(source)
		for next := lineEnd + 1; next < len(source); {
			nextEnd := strings.IndexByte(source[next:], '\n')
			if nextEnd < 0 { nextEnd = len(source) - next }
			nextEnd += next
			if closesFence(source[next:nextEnd], fence, length) {
				spanEnd = nextEnd
				if spanEnd < len(source) { spanEnd++ }
				break
			}
			next = nextEnd + 1
		}
		spans = append(spans, markdownSpan{start: start, end: spanEnd})
		start = spanEnd
	}
	for i := 0; i < len(source); {
		inFence := false
		for _, span := range spans {
			if i >= span.end { continue }
			if i >= span.start { i = span.end; inFence = true; break }
			break
		}
		if inFence { continue }
		if source[i] != '`' || escapedMarkdownByte(source, i) { i++; continue }
		length := backtickRun(source, i)
		if end, ok := closingCodeSpan(source, i+length, length); ok {
			spans = append(spans, markdownSpan{start: i, end: end})
			i = end
			continue
		}
		i += length
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	return spans
}

func openingFence(line string) (byte, int, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' { indent++ }
	if indent > 3 || indent >= len(line) || line[indent] != '`' && line[indent] != '~' { return 0, 0, false }
	fence := line[indent]; length := 0
	for indent+length < len(line) && line[indent+length] == fence { length++ }
	if length < 3 { return 0, 0, false }
	if fence == '`' && strings.ContainsRune(line[indent+length:], '`') { return 0, 0, false }
	return fence, length, true
}

func closesFence(line string, fence byte, length int) bool {
	indent := 0
	for indent < len(line) && line[indent] == ' ' { indent++ }
	if indent > 3 { return false }
	run := 0
	for indent+run < len(line) && line[indent+run] == fence { run++ }
	if run < length { return false }
	for _, r := range line[indent+run:] { if r != ' ' && r != '\t' && r != '\r' { return false } }
	return true
}

func escapedMarkdownByte(source string, at int) bool {
	backslashes := 0
	for i := at - 1; i >= 0 && source[i] == '\\'; i-- { backslashes++ }
	return backslashes%2 == 1
}

func backtickRun(source string, at int) int {
	length := 0
	for at+length < len(source) && source[at+length] == '`' { length++ }
	return length
}

func closingCodeSpan(source string, at, length int) (int, bool) {
	for at < len(source) {
		next := strings.IndexByte(source[at:], '`')
		if next < 0 { return 0, false }
		next += at
		run := backtickRun(source, next)
		if run == length { return next + run, true }
		at = next + run
	}
	return 0, false
}

func resolveDraftImage(raw, draftDir string) (string, bool) {
	ref := raw
	if parsed, err := url.Parse(ref); err == nil && (parsed.Scheme != "" || parsed.Host != "") { return "", false }
	if cut := strings.IndexAny(ref, "?#"); cut >= 0 { ref = ref[:cut] }
	decoded, err := url.PathUnescape(ref)
	if err != nil { return "", false }
	path := filepath.FromSlash(decoded)
	if filepath.IsAbs(path) { return "", false }
	candidate := filepath.Join(draftDir, path)
	if !pathWithin(candidate, draftDir) { return "", false }
	info, err := os.Lstat(candidate)
	if err != nil || !info.Mode().IsRegular() { return "", false }
	resolvedDraft, err := filepath.EvalSymlinks(draftDir)
	if err != nil { return "", false }
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil || !pathWithin(resolvedCandidate, resolvedDraft) { return "", false }
	return filepath.Clean(resolvedCandidate), true
}
