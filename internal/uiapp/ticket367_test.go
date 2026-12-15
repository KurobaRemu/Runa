package uiapp

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/keymap"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func ticket367Visible(tester *ui.Tester, role ui.AccessRole, name string) (ui.AccessInfo, bool) {
	for _, info := range tester.AccessAll() {
		if info.Role == role && info.Name == name && !info.Offscreen &&
			info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func ticket367MustVisible(t *testing.T, tester *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := ticket367Visible(tester, role, name)
	if !ok {
		t.Fatalf("%v %q is not visible", role, name)
	}
	return info
}

func ticket367ScrollToVisible(t *testing.T, tester *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	if info, ok := ticket367Visible(tester, role, name); ok {
		return info
	}
	point := ui.Point{X: prefsWidth / 2, Y: prefsHeight / 2}
	for i := 0; i < 12; i++ {
		tester.Scroll(point, 0, 160)
		tester.Frame()
		if info, ok := ticket367Visible(tester, role, name); ok {
			return info
		}
	}
	t.Fatalf("%v %q did not scroll into view", role, name)
	return ui.AccessInfo{}
}

func ticket367FocusedControl(t *testing.T, tester *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	for _, info := range tester.AccessAll() {
		if info.Name == name && info.Focused {
			return info
		}
	}
	t.Fatalf("control %q is not focused", name)
	return ui.AccessInfo{}
}

func ticket367PrefsApp(t *testing.T, configure func(*settings.Settings)) (*App, *prefsState, *ui.Tester) {
	t.Helper()
	controller := testController(t)
	cfg := controller.Config()
	cfg.Appearance = settings.AppearanceLight
	if configure != nil {
		configure(&cfg)
	}
	if err := controller.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(controller, AppOptions{ForceLight: true, Headless: true})
	t.Cleanup(func() { app.Close() })
	prefs := app.ensurePrefs()
	tester := ui.NewTester(app.prefsView, prefsWidth, prefsHeight)
	tester.Frame()
	assertCleanGraph(t, tester)
	return app, prefs, tester
}

func ticket367Tab(t *testing.T, tester *ui.Tester, key i18n.Key) {
	t.Helper()
	name := i18n.T(i18n.LangEN, key)
	info := ticket367MustVisible(t, tester, ui.RoleButton, name)
	tester.ClickAt(info.Bounds.Center())
	tester.Frame()
	ticket366Settle(t, tester)
}

func ticket367FinishTheme(app *App) {
	if app.tr != nil {
		app.finishTransition()
	}
}

func ticket367Abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func ticket367ColorDistance(left, right style.Color) int {
	return max(ticket367Abs(int(left.R)-int(right.R)),
		max(ticket367Abs(int(left.G)-int(right.G)), ticket367Abs(int(left.B)-int(right.B))))
}

func ticket367BestOklabProgress(got, from, to style.Color) (float32, int) {
	bestProgress, best := float32(0), 1<<30
	for i := 0; i <= 1000; i++ {
		progress := float32(i) / 1000
		candidate := theme.LerpColorOklab(from, to, progress)
		if distance := ticket367ColorDistance(got, candidate); distance < best {
			bestProgress = progress
			best = distance
		}
	}
	return bestProgress, best
}

func ticket367RegionMask(tester *ui.Tester, width, height float32, rect ui.Rect) []bool {
	img := tester.Image()
	background := ticket366Pixel(img, width, height, ui.Point{X: rect.X + 1, Y: rect.Y + 1})
	mask := make([]bool, 0, int(rect.W)*int(rect.H))
	for y := rect.Y; y < rect.Y+rect.H; y++ {
		for x := rect.X; x < rect.X+rect.W; x++ {
			pixel := ticket366Pixel(img, width, height, ui.Point{X: x, Y: y})
			diff := max(ticket366Abs(int(pixel[0])-int(background[0])),
				max(ticket366Abs(int(pixel[1])-int(background[1])), ticket366Abs(int(pixel[2])-int(background[2]))))
			mask = append(mask, diff > 30)
		}
	}
	return mask
}

func ticket367MaskDiff(left, right []bool) int {
	if len(left) != len(right) {
		return 1 << 30
	}
	diff := 0
	for i := range left {
		if left[i] != right[i] {
			diff++
		}
	}
	return diff
}

func ticket367ExactCount(texts []string, want string) int {
	count := 0
	for _, text := range texts {
		if text == want {
			count++
		}
	}
	return count
}

func ticket367WaitFindState(t *testing.T, host *windowHost, tester *ui.Tester, wantCount int) {
	t.Helper()
	tester.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if host.findBar.done && host.findBar.count == wantCount {
			return
		}
		time.Sleep(2 * time.Millisecond)
		tester.Frame()
	}
	t.Fatalf("find did not settle to count %d: count=%d done=%v", wantCount, host.findBar.count, host.findBar.done)
}

func TestTicket367PaletteSpringAndPointerMotionOnly(t *testing.T) {
	_, host, tester := mountRenderedApp(t, 1000, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	win := host.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("palette fixture has no focused pane")
	}

	host.openPalette(paletteCommand)
	tester.Frame()
	if !host.paletteOpen.Peek() {
		t.Fatal("command palette did not open")
	}
	if !tester.Animating() {
		t.Fatal("DialogBase palette spring did not start")
	}
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("DialogBase palette spring did not settle")
	}
	if len(host.palette.rows) < 3 {
		t.Fatalf("palette rendered %d rows, want at least 3", len(host.palette.rows))
	}
	assertCleanGraph(t, tester)

	row0 := host.palette.rows[0].Bounds()
	if row0.W <= 0 || row0.H <= 0 {
		t.Fatalf("palette row 0 has empty bounds: %+v", row0)
	}
	stationary := row0.Center()
	tester.MoveTo(stationary)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != 0 {
		t.Fatalf("initial row selection = %d, want 0", got)
	}

	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != 1 {
		t.Fatalf("Down selected %d, want 1", got)
	}
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != 2 {
		t.Fatalf("Ctrl+N selected %d, want 2", got)
	}
	if !host.palette.hasPtr {
		t.Fatal("keyboard navigation cleared pointer baseline")
	}

	tester.MoveTo(stationary)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != 2 {
		t.Fatalf("stationary pointer coordinate hijacked selection to %d", got)
	}

	moved := ui.Point{X: stationary.X + 8, Y: stationary.Y + 4}
	if moved.X < row0.X || moved.X >= row0.X+row0.W || moved.Y < row0.Y || moved.Y >= row0.Y+row0.H {
		t.Fatalf("moved point %v escaped row 0 bounds %+v", moved, row0)
	}
	tester.MoveTo(moved)
	tester.Frame()
	if got := host.palette.selected.Peek(); got != 0 {
		t.Fatalf("first genuine pointer motion after keyboard navigation selected %d, want 0", got)
	}

	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if host.paletteOpen.Peek() {
		t.Fatal("Escape did not close the palette")
	}
	ticket366Settle(t, tester)
	if ed, ok := host.editors[leaf.PaneID]; !ok || !ed.Focused() {
		t.Fatal("palette Escape did not restore editor focus")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367FindBarSlideReplaceAndShake(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("find fixture has no focused pane")
	}

	app.command(keymap.CmdFind)
	tester.Frame()
	if !host.findOpen.Peek() {
		t.Fatal("CmdFind did not open the find bar")
	}
	if !tester.Animating() {
		t.Fatal("find bar slide-in did not animate")
	}
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("find bar slide-in did not settle")
	}
	if !tester.Focused(i18n.T(i18n.LangEN, i18n.CommandFind)) {
		t.Fatal("find query input did not take focus")
	}

	toggleName := i18n.T(i18n.LangEN, i18n.FindToggleReplace)
	toggle := ticket366ButtonNamed(t, tester, toggleName)
	tester.ClickAt(toggle.Bounds.Center())
	tester.Frame()
	if !host.findBar.replaceShown.Peek() {
		t.Fatal("replace toggle did not open the replace row")
	}
	if !tester.Animating() {
		t.Fatal("replace Collapse open did not animate")
	}
	replaceLabel := i18n.T(i18n.LangEN, i18n.FindReplacePlaceholder)
	if _, ok := tester.AccessNamed(replaceLabel); !ok {
		t.Fatal("replace field did not appear while Collapse was opening")
	}
	ticket366Settle(t, tester)
	openFinal := ticket367MustVisible(t, tester, ui.RoleTextField, replaceLabel)
	if openFinal.Bounds.H <= 0 {
		t.Fatalf("replace field has zero height after opening: %+v", openFinal.Bounds)
	}

	toggle = ticket366ButtonNamed(t, tester, toggleName)
	tester.ClickAt(toggle.Bounds.Center())
	tester.Frame()
	if host.findBar.replaceShown.Peek() {
		t.Fatal("replace toggle did not collapse the replace row")
	}
	if !tester.Animating() {
		t.Fatal("replace Collapse close did not animate")
	}
	ticket366Settle(t, tester)
	if _, ok := tester.AccessNamed(replaceLabel); ok {
		t.Fatal("replace field remained after Collapse finished")
	}

	host.findBar.query.Set("zzznomatchxyz")
	ticket367WaitFindState(t, host, tester, 0)
	if !host.findBar.done || host.findBar.count != 0 {
		t.Fatalf("zero-match finder state done=%v count=%d", host.findBar.done, host.findBar.count)
	}
	ticket366Settle(t, tester)
	if !tester.Focused(i18n.T(i18n.LangEN, i18n.CommandFind)) {
		t.Fatal("find query input lost focus after collapsing replace")
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if host.findBar.shake == nil {
		t.Fatal("zero-match Enter did not allocate the find shake animation")
	}
	if !tester.Animating() {
		t.Fatal("zero-match Enter did not start the shake animation")
	}
	tester.Advance(48 * time.Millisecond)
	if math.Abs(float64(host.findBar.shake.Peek())) < 0.05 {
		t.Fatalf("find shake amplitude stayed zero while animating: %v", host.findBar.shake.Peek())
	}
	ticket366Settle(t, tester)
	if math.Abs(float64(host.findBar.shake.Peek())) > 0.001 {
		t.Fatalf("find shake did not settle to zero: %v", host.findBar.shake.Peek())
	}

	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if host.findOpen.Peek() {
		t.Fatal("Escape did not close the find bar")
	}
	ticket366Settle(t, tester)
	if ed, ok := host.editors[leaf.PaneID]; !ok || !ed.Focused() {
		t.Fatal("find Escape did not restore editor focus")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367FindBarNumericCountAndReduceMotion(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 1100, 700, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	app.command(keymap.CmdFind)
	tester.Frame()
	ticket366Settle(t, tester)

	host.findBar.query.Set("zzznomatchxyz")
	ticket367WaitFindState(t, host, tester, 0)
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("zero-match state left an animation running")
	}

	host.findBar.query.Set("Runa")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if host.findBar.done && host.findBar.count > 0 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if host.findBar.count != 6 || !host.findBar.done {
		t.Fatalf("matching finder state count=%d done=%v, want 6 and done", host.findBar.count, host.findBar.done)
	}
	tester.Frame()
	if !tester.Animating() {
		t.Fatal("numeric find count change did not animate")
	}
	ticket366Settle(t, tester)
	wantCount := fmt.Sprintf(i18n.T(i18n.LangEN, i18n.FindCountCurrent), host.findBar.current, host.findBar.count)
	if host.findBar.current <= 0 {
		t.Fatalf("matching finder current = %d, want > 0", host.findBar.current)
	}
	if !tester.HasExactText(wantCount) {
		t.Fatalf("find count %q is not rendered", wantCount)
	}

	host.findBar.query.Set("")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	ticket366Settle(t, tester)
	if host.findOpen.Peek() {
		t.Fatal("Escape did not close the find bar before reduce-motion check")
	}

	tester.SetReduceMotion(true)
	tester.Frame()
	if !host.reduceMotion.Peek() {
		t.Fatal("reduce-motion preference did not propagate to the window")
	}
	app.command(keymap.CmdFind)
	tester.Frame()
	if !host.findOpen.Peek() {
		t.Fatal("reduced-motion find bar did not open")
	}
	if tester.Animating() {
		t.Fatal("reduced-motion find bar slide did not settle immediately")
	}
	toggle := ticket366ButtonNamed(t, tester, i18n.T(i18n.LangEN, i18n.FindToggleReplace))
	tester.ClickAt(toggle.Bounds.Center())
	tester.Frame()
	if !host.findBar.replaceShown.Peek() {
		t.Fatal("reduced-motion replace toggle did not open")
	}
	if tester.Animating() {
		t.Fatal("reduced-motion replace Collapse did not settle immediately")
	}
	host.findBar.query.Set("zzznomatchxyz")
	ticket367WaitFindState(t, host, tester, 0)
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("zero-match count fade left an animation before stepFind")
	}
	host.stepFind(1)
	tester.Frame()
	if tester.Animating() {
		t.Fatal("reduced-motion zero-match Enter shake did not snap")
	}
	if host.findBar.shake == nil || host.findBar.shake.Peek() != 0 {
		t.Fatalf("reduced-motion shake state = %v, want zero", host.findBar.shake)
	}
	tester.Advance(400 * time.Millisecond)
	if tester.Animating() {
		t.Fatal("reduced-motion find path left a dangling animation")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367StatsPopoverAndToastStack(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil {
		t.Fatal("stats fixture has no active document")
	}
	source := md.Doc.Source()
	stats := measureSource(source)
	badgeName := wordBadgeText(i18n.LangEN, source)
	badge := ticket366ButtonNamed(t, tester, badgeName)

	tester.ClickAt(badge.Bounds.Center())
	tester.Frame()
	if !host.statsOpen.Peek() {
		t.Fatal("WordBadge click did not open the stats popover")
	}
	if !tester.Animating() {
		t.Fatal("stats PopoverBase Flip did not animate open")
	}
	ticket366Settle(t, tester)
	for _, key := range []i18n.Key{
		i18n.StatsTitle, i18n.StatsCJK, i18n.StatsEnglish, i18n.StatsCharacters,
		i18n.StatsLines, i18n.StatsLineEnding, i18n.StatsEditSource,
	} {
		if !tester.HasText(i18n.T(i18n.LangEN, key)) {
			t.Errorf("stats popover lacks %q", i18n.T(i18n.LangEN, key))
		}
	}
	for _, value := range []int{stats.cjk, stats.english, stats.characters, stats.lines} {
		if !tester.HasExactText(strconv.Itoa(value)) {
			t.Errorf("stats popover lacks metric %d", value)
		}
	}
	titleRect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.StatsTitle))
	if !ok {
		t.Fatal("stats popover title is not laid out")
	}
	if titleRect.Y >= badge.Bounds.Y {
		t.Fatalf("stats popover did not anchor above WordBadge: title=%v badge=%v", titleRect, badge.Bounds)
	}

	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if host.statsOpen.Peek() {
		t.Fatal("Escape did not dismiss the stats popover")
	}
	ticket366Settle(t, tester)
	if tester.HasText(i18n.T(i18n.LangEN, i18n.StatsTitle)) {
		t.Fatal("stats popover content remained after Escape settle")
	}

	badge = ticket366ButtonNamed(t, tester, badgeName)
	tester.ClickAt(badge.Bounds.Center())
	tester.Frame()
	if !host.statsOpen.Peek() {
		t.Fatal("WordBadge click did not reopen the stats popover")
	}
	tester.ClickAt(ui.Point{X: 300, Y: 300})
	tester.Frame()
	if host.statsOpen.Peek() {
		t.Fatal("outside click did not dismiss the stats popover")
	}
	ticket366Settle(t, tester)

	app.ctrl.setNotice(i18n.StatusCopied)
	tester.Frame()
	copiedTitle := i18n.T(i18n.LangEN, i18n.StatusCopied)
	if !tester.HasExactText(copiedTitle) {
		t.Fatal("controller notice did not push a toast through ToastViewportBase")
	}
	if !tester.Animating() {
		t.Fatal("toast entrance did not animate")
	}
	ticket366Settle(t, tester)
	if got := ticket367ExactCount(tester.Texts(), copiedTitle); got != 1 {
		t.Fatalf("copied toast count = %d, want 1", got)
	}
	host.pushNotice()
	tester.Frame()
	if got := ticket367ExactCount(tester.Texts(), copiedTitle); got != 1 {
		t.Fatalf("duplicate notice pushed another toast: count=%d", got)
	}

	app.ctrl.setNotice(i18n.StatusSaved)
	tester.Frame()
	savedTitle := i18n.T(i18n.LangEN, i18n.StatusSaved)
	ticket366Settle(t, tester)
	if got := ticket367ExactCount(tester.Texts(), copiedTitle); got != 1 {
		t.Fatalf("first stacked toast count = %d, want 1", got)
	}
	if got := ticket367ExactCount(tester.Texts(), savedTitle); got != 1 {
		t.Fatalf("second stacked toast count = %d, want 1", got)
	}
	firstRect, okFirst := tester.Find(copiedTitle)
	secondRect, okSecond := tester.Find(savedTitle)
	if !okFirst || !okSecond {
		t.Fatal("stacked toasts are not both laid out")
	}
	if math.Abs(float64(firstRect.Y-secondRect.Y)) < 4 {
		t.Fatalf("toasts did not stack vertically: first=%v second=%v", firstRect, secondRect)
	}
	tester.Advance(2500 * time.Millisecond)
	ticket366Settle(t, tester)
	if tester.HasExactText(copiedTitle) || tester.HasExactText(savedTitle) {
		t.Fatal("toast stack did not expire after its timeout")
	}
	if tester.Animating() {
		t.Fatal("toast expiry left a dangling animation")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367RailWaveWidth(t *testing.T) {
	motion := theme.DefaultMotion()
	if motion.RailWaveRadius != 56 || motion.RailMaxWidth != 22 {
		t.Fatalf("rail wave motion = radius %v max %v, want 56 and 22",
			motion.RailWaveRadius, motion.RailMaxWidth)
	}
	const baseW, centerY = float32(8), float32(100)
	radius, maxW := motion.RailWaveRadius, motion.RailMaxWidth
	if got := railWaveWidth(baseW, centerY, centerY, radius, maxW, false); got != baseW {
		t.Fatalf("non-hover width = %v, want %v", got, baseW)
	}
	if got := railWaveWidth(baseW, centerY, centerY, 0, maxW, true); got != baseW {
		t.Fatalf("zero-radius width = %v, want %v", got, baseW)
	}
	if got := railWaveWidth(baseW, centerY, centerY, radius, maxW, true); got != maxW {
		t.Fatalf("center width = %v, want %v", got, maxW)
	}
	previous := railWaveWidth(baseW, centerY, centerY, radius, maxW, true)
	for distance := float32(1); distance < radius; distance++ {
		above := railWaveWidth(baseW, centerY, centerY-distance, radius, maxW, true)
		below := railWaveWidth(baseW, centerY, centerY+distance, radius, maxW, true)
		if above != below {
			t.Fatalf("wave asymmetry at distance %v: above=%v below=%v", distance, above, below)
		}
		if above > previous || above < baseW || above >= maxW {
			t.Fatalf("wave at distance %v = %v, previous=%v base=%v max=%v",
				distance, above, previous, baseW, maxW)
		}
		if distance >= 2 && above >= previous {
			t.Fatalf("wave did not decay at distance %v: %v >= %v", distance, above, previous)
		}
		previous = above
	}
	for _, distance := range []float32{-radius, radius, radius + 24} {
		if got := railWaveWidth(baseW, centerY, centerY+distance, radius, maxW, true); got != baseW {
			t.Fatalf("width outside radius at distance %v = %v, want %v", distance, got, baseW)
		}
	}
}

func TestTicket367RailHoverPreviewMotionAndLeave(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
		controller.SetSidebarVisible(controller.App().ActiveWindowID(), false)
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	md := host.activeDoc(win)
	if md == nil || md.Doc == nil {
		t.Fatal("rail fixture has no active document")
	}
	headings := md.Doc.Outline()
	if len(headings) < 4 || host.railH <= 0 {
		t.Fatalf("rail fixture headings=%d height=%v", len(headings), host.railH)
	}
	source := md.Doc.Source()
	active := activeHeading(headings, source, md.Doc.SourceSelection().Caret.Offset)
	ticks := railTicks(headings, source, host.railH, active)
	rect, ok := tester.Find(i18n.T(i18n.LangEN, i18n.SidebarOutline))
	if !ok {
		t.Fatal("collapsed-sidebar rail strip is not laid out")
	}
	pointFor := func(index int) ui.Point {
		return ui.Point{X: rect.X + 12, Y: rect.Y + ticks[index].y + 1}
	}
	localY := func(point ui.Point) float32 { return point.Y - rect.Y }

	firstPoint := pointFor(1)
	tester.MoveTo(firstPoint)
	tester.Frame()
	if !tester.Animating() {
		t.Fatal("rail hover enter did not animate")
	}
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("rail hover enter did not settle")
	}
	if !host.railHovered.Peek() || host.railHover.Peek() != 1 {
		t.Fatalf("rail hover = %d hovered=%v, want 1", host.railHover.Peek(), host.railHovered.Peek())
	}
	if got := host.railPtrY.Peek(); math.Abs(float64(got-localY(firstPoint))) > 1 {
		t.Fatalf("rail pointer Y = %v, want %v", got, localY(firstPoint))
	}
	firstCrumb := railBreadcrumb(headings, 1)
	if !tester.HasText(firstCrumb) {
		t.Fatalf("rail preview card lacks %q", firstCrumb)
	}
	firstCard, ok := tester.Find(firstCrumb)
	if !ok {
		t.Fatal("rail preview card is not laid out")
	}

	secondPoint := pointFor(2)
	tester.MoveTo(secondPoint)
	tester.Frame()
	if host.railHover.Peek() != 2 {
		t.Fatalf("rail hover after Y move = %d, want 2", host.railHover.Peek())
	}
	if got := host.railPtrY.Peek(); math.Abs(float64(got-localY(secondPoint))) > 1 {
		t.Fatalf("rail pointer Y after move = %v, want %v", got, localY(secondPoint))
	}
	if !tester.Animating() {
		t.Fatal("rail preview card did not animate toward the next tick")
	}
	secondCrumb := railBreadcrumb(headings, 2)
	if !tester.HasText(secondCrumb) {
		t.Fatalf("rail preview card did not update to %q", secondCrumb)
	}
	secondStart, ok := tester.Find(secondCrumb)
	if !ok {
		t.Fatal("updated rail preview card is not laid out")
	}
	tester.Advance(32 * time.Millisecond)
	secondMid, ok := tester.Find(secondCrumb)
	if !ok {
		t.Fatal("rail preview card disappeared mid-motion")
	}
	ticket366Settle(t, tester)
	secondFinal, ok := tester.Find(secondCrumb)
	if !ok {
		t.Fatal("rail preview card disappeared after settling")
	}
	if secondFinal.Y <= firstCard.Y {
		t.Fatalf("rail preview card did not move down with the pointer: first=%v final=%v", firstCard, secondFinal)
	}
	if secondMid.Y <= secondStart.Y || secondMid.Y >= secondFinal.Y {
		t.Fatalf("rail preview card did not interpolate smoothly: start=%v mid=%v final=%v",
			secondStart, secondMid, secondFinal)
	}

	motion := theme.DefaultMotion()
	sameTick := ui.Point{X: secondPoint.X, Y: secondPoint.Y + 4}
	tester.MoveTo(sameTick)
	tester.Frame()
	if host.railHover.Peek() != 2 {
		t.Fatalf("same-tick pointer move changed hover to %d", host.railHover.Peek())
	}
	if !tester.Animating() {
		t.Fatal("rail pointer move did not animate")
	}
	tester.Advance(motion.RailResponse / 2)
	if !tester.Animating() {
		t.Fatal("rail pointer move settled before RailResponse")
	}
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("rail pointer move did not settle")
	}

	tester.MoveTo(ui.Point{X: 500, Y: 300})
	tester.Frame()
	if host.railHovered.Peek() || host.railHover.Peek() != -1 {
		t.Fatalf("rail hover did not clear on leave: hovered=%v index=%d",
			host.railHovered.Peek(), host.railHover.Peek())
	}
	if tester.HasText(secondCrumb) {
		t.Fatal("rail preview card remained after hover leave")
	}
	if !tester.Animating() {
		t.Fatal("rail hover leave did not animate")
	}
	tester.Advance(motion.RailResponse / 2)
	if !tester.Animating() {
		t.Fatal("rail hover leave settled before RailResponse")
	}
	ticket366Settle(t, tester)
	if tester.Animating() {
		t.Fatal("rail hover leave left an animation running")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367ThemeCrossfadeZeroFlashAndPolaritySwap(t *testing.T) {
	app, host, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
		openTestFolder(t, controller, "sample.md")
	})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	ticket366Settle(t, tester)
	win := app.ctrl.App().ActiveWindow()
	leaf := win.ActiveTab().FocusedLeaf()
	if leaf == nil {
		t.Fatal("theme fixture has no focused pane")
	}
	editor, ok := host.editors[leaf.PaneID]
	if !ok || !editor.Valid() {
		t.Fatal("theme fixture has no focused editor")
	}
	editorID := editor.ID()
	layoutBefore := host.layoutRev.Peek()
	metaBefore := host.metaRev.Peek()
	workspaceBefore := host.workspaceSig.Peek()
	assertThemeStable := func(stage string) {
		t.Helper()
		if host.layoutRev.Peek() != layoutBefore {
			t.Fatalf("%s bumped layoutRev: %d -> %d", stage, layoutBefore, host.layoutRev.Peek())
		}
		if host.metaRev.Peek() != metaBefore {
			t.Fatalf("%s bumped metaRev: %d -> %d", stage, metaBefore, host.metaRev.Peek())
		}
	}
	if app.darkSig.Peek() || app.theme.Dark {
		t.Fatal("theme fixture did not start in the light polarity")
	}
	fromCanvas := app.pal.Peek().Canvas
	toCanvas := app.pair.Dark.Palette.Canvas
	toggleName := i18n.T(i18n.LangEN, i18n.SettingsAppearance)
	toggleBounds := ticket366ButtonNamed(t, tester, toggleName).Bounds
	moonMask := ticket367RegionMask(tester, 900, 640, toggleBounds)

	app.toggleTheme()
	tester.Frame()
	assertThemeStable("theme crossfade start")
	if app.tr == nil {
		t.Fatal("toggleTheme did not start a transition")
	}
	if !tester.Animating() {
		t.Fatal("theme transition did not request animation frames")
	}
	for i := 0; i < 11; i++ {
		tester.Advance(16 * time.Millisecond)
		assertThemeStable("theme crossfade frame")
	}
	tester.Advance(4 * time.Millisecond)
	assertThemeStable("theme crossfade midpoint")
	if app.tr == nil {
		t.Fatal("420ms theme transition finished too early")
	}
	if got, ok := host.editors[leaf.PaneID]; !ok || !got.Valid() || got.ID() != editorID {
		t.Fatal("theme crossfade tore down the editor mid-transition")
	}
	midCanvas := app.pal.Peek().Canvas
	if midCanvas == fromCanvas || midCanvas == toCanvas {
		t.Fatalf("theme crossfade midpoint is not interpolated: %+v", midCanvas)
	}
	progress, oklabErr := ticket367BestOklabProgress(midCanvas, fromCanvas, toCanvas)
	srgbSameProgress := theme.LerpColor(fromCanvas, toCanvas, progress)
	srgbErr := ticket367ColorDistance(midCanvas, srgbSameProgress)
	if oklabErr > 2 || srgbErr <= oklabErr+4 {
		t.Fatalf("theme crossfade is not Oklab: midpoint=%+v progress=%.3f oklabErr=%d srgbErr=%d",
			midCanvas, progress, oklabErr, srgbErr)
	}

	tester.Advance(260 * time.Millisecond)
	ticket367FinishTheme(app)
	tester.Frame()
	if app.tr != nil {
		t.Fatal("theme transition did not finish within 420ms")
	}
	if !app.darkSig.Peek() || !app.theme.Dark || app.theme.ID != app.pair.Dark.ID {
		t.Fatalf("dark theme target not applied: sig=%v dark=%v id=%s",
			app.darkSig.Peek(), app.theme.Dark, app.theme.ID)
	}
	assertThemeStable("finished theme crossfade")
	if host.workspaceSig.Peek() != workspaceBefore {
		t.Fatal("finished theme crossfade changed the workspace signature")
	}
	if got, ok := host.editors[leaf.PaneID]; !ok || !got.Valid() || got.ID() != editorID || !got.Focused() {
		t.Fatal("finished theme crossfade tore down or blurred the editor")
	}
	ticket366Settle(t, tester)
	sunMask := ticket367RegionMask(tester, 900, 640, toggleBounds)
	if diff := ticket367MaskDiff(moonMask, sunMask); diff < 10 {
		t.Fatalf("theme toggle icon did not replace Moon with Sun: mask diff=%d", diff)
	}
	assertCleanGraph(t, tester)

	app.toggleTheme()
	tester.Frame()
	assertThemeStable("reverse theme crossfade start")
	if app.tr == nil {
		t.Fatal("reverse toggleTheme did not start a transition")
	}
	for i := 0; i < 10; i++ {
		tester.Advance(16 * time.Millisecond)
		assertThemeStable("reverse theme crossfade frame")
	}
	tester.Advance(280 * time.Millisecond)
	ticket367FinishTheme(app)
	tester.Frame()
	if app.tr != nil {
		t.Fatal("reverse theme transition did not finish")
	}
	if app.darkSig.Peek() || app.theme.Dark {
		t.Fatal("reverse toggleTheme did not restore the light polarity")
	}
	assertThemeStable("reverse theme crossfade finish")
	if got, ok := host.editors[leaf.PaneID]; !ok || got.ID() != editorID {
		t.Fatal("reverse theme crossfade tore down the editor")
	}
	ticket366Settle(t, tester)
	restoredMask := ticket367RegionMask(tester, 900, 640, toggleBounds)
	if diff := ticket367MaskDiff(moonMask, restoredMask); diff > 2 {
		t.Fatalf("Sun did not replace back to Moon: mask diff=%d", diff)
	}
	assertCleanGraph(t, tester)
}

func TestTicket367ThemeReversalMidCrossfade(t *testing.T) {
	mount := func(t *testing.T, appearance settings.Appearance) (*App, *ui.Tester) {
		t.Helper()
		app, _, tester := mountRenderedApp(t, 900, 640, func(t *testing.T, controller *Controller) {
			cfg := controller.Config()
			cfg.Appearance = appearance
			if err := controller.UpdateSettings(cfg); err != nil {
				t.Fatal(err)
			}
			openTestFolder(t, controller, "sample.md")
		})
		for i := 0; i < 3; i++ {
			tester.Frame()
		}
		ticket366Settle(t, tester)
		if app.theme.ID != theme.IDRunaPaper || app.darkSig.Peek() {
			t.Fatalf("theme reversal fixture did not start light: id=%s dark=%v",
				app.theme.ID, app.darkSig.Peek())
		}
		return app, tester
	}
	advanceMid := func(t *testing.T, app *App, tester *ui.Tester) {
		t.Helper()
		app.toggleTheme()
		tester.Frame()
		tester.Advance(80 * time.Millisecond)
		if app.tr == nil {
			t.Fatal("theme crossfade ended before the mid-crossfade reversal")
		}
		if app.theme.ID != theme.IDRunaPaper {
			t.Fatalf("mid-crossfade theme ID = %s, want %s", app.theme.ID, theme.IDRunaPaper)
		}
		if app.pal.Peek().Canvas == theme.RunaPaperInk.Light.Palette.Canvas {
			t.Fatal("theme crossfade did not advance at 80ms")
		}
	}
	settle := func(t *testing.T, app *App, tester *ui.Tester) {
		t.Helper()
		tester.Frame()
		tester.Advance(440 * time.Millisecond)
		ticket367FinishTheme(app)
		tester.Frame()
		if app.tr != nil {
			t.Fatal("reversed theme crossfade did not finish")
		}
		if app.theme.ID != theme.IDRunaPaper || app.darkSig.Peek() {
			t.Fatalf("reversed theme did not settle to light: id=%s dark=%v",
				app.theme.ID, app.darkSig.Peek())
		}
	}

	t.Run("toggle", func(t *testing.T) {
		app, tester := mount(t, settings.AppearanceLight)
		advanceMid(t, app, tester)
		app.toggleTheme()
		if app.tr == nil || app.tr.To.ID != theme.IDRunaPaper {
			got := "<nil>"
			if app.tr != nil {
				got = app.tr.To.ID
			}
			t.Fatalf("mid-crossfade toggle target = %s, want %s", got, theme.IDRunaPaper)
		}
		settle(t, app, tester)
	})

	t.Run("preferences_dark_to_light", func(t *testing.T) {
		app, tester := mount(t, settings.AppearanceDark)
		advanceMid(t, app, tester)
		next := app.ctrl.Config()
		if next.Appearance != settings.AppearanceDark {
			t.Fatalf("preference fixture appearance = %s, want dark", next.Appearance)
		}
		next.Appearance = settings.AppearanceLight
		app.applySettings(next)
		if app.tr == nil || app.tr.To.ID != theme.IDRunaPaper {
			got := "<nil>"
			if app.tr != nil {
				got = app.tr.To.ID
			}
			t.Fatalf("mid-crossfade preferences target = %s, want %s", got, theme.IDRunaPaper)
		}
		settle(t, app, tester)
		if got := app.ctrl.Config().Appearance; got != settings.AppearanceLight {
			t.Fatalf("appearance = %s, want light", got)
		}
	})
}

func TestTicket367PrefsFineGrainedTogglesPreserveScrollAndFocus(t *testing.T) {
	app, prefs, tester := ticket367PrefsApp(t, nil)

	autoSave := i18n.T(i18n.LangEN, i18n.SettingsAutoSave)
	info := ticket367MustVisible(t, tester, ui.RoleSwitch, autoSave)
	if err := tester.Focus(autoSave); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	focusedBefore := ticket367FocusedControl(t, tester, autoSave)
	madeBefore := tester.Stats().Made
	tester.ClickAt(info.Bounds.Center())
	tester.Frame()
	if !app.ctrl.Config().AutoSave || !prefs.cfg.Peek().AutoSave {
		t.Fatal("Auto Save switch did not update controller and preferences state")
	}
	if focusedAfter := ticket367FocusedControl(t, tester, autoSave); focusedAfter.Role != focusedBefore.Role {
		t.Fatalf("Auto Save focus changed after toggling: %v -> %v", focusedBefore.Role, focusedAfter.Role)
	}
	if got := tester.Stats().Made; got != madeBefore {
		t.Fatalf("Auto Save toggle rebuilt nodes: made %d -> %d", madeBefore, got)
	}
	assertCleanGraph(t, tester)

	hotExit := i18n.T(i18n.LangEN, i18n.SettingsHotExit)
	info = ticket367MustVisible(t, tester, ui.RoleSwitch, hotExit)
	if err := tester.Focus(hotExit); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	focusedBefore = ticket367FocusedControl(t, tester, hotExit)
	madeBefore = tester.Stats().Made
	tester.ClickAt(info.Bounds.Center())
	tester.Frame()
	if app.ctrl.Config().HotExit || prefs.cfg.Peek().HotExit {
		t.Fatal("Hot Exit switch did not turn off")
	}
	if focusedAfter := ticket367FocusedControl(t, tester, hotExit); focusedAfter.Role != focusedBefore.Role {
		t.Fatalf("Hot Exit focus changed after toggling: %v -> %v", focusedBefore.Role, focusedAfter.Role)
	}
	if got := tester.Stats().Made; got != madeBefore {
		t.Fatalf("Hot Exit toggle rebuilt nodes: made %d -> %d", madeBefore, got)
	}
	assertCleanGraph(t, tester)

	ticket367Tab(t, tester, i18n.SettingsTypography)
	grammarName := i18n.T(i18n.LangEN, i18n.SettingsGrammarCheck)
	ticket367ScrollToVisible(t, tester, ui.RoleSwitch, grammarName)
	if err := tester.Focus(grammarName); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	focusedBefore = ticket367FocusedControl(t, tester, grammarName)
	before := ticket367MustVisible(t, tester, ui.RoleSwitch, grammarName)
	if before.Bounds.Y <= prefsHeight/3 {
		t.Fatalf("Grammar Check switch did not scroll down: %+v", before.Bounds)
	}
	madeBefore = tester.Stats().Made
	tester.ClickAt(before.Bounds.Center())
	tester.Frame()
	if !app.ctrl.Config().GrammarCheck || !prefs.cfg.Peek().GrammarCheck {
		t.Fatal("Grammar Check switch did not update settings")
	}
	after := ticket367FocusedControl(t, tester, grammarName)
	if after.Role != focusedBefore.Role {
		t.Fatalf("Grammar Check focus changed after toggling: %v -> %v", focusedBefore.Role, after.Role)
	}
	afterSwitch := ticket367MustVisible(t, tester, ui.RoleSwitch, grammarName)
	if math.Abs(float64(afterSwitch.Bounds.X-before.Bounds.X)) > 0.5 ||
		math.Abs(float64(afterSwitch.Bounds.Y-before.Bounds.Y)) > 0.5 {
		t.Fatalf("ScrollView reset after fine-grained toggle: before=%+v after=%+v",
			before.Bounds, afterSwitch.Bounds)
	}
	if got := tester.Stats().Made; got != madeBefore {
		t.Fatalf("scrolled toggle rebuilt the ScrollView subtree: made %d -> %d", madeBefore, got)
	}
	assertCleanGraph(t, tester)
}

func TestTicket367PrefsAppearanceSwatchesAndVibrancy(t *testing.T) {
	app, prefs, tester := ticket367PrefsApp(t, nil)
	ticket367Tab(t, tester, i18n.SettingsAppearance)
	lightSwatch := theme.GitHub.Light.Name
	darkSwatch := theme.Catppuccin.Dark.Name

	light := ticket367MustVisible(t, tester, ui.RoleButton, lightSwatch)
	tester.ClickAt(light.Bounds.Center())
	tester.Frame()
	if got := app.ctrl.Config().LightTheme; got != theme.IDGitHubLight {
		t.Fatalf("LightTheme = %q, want %q", got, theme.IDGitHubLight)
	}
	if got := prefs.cfg.Peek().LightTheme; got != theme.IDGitHubLight {
		t.Fatalf("preferences LightTheme signal = %q, want %q", got, theme.IDGitHubLight)
	}
	ticket367FinishTheme(app)
	tester.Frame()
	if app.theme.ID != theme.IDGitHubLight || app.pair.Light.ID != theme.IDGitHubLight {
		t.Fatalf("light theme not applied: active=%s pair=%s", app.theme.ID, app.pair.Light.ID)
	}

	dark := ticket367ScrollToVisible(t, tester, ui.RoleButton, darkSwatch)
	tester.ClickAt(dark.Bounds.Center())
	tester.Frame()
	if got := app.ctrl.Config().DarkTheme; got != theme.IDCatppuccinMocha {
		t.Fatalf("DarkTheme = %q, want %q", got, theme.IDCatppuccinMocha)
	}
	if got := prefs.cfg.Peek().DarkTheme; got != theme.IDCatppuccinMocha {
		t.Fatalf("preferences DarkTheme signal = %q, want %q", got, theme.IDCatppuccinMocha)
	}
	ticket367FinishTheme(app)
	tester.Frame()
	if app.pair.Dark.ID != theme.IDCatppuccinMocha || app.theme.ID != theme.IDGitHubLight {
		t.Fatalf("dark pair change affected active light theme: pair=%s active=%s",
			app.pair.Dark.ID, app.theme.ID)
	}
	assertCleanGraph(t, tester)

	vibrancyName := i18n.T(i18n.LangEN, i18n.SettingsVibrancySidebar)
	vibrancy := ticket367ScrollToVisible(t, tester, ui.RoleSwitch, vibrancyName)
	if err := tester.Focus(vibrancyName); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	focusedBefore := ticket367FocusedControl(t, tester, vibrancyName)
	if app.ctrl.Config().VibrancySidebar != true || app.vibrancy.Peek() != true {
		t.Fatal("vibrancy fixture did not start enabled")
	}
	tester.ClickAt(vibrancy.Bounds.Center())
	tester.Frame()
	if app.ctrl.Config().VibrancySidebar || app.vibrancy.Peek() || prefs.cfg.Peek().VibrancySidebar {
		t.Fatalf("vibrancy disable did not propagate: cfg=%v app=%v signal=%v",
			app.ctrl.Config().VibrancySidebar, app.vibrancy.Peek(), prefs.cfg.Peek().VibrancySidebar)
	}
	if focusedAfter := ticket367FocusedControl(t, tester, vibrancyName); focusedAfter.Role != focusedBefore.Role {
		t.Fatalf("vibrancy focus changed after toggling: %v -> %v", focusedBefore.Role, focusedAfter.Role)
	}
	assertCleanGraph(t, tester)

	vibrancy = ticket367ScrollToVisible(t, tester, ui.RoleSwitch, vibrancyName)
	tester.ClickAt(vibrancy.Bounds.Center())
	tester.Frame()
	if !app.ctrl.Config().VibrancySidebar || !app.vibrancy.Peek() {
		t.Fatal("vibrancy enable did not propagate back to the app")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367PrefsCustomFontVisibilityAndShortcuts(t *testing.T) {
	app, prefs, tester := ticket367PrefsApp(t, func(cfg *settings.Settings) {
		cfg.FontPreset = settings.FontSerif
		cfg.CustomFontFamily = ""
	})
	ticket367Tab(t, tester, i18n.SettingsTypography)
	customField := i18n.T(i18n.LangEN, i18n.SettingsCustomFont)
	if _, ok := ticket367Visible(tester, ui.RoleTextField, customField); ok {
		t.Fatal("Custom Font Family field is visible for the Serif preset")
	}

	customChoice := i18n.T(i18n.LangEN, i18n.SettingsFontCustom)
	choice := ticket367MustVisible(t, tester, ui.RoleButton, customChoice)
	tester.ClickAt(choice.Bounds.Center())
	tester.Frame()
	ticket366Settle(t, tester)
	if got := app.ctrl.Config().FontPreset; got != settings.FontCustom {
		t.Fatalf("FontPreset = %q, want %q", got, settings.FontCustom)
	}
	if got := prefs.cfg.Peek().FontPreset; got != settings.FontCustom {
		t.Fatalf("preferences FontPreset signal = %q, want %q", got, settings.FontCustom)
	}
	ticket367ScrollToVisible(t, tester, ui.RoleTextField, customField)
	assertCleanGraph(t, tester)

	serifChoice := i18n.T(i18n.LangEN, i18n.SettingsFontSerif)
	choice = ticket367MustVisible(t, tester, ui.RoleButton, serifChoice)
	tester.ClickAt(choice.Bounds.Center())
	tester.Frame()
	ticket366Settle(t, tester)
	if got := app.ctrl.Config().FontPreset; got != settings.FontSerif {
		t.Fatalf("FontPreset = %q, want %q", got, settings.FontSerif)
	}
	if _, ok := ticket367Visible(tester, ui.RoleTextField, customField); ok {
		t.Fatal("Custom Font Family field remained after switching away from Custom")
	}

	ticket367Tab(t, tester, i18n.SettingsShortcuts)
	for _, key := range []i18n.Key{i18n.MenuFile, i18n.MenuEdit, i18n.MenuView, i18n.MenuWindow} {
		label := i18n.T(i18n.LangEN, key)
		if !tester.HasExactText(label) {
			t.Errorf("shortcut group %q is not rendered", label)
		}
	}
	if !tester.HasExactText("⌘") || !tester.HasExactText("⇧") {
		t.Fatal("shortcut keycaps did not render modifier glyphs")
	}
	if tester.Animating() {
		t.Fatal("shortcut tab left an animation running")
	}
	assertCleanGraph(t, tester)
}

func TestTicket367PrefsRestoreDefaults(t *testing.T) {
	app, prefs, tester := ticket367PrefsApp(t, nil)

	autoSave := ticket367MustVisible(t, tester, ui.RoleSwitch, i18n.T(i18n.LangEN, i18n.SettingsAutoSave))
	tester.ClickAt(autoSave.Bounds.Center())
	tester.Frame()
	hotExit := ticket367MustVisible(t, tester, ui.RoleSwitch, i18n.T(i18n.LangEN, i18n.SettingsHotExit))
	tester.ClickAt(hotExit.Bounds.Center())
	tester.Frame()

	ticket367Tab(t, tester, i18n.SettingsAppearance)
	lightSwatch := ticket367ScrollToVisible(t, tester, ui.RoleButton, theme.GitHub.Light.Name)
	tester.ClickAt(lightSwatch.Bounds.Center())
	tester.Frame()
	ticket367FinishTheme(app)
	tester.Frame()
	darkSwatch := ticket367ScrollToVisible(t, tester, ui.RoleButton, theme.Catppuccin.Dark.Name)
	tester.ClickAt(darkSwatch.Bounds.Center())
	tester.Frame()
	vibrancy := ticket367ScrollToVisible(t, tester, ui.RoleSwitch, i18n.T(i18n.LangEN, i18n.SettingsVibrancySidebar))
	tester.ClickAt(vibrancy.Bounds.Center())
	tester.Frame()

	ticket367Tab(t, tester, i18n.SettingsTypography)
	customChoice := ticket367MustVisible(t, tester, ui.RoleButton, i18n.T(i18n.LangEN, i18n.SettingsFontCustom))
	tester.ClickAt(customChoice.Bounds.Center())
	tester.Frame()
	ticket366Settle(t, tester)
	customFieldLabel := i18n.T(i18n.LangEN, i18n.SettingsCustomFont)
	field := ticket367ScrollToVisible(t, tester, ui.RoleTextField, customFieldLabel)
	tester.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	tester.Frame()
	tester.Command("selectAll")
	tester.Type("Iowan Old Style")
	ticket367Tab(t, tester, i18n.SettingsShortcuts)
	if got := app.ctrl.Config().CustomFontFamily; got != "Iowan Old Style" {
		t.Fatalf("custom font was not committed on tab change: %q", got)
	}
	if app.ctrl.Config() == settings.DefaultSettings() {
		t.Fatal("fixture edits did not diverge from defaults before Restore Defaults")
	}

	restoreName := i18n.T(i18n.LangEN, i18n.SettingsRestoreDefaults)
	restore := ticket367MustVisible(t, tester, ui.RoleButton, restoreName)
	tester.ClickAt(restore.Bounds.Center())
	tester.Frame()
	ticket367FinishTheme(app)
	tester.Frame()

	defaults := settings.DefaultSettings()
	if got := app.ctrl.Config(); got != defaults {
		t.Fatalf("controller config after Restore Defaults = %+v, want %+v", got, defaults)
	}
	if got := prefs.cfg.Peek(); got != defaults {
		t.Fatalf("preferences signal after Restore Defaults = %+v, want %+v", got, defaults)
	}
	if got := prefs.custom.Peek(); got != defaults.CustomFontFamily {
		t.Fatalf("custom font signal = %q, want %q", got, defaults.CustomFontFamily)
	}
	if got := prefs.code.Peek(); got != defaults.CodeFont {
		t.Fatalf("code font signal = %q, want %q", got, defaults.CodeFont)
	}
	if got := prefs.margin.Peek(); got != 1 {
		t.Fatalf("PDF margin signal = %d, want 1", got)
	}
	for key, sig := range prefs.toggles {
		field := boolSetting(key, &defaults)
		if field != nil && sig.Peek() != *field {
			t.Errorf("toggle %q after Restore Defaults = %v, want %v", key, sig.Peek(), *field)
		}
	}
	if app.vibrancy.Peek() != defaults.VibrancySidebar {
		t.Fatalf("app vibrancy = %v, want %v", app.vibrancy.Peek(), defaults.VibrancySidebar)
	}
	if app.theme.ID != defaults.LightTheme || app.pair.Light.ID != defaults.LightTheme ||
		app.pair.Dark.ID != defaults.DarkTheme || app.darkSig.Peek() {
		t.Fatalf("theme after Restore Defaults: active=%s pair=%s/%s darkSig=%v",
			app.theme.ID, app.pair.Light.ID, app.pair.Dark.ID, app.darkSig.Peek())
	}
	data, err := os.ReadFile(app.ctrl.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	var disk settings.Settings
	if err := json.Unmarshal(data, &disk); err != nil {
		t.Fatalf("settings.json after Restore Defaults: %v", err)
	}
	if disk != defaults {
		t.Fatalf("persisted settings after Restore Defaults = %+v, want %+v", disk, defaults)
	}
	assertCleanGraph(t, tester)
}
