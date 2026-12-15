package theme

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestThemePalettesExactTokens(t *testing.T) {
	paper := RunaPaperInk.Light
	ink := RunaPaperInk.Dark
	if paper.ID != IDRunaPaper || paper.Dark {
		t.Fatalf("default light = %+v", paper)
	}
	if ink.ID != IDRunaInk || !ink.Dark {
		t.Fatalf("default dark = %+v", ink)
	}
	checks := []struct {
		name string
		got  style.Color
		want style.Color
	}{
		{"paper.Canvas", paper.Palette.Canvas, style.Hex("#FAF8F4")},
		{"paper.SidebarTint", paper.Palette.SidebarTint, style.RGBA(0xF0, 0xED, 0xE6, 0.72)},
		{"paper.Surface", paper.Palette.Surface, style.Hex("#F1EFE8")},
		{"paper.Border", paper.Palette.Border, style.RGBA(0x1C, 0x1B, 0x19, 0.095)},
		{"paper.CheckboxBorder", paper.Palette.CheckboxBorder, style.RGBA(0x1C, 0x1B, 0x19, 0.28)},
		{"paper.Text", paper.Palette.Text, style.Hex("#1C1B19")},
		{"paper.TextSecondary", paper.Palette.TextSecondary, style.Hex("#585650")},
		{"paper.TextMuted", paper.Palette.TextMuted, style.Hex("#88857D")},
		{"paper.Accent", paper.Palette.Accent, style.Hex("#2D5DA1")},
		{"paper.Selection", paper.Palette.Selection, style.RGBA(0x2D, 0x5D, 0xA1, 0.15)},
		{"paper.Mark", paper.Palette.Mark, style.Hex("#F3E5B0")},
		{"paper.MarkText", paper.Palette.MarkText, style.Hex("#2B2410")},
		{"paper.StateHover", paper.Palette.StateHover, style.RGBA(0x1C, 0x1B, 0x19, 0.048)},
		{"paper.StateSelected", paper.Palette.StateSelected, style.RGBA(0x1C, 0x1B, 0x19, 0.088)},
		{"paper.TopBarIconRest", paper.Palette.TopBarIconRest, style.RGBA(0x1C, 0x1B, 0x19, 0.52)},
		{"paper.SegTrack", paper.Palette.SegTrack, style.RGBA(0x1C, 0x1B, 0x19, 0.058)},
		{"paper.SegThumb", paper.Palette.SegThumb, style.Hex("#FFFFFF")},
		{"paper.ElevatedBg", paper.Palette.ElevatedBg, style.Hex("#FCFBF8")},
		{"paper.SpellError", paper.Palette.SpellError, style.Hex("#D13B33")},
		{"ink.Canvas", ink.Palette.Canvas, style.Hex("#18191B")},
		{"ink.SidebarTint", ink.Palette.SidebarTint, style.RGBA(0x1D, 0x1F, 0x23, 0.72)},
		{"ink.Surface", ink.Palette.Surface, style.Hex("#212327")},
		{"ink.Border", ink.Palette.Border, style.RGBA(0xFF, 0xFF, 0xFF, 0.085)},
		{"ink.CheckboxBorder", ink.Palette.CheckboxBorder, style.RGBA(0xE6, 0xE3, 0xDC, 0.30)},
		{"ink.Text", ink.Palette.Text, style.Hex("#E6E3DC")},
		{"ink.TextSecondary", ink.Palette.TextSecondary, style.Hex("#A6A39B")},
		{"ink.TextMuted", ink.Palette.TextMuted, style.Hex("#76746D")},
		{"ink.Accent", ink.Palette.Accent, style.Hex("#76A4E6")},
		{"ink.Selection", ink.Palette.Selection, style.RGBA(0x76, 0xA4, 0xE6, 0.22)},
		{"ink.Mark", ink.Palette.Mark, style.RGBA(0xD6, 0xAE, 0x52, 0.22)},
		{"ink.MarkText", ink.Palette.MarkText, style.Hex("#F2E2B6")},
		{"ink.StateHover", ink.Palette.StateHover, style.RGBA(0xFF, 0xFF, 0xFF, 0.055)},
		{"ink.StateSelected", ink.Palette.StateSelected, style.RGBA(0xFF, 0xFF, 0xFF, 0.100)},
		{"ink.TopBarIconRest", ink.Palette.TopBarIconRest, style.RGBA(0xE6, 0xE3, 0xDC, 0.56)},
		{"ink.SegTrack", ink.Palette.SegTrack, style.RGBA(0xFF, 0xFF, 0xFF, 0.060)},
		{"ink.SegThumb", ink.Palette.SegThumb, style.RGBA(0xFF, 0xFF, 0xFF, 0.130)},
		{"ink.ElevatedBg", ink.Palette.ElevatedBg, style.Hex("#212328")},
		{"ink.SpellError", ink.Palette.SpellError, style.Hex("#FF6B60")},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Fatalf("%s = %+v, want %+v", check.name, check.got, check.want)
		}
	}
	themes := Themes()
	if len(themes) != 6 {
		t.Fatalf("themes = %d, want 6", len(themes))
	}
	seen := map[string]bool{}
	for _, theme := range themes {
		if seen[theme.ID] {
			t.Fatalf("duplicate theme ID %s", theme.ID)
		}
		seen[theme.ID] = true
		if !theme.Palette.Canvas.IsSet() || !theme.Palette.Text.IsSet() || !theme.Palette.Accent.IsSet() {
			t.Fatalf("theme %s has unset core tokens", theme.ID)
		}
		val := reflect.ValueOf(theme.Palette)
		typ := val.Type()
		for idx := 0; idx < val.NumField(); idx++ {
			color := val.Field(idx).Interface().(style.Color)
			if !color.IsSet() {
				t.Fatalf("theme %s token %s is unset", theme.ID, typ.Field(idx).Name)
			}
		}
	}
	for id, dark := range map[string]bool{
		IDRunaPaper: false, IDRunaInk: true,
		IDGitHubLight: false, IDGitHubDark: true,
		IDCatppuccinLatte: false, IDCatppuccinMocha: true,
	} {
		got, ok := ByID(id)
		if !ok || got.Dark != dark {
			t.Fatalf("ByID(%s) = %+v, %v", id, got, ok)
		}
	}
	if _, ok := ByID("not-a-theme"); ok {
		t.Fatal("unknown theme found")
	}
	if RunaPaperInk.Light.Palette.ActiveTabBg != style.Hex("#FFFFFF") {
		t.Fatal("Paper active tab must be white")
	}
	if RunaPaperInk.Dark.Palette.ActiveTabBg != style.Hex("#26292E") {
		t.Fatal("Ink active tab must be #26292E")
	}
}

func TestThemeMappingsAreComplete(t *testing.T) {
	for _, theme := range Themes() {
		uiTheme := theme.ToUITheme()
		if uiTheme.Dark != theme.Dark {
			t.Fatalf("%s ui dark = %v", theme.ID, uiTheme.Dark)
		}
		for name, color := range map[string]style.Color{
			"Background":  uiTheme.Background,
			"Surface":     uiTheme.Surface,
			"Border":      uiTheme.Border,
			"Text":        uiTheme.Text,
			"TextMuted":   uiTheme.TextMuted,
			"Accent":      uiTheme.Accent,
			"Selection":   uiTheme.Selection,
			"Focus":       uiTheme.Focus,
			"Danger":      uiTheme.Danger,
			"Warning":     uiTheme.Warning,
			"Success":     uiTheme.Success,
			"Inverse":     uiTheme.Inverse,
			"InverseText": uiTheme.InverseText,
		} {
			if !color.IsSet() {
				t.Fatalf("%s ui token %s is unset", theme.ID, name)
			}
		}
		if uiTheme.Radius != 6 || uiTheme.FontSize != 13 || uiTheme.Spacing != 4 {
			t.Fatalf("%s ui metrics = %+v", theme.ID, uiTheme)
		}
		if uiTheme.FocusRingWidth != 2 || uiTheme.ScrollbarWidth != 6 {
			t.Fatalf("%s focus/scroll = %v/%v", theme.ID, uiTheme.FocusRingWidth, uiTheme.ScrollbarWidth)
		}
		rt := theme.ToRichtextTheme(DefaultTypography())
		if rt.Text != theme.Palette.Text || rt.Link != theme.Palette.Accent || rt.Selection != theme.Palette.Selection {
			t.Fatalf("%s richtext core colors = %+v", theme.ID, rt)
		}
		if rt.Mark != theme.Palette.Mark || rt.TableFade != theme.Palette.Canvas {
			t.Fatalf("%s richtext mark/fade", theme.ID)
		}
		if rt.CodeSize != 0.88 ||
			rt.CodeBlockPadding != [2]float32{0.85, 0.65} ||
			rt.QuoteBarWidth != 3.5 ||
			rt.TableCellPadding != [2]float32{0.75, 0.48} ||
			rt.ParagraphSpacing != 1.0 ||
			rt.LineHeight != 1.65 ||
			rt.CodeLineHeight != 1.55 ||
			rt.BlockSpacing != 1.15 ||
			rt.ListItemSpacing != 0.30 ||
			rt.Indent != 1.7 ||
			rt.CodeBlockRadius != 0.35 {
			t.Fatalf("%s richtext metrics = %+v", theme.ID, rt)
		}
		wantHeadings := []struct {
			size, lineHeight, top, bottom float32
			weight                        int
		}{
			{1.85, 1.30, 1.10, 0.65, 400},
			{1.38, 1.28, 1.35, 0.50, 600},
			{1.18, 1.30, 1.15, 0.40, 500},
			{1.06, 1.35, 1.00, 0.30, 600},
			{1.00, 1.40, 0.85, 0.25, 600},
			{0.94, 1.40, 0.85, 0.25, 600},
		}
		for i, want := range wantHeadings {
			wantColor := theme.Palette.Text
			if i == 5 {
				wantColor = theme.Palette.TextMuted
			}
			h := rt.Headings[i]
			if h.Size != want.size || h.Weight != want.weight || h.LineHeight != want.lineHeight ||
				h.Top != want.top || h.Bottom != want.bottom || h.Color != wantColor {
				t.Fatalf("%s heading %d = %+v", theme.ID, i+1, rt.Headings[i])
			}
		}
		if rt.Headings[0].BorderBottom != theme.Palette.Border || rt.Headings[0].BorderBottomPadding != 0.35 {
			t.Fatalf("%s H1 border = %+v", theme.ID, rt.Headings[0])
		}
		for i := 1; i < len(rt.Headings); i++ {
			if rt.Headings[i].BorderBottom.IsSet() || rt.Headings[i].BorderBottomPadding != 0 {
				t.Fatalf("%s heading %d unexpectedly has a border: %+v", theme.ID, i+1, rt.Headings[i])
			}
		}
	}
}

func TestDefaultTypographyAndRichtextPassthrough(t *testing.T) {
	if SerifFontStack != "New York, Iowan Old Style, Georgia, Songti SC, PingFang SC, serif" {
		t.Fatalf("serif font stack = %q", SerifFontStack)
	}
	if SansFontStack != "SF Pro Text, PingFang SC, Hiragino Sans GB, sans-serif" {
		t.Fatalf("sans font stack = %q", SansFontStack)
	}
	typ := DefaultTypography()
	if typ.FontPreset != "serif" || typ.FontFamily != SerifFontStack || typ.CodeFont != "SF Mono" ||
		typ.FontSize != 16 || typ.LineHeight != 1.65 || typ.MaxContentWidth != 720 {
		t.Fatalf("default typography = %+v", typ)
	}
	custom := typ
	custom.LineHeight = 2.05
	rt := RunaPaperInk.Dark.ToRichtextTheme(custom)
	if rt.LineHeight != 2.05 || rt.CodeLineHeight != 1.55 || rt.BlockSpacing != 1.15 ||
		rt.ListItemSpacing != 0.30 || rt.ParagraphSpacing != 1.0 {
		t.Fatalf("richtext line metrics = %+v", rt)
	}
	if rt.CodeSize != 0.88 || rt.CodeBlockPadding != [2]float32{0.85, 0.65} ||
		rt.QuoteBarWidth != 3.5 || rt.TableCellPadding != [2]float32{0.75, 0.48} {
		t.Fatalf("richtext spacing metrics = %+v", rt)
	}
	if rt.Headings[0].BorderBottom != RunaPaperInk.Dark.Palette.Border || rt.Headings[0].BorderBottomPadding != 0.35 {
		t.Fatalf("richtext H1 border = %+v", rt.Headings[0])
	}
	for _, fallback := range []float32{0, -0.5} {
		custom.LineHeight = fallback
		if got := RunaPaperInk.Light.ToRichtextTheme(custom).LineHeight; got != 1.65 {
			t.Fatalf("line height %v fallback = %v, want 1.65", fallback, got)
		}
	}
}

func TestThemeTransitionMidpoint(t *testing.T) {
	transition := NewTransition(RunaPaperInk.Light, RunaPaperInk.Dark, false)
	from := transition.Frame(0)
	if from.Dark || from.Palette.Canvas != RunaPaperInk.Light.Palette.Canvas {
		t.Fatalf("frame 0 = %+v", from)
	}
	if from.ID != IDRunaPaper {
		t.Fatalf("frame 0 id = %s", from.ID)
	}
	half := transition.At(0.5)
	if half.ID != IDRunaInk {
		t.Fatalf("half ID = %s, want %s", half.ID, IDRunaInk)
	}
	wantMidCanvas := LerpColorOklab(RunaPaperInk.Light.Palette.Canvas, RunaPaperInk.Dark.Palette.Canvas, 0.5)
	if half.Palette.Canvas != wantMidCanvas {
		t.Fatalf("midpoint canvas = %+v, want %+v", half.Palette.Canvas, wantMidCanvas)
	}
	wantMidAccent := LerpColorOklab(RunaPaperInk.Light.Palette.Accent, RunaPaperInk.Dark.Palette.Accent, 0.5)
	if half.Palette.Accent != wantMidAccent {
		t.Fatalf("midpoint accent = %+v, want %+v", half.Palette.Accent, wantMidAccent)
	}
	wantMidSelection := LerpColorOklab(RunaPaperInk.Light.Palette.Selection, RunaPaperInk.Dark.Palette.Selection, 0.5)
	if half.Palette.Selection != wantMidSelection {
		t.Fatalf("midpoint selection = %+v, want %+v", half.Palette.Selection, wantMidSelection)
	}
	fromVal := reflect.ValueOf(RunaPaperInk.Light.Palette)
	toVal := reflect.ValueOf(RunaPaperInk.Dark.Palette)
	halfVal := reflect.ValueOf(half.Palette)
	typ := halfVal.Type()
	for idx := 0; idx < halfVal.NumField(); idx++ {
		fromCol := fromVal.Field(idx).Interface().(style.Color)
		toCol := toVal.Field(idx).Interface().(style.Color)
		gotCol := halfVal.Field(idx).Interface().(style.Color)
		wantCol := LerpColorOklab(fromCol, toCol, 0.5)
		if gotCol != wantCol {
			t.Fatalf("Transition.At(0.5) field %s = %+v, want %+v", typ.Field(idx).Name, gotCol, wantCol)
		}
	}
	after := transition.Frame(TransitionDuration)
	if !after.Dark || after.Palette.Canvas != RunaPaperInk.Dark.Palette.Canvas {
		t.Fatalf("frame end = %+v", after)
	}
	if after.ID != IDRunaInk {
		t.Fatalf("frame end id = %s", after.ID)
	}
	if halfFrame := transition.Frame(TransitionDuration / 2); halfFrame.Palette != half.Palette {
		t.Fatal("mid-duration frame did not match At(0.5)")
	}
	if clamped := transition.At(2); clamped.Palette.Canvas != RunaPaperInk.Dark.Palette.Canvas {
		t.Fatal("progress above 1 did not clamp")
	}
	if clamped := transition.At(-1); clamped.Dark || clamped.Palette.Canvas != RunaPaperInk.Light.Palette.Canvas {
		t.Fatal("progress below 0 did not clamp")
	}
	flipped := false
	for step := 1; step <= 1000; step++ {
		progress := float32(step) / 1000
		sample := transition.At(progress)
		wantDark := progress >= 1 || RelativeLuminance(sample.Palette.Canvas) < 0.184
		if step == 1000 {
			wantDark = true
		}
		if sample.Dark != wantDark || transition.DarkAt(progress) != wantDark {
			t.Fatalf("polarity at progress %.3f = %v (DarkAt %v), want %v (lum %.3f)",
				progress, sample.Dark, transition.DarkAt(progress), wantDark, RelativeLuminance(sample.Palette.Canvas))
		}
		if sample.Dark && !flipped {
			flipped = true
		}
	}
	if !flipped {
		t.Fatal("light->dark transition never crossed the 0.184 luminance threshold")
	}
}

func TestReduceMotionSnapsToTarget(t *testing.T) {
	transition := NewTransition(RunaPaperInk.Light, RunaPaperInk.Dark, true)
	if got := transition.Frame(0); got != RunaPaperInk.Dark {
		t.Fatalf("reduce-motion frame 0 = %+v, want target", got)
	}
	if got := transition.Frame(time.Millisecond); got != RunaPaperInk.Dark {
		t.Fatalf("reduce-motion 1ms = %+v, want target", got)
	}
	if got := transition.At(0.1); got != RunaPaperInk.Dark {
		t.Fatalf("reduce-motion At(0.1) = %+v, want target", got)
	}
	if got := transition.At(1); got != RunaPaperInk.Dark {
		t.Fatalf("reduce-motion At(1) = %+v, want target", got)
	}
	if !transition.DarkAt(0) {
		t.Fatal("reduce-motion light->dark DarkAt(0) = false, want target polarity")
	}
	if !transition.DarkAt(0.1) {
		t.Fatal("reduce-motion light->dark DarkAt(0.1) = false, want target polarity")
	}

	reverse := NewTransition(RunaPaperInk.Dark, RunaPaperInk.Light, true)
	if got := reverse.Frame(0); got != RunaPaperInk.Light || got.Dark {
		t.Fatalf("reduce-motion dark->light frame 0 = %+v, want light target", got)
	}
	if reverse.DarkAt(0) {
		t.Fatal("reduce-motion dark->light DarkAt(0) = true, want target polarity")
	}
	if reverse.DarkAt(0.1) {
		t.Fatal("reduce-motion dark->light DarkAt(0.1) = true, want target polarity")
	}
}

func TestThemeTransitionPolarityFollowsTargets(t *testing.T) {
	darkToLight := NewTransition(RunaPaperInk.Dark, RunaPaperInk.Light, false)
	flip := float32(-1)
	for step := 1; step <= 1000; step++ {
		progress := float32(step) / 1000
		sample := darkToLight.At(progress)
		if progress < 0.5 && (sample.ID != IDRunaInk || sample.Name != "Runa Ink") {
			t.Fatalf("dark->light before midpoint identity = %+v", sample)
		}
		if progress >= 0.5 && (sample.ID != IDRunaPaper || sample.Name != "Runa Paper") {
			t.Fatalf("dark->light after midpoint identity = %+v", sample)
		}
		wantDark := RelativeLuminance(sample.Palette.Canvas) < 0.184
		if step == 1000 {
			wantDark = false
		}
		if sample.Dark != wantDark {
			t.Fatalf("dark->light polarity at %.3f = %v, want %v (lum %.3f)",
				progress, sample.Dark, wantDark, RelativeLuminance(sample.Palette.Canvas))
		}
		if !sample.Dark && flip < 0 {
			flip = progress
		}
	}
	if flip <= 0 || flip >= 1 {
		t.Fatalf("dark->light flip point = %.3f, want an intermediate luminance crossing", flip)
	}
	before, at := darkToLight.At(0), darkToLight.At(flip)
	if !before.Dark || at.Dark {
		t.Fatal("dark->light transition did not flip across the luminance boundary")
	}
	if !darkToLight.DarkAt(0) || darkToLight.DarkAt(1) {
		t.Fatal("dark->light DarkAt endpoints changed")
	}

	lightToLight := NewTransition(RunaPaperInk.Light, GitHub.Light, false)
	for step := 0; step <= 100; step++ {
		progress := float32(step) / 100
		if lightToLight.At(progress).Dark || lightToLight.DarkAt(progress) {
			t.Fatalf("light->light transition inverted polarity at %.2f", progress)
		}
	}
	if got := lightToLight.At(0.5); got.ID != IDGitHubLight || got.Name != "GitHub Light" {
		t.Fatalf("light->light midpoint identity = %+v", got)
	}

	darkToDark := NewTransition(RunaPaperInk.Dark, GitHub.Dark, false)
	for step := 0; step <= 100; step++ {
		progress := float32(step) / 100
		if !darkToDark.At(progress).Dark || !darkToDark.DarkAt(progress) {
			t.Fatalf("dark->dark transition lost polarity at %.2f", progress)
		}
	}
	if got := darkToDark.At(0.5); got.ID != IDGitHubDark || got.Name != "GitHub Dark" {
		t.Fatalf("dark->dark midpoint identity = %+v", got)
	}
}

func TestLerpColorOklabAndLuminance(t *testing.T) {
	blue, yellow := style.Hex("#0000FF"), style.Hex("#FFFF00")
	if got := LerpColorOklab(blue, yellow, 0); got != blue {
		t.Fatalf("Oklab t=0 = %+v, want %+v", got, blue)
	}
	if got := LerpColorOklab(blue, yellow, 1); got != yellow {
		t.Fatalf("Oklab t=1 = %+v, want %+v", got, yellow)
	}
	if got := LerpColorOklab(style.RGBA(10, 20, 30, 1), style.RGBA(200, 210, 220, 0.5), 0.5); got.A != 192 {
		t.Fatalf("Oklab alpha midpoint = %d, want 192", got.A)
	}
	srgbMid := LerpColor(blue, yellow, 0.5)
	oklabMid := LerpColorOklab(blue, yellow, 0.5)
	if oklabMid == srgbMid {
		t.Fatal("Oklab midpoint unexpectedly matched sRGB")
	}
	if chroma(oklabMid) <= chroma(srgbMid) {
		t.Fatalf("Oklab blue->yellow midpoint chroma = %d, want > sRGB %d", chroma(oklabMid), chroma(srgbMid))
	}
	if RelativeLuminance(oklabMid) <= RelativeLuminance(srgbMid) {
		t.Fatalf("Oklab blue->yellow midpoint luminance = %.3f, want > sRGB %.3f",
			RelativeLuminance(oklabMid), RelativeLuminance(srgbMid))
	}

	paper, ink := style.Hex("#F7EEDC"), style.Hex("#241A12")
	warmSrgb := LerpColor(paper, ink, 0.5)
	warmOklab := LerpColorOklab(paper, ink, 0.5)
	if warmOklab == warmSrgb {
		t.Fatal("Oklab warm paper->ink midpoint unexpectedly matched sRGB")
	}
	if chroma(warmOklab) <= chroma(warmSrgb) {
		t.Fatalf("Oklab warm midpoint chroma = %d, want > sRGB %d", chroma(warmOklab), chroma(warmSrgb))
	}
	runasSrgb := LerpColor(RunaPaperInk.Light.Palette.Canvas, RunaPaperInk.Dark.Palette.Canvas, 0.5)
	runasOklab := LerpColorOklab(RunaPaperInk.Light.Palette.Canvas, RunaPaperInk.Dark.Palette.Canvas, 0.5)
	if runasSrgb == runasOklab {
		t.Fatal("Runa paper->ink Oklab midpoint matched sRGB")
	}
	if got := RelativeLuminance(style.Hex("#000000")); got != 0 {
		t.Fatalf("black luminance = %v, want 0", got)
	}
	if got := RelativeLuminance(style.Hex("#FFFFFF")); math.Abs(float64(got-1)) > 1e-6 {
		t.Fatalf("white luminance = %v, want 1", got)
	}
}

func chroma(c style.Color) int {
	high := max(c.R, max(c.G, c.B))
	low := min(c.R, min(c.G, c.B))
	return int(high - low)
}

func TestThemePolarityFlipsExactlyAtLuminanceThreshold(t *testing.T) {
	from, to := RunaPaperInk.Light, RunaPaperInk.Dark
	from.ID, to.ID = "threshold-light", "threshold-dark"
	transition := NewTransition(from, to, false)
	last := transition.At(0)
	for step := 1; step <= 2000; step++ {
		progress := float32(step) / 2000
		cur := transition.At(progress)
		if cur.Dark != last.Dark {
			beforeLum := RelativeLuminance(last.Palette.Canvas)
			afterLum := RelativeLuminance(cur.Palette.Canvas)
			if last.Dark || !cur.Dark {
				t.Fatalf("flip at %.4f went %v -> %v, want light -> dark", progress, last.Dark, cur.Dark)
			}
			if beforeLum < 0.184 || afterLum >= 0.184 {
				t.Fatalf("flip at %.4f crossed threshold incorrectly: %.4f -> %.4f", progress, beforeLum, afterLum)
			}
			return
		}
		last = cur
	}
	t.Fatal("light->dark transition never flipped polarity")
}

func srgbChannelLinear(channel uint8) float64 {
	norm := float64(channel) / 255.0
	if norm <= 0.03928 {
		return norm / 12.92
	}
	return math.Pow((norm+0.055)/1.055, 2.4)
}

func relativeLuminance(color style.Color) float64 {
	return 0.2126*srgbChannelLinear(color.R) +
		0.7152*srgbChannelLinear(color.G) +
		0.0722*srgbChannelLinear(color.B)
}

func wcagContrast(fg, bg style.Color) float64 {
	if fg.A < 255 {
		fg = CompositeOver(fg, bg)
	}
	lumA := relativeLuminance(fg)
	lumB := relativeLuminance(bg)
	if lumA < lumB {
		lumA, lumB = lumB, lumA
	}
	return (lumA + 0.05) / (lumB + 0.05)
}

func TestAllThemesWCAGContrastLadder(t *testing.T) {
	for _, current := range Themes() {
		p := current.Palette
		textRatio := wcagContrast(p.Text, p.Canvas)
		secondaryRatio := wcagContrast(p.TextSecondary, p.Canvas)
		mutedRatio := wcagContrast(p.TextMuted, p.Canvas)
		accentRatio := wcagContrast(p.Accent, p.Canvas)
		iconRestRatio := wcagContrast(p.TopBarIconRest, p.Canvas)
		iconHoverRatio := wcagContrast(p.TopBarIconHover, p.Canvas)

		if textRatio < 7.0 {
			t.Errorf("%s Text/Canvas contrast = %.2f:1, want >= 7.0:1", current.ID, textRatio)
		}
		if secondaryRatio < 4.5 {
			t.Errorf("%s TextSecondary/Canvas contrast = %.2f:1, want >= 4.5:1", current.ID, secondaryRatio)
		}
		if mutedRatio < 3.0 {
			t.Errorf("%s TextMuted/Canvas contrast = %.2f:1, want >= 3.0:1", current.ID, mutedRatio)
		}
		if !(textRatio > secondaryRatio && secondaryRatio > mutedRatio) {
			t.Errorf("%s contrast ladder broken: text=%.2f secondary=%.2f muted=%.2f",
				current.ID, textRatio, secondaryRatio, mutedRatio)
		}
		if accentRatio < 4.5 {
			t.Errorf("%s Accent/Canvas contrast = %.2f:1, want >= 4.5:1", current.ID, accentRatio)
		}
		if iconRestRatio < 3.0 {
			t.Errorf("%s TopBarIconRest/Canvas contrast = %.2f:1, want >= 3.0:1", current.ID, iconRestRatio)
		}
		if iconHoverRatio <= iconRestRatio {
			t.Errorf("%s TopBarIconHover (%.2f) must exceed TopBarIconRest (%.2f)",
				current.ID, iconHoverRatio, iconRestRatio)
		}
		if p.StateSelected.A < p.StateHover.A {
			t.Errorf("%s StateSelected alpha (%d) < StateHover alpha (%d)",
				current.ID, p.StateSelected.A, p.StateHover.A)
		}
		if p.StatePressed.A < p.StateHover.A {
			t.Errorf("%s StatePressed alpha (%d) < StateHover alpha (%d)",
				current.ID, p.StatePressed.A, p.StateHover.A)
		}
	}
}

func TestDefaultMetricsConcentricInvariants(t *testing.T) {
	metrics := DefaultMetrics()
	if metrics.RadiusControl-metrics.SegmentedPad != metrics.RadiusInner {
		t.Fatalf("concentric radius mismatch: control=%v pad=%v inner=%v",
			metrics.RadiusControl, metrics.SegmentedPad, metrics.RadiusInner)
	}
	if !(metrics.RadiusWindow > metrics.RadiusModal && metrics.RadiusModal > metrics.RadiusControl && metrics.RadiusControl > metrics.RadiusInner) {
		t.Fatalf("radius ladder not strictly descending: %+v", metrics)
	}
	if !(metrics.SidebarMinW < metrics.SidebarDefaultW && metrics.SidebarDefaultW < metrics.SidebarMaxW) {
		t.Fatalf("sidebar bounds invalid: %+v", metrics)
	}
	if !(HoverInDuration < HoverOutDuration && HoverOutDuration < PanelDuration && PanelDuration < TransitionDuration) {
		t.Fatalf("motion durations not ordered: %v %v %v %v",
			HoverInDuration, HoverOutDuration, PanelDuration, TransitionDuration)
	}
}

func TestTicket364TactileMotionBaseline(t *testing.T) {
	if got := reflect.TypeOf(MotionParams{}).NumField(); got != 40 {
		t.Fatalf("MotionParams fields = %d, want 40", got)
	}
	want := MotionParams{
		HoverIn:              90 * time.Millisecond,
		HoverOut:             200 * time.Millisecond,
		PressScale:           0.985,
		PressMaxInset:        3.0,
		PressSettle:          220 * time.Millisecond,
		Panel:                280 * time.Millisecond,
		PanelBounce:          0.08,
		SettledWidthClip:     true,
		MatchGlide:           280 * time.Millisecond,
		MatchBounce:          0.16,
		TabReorder:           260 * time.Millisecond,
		TabCloseHoverOnly:    true,
		TabHoverReveal:       150 * time.Millisecond,
		PaletteOpen:          240 * time.Millisecond,
		PaletteClose:         110 * time.Millisecond,
		PaletteBounce:        0.20,
		PaletteScale:         0.95,
		PaletteOffsetY:       9,
		BackdropOpacityLight: 0.14,
		BackdropOpacityDark:  0.42,
		PopoverOpen:          220 * time.Millisecond,
		PopoverClose:         95 * time.Millisecond,
		PopoverOffsetY:       7,
		FindSlide:            190 * time.Millisecond,
		FindShakeAmp:         5,
		ToastDuration:        2200 * time.Millisecond,
		RailStep:             10,
		RailWaveRadius:       56,
		RailMaxWidth:         22,
		RailResponse:         130 * time.Millisecond,
		ScrollSpyRatio:       0.12,
		ThemeCrossfade:       420 * time.Millisecond,
		ThemeUseOklab:        true,
		DigitRoll:            220 * time.Millisecond,
		ChevronRotate:        240 * time.Millisecond,
		SwitchSlide:          200 * time.Millisecond,
		ShadowStrength:       1.0,
		ReduceMotion:         false,
		TypingFadeChrome:     false,
		TypingQuiet:          1800 * time.Millisecond,
	}
	if got := DefaultMotion(); got != want {
		t.Fatalf("DefaultMotion() = %+v, want %+v", got, want)
	}
	if PanelDuration != 280*time.Millisecond {
		t.Fatalf("PanelDuration = %v, want 280ms", PanelDuration)
	}
	if TransitionDuration != 420*time.Millisecond {
		t.Fatalf("TransitionDuration = %v, want 420ms", TransitionDuration)
	}
}

func TestTicket364MotionHelpers(t *testing.T) {
	settle := SettleSpring(280*time.Millisecond, 0.16)
	if settle.Duration != 280*time.Millisecond || settle.Bounce != float64(float32(0.16)) {
		t.Fatalf("SettleSpring = %+v", settle)
	}
	glide := GlideSpring(280 * time.Millisecond)
	if glide.Duration != 280*time.Millisecond || glide.Bounce != 0 {
		t.Fatalf("GlideSpring = %+v", glide)
	}
	motion := DefaultMotion()
	hover := HoverTransition(motion)
	if hover == nil || hover.Animation.Duration != motion.HoverIn || hover.ExitDuration != motion.HoverOut ||
		!hover.Colors || !hover.Pose {
		t.Fatalf("HoverTransition = %+v", hover)
	}
}

func TestTicket364ClampedPressScale(t *testing.T) {
	cases := []struct {
		name                    string
		width, target, maxInset float32
		want                    float32
	}{
		{"target on small control", 200, 0.985, 3, 0.985},
		{"width clamps wide control", 600, 0.985, 3, 0.99},
		{"width clamps very wide control", 2000, 0.985, 3, 0.997},
		{"zero max inset", 200, 0.985, 0, 1},
		{"invalid width", 0, 0.985, 3, 1},
		{"negative width", -10, 0.985, 3, 1},
		{"no shrink target", 200, 1, 3, 1},
		{"over-shrink clamps at zero", 2, -0.5, 3, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClampedPressScale(tc.width, tc.target, tc.maxInset)
			if math.Abs(float64(got-tc.want)) > 1e-6 {
				t.Fatalf("ClampedPressScale(%v, %v, %v) = %v, want %v",
					tc.width, tc.target, tc.maxInset, got, tc.want)
			}
		})
	}
}

func TestTicket364ElevationTokensAndShadows(t *testing.T) {
	paper := RunaPaperInk.Light.Palette
	ink := RunaPaperInk.Dark.Palette
	exact := []struct {
		name string
		got  style.Color
		want style.Color
	}{
		{"paper.BackdropScrim", paper.BackdropScrim, style.RGBA(0x14, 0x13, 0x12, 0.14)},
		{"ink.BackdropScrim", ink.BackdropScrim, style.RGBA(0, 0, 0, 0.42)},
		{"paper.ShadowAmbient", paper.ShadowAmbient, style.RGBA(0x14, 0x13, 0x12, 0.05)},
		{"paper.ShadowKey", paper.ShadowKey, style.RGBA(0x14, 0x13, 0x12, 0.09)},
		{"ink.ShadowAmbient", ink.ShadowAmbient, style.RGBA(0, 0, 0, 0.42)},
		{"ink.ShadowKey", ink.ShadowKey, style.RGBA(0, 0, 0, 0.48)},
		{"paper.WellBg", paper.WellBg, style.Hex("#EAE7DF")},
		{"ink.WellBg", ink.WellBg, style.Hex("#121316")},
		{"paper.AccentTintBg", paper.AccentTintBg, style.RGBA(0x2D, 0x5D, 0xA1, 0.08)},
		{"paper.AccentTintHover", paper.AccentTintHover, style.RGBA(0x2D, 0x5D, 0xA1, 0.12)},
		{"paper.AccentTintBorder", paper.AccentTintBorder, style.RGBA(0x2D, 0x5D, 0xA1, 0.30)},
		{"paper.DangerTintBg", paper.DangerTintBg, style.RGBA(0xD1, 0x3B, 0x33, 0.08)},
		{"paper.DangerTintHover", paper.DangerTintHover, style.RGBA(0xD1, 0x3B, 0x33, 0.12)},
		{"paper.DangerTintBorder", paper.DangerTintBorder, style.RGBA(0xD1, 0x3B, 0x33, 0.30)},
		{"paper.SwitchKnob", paper.SwitchKnob, style.Hex("#FFFFFF")},
		{"ink.SwitchKnob", ink.SwitchKnob, style.Hex("#F0EEE9")},
	}
	for _, check := range exact {
		if check.got != check.want {
			t.Errorf("%s = %+v, want %+v", check.name, check.got, check.want)
		}
	}
	for _, current := range Themes() {
		p := current.Palette
		if p.ActivePaneAccent != p.Accent {
			t.Errorf("%s ActivePaneAccent = %+v, want Accent %+v", current.ID, p.ActivePaneAccent, p.Accent)
		}
		if p.InactivePaneOverlay.A == 0 {
			t.Errorf("%s InactivePaneOverlay has zero alpha", current.ID)
		}
		if current.Dark {
			for name, color := range map[string]style.Color{
				"BackdropScrim": p.BackdropScrim,
				"ShadowAmbient": p.ShadowAmbient,
				"ShadowKey":     p.ShadowKey,
			} {
				if color.R != 0 || color.G != 0 || color.B != 0 {
					t.Errorf("%s %s = %+v, want pure black RGB", current.ID, name, color)
				}
			}
			if p.SwitchKnob.A != 255 {
				t.Errorf("%s SwitchKnob alpha = %d, want opaque", current.ID, p.SwitchKnob.A)
			}
			if ratio := wcagContrast(p.SwitchKnob, p.Canvas); ratio < 7.0 {
				t.Errorf("%s SwitchKnob/Canvas contrast = %.2f:1, want >= 7.0:1", current.ID, ratio)
			}
		}
	}

	levels := []Elevation{ElevationControl, ElevationPopover, ElevationModal, ElevationToast}
	for _, current := range Themes() {
		p := current.Palette
		for _, level := range levels {
			shadows := p.Shadows(level)
			wantLen := 2
			if level != ElevationControl {
				wantLen = 3
			}
			if len(shadows) != wantLen {
				t.Errorf("%s elevation %d shadows = %d, want %d", current.ID, level, len(shadows), wantLen)
				continue
			}
			if shadows[0].Color != p.ShadowAmbient || shadows[1].Color != p.ShadowKey {
				t.Errorf("%s elevation %d colors = %+v, want ambient/key tokens", current.ID, level, shadows)
			}
			for _, shadow := range shadows {
				if shadow.Inset {
					continue
				}
				if current.Dark && (shadow.Color.R != 0 || shadow.Color.G != 0 || shadow.Color.B != 0) {
					t.Errorf("%s elevation %d has non-black shadow %+v", current.ID, level, shadow)
				}
				if !current.Dark && (shadow.Color.R != 0x14 || shadow.Color.G != 0x13 || shadow.Color.B != 0x12) {
					t.Errorf("%s elevation %d has non-warm shadow %+v", current.ID, level, shadow)
				}
			}
			wantAmbient := style.BoxShadow{Y: 1, Blur: 2, Color: p.ShadowAmbient}
			wantKey := style.BoxShadow{Y: 1, Blur: 3, Color: p.ShadowKey}
			switch {
			case current.Dark && level == ElevationPopover:
				wantAmbient.Blur = 3
				wantKey = style.BoxShadow{Y: 8, Blur: 24, Color: p.ShadowKey}
			case current.Dark && level == ElevationModal:
				wantAmbient.Blur = 3
				wantKey = style.BoxShadow{Y: 12, Blur: 32, Color: p.ShadowKey}
			case current.Dark && level == ElevationToast:
				wantAmbient.Blur = 3
				wantKey = style.BoxShadow{Y: 10, Blur: 28, Color: p.ShadowKey}
			case current.Dark && level == ElevationControl:
				wantAmbient.Blur = 3
				wantKey.Blur = 3
			case !current.Dark && level == ElevationPopover:
				wantKey = style.BoxShadow{Y: 6, Blur: 18, Color: p.ShadowKey}
			case !current.Dark && level == ElevationModal:
				wantKey = style.BoxShadow{Y: 10, Blur: 28, Color: p.ShadowKey}
			case !current.Dark && level == ElevationToast:
				wantKey = style.BoxShadow{Y: 8, Blur: 22, Color: p.ShadowKey}
			}
			if shadows[0] != wantAmbient {
				t.Errorf("%s elevation %d ambient = %+v, want %+v", current.ID, level, shadows[0], wantAmbient)
			}
			if shadows[1] != wantKey {
				t.Errorf("%s elevation %d key = %+v, want %+v", current.ID, level, shadows[1], wantKey)
			}
			if level != ElevationControl {
				wantInset := style.BoxShadow{Y: 1, Color: p.ElevatedHighlight, Inset: true}
				if shadows[2] != wantInset {
					t.Errorf("%s elevation %d inset = %+v, want %+v", current.ID, level, shadows[2], wantInset)
				}
			}
		}
	}
}
