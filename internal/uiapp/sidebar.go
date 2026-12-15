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
	"slices"
	"strings"
)

type treeEntry struct {
	RelPath string
	Name    string
	IsDir   bool
}

type treeSnapshot struct {
	Root        string
	RootName    string
	RootEntries []treeEntry
	Children    map[string][]treeEntry
}

func treeEntries(nodes []*workspace.Node) []treeEntry {
	out := make([]treeEntry, 0, len(nodes))
	for _, node := range nodes {
		if node != nil {
			out = append(out, treeEntry{RelPath: node.RelPath, Name: node.Name, IsDir: node.IsDir})
		}
	}
	return out
}

func snapshotTree(tree *workspace.Tree) treeSnapshot {
	snap := treeSnapshot{Children: map[string][]treeEntry{}}
	if tree == nil {
		return snap
	}
	snap.Root = tree.Root()
	if root := tree.Node(""); root != nil {
		snap.RootName = root.Name
	}
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		if depth > 32 {
			return
		}
		entries := treeEntries(tree.Entries(rel))
		if rel == "" {
			snap.RootEntries = entries
		} else {
			snap.Children[rel] = entries
		}
		for _, entry := range entries {
			if node := tree.Node(entry.RelPath); entry.IsDir && node != nil && node.Loaded {
				walk(entry.RelPath, depth+1)
			}
		}
	}
	walk("", 0)
	return snap
}

func treeSnapshotChanged(prev, next treeSnapshot) bool {
	return prev.Root != next.Root || prev.RootName != next.RootName || !slices.Equal(prev.RootEntries, next.RootEntries)
}

func (h *windowHost) sidebar(win *shell.WindowState) {
	m := theme.DefaultMotion()
	ui.Show(h.sidebarVisible, func() {
		ui.Column().Style(style.Width(h.sidebarW), style.Height(style.Fill), style.Shrink(0),
			style.Overflow(style.Clip),
			style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
			h.animateAttr(&ui.Transition{Animation: ui.Animation{Spring: theme.SettleSpring(m.Panel, m.PanelBounce)}}),
			style.Background(h.sidebarColor()), style.BorderWidth(0, 1, 0, 0),
			style.BorderColor(func() style.Color { return h.pal.Get().Border })).Children(func() {
			ui.Column().Style(style.Width(h.sidebarW), style.MinWidth(h.sidebarW),
				style.Height(style.Fill), style.Shrink(0)).Children(func() {
				h.sidebarTop()
				h.sidebarSegments()
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
					style.Padding(0, 8, 10, 8)).Children(func() {
					ui.Show(func() bool { return h.sidebarPanel.Get() == shell.SidebarOutline }, func() {
						ui.Dynamic(func() {
							_ = h.metaRev.Get()
							_ = h.scrollSpyRev.Get()
							_ = h.activeTabID.Get()
							_ = h.reduceMotion.Get()
							live := h.liveWin()
							if live == nil {
								live = win
							}
							h.outline(live)
						})
					}, func() {
						h.fileTree()
					})
				})
				h.sidebarResize()
			})
		})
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

type segMatchKey struct{ winID string }

func (h *windowHost) sidebarSegments() {
	ui.Row().Style(style.Width(style.Fill), style.Padding(4, 10, 10, 10), style.Shrink(0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Shrink(0), style.Padding(h.metrics.SegmentedPad),
			style.Gap(2), style.Radius(h.metrics.RadiusControl), style.Background(func() style.Color { return h.pal.Get().SegTrack })).Children(func() {
			h.sidebarSegment(i18n.SidebarFiles, shell.SidebarFiles)
			h.sidebarSegment(i18n.SidebarOutline, shell.SidebarOutline)
		})
	})
}

func (h *windowHost) sidebarSegment(key i18n.Key, panel shell.SidebarPanel) {
	m := theme.DefaultMotion()
	btn := ui.ButtonBase().Label(func() string { return i18n.T(h.ctrl.Language(), key) }).KeepFocus().OnClick(func() { h.ctrl.SetPanelIn(h.id, panel) }).Style(
		style.Width(0), style.Grow(1), style.Height(style.Fill), style.Direction(style.Horizontal),
		style.Align(style.Center), style.Justify(style.Center), style.Radius(h.metrics.RadiusInner),
		h.animateAttr(theme.HoverTransition(m)),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(108))),
			)
		}))
	btn.Children(func() {
		ui.Show(func() bool { return h.sidebarPanel.Get() == panel }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
				style.Radius(h.metrics.RadiusInner),
				style.Background(func() style.Color { return h.pal.Get().SegThumb }),
				style.Shadow(func() []style.BoxShadow { return h.pal.Get().Shadows(theme.ElevationControl) }),
				h.animateAttr(&ui.Transition{
					Animation: ui.Animation{Spring: theme.SettleSpring(m.MatchGlide, m.MatchBounce)},
					Match:     segMatchKey{h.id},
				}))
		})
		ui.Dynamic(func() {
			_ = h.metaRev.Get()
			ui.Text(i18n.T(h.ctrl.Language(), key)).Style(style.FontSize(12), style.NoWrap(true),
				style.TextColor(func() style.Color {
					if h.sidebarPanel.Get() == panel {
						return h.pal.Get().Text
					}
					return h.pal.Get().TextSecondary
				}))
		})
	})
}

func (h *windowHost) fileTree() {
	ui.Dynamic(func() {
		_ = h.treeRev.Get()
		_ = h.reduceMotion.Get()
		tree := h.ctrl.Tree()
		if tree == nil {
			h.fileTreeEmpty()
			return
		}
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
						if child != nil {
							h.treeRow(tree, treeEntry{RelPath: child.RelPath, Name: child.Name, IsDir: child.IsDir}, 0)
						}
					}
				})
			})
		})
	})
}

func (h *windowHost) fileTreeEmpty() {
	ui.Dynamic(func() {
		_ = h.metaRev.Get()
		_ = h.reduceMotion.Get()
		lang := h.ctrl.Language()
		label := i18n.T(lang, i18n.CommandOpenFolder)
		m := theme.DefaultMotion()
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
				h.animateAttr(theme.HoverTransition(m)),
				style.Dynamic(func() style.Attr {
					pal := h.pal.Get()
					return style.Of(
						style.Hover(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45))),
						style.Pressed(style.Background(pal.AccentTintHover), style.BorderColor(pal.Accent.Alpha(0.45)),
							style.Scale(h.pressScale(140))),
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
				h.animateAttr(theme.HoverTransition(m)),
				style.Dynamic(func() style.Attr {
					pal := h.pal.Get()
					return style.Of(
						style.Hover(style.Background(pal.StateHover)),
						style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(140))),
					)
				})).Children(func() {
				ui.Text(tour).Style(style.FontSize(11.5), style.TextColor(func() style.Color { return h.pal.Get().Accent }))
			})
		})
	})
}
func (h *windowHost) folderExpandedSignal(rel string, initial bool) *ui.Signal[bool] {
	if sig := h.folderOpen[rel]; sig != nil {
		return sig
	}
	sig := ui.NewSignal(initial)
	h.folderOpen[rel] = sig
	return sig
}

func (h *windowHost) folderChildrenSignal(rel string) *ui.Signal[[]treeEntry] {
	if sig := h.folderChildren[rel]; sig != nil {
		return sig
	}
	var initial []treeEntry
	if h.treeSnap != nil {
		initial = h.treeSnap.Children[rel]
	}
	sig := ui.NewSignalFunc[[]treeEntry](initial, slices.Equal)
	h.folderChildren[rel] = sig
	return sig
}

func (h *windowHost) treeRow(tree *workspace.Tree, entry treeEntry, depth int) {
	if !entry.IsDir {
		h.treeRowButton(tree, entry, depth, nil)
		return
	}
	expanded := false
	if node := tree.Node(entry.RelPath); node != nil {
		expanded = node.Expanded
	}
	open := h.folderExpandedSignal(entry.RelPath, expanded)
	m := theme.DefaultMotion()
	ui.Column().Style(style.Width(style.Fill), style.Shrink(0), style.Gap(1)).Children(func() {
		h.treeRowButton(tree, entry, depth, open)
		children := h.folderChildrenSignal(entry.RelPath)
		ui.Show(open, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1), style.Overflow(style.Clip),
				style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
				h.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.ChevronRotate}})).Children(func() {
				ui.Dynamic(func() {
					list := children.Get()
					ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
						for _, child := range list {
							h.treeRow(tree, child, depth+1)
						}
					})
				})
			})
		})
	})
}

func (h *windowHost) treeRowButton(tree *workspace.Tree, entry treeEntry, depth int, open *ui.Signal[bool]) {
	m := theme.DefaultMotion()
	activePath := filepath.Join(tree.Root(), filepath.FromSlash(entry.RelPath))
	row := ui.ButtonBase().Label(entry.Name).KeepFocus().OnClick(func() {
		live := tree.Node(entry.RelPath)
		if live == nil {
			return
		}
		if live.IsDir {
			h.ctrl.ToggleFolder(live)
			h.syncTreeSignals()
		} else {
			_ = h.ctrl.OpenNode(live)
		}
	}).Style(style.Width(style.Fill), style.Height(h.metrics.TreeRowHeight), style.Shrink(0),
		style.Radius(h.metrics.RadiusInner), style.Align(style.Center), style.Gap(6),
		style.Padding(0, 6, 0, float32(6+depth*14)),
		h.animateAttr(theme.HoverTransition(m)),
		style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			if h.activeDocPath.Get() == activePath {
				return style.Of(
					style.Background(pal.StateSelected),
					style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(220))),
				)
			}
			return style.Of(
				style.Background(style.Transparent),
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(220))),
			)
		}))
	row.PopoverMenu(func(m *ui.Menu) { h.treeMenu(m, tree, tree.Node(entry.RelPath)) })
	row.Children(func() {
		if entry.IsDir {
			ui.Icon(iconChevronRight).Style(style.Width(9), style.Height(9), style.Shrink(0),
				style.Rotate(func() float32 {
					if open != nil && open.Get() {
						return 90
					}
					return 0
				}),
				h.animateAttr(&ui.Transition{Animation: ui.Animation{Duration: m.ChevronRotate}, Pose: true}),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted.Alpha(0.8) }))
			ui.Icon(iconFolder).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color { return h.pal.Get().TextMuted }))
		} else {
			ui.Box().Style(style.Width(9), style.Shrink(0))
			ui.Icon(iconDoc).Style(style.Width(14), style.Height(14), style.Shrink(0),
				style.TextColor(func() style.Color {
					if h.activeDocPath.Get() == activePath {
						return h.pal.Get().Accent
					}
					return h.pal.Get().TextMuted
				}))
		}
		ui.Dynamic(func() {
			if h.treeRenameRel.Get() == entry.RelPath {
				h.treeRenameField()
				return
			}
			ui.Text(entry.Name).Style(style.FontSize(12.5), style.SingleLine(true), style.Grow(1),
				style.TextColor(func() style.Color {
					if entry.IsDir || h.activeDocPath.Get() == activePath {
						return h.pal.Get().Text
					}
					return h.pal.Get().TextSecondary
				}))
		})
		ui.Dynamic(func() {
			_ = h.gitRev.Get()
			live := tree.Node(entry.RelPath)
			if live == nil {
				return
			}
			if live.Status == workspace.GitModified {
				ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Shrink(0),
					style.Background(func() style.Color { return h.pal.Get().GitModified }))
			} else if live.Status == workspace.GitAdded || live.Status == workspace.GitUntracked {
				ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Shrink(0),
					style.Background(func() style.Color { return h.pal.Get().GitAdded }))
			}
		})
	})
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
		style.Padding(0, 8, 0, float32(8+(min(heading.Level, 3)-1)*12)),
		h.animateAttr(theme.HoverTransition(theme.DefaultMotion())))
	if active {
		row.Style(style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Background(pal.StateSelected),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(220))),
			)
		}))
	} else {
		row.Style(style.Dynamic(func() style.Attr {
			pal := h.pal.Get()
			return style.Of(
				style.Hover(style.Background(pal.StateHover)),
				style.Pressed(style.Background(pal.StatePressed), style.Scale(h.pressScale(220))),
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
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Clicks >= 2 {
				h.sidebarW.Set(h.metrics.SidebarDefaultW)
				h.ctrl.SetSidebarWidth(h.id, h.metrics.SidebarDefaultW)
				return
			}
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
