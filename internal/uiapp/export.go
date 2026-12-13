package uiapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/KurobaRemu/Runa/internal/export"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo"
)

const (
	exportTimeout    = 20 * time.Second
	exportWidth      = 900
	exportHeight     = 1200
	defaultPDFMargin = 0.4
)

type exportService struct {
	save  func(title i18n.Key, def, ext string) (string, error)
	html  func(source, baseDir, title, outPath string) error
	pdf   func(html string, headings []export.Heading, paper settings.PDFPaperSize, margin float64, outPath string) error
	pdfMu sync.Mutex
}

func newExportService(a *App) *exportService {
	s := &exportService{}
	s.save = a.saveExportPath
	s.html = a.writeHTMLExport
	s.pdf = func(html string, headings []export.Heading, paper settings.PDFPaperSize, margin float64, outPath string) error {
		return ExportPDFOffscreen(html, headings, paper, outPath, margin)
	}
	return s
}

func (a *App) exportHTML() {
	key := a.ctrl.ActiveKey()
	md := a.ctrl.Document(key)
	if md == nil { return }
	stem := exportStem(md, a.ctrl.Language())
	path, err := a.exports.save(i18n.DialogExportHTML, stem+".html", "html")
	if err != nil || path == "" { return }
	a.ctrl.setNotice(i18n.StatusExporting)
	err = a.exports.html(md.Doc.Source(), exportBaseDir(md), stem, path)
	if err != nil {
		a.ctrl.setNotice(i18n.StatusExportFailed)
		return
	}
	a.ctrl.setNotice(i18n.StatusExportSucceeded)
}

func (a *App) exportPDF() {
	key := a.ctrl.ActiveKey()
	md := a.ctrl.Document(key)
	if md == nil { return }
	if !a.exports.pdfMu.TryLock() {
		a.ctrl.setNotice(i18n.StatusExportBusy)
		return
	}
	stem := exportStem(md, a.ctrl.Language())
	path, err := a.exports.save(i18n.DialogExportPDF, stem+".pdf", "pdf")
	if err != nil || path == "" {
		a.exports.pdfMu.Unlock()
		return
	}
	a.ctrl.setNotice(i18n.StatusExporting)
	source, opts := md.Doc.Source(), a.exportOptions(exportBaseDir(md), stem, true)
	paper := a.ctrl.Config().PDFPaperSize
	margin := a.pdfMarginInches()
	go func() {
		defer a.exports.pdfMu.Unlock()
		result, err := export.RenderHTML(source, opts)
		if err == nil { err = a.exports.pdf(result.HTML, result.Headings, paper, margin, path) }
		notice := i18n.StatusExportSucceeded
		if err != nil { notice = i18n.StatusExportFailed }
		a.updateFor(key, func() { a.ctrl.setNotice(notice) })
	}()
}

func exportBaseDir(md *shell.ManagedDoc) string {
	if md.BaseDir != "" { return md.BaseDir }
	if md.Path != "" { return filepath.Dir(md.Path) }
	return ""
}

func exportStem(md *shell.ManagedDoc, lang i18n.Lang) string {
	if md == nil || md.Draft() || md.Path == "" { return i18n.T(lang, i18n.DialogUntitled) }
	base := filepath.Base(md.Path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (a *App) exportOptions(baseDir, title string, printMode bool) export.Options {
	typ := a.ctrl.Typography()
	if typ.FontSize <= 0 { typ = theme.DefaultTypography() }
	return export.Options{
		Title:           title,
		BaseDir:         baseDir,
		Theme:           a.theme,
		FontFamily:      typ.FontFamily,
		CodeFont:        typ.CodeFont,
		FontSize:        float64(typ.FontSize),
		LineHeight:      float64(typ.LineHeight),
		MaxContentWidth: float64(typ.MaxContentWidth),
		InlineImages:    true,
		PrintMode:       printMode,
	}
}

func (a *App) writeHTMLExport(source, baseDir, title, outPath string) error {
	result, err := export.RenderHTML(source, a.exportOptions(baseDir, title, false))
	if err != nil { return err }
	return export.WriteFileAtomic(outPath, []byte(result.HTML))
}

func (a *App) saveExportPath(title i18n.Key, def, ext string) (string, error) {
	lang := a.ctrl.Language()
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.parent(),
		Title:       i18n.T(lang, title),
		DefaultPath: def,
		Filters:     []mygo.FileFilter{{Name: i18n.T(lang, title), Extensions: []string{ext}}},
	})
	if err != nil || path == "" { return path, err }
	if filepath.Ext(path) == "" { path += "." + ext }
	return path, nil
}

// ExportHTML renders source as a self-contained HTML file.
func ExportHTML(source, baseDir, title, outPath string) error {
	typ := theme.DefaultTypography()
	result, err := export.RenderHTML(source, export.Options{
		Title:           title,
		BaseDir:         baseDir,
		Theme:           theme.DefaultPair().Light,
		FontFamily:      typ.FontFamily,
		CodeFont:        typ.CodeFont,
		FontSize:        float64(typ.FontSize),
		LineHeight:      float64(typ.LineHeight),
		MaxContentWidth: float64(typ.MaxContentWidth),
		InlineImages:    true,
	})
	if err != nil { return err }
	return export.WriteFileAtomic(outPath, []byte(result.HTML))
}

// ExportPDFOffscreen prints html from a hidden WKWebView, measures heading
// positions, injects bookmarks, and writes the PDF atomically.
func ExportPDFOffscreen(html string, headings []export.Heading, paper settings.PDFPaperSize, outPath string, margins ...float64) error {
	margin := defaultPDFMargin
	if len(margins) > 0 && margins[0] > 0 {
		margin = margins[0]
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Hidden:          true,
		Width:           exportWidth,
		Height:          exportHeight,
		UseContentSize:  true,
		BackgroundColor: export.PrintBackdropHex,
		Page:            mygo.PageOptions{ZoomFactor: 1},
	})
	if win == nil || win.Page() == nil { return errors.New("uiapp: could not create PDF window") }
	defer win.Close()
	var canceled atomic.Bool
	done := make(chan error, 1)
	go func() { done <- exportPDFInWindow(win, html, headings, paper, margin, outPath, &canceled) }()
	select {
	case err := <-done:
		return err
	case <-time.After(exportTimeout):
		canceled.Store(true)
		return errors.New("uiapp: PDF export timed out")
	}
}

func exportPDFInWindow(win *mygo.Window, html string, headings []export.Heading, paper settings.PDFPaperSize,
	margin float64, outPath string, canceled *atomic.Bool) error {
	page := win.Page()
	page.LoadHTML(html, "")
	deadline := time.Now().Add(exportTimeout)
	if err := waitForRoot(page, deadline); err != nil { return err }
	size := paperSize(paper)
	contentW := (size.Width - 2*margin) * 96
	contentH := (size.Height - 2*margin) * 96
	if contentW <= 0 || contentH <= 0 { return errors.New("uiapp: invalid PDF paper size") }
	ids := make([]string, len(headings))
	for i := range headings { ids[i] = headings[i].ID }
	idsJSON, _ := json.Marshal(ids)
	script := fmt.Sprintf(`(()=>{const ids=%s;const root=document.getElementById("runa-export-root");if(!root)return "";
document.documentElement.style.width="%.2fpx";document.body.style.width="%.2fpx";root.style.width="%.2fpx";
return JSON.stringify(ids.map(id=>{const e=document.getElementById(id);if(!e)return null;const r=e.getBoundingClientRect();return [r.top+window.scrollY,r.height];}));})()`, idsJSON, contentW, contentW, contentW)
	raw, err := page.Eval(script)
	if err != nil { return err }
	positions, err := decodePositions(raw)
	if err != nil { return err }
	items := make([]export.OutlineItem, 0, len(headings))
	paperH := size.Height * 72
	for i, h := range headings {
		if i >= len(positions) || positions[i] == nil { continue }
		pos := positions[i]
		y := max(0.0, pos[0])
		pageIndex := max(0, int(y/contentH))
		top := margin*72 + (y-float64(pageIndex)*contentH)*0.75
		items = append(items, export.OutlineItem{Level: h.Level, Title: h.Title, PageIndex: pageIndex, TopPt: paperH - top})
	}
	pdf, err := page.PrintToPDF(mygo.PDFOptions{
		PageSize:   size,
		Margins:    &mygo.Margins{Top: margin, Right: margin, Bottom: margin, Left: margin},
		Background: true,
	})
	if err != nil { return err }
	pdf, err = export.InjectPDFOutlines(pdf, items)
	if err != nil { return err }
	if canceled.Load() { return errors.New("uiapp: PDF export canceled") }
	return export.WriteFileAtomic(outPath, pdf)
}

func waitForRoot(page *mygo.Page, deadline time.Time) error {
	for time.Now().Before(deadline) {
		v, err := page.Eval(`document.getElementById("runa-export-root")!==null&&document.readyState==="complete"`)
		if err == nil && truthy(v) {
			time.Sleep(80 * time.Millisecond)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("uiapp: export page did not become ready")
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x == "true" || x == "1"
	}
	return false
}

func decodePositions(v any) ([]*[2]float64, error) {
	if s, ok := v.(string); ok { return parsePositions([]byte(s)) }
	data, err := json.Marshal(v)
	if err != nil { return nil, err }
	return parsePositions(data)
}

func parsePositions(data []byte) ([]*[2]float64, error) {
	var raw []any
	if err := json.Unmarshal(data, &raw); err != nil { return nil, err }
	out := make([]*[2]float64, len(raw))
	for i, item := range raw {
		arr, ok := item.([]any)
		if !ok || len(arr) < 2 { continue }
		x, ok1 := arr[0].(float64)
		y, ok2 := arr[1].(float64)
		if ok1 && ok2 { out[i] = &[2]float64{x, y} }
	}
	return out, nil
}

func paperSize(paper settings.PDFPaperSize) mygo.PageSize {
	if paper == settings.PaperLetter { return mygo.PageLetter }
	return mygo.PageA4
}
