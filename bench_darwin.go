package main

import (
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type nsPoint struct{ X, Y float64 }

type nsRect struct{ X, Y, W, H float64 }

type nsRange struct{ Location, Length uint }

const nsNotFound = uint(1<<63 - 1)

var (
	mediaTime    func() float64
	getMethod    func(cls, sel uintptr) uintptr
	setImp       func(m, imp uintptr) uintptr
	keyEvent     func(cls, sel uintptr, typ uint, loc nsPoint, flags uint, ts float64, window int, ctx, chars, unmodified uintptr, repeat bool, code uint16) uintptr
	convertPoint func(obj, sel uintptr, p nsPoint, view uintptr) nsPoint
	setMarked    func(obj, sel, text uintptr, selected, replacement nsRange)
	insertText   func(obj, sel, text uintptr, replacement nsRange)
	firstRect    func(obj, sel uintptr, r nsRange, actual uintptr) nsRect
	scrollEvent  func(source uintptr, units, count uint32, dy, dx, dz int32) uintptr
	setField     func(event uintptr, field uint32, v int64)
	setLocation  func(event uintptr, p nsPoint)
	cfRelease    func(uintptr)
	createDevice func() uintptr
	getClass     func(obj uintptr) uintptr
)

func loadBenchLibs() error {
	libs := map[string]uintptr{}
	for _, path := range []string{
		"/usr/lib/libobjc.A.dylib",
		"/System/Library/Frameworks/QuartzCore.framework/QuartzCore",
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		"/System/Library/Frameworks/Metal.framework/Metal",
	} {
		h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return err
		}
		libs[path[strings.LastIndex(path, "/")+1:]] = h
	}
	objcLib, cg := libs["libobjc.A.dylib"], libs["CoreGraphics"]
	purego.RegisterLibFunc(&mediaTime, libs["QuartzCore"], "CACurrentMediaTime")
	purego.RegisterLibFunc(&getMethod, objcLib, "class_getInstanceMethod")
	purego.RegisterLibFunc(&setImp, objcLib, "method_setImplementation")
	purego.RegisterLibFunc(&scrollEvent, cg, "CGEventCreateScrollWheelEvent2")
	purego.RegisterLibFunc(&setField, cg, "CGEventSetIntegerValueField")
	purego.RegisterLibFunc(&setLocation, cg, "CGEventSetLocation")
	purego.RegisterLibFunc(&cfRelease, libs["CoreFoundation"], "CFRelease")
	purego.RegisterLibFunc(&createDevice, libs["Metal"], "MTLCreateSystemDefaultDevice")
	purego.RegisterLibFunc(&getClass, objcLib, "object_getClass")
	send, err := purego.Dlsym(objcLib, "objc_msgSend")
	if err != nil {
		return err
	}
	for _, fn := range []any{&keyEvent, &convertPoint, &setMarked, &insertText, &firstRect} {
		purego.RegisterFunc(fn, send)
	}
	return nil
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) uintptr {
	return uintptr(objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s+"\x00"))
}

type benchEvent struct {
	kind                       string
	arrived, handling, handled float64
}

type benchFrame struct {
	presented float64
	events    []benchEvent
	cpu       *frameCPU
}

type frameCPU struct{ total, layout, paint, present, kb float64 }

type benchSample struct {
	benchEvent
	frame *benchFrame
	shown float64
}

var (
	benchMu       sync.Mutex
	measuring     bool
	pendingEvents []benchEvent
	activeFrames  = map[uint64]*benchFrame{}
	lastFrame     *benchFrame
	samples       []benchSample
	shownTimes    []float64
	presentsCount int
	notShownCount int
	mainWaits     []float64
	rectTimes     []float64
	presentedBlk  objc.Block

	origNext, origPresentIn, origPresent uintptr
)

func init() {
	presentedBlk = objc.NewBlock(func(_ objc.Block, d objc.ID) {
		at := objc.Send[float64](d, sel("presentedTime"))
		id := objc.Send[uint64](d, sel("drawableID"))
		benchMu.Lock()
		defer benchMu.Unlock()
		f := activeFrames[id]
		delete(activeFrames, id)
		if f == nil || !measuring {
			return
		}
		if at == 0 {
			notShownCount++
			return
		}
		shownTimes = append(shownTimes, at)
		for _, e := range f.events {
			samples = append(samples, benchSample{e, f, at})
		}
	})
}

func swizzleBench() error {
	wrap := func(class uintptr, name string, fn any) (uintptr, error) {
		m := getMethod(class, uintptr(sel(name)))
		if m == 0 {
			return 0, fmt.Errorf("no method %s", name)
		}
		return setImp(m, purego.NewCallback(fn)), nil
	}
	var err error
	origNext, err = wrap(uintptr(objc.GetClass("CAMetalLayer")), "nextDrawable", func(self, cmd uintptr) uintptr {
		asked := mediaTime()
		d, _, _ := purego.SyscallN(origNext, self, cmd)
		benchMu.Lock()
		if measuring {
			mainWaits = append(mainWaits, mediaTime()-asked)
		}
		benchMu.Unlock()
		return d
	})
	if err != nil {
		return err
	}
	queue := objc.ID(createDevice()).Send(sel("newCommandQueue"))
	buffer := queue.Send(sel("commandBuffer"))
	origPresentIn, err = wrap(getClass(uintptr(buffer)), "presentDrawable:", func(self, cmd, d uintptr) {
		recordPresent(d)
		purego.SyscallN(origPresentIn, self, cmd, d)
	})
	if err != nil {
		return err
	}
	origPresent, err = wrap(uintptr(objc.GetClass("CAMetalDrawable")), "present", func(self, cmd uintptr) {
		recordPresent(self)
		purego.SyscallN(origPresent, self, cmd)
	})
	return err
}

func recordPresent(d uintptr) {
	f := &benchFrame{presented: mediaTime()}
	id := objc.Send[uint64](objc.ID(d), sel("drawableID"))
	benchMu.Lock()
	if activeFrames[id] != nil {
		benchMu.Unlock()
		return
	}
	f.events, pendingEvents = pendingEvents, nil
	activeFrames[id] = f
	lastFrame = f
	if measuring {
		presentsCount++
	}
	benchMu.Unlock()
	objc.ID(d).Send(sel("addPresentedHandler:"), presentedBlk)
}

var statsLine = regexp.MustCompile(`took ([\d.]+) ms: build [\d.]+[^,]*, layout ([\d.]+), paint ([\d.]+), present ([\d.]+) .*? ([\d.]+) KB`)

type statsWriter struct{}

func (statsWriter) Write(b []byte) (int, error) {
	m := statsLine.FindSubmatch(b)
	if m == nil {
		return len(b), nil
	}
	num := func(i int) float64 { v, _ := strconv.ParseFloat(string(m[i]), 64); return v }
	benchMu.Lock()
	if lastFrame != nil && lastFrame.cpu == nil {
		lastFrame.cpu = &frameCPU{num(1), num(2), num(3), num(4), num(5)}
	}
	benchMu.Unlock()
	return len(b), nil
}

func generateM0Doc100KB() string {
	var b strings.Builder
	for i := 0; b.Len() < 100*1024; i++ {
		fmt.Fprintf(&b, "# Section %d: M0 Vertical Slice Benchmark\n\n", i)
		fmt.Fprintf(&b, "Paragraph %d has **bold words**, an *italic phrase*, `inline code`, ~~strikethrough~~, and [a link](https://example.com/%d) with 中文内容用于测试实时编辑与光标展开。\n\n", i, i)
		fmt.Fprintf(&b, "- bullet item one with **strong** text\n  - nested bullet item %d\n- [x] completed task item\n- [ ] pending task item\n\n", i)
		fmt.Fprintf(&b, "1. ordered first\n2. ordered second\n\n")
		fmt.Fprintf(&b, "> Blockquote paragraph %d with *emphasis* and [reference](https://go.dev).\n\n", i)
		fmt.Fprintf(&b, "```go\nfunc section%d(x int) int {\n\treturn x + %d\n}\n```\n\n", i, i)
	}
	return b.String()
}

func findSurface(v objc.ID) objc.ID {
	if objc.Send[bool](v, sel("isKindOfClass:"), objc.GetClass("MyGoSurfaceView")) {
		return v
	}
	subviews := v.Send(sel("subviews"))
	for i := range objc.Send[int](subviews, sel("count")) {
		if s := findSurface(subviews.Send(sel("objectAtIndex:"), i)); s != 0 {
			return s
		}
	}
	return 0
}

type benchFigures struct {
	kind                                        string
	refresh, events                             float64
	e2eP50, e2eP90, handleP90, frameP90, cpuP90 float64
}

func (f benchFigures) String() string {
	return fmt.Sprintf("kind=%-8s cpu_p90=%5.2fms (handle_p90=%5.2fms frame_p90=%5.2fms) e2e_p50=%5.1fms e2e_p90=%5.1fms @%.0fHz n=%.0f",
		f.kind, f.cpuP90, f.handleP90, f.frameP90, f.e2eP50, f.e2eP90, f.refresh, f.events)
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := min(len(sorted)-1, max(0, int(math.Ceil(p*float64(len(sorted))))-1))
	return sorted[idx]
}

func runBench(modes string, runs int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for mode := range strings.SplitSeq(modes, ",") {
		mode = strings.TrimSpace(mode)
		if mode == "" {
			continue
		}
		for i := 0; i < runs; i++ {
			var out []byte
			var err error
			for try := 0; try < 3; try++ {
				cmd := exec.Command(self, "-bench-child", mode)
				cmd.Env = append(os.Environ(), "MYGO_FRAME_STATS=all")
				if out, err = cmd.CombinedOutput(); err == nil {
					break
				}
			}
			if err != nil {
				return fmt.Errorf("mode %s run %d: %v\n%s", mode, i+1, err, string(out))
			}
			for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
				if strings.HasPrefix(line, "BENCH ") {
					fmt.Printf("run %d %-8s %s\n", i+1, mode, strings.TrimPrefix(line, "BENCH "))
				}
			}
		}
	}
	return nil
}

func runBenchChild(mode string) error {
	if err := loadBenchLibs(); err != nil {
		return err
	}
	log.SetFlags(0)
	log.SetOutput(statsWriter{})
	md := generateM0Doc100KB()
	s := newShell("", md)
	targetIdx := strings.Index(s.doc.Text().String(), "bold words")
	if targetIdx < 0 {
		targetIdx = 100
	}
	s.doc.SetSelection(targetIdx, targetIdx)

	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	var errResult error
	mygo.App.WhenReady(func() {
		s.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "runa bench " + mode,
			Width:   1200,
			Height:  800,
			X:       120,
			Y:       120,
			Hidden:  true,
			Content: ui.View(s.view),
		})
		nsWin := s.win.NativeHandle()
		const userInitiated, latencyCritical = 0x00EFFFFF, 0xFF00000000
		reason := objc.ID(nsString("measuring m0 latency"))
		objc.ID(objc.GetClass("NSProcessInfo")).Send(sel("processInfo")).Send(sel("beginActivityWithOptions:reason:"), uint64(userInitiated|latencyCritical), reason).Send(sel("retain"))
		objc.ID(nsWin).Send(sel("setLevel:"), 3)
		objc.ID(nsWin).Send(sel("orderFrontRegardless"))
		go func() {
			errResult = executeBenchMode(s, nsWin, mode, targetIdx)
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return errResult
}

func executeBenchMode(s *shell, nsWin uintptr, mode string, targetIdx int) error {
	time.Sleep(1200 * time.Millisecond)
	var surface uintptr
	var refresh float64
	var err error
	mygo.RunOnMain(func() {
		surface = uintptr(findSurface(objc.ID(nsWin).Send(sel("contentView"))))
		if surface == 0 {
			err = errors.New("no MyGoSurfaceView in window")
			return
		}
		refresh = float64(objc.Send[int](objc.ID(nsWin).Send(sel("screen")), sel("maximumFramesPerSecond")))
		err = swizzleBench()
	})
	if err != nil {
		return err
	}
	inject := func(kind string, handle func()) {
		e := benchEvent{kind: kind, arrived: mediaTime()}
		mygo.RunOnMain(func() {
			e.handling = mediaTime()
			handle()
			e.handled = mediaTime()
			benchMu.Lock()
			pendingEvents = append(pendingEvents, e)
			benchMu.Unlock()
		})
	}
	sendKey := func(chars string, code uint16, flags uint) {
		number := objc.Send[int](objc.ID(nsWin), sel("windowNumber"))
		str := nsString(chars)
		for _, typ := range []uint{10, 11} {
			ev := keyEvent(uintptr(objc.GetClass("NSEvent")), uintptr(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:")),
				typ, nsPoint{}, flags, mediaTime(), number, 0, str, str, false, code)
			objc.ID(nsWin).Send(sel("sendEvent:"), ev)
		}
	}
	sendScroll := func(phase int64, dy int32) {
		ev := scrollEvent(0, 0, 1, dy, 0, 0)
		setField(ev, 88, 1)
		setField(ev, 99, phase)
		setField(ev, 96, int64(dy))
		p := convertPoint(surface, uintptr(sel("convertPoint:toView:")), nsPoint{600, 400}, 0)
		mainScreen := objc.ID(objc.GetClass("NSScreen")).Send(sel("screens")).Send(sel("objectAtIndex:"), 0)
		setLocation(ev, nsPoint{p.X, objc.Send[nsRect](mainScreen, sel("frame")).H - p.Y})
		objc.ID(surface).Send(sel("scrollWheel:"), objc.ID(objc.GetClass("NSEvent")).Send(sel("eventWithCGEvent:"), ev))
		cfRelease(ev)
	}
	compose := func(text string, commit bool) {
		if commit {
			insertText(surface, uintptr(sel("insertText:replacementRange:")), nsString(text), nsRange{Location: nsNotFound})
			return
		}
		n := uint(len(utf16.Encode([]rune(text))))
		setMarked(surface, uintptr(sel("setMarkedText:selectedRange:replacementRange:")), nsString(text), nsRange{Location: n}, nsRange{Location: nsNotFound})
		start := mediaTime()
		sel0 := objc.Send[nsRange](objc.ID(surface), sel("selectedRange"))
		firstRect(surface, uintptr(sel("firstRectForCharacterRange:actualRange:")), sel0, 0)
		benchMu.Lock()
		if measuring {
			rectTimes = append(rectTimes, (mediaTime()-start)*1000)
		}
		benchMu.Unlock()
	}
	between := func(lo, hi float64) time.Duration {
		return time.Duration((lo + rand.Float64()*(hi-lo)) * float64(time.Millisecond))
	}

	switch mode {
	case "type":
		warmup, events := 6, 40
		for i := 0; i < warmup+events; i++ {
			if i == warmup {
				benchMu.Lock()
				measuring = true
				benchMu.Unlock()
			}
			inject("type", func() { sendKey("x", 7, 0) })
			time.Sleep(between(25, 45))
		}
	case "scroll":
		warmup, events := 10, 120
		n := 0
		for n < warmup+events {
			mygo.RunOnMain(func() { sendScroll(1, -2) })
			for range 60 {
				if n == warmup {
					benchMu.Lock()
					measuring = true
					benchMu.Unlock()
				}
				if n >= warmup+events {
					break
				}
				n++
				inject("scroll", func() { sendScroll(2, -24) })
				time.Sleep(between(3, 6))
			}
			mygo.RunOnMain(func() { sendScroll(4, 0) })
			time.Sleep(200 * time.Millisecond)
		}
	case "ime":
		words := []struct {
			marks  []string
			commit string
		}{
			{[]string{"n", "ni", "ni h", "ni ha", "ni hao"}, "你好"},
			{[]string{"s", "sh", "shi", "shi j", "shi ji", "shi jie"}, "世界"},
			{[]string{"b", "bi", "bia", "bian", "bian j", "bian ji"}, "编辑"},
		}
		warmup, events := 5, 40
		n := 0
		for n < warmup+events {
			for _, w := range words {
				for _, m := range w.marks {
					if n == warmup {
						benchMu.Lock()
						measuring = true
						benchMu.Unlock()
					}
					if n >= warmup+events {
						break
					}
					n++
					inject("mark", func() { compose(m, false) })
					time.Sleep(between(25, 45))
				}
				if n >= warmup+events {
					break
				}
				time.Sleep(between(40, 70))
				inject("commit", func() { compose(w.commit, true) })
				time.Sleep(between(40, 70))
			}
		}
	case "reveal":
		outside := max(0, targetIdx-10)
		inside := targetIdx + 2
		warmup, events := 6, 40
		for i := 0; i < warmup+events; i++ {
			if i == warmup {
				benchMu.Lock()
				measuring = true
				benchMu.Unlock()
			}
			pos := inside
			if i%2 == 1 {
				pos = outside
			}
			inject("reveal", func() {
				s.doc.SetSelection(pos, pos)
				s.win.Invalidate()
			})
			time.Sleep(between(25, 45))
		}
	default:
		return fmt.Errorf("unknown bench mode %q", mode)
	}

	time.Sleep(400 * time.Millisecond)
	benchMu.Lock()
	measuring = false
	ss, rs := samples, rectTimes
	benchMu.Unlock()
	if len(ss) == 0 {
		return errors.New("no event reached the screen")
	}
	byKind := map[string][]benchSample{}
	var kinds []string
	for _, sm := range ss {
		if byKind[sm.kind] == nil {
			kinds = append(kinds, sm.kind)
		}
		byKind[sm.kind] = append(byKind[sm.kind], sm)
	}
	for _, kind := range kinds {
		ks := byKind[kind]
		var e2e, handles, frames, cpus []float64
		for _, sm := range ks {
			e2e = append(e2e, (sm.shown-sm.arrived)*1000)
			h := (sm.handled - sm.handling) * 1000
			handles = append(handles, h)
			var fr float64
			if sm.frame.cpu != nil {
				fr = sm.frame.cpu.total
				frames = append(frames, fr)
			}
			cpus = append(cpus, h+fr)
		}
		slices.Sort(e2e)
		slices.Sort(handles)
		slices.Sort(frames)
		slices.Sort(cpus)
		fig := benchFigures{
			kind:      kind,
			refresh:   refresh,
			events:    float64(len(ks)),
			e2eP50:    percentile(e2e, 0.5),
			e2eP90:    percentile(e2e, 0.9),
			handleP90: percentile(handles, 0.9),
			frameP90:  percentile(frames, 0.9),
			cpuP90:    percentile(cpus, 0.9),
		}
		fmt.Printf("BENCH %s\n", fig)
	}
	if len(rs) > 0 {
		slices.Sort(rs)
		fmt.Printf("BENCH kind=rect     p50=%5.3fms p90=%5.3fms n=%d\n", percentile(rs, 0.5), percentile(rs, 0.9), len(rs))
	}
	return nil
}

var (
	startupFirstPresent atomic.Bool
	startupAccepted     atomic.Bool
	startupAttempts     atomic.Int64
	startupTarget       atomic.Uint64
	startupReported     atomic.Uint64
	startupOnce         sync.Once
	startupDescMu       sync.Mutex
	startupDesc         string
	startupPresentedBlk objc.Block
	startupOrigNext     uintptr
)

func runStartupProbe(scenario string, startNS int64, holdMS int) error {
	launch := time.Now()
	if startNS > 0 {
		launch = time.Unix(0, startNS)
	}
	if err := loadBenchLibs(); err != nil {
		return err
	}
	var content string
	if scenario == "100k" {
		content = generateM0Doc100KB()
	} else if scenario != "" && scenario != "empty" {
		b, err := os.ReadFile(scenario)
		if err != nil {
			return err
		}
		content = string(b)
	}
	s := newShell("", content)
	var nsWin uintptr

	probeInput := func() {}
	report := func() {
		startupOnce.Do(func() {
			startupDescMu.Lock()
			desc := startupDesc
			startupDescMu.Unlock()
			fmt.Printf("STARTUP pid=%d launch_to_presented_ms=%.3f %s bytes=%d runes=%d\n",
				os.Getpid(), float64(time.Since(launch).Microseconds())/1000, desc, len(content), s.doc.Text().Len())
			if holdMS > 0 {
				time.AfterFunc(time.Duration(holdMS)*time.Millisecond, mygo.App.Quit)
			} else {
				time.AfterFunc(80*time.Millisecond, mygo.App.Quit)
			}
		})
	}
	probeInput = func() {
		if startupAccepted.Load() || s.doc == nil || nsWin == 0 {
			return
		}
		before := s.doc.Version()
		startupAttempts.Add(1)
		start := time.Now()
		number := objc.Send[int](objc.ID(nsWin), sel("windowNumber"))
		str := nsString("x")
		for _, typ := range []uint{10, 11} {
			ev := keyEvent(uintptr(objc.GetClass("NSEvent")), uintptr(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:")),
				typ, nsPoint{}, 0, mediaTime(), number, 0, str, str, false, 7)
			objc.ID(nsWin).Send(sel("sendEvent:"), ev)
		}
		handled := time.Since(start)
		if s.doc.Version() != before {
			startupAccepted.Store(true)
			startupDescMu.Lock()
			startupDesc = fmt.Sprintf("input_handle_ms=%.3f attempts=%d", float64(handled.Microseconds())/1000, startupAttempts.Load())
			startupDescMu.Unlock()
			s.win.Invalidate()
			return
		}
		time.AfterFunc(5*time.Millisecond, probeInput)
	}

	hookPresent := func() error {
		class := uintptr(objc.GetClass("CAMetalLayer"))
		m := getMethod(class, uintptr(sel("nextDrawable")))
		if m == 0 {
			return errors.New("CAMetalLayer.nextDrawable not found")
		}
		startupPresentedBlk = objc.NewBlock(func(_ objc.Block, drawable objc.ID) {
			id := objc.Send[uint64](drawable, sel("drawableID"))
			if !startupAccepted.Load() {
				if startupFirstPresent.CompareAndSwap(false, true) {
					time.AfterFunc(time.Millisecond, probeInput)
				}
				return
			}
			if startupTarget.Load() == id {
				startupReported.Store(id)
				report()
			}
		})
		startupOrigNext = setImp(m, purego.NewCallback(func(self, cmd uintptr) uintptr {
			drawable, _, _ := purego.SyscallN(startupOrigNext, self, cmd)
			if drawable == 0 || startupReported.Load() != 0 {
				return drawable
			}
			id := objc.Send[uint64](objc.ID(drawable), sel("drawableID"))
			if startupAccepted.Load() {
				startupTarget.CompareAndSwap(0, id)
			}
			if startupTarget.Load() == 0 || startupTarget.Load() == id {
				objc.ID(drawable).Send(sel("addPresentedHandler:"), startupPresentedBlk)
			}
			return drawable
		}))
		return nil
	}

	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(func() {
		if err := hookPresent(); err != nil {
			log.Fatal(err)
		}
		s.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "runa startup",
			Width:   980,
			Height:  720,
			X:       120,
			Y:       120,
			Hidden:  true,
			Content: ui.View(s.view),
		})
		nsWin = s.win.NativeHandle()
		objc.ID(nsWin).Send(sel("setLevel:"), 3)
		objc.ID(nsWin).Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		objc.ID(nsWin).Send(sel("orderFrontRegardless"))
	})
	return mygo.App.Run()
}
