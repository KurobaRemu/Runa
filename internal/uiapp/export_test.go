package uiapp

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/export"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo"
)

func TestMain(m *testing.M) {
	if os.Getenv("RUNA_VM_PDF_TEST") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetName("Runa PDF Test")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyProhibited)
	results := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() {
			results <- m.Run()
			mygo.App.Quit()
		}()
	})
	watchdog := time.AfterFunc(35*time.Second, func() {
		fmt.Fprintln(os.Stderr, "uiapp: VM PDF test timed out after 35s")
		os.Exit(1)
	})
	if err := mygo.App.Run(); err != nil {
		watchdog.Stop()
		fmt.Fprintln(os.Stderr, "uiapp: App.Run:", err)
		os.Exit(1)
	}
	watchdog.Stop()
	select {
	case code := <-results:
		os.Exit(code)
	case <-time.After(5 * time.Second):
		fmt.Fprintln(os.Stderr, "uiapp: VM PDF test did not finish")
		os.Exit(1)
	}
}

func TestExportMenuCommands(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })
	found := map[keymap.CommandID]bool{}
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if len(item.Submenu) > 0 {
				walk(item.Submenu)
			}
			id := keymap.CommandID(item.ID)
			if id == keymap.CmdExportHTML || id == keymap.CmdExportPDF {
				found[id] = item.Click != nil
			}
		}
	}
	walk(app.buildMenu().Items())
	for _, id := range []keymap.CommandID{keymap.CmdExportHTML, keymap.CmdExportPDF} {
		if !found[id] {
			t.Fatalf("menu command %s is missing or has no handler", id)
		}
	}
}

func TestExportCommandsDispatchWithoutWindow(t *testing.T) {
	app := NewApp(testController(t), AppOptions{ForceLight: true})
	t.Cleanup(func() { app.Close() })

	htmlOut := make(chan string, 1)
	app.exports.save = func(i18n.Key, string, string) (string, error) { return filepath.Join(t.TempDir(), "out.html"), nil }
	app.exports.html = func(source, baseDir, title, outPath string) error {
		htmlOut <- source + "|" + baseDir + "|" + title + "|" + outPath
		return nil
	}
	app.command(keymap.CmdExportHTML)
	select {
	case got := <-htmlOut:
		if !strings.Contains(got, "|") || !strings.HasSuffix(got, ".html") {
			t.Fatalf("HTML export got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("HTML export was not dispatched")
	}

	pdfOut := make(chan string, 1)
	app.exports.save = func(i18n.Key, string, string) (string, error) { return filepath.Join(t.TempDir(), "out.pdf"), nil }
	app.exports.pdf = func(html string, headings []export.Heading, paper settings.PDFPaperSize, margin float64, outPath string) error {
		pdfOut <- fmt.Sprintf("%s|%s|%.2f|%s", html, papString(paper), margin, outPath)
		return nil
	}
	app.command(keymap.CmdExportPDF)
	select {
	case got := <-pdfOut:
		if !strings.Contains(got, "|A4|0.40|") || !strings.HasSuffix(got, ".pdf") {
			t.Fatalf("PDF export got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("PDF export was not dispatched")
	}
}

func TestExportHTMLStandalone(t *testing.T) {
	out := filepath.Join(t.TempDir(), "standalone.html")
	if err := ExportHTML("# 标题\n\n正文", "", "Standalone", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`id="runa-export-root"`)) || !bytes.Contains(data, []byte(`<h1 id="标题">`)) {
		t.Fatalf("standalone HTML is incomplete: %s", data[:min(200, len(data))])
	}
}

func papString(p settings.PDFPaperSize) string { return string(p) }

var pdfPageRE = regexp.MustCompile(`(?m)/Type\s*/Page\b`)

func TestExportPDFRealOffscreenVM(t *testing.T) {
	if os.Getenv("RUNA_VM_PDF_TEST") != "1" {
		t.Skip("VM-only offscreen PrintToPDF test")
	}
	source := `# 导出测试 Export

## 第一节 Section One

这是中文段落，包含 **粗体**、*斜体* 与 ` + "`code`" + `。

### 子标题 Subheading

| 列一 | Column 2 |
|:-----|---------:|
| 数据 | 42 |

` + "```go\nfmt.Println(\"hello\")\n```" + `

<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40"><rect x="2" y="2" width="116" height="36" fill="steelblue" rx="6"></rect><text x="12" y="25" fill="white">SVG</text></svg>

## 第二节 Section Two

更多中文内容，用来确保至少两页。` + strings.Repeat("\n\n段落 paragraph。", 40)
	result, err := export.RenderHTML(source, export.Options{
		Title: "Export Test", Theme: theme.DefaultPair().Light, InlineImages: true, PrintMode: true,
		FontSize: 16, LineHeight: 1.7, MaxContentWidth: 720,
	})
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "export.pdf")
	if env := os.Getenv("RUNA_VM_PDF_OUT"); env != "" {
		outPath = env
	}
	if err := ExportPDFOffscreen(result.HTML, result.Headings, settings.PaperA4, outPath); err != nil {
		t.Fatal(err)
	}
	if err := verifyVMExport(outPath); err != nil {
		t.Fatal(err)
	}
}

func verifyVMExport(outPath string) error {
	data, err := os.ReadFile(outPath)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return errString("PDF header missing")
	}
	if !bytes.Contains(data, []byte("/Outlines")) {
		return errString("PDF outlines missing")
	}
	if !bytes.Contains(data, []byte("FEFF")) || !bytes.Contains(data, []byte("5BFC")) {
		return errString("UTF-16 CJK bookmark title missing")
	}
	if got := len(pdfPageRE.FindAll(data, -1)); got < 2 {
		return errString("PDF has fewer than 2 pages")
	}
	if len(data) == 0 || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		return errString("PDF EOF missing")
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }
