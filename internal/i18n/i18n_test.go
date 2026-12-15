package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocaleParityAndResolution(t *testing.T) {
	keys := Keys()
	if len(keys) < 100 {
		t.Fatalf("dictionary has %d keys, want a complete UI set", len(keys))
	}
	en := Dictionary(LangEN)
	zh := Dictionary(LangZH)
	if len(en) != len(keys) || len(zh) != len(keys) {
		t.Fatalf("dictionary sizes en=%d zh=%d keys=%d", len(en), len(zh), len(keys))
	}
	for _, key := range keys {
		if !Has(key) {
			t.Fatalf("key %s missing from one dictionary", key)
		}
		if en[key] == "" || zh[key] == "" {
			t.Fatalf("key %s has an empty message", key)
		}
	}
	if missing := MissingKeys(LangEN); len(missing) != 0 {
		t.Fatalf("missing English keys: %v", missing)
	}
	if missing := MissingKeys(LangZH); len(missing) != 0 {
		t.Fatalf("missing Chinese keys: %v", missing)
	}
	if got := T(LangEN, MenuFile); got != "File" {
		t.Fatalf("T(en, MenuFile) = %q", got)
	}
	if got := T(LangZH, MenuFile); got != "文件" {
		t.Fatalf("T(zh, MenuFile) = %q", got)
	}
	if got := T(LangEN, Key("missing.key")); got != "missing.key" {
		t.Fatalf("missing key fallback = %q", got)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LANG", "")
	if got := Resolve(LangSystem); got != LangZH {
		t.Fatalf("system zh resolution = %q", got)
	}
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if got := Resolve(LangSystem); got != LangEN {
		t.Fatalf("system en resolution = %q", got)
	}
	if got := Resolve(LangEN); got != LangEN {
		t.Fatalf("explicit en = %q", got)
	}
}

func TestTicket365DictionaryKeys(t *testing.T) {
	keys := []Key{PaletteNavHint, FindToggleReplace, PaneClose}
	for _, key := range keys {
		if !Has(key) {
			t.Fatalf("ticket 365 key %s is missing from a dictionary", key)
		}
		if en, zh := T(LangEN, key), T(LangZH, key); en == "" || zh == "" || en == zh {
			t.Fatalf("ticket 365 key %s has incomplete translations: en=%q zh=%q", key, en, zh)
		}
	}
}

func TestASTHardcodedUIWordsCleanAndNegative(t *testing.T) {
	clean := t.TempDir()
	cleanFile := `package uiapp

import "github.com/KurobaRemu/Runa/internal/i18n"

func build(lang i18n.Lang) {
	ui.Text(i18n.T(lang, i18n.MenuFile))
	ui.Text("</>")
	ui.Text("spec.md")
	ui.Text("⌘S")
	ui.ButtonBase().Label(i18n.T(lang, i18n.CommandSave))
	cfg := Config{Label: "spec.md", Name: "runa", ID: "file.tree"}
	_ = cfg
}
`
	if err := os.WriteFile(filepath.Join(clean, "clean.go"), []byte(cleanFile), 0o644); err != nil {
		t.Fatal(err)
	}
	ignored := `package uiapp

func testOnly() {
	ui.Text("Save File")
}
`
	if err := os.WriteFile(filepath.Join(clean, "clean_test.go"), []byte(ignored), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err := CheckNoHardcodedUIWords(clean)
	if err != nil {
		t.Fatalf("clean scan: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("clean file produced violations: %v", violations)
	}

	negative := t.TempDir()
	negativeFile := `package uiapp

func build() {
	ui.Text("保存文件")
	ui.Button("Save File")
	m.Item("打开")
	cfg := Config{Placeholder: "Search files", Label: "Settings"}
	_ = cfg
	ui.Text(i18n.T(lang, i18n.MenuFile))
	ui.Text("⌘S")
}
`
	if err := os.WriteFile(filepath.Join(negative, "hardcoded.go"), []byte(negativeFile), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err = CheckNoHardcodedUIWords(negative)
	if err != nil {
		t.Fatalf("negative scan: %v", err)
	}
	if len(violations) != 5 {
		t.Fatalf("violations = %d, want 5: %v", len(violations), violations)
	}
	found := map[string]bool{}
	for _, violation := range violations {
		found[violation.Text] = true
		if violation.File == "" || violation.Line == 0 || violation.Call == "" {
			t.Fatalf("incomplete violation: %+v", violation)
		}
	}
	for _, text := range []string{"保存文件", "Save File", "打开", "Search files", "Settings"} {
		if !found[text] {
			t.Fatalf("violation for %q missing: %v", text, violations)
		}
	}
	if found["⌘S"] {
		t.Fatal("symbol shortcut was flagged")
	}
}

func TestASTHardcodedUIWordsIdiomaticPatterns(t *testing.T) {
	dir := t.TempDir()
	source := `package uiapp

import "fmt"

func build(n int) {
	ui.Text(func() string { return "Save File" })
	ui.Text(fmt.Sprintf("%d words", n))
	dialog := MessageDialog{
		Buttons: []string{"Save", "Cancel"},
		Detail:  "Lose changes?",
	}
	_ = dialog
}
`
	if err := os.WriteFile(filepath.Join(dir, "idiomatic.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err := CheckNoHardcodedUIWords(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	want := []string{"Save File", "%d words", "Save", "Cancel", "Lose changes?"}
	if len(violations) != len(want) {
		t.Fatalf("violations = %d, want %d: %v", len(violations), len(want), violations)
	}
	found := map[string]bool{}
	for _, violation := range violations {
		found[violation.Text] = true
	}
	for _, text := range want {
		if !found[text] {
			t.Fatalf("violation for %q missing: %v", text, violations)
		}
	}
}

func TestASTHardcodedUIWordsSprintfArguments(t *testing.T) {
	dir := t.TempDir()
	source := `package uiapp

import "fmt"

func build(title string) {
	ui.Text(fmt.Sprintf("%s: %s", title, "Unsaved changes"))
}
`
	if err := os.WriteFile(filepath.Join(dir, "sprintf.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err := CheckNoHardcodedUIWords(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	want := []string{"%s: %s", "Unsaved changes"}
	if len(violations) != len(want) {
		t.Fatalf("violations = %d, want %d: %v", len(violations), len(want), violations)
	}
	found := map[string]bool{}
	for _, violation := range violations {
		found[violation.Text] = true
	}
	for _, text := range want {
		if !found[text] {
			t.Fatalf("violation for %q missing: %v", text, violations)
		}
	}
}

func TestASTHardcodedUIWordsNestedClosureNotOuter(t *testing.T) {
	dir := t.TempDir()
	source := `package uiapp

import "github.com/KurobaRemu/Runa/internal/i18n"

func build(lang i18n.Lang) {
	ui.Text(func() string {
		helper := func() string { return "Inner helper label" }
		_ = helper
		return i18n.T(lang, i18n.MenuFile)
	})
}
`
	if err := os.WriteFile(filepath.Join(dir, "nested.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err := CheckNoHardcodedUIWords(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("nested helper closure was misattributed to outer UI closure: %v", violations)
	}
}
