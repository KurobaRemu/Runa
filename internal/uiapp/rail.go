package uiapp

import (
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"strings"
)

const (
	railTickHeight float32 = 2
	railMinStep    float32 = 4
)

type railTick struct { y, width float32; active bool }

func railWidth(level int) float32 {
	if level <= 0 { return 18 }
	if level == 1 { return 12 }
	return 8
}
func railTicks(headings []richtext.HeadingItem, source string, height float32, active int) []railTick {
	if len(headings) == 0 || height < railTickHeight {
		return nil
	}
	maxY := height - railTickHeight
	step := max(theme.DefaultMotion().RailStep, railMinStep)
	if len(headings) > 1 {
		fitted := maxY / float32(len(headings)-1)
		if fitted < step {
			step = fitted
		}
	}
	total := float32(len(headings)-1)*step + railTickHeight
	start := max((height-total)/2, 0)
	minLevel := headings[0].Level
	for _, heading := range headings[1:] {
		if heading.Level < minLevel {
			minLevel = heading.Level
		}
	}
	out := make([]railTick, 0, len(headings))
	for i, heading := range headings {
		y := min(max(start+float32(i)*step, 0), maxY)
		out = append(out, railTick{y: y, width: railWidth(heading.Level - minLevel), active: i == active})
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
	active := h.activeOutlineHeading(md, headings)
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
		style.Width(style.Fit), style.MaxWidth(260), style.Overflow(style.Clip),
		style.Radius(h.metrics.RadiusInner), style.Align(style.Center),
		style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
		style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationPopover) })).PassThrough(true).Children(func() {
		ui.Text(crumb).Style(style.FontSize(11.5), style.NoWrap(true),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
	})
}

func (h *windowHost) jumpRail(win *shell.WindowState, heading richtext.HeadingItem) {
	md := h.activeDoc(win)
	if md == nil || md.Doc == nil { return }
	h.jumpActiveDocument(md.CanonicalKey(), heading.SourceStart, heading.Paragraph, 0)
}
