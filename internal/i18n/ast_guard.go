package i18n

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Violation is one hardcoded user-facing string found by the AST guard.
type Violation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Call   string `json:"call"`
	Text   string `json:"text"`
}

// String formats a violation for compiler-like output.
func (v Violation) String() string {
	return fmt.Sprintf("%s:%d:%d: hardcoded UI string %q in %s (use i18n.T)", v.File, v.Line, v.Column, v.Text, v.Call)
}

var uiCallNames = map[string]bool{
	"Text":        true,
	"Button":      true,
	"Label":       true,
	"Title":       true,
	"Placeholder": true,
	"Tooltip":     true,
	"MenuItem":    true,
	"Item":        true,
	"Header":      true,
	"Message":     true,
	"Toast":       true,
	"StatusText":  true,
	"Prompt":      true,
}

var uiFieldNames = map[string]bool{
	"Label":       true,
	"Title":       true,
	"Placeholder": true,
	"Tooltip":     true,
	"Message":     true,
	"Header":      true,
	"Text":        true,
	"Prompt":      true,
	"Buttons":     true,
	"Detail":      true,
}

// CheckNoHardcodedUIWords scans the non-test Go files under dir and reports
// user-facing string literals passed to common UI builders. i18n.T calls,
// symbols and technical identifiers are ignored.
func CheckNoHardcodedUIWords(dir string) ([]Violation, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("i18n: scan %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("i18n: %s is not a directory", dir)
	}
	fset := token.NewFileSet()
	var violations []Violation
	walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == dir {
				return nil
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("i18n: parse %s: %w", path, err)
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			relative = path
		}
		violations = append(violations, inspectFile(fset, relative, file)...)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.SliceStable(violations, func(i, j int) bool {
		if violations[i].File != violations[j].File {
			return violations[i].File < violations[j].File
		}
		if violations[i].Line != violations[j].Line {
			return violations[i].Line < violations[j].Line
		}
		return violations[i].Column < violations[j].Column
	})
	return violations, nil
}

func inspectFile(fset *token.FileSet, file string, node *ast.File) []Violation {
	var violations []Violation
	add := func(node ast.Node, call, text string) {
		position := fset.Position(node.Pos())
		violations = append(violations, Violation{
			File:   file,
			Line:   position.Line,
			Column: position.Column,
			Call:   call,
			Text:   text,
		})
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			name, pkg := callName(x.Fun)
			if pkg == "i18n" || !uiCallNames[name] {
				return true
			}
			for _, arg := range x.Args {
				for _, text := range stringLiterals(arg) {
					if isUserFacingText(text) {
						label := name
						if pkg != "" {
							label = pkg + "." + name
						}
						add(x, label, text)
					}
				}
			}
		case *ast.CompositeLit:
			for _, element := range x.Elts {
				kv, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok || !uiFieldNames[key.Name] {
					continue
				}
				for _, text := range stringLiterals(kv.Value) {
					if isUserFacingText(text) {
						add(kv, key.Name+" field", text)
					}
				}
			}
		}
		return true
	})
	return violations
}

func callName(expr ast.Expr) (name, pkg string) {
	switch x := expr.(type) {
	case *ast.Ident:
		return x.Name, ""
	case *ast.SelectorExpr:
		pkg := ""
		if ident, ok := x.X.(*ast.Ident); ok {
			pkg = ident.Name
		}
		return x.Sel.Name, pkg
	}
	return "", ""
}

func stringLiterals(expr ast.Expr) []string {
	switch x := expr.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return nil
		}
		value, err := strconv.Unquote(x.Value)
		if err != nil {
			return []string{strings.Trim(x.Value, "`\"")}
		}
		return []string{value}
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return nil
		}
		out := stringLiterals(x.X)
		out = append(out, stringLiterals(x.Y)...)
		return out
	case *ast.ParenExpr:
		return stringLiterals(x.X)
	case *ast.CallExpr:
		name, pkg := callName(x.Fun)
		if pkg == "fmt" && name == "Sprintf" && len(x.Args) > 0 {
			var out []string
			for _, arg := range x.Args {
				out = append(out, stringLiterals(arg)...)
			}
			return out
		}
	case *ast.CompositeLit:
		var out []string
		for _, element := range x.Elts {
			out = append(out, stringLiterals(element)...)
		}
		return out
	case *ast.FuncLit:
		var out []string
		ast.Inspect(x.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			ret, ok := n.(*ast.ReturnStmt)
			if !ok {
				return true
			}
			for _, result := range ret.Results {
				out = append(out, stringLiterals(result)...)
			}
			return false
		})
		return out
	}
	return nil
}

func isUserFacingText(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	hasLetter := false
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		hasLetter = true
		if r > unicode.MaxASCII {
			return true
		}
	}
	if !hasLetter {
		return false
	}
	if strings.EqualFold(text, "ok") {
		return true
	}
	if strings.ContainsAny(text, " \t\n") {
		return true
	}
	if strings.ContainsAny(text, "!?。！？…") {
		return true
	}
	if strings.ContainsAny(text, "./\\@#:_-") {
		return false
	}
	runes := []rune(text)
	if len(runes) < 2 || len(runes) > 24 || !unicode.IsUpper(runes[0]) {
		return false
	}
	for _, r := range runes[1:] {
		if unicode.IsLetter(r) && !unicode.IsLower(r) {
			return false
		}
	}
	return true
}
