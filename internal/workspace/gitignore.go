package workspace

import (
	"path"
	"strings"
)

// ignoreRule is one line of a .gitignore, anchored at the folder that holds
// that file.
type ignoreRule struct {
	base     string
	pattern  string
	negate   bool
	dirOnly  bool
	anchored bool
	hasSlash bool
}

// parseGitignore compiles the subset of gitignore syntax Runa needs: comments,
// negation, directory-only patterns, anchoring, *, ?, [] and **.
func parseGitignore(base string, text string) []ignoreRule {
	text = strings.TrimPrefix(text, "\ufeff")
	var rules []ignoreRule
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		line = strings.TrimRight(line, " \t")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, `\#`) {
			line = line[1:]
		} else if strings.HasPrefix(line, "#") {
			continue
		}
		rule := ignoreRule{base: base}
		if strings.HasPrefix(line, `\!`) {
			line = line[1:]
		} else if strings.HasPrefix(line, "!") {
			rule.negate = true
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			rule.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			rule.anchored = true
			line = strings.TrimPrefix(line, "/")
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		rule.pattern = line
		rule.hasSlash = strings.Contains(line, "/")
		rules = append(rules, rule)
	}
	return rules
}

func (r ignoreRule) matches(rel string, isDir bool) bool {
	within := rel
	if r.base != "" {
		if !strings.HasPrefix(rel, r.base+"/") {
			return false
		}
		within = rel[len(r.base)+1:]
	}
	if within == "" {
		return false
	}
	if r.negate {
		return r.matchesEntry(within, isDir)
	}
	if r.anchored || r.hasSlash {
		return matchPathOnAncestors(r.pattern, within, isDir, r.dirOnly)
	}
	segments := strings.Split(within, "/")
	for i, segment := range segments {
		ok, err := path.Match(r.pattern, segment)
		if err != nil || !ok {
			continue
		}
		if !r.dirOnly {
			return true
		}
		if i < len(segments)-1 || isDir {
			return true
		}
	}
	return false
}

func (r ignoreRule) matchesEntry(within string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	if r.anchored || r.hasSlash {
		return globMatch(r.pattern, within)
	}
	segments := strings.Split(within, "/")
	ok, err := path.Match(r.pattern, segments[len(segments)-1])
	return err == nil && ok
}

func matchPathOnAncestors(pattern, rel string, isDir, dirOnly bool) bool {
	segments := strings.Split(rel, "/")
	for end := len(segments); end >= 1; end-- {
		prefix := strings.Join(segments[:end], "/")
		if !globMatch(pattern, prefix) {
			continue
		}
		if !dirOnly {
			return true
		}
		if end < len(segments) || isDir {
			return true
		}
	}
	return false
}

func globMatch(pattern, name string) bool {
	return matchGlobParts(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchGlobParts(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}
	if pattern[0] == "**" {
		if matchGlobParts(pattern[1:], name) {
			return true
		}
		if len(name) > 0 {
			return matchGlobParts(pattern, name[1:])
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pattern[0], name[0])
	if err != nil || !ok {
		return false
	}
	return matchGlobParts(pattern[1:], name[1:])
}

func underBase(rel, base string) bool {
	if base == "" {
		return true
	}
	return rel == base || strings.HasPrefix(rel, base+"/")
}
