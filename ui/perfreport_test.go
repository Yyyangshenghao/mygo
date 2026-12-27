package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestPerfReport(t *testing.T) {
	const secret = "SELECT secret_value FROM T_FAKE"
	file := filepath.Join(t.TempDir(), "report.txt")
	t.Setenv("MYGO_PERF_REPORT", file)
	h, _, frame := windowGPUHost(t, func() { Text(secret) }, func() (gpuRenderer, error) { return nil, nil })
	frame()
	for range 5 {
		h.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 20, Precise: true})
		frame()
	}
	r := h.e.perf
	if !r.on || r.events != 5 || len(r.frames) != 5 {
		t.Fatalf("on %v, %d events, %d frames; want 5 of each", r.on, r.events, len(r.frames))
	}
	r.write(h.e, h)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"CPU 软件绘制", "其中整窗复制", "200×100", "画了 5 帧"} {
		if !strings.Contains(got, want) {
			t.Errorf("the report has no %q:\n%s", want, got)
		}
	}
	name, _ := os.Hostname()
	for _, not := range []string{"SELECT", "secret", "T_FAKE", file, os.Getenv("USER"), name} {
		if not != "" && strings.Contains(got, not) {
			t.Errorf("the report tells %q", not)
		}
	}
}

// Frames scrolling sideways, by Shift and the wheel or by a touchpad, are
// told apart from those going down, with those making cells.
func TestPerfReportWays(t *testing.T) {
	t.Setenv("MYGO_PERF_REPORT", filepath.Join(t.TempDir(), "report.txt"))
	h, _, frame := windowGPUHost(t, func() { Text("x") }, func() (gpuRenderer, error) { return nil, nil })
	frame()
	send := func(n int, ev platform.SurfaceEvent) {
		ev.Kind, ev.X, ev.Y = platform.PointerScroll, 50, 50
		for range n {
			h.event(ev)
			h.e.mark(h.e.root, dirtyPaint)
			frame()
		}
	}
	send(4, platform.SurfaceEvent{DY: 99, Mods: platform.ModShift})
	send(3, platform.SurfaceEvent{DX: 12, Precise: true})
	send(2, platform.SurfaceEvent{DY: 99})
	send(1, platform.SurfaceEvent{DX: 3, DY: 20, Precise: true})
	got := h.e.perf.report(h.e, h)
	for _, want := range []string{"Shift+滚轮横向 4 次，每次中位 99", "触控板式横向 3 次，每次中位 12", "滚轮纵向 2 次", "触控板式斜向 1 次",
		"横向滚动 7 帧", "纵向滚动 2 帧", "斜向滚动 1 帧", "系统的动画效果：开"} {
		if !strings.Contains(got, want) {
			t.Errorf("the report has no %q:\n%s", want, got)
		}
	}
	h.e.perf.reduced = true
	if got := h.e.perf.report(h.e, h); !strings.Contains(got, "系统的动画效果：关") {
		t.Errorf("the report does not tell that notches jump:\n%s", got)
	}
}

func TestPerfReportOff(t *testing.T) {
	t.Setenv("MYGO_PERF_REPORT", "")
	h, _, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) { return nil, nil })
	frame()
	h.event(platform.SurfaceEvent{Kind: platform.PointerScroll, DY: 20})
	if h.e.perf != nil {
		t.Error("it measures though unset")
	}
}
