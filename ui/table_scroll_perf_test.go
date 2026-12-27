package ui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestTableScrollsBothAxesAndChainsAtEnds(t *testing.T) {
	for _, precise := range []bool{true, false} {
		t.Run(fmt.Sprint(precise), func(t *testing.T) {
			var table *TableElement[int, int]
			outer := NewScrollState()
			tt := NewTester(func() {
				ScrollView().TrackScroll(outer).Style(style.Width(300), style.Height(250)).Children(func() {
					table = Table(ints(60), self, []TableColumn{{Title: "Wide", Width: 500}}, func(int, int) { Text("Cell") })
					table.Style(style.Width(280), style.Height(190))
					Box().Style(style.Height(500))
				})
			}, 300, 250)
			defer tt.Close()
			send := func(dx, dy float64) {
				tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 120, Y: 80, Precise: precise, DX: dx, DY: dy})
				tt.Advance(2 * wheelDuration)
			}
			for range 20 {
				send(1, 20)
			}
			x, y := table.Rows.v.wheelAt()
			if x != 20 || y != 400 || outer.Y() != 0 {
				t.Fatalf("diagonal offset (%v, %v), outer %v; want (20, 400), outer 0", x, y, outer.Y())
			}
			send(10000, 10000)
			if outer.Y() != 0 {
				t.Fatal("scroll that the table took reached its parent")
			}
			send(1, 40)
			if outer.Y() != 40 {
				t.Fatalf("the outer view scrolled %v after both axes reached their ends", outer.Y())
			}
		})
	}
}

func TestTableHorizontalGlidePaintsOnDevicePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			cols := make([]TableColumn, 30)
			for i := range cols {
				cols[i] = TableColumn{Title: fmt.Sprint(i), Width: 64, Frozen: i == 0}
			}
			tt, table := tableOf(cols, make([]string, 40), 480, func(tb *TableElement[int, int]) { tb.VirtualColumns() })
			defer tt.Close()
			tt.SetScale(scale)
			tt.MoveTo(Point{220, 140})
			before := tt.Stats().Moved
			for i := 1; i <= 9; i++ {
				tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 220, Y: 140, Mods: platform.ModShift, DY: 39})
				for range 3 {
					tt.Advance(16 * time.Millisecond)
					px := (*table).Rows.ScrollX() * scale
					if math.Abs(float64(px)-math.Round(float64(px))) > 0.0001 {
						t.Fatalf("rendered horizontal offset %v is between pixels", px)
					}
				}
			}
			tt.Advance(2 * wheelDuration)
			x, _ := (*table).Rows.v.wheelAt()
			if x != 9*39 {
				t.Fatalf("glide landed at %v, want %v", x, 9*39)
			}
			if tt.Stats().Moved <= before {
				t.Fatal("no drawing instructions were reused by translation")
			}
		})
	}
}

func TestTableHeaderSkipsPlacementOutsideClip(t *testing.T) {
	cols := make([]TableColumn, 100)
	for i := range cols {
		cols[i] = TableColumn{Title: fmt.Sprint(i), Width: 80, Frozen: i == 0}
	}
	tt, table := tableOf(cols, []string{"row"}, 440, nil)
	defer tt.Close()
	tb := *table
	s := tb.t.head
	before := tt.e.moved
	tb.t.side.sx = 8
	s.Place(s.w, s.h)
	if moved := tt.e.moved - before; moved > 10 {
		t.Fatalf("placed %d nodes when only a few headers can be seen", moved)
	}
	tb.t.side.sx = 7000
	s.Place(s.w, s.h)
	if n := tt.e.n(s.cells[90]); n.x < 0 || n.x >= s.ww {
		t.Fatalf("newly exposed header at %v outside %v", n.x, s.ww)
	}
}

func TestTableChainsUnusedAxisAtSingleEdge(t *testing.T) {
	for _, precise := range []bool{true, false} {
		for _, horizontalEdge := range []bool{true, false} {
			for _, sign := range []float64{1, -1} {
				t.Run(fmt.Sprintf("%v/%v/%v", precise, horizontalEdge, sign), func(t *testing.T) {
					var tb *TableElement[int, int]
					outer := NewScrollState()
					tt := NewTester(func() {
						ScrollView().TrackScroll(outer).Style(style.Width(300), style.Height(250), style.Overflow(style.ScrollBoth)).Children(func() {
							tb = Table(ints(60), self, []TableColumn{{Title: "Wide", Width: 500}}, func(int, int) { Text("Cell") })
							tb.Style(style.Width(280), style.Height(190))
							Box().Style(style.Width(600), style.Height(500))
						})
					}, 300, 250)
					defer tt.Close()
					send := func(dx, dy float64) {
						tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 120, Y: 80, Precise: precise, DX: dx, DY: dy})
						tt.Advance(2 * wheelDuration)
					}
					if horizontalEdge {
						send(sign*5000, 60)
					} else {
						send(60, sign*5000)
					}
					outer.ScrollTo(50, 50)
					tt.Frame()
					x0, y0 := tb.Rows.v.wheelAt()
					ox, oy := outer.X(), outer.Y()
					send(sign*8, sign*36)
					x, y := tb.Rows.v.wheelAt()
					ix, iy, px, py := float32(sign*8), float32(sign*36), float32(0), float32(0)
					if horizontalEdge {
						px, ix = ix, 0
					} else {
						py, iy = iy, 0
					}
					if x-x0 != ix || y-y0 != iy || outer.X()-ox != px || outer.Y()-oy != py {
						t.Fatalf("table moved (%v,%v), parent (%v,%v); want (%v,%v), (%v,%v)", x-x0, y-y0, outer.X()-ox, outer.Y()-oy, ix, iy, px, py)
					}
				})
			}
		}
	}
}

func TestTableLastColumnFullyExposedAtPixelEdge(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, rtl := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/%v", scale, rtl), func(t *testing.T) {
				layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
				cols := []TableColumn{{Title: "Frozen", Width: 80, Frozen: true}, {Title: "Middle", Width: 500}, {Title: "Last", Width: 80}}
				tt, table := tableOf(cols, make([]string, 30), 440, func(tb *TableElement[int, int]) { tb.Columns(layout) })
				defer tt.Close()
				tt.SetScale(scale)
				if rtl {
					tt.SetDirection(RightToLeft)
				}
				tb := *table
				v := tb.Rows.v
				room := tb.t.side.room(v.w)
				target := round(room*scale) + 0.25
				layout.Set(TableLayout{Widths: map[string]float32{"Middle": 500 + target/scale - room}})
				tt.Frame()
				room = tb.t.side.room(v.w)
				frozen := tt.e.absRect(tb.t.head.cells[0])
				tt.MoveTo(Point{120, 100})
				id := tb.Rows.id
				g := tt.e.barGeometry(id, tt.e.absRect(id))
				if !g.horizontal {
					t.Fatal("no horizontal scrollbar")
				}
				start := g.h.Center()
				end := Point{start.X + 440, start.Y}
				if rtl {
					end.X = start.X - 440
				}
				tt.Press(start, 0)
				tt.MoveTo(end)
				tt.Release(end)
				tt.Frame()
				want := room
				if rtl {
					want = -want
				}
				if x, _ := v.wheelAt(); x != want {
					t.Fatalf("drag landed at %v, want exact %v", x, want)
				}
				var body *tableStrip
				for _, strip := range tb.t.strips {
					body = strip
					break
				}
				last := tt.e.absRect(tb.t.head.cells[2])
				clip := tt.e.absRect(tb.t.head.wrap)
				clip.W -= tb.t.barW
				if rtl {
					clip.X += tb.t.barW
				}
				if last.X < clip.X-0.001 || last.X+last.W > clip.X+clip.W+0.001 {
					t.Errorf("last header %v is clipped by %v", last, clip)
				}
				for _, j := range []int{0, 2} {
					h, b := tt.e.absRect(tb.t.head.cells[j]), tt.e.absRect(body.cells[j])
					if math.Abs(float64(h.X-b.X)) > 0.001 || h.W != b.W {
						t.Errorf("header %v and body %v disagree for column %d", h, b, j)
					}
				}
				if got := tt.e.absRect(tb.t.head.cells[0]); got != frozen {
					t.Errorf("frozen header changed from %v to %v", frozen, got)
				}
			})
		}
	}
}

func TestTableReversesOneAxisOfPendingWheelGlide(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		for _, sign := range []float32{1, -1} {
			for _, timing := range []string{"before first frame", "halfway", "precise interruption"} {
				t.Run(fmt.Sprintf("horizontal=%v/sign=%v/%s", horizontal, sign, timing), func(t *testing.T) {
					var tb *TableElement[int, int]
					outer := NewScrollState()
					tt := NewTester(func() {
						ScrollView().TrackScroll(outer).Style(style.Width(300), style.Height(250), style.Overflow(style.ScrollBoth)).Children(func() {
							tb = Table(ints(60), self, []TableColumn{{Title: "Wide", Width: 700}}, func(int, int) { Text("Cell") })
							tb.Style(style.Width(280), style.Height(190))
							Box().Style(style.Width(600), style.Height(500))
						})
					}, 300, 250)
					defer tt.Close()
					axes := func(primary, cross float32) (float32, float32) {
						if horizontal {
							return primary, cross
						}
						return cross, primary
					}
					send := func(primary, cross float32, precise bool) {
						dx, dy := axes(primary, cross)
						tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 120, Y: 80, Precise: precise, DX: float64(dx), DY: float64(dy)})
					}
					if sign < 0 {
						send(10000, 0, true) // Start at the far edge.
						tt.Frame()
					}
					outer.ScrollTo(50, 50)
					tt.Frame()

					at := func() (float32, float32) {
						x, y := tb.Rows.v.wheelAt()
						return axes(x, y)
					}
					start, _ := at()
					send(sign*120, 0, false)

					reverse := -sign * 36
					if timing != "before first frame" {
						tt.Advance(wheelDuration / 2)
						pos, _ := at()
						if distance := sign * (pos - start); distance <= 36 || distance >= 120 {
							t.Fatalf("expected a glide still in flight, moved %v of 120", distance)
						}
					}
					before, cross := at()
					if timing == "before first frame" {
						if before != start {
							t.Fatalf("glide moved before the first frame: %v -> %v", start, before)
						}
					}
					ox, oy := outer.X(), outer.Y()
					send(reverse, 8, timing == "precise interruption")
					tt.Advance(2 * wheelDuration)
					want := before
					if timing != "before first frame" {
						want += reverse
					}
					pos, gotCross := at()
					if math.Abs(float64(pos-want)) > 0.001 || gotCross != cross+8 || outer.X() != ox || outer.Y() != oy {
						t.Fatalf("axis %v (want %v), cross %v (want %v), parent (%v,%v) (want %v,%v)", pos, want, gotCross, cross+8, outer.X(), outer.Y(), ox, oy)
					}
				})
			}
		}
	}
}
