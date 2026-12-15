package theme

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// MotionParams holds the frozen Tactile baseline from ui-ux-motion-spec.md §2.2.
type MotionParams struct {
	HoverIn              time.Duration
	HoverOut             time.Duration
	PressScale           float32
	PressMaxInset        float32
	PressSettle          time.Duration
	Panel                time.Duration
	PanelBounce          float32
	SettledWidthClip     bool
	MatchGlide           time.Duration
	MatchBounce          float32
	TabReorder           time.Duration
	TabCloseHoverOnly    bool
	TabHoverReveal       time.Duration
	PaletteOpen          time.Duration
	PaletteClose         time.Duration
	PaletteBounce        float32
	PaletteScale         float32
	PaletteOffsetY       float32
	BackdropOpacityLight float32
	BackdropOpacityDark  float32
	PopoverOpen          time.Duration
	PopoverClose         time.Duration
	PopoverOffsetY       float32
	FindSlide            time.Duration
	FindShakeAmp         float32
	ToastDuration        time.Duration
	RailStep             float32
	RailWaveRadius       float32
	RailMaxWidth         float32
	RailResponse         time.Duration
	ScrollSpyRatio       float32
	ThemeCrossfade       time.Duration
	ThemeUseOklab        bool
	DigitRoll            time.Duration
	ChevronRotate        time.Duration
	SwitchSlide          time.Duration
	ShadowStrength       float32
	ReduceMotion         bool
	TypingFadeChrome     bool
	TypingQuiet          time.Duration
}

// DefaultMotion returns the approved Tactile motion baseline.
func DefaultMotion() MotionParams {
	return MotionParams{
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
}

// SettleSpring returns a lightly bouncing panel spring.
func SettleSpring(d time.Duration, bounce float32) ui.SpringOptions {
	return ui.SpringOptions{Duration: d, Bounce: float64(bounce)}
}

// GlideSpring returns a critically damped spring without overshoot.
func GlideSpring(d time.Duration) ui.SpringOptions {
	return ui.SpringOptions{Duration: d}
}

// ClampedPressScale bounds a press sink by its maximum per-side inset.
func ClampedPressScale(width, targetScale, maxInset float32) float32 {
	if width <= 0 || maxInset <= 0 || targetScale >= 1 {
		return 1
	}
	if targetScale < 0 {
		targetScale = 0
	}
	sink := 1 - targetScale
	if limit := 2 * maxInset / width; limit < sink {
		sink = limit
	}
	return 1 - sink
}

// HoverTransition returns the asymmetric hover-in/hover-out transition.
func HoverTransition(m MotionParams) *ui.Transition {
	return &ui.Transition{
		Animation:    ui.Animation{Duration: m.HoverIn},
		Colors:       true,
		Pose:         true,
		ExitDuration: m.HoverOut,
	}
}
