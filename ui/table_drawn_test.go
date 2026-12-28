package ui

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// drawnPair is a window showing a table of cells, drawn or made of
// elements, for the two to be compared.
type drawnPair struct {
	tt     *Tester
	tb     *TableElement[int, int]
	rows   *Set[int]
	cells  *Signal[ColumnRange]
	layout *Signal[TableLayout]
	menus  []string
	opened []int
}

var (
	drawnCellLook = style.Of(style.FontFeatures("tnum"))
	drawnHeadLook = style.FontSize(12)
	drawnLine     = style.Hex("#dddddd")
	drawnSelected = style.Hex("#bfdbfe")
)

func drawnTestText(row, col int) string {
	switch {
	case col == 0:
		return fmt.Sprint(row + 1)
	case row%7 == 3 && col%5 == 2:
		return fmt.Sprintf("a longer text of row %d column %d", row, col)
	}
	return fmt.Sprintf("r%dc%d", row, col)
}

func drawnTestColumns(cols int, frozen bool) []TableColumn {
	list := []TableColumn{{Title: "#", ID: "#", Width: 52, Align: style.End, RowHeader: true, Fixed: true, Frozen: true}}
	for j := 1; j < cols; j++ {
		c := TableColumn{Title: fmt.Sprintf("C%d", j), Width: float32(70 + j%3*17), MinWidth: 40, Frozen: frozen && j < 3}
		if j%4 == 0 {
			c.Align = style.End
		}
		list = append(list, c)
	}
	return list
}

func newDrawnPair(drawn bool, rows, cols int, frozen, rtl bool, extra func(d *drawnPair)) *drawnPair {
	d := &drawnPair{rows: NewSet[int](), cells: NewSignal(ColumnRange{}), layout: NewSignalFunc(TableLayout{}, TableLayout.Equal)}
	list := drawnTestColumns(cols, frozen)
	d.tt = NewTester(func() {
		root := Column().Style(style.Width(style.Fill), style.Height(style.Fill))
		if rtl {
			root.Direction(RightToLeft)
		}
		root.Children(func() {
			if drawn {
				d.tb = DrawnTable(ints(rows), self, list).Cells([]style.Attr{drawnCellLook, drawnHeadLook}, func() func(int, int) TableCell {
					return func(row, col int) TableCell {
						c := TableCell{Text: drawnTestText(row, col)}
						if col == 0 {
							c.Style = 1
						}
						return c
					}
				}).CellLines(drawnLine)
			} else {
				d.tb = Table(ints(rows), self, list, func(row, col int) {
					end := style.Right(0)
					if rtl {
						end = style.Left(0)
					}
					Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), end, style.Width(1), style.Background(drawnLine))
					look := drawnCellLook
					if col == 0 {
						look = drawnHeadLook
					}
					Text(drawnTestText(row, col)).Style(look, style.SingleLine(true), style.MinWidth(0)).TooltipTruncated()
				}).VirtualColumns()
				d.tb.Rows.RowStyle(style.Of(style.BorderWidth(0, 0, 1, 0), style.BorderColor(drawnLine)))
			}
			d.tb.RowHeight(26)
			d.tb.Columns(d.layout).SelectMany(d.rows).CellSelect(d.cells).
				CellsStyle(CellsStyle{Cell: drawnSelected, CellText: style.Palette.Text, Row: style.Hex("#f4f4f4")}).
				OnActivate(func(row int) { d.opened = append(d.opened, row) }).
				CellMenu(func(m *Menu, row, col int) {
					d.menus = append(d.menus, fmt.Sprintf("r%dc%d", row, col))
					m.Item("Copy")
				}).Style(style.Grow(1), style.MinHeight(0))
			if extra != nil {
				extra(d)
			}
		})
	}, 640, 400)
	d.tt.Frame()
	return d
}

func (d *drawnPair) state() string {
	keys := d.rows.PeekKeys()
	slices.Sort(keys)
	first, last := d.tb.Rows.Visible()
	off, _, _ := d.tb.Rows.v.bar()
	cur, anchor, ok := d.tb.Rows.Cursor()
	return fmt.Sprintf("rows %v cells %+v view %d-%d at %.2f,%.2f cursor %d %d %v focus %v menus %v opened %v layout %v",
		keys, d.cells.Peek(), first, last, off, d.tb.Rows.ScrollX(), cur, anchor, ok, d.tb.Rows.Focused(), d.menus, d.opened, d.layout.Peek())
}

// differ returns how many pixels of a and b differ by more than a hair,
// and the first.
func differ(a, b *image.RGBA) (n int, at image.Point) {
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			i, j := a.PixOffset(x, y), b.PixOffset(x, y)
			for k := range 3 {
				if d := int(a.Pix[i+k]) - int(b.Pix[j+k]); d > 3 || d < -3 {
					if n == 0 {
						at = image.Pt(x, y)
					}
					n++
					break
				}
			}
		}
	}
	return n, at
}

// A DrawnTable does what a Table of the same cells does, whatever the
// user does with it, and shows the same.
func TestDrawnTableIsLikeTable(t *testing.T) {
	for _, c := range []struct {
		name        string
		frozen, rtl bool
		scale       float32
	}{{"plain", false, false, 1}, {"frozen", true, false, 1}, {"scaled", true, false, 1.5}, {"rtl", true, true, 1}} {
		t.Run(c.name, func(t *testing.T) {
			old, drawn := newDrawnPair(false, 300, 24, c.frozen, c.rtl, nil), newDrawnPair(true, 300, 24, c.frozen, c.rtl, nil)
			defer old.tt.Close()
			defer drawn.tt.Close()
			rnd := rand.New(rand.NewPCG(7, 11))
			sideways := false
			both := func(what string, fn func(tt *Tester)) {
				t.Helper()
				for _, d := range []*drawnPair{old, drawn} {
					fn(d.tt)
					d.tt.Frame()
				}
				if a, b := old.state(), drawn.state(); a != b {
					t.Fatalf("after %s\n  table %s\n  drawn %s", what, a, b)
				}
				sideways = sideways || old.tb.Rows.ScrollX() != 0
				if c.scale != 1 && sideways {
					// Between pixels, a text's part of one is where it was
					// first painted.
					return
				}
				if n, at := differ(old.tt.Image(), drawn.tt.Image()); n > 0 {
					t.Fatalf("after %s: %d pixels differ, the first at %v", what, n, at)
				}
			}
			both("the first frame", func(tt *Tester) { tt.SetScale(c.scale) })
			keys := []Key{KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome, KeyEnd, KeyPageUp, KeyPageDown, KeyEnter}
			for i := range 260 {
				p := Point{rnd.Float32() * 620, 34 + rnd.Float32()*350}
				q := Point{rnd.Float32() * 640, rnd.Float32() * 400}
				mods := []Modifiers{0, 0, Shift, Cmd}[rnd.IntN(4)]
				name := fmt.Sprintf("step %d ", i)
				switch rnd.IntN(8) {
				case 0, 1:
					both(name+fmt.Sprint("click ", p, mods), func(tt *Tester) { tt.HoldModifiers(mods); tt.ClickAt(p); tt.HoldModifiers(0) })
				case 2, 3:
					k := keys[rnd.IntN(len(keys))]
					if mods == Cmd {
						mods = 0
					}
					both(name+fmt.Sprint("key ", k, mods), func(tt *Tester) { tt.Key(mods, k) })
				case 4:
					both(name+fmt.Sprint("drag ", p, q), func(tt *Tester) { tt.Drag(p, q) })
				case 5:
					dx, dy := rnd.Float32()*300-150, rnd.Float32()*900-450
					both(name+fmt.Sprint("scroll ", dx, dy), func(tt *Tester) { tt.Scroll(p, dx, dy) })
				case 6:
					// The line under a row is in none of a Table's cells,
					// which open the menus.
					off, _, _ := old.tb.Rows.v.bar()
					if under := math.Mod(off+float64(p.Y-33), 26); under > 24 {
						p.Y -= 2
					}
					both(name+fmt.Sprint("menu ", p), func(tt *Tester) { tt.RightClickAt(p); tt.CloseMenu() })
				case 7:
					both(name+fmt.Sprint("double click ", p), func(tt *Tester) {
						for n := 1; n <= 2; n++ {
							tt.PressButton(p, 0, n)
							tt.ReleaseButton(p, 0)
						}
					})
				}
			}
			both("select all", func(tt *Tester) { tt.ClickAt(Point{200, 200}); tt.Key(Cmd, KeyA) })
			both("the menu key", func(tt *Tester) { tt.Key(0, KeyContextMenu); tt.CloseMenu() })
			both("a column widened", func(tt *Tester) {
				for _, d := range []*drawnPair{old, drawn} {
					if d.tt == tt {
						d.layout.Set(TableLayout{Widths: map[string]float32{"C1": 130}, Order: []string{"C3", "C1"}})
					}
				}
			})
		})
	}
}

// A double click on the edge of a header fits the column to its cells.
func TestDrawnTableFitsColumn(t *testing.T) {
	old, drawn := newDrawnPair(false, 40, 8, false, false, nil), newDrawnPair(true, 40, 8, false, false, nil)
	for _, d := range []*drawnPair{old, drawn} {
		b := d.tb.heads[2].LayoutBounds()
		p := Point{b.X + b.W - 3, b.Y + b.H/2}
		d.tt.PressButton(p, 0, 1)
		d.tt.ReleaseButton(p, 0)
		d.tt.PressButton(p, 0, 2)
		d.tt.ReleaseButton(p, 0)
		d.tt.Frame()
	}
	a, b := old.layout.Peek().Widths["C2"], drawn.layout.Peek().Widths["C2"]
	if a < 150 || abs32(a-b) > 0.5 {
		t.Fatalf("fitted to %v, the table to %v", b, a)
	}
}

// The tip of a text cut shows by its cell, and none by one that fits.
func TestDrawnTableTip(t *testing.T) {
	d := newDrawnPair(true, 40, 8, false, false, nil)
	tip := func(row, col int) bool {
		c, ok := d.tt.TableCell(row, col)
		if !ok {
			t.Fatalf("no cell %d %d", row, col)
		}
		d.tt.MoveTo(Point{1, 1})
		d.tt.Advance(2 * tooltipDelay)
		d.tt.MoveTo(c.Bounds.Center())
		d.tt.Advance(2 * tooltipDelay)
		return len(d.tt.e.layers) > 0 && d.tt.e.tips.(*tipState).shown != 0
	}
	if c, _ := d.tt.TableCell(3, 2); !c.Cut {
		t.Fatal("the long text is not cut")
	}
	if !tip(3, 2) {
		t.Error("no tip by a text cut")
	}
	if got := d.tt.e.tips.(*tipState).text.Peek(); got != drawnTestText(3, 2) {
		t.Errorf("the tip says %q", got)
	}
	if tip(2, 2) {
		t.Error("a tip by a text that fits")
	}
	if !tip(3, 2) {
		t.Error("no tip coming back")
	}
	// It goes as the rows scroll under it, and what made it with its row.
	d.tt.Scroll(Point{200, 200}, 0, 500)
	d.tt.Advance(2 * tooltipDelay)
	if n := len(d.tb.t.strips); n > 1 {
		t.Errorf("%d strips stay", n)
	}
}

// What CellOver shows follows its cell as the table scrolls, stays out of
// the pinned columns, and goes as at says.
func TestDrawnTableCellOver(t *testing.T) {
	at := NewSignal(2)
	pressed := 0
	d := newDrawnPair(true, 200, 24, true, false, func(d *drawnPair) {
		d.tb.CellOver(func() (int, int, bool) { return at.Get(), 4, at.Get() >= 0 }, func(row, col int) {
			ButtonBase().Label(fmt.Sprintf("over %d %d", row, col)).Style(style.Position(style.Absolute), style.Right(4), style.Top(4), style.Width(16), style.Height(16)).
				OnClick(func() { pressed++ })
		})
	})
	d.tt.Frame()
	check := func(what string) {
		t.Helper()
		c, ok := d.tt.TableCell(2, 4)
		b, found := d.tt.Find("over 2 4")
		if !ok || !found || abs32(b.X+b.W+4-c.Bounds.X-c.Bounds.W) > 0.6 || abs32(b.Y-4-c.Bounds.Y) > 0.6 {
			t.Fatalf("%s: over at %v %v, its cell at %v %v", what, b, found, c.Bounds, ok)
		}
	}
	check("at first")
	if err := d.tt.Click("over 2 4"); err != nil || pressed != 1 {
		t.Fatalf("the button over a cell: %v, pressed %d", err, pressed)
	}
	d.tt.Scroll(Point{300, 200}, 60, 30)
	d.tt.Frame()
	check("scrolled")
	// Under the pinned columns, it takes no click.
	d.tt.Scroll(Point{300, 200}, 120, 0)
	d.tt.Frame()
	if b, _ := d.tt.Find("over 2 4"); b.X+b.W > d.tb.t.frozenW {
		t.Fatalf("not scrolled under the pinned columns: %v", b)
	}
	d.tt.Click("over 2 4")
	if pressed != 1 {
		t.Error("clicked through the pinned columns")
	}
	d.tb.Rows.Focus() // its row stays made while it has the focus
	d.tt.Scroll(Point{300, 200}, -500, 3000)
	d.tt.Frame()
	if _, ok := d.tt.Find("over 2 4"); ok {
		t.Error("it stays with its row out of view")
	}
	d.tt.Scroll(Point{300, 200}, 0, -5000)
	d.tt.Frame()
	check("back")
	at.Set(-1)
	d.tt.Frame()
	if _, ok := d.tt.Find("over 2 4"); ok {
		t.Error("it stays as at returns none")
	}
}

// Assistive technology reads the cells in view, their place, their
// header and whether they are chosen, and scrolls to them.
func TestDrawnTableAccess(t *testing.T) {
	d := newDrawnPair(true, 200, 24, true, false, nil)
	d.tt.UseScreenReader()
	c, _ := d.tt.TableCell(3, 1)
	d.tt.ClickAt(c.Bounds.Center())
	all := d.tt.AccessAll()
	var cells, headers, rows, selected int
	byID := map[uint64]AccessInfo{}
	for _, a := range all {
		if _, dup := byID[a.ID]; dup {
			t.Fatalf("two nodes of the ID %x", a.ID)
		}
		byID[a.ID] = a
	}
	for _, a := range all {
		switch a.Role {
		case RoleRow:
			rows++
		case RoleRowHeader:
			headers++
			if a.ColumnIndex != 1 || byID[a.ParentID].Role != RoleRow {
				t.Errorf("row header %q: column %d of a %v", a.Name, a.ColumnIndex, byID[a.ParentID].Role)
			}
		case RoleCell:
			cells++
			if a.Selected {
				selected++
				if a.Name != "r3c1" || a.ColumnIndex != 2 || !byID[a.ParentID].Selected {
					t.Errorf("chosen: %q column %d, its row %v", a.Name, a.ColumnIndex, byID[a.ParentID].Selected)
				}
				if a.Bounds != c.Bounds {
					t.Errorf("at %v, drawn at %v", a.Bounds, c.Bounds)
				}
			}
		}
	}
	if selected != 1 || headers < 10 || cells < 40 || cells > 40*10 || rows > 24 {
		t.Fatalf("%d rows, %d row headers, %d cells, %d chosen", rows, headers, cells, selected)
	}
	// Its last row and column in view are cut: scrolled to, whole.
	last := d.tt.TableCells()
	at := last[len(last)-1]
	var id uint64
	for _, a := range all {
		if a.Name == at.Text && a.Role == RoleCell {
			id = a.ID
		}
	}
	d.tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: id, Action: platform.AccessScrollIntoView})
	d.tt.Frame()
	now, ok := d.tt.TableCell(at.Row, at.Column)
	if !ok || now.Visible.W < now.Bounds.W-0.6 || now.Visible.H < now.Bounds.H-0.6 {
		t.Errorf("scrolled to, %v of %v shows", now.Visible, now.Bounds)
	}
	if name := byID[byID[id].ParentID].Name; !strings.Contains(name, at.Text) {
		t.Errorf("its row is named %q", name)
	}
}

// Assistive technology reads a DrawnTable as it does a Table: the same
// rows, headers and cells at the same places, chosen alike.
func TestDrawnTableReadsLikeTable(t *testing.T) {
	var said [2][]string
	for i, drawn := range []bool{true, false} {
		d := newDrawnPair(drawn, 200, 24, true, false, nil)
		d.tt.UseScreenReader()
		d.tt.ClickAt(Point{220, 100})
		d.tt.Key(Shift, KeyRight)
		d.tt.Key(Shift, KeyDown)
		d.tb.Rows.ScrollBy(65)
		d.tt.Frame()
		all := d.tt.AccessAll()
		texts := map[uint64]string{} // a cell of elements holds its text as a node
		for _, a := range all {
			if a.Role == RoleText {
				texts[a.ParentID] = a.Name
			}
		}
		for _, a := range all {
			switch a.Role {
			case RoleRow, RoleRowHeader, RoleCell, RoleColumnHeader:
			default:
				if !a.Role.Tabular() {
					continue
				}
			}
			if a.Offscreen || a.Bounds.Empty() {
				continue // which are made out of view is the table's own
			}
			b := a.Bounds
			name := a.Name
			if name == "" {
				name = texts[a.ID]
			}
			if a.Role == RoleRow || b.H < 25 && a.Role != RoleColumnHeader {
				name = "" // of the cells made, or of a text the view hides
			}
			said[i] = append(said[i], fmt.Sprintf("%v %q row %d of %d column %d of %d selected %v %v focused %v at %.0f,%.0f %.0f×%.0f", a.Role, name,
				a.RowIndex, a.RowCount, a.ColumnIndex, a.ColumnCount, a.Selected, a.Selectable, a.Focused, b.X, b.Y, b.W, b.H))
		}
	}
	if len(said[0]) < 60 || !slices.Equal(said[0], said[1]) {
		t.Errorf("%d and %d read", len(said[0]), len(said[1]))
		for i := range min(len(said[0]), len(said[1])) {
			if said[0][i] != said[1][i] {
				t.Fatalf("drawn:    %s\nelements: %s", said[0][i], said[1][i])
			}
		}
	}
}

// The headers are made as their columns come into view, with what
// HeaderCell adds, and stay.
func TestDrawnTableHeaders(t *testing.T) {
	var made []int
	d := newDrawnPair(true, 40, 60, true, false, func(d *drawnPair) {
		d.tb.HeaderCell(func(cell Element, col int) { made = append(made, col); Text(fmt.Sprintf("note %d", col)) })
	})
	d.tt.Frame()
	if len(made) > 12 || !slices.Contains(made, 0) || !slices.Contains(made, 7) || slices.Contains(made, 40) {
		t.Fatalf("made at first: %v", made)
	}
	d.tb.ScrollToColumn(40)
	d.tt.Frame()
	b, ok := d.tt.Find("note 40")
	x, w, _ := d.tb.ColumnBounds(40)
	if !ok || b.X < x || b.X+b.W > x+w || slices.Contains(made, 25) {
		t.Fatalf("the header of column 40 at %v, its cells from %v, %v wide, made %v", b, x, w, made)
	}
	n := len(made)
	d.tb.ScrollToColumn(1)
	d.tb.ScrollToColumn(3)
	d.tt.Frame()
	d.tb.ScrollToColumn(40)
	d.tt.Frame()
	if len(made) != n {
		t.Errorf("made again: %v", made)
	}
	// In the order of the columns, for Tab.
	last := float32(-1e9)
	for _, a := range d.tt.AccessAll() {
		if a.Role == RoleColumnHeader && a.ColumnIndex > 3 {
			if a.UnclippedBounds.X <= last {
				t.Fatalf("%q out of order", a.Name)
			}
			last = a.UnclippedBounds.X
		}
	}
}

// RowBounds tells where the rows are as they are painted, scrolled in the
// same frame, in view or not, and so what DrawOver paints keeps to them.
func TestTableRowBounds(t *testing.T) {
	for _, drawn := range []bool{true, false} {
		for _, scale := range []float32{1, 1.5} {
			var painted, shown float32
			d := newDrawnPair(drawn, 200, 6, false, false, func(d *drawnPair) {
				d.tb.Rows.DrawOver(func(p *Painter, r Rect) {
					y, _, _ := d.tb.RowBounds(5)
					painted = r.Y + y - d.tb.Rows.LayoutBounds().Y
					shown = float32(d.tb.Rows.v.top(5) - d.tb.Rows.v.top(d.tb.Rows.v.anchor) - d.tb.Rows.v.off)
				})
			})
			d.tt.SetScale(scale)
			d.tt.Frame()
			list := d.tb.Rows.LayoutBounds()
			for _, dy := range []float32{0, 20, 17, 26, -12} {
				d.tt.Scroll(Point{300, 200}, 0, dy)
				d.tt.Frame()
				if abs32(painted-list.Y-shown) > 0.51/scale {
					t.Errorf("drawn %v at %v, scrolled by %v: painted over row 5 at %v, which is at %v", drawn, scale, dy, painted, list.Y+shown)
				}
				y, h, laid := d.tb.RowBounds(5)
				at, ok := d.tt.Find(drawnTestText(5, 1))
				if c, found := d.tt.TableCell(5, 1); found {
					at, ok = c.Bounds, true
				}
				if mid := at.Center().Y; !ok || !laid || abs32(y+h/2-mid) > 1.1 || h != 26 {
					t.Errorf("drawn %v at %v, scrolled by %v: row 5 at %v %v %v, its cell at %v", drawn, scale, dy, y, h, laid, at)
				}
			}
			top, _, _ := d.tb.RowBounds(5)
			if far, _, ok := d.tb.RowBounds(150); !ok || abs32(far-top-145*26) > 0.01 {
				t.Errorf("drawn %v: row 150, out of view, at %v %v, row 5 at %v", drawn, far, ok, top)
			}
			if _, _, ok := d.tb.RowBounds(200); ok {
				t.Error("bounds of a row there is not")
			}
		}
	}
}

// What CellOver showed goes from the window as at returns none or another
// row, with nothing else to paint the row again.
func TestDrawnTableCellOverGoes(t *testing.T) {
	for _, col := range []int{2, 4} { // pinned, and scrolling
		testCellOverGoes(t, col)
	}
}

func testCellOverGoes(t *testing.T, col int) {
	t.Helper()
	at, red := NewSignal(2), style.Hex("#ff0000")
	d := newDrawnPair(true, 40, 6, true, false, func(d *drawnPair) {
		d.tb.CellOver(func() (int, int, bool) { return at.Get(), col, at.Get() >= 0 }, func(row, col int) {
			Box().Style(style.Position(style.Absolute), style.Right(4), style.Top(4), style.Width(16), style.Height(16), style.Background(red))
		})
	})
	d.tt.Frame()
	shows := func(row int) bool {
		c, _ := d.tt.TableCell(row, col)
		p := d.tt.Image().RGBAAt(int(c.Bounds.X+c.Bounds.W-12), int(c.Bounds.Y+12))
		return p.R == 255 && p.G == 0
	}
	if !shows(2) {
		t.Fatal("nothing over the cell")
	}
	at.Set(5)
	d.tt.Frame()
	if shows(2) || !shows(5) {
		t.Errorf("column %d, moved to row 5: over row 2 %v, over row 5 %v", col, shows(2), shows(5))
	}
	at.Set(-1)
	d.tt.Frame()
	if shows(5) {
		t.Errorf("column %d: painted still as at returns none", col)
	}
}
