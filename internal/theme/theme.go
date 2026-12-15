// Package theme holds Runa's six curated themes, their mapping onto MyGo's
// ui.Theme and richtext.Theme, and the 420ms RGBA theme transition.
package theme

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

// TransitionDuration is the global light/dark crossfade from the spec.
const (
	HoverInDuration    = 90 * time.Millisecond
	HoverOutDuration   = 200 * time.Millisecond
	PanelDuration      = 280 * time.Millisecond
	TransitionDuration = 420 * time.Millisecond
)

// Metrics holds Runa's shared chrome geometry and concentric radius ladder.
// Outer control radius minus segmented padding equals inner radius (8 - 2 = 6).
type Metrics struct {
	TitleBarHeight    float32
	SidebarDefaultW   float32
	SidebarMinW       float32
	SidebarMaxW       float32
	TreeRowHeight     float32
	RadiusWindow      float32
	RadiusModal       float32
	RadiusControl     float32
	RadiusInner       float32
	SegmentedPad      float32
	PaletteModalWidth float32
	SearchModalWidth  float32
	OutlineRailInset  float32
	OutlineRailHover  float32
}

// DefaultMetrics returns the spec geometry constants from app-shell-spec.md §2.
func DefaultMetrics() Metrics {
	return Metrics{
		TitleBarHeight:    38,
		SidebarDefaultW:   240,
		SidebarMinW:       180,
		SidebarMaxW:       420,
		TreeRowHeight:     28,
		RadiusWindow:      14,
		RadiusModal:       12,
		RadiusControl:     8,
		RadiusInner:       6,
		SegmentedPad:      2,
		PaletteModalWidth: 560,
		SearchModalWidth:  640,
		OutlineRailInset:  16,
		OutlineRailHover:  40,
	}
}

// Palette is the Runa Design System token set. Every color is concrete; the
// tokens cover surface layers, ink-over-ground interaction states, elevated
// glass chrome, and Git indicator dots.
type Palette struct {
	Canvas              style.Color
	SidebarTint         style.Color
	SidebarOverlayTint  style.Color
	Surface             style.Color
	Border              style.Color
	BorderSubtle        style.Color
	CheckboxBorder      style.Color
	Text                style.Color
	TextSecondary       style.Color
	TextMuted           style.Color
	Accent              style.Color
	Selection           style.Color
	Mark                style.Color
	MarkText            style.Color
	StateHover          style.Color
	StatePressed        style.Color
	StateSelected       style.Color
	TopBarIconRest      style.Color
	TopBarIconHover     style.Color
	SegTrack            style.Color
	SegThumb            style.Color
	ActiveTabBg         style.Color
	ActiveTabBorder     style.Color
	ElevatedBg          style.Color
	ElevatedBorder      style.Color
	ElevatedHighlight   style.Color
	WordBadgeBg         style.Color
	GitModified         style.Color
	GitAdded            style.Color
	SpellError          style.Color
	BackdropScrim       style.Color
	ShadowAmbient       style.Color
	ShadowKey           style.Color
	WellBg              style.Color
	WellBorder          style.Color
	AccentTintBg        style.Color
	AccentTintHover     style.Color
	AccentTintBorder    style.Color
	DangerTintBg        style.Color
	DangerTintHover     style.Color
	DangerTintBorder    style.Color
	SwitchKnob          style.Color
	InactivePaneOverlay style.Color
	ActivePaneAccent    style.Color
}

// Elevation identifies the shared shadow tier for controls and floating surfaces.
type Elevation uint8

const (
	ElevationControl Elevation = iota
	ElevationPopover
	ElevationModal
	ElevationToast
)

// Shadows returns the two-layer warm-ink/black shadow set for an elevation.
// Floating surfaces add the native top inset highlight.
func (p Palette) Shadows(level Elevation) []style.BoxShadow {
	dark := paletteIsDark(p)
	ambient := style.BoxShadow{Y: 1, Blur: 2, Color: p.ShadowAmbient}
	key := style.BoxShadow{Y: 1, Blur: 3, Color: p.ShadowKey}
	if dark {
		ambient = style.BoxShadow{Y: 1, Blur: 3, Color: p.ShadowAmbient}
		switch level {
		case ElevationPopover:
			key = style.BoxShadow{Y: 8, Blur: 24, Color: p.ShadowKey}
		case ElevationModal:
			key = style.BoxShadow{Y: 12, Blur: 32, Color: p.ShadowKey}
		case ElevationToast:
			key = style.BoxShadow{Y: 10, Blur: 28, Color: p.ShadowKey}
		case ElevationControl:
			key = style.BoxShadow{Y: 1, Blur: 3, Color: p.ShadowKey}
		}
	} else {
		switch level {
		case ElevationPopover:
			key = style.BoxShadow{Y: 6, Blur: 18, Color: p.ShadowKey}
		case ElevationModal:
			key = style.BoxShadow{Y: 10, Blur: 28, Color: p.ShadowKey}
		case ElevationToast:
			key = style.BoxShadow{Y: 8, Blur: 22, Color: p.ShadowKey}
		}
	}
	shadows := []style.BoxShadow{ambient, key}
	if level == ElevationPopover || level == ElevationModal || level == ElevationToast {
		shadows = append(shadows, style.BoxShadow{Y: 1, Color: p.ElevatedHighlight, Inset: true})
	}
	return shadows
}

func paletteIsDark(p Palette) bool {
	luma := 0.2126*float32(p.Canvas.R) + 0.7152*float32(p.Canvas.G) + 0.0722*float32(p.Canvas.B)
	return luma < 140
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
			Canvas:              style.Hex("#FAF8F4"),
			SidebarTint:         style.RGBA(0xF0, 0xED, 0xE6, 0.72),
			SidebarOverlayTint:  style.RGBA(0xFA, 0xF8, 0xF4, 0.22),
			Surface:             style.Hex("#F1EFE8"),
			Border:              style.RGBA(0x1C, 0x1B, 0x19, 0.095),
			BorderSubtle:        style.RGBA(0x1C, 0x1B, 0x19, 0.055),
			CheckboxBorder:      style.RGBA(0x1C, 0x1B, 0x19, 0.28),
			Text:                style.Hex("#1C1B19"),
			TextSecondary:       style.Hex("#585650"),
			TextMuted:           style.Hex("#88857D"),
			Accent:              style.Hex("#2D5DA1"),
			Selection:           style.RGBA(0x2D, 0x5D, 0xA1, 0.15),
			Mark:                style.Hex("#F3E5B0"),
			MarkText:            style.Hex("#2B2410"),
			StateHover:          style.RGBA(0x1C, 0x1B, 0x19, 0.048),
			StatePressed:        style.RGBA(0x1C, 0x1B, 0x19, 0.085),
			StateSelected:       style.RGBA(0x1C, 0x1B, 0x19, 0.088),
			TopBarIconRest:      style.RGBA(0x1C, 0x1B, 0x19, 0.52),
			TopBarIconHover:     style.RGBA(0x1C, 0x1B, 0x19, 0.90),
			SegTrack:            style.RGBA(0x1C, 0x1B, 0x19, 0.058),
			SegThumb:            style.Hex("#FFFFFF"),
			ActiveTabBg:         style.Hex("#FFFFFF"),
			ActiveTabBorder:     style.RGBA(0x1C, 0x1B, 0x19, 0.07),
			ElevatedBg:          style.Hex("#FCFBF8"),
			ElevatedBorder:      style.RGBA(0x1C, 0x1B, 0x19, 0.09),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.75),
			WordBadgeBg:         style.RGBA(0xFA, 0xF8, 0xF4, 0.88),
			GitModified:         style.Hex("#B87626"),
			GitAdded:            style.Hex("#4A8357"),
			SpellError:          style.Hex("#D13B33"),
			BackdropScrim:       style.RGBA(0x14, 0x13, 0x12, 0.14),
			ShadowAmbient:       style.RGBA(0x14, 0x13, 0x12, 0.05),
			ShadowKey:           style.RGBA(0x14, 0x13, 0x12, 0.09),
			WellBg:              style.Hex("#EAE7DF"),
			WellBorder:          style.RGBA(0x1C, 0x1B, 0x19, 0.14),
			AccentTintBg:        style.RGBA(0x2D, 0x5D, 0xA1, 0.08),
			AccentTintHover:     style.RGBA(0x2D, 0x5D, 0xA1, 0.12),
			AccentTintBorder:    style.RGBA(0x2D, 0x5D, 0xA1, 0.30),
			DangerTintBg:        style.RGBA(0xD1, 0x3B, 0x33, 0.08),
			DangerTintHover:     style.RGBA(0xD1, 0x3B, 0x33, 0.12),
			DangerTintBorder:    style.RGBA(0xD1, 0x3B, 0x33, 0.30),
			SwitchKnob:          style.Hex("#FFFFFF"),
			InactivePaneOverlay: style.RGBA(0x1C, 0x1B, 0x19, 0.025),
			ActivePaneAccent:    style.Hex("#2D5DA1"),
		},
	},
	Dark: Theme{
		ID: IDRunaInk, Name: "Runa Ink", Dark: true,
		Palette: Palette{
			Canvas:              style.Hex("#18191B"),
			SidebarTint:         style.RGBA(0x1D, 0x1F, 0x23, 0.72),
			SidebarOverlayTint:  style.RGBA(0xFF, 0xFF, 0xFF, 0.015),
			Surface:             style.Hex("#212327"),
			Border:              style.RGBA(0xFF, 0xFF, 0xFF, 0.085),
			BorderSubtle:        style.RGBA(0xFF, 0xFF, 0xFF, 0.050),
			CheckboxBorder:      style.RGBA(0xE6, 0xE3, 0xDC, 0.30),
			Text:                style.Hex("#E6E3DC"),
			TextSecondary:       style.Hex("#A6A39B"),
			TextMuted:           style.Hex("#76746D"),
			Accent:              style.Hex("#76A4E6"),
			Selection:           style.RGBA(0x76, 0xA4, 0xE6, 0.22),
			Mark:                style.RGBA(0xD6, 0xAE, 0x52, 0.22),
			MarkText:            style.Hex("#F2E2B6"),
			StateHover:          style.RGBA(0xFF, 0xFF, 0xFF, 0.055),
			StatePressed:        style.RGBA(0xFF, 0xFF, 0xFF, 0.090),
			StateSelected:       style.RGBA(0xFF, 0xFF, 0xFF, 0.100),
			TopBarIconRest:      style.RGBA(0xE6, 0xE3, 0xDC, 0.56),
			TopBarIconHover:     style.RGBA(0xE6, 0xE3, 0xDC, 0.94),
			SegTrack:            style.RGBA(0xFF, 0xFF, 0xFF, 0.060),
			SegThumb:            style.RGBA(0xFF, 0xFF, 0xFF, 0.130),
			ActiveTabBg:         style.Hex("#26292E"),
			ActiveTabBorder:     style.RGBA(0xFF, 0xFF, 0xFF, 0.090),
			ElevatedBg:          style.Hex("#212328"),
			ElevatedBorder:      style.RGBA(0xFF, 0xFF, 0xFF, 0.100),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.090),
			WordBadgeBg:         style.RGBA(0x18, 0x19, 0x1B, 0.84),
			GitModified:         style.Hex("#D69B4F"),
			GitAdded:            style.Hex("#6BA878"),
			SpellError:          style.Hex("#FF6B60"),
			BackdropScrim:       style.RGBA(0, 0, 0, 0.42),
			ShadowAmbient:       style.RGBA(0, 0, 0, 0.42),
			ShadowKey:           style.RGBA(0, 0, 0, 0.48),
			WellBg:              style.Hex("#121316"),
			WellBorder:          style.RGBA(0xFF, 0xFF, 0xFF, 0.10),
			AccentTintBg:        style.RGBA(0x76, 0xA4, 0xE6, 0.08),
			AccentTintHover:     style.RGBA(0x76, 0xA4, 0xE6, 0.12),
			AccentTintBorder:    style.RGBA(0x76, 0xA4, 0xE6, 0.30),
			DangerTintBg:        style.RGBA(0xFF, 0x6B, 0x60, 0.08),
			DangerTintHover:     style.RGBA(0xFF, 0x6B, 0x60, 0.12),
			DangerTintBorder:    style.RGBA(0xFF, 0x6B, 0x60, 0.30),
			SwitchKnob:          style.Hex("#F0EEE9"),
			InactivePaneOverlay: style.RGBA(0, 0, 0, 0.18),
			ActivePaneAccent:    style.Hex("#76A4E6"),
		},
	},
}

// GitHub is the GitHub Light/Dark pair.
var GitHub = Pair{
	Name: "GitHub",
	Light: Theme{
		ID: IDGitHubLight, Name: "GitHub Light", Dark: false,
		Palette: Palette{
			Canvas:              style.Hex("#FFFFFF"),
			SidebarTint:         style.RGBA(0xF6, 0xF8, 0xFA, 0.40),
			SidebarOverlayTint:  style.RGBA(0xF6, 0xF8, 0xFA, 0.18),
			Surface:             style.Hex("#F6F8FA"),
			Border:              style.Hex("#D0D7DE"),
			BorderSubtle:        style.RGBA(0x1F, 0x23, 0x28, 0.06),
			CheckboxBorder:      style.RGBA(0x1F, 0x23, 0x28, 0.30),
			Text:                style.Hex("#1F2328"),
			TextSecondary:       style.Hex("#424A53"),
			TextMuted:           style.Hex("#656D76"),
			Accent:              style.Hex("#0969DA"),
			Selection:           style.RGBA(0x09, 0x69, 0xDA, 0.15),
			Mark:                style.Hex("#FFF8C5"),
			MarkText:            style.Hex("#24292F"),
			StateHover:          style.RGBA(0x1F, 0x23, 0x28, 0.05),
			StatePressed:        style.RGBA(0x1F, 0x23, 0x28, 0.085),
			StateSelected:       style.RGBA(0x1F, 0x23, 0x28, 0.09),
			TopBarIconRest:      style.RGBA(0x1F, 0x23, 0x28, 0.52),
			TopBarIconHover:     style.RGBA(0x1F, 0x23, 0x28, 0.90),
			SegTrack:            style.RGBA(0x1F, 0x23, 0x28, 0.06),
			SegThumb:            style.Hex("#FFFFFF"),
			ActiveTabBg:         style.Hex("#FFFFFF"),
			ActiveTabBorder:     style.Hex("#D0D7DE"),
			ElevatedBg:          style.Hex("#FFFFFF"),
			ElevatedBorder:      style.RGBA(0x1F, 0x23, 0x28, 0.10),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.80),
			WordBadgeBg:         style.RGBA(0xFF, 0xFF, 0xFF, 0.86),
			GitModified:         style.Hex("#9A6700"),
			GitAdded:            style.Hex("#1A7F37"),
			SpellError:          style.Hex("#CF222E"),
			BackdropScrim:       style.RGBA(0x14, 0x13, 0x12, 0.14),
			ShadowAmbient:       style.RGBA(0x14, 0x13, 0x12, 0.05),
			ShadowKey:           style.RGBA(0x14, 0x13, 0x12, 0.09),
			WellBg:              style.Hex("#EAEEF2"),
			WellBorder:          style.RGBA(0x1F, 0x23, 0x28, 0.14),
			AccentTintBg:        style.RGBA(0x09, 0x69, 0xDA, 0.08),
			AccentTintHover:     style.RGBA(0x09, 0x69, 0xDA, 0.12),
			AccentTintBorder:    style.RGBA(0x09, 0x69, 0xDA, 0.30),
			DangerTintBg:        style.RGBA(0xCF, 0x22, 0x2E, 0.08),
			DangerTintHover:     style.RGBA(0xCF, 0x22, 0x2E, 0.12),
			DangerTintBorder:    style.RGBA(0xCF, 0x22, 0x2E, 0.30),
			SwitchKnob:          style.Hex("#FFFFFF"),
			InactivePaneOverlay: style.RGBA(0x1F, 0x23, 0x28, 0.025),
			ActivePaneAccent:    style.Hex("#0969DA"),
		},
	},
	Dark: Theme{
		ID: IDGitHubDark, Name: "GitHub Dark", Dark: true,
		Palette: Palette{
			Canvas:              style.Hex("#0D1117"),
			SidebarTint:         style.RGBA(0x16, 0x1B, 0x22, 0.45),
			SidebarOverlayTint:  style.RGBA(0x16, 0x1B, 0x22, 0.24),
			Surface:             style.Hex("#161B22"),
			Border:              style.Hex("#30363D"),
			BorderSubtle:        style.RGBA(0xF0, 0xF6, 0xFC, 0.06),
			CheckboxBorder:      style.RGBA(0xE6, 0xED, 0xF3, 0.30),
			Text:                style.Hex("#E6EDF3"),
			TextSecondary:       style.Hex("#B1BAC4"),
			TextMuted:           style.Hex("#8D96A0"),
			Accent:              style.Hex("#2F81F7"),
			Selection:           style.RGBA(0x2F, 0x81, 0xF7, 0.24),
			Mark:                style.Hex("#5D4B1F"),
			MarkText:            style.Hex("#F2E2B6"),
			StateHover:          style.RGBA(0xF0, 0xF6, 0xFC, 0.055),
			StatePressed:        style.RGBA(0xF0, 0xF6, 0xFC, 0.09),
			StateSelected:       style.RGBA(0xF0, 0xF6, 0xFC, 0.10),
			TopBarIconRest:      style.RGBA(0xE6, 0xED, 0xF3, 0.56),
			TopBarIconHover:     style.RGBA(0xE6, 0xED, 0xF3, 0.94),
			SegTrack:            style.RGBA(0xF0, 0xF6, 0xFC, 0.06),
			SegThumb:            style.RGBA(0xF0, 0xF6, 0xFC, 0.13),
			ActiveTabBg:         style.Hex("#21262D"),
			ActiveTabBorder:     style.RGBA(0xE6, 0xED, 0xF3, 0.12),
			ElevatedBg:          style.Hex("#161B22"),
			ElevatedBorder:      style.RGBA(0xF0, 0xF6, 0xFC, 0.10),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.08),
			WordBadgeBg:         style.RGBA(0x0D, 0x11, 0x17, 0.84),
			GitModified:         style.Hex("#D29922"),
			GitAdded:            style.Hex("#3FB950"),
			SpellError:          style.Hex("#FF7B72"),
			BackdropScrim:       style.RGBA(0, 0, 0, 0.42),
			ShadowAmbient:       style.RGBA(0, 0, 0, 0.42),
			ShadowKey:           style.RGBA(0, 0, 0, 0.48),
			WellBg:              style.Hex("#010409"),
			WellBorder:          style.RGBA(0xF0, 0xF6, 0xFC, 0.10),
			AccentTintBg:        style.RGBA(0x2F, 0x81, 0xF7, 0.08),
			AccentTintHover:     style.RGBA(0x2F, 0x81, 0xF7, 0.12),
			AccentTintBorder:    style.RGBA(0x2F, 0x81, 0xF7, 0.30),
			DangerTintBg:        style.RGBA(0xFF, 0x7B, 0x72, 0.08),
			DangerTintHover:     style.RGBA(0xFF, 0x7B, 0x72, 0.12),
			DangerTintBorder:    style.RGBA(0xFF, 0x7B, 0x72, 0.30),
			SwitchKnob:          style.Hex("#F0EEE9"),
			InactivePaneOverlay: style.RGBA(0, 0, 0, 0.18),
			ActivePaneAccent:    style.Hex("#2F81F7"),
		},
	},
}

// Catppuccin is the Catppuccin Latte/Mocha pair.
var Catppuccin = Pair{
	Name: "Catppuccin",
	Light: Theme{
		ID: IDCatppuccinLatte, Name: "Catppuccin Latte", Dark: false,
		Palette: Palette{
			Canvas:              style.Hex("#EFF1F5"),
			SidebarTint:         style.RGBA(0xE6, 0xE9, 0xEF, 0.40),
			SidebarOverlayTint:  style.RGBA(0xE6, 0xE9, 0xEF, 0.18),
			Surface:             style.Hex("#E6E9EF"),
			Border:              style.Hex("#D8DCE3"),
			BorderSubtle:        style.RGBA(0x4C, 0x4F, 0x69, 0.06),
			CheckboxBorder:      style.RGBA(0x4C, 0x4F, 0x69, 0.34),
			Text:                style.Hex("#4C4F69"),
			TextSecondary:       style.Hex("#5C5F77"),
			TextMuted:           style.Hex("#6C6F85"),
			Accent:              style.Hex("#1A5CD9"),
			Selection:           style.RGBA(0x1A, 0x5C, 0xD9, 0.16),
			Mark:                style.Hex("#F2E2B3"),
			MarkText:            style.Hex("#4C4F69"),
			StateHover:          style.RGBA(0x4C, 0x4F, 0x69, 0.055),
			StatePressed:        style.RGBA(0x4C, 0x4F, 0x69, 0.09),
			StateSelected:       style.RGBA(0x4C, 0x4F, 0x69, 0.095),
			TopBarIconRest:      style.RGBA(0x4C, 0x4F, 0x69, 0.65),
			TopBarIconHover:     style.RGBA(0x4C, 0x4F, 0x69, 0.94),
			SegTrack:            style.RGBA(0x4C, 0x4F, 0x69, 0.065),
			SegThumb:            style.Hex("#FFFFFF"),
			ActiveTabBg:         style.Hex("#FFFFFF"),
			ActiveTabBorder:     style.Hex("#D8DCE3"),
			ElevatedBg:          style.Hex("#FFFFFF"),
			ElevatedBorder:      style.RGBA(0x4C, 0x4F, 0x69, 0.10),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.78),
			WordBadgeBg:         style.RGBA(0xEF, 0xF1, 0xF5, 0.86),
			GitModified:         style.Hex("#DF8E1D"),
			GitAdded:            style.Hex("#40A02B"),
			SpellError:          style.Hex("#D20F39"),
			BackdropScrim:       style.RGBA(0x14, 0x13, 0x12, 0.14),
			ShadowAmbient:       style.RGBA(0x14, 0x13, 0x12, 0.05),
			ShadowKey:           style.RGBA(0x14, 0x13, 0x12, 0.09),
			WellBg:              style.Hex("#DCE0E8"),
			WellBorder:          style.RGBA(0x4C, 0x4F, 0x69, 0.18),
			AccentTintBg:        style.RGBA(0x1A, 0x5C, 0xD9, 0.08),
			AccentTintHover:     style.RGBA(0x1A, 0x5C, 0xD9, 0.12),
			AccentTintBorder:    style.RGBA(0x1A, 0x5C, 0xD9, 0.30),
			DangerTintBg:        style.RGBA(0xD2, 0x0F, 0x39, 0.08),
			DangerTintHover:     style.RGBA(0xD2, 0x0F, 0x39, 0.12),
			DangerTintBorder:    style.RGBA(0xD2, 0x0F, 0x39, 0.30),
			SwitchKnob:          style.Hex("#FFFFFF"),
			InactivePaneOverlay: style.RGBA(0x4C, 0x4F, 0x69, 0.025),
			ActivePaneAccent:    style.Hex("#1A5CD9"),
		},
	},
	Dark: Theme{
		ID: IDCatppuccinMocha, Name: "Catppuccin Mocha", Dark: true,
		Palette: Palette{
			Canvas:              style.Hex("#1E1E2E"),
			SidebarTint:         style.RGBA(0x18, 0x18, 0x25, 0.45),
			SidebarOverlayTint:  style.RGBA(0x18, 0x18, 0x25, 0.24),
			Surface:             style.Hex("#313244"),
			Border:              style.Hex("#45475A"),
			BorderSubtle:        style.RGBA(0xCD, 0xD6, 0xF4, 0.06),
			CheckboxBorder:      style.RGBA(0xCD, 0xD6, 0xF4, 0.30),
			Text:                style.Hex("#CDD6F4"),
			TextSecondary:       style.Hex("#BAC2DE"),
			TextMuted:           style.Hex("#A6ADC8"),
			Accent:              style.Hex("#89B4FA"),
			Selection:           style.RGBA(0x89, 0xB4, 0xFA, 0.24),
			Mark:                style.Hex("#6B5B2A"),
			MarkText:            style.Hex("#F9E2AF"),
			StateHover:          style.RGBA(0xCD, 0xD6, 0xF4, 0.055),
			StatePressed:        style.RGBA(0xCD, 0xD6, 0xF4, 0.09),
			StateSelected:       style.RGBA(0xCD, 0xD6, 0xF4, 0.10),
			TopBarIconRest:      style.RGBA(0xCD, 0xD6, 0xF4, 0.56),
			TopBarIconHover:     style.RGBA(0xCD, 0xD6, 0xF4, 0.94),
			SegTrack:            style.RGBA(0xCD, 0xD6, 0xF4, 0.06),
			SegThumb:            style.RGBA(0xCD, 0xD6, 0xF4, 0.13),
			ActiveTabBg:         style.Hex("#313244"),
			ActiveTabBorder:     style.RGBA(0xCD, 0xD6, 0xF4, 0.12),
			ElevatedBg:          style.Hex("#242538"),
			ElevatedBorder:      style.RGBA(0xCD, 0xD6, 0xF4, 0.10),
			ElevatedHighlight:   style.RGBA(0xFF, 0xFF, 0xFF, 0.08),
			WordBadgeBg:         style.RGBA(0x1E, 0x1E, 0x2E, 0.84),
			GitModified:         style.Hex("#F9E2AF"),
			GitAdded:            style.Hex("#A6E3A1"),
			SpellError:          style.Hex("#F38BA8"),
			BackdropScrim:       style.RGBA(0, 0, 0, 0.42),
			ShadowAmbient:       style.RGBA(0, 0, 0, 0.42),
			ShadowKey:           style.RGBA(0, 0, 0, 0.48),
			WellBg:              style.Hex("#11111B"),
			WellBorder:          style.RGBA(0xCD, 0xD6, 0xF4, 0.10),
			AccentTintBg:        style.RGBA(0x89, 0xB4, 0xFA, 0.08),
			AccentTintHover:     style.RGBA(0x89, 0xB4, 0xFA, 0.12),
			AccentTintBorder:    style.RGBA(0x89, 0xB4, 0xFA, 0.30),
			DangerTintBg:        style.RGBA(0xF3, 0x8B, 0xA8, 0.08),
			DangerTintHover:     style.RGBA(0xF3, 0x8B, 0xA8, 0.12),
			DangerTintBorder:    style.RGBA(0xF3, 0x8B, 0xA8, 0.30),
			SwitchKnob:          style.Hex("#F0EEE9"),
			InactivePaneOverlay: style.RGBA(0, 0, 0, 0.18),
			ActivePaneAccent:    style.Hex("#89B4FA"),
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

// Font stacks tuned for mixed Chinese and Latin book typography.
const (
	SerifFontStack = "New York, Iowan Old Style, Georgia, Songti SC, PingFang SC, serif"
	SansFontStack  = "SF Pro Text, PingFang SC, Hiragino Sans GB, sans-serif"
)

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
		FontPreset:      "serif",
		FontFamily:      SerifFontStack,
		CodeFont:        "SF Mono",
		FontSize:        16,
		LineHeight:      1.65,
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
		SurfaceHover:       CompositeOver(p.StateHover, p.Surface),
		SurfacePressed:     CompositeOver(p.StatePressed, p.Surface),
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
		BorderStrong:       CompositeOver(p.CheckboxBorder, p.Canvas),
		Inverse:            p.Text,
		InverseText:        p.Canvas,
		Radius:             DefaultMetrics().RadiusInner,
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
	lineHeight := typography.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.65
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
		CodeColors:             t.ToEditorTheme(),
		CodeFont:               codeFont,
		CodeSize:               0.88,
		Code:                   p.Text,
		CodeBackground:         p.Text.Alpha(0.07),
		CodeBlockBackground:    p.Surface,
		CodeBlockRadius:        0.35,
		CodeBlockPadding:       [2]float32{0.85, 0.65},
		BlockHeaderText:        p.TextMuted,
		BlockHeaderHover:       p.Text.Alpha(0.08),
		FirstLineIndent:        0,
		ParagraphSpacing:       1.0,
		LineHeight:             lineHeight,
		CodeLineHeight:         1.55,
		BlockSpacing:           1.15,
		ListItemSpacing:        0.30,
		Indent:                 1.7,
		Marker:                 p.Text,
		Checkbox:               p.Accent,
		Checkmark:              style.RGB(255, 255, 255),
		QuoteBar:               p.Border,
		QuoteText:              p.TextSecondary,
		QuoteBarWidth:          3.5,
		CalloutNote:            style.Hex("#4A8CF7"),
		CalloutTip:             style.Hex("#2E9E5B"),
		CalloutImportant:       style.Hex("#8250DF"),
		CalloutWarning:         style.Hex("#C98A00"),
		CalloutCaution:         style.Hex("#D1242F"),
		TableBorder:            p.Border,
		TableHeaderBackground:  p.Surface,
		TableStripeBackground:  p.Text.Alpha(0.03),
		TableCellPadding:       [2]float32{0.75, 0.48},
		TableToolbarBackground: p.Text.Alpha(0.04),
		TableFade:              p.Canvas,
		Padding:                [2]float32{pad * 0.75, pad * 0.625},
	}
	th.Headings = [6]richtext.HeadingStyle{
		{Size: 1.85, Weight: 400, Color: p.Text, Top: 1.10, Bottom: 0.65, LineHeight: 1.30, BorderBottom: p.Border, BorderBottomPadding: 0.35},
		{Size: 1.38, Weight: 600, Color: p.Text, Top: 1.35, Bottom: 0.50, LineHeight: 1.28},
		{Size: 1.18, Weight: 500, Color: p.Text, Top: 1.15, Bottom: 0.40, LineHeight: 1.30},
		{Size: 1.06, Weight: 600, Color: p.Text, Top: 1.00, Bottom: 0.30, LineHeight: 1.35},
		{Size: 1.00, Weight: 600, Color: p.Text, Top: 0.85, Bottom: 0.25, LineHeight: 1.40},
		{Size: 0.94, Weight: 600, Color: p.TextMuted, Top: 0.85, Bottom: 0.25, LineHeight: 1.40},
	}
	return th
}

// ToEditorTheme maps Runa's palette onto the source editor's theme. It starts
// from MyGo's default theme for the window appearance and overrides the
// surface, text, line numbers, current line, selection, caret and the muted
// Flexoki/Paper syntax palette from demo/runa-design-demo.html.
func (t Theme) ToEditorTheme() *editor.Theme {
	p := t.Palette
	th := editor.DefaultTheme(t.ToUITheme())
	th.Background = p.Canvas
	th.Text = p.Text
	th.LineNumber = p.TextMuted.Alpha(0.80)
	th.ActiveLineNumber = p.TextSecondary
	th.ActiveLine = p.StateSelected
	th.Selection = p.Selection
	th.InactiveSelection = p.Selection.Alpha(0.55)
	th.Cursor = p.Accent
	th.MatchingBracket = p.Accent.Alpha(0.55)
	th.Match = p.Mark
	th.CurrentMatch = p.Accent.Alpha(0.28)
	th.Occurrence = p.StateSelected
	th.IndentGuide = p.Border.Alpha(0.55)
	th.ActiveIndentGuide = p.TextMuted.Alpha(0.60)
	th.WrapGuide = p.Border.Alpha(0.60)
	th.Whitespace = p.TextMuted.Alpha(0.45)

	keyword, function, str, typ, number, comment := style.Hex("#8D4A6E"), style.Hex("#2D5DA1"),
		style.Hex("#487353"), style.Hex("#996528"), style.Hex("#996528"), style.Hex("#8C8980")
	if t.Dark {
		keyword, function, str = style.Hex("#D49BB8"), style.Hex("#7EAEEB"), style.Hex("#8CC299")
		typ, number, comment = style.Hex("#D8A96A"), style.Hex("#D8A96A"), style.Hex("#76746D")
	}
	tokens := []struct {
		kind  editor.TokenKind
		color style.Color
	}{
		{editor.TokenText, p.Text},
		{editor.TokenKeyword, keyword},
		{editor.TokenOperator, keyword},
		{editor.TokenMeta, keyword},
		{editor.TokenTag, keyword},
		{editor.TokenHeading, keyword},
		{editor.TokenType, typ},
		{editor.TokenAttribute, typ},
		{editor.TokenFunction, function},
		{editor.TokenLink, function},
		{editor.TokenCode, function},
		{editor.TokenVariable, p.TextSecondary},
		{editor.TokenProperty, p.TextSecondary},
		{editor.TokenConstant, number},
		{editor.TokenNumber, number},
		{editor.TokenString, str},
		{editor.TokenEscape, str},
		{editor.TokenRegexp, str},
		{editor.TokenInserted, str},
		{editor.TokenDeleted, keyword},
		{editor.TokenComment, comment},
		{editor.TokenPunctuation, p.TextMuted},
		{editor.TokenInvalid, th.Error},
	}
	for _, token := range tokens {
		th.Tokens[token.kind].Color = token.color
	}
	th.Tokens[editor.TokenComment].Italic = true
	th.Tokens[editor.TokenHeading].Bold = true
	th.Tokens[editor.TokenStrong].Bold = true
	th.Tokens[editor.TokenEmphasis].Italic = true
	return th
}

// Transition is a 420ms RGBA crossfade between two themes.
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
		Canvas:              LerpColor(t.From.Palette.Canvas, t.To.Palette.Canvas, progress),
		SidebarTint:         LerpColor(t.From.Palette.SidebarTint, t.To.Palette.SidebarTint, progress),
		SidebarOverlayTint:  LerpColor(t.From.Palette.SidebarOverlayTint, t.To.Palette.SidebarOverlayTint, progress),
		Surface:             LerpColor(t.From.Palette.Surface, t.To.Palette.Surface, progress),
		Border:              LerpColor(t.From.Palette.Border, t.To.Palette.Border, progress),
		BorderSubtle:        LerpColor(t.From.Palette.BorderSubtle, t.To.Palette.BorderSubtle, progress),
		CheckboxBorder:      LerpColor(t.From.Palette.CheckboxBorder, t.To.Palette.CheckboxBorder, progress),
		Text:                LerpColor(t.From.Palette.Text, t.To.Palette.Text, progress),
		TextSecondary:       LerpColor(t.From.Palette.TextSecondary, t.To.Palette.TextSecondary, progress),
		TextMuted:           LerpColor(t.From.Palette.TextMuted, t.To.Palette.TextMuted, progress),
		Accent:              LerpColor(t.From.Palette.Accent, t.To.Palette.Accent, progress),
		Selection:           LerpColor(t.From.Palette.Selection, t.To.Palette.Selection, progress),
		Mark:                LerpColor(t.From.Palette.Mark, t.To.Palette.Mark, progress),
		MarkText:            LerpColor(t.From.Palette.MarkText, t.To.Palette.MarkText, progress),
		StateHover:          LerpColor(t.From.Palette.StateHover, t.To.Palette.StateHover, progress),
		StatePressed:        LerpColor(t.From.Palette.StatePressed, t.To.Palette.StatePressed, progress),
		StateSelected:       LerpColor(t.From.Palette.StateSelected, t.To.Palette.StateSelected, progress),
		TopBarIconRest:      LerpColor(t.From.Palette.TopBarIconRest, t.To.Palette.TopBarIconRest, progress),
		TopBarIconHover:     LerpColor(t.From.Palette.TopBarIconHover, t.To.Palette.TopBarIconHover, progress),
		SegTrack:            LerpColor(t.From.Palette.SegTrack, t.To.Palette.SegTrack, progress),
		SegThumb:            LerpColor(t.From.Palette.SegThumb, t.To.Palette.SegThumb, progress),
		ActiveTabBg:         LerpColor(t.From.Palette.ActiveTabBg, t.To.Palette.ActiveTabBg, progress),
		ActiveTabBorder:     LerpColor(t.From.Palette.ActiveTabBorder, t.To.Palette.ActiveTabBorder, progress),
		ElevatedBg:          LerpColor(t.From.Palette.ElevatedBg, t.To.Palette.ElevatedBg, progress),
		ElevatedBorder:      LerpColor(t.From.Palette.ElevatedBorder, t.To.Palette.ElevatedBorder, progress),
		ElevatedHighlight:   LerpColor(t.From.Palette.ElevatedHighlight, t.To.Palette.ElevatedHighlight, progress),
		WordBadgeBg:         LerpColor(t.From.Palette.WordBadgeBg, t.To.Palette.WordBadgeBg, progress),
		GitModified:         LerpColor(t.From.Palette.GitModified, t.To.Palette.GitModified, progress),
		GitAdded:            LerpColor(t.From.Palette.GitAdded, t.To.Palette.GitAdded, progress),
		SpellError:          LerpColor(t.From.Palette.SpellError, t.To.Palette.SpellError, progress),
		BackdropScrim:       LerpColor(t.From.Palette.BackdropScrim, t.To.Palette.BackdropScrim, progress),
		ShadowAmbient:       LerpColor(t.From.Palette.ShadowAmbient, t.To.Palette.ShadowAmbient, progress),
		ShadowKey:           LerpColor(t.From.Palette.ShadowKey, t.To.Palette.ShadowKey, progress),
		WellBg:              LerpColor(t.From.Palette.WellBg, t.To.Palette.WellBg, progress),
		WellBorder:          LerpColor(t.From.Palette.WellBorder, t.To.Palette.WellBorder, progress),
		AccentTintBg:        LerpColor(t.From.Palette.AccentTintBg, t.To.Palette.AccentTintBg, progress),
		AccentTintHover:     LerpColor(t.From.Palette.AccentTintHover, t.To.Palette.AccentTintHover, progress),
		AccentTintBorder:    LerpColor(t.From.Palette.AccentTintBorder, t.To.Palette.AccentTintBorder, progress),
		DangerTintBg:        LerpColor(t.From.Palette.DangerTintBg, t.To.Palette.DangerTintBg, progress),
		DangerTintHover:     LerpColor(t.From.Palette.DangerTintHover, t.To.Palette.DangerTintHover, progress),
		DangerTintBorder:    LerpColor(t.From.Palette.DangerTintBorder, t.To.Palette.DangerTintBorder, progress),
		SwitchKnob:          LerpColor(t.From.Palette.SwitchKnob, t.To.Palette.SwitchKnob, progress),
		InactivePaneOverlay: LerpColor(t.From.Palette.InactivePaneOverlay, t.To.Palette.InactivePaneOverlay, progress),
		ActivePaneAccent:    LerpColor(t.From.Palette.ActivePaneAccent, t.To.Palette.ActivePaneAccent, progress),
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

// CompositeOver alpha-composites foreground over an opaque background.
func CompositeOver(fg, bg style.Color) style.Color {
	alpha := float32(fg.A) / 255
	return style.RGB(
		lerpByte(bg.R, fg.R, alpha),
		lerpByte(bg.G, fg.G, alpha),
		lerpByte(bg.B, fg.B, alpha),
	)
}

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
