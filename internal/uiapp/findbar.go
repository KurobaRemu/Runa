package uiapp

import (
	"fmt"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type finderSlot struct {
	doc    *richtext.Document
	finder *richtext.Finder
}
type findBarState struct {
	open         *ui.Signal[bool]
	replaceShown *ui.Signal[bool]
	query        *ui.Signal[string]
	queryInput   ui.Element
	replacement  *ui.Signal[string]
	caseSens     *ui.Signal[bool]
	wholeWord    *ui.Signal[bool]
	regex        *ui.Signal[bool]
	rev          *ui.Signal[int]
	targetKey    string
	targetPane   string
	source       bool
	count        int
	current      int
	done         bool
	err          i18n.Key
	snapshot     findSnapshot
	shake        *ui.Animated
}

const findShakeDuration = 260 * time.Millisecond
type findSnapshot struct {
	Open    bool
	Replace bool
	Query   string
	Count   int
	Current int
	Source  bool
}
type findOptions struct{ Case, Whole, Regex bool }
func newFindBarState() findBarState {
	return findBarState{
		open: ui.NewSignal(false), replaceShown: ui.NewSignal(false), query: ui.NewSignal(""),
		replacement: ui.NewSignal(""), caseSens: ui.NewSignal(false), wholeWord: ui.NewSignal(false),
		regex: ui.NewSignal(false), rev: ui.NewSignal(0),
	}
}
func (h *windowHost) finderFor(key string, doc *richtext.Document) *richtext.Finder {
	if slot, ok := h.finders[key]; ok {
		if slot.doc == doc { return slot.finder }
		slot.finder.Close()
	}
	finder := richtext.NewFinder(doc, func() { h.finderChanged(key) })
	h.finders[key] = finderSlot{doc: doc, finder: finder}
	return finder
}
func (h *windowHost) repaintDocEditors(key string) int {
	repainted := 0
	hosts := h.App.hostsList()
	for _, win := range h.ctrl.Snapshot() {
		for _, tab := range win.Tabs {
			for _, id := range tab.Root.PaneIDs() {
				leaf := tab.Leaf(id)
				if leaf == nil || leaf.DocKey != key || leaf.Mode == shell.PaneSource { continue }
				for _, host := range hosts {
					if ed, ok := host.editors[id]; ok { ed.Repaint(); repainted++ }
				}
			}
		}
	}
	for _, host := range hosts {
		if host.win != nil {
			host.win.Invalidate()
		}
	}
	return repainted
}
func (h *windowHost) pruneFinders() {
	for key, slot := range h.finders {
		md := h.ctrl.Document(key)
		if md != nil && md.Doc == slot.doc { continue }
		slot.finder.Close()
		delete(h.finders, key)
	}
}
func (h *windowHost) closeFinders() {
	for key, slot := range h.finders { slot.finder.Close(); delete(h.finders, key) }
}
func (h *windowHost) reconcileFind() {
	h.pruneFinders()
	if !h.findOpen.Peek() { return }
	win := h.ctrl.App().Window(h.id)
	if win == nil || win.ActiveTab() == nil || win.ActiveTab().FocusedLeaf() == nil {
		h.closeFind(false)
		return
	}
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf.DocKey != h.findBar.targetKey || leaf.PaneID != h.findBar.targetPane {
		h.closeFind(false)
		return
	}
	source := leaf.Mode == shell.PaneSource
	if source == h.findBar.source {
		return
	}
	h.clearFind()
	h.findBar.source = source
	if source {
		h.findBar.regex.Set(false)
		if _, err := h.ctrl.EnsureSource(h.findBar.targetKey); err != nil {
			h.closeFind(false)
			return
		}
	}
	h.applyFind()
	h.refreshFindStatus()
	h.repaintDocEditors(h.findBar.targetKey)
}
func (h *windowHost) finderChanged(key string) {
	h.postUI(func() {
		if h.findOpen.Peek() && h.findBar.targetKey == key { h.refreshFindStatus() }
		h.repaintDocEditors(key)
		if h.win != nil { h.win.Invalidate() }
	})
}
func (h *windowHost) findTarget() (*shell.ManagedDoc, bool) {
	win := h.ctrl.App().Window(h.id)
	if win == nil { win = h.ctrl.App().ActiveWindow() }
	if win == nil || win.ActiveTab() == nil { return nil, false }
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil { return nil, false }
	md := h.ctrl.Document(leaf.DocKey)
	if md == nil || md.Doc == nil { return nil, false }
	source := leaf.Mode == shell.PaneSource && md.SourceSession() != nil && md.SourceSession().Active()
	return md, source
}
func (h *windowHost) openFind(replace bool) {
	md, source := h.findTarget()
	if md == nil { return }
	h.statsOpen.Set(false)
	if h.palette.open.Peek() { h.closePalette(false) }
	win := h.ctrl.App().Window(h.id)
	if win == nil { win = h.ctrl.App().ActiveWindow() }
	leaf := win.ActiveTab().FocusedLeaf()
	if h.findOpen.Peek() && (h.findBar.targetKey != leaf.DocKey || h.findBar.targetPane != leaf.PaneID ||
		h.findBar.source != source) {
		h.clearFind()
	}
	h.findBar.targetKey, h.findBar.targetPane = leaf.DocKey, leaf.PaneID
	h.findBar.source, h.findBar.err = source, ""
	if source { h.findBar.regex.Set(false) }
	h.findBar.replaceShown.Set(replace)
	if !h.findOpen.Peek() {
		h.findOpen.Set(true)
		if h.findBar.shake != nil {
			h.findBar.shake.Jump(0)
		}
	} else if h.findBar.queryInput.Valid() { h.findBar.queryInput.Focus() }
	h.applyFind()
	h.refreshFindStatus()
	h.publishFind()
}
func (h *windowHost) closeFind(focus bool) {
	if !h.findOpen.Peek() {
		if focus { h.focusActiveEditor() }
		return
	}
	h.clearFind()
	h.findOpen.Set(false)
	h.findBar.count, h.findBar.current, h.findBar.done = 0, 0, true
	h.findBar.err = ""
	h.publishFind()
	if focus { h.focusActiveEditor() }
}
func (h *windowHost) clearFind() {
	switch {
	case h.findBar.source:
		if session := h.sourceSession(); session != nil { session.State.CloseFind() }
	default:
		if md := h.ctrl.Document(h.findBar.targetKey); md != nil && md.Doc != nil {
			if slot, ok := h.finders[h.findBar.targetKey]; ok && slot.doc == md.Doc { slot.finder.Close() }
		}
	}
	h.findBar.rev.Set(h.findBar.rev.Peek() + 1)
	h.repaintDocEditors(h.findBar.targetKey)
}
func (h *windowHost) sourceSession() *richtext.SourceModeSession {
	md := h.ctrl.Document(h.findBar.targetKey)
	if md == nil { return nil }
	session := md.SourceSession()
	if session == nil || !session.Active() { return nil }
	return session
}
func (h *windowHost) applyFind() {
	query := h.findBar.query.Peek()
	opts := findOptions{Case: h.findBar.caseSens.Peek(), Whole: h.findBar.wholeWord.Peek(),
		Regex: h.findBar.regex.Peek()}
	h.findBar.err = ""
	if h.findBar.source {
		session := h.sourceSession()
		if session == nil { return }
		if query == "" {
			session.State.CloseFind()
			return
		}
		session.State.SetExternalFind(query, opts.Case, opts.Whole)
		return
	}
	md := h.ctrl.Document(h.findBar.targetKey)
	if md == nil || md.Doc == nil { return }
	finder := h.finderFor(h.findBar.targetKey, md.Doc)
	if query == "" {
		finder.Close()
		h.repaintDocEditors(h.findBar.targetKey)
		return
	}
	if err := finder.SetOptions(richtext.FindOptions{Query: query, CaseSensitive: opts.Case,
		WholeWord: opts.Whole, Regex: opts.Regex}); err != nil {
		finder.Close()
		h.findBar.err = i18n.FindBadPattern
		h.repaintDocEditors(h.findBar.targetKey)
		return
	}
	if current, _, _ := finder.Status(); current < 0 {
		if sel := md.Doc.SourceSelection(); sel.Anchor.Offset != sel.Caret.Offset {
			at := sel.Anchor
			if sel.Caret.Offset < at.Offset { at = sel.Caret }
			md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: at, Caret: at})
		}
		finder.Next()
	}
	h.repaintDocEditors(h.findBar.targetKey)
}
func (h *windowHost) refreshFindStatus() {
	count, current := 0, 0
	if h.findBar.source {
		if session := h.sourceSession(); session != nil {
			at, total := session.State.FindStatus()
			if total > 0 && at >= 0 { current = at + 1 }
			count, h.findBar.done = total, true
		}
	} else if md := h.ctrl.Document(h.findBar.targetKey); md != nil && md.Doc != nil {
		if slot, ok := h.finders[h.findBar.targetKey]; ok && slot.doc == md.Doc {
			at, total, done := slot.finder.Status()
			if total > 0 && at >= 0 { current = at + 1 }
			count, h.findBar.done = total, done
		}
	}
	h.findBar.count, h.findBar.current = count, current
	h.findBar.rev.Set(h.findBar.rev.Peek() + 1)
	h.publishFind()
}
func (h *windowHost) findCountText() string {
	_ = h.findBar.rev.Get()
	lang := h.ctrl.Language()
	if h.findBar.query.Peek() == "" || h.findBar.count == 0 {
		return i18n.T(lang, i18n.FindCountZero)
	}
	if !h.findBar.done && !h.findBar.source {
		return fmt.Sprintf(i18n.T(lang, i18n.FindCountPending), h.findBar.count)
	}
	if h.findBar.current <= 0 {
		return fmt.Sprintf(i18n.T(lang, i18n.FindCountUnknown), h.findBar.count)
	}
	return fmt.Sprintf(i18n.T(lang, i18n.FindCountCurrent), h.findBar.current, h.findBar.count)
}
func (h *windowHost) findCountError() bool {
	return h.findBar.err != "" || (h.findBar.query.Peek() != "" && h.findBar.count == 0 && (h.findBar.source || h.findBar.done))
}
func (h *windowHost) findNavDisabled() bool { return h.findBar.count == 0 }
func (h *windowHost) stepFind(delta int) {
	if h.findBar.query.Peek() == "" { return }
	if h.findBar.source {
		if session := h.sourceSession(); session != nil {
			if delta < 0 { session.State.FindPrevious() } else { session.State.FindNext() }
		}
	} else if md := h.ctrl.Document(h.findBar.targetKey); md != nil && md.Doc != nil {
		if slot, ok := h.finders[h.findBar.targetKey]; ok && slot.doc == md.Doc {
			if delta < 0 { slot.finder.Previous() } else { slot.finder.Next() }
		}
	}
	h.refreshFindStatus()
	if h.findBar.count == 0 && (h.findBar.done || h.findBar.source) &&
		!h.reduceMotion.Peek() && !h.capture {
		h.playFindShake()
	}
}

func (h *windowHost) ensureFindShake() *ui.Animated {
	if h.findBar.shake == nil {
		h.findBar.shake = ui.NewAnimated(0, ui.Animation{Duration: findShakeDuration})
	}
	return h.findBar.shake
}

func (h *windowHost) playFindShake() {
	amp := theme.DefaultMotion().FindShakeAmp
	h.ensureFindShake().Play([]ui.Keyframe{
		{At: 0, Value: amp},
		{At: findShakeDuration / 4, Value: -0.8 * amp},
		{At: findShakeDuration / 2, Value: 0.5 * amp},
		{At: findShakeDuration * 3 / 4, Value: -0.2 * amp},
		{At: findShakeDuration, Value: 0},
	})
}
func (h *windowHost) replaceFind(all bool) {
	if h.findBar.query.Peek() == "" { return }
	text := h.findBar.replacement.Peek()
	if h.findBar.source {
		session := h.sourceSession()
		if session == nil { return }
		changed := false
		if all { changed = session.State.FindReplaceAll(text) > 0 } else { changed = session.State.FindReplace(text) }
		if changed {
			if err := session.Sync(); err == nil {
				h.ctrl.MarkEdited(h.findBar.targetKey)
				if md := h.ctrl.Document(h.findBar.targetKey); md != nil { h.scheduleSpelling(h.findBar.targetKey, md) }
			}
		}
	} else if md := h.ctrl.Document(h.findBar.targetKey); md != nil && md.Doc != nil {
		if slot, ok := h.finders[h.findBar.targetKey]; ok && slot.doc == md.Doc {
			changed := false
			if all {
				changed = slot.finder.ReplaceAll(text) > 0
			} else {
				if at, total, _ := slot.finder.Status(); total > 0 && at < 0 { slot.finder.Next() }
				changed = slot.finder.Replace(text)
			}
			if changed { h.ctrl.RichChanged(h.findBar.targetKey) }
		}
	}
	h.refreshFindStatus()
}
func (h *windowHost) toggleFindOption(which int) {
	switch which {
	case 0: h.findBar.caseSens.Set(!h.findBar.caseSens.Peek())
	case 1: h.findBar.wholeWord.Set(!h.findBar.wholeWord.Peek())
	case 2:
		if !h.findBar.source { h.findBar.regex.Set(!h.findBar.regex.Peek()) }
	}
	h.applyFind()
	h.refreshFindStatus()
}

func (h *windowHost) findOverlay() {
	m := theme.DefaultMotion()
	shake := h.ensureFindShake()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if h.findOpen.Peek() { h.closeFind(true) }
	})
	ui.Watch(func() string { return h.findBar.query.Get() }, func(string, string) {
		h.applyFind()
		h.refreshFindStatus()
	})
	ui.Watch(func() findOptions {
		return findOptions{Case: h.findBar.caseSens.Get(), Whole: h.findBar.wholeWord.Get(),
			Regex: h.findBar.regex.Get()}
	}, func(findOptions, findOptions) {
		h.applyFind()
		h.refreshFindStatus()
	})
	ui.Show(h.findBar.open, func() {
		ui.Column().Style(style.Position(style.Absolute), style.Right(16), style.Top(10),
			style.Width(func() float32 {
				if h.findBar.replaceShown.Get() { return 484 }
				return 438
			}), style.Gap(4), style.Padding(8), style.Radius(h.metrics.RadiusModal),
			style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
			style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationPopover) }),
			style.Overflow(style.Clip),
			style.Enter(style.Opacity(0), style.Y(-10)),
			style.Exit(style.Opacity(0), style.Y(-10)),
			style.X(func() float32 { return shake.Get() }),
			h.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.FindSlide}, Opacity: true, Pose: true})).Children(func() {
			h.findQueryRow()
			ui.Show(h.findBar.replaceShown, func() {
				ui.Box().Style(style.Overflow(style.Clip),
					style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
					h.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.FindSlide}})).Children(func() {
					h.findReplaceRow()
				})
			})
			ui.Dynamic(func() {
				_ = h.findBar.rev.Get()
				if h.findBar.err != "" {
					ui.Text(i18n.T(h.ctrl.Language(), h.findBar.err)).Style(style.FontSize(10.5),
						style.TextColor(func() style.Color { return h.pal.Get().SpellError }))
				}
			})
		})
	})
}
func (h *windowHost) findQueryRow() {
	m := theme.DefaultMotion()
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4)).Children(func() {
		ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.Shrink(0),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		input := ui.TextInput(h.findBar.query).
			Placeholder(i18n.T(lang, i18n.DialogFindPlaceholder)).
			OnTextKey(func(key ui.TextKey) bool {
				switch key.Key {
				case ui.KeyEscape:
					h.closeFind(true)
					return true
				case ui.KeyEnter:
					if key.Mods&ui.Shift != 0 { h.stepFind(-1) } else { h.stepFind(1) }
					return true
				}
				return false
			})
		input.Label(i18n.T(lang, i18n.CommandFind)).AutoFocus()
		input.Style(style.Grow(1), style.Height(24), style.FontSize(13), style.Padding(0, 4, 0, 4),
			style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent),
			style.Focused(style.BorderColor(style.Transparent)), style.FocusVisible(style.BorderColor(style.Transparent)))
		h.findBar.queryInput = input.Element
		ui.Dynamic(func() {
			_ = h.findBar.rev.Get()
			h.findOptionButton(i18n.FindCaseSensitive, i18n.FindCaseShort, h.findBar.caseSens.Get(), 0)
			h.findOptionButton(i18n.FindWholeWord, i18n.FindWholeShort, h.findBar.wholeWord.Get(), 1)
			if !h.findBar.source {
				h.findOptionButton(i18n.FindRegex, i18n.FindRegexShort, h.findBar.regex.Get(), 2)
			}
		})
		ui.Text(func() string { return h.findCountText() }).Style(style.FontSize(11),
			style.FontFeatures("tnum"), style.MinWidth(42),
			style.TextColor(func() style.Color {
				_ = h.findBar.rev.Get()
				if h.findCountError() {
					return h.pal.Get().SpellError
				}
				return h.pal.Get().TextMuted
			})).ContentTransition(ui.ContentTransition{
			Numeric: true, Animation: ui.Animation{Duration: m.DigitRoll},
		})
		ui.Row().Style(style.Shrink(0), style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Dynamic(func() {
				_ = h.findBar.rev.Get()
				disabled := h.findNavDisabled()
				ui.Row().Style(style.Shrink(0), style.Align(style.Center), style.Gap(4)).Children(func() {
					h.findIconButtonState(iconChevronUp, i18n.FindPrevious, nil, disabled, func() { h.stepFind(-1) })
					h.findIconButtonState(iconChevronDown, i18n.FindNext, nil, disabled, func() { h.stepFind(1) })
				})
			})
			h.findIconButton(iconChevronRight, i18n.FindToggleReplace, func() float32 {
				if h.findBar.replaceShown.Get() { return 90 }
				return 0
			}, func() {
				next := !h.findBar.replaceShown.Peek()
				h.findBar.replaceShown.Set(next)
				h.publishFind()
				if !next && h.findBar.queryInput.Valid() {
					h.findBar.queryInput.Focus()
				}
			})
			h.findIconButton(iconClose, i18n.FindClose, nil, func() { h.closeFind(true) })
		})
	})
}
func (h *windowHost) findIconButton(icon *ui.SVG, key i18n.Key, rotation func() float32, fn func()) {
	h.findIconButtonState(icon, key, rotation, false, fn)
}
func (h *windowHost) findIconButtonState(icon *ui.SVG, key i18n.Key, rotation func() float32, disabled bool, fn func()) {
	m := theme.DefaultMotion()
	tip := i18n.T(h.ctrl.Language(), key)
	opacity := float32(1)
	if disabled {
		opacity = 0.38
	}
	button := ui.ButtonBase().Label(tip).Tooltip(tip).KeepFocus().OnClick(fn).Style(style.Width(22),
		style.Height(22), style.Shrink(0), style.Radius(h.metrics.RadiusInner), style.Align(style.Center),
		style.Justify(style.Center), style.Background(style.Transparent), style.Opacity(opacity),
		h.animateAttr(h.hoverAnim()),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(22))),
			)
		}))
	button.Disabled(disabled)
	button.Children(func() {
		iconStyle := []style.Attr{
			style.Width(9), style.Height(9),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }),
		}
		if rotation != nil {
			iconStyle = append(iconStyle, style.Rotate(rotation),
				h.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.ChevronRotate}, Pose: true}))
		}
		ui.Icon(icon).Style(iconStyle...)
	})
}
func (h *windowHost) findOptionButton(name, short i18n.Key, active bool, which int) {
	lang := h.ctrl.Language()
	label := i18n.T(lang, name)
	button := ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().OnClick(func() {
		h.toggleFindOption(which)
	}).Style(style.Height(20), style.MinWidth(24), style.Padding(0, 5, 0, 5), style.Radius(5),
		style.BorderWidth(1),
		style.Background(func() style.Color {
			if active { return h.pal.Get().AccentTintBg }
			return style.Transparent
		}),
		style.BorderColor(func() style.Color {
			if active { return h.pal.Get().AccentTintBorder }
			return style.Transparent
		}),
		h.animateAttr(h.hoverAnim()),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			hover := pal.StateHover
			if active {
				hover = pal.AccentTintHover
			}
			return style.Of(
				style.Hover(style.Background(hover)),
				style.Pressed(style.Background(hover), style.Scale(h.pressScale(24))),
			)
		}))
	button.Children(func() {
		ui.Text(i18n.T(lang, short)).Style(style.FontSize(10.5), style.TextColor(func() style.Color {
			if active { return h.pal.Get().Accent }
			return h.pal.Get().TextMuted
		}))
	})
}
func (h *windowHost) findReplaceRow() {
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4)).Children(func() {
		ui.Box().Style(style.Width(13), style.Height(1), style.Shrink(0))
		input := ui.TextInput(h.findBar.replacement).
			Placeholder(i18n.T(lang, i18n.FindReplacePlaceholder)).
			OnTextKey(func(key ui.TextKey) bool {
				switch key.Key {
				case ui.KeyEscape:
					h.closeFind(true)
					return true
				case ui.KeyEnter:
					h.replaceFind(false)
					return true
				}
				return false
			})
		input.Label(i18n.T(lang, i18n.FindReplacePlaceholder))
		input.Style(style.Grow(1), style.Height(24), style.FontSize(13), style.Padding(0, 4, 0, 4),
			style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent),
			style.Focused(style.BorderColor(style.Transparent)), style.FocusVisible(style.BorderColor(style.Transparent)))
		h.findTextButton(i18n.DialogReplace, func() { h.replaceFind(false) })
		h.findTextButton(i18n.DialogReplaceAll, func() { h.replaceFind(true) })
	})
}
func (h *windowHost) findTextButton(key i18n.Key, fn func()) {
	label := i18n.T(h.ctrl.Language(), key)
	button := ui.ButtonBase().Label(label).KeepFocus().OnClick(fn).Style(style.Height(22),
		style.Padding(0, 8, 0, 8), style.Radius(h.metrics.RadiusInner),
		style.Background(func() style.Color { return h.pal.Get().AccentTintBg }),
		style.BorderWidth(1),
		style.BorderColor(func() style.Color { return h.pal.Get().AccentTintBorder }),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			hover := style.Background(pal.AccentTintHover)
			border := style.BorderColor(pal.Accent.Alpha(0.45))
			return style.Of(style.Hover(hover, border), style.Pressed(hover, border))
		}))
	button.Children(func() {
		ui.Text(label).Style(style.FontSize(11),
			style.TextColor(func() style.Color { return h.pal.Get().Accent }))
	})
}
func (h *windowHost) publishFind() {
	snap := findSnapshot{Open: h.findOpen.Peek(), Replace: h.findBar.replaceShown.Peek(),
		Query: h.findBar.query.Peek(), Count: h.findBar.count, Current: h.findBar.current,
		Source: h.findBar.source}
	h.debugMu.Lock()
	h.findBar.snapshot = snap
	h.debugMu.Unlock()
}
func (h *windowHost) findBarDebug() map[string]any {
	h.debugMu.Lock()
	snap := h.findBar.snapshot
	h.debugMu.Unlock()
	return map[string]any{"open": snap.Open, "replace": snap.Replace, "query": snap.Query,
		"count": snap.Count, "current": snap.Current, "source": snap.Source}
}
