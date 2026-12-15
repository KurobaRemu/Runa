package uiapp

import (
	"fmt"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	"strings"
	"unicode"
)

const paneHeaderHeight float32 = 26

func (h *windowHost) panelAnim() style.Attr {
	m := theme.DefaultMotion()
	return h.animateAttr(&ui.Transition{
		Animation: ui.Animation{Spring: theme.SettleSpring(m.Panel, m.PanelBounce)},
	})
}

func (h *windowHost) workspace(win *shell.WindowState, tab *shell.TabState) {
	if tab == nil || tab.Root == nil {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		return
	}
	h.split(win, tab, tab.Root, false)
}

func (h *windowHost) split(win *shell.WindowState, tab *shell.TabState, node *shell.SplitNode, inSplit bool) {
	if node.IsBranch() {
		ratio := ui.NewSignal(node.Ratio * 100)
		h.persistSplitRatio(node, ratio)
		first := func() { h.split(win, tab, node.First, true) }
		second := func() { h.split(win, tab, node.Second, true) }
		if node.Axis == shell.SplitVertical {
			ui.SplitVerticalPercent(ratio, first, second).Reset(50).Style(style.Width(style.Fill), style.Height(style.Fill),
				style.Overflow(style.Clip), style.Enter(style.Collapse(true)), h.panelAnim())
		} else {
			ui.SplitPercent(ratio, first, second).Reset(50).Style(style.Width(style.Fill), style.Height(style.Fill),
				style.Overflow(style.Clip), style.Enter(style.Collapse(true)), h.panelAnim())
		}
		return
	}
	h.leaf(win, tab, node, inSplit)
}

func (h *windowHost) leaf(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode, inSplit bool) {
	md := h.ctrl.Document(leaf.DocKey)
	if md == nil {
		return
	}
	attrs := []style.Attr{style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Background(h.canvasColor())}
	if inSplit {
		attrs = append(attrs, style.Enter(style.Collapse(true)), h.panelAnim())
	}
	ui.Column().Style(attrs...).Children(func() {
		if len(tab.Root.PaneIDs()) > 1 {
			h.paneHeader(win, tab, leaf)
		}
		if leaf.Mode == shell.PaneSource {
			session := md.SourceSession()
			if session == nil {
				return
			}
			_ = h.ctrl.BindSource(leaf.DocKey, func() { h.bump(h.metaRev); h.scheduleSpelling(leaf.DocKey, md) })
			h.configureSourceSession(leaf.DocKey, session)
			session.OnPasteImage = func() bool { return h.handleImagePaste(leaf.DocKey, shell.PaneSource) }
			var view ui.Element
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
				style.Background(h.canvasColor()), style.Padding(10, 20, 10, 20)).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress {
					h.focusLeaf(win, tab, leaf)
					view.Focus()
				}
			}).Children(func() {
				view = session.View().OnKey(func(ev ui.KeyEvent) bool {
					if ev.Mods == 0 && ev.Key == ui.KeyEscape && h.closeTopOverlay() {
						return true
					}
					return h.ctrl.HandleImagePasteKey(leaf.DocKey, leaf.Mode, ev.Key, ev.Mods)
				}).Style(style.Width(style.Fill), style.Height(style.Fill))
				view.DrawOver(func(_ *ui.Painter, _ ui.Rect) {
					source := md.Doc.Source()
					pos := session.State.CursorPos()
					caret := sourceCursorOffset(source, pos.Line, pos.Col)
					scrollY, viewportHeight := session.State.ScrollY(), session.State.ViewportHeight()
					headings := md.Doc.Outline()
					heading := activeHeading(headings, source, caret)
					offset := caret
					if scrollY > 0.5 {
						prev := h.scrollSpyHeading
						if h.scrollSpyTarget != leaf.PaneID {
							prev = -1
						}
						heading = scrollSpySourceHeading(headings, prev, source, scrollY, viewportHeight, session.State.LineTop)
						if heading >= 0 && heading < len(headings) {
							offset = headings[heading].SourceStart
						} else {
							heading = activeHeading(headings, source, caret)
						}
					}
					h.scheduleScrollState(win, tab, leaf, scrollY > 0.5, offset, heading)
				})
				h.editors[leaf.PaneID] = view
				h.sourceEditors[leaf.PaneID] = true
				ui.Effect(func() {
					if view.Focused() {
						h.focusLeaf(win, tab, leaf)
					}
				})
				ui.Effect(func() { h.ensureSpellCheck(leaf.DocKey, md) })
				if !h.overlayOpen() {
					if focused := tab.FocusedLeaf(); focused != nil && focused.PaneID == leaf.PaneID {
						view.AutoFocus()
					}
				}
			})
			return
		}
		lang, typ := h.ctrl.Language(), h.ctrl.Typography()
		padX := float32(56)
		if len(tab.Root.PaneIDs()) > 1 {
			padX = 24
		}
		imageSource := h.ctrl.ImageSource(leaf.DocKey)
		var images richtext.ImageSource
		if imageSource != nil {
			images = imageSource
		}
		var ed ui.Element
		canvas := ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
			style.Align(style.Center), style.Background(h.canvasColor()))
		canvas.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress {
				return
			}
			h.focusLeaf(win, tab, leaf)
			ed.Focus()
		}).OnFileDrop(func(files []string) { h.ctrl.handleFileDrop(leaf.DocKey, leaf.Mode, files) }).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(typ.MaxContentWidth+2*padX), style.Height(style.Fill),
				style.Padding(34, padX, 26, padX)).Children(func() {
				ed = ui.Untrack(func() ui.Element {
					return richtext.EditorBase(md.Doc, richtext.EditorOptions{
						Label: i18n.T(lang, i18n.SettingsTypography), Placeholder: i18n.T(lang, i18n.EmptyPlaceholder),
						Font: ui.Font{Family: typ.FontFamily, Size: typ.FontSize, Lang: string(lang)}, Theme: h.rt,
						Typewriter: h.typewriter.Peek(), FocusMode: h.focus.Peek(), FocusDimColor: style.LightDark(h.pair.Light.Palette.Canvas, h.pair.Dark.Palette.Canvas),
						NoScrollbar: true,
						Images:      images, Invalidate: h.invalidateEditor,
						OnKey: func(key ui.Key, mods ui.Modifiers) bool {
							if mods == 0 && key == ui.KeyEscape && h.closeTopOverlay() {
								return true
							}
							return h.ctrl.HandleImagePasteKey(leaf.DocKey, leaf.Mode, key, mods)
						},
						OnPasteImage: func() bool { return h.handleImagePaste(leaf.DocKey, shell.PaneWYSIWYG) },
						Finder:       h.finderFor(leaf.DocKey, md.Doc),
						OnChange:     func() { h.ctrl.RichChanged(leaf.DocKey); h.scheduleSpelling(leaf.DocKey, md) },
						OnLink:       func(raw string) { _ = h.ctrl.OpenRelativeLink(raw, md.BaseDir) },
						Spelling:     h.spellingOptions(leaf.DocKey, md),
						OnViewport: func(v richtext.Viewport) {
							if imageSource != nil {
								imageSource.SetViewport(v)
							}
							if v.Rect.H > 0 {
								h.lastViewportH = v.Rect.H
							}
							fallback := md.Doc.SourceSelection().Caret.Offset
							headings := md.Doc.Outline()
							source := md.Doc.Source()
							scrolled := v.Scroll > 0.5
							heading := activeHeading(headings, source, fallback)
							offset := fallback
							if scrolled {
								prev := h.scrollSpyHeading
								if h.scrollSpyTarget != leaf.PaneID {
									prev = -1
								}
								heading = scrollSpyViewportHeading(headings, prev, v)
								if heading >= 0 && heading < len(headings) {
									offset = headings[heading].SourceStart
								} else {
									heading = activeHeading(headings, source, fallback)
								}
							}
							h.scheduleScrollState(win, tab, leaf, scrolled, offset, heading)
						},
					})
				}).Style(style.Width(style.Fill), style.Height(style.Fill))
				ed.DrawOver(func(_ *ui.Painter, _ ui.Rect) {
					if h.scrolled.Peek() || (h.scrollPostPending && h.scrollPending) {
						return
					}
					caret := md.Doc.SourceSelection().Caret.Offset
					if caret == h.scrollSpyOffset && h.scrollSpyTarget == leaf.PaneID {
						return
					}
					heading := activeHeading(md.Doc.Outline(), md.Doc.Source(), caret)
					h.scheduleScrollState(win, tab, leaf, false, caret, heading)
				})
				h.editors[leaf.PaneID] = ed
				delete(h.sourceEditors, leaf.PaneID)
				ui.Effect(func() {
					if ed.Focused() {
						h.focusLeaf(win, tab, leaf)
					}
				})
				ui.Effect(func() { h.ensureSpellCheck(leaf.DocKey, md) })
				if !h.overlayOpen() {
					if focused := tab.FocusedLeaf(); focused != nil && focused.PaneID == leaf.PaneID {
						ed.AutoFocus()
					}
				}
			})
		})
	})
}

func (h *windowHost) invalidateEditor() {
	h.App.mu.Lock()
	win, ctx := h.win, h.ctx
	h.App.mu.Unlock()
	if win != nil {
		win.Invalidate()
		return
	}
	if ctx != nil {
		ctx.Post(func() {})
	}
}

func (h *windowHost) paneHeader(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode) {
	ui.Dynamic(func() {
		_ = h.metaRev.Get()
		lang := h.ctrl.Language()
		md := h.ctrl.Document(leaf.DocKey)
		title := ""
		if md != nil {
			title = md.Title()
		}
		mode := i18n.ToolbarPreview
		if leaf.Mode == shell.PaneSource {
			mode = i18n.ToolbarSourceMode
		}
		focused := tab.FocusedPaneID == leaf.PaneID
		bg := func() style.Color {
			if focused {
				return h.pal.Get().Surface
			}
			return h.pal.Get().Canvas
		}
		fg := func() style.Color {
			if focused {
				return h.pal.Get().Text
			}
			return h.pal.Get().TextMuted
		}
		accent := func() style.Color {
			if focused {
				return h.pal.Get().ActivePaneAccent
			}
			return style.Transparent
		}
		closeTip := i18n.T(lang, i18n.PaneClose)
		ui.Row().Style(style.Width(style.Fill), style.Height(paneHeaderHeight), style.Shrink(0), style.Align(style.Center),
			style.Background(bg), style.BorderWidth(0, 0, 1, 0),
			style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle })).KeepFocus().OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				h.focusLeaf(win, tab, leaf)
				if ed, ok := h.editors[leaf.PaneID]; ok {
					ed.Focus()
				}
			}
		}).Children(func() {
			ui.Box().Style(style.Width(2), style.Height(style.Fill), style.Shrink(0), style.Background(accent))
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(6),
				style.Padding(0, 8, 0, 8)).Children(func() {
				ui.Text(title).Style(style.FontSize(11), style.SingleLine(true), style.Grow(1), style.TextColor(fg),
					style.FontWeight(func() style.Weight {
						if focused {
							return style.Medium
						}
						return style.Regular
					}))
				ui.Text(i18n.T(lang, mode)).Style(style.FontSize(10), style.NoWrap(true), style.Shrink(0),
					style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
				closeBtn := ui.ButtonBase().Label(closeTip).Tooltip(closeTip).KeepFocus().OnClick(func() {
					h.closePane(win, tab, leaf)
				}).Style(style.Width(20), style.Height(20), style.Shrink(0), style.Radius(h.metrics.RadiusInner),
					style.Align(style.Center), style.Justify(style.Center), style.Background(style.Transparent),
					h.animateAttr(h.hoverAnim()),
					style.Dynamic(func() style.Attr {
						pal := h.pal.Get()
						return style.Of(
							style.Hover(style.Background(pal.StateHover)),
							style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(20))),
						)
					}))
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(style.Width(10), style.Height(10),
						style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
				})
			})
		})
	})
}

func (h *windowHost) wordBadge(source string) {
	text := wordBadgeText(h.ctrl.Language(), source)
	ui.ButtonBase().Label(text).Tooltip(i18n.T(h.ctrl.Language(), i18n.StatsTitle)).KeepFocus().OnClick(func() {
		next := !h.statsOpen.Peek()
		h.statsOpen.Set(next)
		if !next {
			h.focusActiveEditor()
		}
	}).Style(style.Position(style.Absolute), style.Right(16), style.Bottom(10), style.Height(26),
		style.Padding(0, 10, 0, 10), style.Radius(999), style.Align(style.Center),
		style.Background(func() style.Color { return h.pal.Get().WordBadgeBg }), style.BorderWidth(1),
		style.BorderColor(func() style.Color { return h.pal.Get().BorderSubtle }),
		style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationControl) }),
		h.animateAttr(h.hoverAnim()),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(110))),
			)
		})).Children(func() {
		ui.Text(text).Style(style.FontSize(11.5), style.FontFeatures("tnum"),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }), style.NoWrap(true))
	})
}

func wordBadgeText(lang i18n.Lang, source string) string {
	words, minutes := wordStats(source)
	if words == 0 {
		return i18n.T(lang, i18n.StatusWordCountZero)
	}
	return fmt.Sprintf(i18n.T(lang, i18n.StatusWordCount), words, minutes)
}

func wordStats(source string) (int, int) {
	words, inWord := 0, false
	for _, r := range source {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			words, inWord = words+1, false
		case unicode.IsLetter(r), unicode.IsDigit(r):
			if !inWord {
				words++
				inWord = true
			}
		default:
			inWord = false
		}
	}
	minutes := (words + 299) / 300
	if minutes < 1 {
		minutes = 1
	}
	return words, minutes
}

func (h *windowHost) toast() {
	key := h.ctrl.Notice()
	if key == "" {
		return
	}
	top := func() float32 {
		bar := h.ctx.TitleBar().Get()
		return max(bar.Height, h.metrics.TitleBarHeight) + 8
	}
	ui.Row().Style(style.Position(style.Absolute), style.Top(top), style.Left(0), style.Right(0),
		style.Justify(style.Center)).PassThrough(true).Children(func() {
		ui.Row().Style(style.Padding(1), style.Radius(h.metrics.RadiusModal),
			style.Background(func() style.Color { return h.pal.Get().ElevatedHighlight }),
			style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationToast) })).Children(func() {
			ui.Row().Style(style.Padding(6, 12, 6, 12), style.Radius(h.metrics.RadiusModal-1), style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
				style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }), style.Align(style.Center),
				style.Gap(6)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(func() style.Color { return h.pal.Get().Accent }), style.Shrink(0))
				ui.Text(i18n.T(h.ctrl.Language(), key)).Style(style.FontSize(12), style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }), style.NoWrap(true))
			})
		})
	})
}

func headingTitle(h richtext.HeadingItem) string { return strings.TrimSpace(h.Text) }

func (h *windowHost) focusLeaf(win *shell.WindowState, tab *shell.TabState, leaf *shell.SplitNode) {
	if win == nil || tab == nil || leaf == nil || tab.FocusedPaneID == leaf.PaneID {
		return
	}
	if h.ctrl.App().FocusPane(win.ID, tab.ID, leaf.PaneID) == nil {
		h.lastActiveTabID, h.lastActivePaneID, h.lastActiveMode = tab.ID, leaf.PaneID, leaf.Mode
		h.resetScrollState()
		h.bump(h.metaRev)
	}
}

func (h *windowHost) configureSourceSession(key string, session *richtext.SourceModeSession) {
	if session == nil || !session.Active() {
		return
	}
	typ := h.ctrl.Typography()
	session.State.Whitespace = editor.WhitespaceNone
	session.State.Font = editor.Font{Family: typ.CodeFont, Size: max(typ.FontSize*0.88, 12)}
	session.State.LineHeight = typ.LineHeight
	session.State.Theme = h.theme.ToEditorTheme()
	session.State.ContextMenu = func(m *ui.Menu) { h.sourceSpellingMenu(m, key, session) }
	h.applySpellingDiagnostics(key, session)
}

// jumpActiveDocument moves the focused pane to a source offset or line.
// WYSIWYG selects the source point in the rich document; source mode moves
// its editor caret and centers the target line.
func (h *windowHost) jumpActiveDocument(key string, sourceOffset, paragraphIdx, line1Based int) {
	md := h.ctrl.Document(key)
	if md == nil || md.Doc == nil {
		return
	}
	source := md.Doc.Source()
	lineJump := sourceOffset < 0
	if sourceOffset < 0 && line1Based > 0 {
		sourceOffset = lineOffset(source, line1Based)
	}
	if paragraphIdx < 0 && sourceOffset >= 0 {
		paragraphIdx = paragraphAtSource(md.Doc, sourceOffset)
	}
	win := h.ctrl.App().Window(h.id)
	if win == nil {
		win = h.ctrl.App().ActiveWindow()
	}
	var leaf *shell.SplitNode
	if win != nil && win.ActiveTab() != nil {
		leaf = win.ActiveTab().FocusedLeaf()
	}
	if leaf != nil && leaf.DocKey == key && leaf.Mode == shell.PaneSource {
		session, err := h.ctrl.EnsureSource(key)
		if err == nil {
			line0, col := sourceLineColumn(source, sourceOffset)
			if line1Based > 0 {
				line0 = line1Based - 1
			}
			session.State.GoTo(editor.Pos{Line: max(0, line0), Col: max(0, col)})
			if !lineJump {
				if vh := session.State.ViewportHeight(); vh > 0 {
					targetY := max(float64(0), session.State.LineTop(max(0, line0))-vh*float64(theme.DefaultMotion().ScrollSpyRatio))
					session.State.SetScrollY(targetY)
				}
			}
			h.syncScrollSpy(md, leaf.PaneID, sourceOffset, md.Doc.Outline())
			if ed, ok := h.editors[leaf.PaneID]; ok {
				ed.Focus()
			}
			h.invalidateEditor()
			h.bump(h.metaRev)
			return
		}
	}
	if sourceOffset < 0 {
		return
	}
	point := richtext.SourcePoint{Offset: sourceOffset}
	md.Doc.SetSourceSelection(richtext.SourceSelection{Anchor: point, Caret: point})
	if paragraphIdx >= 0 {
		if lineJump {
			md.Doc.ScrollToParagraph(paragraphIdx, richtext.ScrollNearest)
		} else {
			md.Doc.ScrollToParagraph(paragraphIdx, richtext.ScrollStart)
			if h.lastViewportH > 0 {
				md.Doc.ScrollBy(-h.lastViewportH * theme.DefaultMotion().ScrollSpyRatio)
			}
		}
	}
	paneID := ""
	if leaf != nil {
		paneID = leaf.PaneID
	}
	h.syncScrollSpy(md, paneID, sourceOffset, md.Doc.Outline())
	h.focusActiveEditor()
	h.bump(h.metaRev)
}

func sourceLineColumn(source string, offset int) (line, col int) {
	offset = max(0, min(offset, len(source)))
	line = strings.Count(source[:offset], "\n")
	start := strings.LastIndexByte(source[:offset], '\n') + 1
	return line, offset - start
}

func (h *windowHost) refreshSourceSessions() {
	for _, win := range h.ctrl.Snapshot() {
		for _, tab := range win.Tabs {
			for _, id := range tab.Root.PaneIDs() {
				leaf := tab.Leaf(id)
				if leaf == nil || leaf.Mode != shell.PaneSource {
					continue
				}
				md := h.ctrl.Document(leaf.DocKey)
				if md == nil {
					continue
				}
				if session := md.SourceSession(); session != nil && session.Active() {
					h.configureSourceSession(leaf.DocKey, session)
				}
			}
		}
	}
}

func (a *App) refreshSourceSessions() {
	for _, host := range a.hostsList() {
		host.refreshSourceSessions()
	}
}

func (h *windowHost) persistSplitRatio(node *shell.SplitNode, ratio *ui.Signal[float32]) {
	if node == nil || ratio == nil {
		return
	}
	ui.Effect(func() {
		next := max(float32(0.15), min(float32(0.85), ratio.Get()/100))
		if next == node.Ratio {
			return
		}
		node.Ratio = next
		h.ctrl.Persist()
	})
}
