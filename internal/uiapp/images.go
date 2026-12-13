package uiapp

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/KurobaRemu/Runa/internal/assets"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

type documentImageSource struct {
	*richtext.FileImageSource
	mu      sync.Mutex
	source  func() string
	visible []viewportSpan
}
type viewportSpan struct{ start, end int }

func newDocumentImageSource(base string, pool *richtext.AssetPool, source func() string) *documentImageSource {
	return &documentImageSource{FileImageSource: richtext.NewFileImageSourceWithPool(base, pool), source: source}
}

func (s *documentImageSource) LoadImage(req richtext.ImageRequest, invalidate func()) richtext.ImageResult {
	raw := req.URL
	req.URL = localImagePath(raw)
	if req.Priority == richtext.AssetPriorityVisible { req.Priority = s.priority(raw) }
	return s.FileImageSource.LoadImage(req, invalidate)
}
func (s *documentImageSource) MarkDrawn(req richtext.ImageRequest) {
	req.URL = localImagePath(req.URL); s.FileImageSource.MarkDrawn(req)
}
func (s *documentImageSource) TickActiveFrame(now time.Time) { s.FileImageSource.TickActiveFrame(now) }
func (s *documentImageSource) Reload() { s.FileImageSource.Reload() }
func (s *documentImageSource) SetBaseDir(dir string) bool { return s.FileImageSource.SetBaseDir(dir) }
func (s *documentImageSource) Close() error { return s.FileImageSource.Close() }
func (s *documentImageSource) SetSource(source func() string) { s.mu.Lock(); s.source = source; s.mu.Unlock() }

func (s *documentImageSource) SetViewport(viewport richtext.Viewport) {
	visible := make([]viewportSpan, 0, len(viewport.Paragraphs))
	for _, paragraph := range viewport.Paragraphs {
		if paragraph.SourceEnd > paragraph.SourceStart {
			visible = append(visible, viewportSpan{start: paragraph.SourceStart, end: paragraph.SourceEnd})
		}
	}
	s.mu.Lock(); s.visible = visible; s.mu.Unlock()
}

func (s *documentImageSource) priority(raw string) richtext.AssetPriority {
	s.mu.Lock(); source, visible := s.source, append([]viewportSpan(nil), s.visible...); s.mu.Unlock()
	if source == nil || len(visible) == 0 { return richtext.AssetPriorityVisible }
	text := source()
	for _, span := range visible {
		if span.start >= 0 && span.end <= len(text) && strings.Contains(text[span.start:span.end], raw) {
			return richtext.AssetPriorityVisible
		}
	}
	return richtext.AssetPriorityPrefetch
}

func localImagePath(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" { return raw }
	decoded, err := url.PathUnescape(raw)
	if err != nil { return raw }
	return decoded
}

type clipboardReader interface {
	Formats() []transfer.Format
	ReadFormat(transfer.Format) ([]byte, error)
}
type systemClipboard struct{}

func (systemClipboard) Formats() []transfer.Format { return mygo.Clipboard.Formats() }
func (systemClipboard) ReadFormat(format transfer.Format) ([]byte, error) { return mygo.Clipboard.ReadFormat(format) }

func (c *Controller) ImageSource(key string) *documentImageSource {
	if key == "" { return nil }
	base := c.imageBaseDir(key)
	c.mu.Lock()
	if c.closed || c.imagePool == nil { c.mu.Unlock(); return nil }
	if source := c.images[key]; source != nil {
		c.mu.Unlock(); source.SetBaseDir(base); source.SetSource(c.imageContent(key)); return source
	}
	source := newDocumentImageSource(base, c.imagePool, c.imageContent(key))
	c.images[key] = source; c.mu.Unlock()
	return source
}

func (c *Controller) imageContent(key string) func() string {
	return func() string {
		if md := c.Document(key); md != nil && md.Doc != nil { return md.Doc.Source() }
		return ""
	}
}

func (c *Controller) imageBaseDir(key string) string {
	md := c.Document(key)
	if md == nil { return "" }
	if md.Draft() || md.Path == "" {
		if dir, err := assets.DraftAssetDir(c.stateDir, key); err == nil { return dir }
		return ""
	}
	return filepath.Dir(md.Path)
}

func (c *Controller) rebindImageSource(old, newKey string) {
	if old == "" || newKey == "" || old == newKey { return }
	c.mu.Lock()
	if c.images == nil { c.mu.Unlock(); return }
	source := c.images[old]
	var previous *documentImageSource
	if source != nil {
		delete(c.images, old)
		if prev := c.images[newKey]; prev != nil && prev != source { previous = prev }
		c.images[newKey] = source
	}
	c.mu.Unlock()
	if previous != nil { _ = previous.Close() }
	if source == nil { return }
	source.SetSource(c.imageContent(newKey)); source.SetBaseDir(c.imageBaseDir(newKey)); source.Reload()
}

func (c *Controller) closeImageSources() {
	c.mu.Lock(); sources := c.images; pool := c.imagePool; c.images, c.imagePool = nil, nil; c.mu.Unlock()
	for _, source := range sources { _ = source.Close() }
	if pool != nil { _ = pool.Close() }
}

func (c *Controller) HandleImagePasteKey(docKey string, mode shell.PaneMode, key ui.Key, mods ui.Modifiers) bool {
	if key != ui.KeyV || mods != ui.Cmd { return false }
	return c.HandleImagePaste(docKey, mode)
}

// HandleImagePaste writes a clipboard holding a bare picture to disk and
// inserts its Markdown path. It returns false when the clipboard holds no
// picture or also holds text, leaving the paste to the editor.
func (c *Controller) HandleImagePaste(docKey string, mode shell.PaneMode) bool {
	c.mu.Lock(); reader := c.clipboard; c.mu.Unlock()
	if reader == nil { return false }
	formats := reader.Formats()
	if !hasFormat(formats, transfer.PNG) || clipboardHasText(formats) { return false }
	data, err := reader.ReadFormat(transfer.PNG)
	if err != nil || len(data) == 0 { c.setNotice(i18n.StatusImageSaveFailed); return true }
	return c.savePastedImage(docKey, mode, data)
}

func (h *windowHost) handleImagePaste(docKey string, mode shell.PaneMode) bool {
	return h.ctrl.HandleImagePaste(docKey, mode)
}

func clipboardHasText(formats []transfer.Format) bool {
	for _, format := range []transfer.Format{transfer.Text, transfer.HTML, transfer.RTF, transfer.Markdown, transfer.FileList, transfer.URIList, richtext.Format} {
		if hasFormat(formats, format) { return true }
	}
	return false
}
func hasFormat(formats []transfer.Format, want transfer.Format) bool {
	for _, format := range formats { if format == want { return true } }
	return false
}

func (c *Controller) savePastedImage(docKey string, mode shell.PaneMode, data []byte) bool {
	md := c.Document(docKey)
	if md == nil { return false }
	result, err := assets.SaveBytes(md.Path, docKey, c.stateDir, c.Config().ImageAssetPolicy, data, ".png", time.Now())
	if err != nil { c.recordErr(err); c.setNotice(i18n.StatusImageSaveFailed); return true }
	if err := c.insertImageMarkdown(md, mode, result.MarkdownPath); err != nil {
		c.recordErr(err); c.setNotice(i18n.StatusImageSaveFailed); return true
	}
	c.RichChanged(docKey); c.changed()
	return true
}

func (c *Controller) HandleFileDrop(paths []string) {
	if len(paths) == 0 { return }
	docKey, mode := c.activePane(); c.handleFileDrop(docKey, mode, paths)
}

func (c *Controller) handleFileDrop(docKey string, mode shell.PaneMode, paths []string) {
	md := c.Document(docKey)
	var documents []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil { c.recordErr(err); continue }
		switch {
		case info.IsDir(), dropDocument(path):
			documents = append(documents, path)
		case assets.IsImagePath(path):
			if md == nil { continue }
			result, err := assets.SaveFile(md.Path, docKey, c.stateDir, c.Config().ImageAssetPolicy, path, time.Now())
			if err != nil { c.recordErr(err); c.setNotice(i18n.StatusImageSaveFailed); continue }
			if err := c.insertImageMarkdown(md, mode, result.MarkdownPath); err != nil {
				c.recordErr(err); c.setNotice(i18n.StatusImageSaveFailed); continue
			}
			c.RichChanged(docKey)
		}
	}
	for _, path := range documents { if err := c.OpenPath(path); err != nil { c.recordErr(err) } }
	c.changed()
}

func (c *Controller) activePane() (string, shell.PaneMode) {
	tab := c.ActiveTab()
	if tab == nil { return "", shell.PaneWYSIWYG }
	leaf := tab.FocusedLeaf()
	if leaf == nil { return "", shell.PaneWYSIWYG }
	return leaf.DocKey, leaf.Mode
}

func dropDocument(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) { case ".md", ".markdown", ".mdown", ".txt": return true }
	return false
}

func (c *Controller) insertImageMarkdown(md *shell.ManagedDoc, mode shell.PaneMode, markdownPath string) error {
	if md == nil || md.Doc == nil { return shell.ErrDocNotFound }
	text := "![](" + markdownPath + ")"
	if mode == shell.PaneSource {
		session, err := c.EnsureSource(md.CanonicalKey())
		if err != nil { return err }
		if session.Buffer == nil { return errors.New("uiapp: source session has no buffer") }
		selection := session.State.Selection(); start, end := selection.Start(), selection.End()
		session.Buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
		caret := start + len(text); session.State.SetSelections(editor.Selection{Anchor: caret, Head: caret})
		return session.Sync()
	}
	selection := md.Doc.SourceSelection(); start, end := selection.Anchor.Offset, selection.Caret.Offset
	if start > end { start, end = end, start }
	if err := md.Doc.ReplaceSource(start, end, text); err != nil { return err }
	caret := start + len(text)
	point := richtext.SourcePoint{Offset: caret, Affinity: richtext.BoundaryDownstream}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
	return nil
}
