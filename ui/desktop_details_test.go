package ui

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestSingleDevicePixelRules(t *testing.T) {
	var separator Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
			Box().Style(style.Width(64), style.Height(16), style.BorderWidth(1), style.BorderColor(style.Hex("#000000")))
			separator = Divider().Style(style.Background(style.Hex("#000000")))
			Box().Style(style.Width(64), style.Height(24)).Draw(func(p *Painter, r Rect) {
				for i := range 3 {
					y := r.Y + 2 + float32(i)*6.3
					p.Line(r.X+4, y, r.X+60, y, 1, style.Hex("#000000"))
				}
			})
		})
	}, 80, 80)
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		tt.SetScale(scale)
		want := int(scale)
		if h := separator.Bounds().H * scale; round(h) != float32(want) {
			t.Errorf("scale %v: layout %.3f pixels", scale, h)
		}
		img := tt.Image()
		var runs []int
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if img.RGBAAt(int(30*scale), y) == (color.RGBA{A: 255}) {
				if y == 0 || img.RGBAAt(int(30*scale), y-1) != (color.RGBA{A: 255}) {
					runs = append(runs, 0)
				}
				runs[len(runs)-1]++
			}
		}
		if len(runs) != 6 {
			t.Errorf("scale %v: expected six rules, got %v", scale, runs)
		}
		for _, n := range runs {
			if n != want {
				t.Errorf("scale %v: expected %d pixels per rule, got %v", scale, want, runs)
				break
			}
		}
	}
}

func TestDialogBackdropFadeAndInput(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		opened, input := NewSignal(false), NewSignal("")
		submits := 0
		tt := newTester(nil, func() {
			t := LightTheme()
			t.DialogBackdrop = style.RGBA(0, 0, 0, .25)
			t.DialogBackdropFade = 100 * time.Millisecond
			Current().SetTheme(t)
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#ffffff")))
			Dialog(opened, func(panel Element) {
				TextInput(input).OnSubmit(func() { submits++; opened.Set(false) }).Label("entry").AutoFocus()
			})
		}, 400, 300, TesterOptions{ReduceMotion: reduce})
		opened.Set(true)
		tt.Frame()
		start := tt.Image().RGBAAt(4, 4).R
		tt.Advance(120 * time.Millisecond)
		end := tt.Image().RGBAAt(4, 4).R
		if (reduce && start != end) || (!reduce && start <= end) || end < 189 || end > 192 {
			t.Errorf("reduced motion %v: backdrop %d to %d", reduce, start, end)
		}
		opened.Set(false)
		tt.Frame()
		for range 2 {
			opened.Set(true)
			tt.Frame()
			tt.Type("x")
			tt.Key(0, KeyEnter)
			if opened.Peek() || tt.Image().RGBAAt(4, 4).R != 255 {
				t.Errorf("reduced motion %v: backdrop or dialog remained after submit", reduce)
			}
		}
		if submits != 2 || input.Peek() != "xx" {
			t.Errorf("reduced motion %v: input %q, submits %d", reduce, input.Peek(), submits)
		}
	}
}

func TestToolbarTooltipPrefersBelowAndFlips(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill), style.PaddingTop(80), style.Justify(style.SpaceBetween)).Role(RoleToolbar).Children(func() {
			Button("Upper").Tooltip("Upper hint")
			Button("Lower").Tooltip("Lower hint")
		})
	}, 300, 240)
	tt.Hover("Upper")
	tt.Advance(time.Second)
	button, tip := box(t, tt, "Upper"), box(t, tt, "Upper hint")
	if tip.Y < button.Y+button.H {
		t.Errorf("upper tooltip %v should be below %v", tip, button)
	}
	tt.Hover("Lower")
	tt.Advance(time.Second)
	button, tip = box(t, tt, "Lower"), box(t, tt, "Lower hint")
	if tip.Y+tip.H > button.Y {
		t.Errorf("lower tooltip %v should flip above %v", tip, button)
	}
}

// A rounded border closes at every scale: what is outside it is not reached
// from inside without crossing it, and a fill meets it with no gap.
func TestThinRoundedBorderCloses(t *testing.T) {
	fill, line, page := style.Hex("#00ff00"), style.Hex("#000000"), style.Hex("#ffffff")
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(7), style.Background(page)).Children(func() {
				Box().Style(style.Width(41), style.Height(27), style.Radius(6), style.BorderWidth(1), style.BorderColor(line), style.Background(fill))
			})
		}, 60, 45)
		tt.SetScale(scale)
		img := tt.Image()
		b := img.Bounds()
		seen := map[[2]int]bool{}
		next := [][2]int{{int(27 * scale), int(20 * scale)}}
		for len(next) > 0 {
			at := next[len(next)-1]
			next = next[:len(next)-1]
			if seen[at] || at[0] < 0 || at[1] < 0 || at[0] >= b.Max.X || at[1] >= b.Max.Y {
				continue
			}
			c := img.RGBAAt(at[0], at[1])
			if c.R > 200 && c.G > 200 && c.B > 200 {
				t.Errorf("scale %v: the border is open at %v", scale, at)
				break
			}
			if c != (color.RGBA{0, 255, 0, 255}) {
				continue
			}
			seen[at] = true
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				next = append(next, [2]int{at[0] + d[0], at[1] + d[1]})
			}
		}
		if len(seen) < int(30*20*scale*scale) {
			t.Errorf("scale %v: filled %d pixels", scale, len(seen))
		}
		tt.Close()
	}
}

// The lines made of a box one DIP thick, a table's under its header, a
// split's divider and one of the app's own, are as wide as a border, with
// what is beside them up against them.
func TestThinLineBoxes(t *testing.T) {
	line, page := style.Hex("#000000"), style.Hex("#ffffff")
	size := NewSignal(float32(33))
	var split, first, second Element
	tt := NewTester(func() {
		theme := LightTheme()
		theme.Border, theme.Background = line, page
		Current().SetTheme(theme)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(7.3), style.NoShrink(true))
			Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(line))
			split = SplitVertical(size, func() { first = Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }, func() {
				second = Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Table([]int{1}, func(i int) int { return i }, []TableColumn{{Title: "", Width: 90}}, func(int, int) {}).
						HeaderHeight(float32(20)).Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			}).Second().Style(style.Grow(1), style.Width(style.Fill))
		})
	}, 160, 120)
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 1.25} {
		tt.SetScale(scale)
		img, runs := tt.Image(), []int{}
		for y, on := 0, false; y < img.Bounds().Max.Y; y++ {
			dark := img.RGBAAt(int(140*scale), y) == color.RGBA{A: 255}
			if dark && !on {
				runs = append(runs, 0)
			}
			if on = dark; on {
				runs[len(runs)-1]++
			}
		}
		if gap := (split.Bounds().H - first.Bounds().H - second.Bounds().H) * scale; abs32(gap-float32(int(scale))) > 0.01 {
			t.Errorf("scale %v: %v pixels between the panes", scale, gap)
		}
		if want := int(scale); len(runs) != 3 || runs[0] != want || runs[1] != want || runs[2] != want {
			t.Errorf("scale %v: lines %v, want 3 of %d pixels", scale, runs, want)
		}
	}
}
