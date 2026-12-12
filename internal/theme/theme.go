// Package theme holds Runa's six curated themes, their mapping onto MyGo's
// ui.Theme and richtext.Theme, and the 360ms RGBA theme transition.
package theme

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// TransitionDuration is the global light/dark crossfade from the spec.
const TransitionDuration = 360 * time.Millisecond

// Palette is the Runa Design System token set. Every color is concrete; the
// tokens for chrome are the Spike 321 High-review corrections.
type Palette struct {
	Canvas             style.Color
	SidebarTint        style.Color
	Surface            style.Color
	Border             style.Color
	Text               style.Color
	TextMuted          style.Color
	Accent             style.Color
	Selection          style.Color
	Mark               style.Color
	TopBarIconRest     style.Color
	TopBarIconHover    style.Color
	ActiveTabBg        style.Color
	ActiveTabBorder    style.Color
	WordBadgeBg        style.Color
	SidebarOverlayTint style.Color
}

// Theme is one light or dark palette.
type Theme struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Dark    bool    `json:"dark"`
	Palette Palette `json:"palette"`
}

// Pair is a curated light/dark theme pair.
type Pair struct {
	Name  string
	Light Theme
	Dark  Theme
}

// Theme IDs.
const (
	IDRunaPaper       = "runa-paper"
	IDRunaInk         = "runa-ink"
	IDGitHubLight     = "github-light"
	IDGitHubDark      = "github-dark"
	IDCatppuccinLatte = "catppuccin-latte"
	IDCatppuccinMocha = "catppuccin-mocha"
)

// RunaPaperInk is the default pair.
var RunaPaperInk = Pair{
	Name: "Runa",
	Light: Theme{
		ID: IDRunaPaper, Name: "Runa Paper", Dark: false,
		Palette: Palette{
			Canvas:             style.Hex("#FCFCFA"),
			SidebarTint:        style.RGBA(0xF5, 0xF5, 0xF2, 0.40),
			Surface:            style.Hex("#F2F2EE"),
			Border:             style.Hex("#E6E6E0"),
			Text:               style.Hex("#1F2328"),
			TextMuted:          style.Hex("#7A808A"),
			Accent:             style.Hex("#3B6EF6"),
			Selection:          style.RGBA(0x3B, 0x6E, 0xF6, 0.16),
			Mark:               style.Hex("#FFF1A8"),
			TopBarIconRest:     style.RGBA(0x7A, 0x80, 0x8A, 0.40),
			TopBarIconHover:    style.RGBA(0x7A, 0x80, 0x8A, 0.90),
			ActiveTabBg:        style.Hex("#FFFFFF"),
			ActiveTabBorder:    style.Hex("#E6E6E0"),
			WordBadgeBg:        style.RGBA(0xFC, 0xFC, 0xFA, 0.86),
			SidebarOverlayTint: style.RGBA(0xF5, 0xF5, 0xF2, 0.18),
		},
	},
	Dark: Theme{
		ID: IDRunaInk, Name: "Runa Ink", Dark: true,
		Palette: Palette{
			Canvas:             style.Hex("#191A1D"),
			SidebarTint:        style.RGBA(0x1E, 0x20, 0x24, 0.45),
			Surface:            style.Hex("#23252A"),
			Border:             style.Hex("#2C2F36"),
			Text:               style.Hex("#E3E5E8"),
			TextMuted:          style.Hex("#7C828E"),
			Accent:             style.Hex("#6C9BFF"),
			Selection:          style.RGBA(0x6C, 0x9B, 0xFF, 0.24),
			Mark:               style.Hex("#66561E"),
			TopBarIconRest:     style.RGBA(0xE3, 0xE5, 0xE8, 0.48),
			TopBarIconHover:    style.RGBA(0xE3, 0xE5, 0xE8, 0.90),
			ActiveTabBg:        style.Hex("#2B2E35"),
			ActiveTabBorder:    style.RGBA(0xE3, 0xE5, 0xE8, 0.12),
			WordBadgeBg:        style.RGBA(0x19, 0x1A, 0x1D, 0.80),
			SidebarOverlayTint: style.RGBA(0x1E, 0x20, 0x24, 0.24),
		},
	},
}

// GitHub is the GitHub Light/Dark pair.
var GitHub = Pair{
	Name: "GitHub",
	Light: Theme{
		ID: IDGitHubLight, Name: "GitHub Light", Dark: false,
		Palette: Palette{
			Canvas:             style.Hex("#FFFFFF"),
			SidebarTint:        style.RGBA(0xF6, 0xF8, 0xFA, 0.40),
			Surface:            style.Hex("#F6F8FA"),
			Border:             style.Hex("#D0D7DE"),
			Text:               style.Hex("#1F2328"),
			TextMuted:          style.Hex("#656D76"),
			Accent:             style.Hex("#0969DA"),
			Selection:          style.RGBA(0x09, 0x69, 0xDA, 0.15),
			Mark:               style.Hex("#FFF8C5"),
			TopBarIconRest:     style.RGBA(0x65, 0x6D, 0x76, 0.40),
			TopBarIconHover:    style.RGBA(0x65, 0x6D, 0x76, 0.90),
			ActiveTabBg:        style.Hex("#FFFFFF"),
			ActiveTabBorder:    style.Hex("#D0D7DE"),
			WordBadgeBg:        style.RGBA(0xFF, 0xFF, 0xFF, 0.86),
			SidebarOverlayTint: style.RGBA(0xF6, 0xF8, 0xFA, 0.18),
		},
	},
	Dark: Theme{
		ID: IDGitHubDark, Name: "GitHub Dark", Dark: true,
		Palette: Palette{
			Canvas:             style.Hex("#0D1117"),
			SidebarTint:        style.RGBA(0x16, 0x1B, 0x22, 0.45),
			Surface:            style.Hex("#161B22"),
			Border:             style.Hex("#30363D"),
			Text:               style.Hex("#E6EDF3"),
			TextMuted:          style.Hex("#8D96A0"),
			Accent:             style.Hex("#2F81F7"),
			Selection:          style.RGBA(0x2F, 0x81, 0xF7, 0.24),
			Mark:               style.Hex("#5D4B1F"),
			TopBarIconRest:     style.RGBA(0xE6, 0xED, 0xF3, 0.48),
			TopBarIconHover:    style.RGBA(0xE6, 0xED, 0xF3, 0.90),
			ActiveTabBg:        style.Hex("#21262D"),
			ActiveTabBorder:    style.RGBA(0xE6, 0xED, 0xF3, 0.12),
			WordBadgeBg:        style.RGBA(0x0D, 0x11, 0x17, 0.80),
			SidebarOverlayTint: style.RGBA(0x16, 0x1B, 0x22, 0.24),
		},
	},
}

// Catppuccin is the Catppuccin Latte/Mocha pair.
var Catppuccin = Pair{
	Name: "Catppuccin",
	Light: Theme{
		ID: IDCatppuccinLatte, Name: "Catppuccin Latte", Dark: false,
		Palette: Palette{
			Canvas:             style.Hex("#EFF1F5"),
			SidebarTint:        style.RGBA(0xE6, 0xE9, 0xEF, 0.40),
			Surface:            style.Hex("#E6E9EF"),
			Border:             style.Hex("#D8DCE3"),
			Text:               style.Hex("#4C4F69"),
			TextMuted:          style.Hex("#6C6F85"),
			Accent:             style.Hex("#1E66F5"),
			Selection:          style.RGBA(0x1E, 0x66, 0xF5, 0.16),
			Mark:               style.Hex("#F2E2B3"),
			TopBarIconRest:     style.RGBA(0x6C, 0x6F, 0x85, 0.40),
			TopBarIconHover:    style.RGBA(0x6C, 0x6F, 0x85, 0.90),
			ActiveTabBg:        style.Hex("#FFFFFF"),
			ActiveTabBorder:    style.Hex("#D8DCE3"),
			WordBadgeBg:        style.RGBA(0xEF, 0xF1, 0xF5, 0.86),
			SidebarOverlayTint: style.RGBA(0xE6, 0xE9, 0xEF, 0.18),
		},
	},
	Dark: Theme{
		ID: IDCatppuccinMocha, Name: "Catppuccin Mocha", Dark: true,
		Palette: Palette{
			Canvas:             style.Hex("#1E1E2E"),
			SidebarTint:        style.RGBA(0x18, 0x18, 0x25, 0.45),
			Surface:            style.Hex("#313244"),
			Border:             style.Hex("#45475A"),
			Text:               style.Hex("#CDD6F4"),
			TextMuted:          style.Hex("#A6ADC8"),
			Accent:             style.Hex("#89B4FA"),
			Selection:          style.RGBA(0x89, 0xB4, 0xFA, 0.24),
			Mark:               style.Hex("#6B5B2A"),
			TopBarIconRest:     style.RGBA(0xCD, 0xD6, 0xF4, 0.48),
			TopBarIconHover:    style.RGBA(0xCD, 0xD6, 0xF4, 0.90),
			ActiveTabBg:        style.Hex("#313244"),
			ActiveTabBorder:    style.RGBA(0xCD, 0xD6, 0xF4, 0.12),
			WordBadgeBg:        style.RGBA(0x1E, 0x1E, 0x2E, 0.80),
			SidebarOverlayTint: style.RGBA(0x18, 0x18, 0x25, 0.24),
		},
	},
}

// Pairs returns the three curated pairs in menu order.
func Pairs() []Pair { return []Pair{RunaPaperInk, GitHub, Catppuccin} }

// Themes returns all six themes, light then dark per pair.
func Themes() []Theme {
	pairs := Pairs()
	out := make([]Theme, 0, len(pairs)*2)
	for _, pair := range pairs {
		out = append(out, pair.Light, pair.Dark)
	}
	return out
}

// ByID looks a theme up by its stable ID.
func ByID(id string) (Theme, bool) {
	for _, theme := range Themes() {
		if theme.ID == id {
			return theme, true
		}
	}
	return Theme{}, false
}

// DefaultPair returns Runa Paper/Ink.
func DefaultPair() Pair { return RunaPaperInk }

// Typography is the document typography the settings window edits.
type Typography struct {
	FontPreset      string
	FontFamily      string
	CodeFont        string
	FontSize        float32
	LineHeight      float32
	MaxContentWidth float32
}

// DefaultTypography returns the spec defaults.
func DefaultTypography() Typography {
	return Typography{
		FontPreset:      "sans",
		FontFamily:      "SF Pro Text",
		CodeFont:        "SF Mono",
		FontSize:        16,
		LineHeight:      1.70,
		MaxContentWidth: 720,
	}
}

// ToUITheme maps the palette onto a complete MyGo ui.Theme. Background stays
// transparent so WindowOptions.VibrancySidebar shows through; the editor
// paints Palette.Canvas on its own paper surface.
func (t Theme) ToUITheme() *ui.Theme {
	p := t.Palette
	accentText := style.Hex("#FFFFFF")
	if t.Dark {
		accentText = style.Hex("#0B1220")
	}
	hover := style.Hex("#FFFFFF")
	press := style.Hex("#000000")
	return &ui.Theme{
		Dark:               t.Dark,
		DisableAutoDimming: true,
		Background:         style.Transparent,
		Surface:            p.Surface,
		SurfaceHover:       MixColor(p.Surface, p.Text, 0.05),
		SurfacePressed:     MixColor(p.Surface, p.Text, 0.10),
		Border:             p.Border,
		Text:               p.Text,
		TextMuted:          p.TextMuted,
		Accent:             p.Accent,
		AccentHover:        MixColor(p.Accent, hover, 0.12),
		AccentPressed:      MixColor(p.Accent, press, 0.14),
		AccentText:         accentText,
		InactiveAccent:     p.TextMuted,
		Danger:             style.Hex("#D95C5C"),
		Warning:            style.Hex("#D9A441"),
		Success:            style.Hex("#4FAE6B"),
		Selection:          p.Selection,
		Focus:              p.Accent.Alpha(0.55),
		FocusRingWidth:     2,
		FocusRingOffset:    1,
		Scrollbar:          p.Text.Alpha(0.28),
		ScrollbarWidth:     6,
		BorderStrong:       MixColor(p.Border, p.Text, 0.35),
		Inverse:            p.Text,
		InverseText:        p.Canvas,
		Radius:             6,
		FontSize:           13,
		Font:               "",
		Spacing:            4,
		TooltipDelay:       600 * time.Millisecond,
	}
}

// ToRichtextTheme maps the palette and typography onto a complete
// richtext.Theme.
func (t Theme) ToRichtextTheme(typography Typography) *richtext.Theme {
	p := t.Palette
	highlight, current := style.RGBA(255, 200, 0, 0.30), style.RGBA(255, 140, 0, 0.45)
	if t.Dark {
		highlight, current = style.RGBA(255, 210, 60, 0.22), style.RGBA(255, 160, 40, 0.50)
	}
	codeFont := typography.CodeFont
	if codeFont == "" {
		codeFont = "SF Mono"
	}
	pad := typography.FontSize
	if pad <= 0 {
		pad = 16
	}
	th := &richtext.Theme{
		Text:                   p.Text,
		Muted:                  p.TextMuted,
		Link:                   p.Accent,
		Caret:                  p.Accent,
		Selection:              p.Selection,
		Highlight:              highlight,
		CurrentHighlight:       current,
		Mark:                   p.Mark,
		CodeFont:               codeFont,
		CodeSize:               0.90,
		Code:                   p.Text,
		CodeBackground:         p.Text.Alpha(0.07),
		CodeBlockBackground:    p.Surface,
		CodeBlockRadius:        0.35,
		CodeBlockPadding:       [2]float32{0.7, 0.5},
		BlockHeaderText:        p.TextMuted,
		BlockHeaderHover:       p.Text.Alpha(0.08),
		FirstLineIndent:        0,
		ParagraphSpacing:       0.75,
		Indent:                 1.7,
		Marker:                 p.Text,
		Checkbox:               p.Accent,
		Checkmark:              style.RGB(255, 255, 255),
		QuoteBar:               p.Border,
		QuoteText:              p.TextMuted,
		QuoteBarWidth:          3,
		CalloutNote:            style.Hex("#4A8CF7"),
		CalloutTip:             style.Hex("#2E9E5B"),
		CalloutImportant:       style.Hex("#8250DF"),
		CalloutWarning:         style.Hex("#C98A00"),
		CalloutCaution:         style.Hex("#D1242F"),
		TableBorder:            p.Border,
		TableHeaderBackground:  p.Surface,
		TableStripeBackground:  p.Text.Alpha(0.03),
		TableCellPadding:       [2]float32{0.75, 0.45},
		TableToolbarBackground: p.Text.Alpha(0.04),
		TableFade:              p.Canvas,
		Padding:                [2]float32{pad * 0.75, pad * 0.625},
	}
	for i, size := range []float32{1.85, 1.45, 1.22, 1.08, 1.00, 0.94} {
		th.Headings[i] = richtext.HeadingStyle{
			Size:   size,
			Weight: 700,
			Color:  p.Text,
			Top:    0.6,
			Bottom: 0.25,
		}
	}
	th.Headings[5].Color = p.TextMuted
	return th
}

// Transition is a 360ms RGBA crossfade between two themes.
type Transition struct {
	From         Theme
	To           Theme
	ReduceMotion bool
}

// NewTransition starts a crossfade. ReduceMotion snaps every sample to the
// target.
func NewTransition(from, to Theme, reduceMotion bool) *Transition {
	return &Transition{From: from, To: to, ReduceMotion: reduceMotion}
}

// At samples the transition at progress 0..1. The target theme's identity and
// polarity take effect at exactly t>=0.5.
func (t *Transition) At(progress float32) Theme {
	progress = clamp01(progress)
	if t.ReduceMotion {
		return t.To
	}
	palette := Palette{
		Canvas:             LerpColor(t.From.Palette.Canvas, t.To.Palette.Canvas, progress),
		SidebarTint:        LerpColor(t.From.Palette.SidebarTint, t.To.Palette.SidebarTint, progress),
		Surface:            LerpColor(t.From.Palette.Surface, t.To.Palette.Surface, progress),
		Border:             LerpColor(t.From.Palette.Border, t.To.Palette.Border, progress),
		Text:               LerpColor(t.From.Palette.Text, t.To.Palette.Text, progress),
		TextMuted:          LerpColor(t.From.Palette.TextMuted, t.To.Palette.TextMuted, progress),
		Accent:             LerpColor(t.From.Palette.Accent, t.To.Palette.Accent, progress),
		Selection:          LerpColor(t.From.Palette.Selection, t.To.Palette.Selection, progress),
		Mark:               LerpColor(t.From.Palette.Mark, t.To.Palette.Mark, progress),
		TopBarIconRest:     LerpColor(t.From.Palette.TopBarIconRest, t.To.Palette.TopBarIconRest, progress),
		TopBarIconHover:    LerpColor(t.From.Palette.TopBarIconHover, t.To.Palette.TopBarIconHover, progress),
		ActiveTabBg:        LerpColor(t.From.Palette.ActiveTabBg, t.To.Palette.ActiveTabBg, progress),
		ActiveTabBorder:    LerpColor(t.From.Palette.ActiveTabBorder, t.To.Palette.ActiveTabBorder, progress),
		WordBadgeBg:        LerpColor(t.From.Palette.WordBadgeBg, t.To.Palette.WordBadgeBg, progress),
		SidebarOverlayTint: LerpColor(t.From.Palette.SidebarOverlayTint, t.To.Palette.SidebarOverlayTint, progress),
	}
	dark := t.From.Dark
	id, name := t.From.ID, t.From.Name
	if progress >= 0.5 {
		dark = t.To.Dark
		id, name = t.To.ID, t.To.Name
	}
	return Theme{ID: id, Name: name, Dark: dark, Palette: palette}
}

// Frame samples the transition after elapsed time.
func (t *Transition) Frame(elapsed time.Duration) Theme {
	if t.ReduceMotion {
		return t.At(1)
	}
	return t.At(float32(elapsed) / float32(TransitionDuration))
}

// DarkAt reports the appearance polarity at progress. The flip is exactly at
// the 50% midpoint required by the spec, and transitions between themes with
// the same polarity never invert it.
func (t *Transition) DarkAt(progress float32) bool {
	if t.ReduceMotion || clamp01(progress) >= 0.5 {
		return t.To.Dark
	}
	return t.From.Dark
}

// LerpColor interpolates straight sRGB and alpha, byte for byte.
func LerpColor(a, b style.Color, t float32) style.Color {
	t = clamp01(t)
	return style.RGBA(
		lerpByte(a.R, b.R, t),
		lerpByte(a.G, b.G, t),
		lerpByte(a.B, b.B, t),
		float32(lerpByte(a.A, b.A, t))/255,
	)
}

// MixColor interpolates two concrete colors.
func MixColor(a, b style.Color, t float32) style.Color { return LerpColor(a, b, t) }

func lerpByte(a, b uint8, t float32) uint8 {
	t = clamp01(t)
	return uint8(float32(a)*(1-t) + float32(b)*t + 0.5)
}

func clamp01(t float32) float32 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}
