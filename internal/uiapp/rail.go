package uiapp

import (
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"math"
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

func railWaveWidth(baseW, tickCenterY, pointerY, radius, maxW float32, hovering bool) float32 {
	if !hovering || radius <= 0 {
		return baseW
	}
	distance := tickCenterY - pointerY
	if distance < 0 {
		distance = -distance
	}
	if distance >= radius {
		return baseW
	}
	weight := 0.5 * (1 + float32(math.Cos(math.Pi*float64(distance/radius))))
	return max(baseW, baseW+(maxW-baseW)*weight)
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
	m := theme.DefaultMotion()
	wavePtrY := func() float32 { return h.railPtrY.Get() }
	waveMix := func() float32 { if h.railHovered.Get() { return 1 }; return 0 }
	jumpPtrY := func(float32) {}
	if !h.capture && !h.reduceMotion.Peek() {
		animPtrY := ui.AnimateTo(wavePtrY, ui.Animation{Duration: m.RailResponse})
		animMix := ui.AnimateTo(waveMix, ui.Animation{Duration: m.RailResponse})
		wavePtrY, waveMix, jumpPtrY = func() float32 { return animPtrY.Get() }, func() float32 { return animMix.Get() }, func(y float32) { animPtrY.Jump(y) }
	}
	strip := ui.Box().Label(i18n.T(h.ctrl.Language(), i18n.SidebarOutline)).Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
		style.Width(h.metrics.OutlineRailHover), style.Cursor(style.CursorPointer))
	strip.DrawOver(func(p *ui.Painter, r ui.Rect) {
		h.railH = r.H
		hover := h.railHover.Get()
		pointerY, mix := wavePtrY(), waveMix()
		for i, tick := range railTicks(headings, source, r.H, active) {
			color := h.pal.Get().TextMuted.Alpha(0.45)
			if i == hover { color = h.pal.Get().Accent } else if tick.active { color = h.pal.Get().Accent.Alpha(0.85) }
			peak := railWaveWidth(tick.width, tick.y+railTickHeight/2, pointerY,
				m.RailWaveRadius, m.RailMaxWidth, true)
			width := tick.width + (peak-tick.width)*mix
			p.Fill(ui.Rect{X: r.X + h.metrics.OutlineRailInset, Y: r.Y + tick.y,
				W: width, H: railTickHeight}, color, 1)
		}
	}).OnPointerMove(func(_, y float32) {
		if !h.railHovered.Peek() { jumpPtrY(y) }
		h.railPtrY.Set(y)
		h.railHovered.Set(true)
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
		if !in {
			h.railHovered.Set(false)
			h.railHover.Set(-1)
		}
	})
	h.railCard(win, headings)
}

func (h *windowHost) railCard(win *shell.WindowState, headings []richtext.HeadingItem) {
	m := theme.DefaultMotion()
	top := func() float32 { return h.railY.Get() }
	if !h.capture && !h.reduceMotion.Peek() {
		cardY := ui.AnimateTo(func() float32 { return h.railY.Get() }, ui.Animation{Duration: m.RailResponse})
		top = func() float32 { return cardY.Get() }
	}
	ui.Show(func() bool {
		index := h.railHover.Get()
		return index >= 0 && index < len(headings) && railBreadcrumb(headings, index) != ""
	}, func() {
		ui.Row().Style(style.Position(style.Absolute), style.Left(h.metrics.OutlineRailHover+6),
			style.Top(top), style.MinHeight(30), style.Padding(7, 10, 7, 10),
			style.Width(style.Fit), style.MaxWidth(260), style.Overflow(style.Clip),
			style.Radius(h.metrics.RadiusInner), style.Align(style.Center),
			style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
			style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationPopover) })).PassThrough(true).Children(func() {
			ui.Text(func() string {
				return railBreadcrumb(headings, h.railHover.Get())
			}).Style(style.FontSize(11.5), style.NoWrap(true),
				style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
		})
	})
}

func (h *windowHost) jumpRail(win *shell.WindowState, heading richtext.HeadingItem) {
	md := h.activeDoc(win)
	if md == nil || md.Doc == nil { return }
	h.jumpActiveDocument(md.CanonicalKey(), heading.SourceStart, heading.Paragraph, 0)
}
