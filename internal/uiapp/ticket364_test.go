package uiapp

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestTicket364IconCatalogUsesUnifiedSVG(t *testing.T) {
	required := []string{
		"sidebar", "right", "down", "folder", "doc", "split", "source", "plus", "close", "sun", "moon",
		"search", "command", "heading", "sliders", "chevron-up", "chevron-down", "check", "trash",
		"copy", "external", "file-plus", "folder-plus", "edit", "keyboard", "image", "typography", "palette",
	}
	for _, name := range required {
		if _, ok := iconBodies[name]; !ok {
			t.Fatalf("icon body %q is missing", name)
		}
	}
	icons := []*ui.SVG{
		iconSidebar, iconRight, iconDown, iconChevronUp, iconChevronDown, iconChevronRight,
		iconFolder, iconDoc, iconSplit, iconSource, iconPlus, iconClose, iconSun, iconMoon,
		iconSearch, iconCommand, iconHeading, iconSliders, iconCheck, iconTrash, iconCopy,
		iconExternal, iconFilePlus, iconFolderPlus, iconEdit, iconKeyboard, iconImage,
		iconTypography, iconPalette,
	}
	for _, icon := range icons {
		if icon == nil {
			t.Fatal("icon catalog contains a nil SVG")
		}
	}
	attrs := []string{
		`viewBox="0 0 16 16"`,
		`fill="none"`,
		`stroke="currentColor"`,
		`stroke-width="1.5"`,
		`stroke-linecap="round"`,
		`stroke-linejoin="round"`,
	}
	for name := range iconBodies {
		markup := iconMarkup(name)
		if !strings.HasPrefix(markup, iconSVGOpen) {
			t.Errorf("icon %s does not use the shared SVG root", name)
		}
		for _, attr := range attrs {
			if !strings.Contains(markup, attr) {
				t.Errorf("icon %s missing %s", name, attr)
			}
		}
		parsed, err := ui.ParseSVG([]byte(markup))
		if err != nil {
			t.Errorf("icon %s failed to parse: %v", name, err)
			continue
		}
		if unsupported := parsed.Unsupported(); len(unsupported) != 0 {
			t.Errorf("icon %s uses unsupported SVG features: %v", name, unsupported)
		}
	}
}

func TestTicket364DarkPaletteScrimDarkensBackdrop(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	host.ctx.Post(func() { app.toggleTheme() })
	tester.Frame()
	for i := 0; i < 80 && app.tr != nil; i++ {
		tester.Advance(10 * time.Millisecond)
	}
	if app.tr != nil || !app.theme.Dark {
		t.Fatalf("dark transition did not settle: transition=%v dark=%v", app.tr != nil, app.theme.Dark)
	}
	tester.MoveTo(ui.Point{X: 600, Y: 300})
	tester.Frame()
	sample := ui.Point{X: 850, Y: 560}
	before := ticket364Pixel(tester.Image(), 900, 640, sample)
	host.openPalette(paletteQuickOpen)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	if !host.paletteOpen.Peek() {
		t.Fatal("quick-open palette did not open")
	}
	after := ticket364Pixel(tester.Image(), 900, 640, sample)
	if after[0] > before[0] || after[1] > before[1] || after[2] > before[2] {
		t.Fatalf("dark palette scrim brightened backdrop: before=%v after=%v", before, after)
	}
	beforeSum, afterSum := int(before[0])+int(before[1])+int(before[2]), int(after[0])+int(after[1])+int(after[2])
	if afterSum+12 > beforeSum {
		t.Fatalf("dark palette scrim did not visibly darken backdrop: before=%v after=%v", before, after)
	}
	assertCleanGraph(t, tester)
}

func TestTicket364TopBarGroupHoverLightsIconFromPadding(t *testing.T) {
	_, _, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	label := i18n.T(i18n.LangEN, i18n.ToolbarSourceMode)
	rect, ok := tester.Find(label)
	if !ok {
		t.Fatalf("top-bar button %q is not rendered", label)
	}
	tester.MoveTo(ui.Point{X: 600, Y: 300})
	tester.Advance(250 * time.Millisecond)
	rest := ticket364DarkestIconLuma(tester.Image(), 900, 640, rect)

	tester.MoveTo(ui.Point{X: rect.X + 3, Y: rect.Y + rect.H/2})
	tester.Advance(250 * time.Millisecond)
	hover := ticket364DarkestIconLuma(tester.Image(), 900, 640, rect)
	if rest-hover < 20 {
		t.Fatalf("GroupHover did not brighten the icon from button padding: rest=%.1f hover=%.1f rect=%+v",
			rest, hover, rect)
	}
	assertCleanGraph(t, tester)
}

func ticket364Pixel(img *image.RGBA, width, height float32, p ui.Point) [3]uint8 {
	if img == nil || img.Bounds().Empty() {
		return [3]uint8{}
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	x := min(max(int(p.X*scaleX), img.Bounds().Min.X), img.Bounds().Max.X-1)
	y := min(max(int(p.Y*scaleY), img.Bounds().Min.Y), img.Bounds().Max.Y-1)
	at := img.RGBAAt(x, y)
	return [3]uint8{at.R, at.G, at.B}
}

func ticket364DarkestIconLuma(img *image.RGBA, width, height float32, rect ui.Rect) float64 {
	if img == nil || img.Bounds().Empty() {
		return 0
	}
	scaleX := float32(img.Bounds().Dx()) / width
	scaleY := float32(img.Bounds().Dy()) / height
	iconW := min(rect.W, float32(15))
	iconH := min(rect.H, float32(15))
	area := image.Rect(
		int((rect.X+(rect.W-iconW)/2)*scaleX),
		int((rect.Y+(rect.H-iconH)/2)*scaleY),
		int((rect.X+(rect.W+iconW)/2)*scaleX),
		int((rect.Y+(rect.H+iconH)/2)*scaleY),
	).Intersect(img.Bounds())
	best := 256.0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			at := img.RGBAAt(x, y)
			luma := 0.2126*float64(at.R) + 0.7152*float64(at.G) + 0.0722*float64(at.B)
			if luma < best {
				best = luma
			}
		}
	}
	if best == 256.0 {
		return 0
	}
	return best
}
