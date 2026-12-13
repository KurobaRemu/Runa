package uiapp

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type tabDragFixture struct {
	ctrl    *Controller
	app     *App
	wins    []*shell.WindowState
	hosts   []*windowHost
	testers []*ui.Tester
}

// mountTabDragWindows builds windows with the given tab counts, each tab a
// real file so double-clicking an active tab renames it in place rather than
// asking where to save a draft.
func mountTabDragWindows(t *testing.T, shape ...int) *tabDragFixture {
	t.Helper()
	ctrl := testController(t)
	state := ctrl.App()
	for len(state.Windows()) > 0 {
		win := state.Windows()[0]
		for len(win.Tabs) > 0 {
			if err := state.CloseTab(win.ID, win.Tabs[0].ID); err != nil {
				t.Fatal(err)
			}
		}
		if state.Window(win.ID) != nil {
			if err := state.CloseWindow(win.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := t.TempDir()
	f := &tabDragFixture{ctrl: ctrl}
	for w, count := range shape {
		win := state.NewWindow()
		for i := 0; i < count; i++ {
			path := filepath.Join(dir, fmt.Sprintf("w%d-t%d.md", w, i))
			if err := os.WriteFile(path, []byte(fmt.Sprintf("# W%d T%d\n", w, i)), 0o644); err != nil {
				t.Fatal(err)
			}
			tab, err := state.AddTab(win.ID, path, true)
			if err != nil {
				t.Fatal(err)
			}
			tab.Title = fmt.Sprintf("W%dT%d", w, i)
		}
		f.wins = append(f.wins, win)
	}
	f.app = NewApp(ctrl, AppOptions{ForceLight: true})
	t.Cleanup(f.app.Close)
	for _, win := range f.wins {
		host := f.app.newHost(win.ID)
		tester := ui.NewTester(host.view, 1200, 800)
		f.hosts = append(f.hosts, host)
		f.testers = append(f.testers, tester)
	}
	return f
}

func tabControlBounds(t *testing.T, tester *ui.Tester, title string) ui.Rect {
	t.Helper()
	info, ok := tester.AccessByRole(ui.RoleButton, title)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("tab %q has no visible button at %v", title, info.Bounds)
	}
	return info.Bounds
}

func rectCenter(r ui.Rect) ui.Point {
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func beginTabDrag(t *testing.T, tester *ui.Tester, title string) (*ui.DraggedData, ui.Point) {
	t.Helper()
	from := rectCenter(tabControlBounds(t, tester, title))
	tester.Press(from, 0)
	tester.MoveTo(ui.Point{X: from.X + 12, Y: from.Y})
	drag := tester.DataDrag()
	if drag == nil {
		t.Fatalf("dragging tab %q started no data drag", title)
	}
	return drag, from
}

func dropTab(t *testing.T, host *windowHost, tester *ui.Tester, at ui.Point, drag *ui.DraggedData) {
	t.Helper()
	host.fallbackDropPoint = at
	host.dropInsertIdx.Set(1)
	tester.MoveTo(at)
	if op := tester.DropData(at, drag.Data, transfer.Move); op != transfer.Move {
		t.Fatalf("drop operation = %v, want move", op)
	}
	if host.dropInsertIdx.Peek() != -1 {
		t.Fatal("the insertion indicator survived the drop")
	}
}

func windowTitles(win *shell.WindowState) []string {
	out := make([]string, 0, len(win.Tabs))
	for _, tab := range win.Tabs {
		out = append(out, tab.Title)
	}
	return out
}

func wantTitles(t *testing.T, win *shell.WindowState, want ...string) {
	t.Helper()
	got := windowTitles(win)
	if len(got) != len(want) {
		t.Fatalf("titles = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("titles = %v, want %v", got, want)
		}
	}
}

func TestTabDragDataOnlyOffersPrivateFormat(t *testing.T) {
	data := tabDragData(tabDragPayload{SrcWinID: "win-1", TabID: "tab-1", Title: "Secret title"})
	formats := data.Formats()
	if len(formats) != 1 || formats[0] != tabDragFormat {
		t.Fatalf("drag formats = %v, want only %q", formats, tabDragFormat)
	}
	if _, err := data.Read(transfer.Text); err == nil {
		t.Fatal("tab drag exposed its title as plain text")
	}
}

func TestTabDragSameWindowLeftAndRightHalves(t *testing.T) {
	t.Run("left half inserts before the target", func(t *testing.T) {
		f := mountTabDragWindows(t, 3)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T2")
		target := tabControlBounds(t, f.testers[0], "W0T0")
		dropTab(t, f.hosts[0], f.testers[0], ui.Point{X: target.X + 2, Y: rectCenter(target).Y}, drag)
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[0], "W0T2", "W0T0", "W0T1")
	})
	t.Run("right half inserts after the target", func(t *testing.T) {
		f := mountTabDragWindows(t, 3)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T0")
		target := tabControlBounds(t, f.testers[0], "W0T1")
		dropTab(t, f.hosts[0], f.testers[0], ui.Point{X: target.X + target.W - 2, Y: rectCenter(target).Y}, drag)
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[0], "W0T1", "W0T0", "W0T2")
		if f.wins[0].ActiveTabID != f.wins[0].Tabs[2].ID {
			t.Fatal("reordering changed the active tab")
		}
	})
	t.Run("gap between pills keeps the neighboring slot", func(t *testing.T) {
		f := mountTabDragWindows(t, 3)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T2")
		left := tabControlBounds(t, f.testers[0], "W0T0")
		right := tabControlBounds(t, f.testers[0], "W0T1")
		gap := ui.Point{X: (left.X + left.W + right.X) / 2, Y: rectCenter(left).Y}
		dropTab(t, f.hosts[0], f.testers[0], gap, drag)
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[0], "W0T0", "W0T2", "W0T1")
	})
}

func TestTabDragAcrossWindows(t *testing.T) {
	t.Run("multi tab destination keeps insertion index", func(t *testing.T) {
		f := mountTabDragWindows(t, 2, 2)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T0")
		local, ok := drag.Local.(tabDragPayload)
		if !ok || local.SrcWinID != f.wins[0].ID || local.TabID != f.wins[0].Tabs[0].ID {
			t.Fatalf("drag local value = %#v, want the source tab payload", drag.Local)
		}
		if f.hosts[0].draggingTab.Peek() != f.wins[0].Tabs[0].ID {
			t.Fatal("the source tab is not marked as dragging")
		}
		target := tabControlBounds(t, f.testers[1], "W1T1")
		dropTab(t, f.hosts[1], f.testers[1], ui.Point{X: target.X + 2, Y: rectCenter(target).Y}, drag)
		if f.hosts[0].draggingTab.Peek() != "" {
			t.Fatal("the source tab stayed dimmed after the drop")
		}
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[0], "W0T1")
		wantTitles(t, f.wins[1], "W1T0", "W0T0", "W1T1")
		if f.wins[1].ActiveTabID != f.wins[1].Tabs[1].ID || f.ctrl.App().ActiveWindowID() != f.wins[1].ID {
			t.Fatal("the destination did not take the moved tab")
		}
		if f.hosts[0].draggingTab.Peek() != "" {
			t.Fatal("the source tab stayed dimmed")
		}
	})
	t.Run("trailing strip appends", func(t *testing.T) {
		f := mountTabDragWindows(t, 2, 2)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T0")
		target := tabControlBounds(t, f.testers[1], "W1T1")
		dropTab(t, f.hosts[1], f.testers[1], ui.Point{X: target.X + target.W + 120, Y: rectCenter(target).Y}, drag)
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[1], "W1T0", "W1T1", "W0T0")
	})
	t.Run("single tab window takes a drop on its title", func(t *testing.T) {
		f := mountTabDragWindows(t, 2, 1)
		drag, _ := beginTabDrag(t, f.testers[0], "W0T1")
		target := tabControlBounds(t, f.testers[1], "W1T0")
		dropTab(t, f.hosts[1], f.testers[1], rectCenter(target), drag)
		f.testers[0].FinishDataDrag(transfer.Result{Operation: transfer.Move})
		wantTitles(t, f.wins[0], "W0T0")
		wantTitles(t, f.wins[1], "W1T0", "W0T1")
	})
}

func TestTabDragTearOff(t *testing.T) {
	t.Run("forty points outside tears a new window", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		beginTabDrag(t, f.testers[0], "W0T0")
		f.hosts[0].dropInsertIdx.Set(1)
		f.testers[0].FinishDataDrag(transfer.Result{Canceled: true, Point: image.Pt(1240, 44)})
		if len(f.ctrl.App().Windows()) != 2 {
			t.Fatalf("windows = %d, want 2", len(f.ctrl.App().Windows()))
		}
		wantTitles(t, f.wins[0], "W0T1")
		moved := f.ctrl.App().ActiveWindow()
		if moved == nil || len(moved.Tabs) != 1 || moved.Tabs[0].Title != "W0T0" {
			t.Fatalf("torn-off window = %+v", moved)
		}
		if f.hosts[0].draggingTab.Peek() != "" {
			t.Fatal("the source tab stayed dimmed after tear-off")
		}
		if f.hosts[0].dropInsertIdx.Peek() != -1 {
			t.Fatal("the insertion indicator survived tear-off")
		}
	})
	t.Run("below the tab bar tears a new window", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		beginTabDrag(t, f.testers[0], "W0T1")
		f.testers[0].FinishDataDrag(transfer.Result{Canceled: true, Point: image.Pt(600, 100)})
		if len(f.ctrl.App().Windows()) != 2 {
			t.Fatalf("windows = %d, want 2", len(f.ctrl.App().Windows()))
		}
	})
	t.Run("less than forty points stays", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		beginTabDrag(t, f.testers[0], "W0T0")
		f.testers[0].FinishDataDrag(transfer.Result{Canceled: true, Point: image.Pt(1210, 50)})
		if len(f.ctrl.App().Windows()) != 1 {
			t.Fatalf("windows = %d, want 1", len(f.ctrl.App().Windows()))
		}
		wantTitles(t, f.wins[0], "W0T0", "W0T1")
	})
	t.Run("escape cancels", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		beginTabDrag(t, f.testers[0], "W0T0")
		f.testers[0].FinishDataDrag(transfer.Result{Canceled: true, Escaped: true, Point: image.Pt(2400, 400)})
		if len(f.ctrl.App().Windows()) != 1 {
			t.Fatalf("windows = %d, want 1", len(f.ctrl.App().Windows()))
		}
	})
	t.Run("a single tab refuses", func(t *testing.T) {
		f := mountTabDragWindows(t, 1)
		f.ctrl.mu.Lock()
		f.ctrl.config.HideSingleTabBar = false
		f.ctrl.mu.Unlock()
		f.ctrl.Touch()
		f.testers[0].Frame()
		beginTabDrag(t, f.testers[0], "W0T0")
		f.testers[0].FinishDataDrag(transfer.Result{Canceled: true, Point: image.Pt(2400, 400)})
		if len(f.ctrl.App().Windows()) != 1 {
			t.Fatalf("windows = %d, want 1", len(f.ctrl.App().Windows()))
		}
	})
}

func TestTabClickRenameAndCloseStillWork(t *testing.T) {
	t.Run("clicking an inactive tab switches", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		if f.wins[0].ActiveTabID != f.wins[0].Tabs[1].ID {
			t.Fatal("the last tab is not active before the click")
		}
		if err := f.testers[0].Click("W0T0"); err != nil {
			t.Fatal(err)
		}
		if f.wins[0].ActiveTabID != f.wins[0].Tabs[0].ID {
			t.Fatal("clicking the inactive tab did not switch")
		}
		if f.testers[0].DataDrag() != nil {
			t.Fatal("a click started a drag")
		}
	})
	t.Run("double clicking the active tab renames", func(t *testing.T) {
		f := mountTabDragWindows(t, 2)
		active := f.wins[0].ActiveTab()
		at := rectCenter(tabControlBounds(t, f.testers[0], active.Title))
		f.testers[0].PressButton(at, 0, 2)
		f.testers[0].ReleaseButton(at, 0)
		if !f.hosts[0].renaming.Peek() {
			t.Fatal("double clicking the active tab did not start renaming")
		}
	})
	t.Run("close button closes without a drag", func(t *testing.T) {
		f := mountTabDragWindows(t, 3)
		closeLabel := i18n.T(f.ctrl.Language(), i18n.CommandClosePaneOrTab)
		if err := f.testers[0].Click(closeLabel); err != nil {
			t.Fatal(err)
		}
		if len(f.wins[0].Tabs) != 2 {
			t.Fatalf("tabs = %d, want 2", len(f.wins[0].Tabs))
		}
		if f.testers[0].DataDrag() != nil {
			t.Fatal("clicking close started a drag")
		}
	})
}

func TestSingleTitleTabDropDrawsInsertLine(t *testing.T) {
	f := mountTabDragWindows(t, 1)
	rect := tabControlBounds(t, f.testers[0], "W0T0")
	f.testers[0].Frame()
	img := f.testers[0].Image()
	scale := float32(img.Bounds().Dx()) / 1200
	edge := image.Rect(
		int((rect.X+rect.W-2)*scale), int((rect.Y+4)*scale),
		int((rect.X+rect.W+3)*scale), int((rect.Y+rect.H-4)*scale),
	).Intersect(img.Bounds())
	target := f.app.pal.Peek().Accent
	before := countColorBounds(img, edge, target, 12)
	f.hosts[0].dropInsertIdx.Set(len(f.wins[0].Tabs))
	f.testers[0].Frame()
	after := countColorBounds(f.testers[0].Image(), edge, target, 12)
	if after <= before {
		t.Fatalf("single-title drop accent pixels = %d, want more than %d", after, before)
	}
}

func TestTabStripGapStillDragsWindow(t *testing.T) {
	f := mountTabDragWindows(t, 2)
	left := tabControlBounds(t, f.testers[0], "W0T0")
	right := tabControlBounds(t, f.testers[0], "W0T1")
	gap := ui.Point{X: (left.X + left.W + right.X) / 2, Y: rectCenter(left).Y}
	if !f.testers[0].DragRegionAt(gap) {
		t.Fatal("the gap between two tab pills is no longer a window drag region")
	}
}

func TestShouldTearOffTab(t *testing.T) {
	bounds := mygo.Rectangle{X: 100, Y: 100, Width: 800, Height: 600}
	cases := []struct {
		name     string
		point    image.Point
		tabCount int
		want     bool
	}{
		{name: "one tab never", point: image.Pt(2000, 2000), tabCount: 1, want: false},
		{name: "inside near the tab bar", point: image.Pt(500, 120), tabCount: 2, want: false},
		{name: "inside the top edge of the tab bar", point: image.Pt(500, 102), tabCount: 2, want: false},
		{name: "just above the window in the menu bar", point: image.Pt(500, 95), tabCount: 2, want: false},
		{name: "forty points above the window", point: image.Pt(500, 60), tabCount: 2, want: true},
		{name: "outside by 39", point: image.Pt(61, 144), tabCount: 2, want: false},
		{name: "outside by 40", point: image.Pt(60, 144), tabCount: 2, want: true},
		{name: "below the bar by 39", point: image.Pt(500, 183), tabCount: 2, want: false},
		{name: "below the bar by 40", point: image.Pt(500, 184), tabCount: 2, want: true},
		{name: "inside but far below the bar", point: image.Pt(500, 500), tabCount: 2, want: true},
		{name: "right by 40", point: image.Pt(940, 144), tabCount: 2, want: true},
		{name: "corner distance over 40", point: image.Pt(930, 184), tabCount: 2, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldTearOffTab(bounds, 44, tc.point, tc.tabCount); got != tc.want {
				t.Fatalf("shouldTearOffTab(%v, 44, %v, %d) = %v, want %v", bounds, tc.point, tc.tabCount, got, tc.want)
			}
		})
	}
}

func TestClampWindowPosToWorkArea(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	second := mygo.Rectangle{X: 1440, Y: 25, Width: 1920, Height: 1055}
	small := mygo.Rectangle{X: 10, Y: 20, Width: 500, Height: 300}
	cases := []struct {
		name  string
		point image.Point
		work  mygo.Rectangle
		winW  int
		winH  int
		wantX int
		wantY int
	}{
		{name: "centers and clamps the top", point: image.Pt(700, 400), work: primary, winW: 1200, winH: 800, wantX: 100, wantY: 100},
		{name: "clamps the left and top", point: image.Pt(10, 10), work: primary, winW: 1200, winH: 800, wantX: 0, wantY: 25},
		{name: "clamps the right and bottom", point: image.Pt(2000, 2000), work: primary, winW: 1200, winH: 800, wantX: 240, wantY: 100},
		{name: "a window larger than the work area takes its origin", point: image.Pt(100, 100), work: small, winW: 1200, winH: 800, wantX: 10, wantY: 20},
		{name: "a second display keeps its own origin", point: image.Pt(2000, 500), work: second, winW: 1200, winH: 800, wantX: 1440, wantY: 280},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x, y := clampWindowPosToWorkArea(tc.point, tc.winW, tc.winH, tc.work)
			if x != tc.wantX || y != tc.wantY {
				t.Fatalf("clamp = (%d, %d), want (%d, %d)", x, y, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestTabInsertionSlot(t *testing.T) {
	r := ui.Rect{X: 100, Y: 10, W: 80, H: 26}
	cases := []struct {
		name string
		at   ui.Point
		want int
	}{
		{name: "left half", at: ui.Point{X: 110, Y: 20}, want: 3},
		{name: "right half", at: ui.Point{X: 170, Y: 20}, want: 4},
		{name: "center is the right half", at: ui.Point{X: 140, Y: 20}, want: 4},
		{name: "away from the tab", at: ui.Point{X: 0, Y: 0}, want: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tabInsertionSlot(r, 3, tc.at); got != tc.want {
				t.Fatalf("slot = %d, want %d", got, tc.want)
			}
		})
	}
}
