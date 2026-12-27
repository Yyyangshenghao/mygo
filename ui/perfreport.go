package ui

import (
	"cmp"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// Scroll diagnostics: with MYGO_PERF_REPORT set, the engine measures the
// frames of the ten seconds after the first scroll of a window, and writes a
// plain text summary, to the log and to a file: mygo-perf.txt in the
// temporary directory for 1, or the path given. The next scroll starts
// another, perfReports at most. It holds numbers, the GPU's name and the
// system's version: no text of the window, no titles, no paths, no names of
// the computer or its user. Unset, it costs a nil check a frame.

const (
	perfWindow  = 10 * time.Second
	perfReports = 5
)

// perfPlatform reports the platform's renderer and system settings.
var perfPlatform func(h *windowHost) []string

type perfGPU interface {
	Measure(bool)
	Measured() (time.Duration, []time.Duration)
}

func perfPath() string {
	switch v := os.Getenv("MYGO_PERF_REPORT"); v {
	case "", "0":
		return ""
	case "1":
		return filepath.Join(os.TempDir(), "mygo-perf.txt")
	default:
		return v
	}
}

// perfFrame is one frame's parts.
type perfFrame struct {
	start                             time.Time
	total, animate, layout, paint     time.Duration
	present, raster, copy, dxgi       time.Duration
	access, native                    time.Duration
	made, shaped, painted, accessSize int
	software                          bool
	// dir is the way it scrolled (perfDown, perfSide), and glide that a
	// wheel's notches were on their way.
	dir   uint8
	glide bool
}

// The ways a frame scrolled: both bits for one scrolling both ways.
const (
	perfDown = 1 << iota
	perfSide
)

// perfSource counts the scroll events of one kind, and how far each asked.
type perfSource struct {
	n    int
	dist []float32
}

// The kinds of scroll events.
const (
	perfWheel = iota
	perfShiftWheel
	perfSideWheel
	perfPadDown
	perfPadSide
	perfPadBoth
	perfKinds
)

var perfKindNames = [perfKinds]string{"滚轮纵向", "Shift+滚轮横向", "横向滚轮", "触控板式纵向", "触控板式横向", "触控板式斜向"}

// perfRecord measures the frames of one window.
type perfRecord struct {
	path    string
	done    int
	on      bool
	from    time.Time
	last    time.Time
	cur     perfFrame
	counts  Stats
	frames  []perfFrame
	gpu     []time.Duration
	events  int
	precise int
	handled []time.Duration
	atOnce  int // events since the last frame
	most    int
	kinds   [perfKinds]perfSource
	dirs    uint8 // the ways of the events since the last frame
	dir     uint8 // the way of the last frame that had one
	reduced bool  // the system's animations are off: notches jump
	access  bool  // assistive technology was reading as it began
}

func newPerfRecord() *perfRecord {
	p := perfPath()
	if p == "" {
		return nil
	}
	return &perfRecord{path: p}
}

// scrolled counts a scroll event that took d, starting to measure at the
// first.
func (r *perfRecord) scrolled(e *engine, ev *platform.SurfaceEvent, d time.Duration) {
	h, ok := e.host.(*windowHost)
	if r == nil || !ok || !r.on && r.done >= perfReports {
		return
	}
	if !r.on {
		*r = perfRecord{path: r.path, done: r.done, on: true, from: time.Now(), access: e.access, reduced: e.reduceMotion}
		if gpu, ok := h.gpu.(perfGPU); ok {
			gpu.Measure(true)
		}
		h.later(perfWindow, func() { r.write(e, h) })
	}
	r.events++
	if ev.Precise {
		r.precise++
	}
	r.sorted(ev)
	r.handled = append(r.handled, d)
	r.atOnce++
	r.most = max(r.most, r.atOnce)
}

// sorted counts ev by what sent it and the way it goes, as engine.scroll
// takes it: Shift turns a wheel sideways.
func (r *perfRecord) sorted(ev *platform.SurfaceEvent) {
	dx, dy := float32(ev.DX), float32(ev.DY)
	if dx == 0 && dy == 0 {
		return // the end of a gesture
	}
	shift := ev.Mods&platform.ModShift != 0 && dx == 0
	kind, dir, dist := perfWheel, uint8(perfDown), dy
	switch {
	case shift && !ev.Precise:
		kind, dir = perfShiftWheel, perfSide
	case shift:
		kind, dir = perfPadSide, perfSide
	case dx != 0 && dy != 0:
		kind, dir, dist = perfPadBoth, perfSide|perfDown, max(dx, -dx)+max(dy, -dy)
	case dx != 0 && !ev.Precise:
		kind, dir, dist = perfSideWheel, perfSide, dx
	case dx != 0:
		kind, dir, dist = perfPadSide, perfSide, dx
	case ev.Precise:
		kind = perfPadDown
	}
	k := &r.kinds[kind]
	k.n++
	k.dist = append(k.dist, max(dist, -dist))
	r.dirs |= dir
}

func (r *perfRecord) begin(e *engine) {
	if r == nil || !r.on {
		return
	}
	r.atOnce = 0
	if r.dirs != 0 {
		r.dir, r.dirs = r.dirs, 0
	}
	// A frame with no event of its own goes on as the last did: a
	// wheel's glide, or what showed after.
	r.cur = perfFrame{start: time.Now(), dir: r.dir, glide: len(e.wheels) > 0}
	r.last, r.counts = r.cur.start, e.stats
}

func (r *perfRecord) lap(phase int) {
	if r == nil || !r.on || r.cur.start.IsZero() {
		return
	}
	now := time.Now()
	d := now.Sub(r.last)
	r.last = now
	switch phase {
	case phaseAnimate:
		r.cur.animate += d
	case phaseLayout:
		r.cur.layout += d
	case phasePaint:
		r.cur.paint += d
	case phasePresent:
		r.cur.present += d
	}
}

// drew tells how long drawing the frame in memory and copying it onto the
// window took.
func (r *perfRecord) drew(raster, copied time.Duration) {
	if r != nil && r.on {
		r.cur.raster, r.cur.copy, r.cur.software = raster, copied, true
	}
}

// told tells how long making the tree for assistive technology took, native
// of it in the system's own calls.
func (r *perfRecord) told(all, native time.Duration, nodes int) {
	if r != nil && r.on {
		r.cur.access += all
		r.cur.native += native
		r.cur.accessSize = max(r.cur.accessSize, nodes)
	}
}

func (r *perfRecord) end(e *engine) {
	if r == nil || !r.on || r.cur.start.IsZero() {
		return
	}
	f := &r.cur
	f.total = time.Since(f.start)
	f.made, f.shaped, f.painted = e.stats.Made-r.counts.Made, e.stats.Shaped-r.counts.Shaped, e.stats.Painted-r.counts.Painted
	if h, ok := e.host.(*windowHost); ok {
		if renderer, ok := h.gpu.(perfGPU); ok {
			var gpu []time.Duration
			f.dxgi, gpu = renderer.Measured()
			r.gpu = append(r.gpu, gpu...)
		}
	}
	r.frames = append(r.frames, *f)
	r.cur = perfFrame{}
}

func perfMS(d time.Duration) string { return fmt.Sprintf("%.2f", d.Seconds()*1000) }

// perfLine is a line of the table: the median, the 95th percentile and the
// longest.
func perfLine(name string, all []time.Duration) string {
	if len(all) == 0 {
		return fmt.Sprintf("  %-10s 没有", name)
	}
	slices.Sort(all)
	n := len(all)
	return fmt.Sprintf("  %-10s 中位 %7s  P95 %7s  最大 %7s  （%d 次）", name, perfMS(all[n/2]), perfMS(all[n*95/100]), perfMS(all[n-1]), n)
}

func (r *perfRecord) write(e *engine, h *windowHost) {
	r.on = false
	if gpu, ok := h.gpu.(perfGPU); ok {
		gpu.Measure(false)
	}
	r.done++
	text := r.report(e, h)
	log.Print("mygo: 滚动诊断\n" + text)
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("mygo: 滚动诊断写不进文件，请直接复制上面的文字")
		return
	}
	_, err = fmt.Fprintln(f, text)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		log.Print("mygo: 滚动诊断写不进文件，请直接复制上面的文字")
	}
}

// way tells of the frames that scrolled one way: those making new cells,
// as columns or rows come into view, apart from the others.
func (r *perfRecord) way(line func(string, ...any), dir uint8, name string) {
	var all, fresh, rest, layout, paint, present, gaps []time.Duration
	for i, f := range r.frames {
		if f.dir != dir {
			continue
		}
		all, layout, paint = append(all, f.total), append(layout, f.animate+f.layout), append(paint, f.paint)
		present = append(present, f.present)
		if f.made > 0 {
			fresh = append(fresh, f.total)
		} else {
			rest = append(rest, f.total)
		}
		if i > 0 && r.frames[i-1].dir == dir {
			if g := f.start.Sub(r.frames[i-1].start); g < rateGap {
				gaps = append(gaps, g)
			}
		}
	}
	if len(all) == 0 {
		line("%s：没有", name)
		return
	}
	line("%s %d 帧（毫秒）：", name, len(all))
	line("%s", perfLine("整帧", all))
	line("%s", perfLine("有新格子的帧", fresh))
	line("%s", perfLine("其余的帧", rest))
	line("%s", perfLine("布局", layout))
	line("%s", perfLine("生成绘制指令", paint))
	line("%s", perfLine("提交", present))
	line("%s", perfLine("两帧间隔", gaps))
}

func (r *perfRecord) report(e *engine, h *windowHost) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("==== MyGo 滚动诊断 第 %d 份 ====", r.done)
	backend := "CPU 软件绘制，每帧整窗复制到屏幕"
	if h.gpu != nil {
		backend = "GPU"
		if software(h.gpu) {
			backend = "系统的软件渲染（没有显卡可用）"
		}
	}
	line("绘制后端：%s", backend)
	w, ht, scale := h.conn.Surface.Size()
	line("窗口：%.0f×%.0f 像素，缩放 %.0f%%，刷新率 %.0f Hz", w*scale, ht*scale, scale*100, h.conn.Surface.RefreshRate())
	line("程序：%s/%s，Go 用 %d 核，检查器 %v", runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), inspectorBuilt)
	if perfPlatform != nil {
		for _, l := range perfPlatform(h) {
			line("%s", l)
		}
	}
	if len(r.frames) == 0 {
		line("没有画帧：窗口可能看不见")
		return b.String()
	}
	pick := func(of func(*perfFrame) (time.Duration, bool)) []time.Duration {
		var all []time.Duration
		for i := range r.frames {
			if d, ok := of(&r.frames[i]); ok {
				all = append(all, d)
			}
		}
		return all
	}
	always := func(of func(*perfFrame) time.Duration) []time.Duration {
		return pick(func(f *perfFrame) (time.Duration, bool) { return of(f), true })
	}
	line("滚动事件 %d 个（触控板式 %d 个），一帧内最多 %d 个", r.events, r.precise, r.most)
	line("画了 %d 帧，10 秒平均每秒 %.0f 帧", len(r.frames), float64(len(r.frames))/perfWindow.Seconds())
	for i, k := range r.kinds {
		if k.n > 0 {
			slices.Sort(k.dist)
			line("  %s %d 次，每次中位 %.0f、最大 %.0f（逻辑像素）", perfKindNames[i], k.n, k.dist[k.n/2], k.dist[k.n-1])
		}
	}
	if r.reduced {
		line("系统的动画效果：关。滚轮每格直接跳过去，没有平滑过渡")
	} else {
		glides := 0
		for _, f := range r.frames {
			if f.glide {
				glides++
			}
		}
		line("系统的动画效果：开。滚轮平滑过渡的帧 %d 帧", glides)
	}
	for _, d := range []struct {
		dir  uint8
		name string
	}{{perfSide, "横向滚动"}, {perfDown, "纵向滚动"}, {perfSide | perfDown, "斜向滚动"}} {
		r.way(line, d.dir, d.name)
	}
	line("全部帧，单帧耗时（毫秒，主线程）：")
	line("%s", perfLine("整帧", always(func(f *perfFrame) time.Duration { return f.total })))
	line("%s", perfLine("动画", always(func(f *perfFrame) time.Duration { return f.animate })))
	line("%s", perfLine("布局", always(func(f *perfFrame) time.Duration { return f.layout })))
	line("%s", perfLine("生成绘制指令", always(func(f *perfFrame) time.Duration { return f.paint })))
	line("%s", perfLine("提交", always(func(f *perfFrame) time.Duration { return f.present })))
	line("%s", perfLine("其中系统提交", pick(func(f *perfFrame) (time.Duration, bool) { return f.dxgi, f.dxgi > 0 })))
	line("%s", perfLine("其中 CPU 画像素", pick(func(f *perfFrame) (time.Duration, bool) { return f.raster, f.software })))
	line("%s", perfLine("其中整窗复制", pick(func(f *perfFrame) (time.Duration, bool) { return f.copy, f.software })))
	line("%s", perfLine("显卡绘制", r.gpu))
	line("%s", perfLine("处理滚动事件", r.handled))
	var gaps []time.Duration
	for i := 1; i < len(r.frames); i++ {
		if g := r.frames[i].start.Sub(r.frames[i-1].start); g < rateGap {
			gaps = append(gaps, g)
		}
	}
	line("%s", perfLine("两帧间隔", gaps))
	made, shaped, painted, nodes := 0, 0, 0, 0
	for _, f := range r.frames {
		made, shaped, painted, nodes = made+f.made, shaped+f.shaped, painted+f.painted, max(nodes, f.accessSize)
	}
	n := len(r.frames)
	line("平均每帧：新建节点 %d，排版文字 %d 段，重画节点 %d", made/n, shaped/n, painted/n)
	line("辅助功能：开始时 %v，结束时 %v，最多 %d 个元素", r.access, e.access, nodes)
	told := pick(func(f *perfFrame) (time.Duration, bool) { return f.access, f.access > 0 })
	line("%s", perfLine("重建", told))
	line("%s", perfLine("其中系统接口", pick(func(f *perfFrame) (time.Duration, bool) { return f.native, f.access > 0 })))
	line("最慢的 5 帧（毫秒）：")
	slow := slices.Clone(r.frames)
	slices.SortFunc(slow, func(a, b perfFrame) int { return cmp.Compare(b.total, a.total) })
	for _, f := range slow[:min(5, len(slow))] {
		line("  %s = 动画 %s + 布局 %s + 指令 %s + 提交 %s + 辅助功能 %s + 其他，新建 %d，排版 %d", perfMS(f.total), perfMS(f.animate), perfMS(f.layout), perfMS(f.paint), perfMS(f.present), perfMS(f.access), f.made, f.shaped)
	}
	return b.String()
}
