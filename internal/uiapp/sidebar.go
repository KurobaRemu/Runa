package uiapp

import (
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"path/filepath"
	"strings"
)

func (h *windowHost) sidebar(win *shell.WindowState) {
	ui.Column().Style(style.Width(h.sidebarW), style.Height(style.Fill), style.Shrink(0),
		style.Background(h.sidebarColor()), style.BorderWidth(0, 1, 0, 0),
		style.BorderColor(func() style.Color { return h.pal.Get().Border })).Children(func() {
		h.sidebarTop()
		h.sidebarSegments(win)
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
			style.Padding(0, 8, 10, 8)).Children(func() {
			if win.Sidebar.Panel == shell.SidebarOutline {
				ui.Dynamic(func() { _ = h.metaRev.Get(); _ = h.scrollSpyRev.Get(); h.outline(win) })
			} else {
				ui.Dynamic(func() { _ = h.gitRev.Get(); h.fileTree(win) })
			}
		})
		h.sidebarResize()
	})
}
func (h *windowHost) sidebarTop() {
	inset := func() float32 { return h.ctx.TitleBar().Get().Left }
	ui.Row().Style(style.Width(style.Fill), style.Height(h.titleBarHeight()), style.Shrink(0),
		style.PaddingRight(10), style.PaddingLeft(inset), style.Align(style.Center)).DragWindow().Children(func() {
		ui.Spacer()
		h.iconButton(iconSidebar, i18n.ToolbarToggleSidebar, 15, 15, func() { h.ctrl.ToggleSidebarIn(h.id) })
	})
}
func (h *windowHost) sidebarSegments(win *shell.WindowState) {
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(style.Fill), style.Padding(4, 10, 10, 10), style.Shrink(0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Shrink(0), style.Padding(h.metrics.SegmentedPad),
			style.Gap(2), style.Radius(h.metrics.RadiusControl), style.Background(func() style.Color { return h.pal.Get().SegTrack })).Children(func() {
		segment := func(key i18n.Key, panel shell.SidebarPanel) {
			active := win.Sidebar.Panel == panel
			ui.ButtonBase().Label(i18n.T(lang, key)).KeepFocus().OnClick(func() { h.ctrl.SetPanelIn(h.id, panel) }).Style(
				style.Width(0), style.Grow(1), style.Height(style.Fill), style.Direction(style.Horizontal),
				style.Align(style.Center), style.Justify(style.Center), style.Radius(h.metrics.RadiusInner),
				style.Shadow(func() []style.BoxShadow {
					if !active {
						return nil
					}
					return h.pal.Get().Shadows(theme.ElevationControl)
				}),
				style.Background(func() style.Color {
					if active {
						return h.pal.Get().SegThumb
					}
					return style.Transparent
				})).Children(func() {
				ui.Text(i18n.T(lang, key)).Style(style.FontSize(12), style.NoWrap(true), style.TextColor(func() style.Color {
					if active {
						return h.pal.Get().Text
					}
					return h.pal.Get().TextSecondary
				}))
			})
		}
		segment(i18n.SidebarFiles, shell.SidebarFiles)
		segment(i18n.SidebarOutline, shell.SidebarOutline)
		})
	})
}
func (h *windowHost) fileTree(win *shell.WindowState) {
	tree := h.ctrl.Tree()
	if tree == nil {
		h.fileTreeEmpty()
		return
	}
	active := h.docFor(win)
	ui.Box().Style(style.Width(style.Fill), style.Grow(1)).PopoverMenu(func(m *ui.Menu) {
		h.treeMenu(m, tree, nil)
	}).Children(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1), style.Padding(0, 2, 0, 2)).Children(func() {
				if root := tree.Node(""); root != nil {
					ui.Text(strings.ToUpper(root.Name)).Style(style.FontSize(10.5), style.NoWrap(true),
						style.Padding(8, 6, 4, 6), style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
				}
				for _, child := range tree.Entries("") {
					h.treeRow(tree, child, 0, active)
				}
			})
		})
	})
}
func (h *windowHost) fileTreeEmpty() {
	lang := h.ctrl.Language()
	label := i18n.T(lang, i18n.CommandOpenFolder)
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center),
		style.Gap(8), style.PaddingY(24)).Children(func() {
		ui.Icon(iconFolder).Style(style.Width(30), style.Height(30),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted.Alpha(0.45) }))
		ui.Text(i18n.T(lang, i18n.SidebarNoFolder)).Style(style.FontSize(12.5),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
		btn := ui.ButtonBase().Label(label).OnClick(h.openFolder).Style(style.Height(26),
			style.Padding(0, 12, 0, 12), style.Radius(h.metrics.RadiusInner),
			style.Background(func() style.Color { return h.pal.Get().AccentTintBg }), style.BorderWidth(1),
			style.BorderColor(func() style.Color { return h.pal.Get().AccentTintBorder }),
			style.Dynamic(func() style.Attr {
				pal := h.pal.Get()
				return style.Of(
					style.Hover(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45))),
					style.Pressed(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45))),
				)
			}))
		btn.Children(func() {
			ui.Text(label).Style(style.FontSize(12), style.TextColor(func() style.Color { return h.pal.Get().Accent }))
		})
		ui.Text(keymap.Default().FormatCommand(keymap.CmdOpenFolder)).Style(style.FontSize(11),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		tour := i18n.T(lang, i18n.EmptyTour)
		ui.ButtonBase().Label(tour).KeepFocus().OnClick(h.openTour).Style(style.Height(24), style.Padding(0, 10, 0, 10),
			style.Radius(h.metrics.RadiusInner), style.Background(style.Transparent),
			style.Dynamic(func() style.Attr {
				return style.Of(
					style.Hover(style.Background(h.pal.Get().StateHover)),
					style.Pressed(style.Background(h.pal.Get().StatePressed)),
				)
			})).Children(func() {
			ui.Text(tour).Style(style.FontSize(11.5), style.TextColor(func() style.Color { return h.pal.Get().Accent }))
		})
	})
}
func (h *windowHost) treeRow(tree *workspace.Tree, node *workspace.Node, depth int, md *shell.ManagedDoc) {
	active := node.RelPath != "" && md != nil && md.Path == filepath.Join(tree.Root(), filepath.FromSlash(node.RelPath))
	row := ui.ButtonBase().Label(node.Name).KeepFocus().OnClick(func() {
		if node.IsDir {
			h.ctrl.ToggleFolder(node)
		} else {
			_ = h.ctrl.OpenNode(node)
		}
	}).Style(style.Width(style.Fill), style.Height(h.metrics.TreeRowHeight), style.Shrink(0),
		style.Radius(h.metrics.RadiusInner), style.Align(style.Center), style.Gap(6),
		style.Padding(0, 6, 0, float32(6+depth*14)))
	if active { row.Style(style.Background(func() style.Color { return h.pal.Get().StateSelected }))
	} else { row.Style(style.Dynamic(func() style.Attr {
		return style.Of(
			style.Hover(style.Background(h.pal.Get().StateHover)),
			style.Pressed(style.Background(h.pal.Get().StatePressed)),
		)
	})) }
	row.PopoverMenu(func(m *ui.Menu) { h.treeMenu(m, tree, node) })
	row.Children(func() {
		if node.IsDir {
			rotation := float32(0)
			if node.Expanded {
				rotation = 90
			}
			ui.Icon(iconChevronRight).Style(style.Width(9), style.Height(9), style.Shrink(0), style.Rotate(rotation),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted.Alpha(0.8) }))
			ui.Icon(iconFolder).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		} else {
			ui.Box().Style(style.Width(9), style.Shrink(0))
			ui.Icon(iconDoc).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color {
					if active { return h.pal.Get().Accent }
					return h.pal.Get().TextMuted
				}))
		}
		ui.Dynamic(func() {
			if h.treeRenameRel.Get() == node.RelPath {
				h.treeRenameField()
				return
			}
			ui.Text(node.Name).Style(style.FontSize(12.5), style.SingleLine(true), style.Grow(1),
				style.TextColor(func() style.Color {
					if active || node.IsDir {
						return h.pal.Get().Text
					}
					return h.pal.Get().TextSecondary
				}))
		})
		if node.Status == workspace.GitModified {
			ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Shrink(0),
				style.Background(func() style.Color { return h.pal.Get().GitModified }))
		} else if node.Status == workspace.GitAdded || node.Status == workspace.GitUntracked {
			ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Shrink(0),
				style.Background(func() style.Color { return h.pal.Get().GitAdded }))
		}
	})
	if node.IsDir && node.Expanded { for _, child := range tree.Entries(node.RelPath) { h.treeRow(tree, child, depth+1, md) } }
}
func (h *windowHost) outline(win *shell.WindowState) {
	md := h.docFor(win)
	headings := h.outlineFor(md)
	if len(headings) == 0 {
		h.outlineEmpty()
		return
	}
	active := h.activeOutlineHeading(md, headings)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			for i, heading := range headings {
				h.outlineRow(win, md, heading, i == active)
			}
		})
	})
}
func (h *windowHost) outlineEmpty() {
	lang := h.ctrl.Language()
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center),
		style.Gap(6), style.Padding(24, 18, 24, 18)).Children(func() {
		ui.Text(i18n.T(lang, i18n.SidebarNoHeadings)).Style(style.FontSize(12.5),
			style.TextAlign(style.Center),
			style.TextColor(func() style.Color { return h.pal.Get().TextSecondary }))
		ui.Text(i18n.T(lang, i18n.SidebarNoHeadingsHint)).Style(style.FontSize(11.5),
			style.TextAlign(style.Center),
			style.TextColor(func() style.Color { return h.pal.Get().TextMuted }), style.Wrap(true))
	})
}
func (h *windowHost) outlineRow(win *shell.WindowState, md *shell.ManagedDoc, heading richtext.HeadingItem, active bool) {
	row := ui.ButtonBase().Label(headingTitle(heading)).KeepFocus().OnClick(func() {
		if md == nil || md.Doc == nil {
			return
		}
		h.jumpActiveDocument(md.CanonicalKey(), heading.SourceStart, heading.Paragraph, 0)
	}).Style(style.Width(style.Fill), style.Height(27), style.Shrink(0), style.Radius(h.metrics.RadiusInner),
		style.Cursor(style.CursorPointer), style.Direction(style.Horizontal),
		style.Align(style.Center), style.Gap(6),
		style.Padding(0, 8, 0, float32(8+(min(heading.Level, 3)-1)*12)))
	if active {
		row.Style(style.Background(func() style.Color { return h.pal.Get().StateSelected }))
	} else {
		row.Style(style.Dynamic(func() style.Attr {
			return style.Of(
				style.Hover(style.Background(h.pal.Get().StateHover)),
				style.Pressed(style.Background(h.pal.Get().StatePressed)),
			)
		}))
	}
	row.Children(func() {
		ui.Box().Style(style.Width(2), style.Height(14), style.Radius(2), style.Shrink(0),
			style.Background(func() style.Color {
				if active {
					return h.pal.Get().Accent
				}
				return style.Transparent
			}))
		ui.Text(headingTitle(heading)).Style(style.FontSize(func() float32 {
			if heading.Level >= 3 {
				return 12
			}
			return 12.5
		}()),
			style.SingleLine(true), style.Grow(1), style.TextColor(func() style.Color {
				if active {
					return h.pal.Get().Text
				}
				if heading.Level >= 3 {
					return h.pal.Get().TextMuted
				}
				return h.pal.Get().TextSecondary
			}))
	})
}
func (h *windowHost) outlineFor(md *shell.ManagedDoc) []richtext.HeadingItem {
	if md == nil || md.Doc == nil {
		return nil
	}
	return md.Doc.Outline()
}
func (h *windowHost) activeOutlineHeading(md *shell.ManagedDoc, headings []richtext.HeadingItem) int {
	if md == nil || md.Doc == nil || len(headings) == 0 {
		return -1
	}
	if h.scrolled.Peek() && h.scrollSpyTarget == h.activePaneID() &&
		h.scrollSpyHeading >= 0 && h.scrollSpyHeading < len(headings) {
		return h.scrollSpyHeading
	}
	return activeHeading(headings, md.Doc.Source(), h.scrollSpyOffsetFor(md))
}
func (h *windowHost) sidebarResize() {
	var grab float32
	grip := ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Bottom(0),
		style.Width(4), style.Cursor(style.CursorResizeEW)).KeepFocus()
	grip.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 { return }
		switch ev.Kind {
		case ui.PointerPress:
			grab = ev.Window.X
		case ui.PointerMove:
			delta := ev.Window.X - grab
			if delta == 0 {
				return
			}
			grab = ev.Window.X
			width := max(h.metrics.SidebarMinW, min(h.metrics.SidebarMaxW, h.sidebarW.Peek()+delta))
			h.sidebarW.Set(width)
			h.ctrl.SetSidebarWidth(h.id, width)
		case ui.PointerRelease, ui.PointerCancel:
			h.ctrl.SetSidebarWidth(h.id, h.sidebarW.Peek())
		}
	})
}
