package uiapp

import (
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/tour"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sourceStats struct {
	cjk, english, characters, lines int
	ending                          string
}

func measureSource(source string) sourceStats {
	stats := sourceStats{ending: "LF"}
	if strings.Contains(source, "\r\n") {
		stats.ending = "CRLF"
	}
	if source != "" {
		stats.lines = 1 + strings.Count(source, "\n")
	}
	inEnglish := false
	for _, r := range source {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			stats.cjk++
			inEnglish = false
		case unicode.IsLetter(r), unicode.IsDigit(r):
			if !inEnglish {
				stats.english++
				inEnglish = true
			}
		default:
			inEnglish = false
		}
		if r != '\n' && r != '\r' {
			stats.characters++
		}
	}
	return stats
}

func (h *windowHost) glass(radius float32) []style.Attr {
	return []style.Attr{
		style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
		style.BorderWidth(1),
		style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
		style.Radius(radius),
		style.Shadow(func() []style.BoxShadow {
			return h.pal.Get().Shadows(theme.ElevationPopover)
		}),
	}
}

func (h *windowHost) closeStats() {
	if !h.statsOpen.Peek() {
		return
	}
	h.statsOpen.Set(false)
	h.focusActiveEditor()
}

func (h *windowHost) toastViewport(v ui.Element) {
	top := func() float32 {
		bar := h.ctx.TitleBar().Get()
		return max(bar.Height, h.metrics.TitleBarHeight) + 8
	}
	v.Style(style.Position(style.Absolute), style.Top(top), style.Left(0), style.Right(0),
		style.Align(style.Center), style.Gap(6))
	v.PassThrough(true)
}

func (h *windowHost) toastView(t ui.ToastParts) {
	m := theme.DefaultMotion()
	t.Root.Style(style.Radius(h.metrics.RadiusModal),
		style.Background(func() style.Color { return h.pal.Get().ElevatedBg }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().ElevatedBorder }),
		style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationToast) }),
		style.Overflow(style.Clip),
		style.Enter(style.Opacity(0), style.Y(-10)),
		style.Exit(style.Opacity(0), style.Y(-8)),
		h.animateAttr(&ui.Transition{
			Animation: ui.Animation{Duration: m.PopoverOpen}, ExitDuration: m.PopoverClose, Opacity: true, Pose: true,
		}))
	t.Root.Children(func() {
		dot := func() style.Color {
			if t.Type == "error" {
				return h.pal.Get().SpellError
			}
			return h.pal.Get().Accent
		}
		ui.Row().Style(style.Padding(6, 12, 6, 12), style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(dot), style.Shrink(0))
			ui.Text(t.Title).Style(style.FontSize(12), style.NoWrap(true),
				style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
			if t.Description != "" {
				ui.Text(t.Description).Style(style.FontSize(11.5), style.NoWrap(true),
					style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
			}
			if t.Action != "" {
				action := t.ActionButton().Style(style.Height(22), style.Padding(0, 8, 0, 8),
					style.Shrink(0), style.Radius(h.metrics.RadiusInner),
					style.Background(func() style.Color { return h.pal.Get().AccentTintBg }),
					style.BorderWidth(1),
					style.BorderColor(func() style.Color { return h.pal.Get().AccentTintBorder }),
					h.animateAttr(h.hoverAnim()),
					style.Dynamic(func() style.Attr {
						pal := h.pal.Get()
						hover := style.Background(pal.AccentTintHover)
						border := style.BorderColor(pal.Accent.Alpha(0.45))
						return style.Of(style.Hover(hover, border), style.Pressed(hover, border))
					}))
				action.Children(func() {
					ui.Text(t.Action).Style(style.FontSize(11.5), style.NoWrap(true),
						style.TextColor(func() style.Color { return h.pal.Get().Accent }))
				})
			}
		})
	})
}

func (h *windowHost) pushNotice() {
	key, seq := h.ctrl.NoticeState()
	if key == "" || seq == h.lastNoticeSeq {
		return
	}
	h.lastNoticeSeq = seq
	if h.ctx == nil {
		return
	}
	toastType := ""
	switch key {
	case i18n.StatusImageSaveFailed, i18n.StatusRenameFailed, i18n.StatusExportFailed:
		toastType = "error"
	}
	h.ctx.AddToast(ui.Toast{
		ID: fmt.Sprintf("notice-%d", seq), Title: i18n.T(h.ctrl.Language(), key),
		Type: toastType, Timeout: theme.DefaultMotion().ToastDuration,
	})
}

// closeTopOverlay closes the topmost transient surface. The rich editor
// consumes a bare Escape before shortcuts see it, so its OnKey calls this.
func (h *windowHost) closeTopOverlay() bool {
	switch {
	case h.palette.open.Peek():
		h.closePalette(true)
	case h.statsOpen.Peek():
		h.closeStats()
	case h.cliOpen.Peek():
		h.cliOpen.Set(false)
	case h.renaming.Peek():
		h.cancelRename()
	case h.treeRenameRel.Peek() != "":
		h.cancelTreeRename()
	case h.findBar.open.Peek():
		h.closeFind(true)
	default:
		return false
	}
	return true
}

func (h *windowHost) statsPanel(panel ui.Element) {
	m := theme.DefaultMotion()
	panel.Style(append([]style.Attr{
		style.Width(238), style.Padding(11),
		style.Enter(style.Opacity(0), style.Y(m.PopoverOffsetY), style.Scale(0.96)),
		style.Exit(style.Opacity(0), style.Y(m.PopoverOffsetY), style.Scale(0.96)),
		h.animateAttr(&ui.Transition{
			Flip:         true,
			Animation:    ui.Animation{Spring: theme.SettleSpring(m.PopoverOpen, m.PaletteBounce)},
			ExitDuration: m.PopoverClose, Opacity: true, Pose: true,
		}),
	}, h.glass(12)...)...)
	panel.Children(func() {
		ui.Dynamic(func() {
			_ = h.metaRev.Get()
			_ = h.activeTabID.Get()
			win := h.liveWin()
			md := h.activeDoc(win)
			if md == nil || md.Doc == nil {
				return
			}
			lang := h.ctrl.Language()
			stats := measureSource(md.Doc.Source())
			ui.Text(i18n.T(lang, i18n.StatsTitle)).Style(style.FontSize(12.5), style.FontWeight(600),
				style.TextColor(func() style.Color { return h.pal.Get().Text }))
			ui.Column().Style(style.Width(style.Fill), style.Gap(3), style.PaddingTop(7)).Children(func() {
				h.statRow(lang, i18n.StatsCJK, strconv.Itoa(stats.cjk))
				h.statRow(lang, i18n.StatsEnglish, strconv.Itoa(stats.english))
				h.statRow(lang, i18n.StatsCharacters, strconv.Itoa(stats.characters))
				h.statRow(lang, i18n.StatsLines, strconv.Itoa(stats.lines))
				h.statRow(lang, i18n.StatsLineEnding, stats.ending)
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Shrink(0), style.Margin(8, 0, 8, 0),
				style.Background(func() style.Color { return h.pal.Get().BorderSubtle }))
			h.sourceToggle(lang, win)
		})
	})
}

func (h *windowHost) statRow(lang i18n.Lang, key i18n.Key, value string) {
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(19), style.Align(style.Center)).Children(func() {
		ui.Text(i18n.T(lang, key)).Style(style.FontSize(11.5), style.Grow(1),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
		ui.Text(value).Style(style.FontSize(11.5), style.NoWrap(true),
			style.TextColor(func() style.Color { return h.pal.Get().Text }))
	})
}

func (h *windowHost) sourceToggle(lang i18n.Lang, win *shell.WindowState) {
	label := i18n.T(lang, i18n.StatsEditSource)
	if tab := win.ActiveTab(); tab != nil {
		if leaf := tab.FocusedLeaf(); leaf != nil && leaf.Mode == shell.PaneSource {
			label = i18n.T(lang, i18n.StatsPreviewMode)
		}
	}
	ui.ButtonBase().Label(label).KeepFocus().OnClick(func() {
		h.ctrl.ToggleSourceMode()
		h.bump(h.metaRev)
	}).Style(style.Width(style.Fill), style.Height(25), style.Radius(5), style.Align(style.Center),
		style.Justify(style.Center), style.Background(func() style.Color { return h.pal.Get().AccentTintBg }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return h.pal.Get().AccentTintBorder }),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Hover(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45))),
				style.Pressed(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45))),
			)
		})).Children(func() {
		ui.Text(label).Style(style.FontSize(11.5), style.TextColor(func() style.Color { return h.pal.Get().Accent }))
	})
}

func (h *windowHost) treeMenu(m *ui.Menu, tree *workspace.Tree, node *workspace.Node) {
	h.statsOpen.Set(false)
	lang := h.ctrl.Language()
	h.styleMenu(m)
	m.Item(i18n.T(lang, i18n.SidebarNewFile)).OnClick(func() { h.newTreeEntry(tree, node, false) })
	m.Item(i18n.T(lang, i18n.SidebarNewFolder)).OnClick(func() { h.newTreeEntry(tree, node, true) })
	if node == nil {
		m.Separator()
		m.Item(i18n.T(lang, i18n.SidebarReveal)).OnClick(func() { h.reveal(tree.Root()) })
		return
	}
	m.Separator()
	m.Item(i18n.T(lang, i18n.SidebarRename)).OnClick(func() { h.beginTreeRename(node) })
	m.Item(i18n.T(lang, i18n.SidebarDelete)).Danger().OnClick(func() {
		deletedPath := filepath.Join(tree.Root(), filepath.FromSlash(node.RelPath))
		if err := h.ctrl.TrashTreeEntry(tree, node.RelPath); err != nil {
			h.ctrl.recordErr(err)
			return
		}
		h.ctrl.markTreeDeleted(deletedPath)
		h.ctrl.Touch()
		h.ctrl.setNotice(i18n.StatusDeleted)
	})
	m.Separator()
	absolute := filepath.Join(tree.Root(), filepath.FromSlash(node.RelPath))
	m.Item(i18n.T(lang, i18n.SidebarCopyRelativePath)).OnClick(func() { h.copyPath(node.RelPath) })
	m.Item(i18n.T(lang, i18n.SidebarCopyAbsolutePath)).OnClick(func() { h.copyPath(absolute) })
	m.Item(i18n.T(lang, i18n.SidebarCopyMarkdownPath)).OnClick(func() {
		title := strings.TrimSuffix(node.Name, filepath.Ext(node.Name))
		h.copyPath(fmt.Sprintf("[%s](<%s>)", title, node.RelPath))
	})
	m.Item(i18n.T(lang, i18n.SidebarReveal)).OnClick(func() { h.reveal(absolute) })
}

func (h *windowHost) styleMenu(m *ui.Menu) {
	pal := h.pal.Get()
	m.Style(style.Padding(4), style.Radius(h.metrics.RadiusControl),
		style.Background(pal.ElevatedBg), style.BorderWidth(1), style.BorderColor(pal.ElevatedBorder),
		style.Shadow(pal.Shadows(theme.ElevationPopover))).
		ItemStyle(style.Radius(h.metrics.RadiusInner))
}

func (h *windowHost) contextDir(node *workspace.Node) string {
	if node == nil {
		return ""
	}
	if node.IsDir {
		return node.RelPath
	}
	dir := pathpkg.Dir(node.RelPath)
	if dir == "." {
		return ""
	}
	return dir
}

func (h *windowHost) newTreeEntry(tree *workspace.Tree, node *workspace.Node, dir bool) {
	if tree == nil {
		return
	}
	parent := h.contextDir(node)
	lang := h.ctrl.Language()
	base := i18n.T(lang, i18n.DialogUntitled)
	if dir {
		base = i18n.T(lang, i18n.SidebarNewFolder)
	} else {
		base += ".md"
	}
	rel := h.uniqueTreePath(tree, parent, base)
	var err error
	if dir {
		err = tree.CreateDir(rel)
	} else {
		err = tree.CreateFile(rel, "")
	}
	if err != nil {
		h.ctrl.recordErr(err)
		return
	}
	if parent != "" {
		_ = tree.Expand(parent)
	}
	h.treeRename.Set(pathpkg.Base(rel))
	h.treeRenameRel.Set(rel)
	h.ctrl.Touch()
}

func (h *windowHost) uniqueTreePath(tree *workspace.Tree, parent, base string) string {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s %d%s", stem, i, ext)
		}
		rel := name
		if parent != "" {
			rel = pathpkg.Join(parent, name)
		}
		if _, err := os.Lstat(filepath.Join(tree.Root(), filepath.FromSlash(rel))); os.IsNotExist(err) {
			return rel
		}
	}
}

func (h *windowHost) beginTreeRename(node *workspace.Node) {
	if node == nil {
		return
	}
	h.treeRename.Set(node.Name)
	h.treeRenameRel.Set(node.RelPath)
}

func (h *windowHost) cancelTreeRename() {
	h.treeRenameRel.Set("")
}

func (h *windowHost) treeRenameField() {
	label := i18n.T(h.ctrl.Language(), i18n.DialogRename)
	ui.TextInput(h.treeRename).Placeholder(label).OnSubmit(h.commitTreeRename).
		OnTextKey(func(key ui.TextKey) bool {
			if key.Key == ui.KeyEscape {
				h.cancelTreeRename()
				return true
			}
			return false
		}).OnFocus(func(focused bool) {
		if !focused {
			h.cancelTreeRename()
		}
	}).AutoFocus().Label(label).Style(style.Height(22), style.FontSize(12), style.Grow(1), style.Padding(0, 5, 0, 5),
		style.Radius(h.metrics.RadiusInner), style.Background(func() style.Color { return h.pal.Get().Surface }))
}

func (h *windowHost) commitTreeRename() {
	oldRel := h.treeRenameRel.Peek()
	name := strings.TrimSpace(h.treeRename.Peek())
	h.treeRenameRel.Set("")
	tree := h.ctrl.Tree()
	if tree == nil || oldRel == "" || name == "" {
		return
	}
	node := tree.Node(oldRel)
	if node == nil || name == node.Name {
		return
	}
	if strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		h.ctrl.setNotice(i18n.StatusRenameFailed)
		return
	}
	parent := pathpkg.Dir(oldRel)
	if parent == "." {
		parent = ""
	}
	newRel := pathpkg.Join(parent, name)
	oldPath := filepath.Join(tree.Root(), filepath.FromSlash(oldRel))
	if !node.IsDir && h.ctrl.Document(oldPath) != nil {
		if err := h.ctrl.RenameSavedFile(oldPath, name); err != nil {
			h.ctrl.recordErr(err)
			h.ctrl.setNotice(i18n.StatusRenameFailed)
		}
		return
	}
	if err := h.ctrl.RenameTreeEntry(tree, oldRel, newRel); err != nil {
		h.ctrl.recordErr(err)
		h.ctrl.setNotice(i18n.StatusRenameFailed)
		return
	}
	h.ctrl.Touch()
	h.ctrl.setNotice(i18n.StatusRenamed)
}

func (h *windowHost) copyPath(text string) {
	if h.ctx != nil {
		h.ctx.Clipboard().SetText(text)
	}
	h.ctrl.setNotice(i18n.StatusCopied)
}

func (h *windowHost) reveal(path string) {
	if err := exec.Command("open", "-R", path).Start(); err != nil {
		h.ctrl.recordErr(err)
	}
}

func (a *App) openTour() {
	title, markdown := tour.Content(a.ctrl.Language())
	win := a.ctrl.App().ActiveWindow()
	if win == nil {
		_, _ = a.ctrl.NewWindow()
		a.syncWindows()
		win = a.ctrl.App().ActiveWindow()
	}
	if win == nil {
		return
	}
	tab, err := a.ctrl.newDraftIn(win.ID, markdown)
	if err != nil {
		a.ctrl.recordErr(err)
		return
	}
	_ = a.ctrl.RenameTab(win.ID, tab.ID, title)
	a.ctrl.MarkEdited(a.ctrl.firstKey(tab))
	a.ctrl.changed()
}

func installCLIAt(exe, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(target); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s already exists and is not a symbolic link", target)
		}
		if err := os.Remove(target); err != nil {
			return err
		}
	}
	return os.Symlink(exe, target)
}

func (a *App) installCLI() {
	lang := a.ctrl.Language()
	exe, err := os.Executable()
	target := "/usr/local/bin/runa"
	if err == nil {
		err = installCLIAt(exe, target)
	}
	command := fmt.Sprintf("sudo ln -sf %s %s", shellQuote(exe), target)
	title := i18n.T(lang, i18n.InstallSuccessTitle)
	body := fmt.Sprintf(i18n.T(lang, i18n.InstallSuccessBody), exe)
	switch {
	case err == nil:
	case os.IsPermission(err):
		title = i18n.T(lang, i18n.InstallPermissionTitle)
		body = fmt.Sprintf(i18n.T(lang, i18n.InstallPermissionBody), command)
	default:
		title = i18n.T(lang, i18n.InstallFailedTitle)
		body = fmt.Sprintf(i18n.T(lang, i18n.InstallFailedBody), err)
	}
	a.cliTitle.Set(title)
	a.cliBody.Set(body)
	a.cliOpen.Set(true)
}

func (a *App) closeCLI() {
	a.cliOpen.Set(false)
	a.Focus()
}

func (a *App) cliOverlay() {
	lang := a.ctrl.Language()
	ui.Shortcut(0, ui.KeyEscape, a.closeCLI)
	ui.Box().Label(i18n.T(lang, i18n.InstallCLI)).Style(style.Position(style.Absolute),
		style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Align(style.Center),
		style.Justify(style.Center), style.Background(func() style.Color { return a.pal.Get().BackdropScrim })).
		KeepFocus().OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			a.closeCLI()
		}
	}).Children(func() {
		ui.Column().Style(style.Width(420), style.Padding(16), style.Gap(12), style.Radius(a.metrics.RadiusModal),
			style.Background(func() style.Color { return a.pal.Get().ElevatedBg }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return a.pal.Get().ElevatedBorder }),
			style.Shadow(func() []style.BoxShadow {
				return a.pal.Get().Shadows(theme.ElevationModal)
			})).Children(func() {
			ui.Text(a.cliTitle.Get()).Style(style.FontSize(13), style.FontWeight(600),
				style.TextColor(func() style.Color { return a.pal.Get().Text }))
			ui.Text(a.cliBody.Get()).Style(style.FontSize(12), style.Wrap(true),
				style.TextColor(func() style.Color { return a.pal.Get().TextSecondary }))
			label := i18n.T(lang, i18n.DialogOK)
			ui.ButtonBase().Label(label).KeepFocus().OnClick(a.closeCLI).Style(style.Height(26),
				style.Radius(a.metrics.RadiusInner), style.Align(style.Center), style.Justify(style.Center),
				style.Background(func() style.Color { return a.pal.Get().Accent }),
				style.Hover(style.Background(style.Palette.AccentHover))).Children(func() {
				ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.AccentText))
			})
		})
	})
}

func shellQuote(value string) string {
	if !strings.ContainsAny(value, " \t\n'\"\\$`") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
