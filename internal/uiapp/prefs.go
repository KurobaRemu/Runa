package uiapp

import (
	"encoding/json"
	"fmt"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	prefsWidth  = 560
	prefsHeight = 440
)

type prefsExtra struct {
	PDFMargin int `json:"pdfMargin"`
}
type prefsState struct {
	app    *App
	cfg    *ui.Signal[settings.Settings]
	tab    *ui.Signal[int]
	custom *ui.Signal[string]
	code   *ui.Signal[string]
	margin *ui.Signal[int]
}
type prefsOption struct{ value, label string }

func (a *App) ensurePrefs() *prefsState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.prefsState != nil {
		return a.prefsState
	}
	cfg := a.ctrl.Config()
	a.prefsState = &prefsState{
		app: a, cfg: ui.NewSignal(cfg), tab: ui.NewSignal(0),
		custom: ui.NewSignal(cfg.CustomFontFamily), code: ui.NewSignal(cfg.CodeFont),
		margin: ui.NewSignal(loadPrefsExtra(a.ctrl.store.BaseDir())),
	}
	return a.prefsState
}

func (a *App) syncPrefs() {
	a.mu.Lock()
	state := a.prefsState
	a.mu.Unlock()
	if state == nil {
		return
	}
	next, current := a.ctrl.Config(), state.cfg.Peek()
	if next == current {
		return
	}
	// The font text fields keep their edits in their own signals. Rebuilding
	// the tab body for a font-only change would drop focus while the user
	// moves from one field to the other.
	fontOnly := next
	fontOnly.CustomFontFamily, fontOnly.CodeFont = current.CustomFontFamily, current.CodeFont
	if fontOnly == current {
		return
	}
	state.cfg.Set(next)
}

func (a *App) openPreferences() {
	a.closeTransientStats()
	if a.headless {
		a.ensurePrefs()
		return
	}
	a.mu.Lock()
	if a.prefsWin != nil {
		win := a.prefsWin
		a.mu.Unlock()
		win.Focus()
		a.mu.Lock()
		if a.prefsWin == win {
			a.prefsFocused = true
		}
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	a.ensurePrefs()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T(a.ctrl.Language(), i18n.SettingsTitle), Width: prefsWidth, Height: prefsHeight,
		MinWidth: prefsWidth, MinHeight: prefsHeight, DisableMinimize: true, DisableMaximize: true,
		DisableFullScreen: true, Content: ui.View(a.prefsView),
	})
	win.OnClosed(func() {
		a.commitPrefsEdits()
		a.mu.Lock()
		if a.prefsWin == win {
			a.prefsWin, a.prefsCtx = nil, nil
			a.prefsFocused = false
		}
		a.mu.Unlock()
	})
	win.OnFocus(func() {
		a.mu.Lock()
		if a.prefsWin == win {
			a.prefsFocused = true
		}
		a.mu.Unlock()
	})
	win.OnBlur(func() {
		a.commitPrefsEdits()
		a.mu.Lock()
		if a.prefsWin == win {
			a.prefsFocused = false
		}
		a.mu.Unlock()
	})
	a.mu.Lock()
	if a.prefsWin != nil {
		existing := a.prefsWin
		a.mu.Unlock()
		win.Close()
		existing.Focus()
		a.mu.Lock()
		if a.prefsWin == existing {
			a.prefsFocused = true
		}
		a.mu.Unlock()
		return
	}
	a.prefsWin = win
	a.mu.Unlock()
	win.Show()
	win.Focus()
	a.mu.Lock()
	if a.prefsWin == win {
		a.prefsFocused = true
	}
	a.mu.Unlock()
}

func (a *App) preferencesOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefsWin != nil
}

func (a *App) closePreferencesIfFocused() bool {
	a.commitPrefsEdits()
	a.mu.Lock()
	win, focused, closeFn := a.prefsWin, a.prefsFocused, a.closePrefsFn
	a.mu.Unlock()
	if win == nil {
		if closeFn == nil || !focused {
			return false
		}
		closeFn()
		return true
	}
	if !focused && !win.IsFocused() {
		return false
	}
	if closeFn != nil {
		closeFn()
	} else {
		win.Close()
	}
	return true
}

func (a *App) commitPrefsEdits() {
	a.mu.Lock()
	state := a.prefsState
	a.mu.Unlock()
	if state != nil {
		state.commitTextFields()
	}
}

// applySettings persists a settings change and previews it on every window.
func (a *App) applySettings(next settings.Settings) {
	previous := a.ctrl.Config()
	oldLang := a.ctrl.Language()
	if err := a.ctrl.UpdateSettings(next); err != nil {
		a.ctrl.recordErr(err)
	}
	a.mu.Lock()
	a.pair = pairFor(next)
	prefs := a.prefsWin
	a.mu.Unlock()
	if a.ctrl.Language() != oldLang {
		mygo.App.SetMenu(a.buildMenu())
		if prefs != nil {
			prefs.SetTitle(i18n.T(a.ctrl.Language(), i18n.SettingsTitle))
		}
	}
	a.typewriter.Set(next.TypewriterMode)
	a.focus.Set(next.FocusMode)
	if target := a.themeFor(next); a.tr != nil || target.ID != a.theme.ID {
		a.startTransition(target)
	}
	*a.rt = *a.theme.ToRichtextTheme(a.ctrl.Typography())
	a.applySpellingSettings(previous, next)
	a.refreshSourceSessions()
	a.syncPrefs()
	a.bumpLayout()
}

func (a *App) themeFor(cfg settings.Settings) theme.Theme {
	a.mu.Lock()
	pair := a.pair
	a.mu.Unlock()
	switch cfg.Appearance {
	case settings.AppearanceDark:
		return pair.Dark
	case settings.AppearanceLight:
		return pair.Light
	default:
		if mygo.Theme.IsDark() {
			return pair.Dark
		}
		return pair.Light
	}
}

func (a *App) prefsView() {
	p := a.ensurePrefs()
	a.mu.Lock()
	th := a.theme
	a.mu.Unlock()
	ctx := ui.Current()
	ctx.SetTheme(th.ToUITheme())
	a.mu.Lock()
	a.prefsCtx = ctx
	a.mu.Unlock()
	ui.Dynamic(func() {
		cfg := p.cfg.Get()
		lang := i18n.Resolve(i18n.Lang(cfg.Language))
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill),
			style.Background(func() style.Color { return a.pal.Get().Canvas }), style.Padding(14, 16, 16, 16),
			style.Gap(10)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(22), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T(lang, i18n.SettingsTitle)).Style(style.FontSize(14), style.FontWeight(600),
					style.TextColor(func() style.Color { return a.pal.Get().Text }))
			})
			p.tabs(lang)
			ui.Box().Style(style.Width(style.Fill), style.Height(1),
				style.Background(func() style.Color { return a.pal.Get().BorderSubtle }))
			ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.PaddingRight(8)).Children(func() {
					switch p.tab.Get() {
					case 1:
						p.appearance(lang, cfg)
					case 2:
						p.typography(lang, cfg)
					case 3:
						p.images(lang, cfg)
					case 4:
						p.shortcuts(lang)
					default:
						p.general(lang, cfg)
					}
				})
			})
		})
	})
}

func (p *prefsState) tabs(lang i18n.Lang) {
	keys := []i18n.Key{i18n.SettingsGeneral, i18n.SettingsAppearance, i18n.SettingsTypography,
		i18n.SettingsImagesExport, i18n.SettingsShortcuts}
	selected := p.tab.Get()
	ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Gap(2), style.Padding(2),
		style.Radius(8), style.Background(func() style.Color { return p.app.pal.Get().SegTrack })).Children(func() {
		for i, key := range keys {
			label, active := i18n.T(lang, key), i == selected
			ui.ButtonBase().Label(label).KeepFocus().OnClick(func() {
				p.commitTextFields()
				p.tab.Set(i)
			}).Style(
				style.Width(0), style.Grow(1), style.Height(style.Fill), style.Radius(6),
				style.Align(style.Center), style.Justify(style.Center),
				style.Shadow(func() []style.BoxShadow {
					if !active {
						return nil
					}
					return p.app.pal.Get().Shadows(theme.ElevationControl)
				}),
				style.Background(func() style.Color {
					if active {
						return p.app.pal.Get().SegThumb
					}
					return style.Transparent
				})).Children(func() {
				ui.Text(label).Style(style.FontSize(11.5), style.NoWrap(true),
					style.TextColor(func() style.Color {
						if active {
							return p.app.pal.Get().Text
						}
						return p.app.pal.Get().TextSecondary
					}))
			})
		}
	})
}

func (p *prefsState) set(mut func(*settings.Settings)) {
	next := p.app.ctrl.Config()
	mut(&next)
	p.app.applySettings(next)
}

func (p *prefsState) commitTextFields() {
	next := p.app.ctrl.Config()
	changed := false
	if custom := p.custom.Peek(); custom != next.CustomFontFamily {
		next.CustomFontFamily, changed = custom, true
	}
	if code := p.code.Peek(); code != next.CodeFont {
		next.CodeFont, changed = code, true
	}
	if changed {
		p.app.applySettings(next)
	}
}

func (p *prefsState) toggle(lang i18n.Lang, key i18n.Key, on bool, set func(bool)) {
	label := i18n.T(lang, key)
	justify := style.Justify(style.Start)
	if on {
		justify = style.Justify(style.End)
	}
	ui.ButtonBase().Label(label).KeepFocus().OnClick(func() { set(!on) }).Style(
		style.Width(style.Fill), style.Height(30), style.Radius(6), style.Align(style.Center),
		style.Gap(10), style.Padding(4, 6), style.Hover(style.Background(style.Palette.SurfaceHover))).Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.Grow(1), style.NoWrap(true),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		ui.Row().Style(style.Width(28), style.Height(16), style.Radius(8), style.Shrink(0),
			style.Align(style.Center), justify, style.Padding(2),
			style.Background(func() style.Color {
				if on {
					return p.app.pal.Get().Accent
				}
				return p.app.pal.Get().CheckboxBorder
			})).Children(func() {
			ui.Box().Style(style.Width(12), style.Height(12), style.Radius(6),
				style.Background(func() style.Color { return p.app.pal.Get().SwitchKnob }))
		})
	})
}

func (p *prefsState) choice(lang i18n.Lang, key i18n.Key, options []prefsOption, current string, set func(string)) {
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(30), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(i18n.T(lang, key)).Style(style.FontSize(12.5), style.Width(150), style.Shrink(0),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		ui.Row().Style(style.Width(0), style.Grow(1), style.Height(26), style.Padding(2), style.Gap(2),
			style.Radius(7), style.Background(func() style.Color { return p.app.pal.Get().SegTrack })).Children(func() {
			for _, option := range options {
				label, active := option.label, option.value == current
				ui.ButtonBase().Label(label).KeepFocus().OnClick(func() { set(option.value) }).Style(
					style.Width(0), style.Grow(1), style.Height(style.Fill), style.Radius(5),
					style.Align(style.Center), style.Justify(style.Center),
					style.Shadow(func() []style.BoxShadow {
						if !active {
							return nil
						}
						return p.app.pal.Get().Shadows(theme.ElevationControl)
					}),
					style.Background(func() style.Color {
						if active {
							return p.app.pal.Get().SegThumb
						}
						return style.Transparent
					})).Children(func() {
					ui.Text(label).Style(style.FontSize(11.5), style.NoWrap(true),
						style.TextColor(func() style.Color {
							if active {
								return p.app.pal.Get().Text
							}
							return p.app.pal.Get().TextSecondary
						}))
				})
			}
		})
	})
}

func (p *prefsState) stepper(lang i18n.Lang, key i18n.Key, value string, dec, inc func()) {
	label := i18n.T(lang, key)
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(30), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.Grow(1),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		p.stepButton(fmt.Sprintf(i18n.T(lang, i18n.SettingsDecreaseItem), label), "-", dec)
		ui.Text(value).Style(style.FontSize(12), style.FontFeatures("tnum"), style.Width(46),
			style.TextAlign(style.Center), style.NoWrap(true),
			style.TextColor(func() style.Color { return p.app.pal.Get().TextSecondary }))
		p.stepButton(fmt.Sprintf(i18n.T(lang, i18n.SettingsIncreaseItem), label), "+", inc)
	})
}

func (p *prefsState) stepButton(label, glyph string, fn func()) {
	ui.ButtonBase().Label(label).KeepFocus().OnClick(fn).Style(style.Width(22), style.Height(22),
		style.Radius(5), style.Align(style.Center), style.Justify(style.Center),
		style.Background(func() style.Color { return p.app.pal.Get().Surface }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return p.app.pal.Get().Border }),
		style.Hover(style.Background(style.Palette.SurfaceHover))).Children(func() {
		ui.Text(glyph).Style(style.FontSize(13), style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
	})
}

func (p *prefsState) textField(lang i18n.Lang, key i18n.Key, value *ui.Signal[string], submit func(string)) {
	label := i18n.T(lang, key)
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(30), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.Width(150), style.Shrink(0),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		input := ui.TextInput(value).Placeholder(label).OnSubmit(func() { submit(value.Get()) }).
			OnFocus(func(focused bool) {
				if !focused {
					p.commitTextFields()
				}
			})
		input.Label(label).Style(
			style.Width(0), style.Grow(1), style.Height(24), style.FontSize(12), style.Padding(0, 7),
			style.Radius(5), style.Background(func() style.Color { return p.app.pal.Get().Surface }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return p.app.pal.Get().Border }))
	})
}

func (p *prefsState) general(lang i18n.Lang, cfg settings.Settings) {
	p.choice(lang, i18n.SettingsLanguage, []prefsOption{
		{string(settings.LanguageSystem), i18n.T(lang, i18n.SettingsLanguageSystem)},
		{string(settings.LanguageZH), i18n.T(lang, i18n.SettingsLanguageChinese)},
		{string(settings.LanguageEN), i18n.T(lang, i18n.SettingsLanguageEnglish)},
	}, string(cfg.Language), func(value string) {
		p.set(func(next *settings.Settings) { next.Language = settings.Language(value) })
	})
	p.toggle(lang, i18n.SettingsAutoSave, cfg.AutoSave, func(on bool) {
		p.set(func(next *settings.Settings) { next.AutoSave = on })
	})
	p.toggle(lang, i18n.SettingsHotExit, cfg.HotExit, func(on bool) {
		p.set(func(next *settings.Settings) { next.HotExit = on })
	})
	p.toggle(lang, i18n.SettingsHideSingleTabBar, cfg.HideSingleTabBar, func(on bool) {
		p.set(func(next *settings.Settings) { next.HideSingleTabBar = on })
	})
}

func (p *prefsState) appearance(lang i18n.Lang, cfg settings.Settings) {
	p.choice(lang, i18n.SettingsAppearanceMode, []prefsOption{
		{string(settings.AppearanceSystem), i18n.T(lang, i18n.SettingsAppearanceSystem)},
		{string(settings.AppearanceLight), i18n.T(lang, i18n.SettingsAppearanceLight)},
		{string(settings.AppearanceDark), i18n.T(lang, i18n.SettingsAppearanceDark)},
	}, string(cfg.Appearance), func(value string) {
		p.set(func(next *settings.Settings) { next.Appearance = settings.Appearance(value) })
	})
	var lights, darks []prefsOption
	for _, pair := range theme.Pairs() {
		lights = append(lights, prefsOption{pair.Light.ID, pair.Light.Name})
		darks = append(darks, prefsOption{pair.Dark.ID, pair.Dark.Name})
	}
	p.choice(lang, i18n.SettingsLightTheme, lights, cfg.LightTheme, func(value string) {
		p.set(func(next *settings.Settings) { next.LightTheme = value })
	})
	p.choice(lang, i18n.SettingsDarkTheme, darks, cfg.DarkTheme, func(value string) {
		p.set(func(next *settings.Settings) { next.DarkTheme = value })
	})
}

func (p *prefsState) typography(lang i18n.Lang, cfg settings.Settings) {
	p.choice(lang, i18n.SettingsFontPreset, []prefsOption{
		{string(settings.FontSans), i18n.T(lang, i18n.SettingsFontSans)},
		{string(settings.FontSerif), i18n.T(lang, i18n.SettingsFontSerif)},
		{string(settings.FontCustom), i18n.T(lang, i18n.SettingsFontCustom)},
	}, string(cfg.FontPreset), func(value string) {
		p.set(func(next *settings.Settings) { next.FontPreset = settings.FontPreset(value) })
	})
	p.textField(lang, i18n.SettingsCustomFont, p.custom, func(value string) {
		p.set(func(next *settings.Settings) { next.CustomFontFamily = value })
	})
	p.textField(lang, i18n.SettingsCodeFont, p.code, func(value string) {
		p.set(func(next *settings.Settings) { next.CodeFont = value })
	})
	p.stepper(lang, i18n.SettingsFontSize, fmt.Sprintf("%.0f", cfg.FontSize),
		func() { p.set(func(next *settings.Settings) { next.FontSize = max(12, next.FontSize-1) }) },
		func() { p.set(func(next *settings.Settings) { next.FontSize = min(24, next.FontSize+1) }) })
	p.stepper(lang, i18n.SettingsLineHeight, fmt.Sprintf("%.2f", cfg.LineHeight),
		func() {
			p.set(func(next *settings.Settings) { next.LineHeight = max(1.3, math.Round((next.LineHeight-0.05)*100)/100) })
		},
		func() {
			p.set(func(next *settings.Settings) { next.LineHeight = min(2.2, math.Round((next.LineHeight+0.05)*100)/100) })
		})
	p.stepper(lang, i18n.SettingsMaxWidth, fmt.Sprintf("%.0f", cfg.MaxContentWidth),
		func() {
			p.set(func(next *settings.Settings) { next.MaxContentWidth = max(600, next.MaxContentWidth-20) })
		},
		func() {
			p.set(func(next *settings.Settings) { next.MaxContentWidth = min(900, next.MaxContentWidth+20) })
		})
	p.toggle(lang, i18n.SettingsTypewriter, cfg.TypewriterMode, func(on bool) {
		p.set(func(next *settings.Settings) { next.TypewriterMode = on })
	})
	p.toggle(lang, i18n.SettingsFocusMode, cfg.FocusMode, func(on bool) {
		p.set(func(next *settings.Settings) { next.FocusMode = on })
	})
	p.toggle(lang, i18n.SettingsMarginTickRail, cfg.MarginTickRail, func(on bool) {
		p.set(func(next *settings.Settings) { next.MarginTickRail = on })
	})
	p.toggle(lang, i18n.SettingsSpellCheck, cfg.SpellCheck, func(on bool) {
		p.set(func(next *settings.Settings) { next.SpellCheck = on })
	})
	p.toggle(lang, i18n.SettingsGrammarCheck, cfg.GrammarCheck, func(on bool) {
		p.set(func(next *settings.Settings) { next.GrammarCheck = on })
	})
}

func (p *prefsState) images(lang i18n.Lang, cfg settings.Settings) {
	p.choice(lang, i18n.SettingsImagePolicy, []prefsOption{
		{string(settings.ImageAssets), i18n.T(lang, i18n.SettingsImagePolicyAssets)},
		{string(settings.ImageDocAssets), i18n.T(lang, i18n.SettingsImagePolicyDocAssets)},
		{string(settings.ImageKeepOriginal), i18n.T(lang, i18n.SettingsImagePolicyKeep)},
	}, string(cfg.ImageAssetPolicy), func(value string) {
		p.set(func(next *settings.Settings) { next.ImageAssetPolicy = settings.ImageAssetPolicy(value) })
	})
	p.choice(lang, i18n.SettingsPDFPaper, []prefsOption{
		{string(settings.PaperA4), i18n.T(lang, i18n.SettingsPDFA4)},
		{string(settings.PaperLetter), i18n.T(lang, i18n.SettingsPDFLetter)},
	}, string(cfg.PDFPaperSize), func(value string) {
		p.set(func(next *settings.Settings) { next.PDFPaperSize = settings.PDFPaperSize(value) })
	})
	margin := p.margin.Get()
	p.choice(lang, i18n.SettingsPDFMargin, []prefsOption{
		{"0", i18n.T(lang, i18n.SettingsPDFMarginNarrow)},
		{"1", i18n.T(lang, i18n.SettingsPDFMarginNormal)},
		{"2", i18n.T(lang, i18n.SettingsPDFMarginWide)},
	}, strconv.Itoa(margin), func(value string) {
		next, _ := strconv.Atoi(value)
		p.margin.Set(next)
		savePrefsExtra(p.app.ctrl.store.BaseDir(), prefsExtra{PDFMargin: next})
	})
}

func (p *prefsState) shortcuts(lang i18n.Lang) {
	for _, command := range keymap.Default().Commands() {
		title := command.Title
		if lang == i18n.LangZH {
			title = command.TitleZH
		}
		shortcut := command.Shortcut
		ui.Row().Style(style.Width(style.Fill), style.MinHeight(24), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text(title).Style(style.FontSize(12), style.Grow(1), style.NoWrap(true),
				style.TextColor(func() style.Color { return p.app.pal.Get().TextSecondary }))
			if strings.TrimSpace(shortcut) != "" {
				ui.Text(shortcut).Style(style.FontSize(10.5), style.Padding(2, 6), style.Radius(4),
					style.NoWrap(true), style.Background(func() style.Color { return p.app.pal.Get().Surface }),
					style.TextColor(func() style.Color { return p.app.pal.Get().TextMuted }))
			}
		})
	}
}

func prefsExtraPath(baseDir string) string { return filepath.Join(baseDir, "ui-prefs.json") }
func loadPrefsExtra(baseDir string) int {
	data, err := os.ReadFile(prefsExtraPath(baseDir))
	if err != nil {
		return 1
	}
	var extra prefsExtra
	if json.Unmarshal(data, &extra) != nil || extra.PDFMargin < 0 || extra.PDFMargin > 2 {
		return 1
	}
	return extra.PDFMargin
}

func pdfMarginInches(choice int) float64 {
	switch choice {
	case 0:
		return 0.25
	case 2:
		return 0.75
	default:
		return 0.4
	}
}

func (a *App) pdfMarginInches() float64 {
	a.mu.Lock()
	state := a.prefsState
	a.mu.Unlock()
	if state != nil {
		return pdfMarginInches(state.margin.Peek())
	}
	return pdfMarginInches(loadPrefsExtra(a.ctrl.store.BaseDir()))
}

func savePrefsExtra(baseDir string, extra prefsExtra) {
	data, err := json.Marshal(extra)
	if err != nil {
		return
	}
	_ = os.MkdirAll(baseDir, 0o755)
	_ = os.WriteFile(prefsExtraPath(baseDir), append(data, '\n'), 0o644)
}
