package export

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KurobaRemu/Runa/internal/theme"
)

func TestRenderHTMLFullDialect(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pixel.png"), pngBytes.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "# 标题\n\n[TOC]\n\n## Intro\n\n**bold** *em* ~~del~~ `code` ==hl== ~sub~ ^sup^ :smile: [link](https://example.com) ![pixel](pixel.png)\n\n" +
		"> [!WARNING]\n> careful\n\n- [x] done\n- [ ] todo\n\n1. one\n2. two\n\n" +
		"| Left | Right |\n|:-----|------:|\n| a | b |\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n```mermaid\ngraph TD; A-->B\n```\n\n" +
		"$$x^2$$\n\nInline $a+b$.\n\n" +
		"raw <b>safe</b><script>alert(1)</script><img src=\"x\" onerror=\"alert(1)\">\n\n" +
		"Footnote[^n]\n\n[^n]: note body\n\n## Intro\n"
	result, err := RenderHTML(source, Options{
		Title:        "Doc",
		BaseDir:      dir,
		Theme:        theme.DefaultPair().Light,
		InlineImages: true,
		MathSVG:      func(string, bool) (string, error) { return `<svg class="math-hook"></svg>`, nil },
		MermaidSVG:   func(string) (string, error) { return `<svg class="mermaid-hook"></svg>`, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	html := result.HTML
	for _, want := range []string{
		`id="runa-export-root"`, `<h1 id="标题">`, `<h2 id="intro">`, `<h2 id="intro-1">`,
		`<mark>hl</mark>`, `<sub>sub</sub>`, `<sup>sup</sup>`, `😄`,
		`class="markdown-alert markdown-alert-warning"`, `<input type="checkbox" checked disabled>`,
		`style="text-align:right"`, `<pre><code class="language-go">`, `<svg class="mermaid-hook">`,
		`<svg class="math-hook">`, `<a href="#fn-1"`, `id="fn-1"`,
		`data:image/png;base64,`, `<b>safe</b>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML lacks %q", want)
		}
	}
	if got := strings.Count(html, `class="runa-keep-with-next"`); got < len(result.Headings) {
		t.Errorf("keep-with-next wrappers = %d, headings = %d", got, len(result.Headings))
	}
	for _, bad := range []string{"<script", "onerror="} {
		if strings.Contains(html, bad) {
			t.Errorf("rendered HTML still contains %q", bad)
		}
	}
	if !strings.Contains(html, `<nav class="runa-toc"`) {
		t.Error("TOC missing")
	}
}

func TestRenderHTMLRejectsEscapingImages(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	payload := []byte("outside image payload")
	if err := os.WriteFile(filepath.Join(outside, "outside.png"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside.png"), filepath.Join(base, "escape.png")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	result, err := RenderHTML("![alt](escape.png)\n", Options{BaseDir: base, Theme: theme.DefaultPair().Light, InlineImages: true})
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(payload)
	if strings.Contains(result.HTML, encoded) {
		t.Fatal("image outside BaseDir was embedded")
	}
}

func TestStylesSanitizesFonts(t *testing.T) {
	result, err := RenderHTML("x", Options{
		Theme:      theme.DefaultPair().Light,
		FontFamily: `"};</style><script>alert(1)</script>`,
		CodeFont:   `}; body{color:red}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(result.HTML, "</style>") != 1 || strings.Contains(result.HTML, "<script") || strings.Contains(result.HTML, "body{color:red}") {
		t.Fatalf("font values escaped the style block:\n%s", result.HTML[:600])
	}
}

func TestSafeURLSchemeHardening(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"\x01javascript:alert(1)", "#"},
		{"java\nscript:alert(1)", "#"},
		{"data:image/svg+xml,<svg onload=alert(1)>", "#"},
		{"data:text/html,<script>alert(1)</script>", "#"},
		{"data:application/xhtml+xml,<html></html>", "#"},
		{"data:image/png;base64,aGVsbG8=", "data:image/png;base64,aGVsbG8="},
	} {
		if got := safeURL(tc.in); got != tc.want {
			t.Errorf("safeURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeHTMLUnicodeBeforeDroppedTag(t *testing.T) {
	got := sanitizeHTML("<p>İ</p><SCRIPT>alert(1)</SCRIPT><b>ok</b>")
	if strings.Contains(got, "alert(1)") || !strings.Contains(got, "<b>ok</b>") {
		t.Fatalf("sanitized HTML = %q", got)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.html")
	if err := WriteFileAtomic(path, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("wrote %q", data)
	}
}
