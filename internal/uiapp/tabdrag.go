package uiapp

import (
	"encoding/json"
	"image"
	"math"

	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// tabDragFormat carries a tab payload to a window of the same process. The
// live Go value travels as the native drag's local value; this serialized
// representation keeps the drag a real data drag and lets tests and other
// processes read which tab it names.
const tabDragFormat transfer.Format = "application/vnd.runa.tab+json"

// tabDragPayload names the tab a drag moves.
type tabDragPayload struct {
	SrcWinID string `json:"srcWinID"`
	TabID    string `json:"tabID"`
	Title    string `json:"title"`
}

func tabDragData(p tabDragPayload) transfer.Data {
	raw, _ := json.Marshal(p)
	return transfer.New(transfer.NewItem(transfer.Bytes(tabDragFormat, raw)))
}

func decodeTabDrag(drop transfer.Drop) (tabDragPayload, bool) {
	raw, err := drop.Data.Read(tabDragFormat)
	if err != nil {
		return tabDragPayload{}, false
	}
	var p tabDragPayload
	if json.Unmarshal(raw, &p) != nil || p.SrcWinID == "" || p.TabID == "" {
		return tabDragPayload{}, false
	}
	return p, true
}

func (h *windowHost) tabDragOptions(p tabDragPayload) transfer.DragOptions {
	return transfer.DragOptions{
		// MyGo's typed in-process targets negotiate against Copy. Offer it
		// beside Move so native cross-window drags keep their live local
		// value and pointer coordinates; dropTabAt still always moves.
		Operations: transfer.Move | transfer.Copy,
		Done:       func(result transfer.Result) { h.tabDragDone(p, result) },
	}
}

// tabDrop wires an element to take a dragged tab. valueSlot computes the
// insertion slot from a typed drop's window point; dataSlot serves the
// serialized fallback, which has no point of its own, and is the last point
// the element saw a pointer at.
func (h *windowHost) tabDrop(el ui.Element, valueSlot func(ui.Point) int, dataSlot func() int) ui.Element {
	return el.
		OnDragOver(func(_ tabDragPayload, over bool) {
			if !over {
				h.dropInsertIdx.Set(-1)
			}
		}).
		OnDragMove(func(_ tabDragPayload, at ui.Point) {
			h.dropInsertIdx.Set(valueSlot(at))
		}).
		OnDrop(func(p tabDragPayload, at ui.Point) {
			h.dropTabAt(p, valueSlot(at))
		}).
		OnDataDragOver(func(_ transfer.Offer, over bool) {
			if !over {
				h.dropInsertIdx.Set(-1)
			}
		}).
		OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{tabDragFormat}, Operations: transfer.Move},
			func(drop transfer.Drop) {
				if p, ok := decodeTabDrag(drop); ok {
					h.dropTabAt(p, dataSlot())
				}
			})
}

// tabInsertionSlot returns the slot a pointer at names for the tab at base:
// its left half inserts before it, its right half after it. A point that did
// not land on the tab, as a serialized fallback with no pointer history,
// inserts after it.
func tabInsertionSlot(r ui.Rect, base int, at ui.Point) int {
	if at.X < r.X || at.X > r.X+r.W || at.Y < r.Y || at.Y > r.Y+r.H {
		return base + 1
	}
	if at.X < r.X+r.W/2 {
		return base
	}
	return base + 1
}

// tabDropSlotAt maps a point outside the pills to the insertion slot nearest
// the pills around it. This keeps the 4 DIP gaps between pills from reading
// as a drop after every tab.
func tabDropSlotAt(pills []ui.Element, tabCount int, at ui.Point) int {
	for index, pill := range pills {
		bounds := pill.Bounds()
		if bounds.W > 0 && at.X < bounds.X+bounds.W/2 {
			return index
		}
	}
	return tabCount
}

func (h *windowHost) dropTabAt(p tabDragPayload, index int) {
	h.dropInsertIdx.Set(-1)
	if h.draggingTab.Peek() == p.TabID {
		h.draggingTab.Set("")
	}
	if src := h.hostFor(p.SrcWinID); src != nil && src != h {
		src.dropInsertIdx.Set(-1)
		if src.draggingTab.Peek() == p.TabID {
			src.draggingTab.Set("")
		}
	}
	if _, err := h.ctrl.MoveTabToWindow(p.SrcWinID, p.TabID, h.id, index); err != nil {
		return
	}
	h.syncWindowsNative()
	if h.win != nil {
		h.win.Focus()
	}
}

// dataDropPoint is where the serialized fallback dropped, in window DIPs.
// A native window reads the system's cursor; a headless host has no cursor,
// so its test sets the point beside the event.
func (h *windowHost) dataDropPoint() ui.Point {
	if h.win == nil {
		return h.fallbackDropPoint
	}
	at := mygo.Screen.CursorScreenPoint()
	bounds := h.win.Bounds()
	return ui.Point{X: float32(at.X - bounds.X), Y: float32(at.Y - bounds.Y)}
}

func (h *windowHost) tabDragDone(p tabDragPayload, result transfer.Result) {
	h.dropInsertIdx.Set(-1)
	if h.draggingTab.Peek() == p.TabID {
		h.draggingTab.Set("")
	}
	if !result.Canceled || result.Escaped || result.Err != nil {
		return
	}
	win := h.ctrl.App().Window(p.SrcWinID)
	if win == nil || len(win.Tabs) < 2 || !tabInWindow(win, p.TabID) {
		return
	}
	bounds := h.dragWindowBounds()
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	if !shouldTearOffTab(bounds, int(h.metrics.TitleBarHeight), result.Point, len(win.Tabs)) {
		return
	}
	dst, err := h.ctrl.MoveTabToNewWindow(p.SrcWinID, p.TabID)
	if err != nil || dst == nil {
		return
	}
	if h.win != nil {
		x, y := clampWindowPosToWorkArea(result.Point, 1200, 800,
			mygo.Screen.DisplayNearestPoint(mygo.Point{X: result.Point.X, Y: result.Point.Y}).WorkArea)
		h.setPendingWindowPos(dst.ID, mygo.Point{X: x, Y: y})
	}
	h.syncWindowsNative()
	h.takePendingWindowPos(dst.ID)
	if host := h.hostFor(dst.ID); host != nil && host.win != nil {
		width, height := host.win.Size()
		x, y := clampWindowPosToWorkArea(result.Point, width, height,
			mygo.Screen.DisplayNearestPoint(mygo.Point{X: result.Point.X, Y: result.Point.Y}).WorkArea)
		host.win.SetPosition(x, y)
		host.win.Focus()
	}
}

func tabInWindow(win *shell.WindowState, tabID string) bool {
	for _, tab := range win.Tabs {
		if tab.ID == tabID {
			return true
		}
	}
	return false
}

// dragWindowBounds returns the source window in screen coordinates. A
// headless host has no native window; its content size and origin stand in
// so the tear-off decision stays testable without touching the platform.
func (h *windowHost) dragWindowBounds() mygo.Rectangle {
	if h.win != nil {
		return h.win.Bounds()
	}
	if h.ctx != nil {
		size := h.ctx.Size().Get()
		return mygo.Rectangle{Width: int(size.Width), Height: int(size.Height)}
	}
	return mygo.Rectangle{}
}

// shouldTearOffTab reports whether letting a tab go at dropPt tears it into
// a window of its own: the source keeps at least one tab, and the point is at
// least 40 DIPs outside the window or below its tab bar.
func shouldTearOffTab(winBounds mygo.Rectangle, tabBarHeight int, dropPt image.Point, tabCount int) bool {
	if tabCount < 2 {
		return false
	}
	return outsideWindowDistance(winBounds, dropPt) >= 40 ||
		verticalDistanceFromTabBar(winBounds, tabBarHeight, dropPt) >= 40
}

func outsideWindowDistance(winBounds mygo.Rectangle, dropPt image.Point) int {
	dx := max(winBounds.X-dropPt.X, 0, dropPt.X-(winBounds.X+winBounds.Width))
	dy := max(winBounds.Y-dropPt.Y, 0, dropPt.Y-(winBounds.Y+winBounds.Height))
	return int(math.Hypot(float64(dx), float64(dy)))
}

func verticalDistanceFromTabBar(winBounds mygo.Rectangle, tabBarHeight int, dropPt image.Point) int {
	return dropPt.Y - (winBounds.Y + tabBarHeight)
}

// clampWindowPosToWorkArea puts a window's top left under the drop cursor,
// centered across it with the cursor near the tab bar, then keeps the whole
// window inside the display's work area.
func clampWindowPosToWorkArea(dropPt image.Point, winW, winH int, workArea mygo.Rectangle) (int, int) {
	x, y := dropPt.X-winW/2, dropPt.Y-16
	maxX := workArea.X + workArea.Width - winW
	if maxX < workArea.X {
		x = workArea.X
	} else {
		x = max(workArea.X, min(x, maxX))
	}
	maxY := workArea.Y + workArea.Height - winH
	if maxY < workArea.Y {
		y = workArea.Y
	} else {
		y = max(workArea.Y, min(y, maxY))
	}
	return x, y
}

// tabInsertLine draws one edge of the insertion indicator. It is always in
// the tree and only its opacity follows dropInsertIdx, so dragging across a
// tab bar never rebuilds layout or drops the drag source.
func (h *windowHost) tabInsertLine(slot func() int, left bool) {
	edge := style.Right(-1)
	if left {
		edge = style.Left(-1)
	}
	ui.Box().Style(style.Position(style.Absolute), style.Top(3), style.Bottom(3), edge,
		style.Width(2), style.Radius(1),
		style.Background(func() style.Color { return h.pal.Get().Accent }),
		style.Opacity(func() float32 {
			if slot == nil {
				return 0
			}
			at := slot()
			if at < 0 || h.dropInsertIdx.Get() != at {
				return 0
			}
			return 1
		}))
}
