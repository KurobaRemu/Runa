package uiapp
import (
	"path/filepath"
	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/KurobaRemu/Runa/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)
func (h *windowHost) sidebar(win *shell.WindowState) {
	width := win.Sidebar.Width; if width <= 0 { width = h.metrics.SidebarDefaultW }
	ui.Column().Style(style.Width(width), style.Height(style.Fill), style.Shrink(0),
		style.Background(h.sidebarColor()), style.BorderWidth(0, 1, 0, 0),
		style.BorderColor(func() style.Color { return h.pal.Get().Border })).Children(func() {
		h.sidebarTop(); h.sidebarSegments(win)
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
			style.Padding(0, 8, 10, 8)).Children(func() {
			if win.Sidebar.Panel == shell.SidebarOutline {
				ui.Dynamic(func() { _ = h.metaRev.Get(); h.outline(win) })
			} else { h.fileTree(win) }
		})
	})
}
func (h *windowHost) sidebarTop() {
	inset := max(h.ctx.TitleBar().Peek().Left, 78)
	ui.Row().Style(style.Width(style.Fill), style.Height(h.metrics.TitleBarHeight), style.Shrink(0),
		style.Padding(0, 10, 0, inset), style.Align(style.Center)).DragWindow().Children(func() {
		ui.Spacer(); h.iconButton(iconSidebar, i18n.ToolbarToggleSidebar, 16, 13, func() { h.ctrl.ToggleSidebarIn(h.id) })
	})
}
func (h *windowHost) sidebarSegments(win *shell.WindowState) {
	lang := h.ctrl.Language()
	ui.Row().Style(style.Width(win.Sidebar.Width-20), style.Height(28), style.Shrink(0), style.Padding(h.metrics.SegmentedPad),
		style.Gap(2), style.Radius(h.metrics.RadiusControl), style.Background(func() style.Color { return h.pal.Get().SegTrack }),
		style.Margin(4, 10, 10, 10)).Children(func() {
		segment := func(key i18n.Key, panel shell.SidebarPanel) {
			active := win.Sidebar.Panel == panel
			ui.ButtonBase().Label(i18n.T(lang, key)).OnClick(func() { h.ctrl.SetPanelIn(h.id, panel) }).Style(
				style.Width(0), style.Grow(1), style.Height(style.Fill), style.Direction(style.Horizontal),
				style.Align(style.Center), style.Justify(style.Center), style.Radius(h.metrics.RadiusInner),
				style.Background(func() style.Color { if active { return h.pal.Get().SegThumb }; return style.Transparent })).Children(func() {
				ui.Text(i18n.T(lang, key)).Style(style.FontSize(12), style.NoWrap(true), style.TextColor(func() style.Color {
					if active { return h.pal.Get().Text }; return h.pal.Get().TextSecondary
				}))
			})
		}
		segment(i18n.SidebarFiles, shell.SidebarFiles); segment(i18n.SidebarOutline, shell.SidebarOutline)
	})
}
func (h *windowHost) fileTree(win *shell.WindowState) {
	tree := h.ctrl.Tree(); if tree == nil { return }; active := h.docFor(win)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			if root := tree.Node(""); root != nil { h.treeRow(tree, root, 0, active) }
		})
	})
}
func (h *windowHost) treeRow(tree *workspace.Tree, node *workspace.Node, depth int, md *shell.ManagedDoc) {
	active := node.RelPath != "" && md != nil && md.Path == filepath.Join(tree.Root(), filepath.FromSlash(node.RelPath))
	row := ui.Row().Style(style.Width(style.Fill), style.Height(h.metrics.TreeRowHeight), style.Shrink(0),
		style.Radius(h.metrics.RadiusInner), style.Align(style.Center), style.Gap(6),
		style.Padding(0, 6, 0, float32(6+depth*14))).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress { return }
		if node.IsDir { h.ctrl.ToggleFolder(node) } else { _ = h.ctrl.OpenNode(node) }
	})
	if active { row.Style(style.Background(func() style.Color { return h.pal.Get().StateSelected }))
	} else { row.Style(style.Hover(style.Background(style.Palette.SurfaceHover))) }
	row.Children(func() {
		if node.IsDir {
			icon := iconRight; if node.Expanded { icon = iconDown }
			ui.Icon(icon).Style(style.Width(9), style.Height(9), style.Shrink(0),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted.Alpha(0.8) }))
			ui.Icon(iconFolder).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		} else {
			ui.Box().Style(style.Width(9), style.Shrink(0))
			ui.Icon(iconDoc).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color { if active { return h.pal.Get().Accent }; return h.pal.Get().TextMuted }))
		}
		ui.Text(node.Name).Style(style.FontSize(12.5), style.SingleLine(true), style.Grow(1),
			style.TextColor(func() style.Color { if active || node.IsDir { return h.pal.Get().Text }; return h.pal.Get().TextSecondary }))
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
	md := h.docFor(win); headings := h.outlineFor(md); if len(headings) == 0 { return }
	active := activeHeading(headings, md.Doc.Source(), md.Doc.SourceSelection().Caret.Offset)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			for i, heading := range headings { h.outlineRow(md, heading, i == active) }
		})
	})
}
func (h *windowHost) outlineRow(md *shell.ManagedDoc, heading richtext.HeadingItem, active bool) {
	row := ui.Row().Style(style.Width(style.Fill), style.Height(27), style.Shrink(0), style.Radius(h.metrics.RadiusInner),
		style.Align(style.Center), style.Gap(6), style.Padding(0, 8, 0, float32(8+(min(heading.Level, 3)-1)*12)))
	if active { row.Style(style.Background(func() style.Color { return h.pal.Get().StateSelected }))
	} else { row.Style(style.Hover(style.Background(style.Palette.SurfaceHover))) }
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && md != nil && md.Doc != nil { md.Doc.ScrollToParagraph(heading.Paragraph, richtext.ScrollNearest) }
	}).Children(func() {
		if active { ui.Box().Style(style.Width(2), style.Height(14), style.Radius(2), style.Shrink(0),
			style.Background(func() style.Color { return h.pal.Get().Accent })) }
		ui.Text(headingTitle(heading)).Style(style.FontSize(func() float32 { if heading.Level >= 3 { return 12 }; return 12.5 }()),
			style.SingleLine(true), style.Grow(1), style.TextColor(func() style.Color {
				if active { return h.pal.Get().Text }; if heading.Level >= 3 { return h.pal.Get().TextMuted }
				return h.pal.Get().TextSecondary
			}))
	})
}
func (h *windowHost) outlineFor(md *shell.ManagedDoc) []richtext.HeadingItem {
	if md == nil || md.Doc == nil { return nil }; return md.Doc.Outline()
}
