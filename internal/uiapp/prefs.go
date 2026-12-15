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
	toggles      map[i18n.Key]*ui.Signal[bool]
	reduceMotion *ui.Signal[bool]
}
type prefsOption struct {
	value string
	label func(i18n.Lang) string
}
type prefsTabMatchKey struct{}

func prefsOpt(value string, key i18n.Key) prefsOption {
	return prefsOption{value: value, label: func(lang i18n.Lang) string { return i18n.T(lang, key) }}
}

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
		margin: ui.NewSignal(loadPrefsExtra(a.ctrl.store.BaseDir())), reduceMotion: ui.NewSignal(false),
		toggles: map[i18n.Key]*ui.Signal[bool]{
			i18n.SettingsAutoSave:         ui.NewSignal(cfg.AutoSave),
			i18n.SettingsHotExit:          ui.NewSignal(cfg.HotExit),
			i18n.SettingsHideSingleTabBar: ui.NewSignal(cfg.HideSingleTabBar),
			i18n.SettingsVibrancySidebar:  ui.NewSignal(cfg.VibrancySidebar),
			i18n.SettingsTypewriter:       ui.NewSignal(cfg.TypewriterMode),
			i18n.SettingsFocusMode:        ui.NewSignal(cfg.FocusMode),
			i18n.SettingsMarginTickRail:   ui.NewSignal(cfg.MarginTickRail),
			i18n.SettingsSpellCheck:       ui.NewSignal(cfg.SpellCheck),
			i18n.SettingsGrammarCheck:     ui.NewSignal(cfg.GrammarCheck),
		},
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
	next := a.ctrl.Config()
	if next != state.cfg.Peek() {
		state.cfg.Set(next)
	}
	state.syncToggleSignals(next)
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
	activeTheme := a.theme
	transitionActive := a.tr != nil
	a.mu.Unlock()
	if a.ctrl.Language() != oldLang {
		mygo.App.SetMenu(a.buildMenu())
		if prefs != nil {
			prefs.SetTitle(i18n.T(a.ctrl.Language(), i18n.SettingsTitle))
		}
	}
	a.typewriter.Set(next.TypewriterMode)
	a.focus.Set(next.FocusMode)
	if previous.HideSingleTabBar != next.HideSingleTabBar {
		for _, host := range a.hostsList() {
			if win := host.liveWin(); win != nil {
				host.showTabBar.Set(len(win.Tabs) > 1 || !next.HideSingleTabBar)
			}
		}
	}
	if previous.VibrancySidebar != next.VibrancySidebar {
		a.vibrancy.Set(next.VibrancySidebar)
		vibrancy := mygo.VibrancyNone
		if next.VibrancySidebar {
			vibrancy = mygo.VibrancySidebar
		}
		for _, host := range a.hostsList() {
			if host.win != nil {
				host.win.SetVibrancy(vibrancy)
			}
		}
	}
	if target := a.themeFor(next); transitionActive || target.ID != activeTheme.ID {
		a.startTransition(target)
	}
	a.mu.Lock()
	activeTheme = a.theme
	a.mu.Unlock()
	*a.rt = *activeTheme.ToRichtextTheme(a.ctrl.Typography())
	a.applySpellingSettings(previous, next)
	a.refreshSourceSessions()
	a.syncPrefs()
	structural := previous.Language != next.Language || previous.FontPreset != next.FontPreset ||
		previous.CustomFontFamily != next.CustomFontFamily || previous.CodeFont != next.CodeFont ||
		previous.FontSize != next.FontSize || previous.LineHeight != next.LineHeight ||
		previous.MaxContentWidth != next.MaxContentWidth
	if structural {
		a.bumpLayout()
	}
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
		if a.headless {
			return pair.Light
		}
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
	ui.Watch(func() bool { return ctx.Preferences().ReduceMotion }, func(reduce, _ bool) {
		if p.reduceMotion.Peek() != reduce {
			p.reduceMotion.Set(reduce)
		}
	})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill),
		style.Background(func() style.Color { return a.pal.Get().Canvas }), style.Padding(14, 16, 16, 16),
		style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(22), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return i18n.T(p.language(), i18n.SettingsTitle) }).Style(style.FontSize(14), style.FontWeight(600),
				style.TextColor(func() style.Color { return a.pal.Get().Text }))
		})
		p.tabs()
		ui.Box().Style(style.Width(style.Fill), style.Height(1),
			style.Background(func() style.Color { return a.pal.Get().BorderSubtle }))
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.PaddingRight(8)).Children(func() {
				ui.Show(func() bool { return p.tab.Get() == 0 }, func() { p.general() })
				ui.Show(func() bool { return p.tab.Get() == 1 }, func() { p.appearance() })
				ui.Show(func() bool { return p.tab.Get() == 2 }, func() { p.typography() })
				ui.Show(func() bool { return p.tab.Get() == 3 }, func() { p.images() })
				ui.Show(func() bool { return p.tab.Get() == 4 }, func() { p.shortcuts() })
			})
		})
		p.footer()
	})
}

func (p *prefsState) language() i18n.Lang {
	return i18n.Resolve(i18n.Lang(p.cfg.Get().Language))
}

func (p *prefsState) animateAttr(tr *ui.Transition) style.Attr {
	return style.Dynamic(func() style.Attr {
		if p.reduceMotion.Get() {
			return style.Of()
		}
		return ui.Animate(tr)
	})
}

func (p *prefsState) tabs() {
	m := theme.DefaultMotion()
	keys := []i18n.Key{i18n.SettingsGeneral, i18n.SettingsAppearance, i18n.SettingsTypography,
		i18n.SettingsImagesExport, i18n.SettingsShortcuts}
	ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Gap(2), style.Padding(2),
		style.Radius(8), style.Background(func() style.Color { return p.app.pal.Get().SegTrack })).Children(func() {
		for i, key := range keys {
			index, tabKey := i, key
			btn := ui.ButtonBase().Label(func() string { return i18n.T(p.language(), tabKey) }).KeepFocus().OnClick(func() {
				p.commitTextFields()
				p.tab.Set(index)
			}).Style(
				style.Width(0), style.Grow(1), style.Height(style.Fill), style.Radius(6),
				style.Align(style.Center), style.Justify(style.Center),
				style.Dynamic(func() style.Attr {
					pal := p.app.pal.Get()
					return style.Of(style.Hover(style.Background(pal.StateHover)))
				}))
			btn.Children(func() {
				ui.Show(func() bool { return p.tab.Get() == index }, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
						style.Radius(6), style.Background(func() style.Color { return p.app.pal.Get().SegThumb }),
						style.Shadow(func() []style.BoxShadow {
							return p.app.pal.Get().Shadows(theme.ElevationControl)
						}),
						p.animateAttr(&ui.Transition{
							Animation: ui.Animation{Spring: theme.SettleSpring(m.MatchGlide, m.MatchBounce)},
							Match:     prefsTabMatchKey{},
						}))
				})
				ui.Text(func() string { return i18n.T(p.language(), tabKey) }).Style(style.FontSize(11.5), style.NoWrap(true),
					style.TextColor(func() style.Color {
						if p.tab.Get() == index {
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

func (p *prefsState) restoreDefaults() {
	defaults := settings.DefaultSettings()
	p.custom.Set(defaults.CustomFontFamily)
	p.code.Set(defaults.CodeFont)
	p.margin.Set(1)
	savePrefsExtra(p.app.ctrl.store.BaseDir(), prefsExtra{PDFMargin: 1})
	p.syncToggleSignals(defaults)
	p.app.applySettings(defaults)
}

func (p *prefsState) syncToggleSignal(key i18n.Key, on bool) {
	if sig := p.toggles[key]; sig != nil && sig.Peek() != on {
		sig.Set(on)
	}
}

func (p *prefsState) syncToggleSignals(cfg settings.Settings) {
	p.syncToggleSignal(i18n.SettingsAutoSave, cfg.AutoSave)
	p.syncToggleSignal(i18n.SettingsHotExit, cfg.HotExit)
	p.syncToggleSignal(i18n.SettingsHideSingleTabBar, cfg.HideSingleTabBar)
	p.syncToggleSignal(i18n.SettingsVibrancySidebar, cfg.VibrancySidebar)
	p.syncToggleSignal(i18n.SettingsTypewriter, cfg.TypewriterMode)
	p.syncToggleSignal(i18n.SettingsFocusMode, cfg.FocusMode)
	p.syncToggleSignal(i18n.SettingsMarginTickRail, cfg.MarginTickRail)
	p.syncToggleSignal(i18n.SettingsSpellCheck, cfg.SpellCheck)
	p.syncToggleSignal(i18n.SettingsGrammarCheck, cfg.GrammarCheck)
}

func boolSetting(key i18n.Key, cfg *settings.Settings) *bool {
	switch key {
	case i18n.SettingsAutoSave:
		return &cfg.AutoSave
	case i18n.SettingsHotExit:
		return &cfg.HotExit
	case i18n.SettingsHideSingleTabBar:
		return &cfg.HideSingleTabBar
	case i18n.SettingsVibrancySidebar:
		return &cfg.VibrancySidebar
	case i18n.SettingsTypewriter:
		return &cfg.TypewriterMode
	case i18n.SettingsFocusMode:
		return &cfg.FocusMode
	case i18n.SettingsMarginTickRail:
		return &cfg.MarginTickRail
	case i18n.SettingsSpellCheck:
		return &cfg.SpellCheck
	case i18n.SettingsGrammarCheck:
		return &cfg.GrammarCheck
	default:
		return nil
	}
}

func (p *prefsState) toggleSetting(key i18n.Key) {
	p.toggle(key,
		func(cfg settings.Settings) bool { return *boolSetting(key, &cfg) },
		func(on bool) {
			p.set(func(next *settings.Settings) {
				if field := boolSetting(key, next); field != nil {
					*field = on
				}
			})
		})
}

func (p *prefsState) toggle(key i18n.Key, get func(settings.Settings) bool, set func(bool)) {
	sig := p.toggles[key]
	if sig == nil {
		sig = ui.NewSignal(get(p.app.ctrl.Config()))
		p.toggles[key] = sig
	}
	ui.Watch(sig.Get, func(on, _ bool) {
		if get(p.app.ctrl.Config()) != on {
			set(on)
		}
	})
	m := theme.DefaultMotion()
	label := func() string { return i18n.T(p.language(), key) }
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(32), style.Align(style.Center),
		style.Gap(10), style.Padding(3, 6),
		style.Dynamic(func() style.Attr {
			pal := p.app.pal.Get()
			return style.Of(style.Hover(style.Background(pal.StateHover)))
		})).Children(func() {
		rowBtn := ui.ButtonBase().Label(label).KeepFocus().OnClick(func() { sig.Set(!sig.Peek()) }).Style(
			style.Grow(1), style.Height(28), style.Padding(0), style.Direction(style.Horizontal),
			style.Align(style.Center), style.Justify(style.Start), style.Background(style.Transparent))
		rowBtn.Children(func() {
			ui.Text(label).Style(style.FontSize(12.5), style.Grow(1), style.NoWrap(true),
				style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		})
		sw := ui.SwitchBase(sig).Label(label).KeepFocus()
		sw.Style(style.Width(30), style.Height(17), style.Shrink(0), style.Radius(999), style.Padding(2),
			style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Start),
			style.Background(func() style.Color {
				if sig.Get() {
					return p.app.pal.Get().Accent
				}
				return p.app.pal.Get().WellBorder
			}),
			p.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.SwitchSlide}, Colors: true}))
		sw.Children(func() {
			ui.Box().Style(style.Width(13), style.Height(13), style.Radius(999),
				style.Background(func() style.Color { return p.app.pal.Get().SwitchKnob }),
				style.X(func() float32 {
					if sig.Get() {
						return 13
					}
					return 0
				}),
				p.animateAttr(&ui.Transition{
					Animation: ui.Animation{Duration: m.SwitchSlide}, Pose: true, Colors: true,
				}))
		})
	})
}

func (p *prefsState) choice(key i18n.Key, options []prefsOption, current func() string, set func(string)) {
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(30), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(func() string { return i18n.T(p.language(), key) }).Style(style.FontSize(12.5), style.Width(150), style.Shrink(0),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		ui.Row().Style(style.Width(0), style.Grow(1), style.Height(26), style.Padding(2), style.Gap(2),
			style.Radius(7), style.Background(func() style.Color { return p.app.pal.Get().SegTrack })).Children(func() {
			for _, option := range options {
				opt := option
				btn := ui.ButtonBase().Label(func() string { return opt.label(p.language()) }).KeepFocus().OnClick(func() { set(opt.value) }).Style(
					style.Width(0), style.Grow(1), style.Height(style.Fill), style.Radius(5),
					style.Align(style.Center), style.Justify(style.Center),
					style.Shadow(func() []style.BoxShadow {
						if current() != opt.value {
							return nil
						}
						return p.app.pal.Get().Shadows(theme.ElevationControl)
					}),
					style.Background(func() style.Color {
						if current() == opt.value {
							return p.app.pal.Get().SegThumb
						}
						return style.Transparent
					}),
					style.Dynamic(func() style.Attr {
						if current() == opt.value {
							return style.Of()
						}
						return style.Of(style.Hover(style.Background(p.app.pal.Get().StateHover)))
					}))
				btn.Children(func() {
					ui.Text(func() string { return opt.label(p.language()) }).Style(style.FontSize(11.5), style.NoWrap(true),
						style.TextColor(func() style.Color {
							if current() == opt.value {
								return p.app.pal.Get().Text
							}
							return p.app.pal.Get().TextSecondary
						}))
				})
			}
		})
	})
}

func (p *prefsState) stepper(key i18n.Key, value func() string, dec, inc func()) {
	label := func() string { return i18n.T(p.language(), key) }
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(30), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.Grow(1),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		p.stepButton(func() string {
			return fmt.Sprintf(i18n.T(p.language(), i18n.SettingsDecreaseItem), label())
		}, "-", dec)
		ui.Text(value).Style(style.FontSize(12), style.FontFeatures("tnum"), style.Width(46),
			style.TextAlign(style.Center), style.NoWrap(true),
			style.TextColor(func() style.Color { return p.app.pal.Get().TextSecondary }))
		p.stepButton(func() string {
			return fmt.Sprintf(i18n.T(p.language(), i18n.SettingsIncreaseItem), label())
		}, "+", inc)
	})
}

func (p *prefsState) stepButton(label func() string, glyph string, fn func()) {
	btn := ui.ButtonBase().Label(label).KeepFocus().OnClick(fn).Style(style.Width(22), style.Height(22),
		style.Radius(5), style.Align(style.Center), style.Justify(style.Center),
		style.Background(func() style.Color { return p.app.pal.Get().Surface }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return p.app.pal.Get().Border }),
		style.Dynamic(func() style.Attr {
			pal := p.app.pal.Get()
			return style.Of(style.Hover(style.Background(pal.StateHover)), style.Pressed(style.Background(pal.StatePressed)))
		}))
	btn.Children(func() {
		ui.Text(glyph).Style(style.FontSize(13), style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
	})
}

func (p *prefsState) textField(key i18n.Key, value *ui.Signal[string], submit func(string)) {
	label := func() string { return i18n.T(p.language(), key) }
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

func (p *prefsState) general() {
	p.choice(i18n.SettingsLanguage, []prefsOption{
		prefsOpt(string(settings.LanguageSystem), i18n.SettingsLanguageSystem),
		prefsOpt(string(settings.LanguageZH), i18n.SettingsLanguageChinese),
		prefsOpt(string(settings.LanguageEN), i18n.SettingsLanguageEnglish),
	}, func() string { return string(p.cfg.Get().Language) }, func(value string) {
		p.set(func(next *settings.Settings) { next.Language = settings.Language(value) })
	})
	p.toggleSetting(i18n.SettingsAutoSave)
	p.toggleSetting(i18n.SettingsHotExit)
	p.toggleSetting(i18n.SettingsHideSingleTabBar)
}

func (p *prefsState) appearance() {
	p.choice(i18n.SettingsAppearanceMode, []prefsOption{
		prefsOpt(string(settings.AppearanceSystem), i18n.SettingsAppearanceSystem),
		prefsOpt(string(settings.AppearanceLight), i18n.SettingsAppearanceLight),
		prefsOpt(string(settings.AppearanceDark), i18n.SettingsAppearanceDark),
	}, func() string { return string(p.cfg.Get().Appearance) }, func(value string) {
		p.set(func(next *settings.Settings) { next.Appearance = settings.Appearance(value) })
	})
	p.themeCards(i18n.SettingsLightTheme, false, func() string { return p.cfg.Get().LightTheme }, func(value string) {
		p.set(func(next *settings.Settings) { next.LightTheme = value })
	})
	p.themeCards(i18n.SettingsDarkTheme, true, func() string { return p.cfg.Get().DarkTheme }, func(value string) {
		p.set(func(next *settings.Settings) { next.DarkTheme = value })
	})
	p.toggleSetting(i18n.SettingsVibrancySidebar)
}

func (p *prefsState) themeCards(key i18n.Key, dark bool, current func() string, set func(string)) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Text(func() string { return i18n.T(p.language(), key) }).Style(style.FontSize(12.5),
			style.TextColor(func() style.Color { return p.app.pal.Get().Text }))
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			for _, pair := range theme.Pairs() {
				pair := pair
				th := pair.Light
				if dark {
					th = pair.Dark
				}
				card := ui.ButtonBase().Label(th.Name).KeepFocus().OnClick(func() { set(th.ID) }).Style(
					style.Width(0), style.Grow(1), style.Height(36), style.Padding(0, 8, 0, 8), style.Radius(8),
					style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8),
					style.Background(func() style.Color {
						pal := p.app.pal.Get()
						if current() == th.ID {
							return pal.Surface
						}
						return pal.WellBg
					}),
					style.BorderWidth(1),
					style.BorderColor(func() style.Color {
						if current() == th.ID {
							return p.app.pal.Get().Accent
						}
						return p.app.pal.Get().BorderSubtle
					}),
					style.Dynamic(func() style.Attr {
						if current() == th.ID {
							return style.Of()
						}
						return style.Of(style.Hover(style.Background(p.app.pal.Get().StateHover)))
					}))
				card.Children(func() {
					ui.Row().Style(style.Width(32), style.Height(22), style.Padding(0, 4, 0, 4), style.Gap(3),
						style.Radius(6), style.Background(th.Palette.Canvas), style.BorderWidth(1),
						style.BorderColor(th.Palette.Border), style.Align(style.Center),
						style.Justify(style.Center)).Children(func() {
						ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4),
							style.Background(th.Palette.Canvas), style.BorderWidth(1),
							style.BorderColor(th.Palette.Border))
						ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4),
							style.Background(th.Palette.Accent))
					})
					ui.Text(th.Name).Style(style.FontSize(11), style.Grow(1), style.NoWrap(true),
						style.TextColor(func() style.Color {
							if current() == th.ID {
								return p.app.pal.Get().Text
							}
							return p.app.pal.Get().TextSecondary
						}))
				})
			}
		})
	})
}

func (p *prefsState) typography() {
	p.choice(i18n.SettingsFontPreset, []prefsOption{
		prefsOpt(string(settings.FontSans), i18n.SettingsFontSans),
		prefsOpt(string(settings.FontSerif), i18n.SettingsFontSerif),
		prefsOpt(string(settings.FontCustom), i18n.SettingsFontCustom),
	}, func() string { return string(p.cfg.Get().FontPreset) }, func(value string) {
		p.set(func(next *settings.Settings) { next.FontPreset = settings.FontPreset(value) })
	})
	ui.Show(func() bool { return p.cfg.Get().FontPreset == settings.FontCustom }, func() {
		ui.Box().Style(style.Width(style.Fill), style.Overflow(style.Clip),
			style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
			p.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: theme.DefaultMotion().FindSlide}})).Children(func() {
			p.textField(i18n.SettingsCustomFont, p.custom, func(value string) {
				p.set(func(next *settings.Settings) { next.CustomFontFamily = value })
			})
		})
	})
	p.textField(i18n.SettingsCodeFont, p.code, func(value string) {
		p.set(func(next *settings.Settings) { next.CodeFont = value })
	})
	p.stepper(i18n.SettingsFontSize, func() string { return fmt.Sprintf("%.0f", p.cfg.Get().FontSize) },
		func() { p.set(func(next *settings.Settings) { next.FontSize = max(12, next.FontSize-1) }) },
		func() { p.set(func(next *settings.Settings) { next.FontSize = min(24, next.FontSize+1) }) })
	p.stepper(i18n.SettingsLineHeight, func() string { return fmt.Sprintf("%.2f", p.cfg.Get().LineHeight) },
		func() {
			p.set(func(next *settings.Settings) { next.LineHeight = max(1.3, math.Round((next.LineHeight-0.05)*100)/100) })
		},
		func() {
			p.set(func(next *settings.Settings) { next.LineHeight = min(2.2, math.Round((next.LineHeight+0.05)*100)/100) })
		})
	p.stepper(i18n.SettingsMaxWidth, func() string { return fmt.Sprintf("%.0f", p.cfg.Get().MaxContentWidth) },
		func() {
			p.set(func(next *settings.Settings) { next.MaxContentWidth = max(600, next.MaxContentWidth-20) })
		},
		func() {
			p.set(func(next *settings.Settings) { next.MaxContentWidth = min(900, next.MaxContentWidth+20) })
		})
	p.toggleSetting(i18n.SettingsTypewriter)
	p.toggleSetting(i18n.SettingsFocusMode)
	p.toggleSetting(i18n.SettingsMarginTickRail)
	p.toggleSetting(i18n.SettingsSpellCheck)
	p.toggleSetting(i18n.SettingsGrammarCheck)
}

func (p *prefsState) images() {
	p.choice(i18n.SettingsImagePolicy, []prefsOption{
		prefsOpt(string(settings.ImageAssets), i18n.SettingsImagePolicyAssets),
		prefsOpt(string(settings.ImageDocAssets), i18n.SettingsImagePolicyDocAssets),
		prefsOpt(string(settings.ImageKeepOriginal), i18n.SettingsImagePolicyKeep),
	}, func() string { return string(p.cfg.Get().ImageAssetPolicy) }, func(value string) {
		p.set(func(next *settings.Settings) { next.ImageAssetPolicy = settings.ImageAssetPolicy(value) })
	})
	p.choice(i18n.SettingsPDFPaper, []prefsOption{
		prefsOpt(string(settings.PaperA4), i18n.SettingsPDFA4),
		prefsOpt(string(settings.PaperLetter), i18n.SettingsPDFLetter),
	}, func() string { return string(p.cfg.Get().PDFPaperSize) }, func(value string) {
		p.set(func(next *settings.Settings) { next.PDFPaperSize = settings.PDFPaperSize(value) })
	})
	p.choice(i18n.SettingsPDFMargin, []prefsOption{
		prefsOpt("0", i18n.SettingsPDFMarginNarrow),
		prefsOpt("1", i18n.SettingsPDFMarginNormal),
		prefsOpt("2", i18n.SettingsPDFMarginWide),
	}, func() string { return strconv.Itoa(p.margin.Get()) }, func(value string) {
		next, _ := strconv.Atoi(value)
		p.margin.Set(next)
		savePrefsExtra(p.app.ctrl.store.BaseDir(), prefsExtra{PDFMargin: next})
	})
}

func shortcutSection(id keymap.CommandID) i18n.Key {
	prefix := string(id)
	switch {
	case strings.HasPrefix(prefix, "file."):
		return i18n.MenuFile
	case strings.HasPrefix(prefix, "edit."), strings.HasPrefix(prefix, "navigation."):
		return i18n.MenuEdit
	case strings.HasPrefix(prefix, "view."):
		return i18n.MenuView
	default:
		return i18n.MenuWindow
	}
}

func (p *prefsState) shortcuts() {
	commands := keymap.Default().Commands()
	sections := []i18n.Key{i18n.MenuFile, i18n.MenuEdit, i18n.MenuView, i18n.MenuWindow}
	for _, section := range sections {
		section := section
		var group []keymap.CommandDescriptor
		for _, command := range commands {
			if shortcutSection(command.ID) == section {
				group = append(group, command)
			}
		}
		if len(group) == 0 {
			continue
		}
		ui.Text(func() string { return i18n.T(p.language(), section) }).Style(style.FontSize(10.5),
			style.FontWeight(style.Medium), style.PaddingTop(8), style.PaddingBottom(2),
			style.TextColor(func() style.Color { return p.app.pal.Get().TextMuted }))
		for _, command := range group {
			command := command
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(24), style.Align(style.Center),
				style.Gap(10)).Children(func() {
				ui.Text(func() string {
					if p.language() == i18n.LangZH {
						return command.TitleZH
					}
					return command.Title
				}).Style(style.FontSize(12), style.Grow(1), style.NoWrap(true),
					style.TextColor(func() style.Color { return p.app.pal.Get().TextSecondary }))
				if strings.TrimSpace(command.Shortcut) != "" {
					renderKeycaps(p.app.pal, command.Shortcut)
				}
			})
		}
	}
}

func (p *prefsState) footer() {
	ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Align(style.Center),
		style.Justify(style.End)).Children(func() {
		label := func() string { return i18n.T(p.language(), i18n.SettingsRestoreDefaults) }
		btn := ui.ButtonBase().Label(label).KeepFocus().OnClick(p.restoreDefaults).Style(
			style.Height(26), style.Padding(0, 12, 0, 12), style.Radius(6),
			style.Background(func() style.Color { return p.app.pal.Get().Surface }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return p.app.pal.Get().Border }),
			style.Dynamic(func() style.Attr {
				pal := p.app.pal.Get()
				return style.Of(style.Hover(style.Background(pal.StateHover)),
					style.Pressed(style.Background(pal.StatePressed)))
			}))
		btn.Children(func() {
			ui.Text(label).Style(style.FontSize(11.5), style.NoWrap(true),
				style.TextColor(func() style.Color { return p.app.pal.Get().TextSecondary }))
		})
	})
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
