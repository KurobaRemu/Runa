package uiapp

import (
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"strings"
)

const railTickHeight float32 = 2

type railTick struct { y, width float32; active bool }

func railWidth(level int) float32 {
	if level == 1 { return 18 }
	if level == 2 { return 12 }
	return 8
}
func railTicks(headings []richtext.HeadingItem, source string, height float32, active int) []railTick {
	if len(headings) == 0 || height <= 0 { return nil }
	total := strings.Count(strings.ReplaceAll(source, "\r\n", "\n"), "\n") + 1
	if total < 2 { total = 2 }
	pad := min(float32(20), max((height-railTickHeight)/2, 0))
	inner := max(height-2*pad-railTickHeight, 0)
	out := make([]railTick, 0, len(headings))
	for i, heading := range headings {
		line := strings.Count(source[:min(max(heading.SourceStart, 0), len(source))], "\n")
		y := pad + float32(line)/float32(total-1)*inner
		out = append(out, railTick{min(max(y, 0), max(height-2, 0)), railWidth(heading.Level), i == active})
	}
	return out
}
func railTickWidth(width float32, index, hover int) float32 {
	if hover < 0 { return width }
	distance := index - hover
	if distance < 0 { distance = -distance }
	switch distance {
	case 0: return max(width, 24)
	case 1: return max(width, 19)
	case 2: return max(width, 13)
	}
	return width
}
func nearestRailTick(ticks []railTick, y float32) int {
	best, distance := -1, float32(1e9)
	for i, tick := range ticks {
		d := tick.y + railTickHeight/2 - y
		if d < 0 { d = -d }
		if d < distance { best, distance = i, d }
	}
	return best
}
func railBreadcrumb(headings []richtext.HeadingItem, index int) string {
	if index < 0 || index >= len(headings) { return "" }
	title := headingTitle(headings[index])
	for i := index - 1; i >= 0; i-- {
		if headings[i].Level < headings[index].Level {
			if parent := headingTitle(headings[i]); parent != "" { return parent + " › " + title }
			break
		}
	}
	return title
}
func activeHeading(headings []richtext.HeadingItem, source string, offset int) int {
	if len(headings) == 0 { return -1 }
	line := strings.Count(source[:min(max(offset, 0), len(source))], "\n")
	active := 0
	for i, heading := range headings {
		if strings.Count(source[:min(max(heading.SourceStart, 0), len(source))], "\n") > line { break }
		active = i
	}
	return active
}
func railVisible(sidebar bool, headings int) bool { return !sidebar && headings >= 2 }

func (h *windowHost) rail(win *shell.WindowState) {
	if win == nil || win.Sidebar.Visible || !h.ctrl.Config().MarginTickRail { return }
	md := h.activeDoc(win)
	if md == nil || md.Doc == nil { return }
	headings := md.Doc.Outline()
	if !railVisible(false, len(headings)) { return }
	source := md.Doc.Source()
	active := activeHeading(headings, source, md.Doc.SourceSelection().Caret.Offset)
	strip := ui.Box().Label(i18n.T(h.ctrl.Language(), i18n.SidebarOutline)).Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
		style.Width(h.metrics.OutlineRailHover), style.Cursor(style.CursorPointer))
	strip.DrawOver(func(p *ui.Painter, r ui.Rect) {
		h.railH = r.H
		hover := h.railHover.Get()
		for i, tick := range railTicks(headings, source, r.H, active) {
			color := h.pal.Get().TextMuted.Alpha(0.45)
			if i == hover { color = h.pal.Get().Accent } else if tick.active { color = h.pal.Get().Accent.Alpha(0.85) }
			p.Fill(ui.Rect{X: h.metrics.OutlineRailInset, Y: r.Y + tick.y,
				W: railTickWidth(tick.width, i, hover), H: railTickHeight}, color, 1)
		}
	}).OnPointerMove(func(_, y float32) {
		ticks := railTicks(headings, source, h.railH, active)
		index := nearestRailTick(ticks, y)
		if index < 0 { return }
		h.railHover.Set(index)
		h.railY.Set(min(max(ticks[index].y-14, 8), max(h.railH-38, 8)))
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 { return }
		ticks := railTicks(headings, source, h.railH, active)
		if index := nearestRailTick(ticks, ev.Y); index >= 0 {
			h.jumpRail(win, headings[index])
			h.railHover.Set(-1)
		}
	}).OnHover(func(in bool) {
		if !in { h.railHover.Set(-1) }
	})
	ui.Dynamic(func() { h.railCard(win, headings) })
}

func (h *windowHost) railCard(win *shell.WindowState, headings []richtext.HeadingItem) {
	index := h.railHover.Get()
	if index < 0 || index >= len(headings) { return }
	crumb := railBreadcrumb(headings, index)
	if crumb == "" { return }
	ui.Row().Style(style.Position(style.Absolute), style.Left(h.metrics.OutlineRailHover+6),
		style.Top(h.railY.Get()), style.MinHeight(30), style.Padding(7, 10, 7, 10),
		style.Radius(h.metrics.RadiusInner), style.Align(style.Center),
		style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
		style.Shadow(func() style.BoxShadow { return style.BoxShadow{Y: 4, Blur: 14, Color: h.pal.Get().Border.Alpha(0.16)} })).PassThrough(true).Children(func() {
		ui.Text(crumb).Style(style.FontSize(11.5), style.NoWrap(true),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
	})
}

func (h *windowHost) jumpRail(win *shell.WindowState, heading richtext.HeadingItem) {
	md := h.activeDoc(win)
	if md == nil || md.Doc == nil { return }
	md.Doc.ScrollToParagraph(heading.Paragraph, richtext.ScrollNearest)
	point := richtext.SourcePoint{Offset: heading.SourceStart}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
	h.focusActiveEditor()
	h.bump(h.metaRev)
}
