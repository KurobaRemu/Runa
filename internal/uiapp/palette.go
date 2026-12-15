package uiapp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unicode"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/search"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type paletteMode int
const (
	paletteQuickOpen paletteMode = iota
	paletteHeading
	paletteCommand
	paletteSearch
)
func (m paletteMode) String() string {
	switch m {
	case paletteHeading: return "heading"
	case paletteCommand: return "command"
	case paletteSearch: return "search"
	default: return "quick_open"
	}
}
type paletteResult struct {
	title, detail string
	tag           i18n.Key
	path          string
	line          int
	shortcut      string
	command       keymap.CommandID
	heading       richtext.HeadingItem
	kind          search.MatchKind
}
type paletteState struct {
	open      *ui.Signal[bool]
	query     *ui.Signal[string]
	selected  *ui.Signal[int]
	results   *ui.Signal[[]paletteResult]
	loading   *ui.Signal[bool]
	launch    *ui.Signal[paletteMode]
	rows      []ui.Element
	files     []string
	filesRoot string
	loaded    bool
	err       bool
	total     int
	trunc     bool
	restoreFocus bool
	cancel    context.CancelFunc
	searchID  atomic.Int64
	fileID    atomic.Int64
	snapshot  paletteSnapshot
	lastPtrRow int
	lastPtrX, lastPtrY float32
	hasPtr    bool
}
type paletteSnapshot struct {
	Open      bool
	Mode      string
	Query     string
	Selected  int
	Results   []paletteResult
	Total     int
	Truncated bool
	Loading   bool
}
const paletteRenderLimit = 500
func newPaletteState() paletteState {
	return paletteState{
		open: ui.NewSignal(false), query: ui.NewSignal(""), selected: ui.NewSignal(0),
		results: ui.NewSignalFunc[[]paletteResult](nil, nil), loading: ui.NewSignal(false),
		launch: ui.NewSignal(paletteQuickOpen), restoreFocus: true,
	}
}

func (h *windowHost) openPalette(mode paletteMode) {
	h.statsOpen.Set(false)
	if h.findOpen.Peek() { h.closeFind(false) }
	if h.palette.open.Peek() { h.closePalette(false) }
	h.cancelPaletteSearch()
	h.palette.launch.Set(mode)
	h.palette.err = false
	h.palette.query.Set("")
	h.palette.selected.Set(0)
	h.palette.hasPtr, h.palette.lastPtrRow, h.palette.lastPtrX, h.palette.lastPtrY = false, 0, 0, 0
	h.palette.results.Set(nil)
	h.palette.total, h.palette.trunc = 0, false
	h.palette.restoreFocus = true
	h.palette.open.Set(true)
	h.refreshPalette(true)
	h.loadPaletteFiles(true)
	h.publishPalette()
}

// effectivePaletteMode resolves typed @ and > prefixes over the shortcut mode.
func (h *windowHost) effectivePaletteMode() paletteMode {
	q := h.palette.query.Peek()
	switch {
	case strings.HasPrefix(q, ">"): return paletteCommand
	case strings.HasPrefix(q, "@"): return paletteHeading
	default: return h.palette.launch.Peek()
	}
}
func paletteQuery(mode paletteMode, q string) string {
	switch mode {
	case paletteCommand: return strings.TrimPrefix(q, ">")
	case paletteHeading: return strings.TrimPrefix(q, "@")
	default: return q
	}
}
func (h *windowHost) onPaletteQuery() {
	if h.effectivePaletteMode() == paletteSearch {
		h.startPaletteSearch(strings.TrimSpace(h.palette.query.Peek()))
		return
	}
	h.cancelPaletteSearch()
	h.refreshPalette(true)
}
func (h *windowHost) cancelPaletteSearch() {
	h.palette.searchID.Add(1)
	if h.palette.cancel != nil { h.palette.cancel(); h.palette.cancel = nil }
	h.palette.loading.Set(false)
	h.palette.total, h.palette.trunc = 0, false
}
func (h *windowHost) refreshPalette(reset bool) {
	mode := h.effectivePaletteMode()
	q := paletteQuery(mode, h.palette.query.Peek())
	var results []paletteResult
	switch mode {
	case paletteHeading: results = h.headingPaletteResults(q)
	case paletteCommand: results = h.commandPaletteResults(q)
	case paletteSearch: return
	default: results = h.filePaletteResults(q)
	}
	if len(results) > paletteRenderLimit { results = results[:paletteRenderLimit] }
	h.palette.results.Set(results)
	if reset {
		h.palette.selected.Set(0)
	} else if selected := h.palette.selected.Peek(); selected >= len(results) {
		h.palette.selected.Set(max(0, len(results)-1))
	}
	h.publishPalette()
}
func (h *windowHost) filePaletteResults(q string) []paletteResult {
	files := append([]string(nil), h.palette.files...)
	seen := map[string]bool{}
	for _, path := range files { seen[path] = true }
	for _, path := range h.ctrl.OpenFiles() {
		if !seen[path] { seen[path], files = true, append(files, path) }
	}
	matches := search.MatchFiles(files, h.ctrl.RecentFiles(), q)
	out := make([]paletteResult, 0, len(matches))
	for _, match := range matches {
		tag := i18n.PaletteTagFile
		if match.Recent { tag = i18n.PaletteTagRecent }
		out = append(out, paletteResult{title: filepath.Base(match.Path),
			detail: filepath.Dir(h.displayPath(match.Path)), tag: tag, path: match.Path})
	}
	return out
}
func (h *windowHost) headingPaletteResults(q string) []paletteResult {
	md := h.ctrl.Document(h.ctrl.ActiveKey())
	if md == nil || md.Doc == nil { return nil }
	headings := md.Doc.Outline()
	texts := make([]string, len(headings))
	for i, heading := range headings { texts[i] = headingTitle(heading) }
	matches := search.MatchHeadings(texts, q)
	out := make([]paletteResult, 0, len(matches))
	for _, match := range matches {
		heading := headings[match.Index]
		out = append(out, paletteResult{title: match.Text, detail: strings.Repeat("#", heading.Level),
			tag: i18n.PaletteTagHeading, heading: heading})
	}
	return out
}
func (h *windowHost) commandPaletteResults(q string) []paletteResult {
	commands := keymap.Default().Search(q, string(h.ctrl.Language()))
	out := make([]paletteResult, 0, len(commands))
	for _, command := range commands {
		title := command.Title
		if h.ctrl.Language() == i18n.LangZH { title = command.TitleZH }
		out = append(out, paletteResult{title: title, detail: command.Category,
			tag: i18n.PaletteTagCommand, shortcut: command.Shortcut, command: command.ID})
	}
	return out
}
func (h *windowHost) startPaletteSearch(q string) {
	h.cancelPaletteSearch()
	id := h.palette.searchID.Load()
	h.palette.results.Set(nil)
	h.palette.err = false
	if q == "" {
		h.palette.loading.Set(false)
		h.publishPalette()
		return
	}
	tree := h.ctrl.Tree()
	if tree == nil {
		h.palette.loading.Set(false)
		h.publishPalette()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.palette.cancel = cancel
	h.palette.loading.Set(true)
	h.publishPalette()
	go func() {
		result, err := search.SearchFolder(ctx, tree.Root(), q, search.Options{})
		h.postUI(func() {
			if id != h.palette.searchID.Load() || !h.palette.open.Peek() ||
				h.effectivePaletteMode() != paletteSearch { return }
			h.palette.loading.Set(false)
			h.palette.err = err != nil && ctx.Err() == nil
			items := make([]paletteResult, 0, len(result.Items))
			for _, item := range result.Items {
				tag := i18n.PaletteTagBody
				switch item.Kind {
				case search.MatchFilename: tag = i18n.PaletteTagFilename
				case search.MatchHeading: tag = i18n.PaletteTagHeading
				}
				items = append(items, paletteResult{title: item.Text,
					detail: fmt.Sprintf("%s:%d", item.RelPath, item.Line), tag: tag,
					path: item.Path, line: item.Line, kind: item.Kind})
			}
			h.palette.results.Set(items)
			h.palette.total, h.palette.trunc = result.TotalMatches, result.Truncated
			h.palette.selected.Set(0)
			h.publishPalette()
		})
	}()
}
func (h *windowHost) loadPaletteFiles(force bool) {
	tree := h.ctrl.Tree()
	if tree == nil { return }
	root := tree.Root()
	if !force && h.palette.loaded && h.palette.filesRoot == root { return }
	if h.palette.filesRoot != root { h.palette.files = nil }; h.palette.fileID.Add(1)
	id := h.palette.fileID.Load()
	go func() {
		files, err := h.ctrl.WorkspaceFiles(context.Background())
		h.postUI(func() {
			if id != h.palette.fileID.Load() { return }
			if err == nil {
				h.palette.files, h.palette.loaded, h.palette.filesRoot = files, true, root
				if h.palette.open.Peek() && h.effectivePaletteMode() != paletteSearch {
					h.refreshPalette(false)
				}
			}
		})
	}()
}
func (h *windowHost) movePalette(delta int) {
	results := h.palette.results.Peek()
	if len(results) == 0 { return }
	h.palette.selected.Set((h.palette.selected.Peek() + delta + len(results)) % len(results))
	h.publishPalette()
	h.previewPalette()
}
func (h *windowHost) activatePalette() {
	results := h.palette.results.Peek()
	selected := h.palette.selected.Peek()
	if selected < 0 || selected >= len(results) { return }
	item, mode := results[selected], h.effectivePaletteMode()
	h.closePalette(false)
	switch mode {
	case paletteHeading:
		h.jumpToHeading(item.heading)
		h.focusActiveEditor()
	case paletteCommand:
		h.command(item.command)
		if !h.overlayOpen() { h.focusActiveEditor() }
	case paletteSearch:
		h.OpenPath(item.path)
		h.jumpToLine(item.line)
		h.focusActiveEditor()
	default:
		h.OpenPath(item.path)
		h.focusActiveEditor()
	}
}
func (h *windowHost) closePalette(focus bool) {
	if !h.palette.open.Peek() {
		if focus { h.focusActiveEditor() }
		return
	}
	h.palette.restoreFocus = focus
	h.palette.open.Set(false)
	h.onPaletteClosed()
}
func (h *windowHost) onPaletteClosed() {
	h.cancelPaletteSearch()
	h.palette.results.Set(nil)
	h.palette.loading.Set(false)
	h.palette.total, h.palette.trunc = 0, false
	h.publishPalette()
	if h.palette.restoreFocus {
		h.palette.restoreFocus = false
		h.focusActiveEditor()
	}
}
func (h *windowHost) previewPalette() {
	results := h.palette.results.Peek()
	selected := h.palette.selected.Peek()
	if len(results) == 0 || selected < 0 || selected >= len(results) { return }
	if selected < len(h.palette.rows) {
		h.palette.rows[selected].ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
	}
	if h.effectivePaletteMode() != paletteHeading { return }
	md := h.ctrl.Document(h.ctrl.ActiveKey())
	if md == nil || md.Doc == nil { return }
	md.Doc.ScrollToParagraph(results[selected].heading.Paragraph, richtext.ScrollCenter)
}
func (h *windowHost) jumpToHeading(heading richtext.HeadingItem) {
	h.jumpActiveDocument(h.ctrl.ActiveKey(), heading.SourceStart, heading.Paragraph, 0)
}
func (h *windowHost) jumpToLine(line int) {
	if line <= 0 { return }
	h.jumpActiveDocument(h.ctrl.ActiveKey(), -1, -1, line)
}
func lineOffset(source string, line int) int {
	if line <= 1 { return 0 }
	offset, current := 0, 1
	for current < line {
		next := strings.IndexByte(source[offset:], '\n')
		if next < 0 { return len(source) }
		offset += next + 1
		current++
	}
	return offset
}
func paragraphAtSource(doc *richtext.Document, offset int) int {
	m := doc.SourceMap()
	for i := 0; i < m.Len(); i++ {
		start, end, _ := m.Paragraph(i)
		if offset >= start && offset < end { return i }
	}
	return -1
}
func (h *windowHost) displayPath(path string) string {
	if tree := h.ctrl.Tree(); tree != nil {
		if rel, err := filepath.Rel(tree.Root(), path); err == nil && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) { return filepath.ToSlash(rel) }
	}
	return path
}
func (h *windowHost) paletteWidth() float32 {
	if h.effectivePaletteMode() == paletteSearch { return h.metrics.SearchModalWidth }
	return h.metrics.PaletteModalWidth
}
func (h *windowHost) palettePlaceholder() i18n.Key {
	switch h.effectivePaletteMode() {
	case paletteHeading: return i18n.PaletteHeadingPlaceholder
	case paletteCommand: return i18n.PaletteCommandPlaceholder
	case paletteSearch: return i18n.PaletteGlobalSearchPlaceholder
	default: return i18n.PaletteQuickOpenPlaceholder
	}
}

func paletteModeIcon(mode paletteMode) *ui.SVG {
	switch mode {
	case paletteHeading:
		return iconHeading
	case paletteCommand:
		return iconCommand
	case paletteSearch:
		return iconSearch
	default:
		return iconDoc
	}
}

func paletteResultIcon(mode paletteMode, result paletteResult) *ui.SVG {
	if mode == paletteSearch {
		switch result.kind {
		case search.MatchFilename:
			return iconDoc
		case search.MatchHeading:
			return iconHeading
		case search.MatchBody:
			return iconSearch
		}
	}
	switch result.tag {
	case i18n.PaletteTagHeading:
		return iconHeading
	case i18n.PaletteTagCommand:
		return iconCommand
	case i18n.PaletteTagFilename, i18n.PaletteTagBody:
		return iconSearch
	case i18n.PaletteTagFile, i18n.PaletteTagRecent:
		return iconDoc
	}
	return paletteModeIcon(mode)
}

func paletteFuzzyMatches(query, title string) []bool {
	target := []rune(title)
	matched := make([]bool, len(target))
	want := []rune(strings.TrimSpace(query))
	if len(want) == 0 || len(target) == 0 {
		return matched
	}
	at := 0
	for _, queryRune := range want {
		found := false
		for ; at < len(target); at++ {
			if unicode.ToLower(target[at]) != unicode.ToLower(queryRune) {
				continue
			}
			matched[at], at, found = true, at+1, true
			break
		}
		if !found {
			return make([]bool, len(target))
		}
	}
	return matched
}

func (h *windowHost) paletteTitle(result paletteResult, query string, selected func() bool) ui.Element {
	runes := []rune(result.title)
	matched := paletteFuzzyMatches(query, result.title)
	color := func() style.Color {
		if selected() {
			return h.pal.Get().Text
		}
		return h.pal.Get().TextSecondary
	}
	return ui.RichText(func() {
		for start := 0; start < len(runes); {
			end := start + 1
			for end < len(runes) && matched[end] == matched[start] {
				end++
			}
			part := string(runes[start:end])
			if matched[start] {
				ui.Text(part).Style(style.FontWeight(style.Semibold),
					style.TextColor(func() style.Color { return h.pal.Get().Accent }))
			} else {
				ui.Text(part).Style(style.TextColor(color))
			}
			start = end
		}
	}).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1))
}

func (h *windowHost) paletteOverlay() {
	m := theme.DefaultMotion()
	ui.Watch(h.palette.open.Get, func(open, was bool) {
		if !open && was {
			h.onPaletteClosed()
		}
	})
	ui.DialogBase(h.palette.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Align(style.Center), style.Justify(style.Start),
			style.Background(func() style.Color { return h.pal.Get().BackdropScrim }))
		panelWidth := func() float32 {
			_ = h.palette.query.Get()
			_ = h.palette.launch.Get()
			return h.paletteWidth()
		}
		panel.Style(style.Position(style.Absolute), style.Top(style.Percent(18)),
			style.Left(func() float32 {
				if h.ctx == nil {
					return 0
				}
				return max((h.ctx.Size().Get().Width-panelWidth())/2, 0)
			}), style.Shrink(0), style.Padding(1), style.Radius(h.metrics.RadiusModal),
			style.Width(panelWidth),
			style.Background(func() style.Color { return h.pal.Get().ElevatedHighlight }),
			style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationModal) }),
			style.Enter(style.Opacity(0), style.Scale(m.PaletteScale), style.Y(-m.PaletteOffsetY)),
			style.Exit(style.Opacity(0), style.Scale(m.PaletteScale), style.Y(-m.PaletteOffsetY)),
			h.animateAttr(&ui.Transition{
				Animation:    ui.Animation{Spring: theme.SettleSpring(m.PaletteOpen, m.PaletteBounce)},
				ExitDuration: m.PaletteClose, Opacity: true, Pose: true,
			}))
		panel.KeepFocus().Children(func() {
			ui.Watch(func() string { return h.palette.query.Get() }, func(string, string) { h.onPaletteQuery() })
			ui.Column().Style(style.Width(style.Fill), style.Radius(h.metrics.RadiusModal-1),
				style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
				style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
				style.Overflow(style.Clip)).Children(func() {
				h.paletteInputRow()
				h.paletteList()
				h.paletteFooter()
			})
		})
	})
}
func (h *windowHost) paletteInputRow() {
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(style.Fill), style.Height(50), style.Shrink(0), style.Align(style.Center),
		style.Gap(10), style.Padding(0, 16, 0, 16), style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle })).OnPointer(func(ui.PointerEvent) {}).Children(func() {
		ui.Dynamic(func() {
			_ = h.palette.query.Get()
			_ = h.palette.launch.Get()
			ui.Icon(paletteModeIcon(h.effectivePaletteMode())).Style(style.Width(15), style.Height(15),
				style.Shrink(0), style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		})
		input := ui.TextInput(h.palette.query).
			Placeholder(func() string {
				_ = h.palette.query.Get()
				_ = h.palette.launch.Get()
				return i18n.T(lang, h.palettePlaceholder())
			}).
			OnSubmit(h.activatePalette).
			OnTextKey(func(key ui.TextKey) bool {
				if key.Mods == ui.Ctrl {
					switch key.Key {
					case ui.KeyN, ui.KeyJ:
						h.movePalette(1)
						return true
					case ui.KeyP, ui.KeyK:
						h.movePalette(-1)
						return true
					}
				}
				switch key.Key {
				case ui.KeyUp:
					h.movePalette(-1)
					return true
				case ui.KeyDown:
					h.movePalette(1)
					return true
				}
				return false
			})
		input.Label(i18n.T(lang, i18n.PaletteQuickOpenPlaceholder)).AutoFocus()
		input.Style(style.Grow(1), style.Height(30), style.FontSize(14.5), style.Padding(0, 2, 0, 2),
			style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent),
			style.Focused(style.BorderColor(style.Transparent)), style.FocusVisible(style.BorderColor(style.Transparent)))
	})
}
func (h *windowHost) paletteList() {
	lang := h.ctrl.Language()
	ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(290), style.Shrink(0)).Children(func() {
		ui.Dynamic(func() {
			_ = h.palette.query.Get()
			_ = h.palette.launch.Get()
			query := paletteQuery(h.effectivePaletteMode(), h.palette.query.Peek())
			ui.Column().Style(style.Width(style.Fill), style.Gap(1), style.Padding(6, 0, 6, 0)).Children(func() {
				h.palette.rows = h.palette.rows[:0]
				results := h.palette.results.Get()
				if len(results) == 0 {
					message := i18n.PaletteNoResults
					if h.palette.loading.Get() {
						message = i18n.PaletteLoading
					} else if h.palette.err { message = i18n.PaletteSearchFailed }
					ui.Row().Style(style.Width(style.Fill), style.Height(48), style.Align(style.Center),
						style.Justify(style.Center)).Children(func() {
						ui.Text(i18n.T(lang, message)).Style(style.FontSize(12.5),
							style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
					})
					return
				}
				lastKind := search.MatchKind(-1)
				for i, result := range results {
					if h.effectivePaletteMode() == paletteSearch && result.kind != lastKind {
						lastKind = result.kind
						ui.Text(i18n.T(lang, paletteGroup(result.kind))).Style(style.FontSize(10.5),
							style.Padding(6, 10, 2, 10), style.FontWeight(style.Medium),
							style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
					}
					h.palette.rows = append(h.palette.rows, h.paletteRow(i, result, query))
				}
			})
		})
	})
}
func paletteGroup(kind search.MatchKind) i18n.Key {
	switch kind {
	case search.MatchFilename: return i18n.PaletteTagFilename
	case search.MatchHeading: return i18n.PaletteTagHeading
	default: return i18n.PaletteTagBody
	}
}
type paletteSelectMatchKey struct{ winID string }

func (h *windowHost) paletteRow(index int, result paletteResult, query string) ui.Element {
	m := theme.DefaultMotion()
	lang := h.ctrl.Language()
	row := ui.ButtonBase().Label(result.title).KeepFocus().OnClick(func() {
		h.palette.selected.Set(index)
		h.activatePalette()
	}).Style(style.Width(style.Fill), style.Height(36), style.Shrink(0), style.Gap(9),
		style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(0, 10, 0, 10),
		style.Radius(h.metrics.RadiusInner),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Background(style.Transparent),
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed)),
			)
		}))
	row.OnPointerMove(func(x, y float32) {
		moved := h.palette.hasPtr && (index != h.palette.lastPtrRow || x != h.palette.lastPtrX || y != h.palette.lastPtrY)
		if moved && h.palette.selected.Peek() != index {
			h.palette.selected.Set(index)
		}
		h.palette.lastPtrRow, h.palette.lastPtrX, h.palette.lastPtrY, h.palette.hasPtr = index, x, y, true
	})
	row.Children(func() {
		ui.Show(func() bool { return h.palette.selected.Get() == index }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
				style.Radius(h.metrics.RadiusInner),
				style.Background(func() style.Color { return h.pal.Get().StateSelected }),
				h.animateAttr(&ui.Transition{
					Animation: ui.Animation{Spring: theme.SettleSpring(m.MatchGlide, m.MatchBounce)},
					Match:     paletteSelectMatchKey{h.id},
				}))
		})
		ui.Icon(paletteResultIcon(h.effectivePaletteMode(), result)).Style(style.Width(14), style.Height(14),
			style.Shrink(0), style.TextColor(func() style.Color {
				if h.palette.selected.Get() == index {
					return h.pal.Get().Accent
				}
				return h.pal.Get().TextMuted
			}))
		ui.Text(i18n.T(lang, result.tag)).Style(style.FontSize(10.5), style.NoWrap(true), style.Shrink(0),
			style.Padding(1, 6, 1, 6), style.Radius(4),
			style.Background(func() style.Color { return h.pal.Get().StateHover }),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		h.paletteTitle(result, query, func() bool { return h.palette.selected.Get() == index })
		if result.detail != "" {
			ui.Text(result.detail).Style(style.FontSize(11), style.SingleLine(true), style.MaxWidth(220),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		}
		if result.shortcut != "" { renderKeycaps(h.pal, result.shortcut) }
	})
	return row
}

func renderKeycaps(pal *ui.Signal[theme.Palette], shortcut string) {
	ui.Row().Style(style.Shrink(0), style.Align(style.Center), style.Gap(3)).Children(func() {
		for _, symbol := range shortcut {
			ui.Row().Style(style.MinWidth(20), style.Height(20), style.Padding(0, 5, 0, 5), style.Radius(5),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(func() style.Color { return pal.Get().StateHover }),
				style.BorderWidth(1), style.BorderColor(func() style.Color { return pal.Get().BorderSubtle })).
				Children(func() {
					ui.Text(string(symbol)).Style(style.FontSize(11), style.NoWrap(true),
						style.TextColor(func() style.Color { return pal.Get().TextMuted }))
				})
		}
	})
}
func (h *windowHost) paletteFooter() {
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Shrink(0), style.Align(style.Center),
		style.Padding(0, 14, 0, 14), style.BorderWidth(1, 0, 0, 0),
		style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle })).Children(func() {
		ui.Text(i18n.T(lang, i18n.PaletteNavHint)).Style(style.FontSize(10.5),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		ui.Spacer()
		ui.Text(func() string {
			_ = h.palette.results.Get()
			count := h.palette.total
			if count == 0 { count = len(h.palette.results.Peek()) }
			return paletteResultsText(lang, count, h.palette.trunc)
		}).Style(style.FontSize(10.5), style.FontFeatures("tnum"),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
	})
}

func paletteResultsText(lang i18n.Lang, count int, truncated bool) string {
	var text string
	if count == 1 {
		text = i18n.T(lang, i18n.PaletteResultSingular)
	} else {
		text = fmt.Sprintf(i18n.T(lang, i18n.PaletteResultsCount), count)
	}
	if truncated {
		text += "+"
	}
	return text
}
func (h *windowHost) publishPalette() {
	snap := paletteSnapshot{Open: h.palette.open.Peek(), Mode: h.effectivePaletteMode().String(),
		Query: h.palette.query.Peek(), Selected: h.palette.selected.Peek(), Loading: h.palette.loading.Peek()}
	snap.Results = append([]paletteResult(nil), h.palette.results.Peek()...)
	snap.Total = h.palette.total
	if snap.Total == 0 { snap.Total = len(snap.Results) }
	snap.Truncated = h.palette.trunc || len(snap.Results) >= paletteRenderLimit
	h.debugMu.Lock()
	h.palette.snapshot = snap
	h.debugMu.Unlock()
}
func (h *windowHost) paletteDebug() map[string]any {
	h.debugMu.Lock()
	snap := h.palette.snapshot
	results := append([]paletteResult(nil), snap.Results...)
	h.debugMu.Unlock()
	items := make([]map[string]any, 0, len(results))
	for _, result := range results {
		items = append(items, map[string]any{"title": result.title, "detail": result.detail,
			"tag": string(result.tag), "path": result.path, "line": result.line, "kind": result.kind})
	}
	return map[string]any{"open": snap.Open, "mode": snap.Mode, "query": snap.Query,
		"selected": snap.Selected, "results": items, "total": snap.Total,
		"truncated": snap.Truncated, "loading": snap.Loading}
}
