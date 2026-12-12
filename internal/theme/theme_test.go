package theme

import (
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
		{"paper.Canvas", paper.Palette.Canvas, style.Hex("#FCFCFA")},
		{"paper.SidebarTint", paper.Palette.SidebarTint, style.RGBA(0xF5, 0xF5, 0xF2, 0.40)},
		{"paper.Surface", paper.Palette.Surface, style.Hex("#F2F2EE")},
		{"paper.Border", paper.Palette.Border, style.Hex("#E6E6E0")},
		{"paper.Text", paper.Palette.Text, style.Hex("#1F2328")},
		{"paper.TextMuted", paper.Palette.TextMuted, style.Hex("#7A808A")},
		{"paper.Accent", paper.Palette.Accent, style.Hex("#3B6EF6")},
		{"paper.Selection", paper.Palette.Selection, style.RGBA(0x3B, 0x6E, 0xF6, 0.16)},
		{"paper.Mark", paper.Palette.Mark, style.Hex("#FFF1A8")},
		{"ink.Canvas", ink.Palette.Canvas, style.Hex("#191A1D")},
		{"ink.SidebarTint", ink.Palette.SidebarTint, style.RGBA(0x1E, 0x20, 0x24, 0.45)},
		{"ink.Surface", ink.Palette.Surface, style.Hex("#23252A")},
		{"ink.Border", ink.Palette.Border, style.Hex("#2C2F36")},
		{"ink.Text", ink.Palette.Text, style.Hex("#E3E5E8")},
		{"ink.TextMuted", ink.Palette.TextMuted, style.Hex("#7C828E")},
		{"ink.Accent", ink.Palette.Accent, style.Hex("#6C9BFF")},
		{"ink.Selection", ink.Palette.Selection, style.RGBA(0x6C, 0x9B, 0xFF, 0.24)},
		{"ink.Mark", ink.Palette.Mark, style.Hex("#66561E")},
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
		for name, color := range map[string]style.Color{
			"TopBarIconRest":     theme.Palette.TopBarIconRest,
			"TopBarIconHover":    theme.Palette.TopBarIconHover,
			"ActiveTabBg":        theme.Palette.ActiveTabBg,
			"ActiveTabBorder":    theme.Palette.ActiveTabBorder,
			"WordBadgeBg":        theme.Palette.WordBadgeBg,
			"SidebarOverlayTint": theme.Palette.SidebarOverlayTint,
		} {
			if !color.IsSet() {
				t.Fatalf("theme %s token %s is unset", theme.ID, name)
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
	if RunaPaperInk.Dark.Palette.ActiveTabBg != style.Hex("#2B2E35") {
		t.Fatal("Ink active tab must be #2B2E35")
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
		if rt.CodeSize != 0.90 || rt.ParagraphSpacing != 0.75 || rt.Indent != 1.7 || rt.CodeBlockRadius != 0.35 {
			t.Fatalf("%s richtext metrics = %+v", theme.ID, rt)
		}
		wantSizes := []float32{1.85, 1.45, 1.22, 1.08, 1.00, 0.94}
		for i, size := range wantSizes {
			wantColor := theme.Palette.Text
			if i == 5 {
				wantColor = theme.Palette.TextMuted
			}
			if rt.Headings[i].Size != size || rt.Headings[i].Weight != 700 || rt.Headings[i].Color != wantColor {
				t.Fatalf("%s heading %d = %+v", theme.ID, i+1, rt.Headings[i])
			}
		}
		if rt.Headings[5].Color != theme.Palette.TextMuted {
			t.Fatalf("%s H6 color = %+v, want muted %+v", theme.ID, rt.Headings[5].Color, theme.Palette.TextMuted)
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
	before := transition.At(0.499)
	if before.Dark {
		t.Fatal("dark flipped before the midpoint")
	}
	half := transition.At(0.5)
	if !half.Dark {
		t.Fatal("dark did not flip at exactly 0.5")
	}
	if half.ID != IDRunaInk {
		t.Fatalf("half ID = %s, want %s", half.ID, IDRunaInk)
	}
	if half.Palette.Canvas != style.RGB(0x8B, 0x8B, 0x8C) {
		t.Fatalf("midpoint canvas = %+v, want #8B8B8C", half.Palette.Canvas)
	}
	if half.Palette.Accent != style.RGB(0x54, 0x85, 0xFB) {
		t.Fatalf("midpoint accent = %+v, want #5485FB", half.Palette.Accent)
	}
	if half.Palette.Selection != style.RGBA(0x54, 0x85, 0xFB, 0.20) {
		t.Fatalf("midpoint selection = %+v", half.Palette.Selection)
	}
	after := transition.Frame(TransitionDuration)
	if !after.Dark || after.Palette.Canvas != RunaPaperInk.Dark.Palette.Canvas {
		t.Fatalf("frame end = %+v", after)
	}
	if after.ID != IDRunaInk {
		t.Fatalf("frame end id = %s", after.ID)
	}
	if halfFrame := transition.Frame(TransitionDuration / 2); !halfFrame.Dark {
		t.Fatal("180ms frame is not the midpoint")
	}
	if clamped := transition.At(2); clamped.Palette.Canvas != RunaPaperInk.Dark.Palette.Canvas {
		t.Fatal("progress above 1 did not clamp")
	}
	if clamped := transition.At(-1); clamped.Dark || clamped.Palette.Canvas != RunaPaperInk.Light.Palette.Canvas {
		t.Fatal("progress below 0 did not clamp")
	}
	if transition.DarkAt(0.499999) || !transition.DarkAt(0.5) {
		t.Fatal("DarkAt boundary is wrong")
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
	before := darkToLight.At(0.499999)
	if !before.Dark || before.ID != IDRunaInk || before.Name != "Runa Ink" {
		t.Fatalf("dark->light before midpoint = %+v", before)
	}
	half := darkToLight.At(0.5)
	if half.Dark || half.ID != IDRunaPaper || half.Name != "Runa Paper" {
		t.Fatalf("dark->light at midpoint = %+v", half)
	}
	if !darkToLight.DarkAt(0.499999) || darkToLight.DarkAt(0.5) {
		t.Fatal("dark->light DarkAt did not follow target polarity")
	}

	lightToLight := NewTransition(RunaPaperInk.Light, GitHub.Light, false)
	if lightToLight.At(0.5).Dark || lightToLight.DarkAt(0.5) {
		t.Fatal("light->light transition inverted polarity")
	}
	if got := lightToLight.At(0.5); got.ID != IDGitHubLight || got.Name != "GitHub Light" {
		t.Fatalf("light->light midpoint identity = %+v", got)
	}

	darkToDark := NewTransition(RunaPaperInk.Dark, GitHub.Dark, false)
	if !darkToDark.At(0.5).Dark || !darkToDark.DarkAt(0.5) {
		t.Fatal("dark->dark transition lost polarity")
	}
	if got := darkToDark.At(0.5); got.ID != IDGitHubDark || got.Name != "GitHub Dark" {
		t.Fatalf("dark->dark midpoint identity = %+v", got)
	}
}
