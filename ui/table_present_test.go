package ui

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestTableHorizontalBarGutter(t *testing.T) {
	for _, drawn := range []bool{false, true} {
		var table *TableElement[int, int]
		tt := NewTester(func() {
			items := make([]int, 8)
			for i := range items {
				items[i] = i
			}
			columns := []TableColumn{{Title: "Key", Width: 120}, {Title: "Value", Width: 120}}
			key := func(i int) int { return i }
			if drawn {
				table = DrawnTable(items, key, columns).Cells([]style.Attr{style.FontSize(12)}, func() func(int, int) TableCell {
					return func(int, int) TableCell { return TableCell{Text: "cell"} }
				})
			} else {
				table = Table(items, key, columns, func(_ int, _ int) { Text("cell") })
			}
			table.Style(style.Width(style.Fill), style.Height(style.Fill))
			table.HorizontalScrollbarGutter(10)
		}, 200, 130)
		check := func(want float32) {
			t.Helper()
			v := table.Rows.v
			rows := table.Rows.Bounds()
			bars := v.e.barGeometry(v.id, v.e.absRect(v.id))
			if got := rows.H - v.h; got != want || bars.horizontal != (want > 0) {
				t.Fatalf("drawn %v: %v DIPs reserved, horizontal=%v, want %v", drawn, got, bars.horizontal, want)
			}
			if want > 0 && bars.hTrack.H != want {
				t.Errorf("drawn %v: horizontal track %v", drawn, bars.hTrack)
			}
			table.Rows.ScrollTo(7, style.End)
			tt.Frame()
			last := v.rows[7]
			if last == nil || last.at+float32(v.height(7)) > v.h+.01 {
				t.Errorf("drawn %v: last row extends into the scrollbar", drawn)
			}
		}
		check(10)
		tt.Resize(300, 130)
		check(0)
	}
}

func TestDrawnTableHoverPaintFollowsRows(t *testing.T) {
	for _, count := range []int{5000, 20000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) { checkDrawnTableHover(t, count) })
	}
}

func checkDrawnTableHover(t *testing.T, count int) {
	var table *TableElement[int, int]
	picked := NewSet[int]()
	paints := map[int]int{}
	tt := NewTester(func() {
		items := make([]int, count)
		for i := range items {
			items[i] = i
		}
		columns := make([]TableColumn, 200)
		for i := range columns {
			columns[i] = TableColumn{Title: fmt.Sprint(i), Width: 80}
		}
		table = DrawnTable(items, func(i int) int { return i }, columns)
		table.Cells([]style.Attr{style.FontSize(12)}, func() func(int, int) TableCell {
			return func(row, col int) TableCell { paints[row]++; return TableCell{Text: "word"} }
		})
		table.RowHoverColor(style.Hex("#eeeeee")).SelectMany(picked)
		table.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 160)
	rows := table.Rows.Bounds()
	tt.Frame()
	tt.Image()
	pos := func(i int) Point { return Point{rows.X + 65, rows.Y + 10 + float32(i)*32} }
	wantHover := color.RGBA{238, 238, 238, 255}
	pixel := func(pt Point) color.RGBA { return tt.Image().RGBAAt(int(pt.X), int(pt.Y)) }
	clear(paints)
	tt.MoveTo(pos(0))
	v := table.Rows.v
	for row := range paints {
		visible := v.rows[row]
		if visible == nil || visible.at >= v.h || visible.at+v.fixed <= 0 {
			t.Errorf("entering drew row %d outside the viewport", row)
		}
	}
	t.Logf("enter repainted %d visible rows", len(paints))
	for range 10 {
		clear(paints)
		tt.Advance(16 * time.Millisecond)
		if len(paints) != 0 {
			t.Errorf("stationary pointer drew %d rows on a later frame", len(paints))
		}
	}
	if got := pixel(pos(0)); got != wantHover {
		t.Errorf("first row hover color %v", got)
	}
	clear(paints)
	tt.MoveTo(pos(1))
	for row := range paints {
		if row != 1 {
			t.Errorf("hover redrew row %d", row)
		}
	}
	if got, before := pixel(pos(1)), pixel(pos(0)); got != wantHover || before == wantHover {
		t.Errorf("second row hover color %v, first row %v", got, before)
	}
	tt.Scroll(pos(1), 0, 32)
	tt.Frame()
	if got := pixel(pos(1)); got != wantHover {
		t.Errorf("hover after scroll %v", got)
	}
	tt.MoveTo(Point{190, 15})
	if got := pixel(pos(1)); got == wantHover {
		t.Error("hover remained after pointer left")
	}
	tt.Advance(barFlashHold)
	maxRows := 0
	for range 12 {
		clear(paints)
		tt.Advance(16 * time.Millisecond)
		maxRows = max(maxRows, len(paints))
	}
	t.Logf("scrollbar flash redrew at most %d rows in a fade frame", maxRows)
	if maxRows != 0 {
		t.Errorf("scrollbar flash redrew %d rows", maxRows)
	}
}

// A bar's change and a repaint of everything in the same frame draw the
// cells anew: the drawing kept under the bars must not outlive the theme.
func TestDrawnTableRepaintsWithItsBars(t *testing.T) {
	var table *TableElement[int, int]
	paints := 0
	tt := NewTester(func() {
		table = DrawnTable([]int{0, 1, 2, 3, 4, 5, 6, 7}, func(i int) int { return i }, []TableColumn{{Title: "Key", Width: 120}, {Title: "Value", Width: 120}})
		table.Cells([]style.Attr{style.FontSize(12)}, func() func(int, int) TableCell {
			return func(int, int) TableCell { paints++; return TableCell{Text: "word"} }
		})
		table.RowHoverColor(style.Hex("#eeeeee"))
		table.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 130)
	tt.Frame()
	e, id := table.Rows.v.e, table.Rows.id
	paints = 0
	e.markScrollbar(id)
	tt.Frame()
	if paints != 0 {
		t.Errorf("the bars alone drew %d cells", paints)
	}
	e.markScrollbar(id)
	e.markAll(dirtyPaint)
	tt.Frame()
	if paints == 0 {
		t.Error("cells kept from before everything was marked to paint")
	}
}

// What changes in the cells shows in the row under the pointer at once, as
// in the others: it is chosen by a click with the pointer on it.
func TestDrawnTableHoveredRowChanges(t *testing.T) {
	var table *TableElement[int, int]
	picked := NewSet[int]()
	tint := NewSignal(style.Color{})
	tt := NewTester(func() {
		table = DrawnTable([]int{0, 1, 2, 3}, func(i int) int { return i }, []TableColumn{{Title: "Key", Width: 120}})
		table.Cells([]style.Attr{style.FontSize(12)}, func() func(int, int) TableCell {
			bg := tint.Get()
			return func(int, int) TableCell { return TableCell{Background: bg} }
		})
		table.RowHoverColor(style.Hex("#eeeeee")).SelectMany(picked)
		table.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 160)
	rows := table.Rows.Bounds()
	at := Point{rows.X + 60, rows.Y + 10}
	pixel := func() color.RGBA { tt.Frame(); return tt.Image().RGBAAt(int(at.X), int(at.Y)) }
	tt.MoveTo(at)
	hover := pixel()
	if hover != (color.RGBA{238, 238, 238, 255}) {
		t.Fatalf("hover color %v", hover)
	}
	tint.Set(style.Hex("#ff0000"))
	if got := pixel(); got == hover {
		t.Error("the hovered row kept its cells from before they changed")
	}
	tint.Set(style.Color{})
	pixel()
	picked.Add(0)
	if got := pixel(); got == hover {
		t.Error("the hovered row kept its hover color once chosen")
	}
}

// A row with a background of its own changes under the pointer as much as
// a plain one, away from the window's background.
func TestDrawnTableHoverTintsStripes(t *testing.T) {
	for _, tc := range []struct{ page, stripe, hover, want string }{
		{"#ffffff", "#f5f5f5", "#fafafa", "#f0f0f0"},
		{"#101010", "#202020", "#181818", "#282828"},
		{"#ffffff", "#020202", "#f0f0f0", "#000000"},
	} {
		th := LightTheme()
		th.Background = style.Hex(tc.page)
		if got := hoverTint(th, style.Hex(tc.stripe), style.Hex(tc.hover)); got != style.Hex(tc.want) {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}
