package uiapp
import (
	"fmt"
	"strings"
	"unicode"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)
const paneHeaderHeight float32 = 26
func (h *windowHost) workspace(win *shell.WindowState, tab *shell.TabState) {
	if tab == nil || tab.Root == nil { ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)); return }
	h.split(win, tab, tab.Root)
}
func (h *windowHost) split(win *shell.WindowState, tab *shell.TabState, node *shell.SplitNode) {
	if node.IsBranch() {
		ratio := ui.NewSignal(node.Ratio * 100)
		first := func() { h.split(win, tab, node.First) }; second := func() { h.split(win, tab, node.Second) }
		if node.Axis == shell.SplitVertical {
			ui.SplitVerticalPercent(ratio, first, second).Style(style.Width(style.Fill), style.Height(style.Fill))
		} else {
			ui.SplitPercent(ratio, first, second).Style(style.Width(style.Fill), style.Height(style.Fill))
		}
		return
	}
	h.leaf(win, tab, node)
}
func (h *windowHost) leaf(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode) {
	md := h.ctrl.Document(leaf.DocKey); if md == nil { return }
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(h.canvasColor())).Children(func() {
		if len(tab.Root.PaneIDs()) > 1 { h.paneHeader(win, tab, leaf) }
		if leaf.Mode == shell.PaneSource {
			if session := md.SourceSession(); session != nil {
				_ = h.ctrl.BindSource(leaf.DocKey, func() { h.bump(h.metaRev) })
				ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					session.View().Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			}
			return
		}
		lang, typ := h.ctrl.Language(), h.ctrl.Typography()
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(typ.MaxContentWidth), style.Height(style.Fill),
				style.Padding(34, 56, 26, 56)).Children(func() {
				ed := ui.Untrack(func() ui.Element {
					return richtext.EditorBase(md.Doc, richtext.EditorOptions{
						Label: i18n.T(lang, i18n.SettingsTypography), Placeholder: i18n.T(lang, i18n.EmptyPlaceholder),
						Font: ui.Font{Size: typ.FontSize, Lang: string(lang)}, Theme: h.rt,
						Typewriter: h.typewriter.Peek(), FocusMode: h.focus.Peek(), FocusDimColor: style.LightDark(h.pair.Light.Palette.Canvas, h.pair.Dark.Palette.Canvas),
						NoScrollbar: true, Spans: h.spans,
						OnChange: func() { h.ctrl.RichChanged(leaf.DocKey) },
						OnLink: func(raw string) { _ = h.ctrl.OpenRelativeLink(raw, md.BaseDir) },
					})
				}).Style(style.Width(style.Fill), style.Height(style.Fill))
				if focused := tab.FocusedLeaf(); focused != nil && focused.PaneID == leaf.PaneID { ed.AutoFocus() }
			})
		})
	})
}
func (h *windowHost) paneHeader(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode) {
	mode := i18n.ToolbarSplitView; if leaf.Mode == shell.PaneSource { mode = i18n.ToolbarSourceMode }
	text := fmt.Sprintf("%s · %s", h.ctrl.Title(tab), i18n.T(h.ctrl.Language(), mode)); focused := tab.FocusedPaneID == leaf.PaneID
	bg := func() style.Color { if focused { return h.pal.Get().Surface }; return h.pal.Get().Canvas }
	fg := func() style.Color { if focused { return h.pal.Get().TextSecondary }; return h.pal.Get().TextMuted }
	ui.Row().Style(style.Width(style.Fill), style.Height(paneHeaderHeight), style.Shrink(0), style.Align(style.Center),
		style.Padding(0, 10, 0, 10), style.Background(bg), style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle })).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress { _ = h.ctrl.App().FocusPane(win.ID, tab.ID, leaf.PaneID); h.ctrl.Touch() }
	}).Children(func() { ui.Text(text).Style(style.FontSize(11), style.TextColor(fg), style.SingleLine(true)) })
}
func (h *windowHost) spans(_ int, ps richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	if ps.Heading != 0 || ps.CodeBlock || ps.Table { return spans }
	line := float32(1.70); if typ := h.ctrl.Typography(); typ.LineHeight > 0 { line = typ.LineHeight }
	for i := range spans { spans[i].Style = style.Of(spans[i].Style, style.LineHeight(line)) }
	return spans
}
func (h *windowHost) wordBadge(source string) {
	words, minutes := wordStats(source); text := fmt.Sprintf(i18n.T(h.ctrl.Language(), i18n.StatusWordCount), words, minutes)
	ui.Row().Style(style.Position(style.Absolute), style.Right(16), style.Bottom(10), style.Height(26),
		style.Padding(0, 10, 0, 10), style.Radius(999), style.Align(style.Center),
		style.Background(func() style.Color { return h.pal.Get().WordBadgeBg }), style.BorderWidth(1),
		style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle })).PassThrough(true).Children(func() {
		ui.Text(text).Style(style.FontSize(11.5), style.FontFeatures("tnum"),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }), style.NoWrap(true))
	})
}
func wordStats(source string) (int, int) {
	words, inWord := 0, false
	for _, r := range source {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			words, inWord = words+1, false
		case unicode.IsLetter(r), unicode.IsDigit(r):
			if !inWord { words++; inWord = true }
		default: inWord = false
		}
	}
	minutes := (words + 299) / 300; if minutes < 1 { minutes = 1 }; return words, minutes
}
func (h *windowHost) toast() {
	key := h.ctrl.Notice(); if key == "" { return }
	ui.Row().Style(style.Position(style.Absolute), style.Top(h.metrics.TitleBarHeight+8), style.Left(0), style.Right(0),
		style.Justify(style.Center)).PassThrough(true).Children(func() {
		ui.Row().Style(style.Padding(1), style.Radius(h.metrics.RadiusModal), style.Background(func() style.Color { return h.pal.Get().ElevatedHighlight })).Children(func() {
			ui.Row().Style(style.Padding(6, 12, 6, 12), style.Radius(h.metrics.RadiusModal-1), style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
				style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(func() style.Color { return h.pal.Get().Accent }), style.Shrink(0))
				ui.Text(i18n.T(h.ctrl.Language(), key)).Style(style.FontSize(12), style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }), style.NoWrap(true))
			})
		})
	})
}
func headingTitle(h richtext.HeadingItem) string { return strings.TrimSpace(h.Text) }
