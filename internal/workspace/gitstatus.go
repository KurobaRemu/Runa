package workspace

import (
	"path"
	"strconv"
	"strings"
)

// GitStatus is the coarse status Runa paints as a 5px dot in the file tree.
type GitStatus int

const (
	// GitNone means the file is clean or not loaded.
	GitNone GitStatus = iota
	// GitModified means a tracked file changed in the index or worktree.
	GitModified
	// GitAdded means a new tracked file was staged.
	GitAdded
	// GitUntracked means `??`: the file is not in the repository yet.
	GitUntracked
)

// String returns a stable name for tests and logs.
func (s GitStatus) String() string {
	switch s {
	case GitModified:
		return "modified"
	case GitAdded:
		return "added"
	case GitUntracked:
		return "untracked"
	default:
		return "none"
	}
}

// ParseGitStatusPorcelain parses `git status --porcelain` (v1) output into a
// map from repository-relative path to status. Rename entries use the new
// path. Quoted paths are unquoted.
func ParseGitStatusPorcelain(output string) map[string]GitStatus {
	statuses := map[string]GitStatus{}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if len(line) < 3 {
			continue
		}
		xy := line[:2]
		rest := strings.TrimPrefix(line[2:], " ")
		rest = strings.TrimSpace(rest)
		if rest == "" {
			continue
		}
		if at := strings.LastIndex(rest, " -> "); at >= 0 {
			rest = strings.TrimSpace(rest[at+4:])
		}
		file := unquoteGitPath(rest)
		if file == "" {
			continue
		}
		file = strings.TrimPrefix(strings.ReplaceAll(file, "\\", "/"), "./")
		file = path.Clean(file)
		if file == "." || file == ".." || strings.HasPrefix(file, "../") {
			continue
		}
		switch {
		case xy == "??":
			statuses[file] = GitUntracked
		case strings.ContainsRune(xy, 'A'):
			statuses[file] = GitAdded
		default:
			statuses[file] = GitModified
		}
	}
	return statuses
}

func unquoteGitPath(file string) string {
	file = strings.TrimSpace(file)
	if len(file) >= 2 && strings.HasPrefix(file, `"`) && strings.HasSuffix(file, `"`) {
		if unquoted, err := strconv.Unquote(file); err == nil {
			return unquoted
		}
		return strings.Trim(file, `"`)
	}
	return file
}
