package ui

import (
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TableCell is what a cell of a DrawnTable shows: a line of text over a
// background, both drawn by the table.
type TableCell struct {
	// Text is the cell's text, on one line, cut with "…" where the column
	// is narrower.
	Text string
	// Style is the index of the text's style among those given to Cells.
	Style int
	// Color is the text's color, the style's when unset, or in the block
	// of cells chosen that of CellsStyle.
	Color style.Color
	// Background fills the cell, over the color of a chosen one.
	Background style.Color
	// Covers says Background covers the line beside the cell (CellLines)
	// too.
	Covers bool
	// Mark fills the box of the text, as a search marks what it found.
	Mark style.Color
	// Room is kept free at the end of the cell, for what CellOver shows
	// there not to cover the end of a text that the column fits. One it
	// cuts stays as it is.
	Room float32
}

// drawnTable is what a DrawnTable draws its cells by.
type drawnTable[T any, K comparable] struct {
	rowHover style.Color
	// cell returns what the cell of an item and a column shows, as the
	// function given to Cells last returned it.
	cell func(item T, col int) TableCell
	// probes are hidden texts of the styles given to Cells, which resolve
	// them as those of any text, and looks what they resolved to.
	probes []nodeID
	looks  []drawnLook
	lines  style.Color
	// at returns the cell with something over it (CellOver), over makes
	// it, and on is the cell it is over.
	over func(item T, col int)
	on   drawnAt[K]
	// tip is the cell cut the pointer is on, whose text its tip shows.
	tip     drawnAt[K]
	tipText string
	// menuCol is the column whose menu opens.
	menuCol  int
	watching bool
}

// drawnAt is a cell, ok unless it is none.
type drawnAt[K comparable] struct {
	key K
	col int
	ok  bool
}

type drawnLook struct {
	params text.Params
	ts     textStyle
}

// cellPad is the padding at the sides of a table's cells.
const cellPad = 10

// drawnCells is a list drawing the cells of its rows, as assistive
// technology and a Tester reach them.
type drawnCells interface {
	// eachDrawn calls fn with the cells in view, row by row, until it
	// returns false.
	eachDrawn(fn func(c drawnCell) bool)
	// cellAction does what assistive technology asks of the cell of
	// column j of the row of node row.
	cellAction(row nodeID, j int, action platform.AccessActionKind)
}

// drawnCell is a cell a DrawnTable draws.
type drawnCell struct {
	cell     TableCell
	row, col int
	// box is the cell's box and text that of its text, in the content's
	// DIPs, as laid out, and shown the part of box in view.
	box, text, shown Rect
	cut, selected    bool
}

// DrawnTable returns a table as Table does, but one that draws the cells
// itself rather than making elements of them: each a line of text over a
// background, as Cells says. Only the rows and columns in view are drawn,
// so that scrolling a table of many narrow columns costs what the text in
// view does. Rows have one height (RowHeight). What a cell holds beyond
// its text goes over it with CellOver; the tip of a text cut, CellMenu,
// CellSelect, and what assistive technology reads of the cells are as a
// Table's. It has no section headers (Header) and no editors in its cells.
//
//	ui.DrawnTable(rows, Row.Key, cols).Cells([]s.Attr{plain, italic}, func() func(Row, int) ui.TableCell {
//		q := query.Get()
//		return func(r Row, col int) ui.TableCell {
//			c := ui.TableCell{Text: r.Cells[col]}
//			if q != "" && strings.Contains(c.Text, q) {
//				c.Mark = found
//			}
//			return c
//		}
//	})
func DrawnTable[T any, K comparable, V ListValue[T]](items V, key func(T) K, columns []TableColumn) *TableElement[T, K] {
	return newTable(items, key, columns, nil)
}

// RowHoverColor gives an unselected row of a DrawnTable a hover background.
func (tb *TableElement[T, K]) RowHoverColor(color style.Color) *TableElement[T, K] {
	tb.mustDraw("RowHoverColor").rowHover = color
	tb.t.e.x(tb.Rows.id).drawMemo = &drawMemo{}
	return tb
}

// hoverTint returns bg changed as much as hover differs from the window's
// background: a striped row under the pointer stands out as a plain one.
func hoverTint(t *Theme, bg, hover style.Color) style.Color {
	bg, hover = t.Resolve(bg), t.Resolve(hover)
	page := t.Resolve(t.Background)
	by := func(c, to, from uint8) uint8 { return uint8(min(max(int(c)+int(to)-int(from), 0), 255)) }
	return style.RGBA(by(bg.R, hover.R, page.R), by(bg.G, hover.G, page.G), by(bg.B, hover.B, page.B), float32(bg.A)/255)
}

// startDrawn makes the table one that draws its cells.
func (tb *TableElement[T, K]) startDrawn() {
	e := tb.t.e
	rows := tb.Rows
	d := &drawnTable[T, K]{}
	tb.drawn = d
	rows.ownLook = true // the choice is drawn with the cells
	tb.t.virtCols = true
	tb.t.drawnWidth = tb.drawnWidth
	x := e.x(rows.id)
	x.draw = tb.drawCells
	x.onMove = tb.hoverCell
	st := e.more()
	if st.drawn == nil {
		st.drawn = map[nodeID]drawnCells{}
	}
	id := rows.id
	st.drawn[id] = tb
	reactive.OnCleanup(func() {
		if st.drawn[id] == drawnCells(tb) {
			delete(st.drawn, id)
		}
	})
}

// Cells says what the cells of a DrawnTable show: look runs now and as
// the signals it reads change, and returns the function giving each cell,
// which runs as the table draws, for the cells in view alone, and follows
// nothing it reads. styles are the styles of the cells' texts
// (TableCell.Style): their font, size, weight, slant and color; a signal
// one follows is to be read by look too, for the cells to be drawn again.
func (tb *TableElement[T, K]) Cells(styles []style.Attr, look func() func(item T, col int) TableCell) *TableElement[T, K] {
	d := tb.mustDraw("Cells")
	c := tb.c
	e := c.e
	if len(styles) == 0 {
		styles = []style.Attr{style.Of()}
	}
	c.in(tb.id, 0, func() {
		for _, st := range styles {
			probe := Text("").Style(st)
			d.probes = append(d.probes, probe.id)
			tb.t.setHidden(probe.id, true)
		}
	})
	d.looks = make([]drawnLook, len(d.probes))
	Effect(func() {
		d.cell = look()
		if tb.Rows.Valid() {
			e.mark(tb.Rows.id, dirtyPaint|dirtyAccess)
		}
	})
	return tb
}

// CellLines parts the rows and the columns of a DrawnTable with lines of
// the color c, a DIP wide, at the bottom of the rows and the end of the
// cells.
func (tb *TableElement[T, K]) CellLines(c style.Color) *TableElement[T, K] {
	tb.mustDraw("CellLines").lines = c
	return tb
}

// CellOver shows what fn makes over a cell of a DrawnTable: that of the
// item keyed key and column col while at returns one, following the
// signals at reads. What fn makes goes in the cell's box, clipped to it,
// and scrolls with it.
func (tb *TableElement[T, K]) CellOver(at func() (key K, col int, ok bool), fn func(item T, col int)) *TableElement[T, K] {
	d := tb.mustDraw("CellOver")
	d.over = fn
	Watch(func() drawnAt[K] {
		k, j, ok := at()
		if !ok || j < 0 || j >= len(tb.t.cols) {
			return drawnAt[K]{}
		}
		return drawnAt[K]{k, j, true}
	}, func(on, was drawnAt[K]) {
		d.on = on
		tb.placeOver(was, on)
	})
	return tb
}

// CellCut reports whether the text of a DrawnTable's cell in column col
// is cut, in the style of index st, following the columns' widths.
func (tb *TableElement[T, K]) CellCut(s string, st, col int) bool {
	t := tb.t
	t.verSig.Get()
	w, ok := t.width(col)
	if !ok {
		if t.head.rowW == 0 {
			return false
		}
		w = t.geom(t.head.rowW).w[t.pos[col]]
	}
	tb.resolveLooks()
	return tb.layCell(TableCell{Text: s, Style: st}, w-2*cellPad).Truncated
}

func (tb *TableElement[T, K]) mustDraw(name string) *drawnTable[T, K] {
	if tb.drawn == nil {
		panic("ui: " + name + " is a DrawnTable's: a Table's cell function makes its cells")
	}
	return tb.drawn
}

// ScrollToColumn scrolls the table sideways as little as shows column
// col, beside the columns pinned.
func (tb *TableElement[T, K]) ScrollToColumn(col int) {
	if col < 0 || col >= len(tb.t.cols) || !tb.Rows.Valid() {
		return
	}
	tb.t.order()
	tb.revealColumn(col)
}

// ColumnBounds returns where column col is across the rows, in the
// window's DIPs as laid out, whether or not it is in view: its left and
// its width; false before the table is laid out.
func (tb *TableElement[T, K]) ColumnBounds(col int) (x, w float32, ok bool) {
	t := tb.t
	if col < 0 || col >= len(t.cols) || !tb.Rows.Valid() || tb.Rows.v.w == 0 {
		return 0, 0, false
	}
	box := tb.cellBox(col)
	return t.e.absRect(tb.Rows.id).X + box.X, box.W, true
}

// RowBounds returns where row i is down the window, in DIPs, as the rows
// are laid out now, whether or not it is in view: its top and its height;
// false before the table is laid out. What DrawOver paints beside rows
// goes by it, and scrolls with them: a ScrollState tells where the last
// frame showed them.
func (tb *TableElement[T, K]) RowBounds(i int) (y, h float32, ok bool) {
	if i < 0 || i >= tb.Rows.v.n || !tb.Rows.Valid() || !tb.Rows.v.laid || len(tb.Rows.v.order) == 0 {
		return 0, 0, false
	}
	v, e := tb.Rows.v, tb.t.e
	near := v.order[0]
	for _, r := range v.order {
		if r.i == i {
			near = r
			break
		}
	}
	y = e.absRect(v.id).Y + float32(v.top(i)-v.top(near.i))
	if tb.drawn == nil {
		return y + near.at, float32(v.height(i)), true
	}
	return tb.rowTop(e.scale, y, near), float32(v.height(i)), true
}

// cellBox returns where column j is across the list's box.
func (tb *TableElement[T, K]) cellBox(j int) Rect {
	t := tb.t
	v := tb.Rows.v
	g := t.geom(v.rowWidth())
	k := t.pos[j]
	x := g.x[k]
	if k >= t.frozenN && v.side != nil {
		x -= v.side.offset(v.w, t.e.scale)
	}
	l, _, _, _ := t.e.style(v.id).edges()
	if t.e.rtlAt(v.id) {
		x = v.w - x - g.w[k]
	}
	return Rect{X: l + x, W: g.w[k]}
}

// resolveLooks resolves the styles of the texts as they are now.
func (tb *TableElement[T, K]) resolveLooks() {
	d, e := tb.drawn, tb.t.e
	for i, id := range d.probes {
		p, ts := e.textParams(id, inf)
		// A cell is a line, cut at its width.
		p.MaxLines, p.NoWrap, p.Align = 1, false, text.Left
		d.looks[i] = drawnLook{p, ts}
	}
}

// layCell lays out the text of c in a width of w.
func (tb *TableElement[T, K]) layCell(c TableCell, w float32) *text.Layout {
	p := tb.drawn.looks[c.Style].params
	p.Text, p.Width = c.Text, max(w, 0.01)
	return tb.t.e.text.Layout(p)
}

// columnsInView returns the places of the columns that scroll in view.
func (tb *TableElement[T, K]) columnsInView() (g *tableGeom, lo, hi int) {
	t := tb.t
	v := tb.Rows.v
	g = t.geom(v.rowWidth())
	n := len(t.ord)
	sx := float32(0)
	if v.side != nil {
		sx = v.side.offset(v.w, t.e.scale)
	}
	x0, x1 := sx+t.frozenW, sx+v.w
	lo = t.frozenN + sort.Search(n-t.frozenN, func(i int) bool { k := t.frozenN + i; return g.x[k]+g.w[k] > x0 })
	hi = max(t.frozenN+sort.Search(n-t.frozenN, func(i int) bool { return g.x[t.frozenN+i] >= x1 }), lo)
	return g, lo, hi
}

// cellsState is what the cells show of the choice, as they are drawn.
type cellsState struct {
	focus  bool
	cells  ColumnRange
	lo, hi int
	cur    int
	inCell nodeID
}

func (tb *TableElement[T, K]) cellsNow() cellsState {
	st := cellsState{focus: tb.Rows.focus.Peek(), hi: -1, cur: -1}
	if tb.cells != nil {
		st.cells = tb.cells.Peek()
		st.lo, st.hi = tb.block(st.cells)
		st.cur = tb.colIndex(st.cells.Cursor)
	}
	return st
}

// rowChosen reports whether the row keyed k is chosen, now.
func (tb *TableElement[T, K]) rowChosen(k K) bool {
	ch := tb.Rows.ch
	switch {
	case ch.set != nil:
		return ch.set.PeekHas(k)
	case ch.sel != nil:
		return ch.sel.Peek() == k
	}
	return false
}

// cellOn reports whether the cell of column j of a row chosen is.
func (tb *TableElement[T, K]) cellOn(st *cellsState, j int) bool {
	if tb.cells == nil {
		return true
	}
	if tb.t.cols[j].RowHeader {
		return st.cells.All
	}
	k := tb.t.pos[j]
	return k >= st.lo && k <= st.hi
}

// drawCells draws the rows in view in box, the list's.
func (tb *TableElement[T, K]) drawCells(p *Painter, box Rect) {
	if tb.drawn.rowHover.IsSet() {
		// The row under the pointer is drawn over its cells: it follows
		// what changed in them.
		for _, r := range tb.Rows.v.order {
			if n := tb.t.e.n(r.node); n.state&stateHover != 0 {
				n.dirty |= dirtyRedraw
			}
		}
	}
	tb.drawRows(p, box, nil)
}

// drawRows draws all visible rows, or just the hovered row over its cached
// drawing. Hover never invalidates the scrolling surface's drawing.
func (tb *TableElement[T, K]) drawRows(p *Painter, box Rect, hover *vrow[T, K]) {
	d, t := tb.drawn, tb.t
	e, v := t.e, tb.Rows.v
	if d.cell == nil || len(v.order) == 0 || v.w <= 0 {
		return
	}
	tb.resolveLooks()
	l, top, _, _ := e.style(v.id).edges()
	view := Rect{box.X + l, box.Y + top, v.w, v.h + e.ext[v.id].under}
	rtl := e.rtlAt(v.id)
	st := tb.cellsNow()
	rows := tb.rowsInView(view.H)
	if hover != nil {
		y := tb.rowTop(p.scale, box.Y, hover)
		p.pushClip(view.Intersect(Rect{view.X, y, view.W, v.fixed}), 0)
		defer p.popClip()
		rows = []*vrow[T, K]{hover}
	}
	g, lo, hi := tb.columnsInView()
	order := t.ord

	p.pushClip(view, 0)
	for _, r := range rows {
		var bg style.Color
		switch {
		case hover != nil:
			bg = d.rowHover
		case tb.rowChosen(r.key):
			bg = tb.look.Row
			if tb.cells == nil {
				bg, _ = tb.rowLook(st.focus)
			}
		case r.i%2 == 1:
			bg = tb.look.Stripe
		}
		if bg.IsSet() {
			p.Fill(Rect{view.X, tb.rowTop(p.scale, box.Y, r), view.W, v.fixed}, bg, 0)
		}
	}
	pinned := min(t.frozenW, view.W)
	area := Rect{view.X + pinned, view.Y, view.W - pinned, view.H}
	fixed := Rect{view.X, view.Y, pinned, view.H}
	if rtl {
		area.X, fixed.X = view.X, view.X+view.W-pinned
	}
	sx := float32(0)
	if v.side != nil {
		sx = v.side.offset(v.w, e.scale)
	}
	part := func(clip Rect, lo, hi int, sx float32) {
		if lo >= hi || clip.W <= 0 {
			return
		}
		p.pushClip(clip, 0)
		for k := lo; k < hi; k++ {
			x := g.x[k] - sx
			if rtl {
				x = view.W - x - g.w[k]
			}
			tb.drawColumn(p, &st, rows, order[k], view.X+x, g.w[k], box.Y, rtl, hover != nil)
		}
		p.popClip()
	}
	part(area, lo, hi, sx)
	part(fixed, 0, t.frozenN, 0)
	if d.lines.IsSet() {
		for _, r := range rows {
			w := thinPixels(p.scale) / p.scale
			p.Fill(Rect{view.X, tb.rowTop(p.scale, box.Y, r) + v.fixed - w, view.W, w}, d.lines, 0)
		}
	}
	p.popClip()
}

// rowsInView returns the rows placed that show in a view h high, in order.
func (tb *TableElement[T, K]) rowsInView(h float32) []*vrow[T, K] {
	v := tb.Rows.v
	_, top, _, _ := v.e.style(v.id).edges()
	rows := v.order
	for len(rows) > 0 && rows[0].at+v.fixed <= top {
		rows = rows[1:]
	}
	for len(rows) > 0 && rows[len(rows)-1].at >= top+h {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// rowTop returns where row r is drawn, in a list whose top is y: whole
// pixels from where it is with the rows not scrolled, for its text to keep
// its place between its lines as they scroll.
func (tb *TableElement[T, K]) rowTop(scale, y float32, r *vrow[T, K]) float32 {
	v := tb.Rows.v
	_, top, _, _ := v.e.style(v.id).edges()
	at, s := v.top(r.i), float64(scale)
	return y + top + float32(at-math.Floor((at-float64(r.at-top))*s+0.5)/s)
}

// cellHeight is the height of a cell: its row's, less the line under it.
func (tb *TableElement[T, K]) cellHeight() float32 {
	if tb.drawn.lines.IsSet() {
		return tb.Rows.v.fixed - thinPixels(tb.t.e.scale)/tb.t.e.scale
	}
	return tb.Rows.v.fixed
}

// rowLook returns the background and the text color of a row chosen in a
// table that does not choose cells.
func (tb *TableElement[T, K]) rowLook(focus bool) (bg, fg style.Color) {
	l := tb.Rows
	switch {
	case l.selBg.IsSet():
		if fg = l.selText; !fg.IsSet() {
			fg = style.Palette.Text
		}
		return l.selBg, fg
	case !focus:
		return style.Palette.SurfacePressed, style.Color{}
	case l.selText.IsSet():
		return style.Palette.Accent, l.selText
	}
	return style.Palette.Accent, style.Palette.AccentText
}

// blockLook returns the colors of the block of cells chosen.
func (tb *TableElement[T, K]) blockLook(focus bool) (bg, fg style.Color) {
	if tb.cells == nil {
		_, fg = tb.rowLook(focus)
		return style.Color{}, fg // its row's is painted
	}
	bg, fg = style.Palette.Accent, style.Palette.AccentText
	if !focus {
		bg, fg = style.Palette.SurfacePressed, style.Color{}
	}
	if c := tb.look.Cell; c.IsSet() {
		bg = c
	}
	if c := tb.look.CellText; c.IsSet() {
		fg = c
	}
	return bg, fg
}

// drawColumn draws the cells of column j of rows, at x and w wide, in a
// list whose top is y.
func (tb *TableElement[T, K]) drawColumn(p *Painter, st *cellsState, rows []*vrow[T, K], j int, x, w, y float32, rtl, hover bool) {
	d, l := tb.drawn, tb.Rows
	h := tb.cellHeight()
	bg, fg := tb.blockLook(st.focus)
	for _, r := range rows {
		c := d.cell(r.item, j)
		cy := tb.rowTop(p.scale, y, r)
		cell := Rect{x, cy, w, h}
		on := tb.rowChosen(r.key) && tb.cellOn(st, j)
		at := st.cur == j && st.focus && l.ch.sel != nil && l.ch.sel.Peek() == r.key
		if on && bg.IsSet() {
			p.Fill(cell, bg, 0)
		}
		if at {
			// The border in the text's color on the block, and in the
			// block's out of it.
			border := fg
			if !on {
				if border = tb.look.Cell; !border.IsSet() {
					border = style.Palette.Accent
				}
			} else if !border.IsSet() {
				border = style.Palette.Text
			}
			p.Border(cell, border, 1, 0)
		}
		if c.Background.IsSet() {
			bg := c.Background
			if hover {
				bg = hoverTint(p.e.theme, bg, d.rowHover)
			}
			p.Fill(cell, bg, 0)
		}
		if d.lines.IsSet() && !(c.Covers && c.Background.IsSet()) {
			line := thinPixels(p.scale) / p.scale
			lx := x + w - line
			if rtl {
				lx = x
			}
			p.Fill(Rect{lx, cy, line, h}, d.lines, 0)
		}
		if c.Text == "" {
			continue
		}
		tl, box := tb.placeText(c, cell, j, rtl)
		if c.Mark.IsSet() {
			p.Fill(box, c.Mark, 2)
		}
		look := &d.looks[c.Style]
		ts := look.ts
		switch {
		case c.Color.IsSet():
			ts.color = c.Color
		case on && fg.IsSet():
			ts.color = fg
		}
		// A character wider than the column is clipped to it.
		over := tl.Width > box.W+1e-3
		if over {
			p.pushClip(Rect{box.X, cell.Y, box.W, cell.H}, 0)
		}
		if ts.plain() && !ts.underline && !ts.strike {
			p.Text(tl, box.X, box.Y, ts.color)
		} else {
			p.styledText(tl, box.X, box.Y, &ts)
		}
		if over {
			p.popClip()
		}
	}
}

// placeText lays out the text of c, of column j, in the box of its cell,
// and returns it with its box.
func (tb *TableElement[T, K]) placeText(c TableCell, cell Rect, j int, rtl bool) (*text.Layout, Rect) {
	room := max(cell.W-2*cellPad, 0)
	tl := tb.layCell(c, room)
	if tl.Truncated {
		c.Room = 0
	} else if c.Room > 0 {
		room = max(room-c.Room, 0)
		tl = tb.layCell(c, room)
	}
	w := min(tl.Width, room)
	x := float32(0)
	switch align := tb.t.cols[j].Align; {
	case tl.Truncated:
		// A text cut starts where a cell does, whatever its column's.
	case align == style.Center:
		x = (room - w) / 2
	case align == style.End:
		x = room - w
	}
	if rtl {
		x = c.Room + room - x - w
	}
	return tl, Rect{cell.X + cellPad + x, cell.Y + (cell.H-tl.Height)/2, w, tl.Height}
}

// drawnWidth returns how wide the widest cell of column j is, of the rows
// placed, for a double click on the edge of its header.
func (tb *TableElement[T, K]) drawnWidth(j int) float32 {
	d := tb.drawn
	if d.cell == nil {
		return 0
	}
	tb.resolveLooks()
	var w float32
	for _, r := range tb.Rows.v.order {
		c := d.cell(r.item, j)
		p := d.looks[c.Style].params
		p.Text, p.Width, p.MaxLines, p.NoWrap = c.Text, 0, 0, true
		w = max(w, tb.t.e.text.Layout(p).Width+c.Room+2*cellPad)
	}
	return w
}

// watchDrawn has the cells drawn again as what they show of the choice
// changes: made with the first row, once the table has all it was given.
func (tb *TableElement[T, K]) watchDrawn() {
	d := tb.drawn
	if d.watching {
		return
	}
	d.watching = true
	l := tb.Rows
	l.v.owner.Run(func() {
		Effect(func() {
			if l.ch.set != nil {
				l.ch.set.Len()
			}
			if l.ch.sel != nil {
				l.ch.sel.Get()
			}
			l.focus.Get()
			if tb.cells != nil {
				tb.cells.Get()
			}
			if l.Valid() {
				tb.t.e.mark(l.id, dirtyPaint|dirtyAccess)
			}
		})
	})
}

// drawnRow makes the row r, which holds no cells: it takes the pointer
// and the menus, and tells assistive technology its cells.
func (tb *TableElement[T, K]) drawnRow(r *vrow[T, K]) {
	tb.watchDrawn()
	d, t := tb.drawn, tb.t
	e := t.e
	x := e.x(r.node)
	if d.rowHover.IsSet() {
		x.onHover = func(bool) { e.mark(r.node, dirtyRedraw) }
		x.draw = func(p *Painter, box Rect) {
			if e.n(r.node).state&stateHover == 0 || tb.rowChosen(r.key) {
				return
			}
			v := tb.Rows.v
			parent := e.absRect(v.id)
			origin := e.absRect(r.node)
			parent.X += box.X - origin.X
			parent.Y = box.Y - tb.rowTop(p.scale, 0, r)
			tb.drawRows(p, parent, r)
		}
	}
	if tb.cells != nil {
		tb.cellPresses(r, func() bool { return tb.rowChosen(r.key) })
	}
	if tb.cellMenu != nil {
		Element{c: tb.c, id: r.node, gen: e.n(r.node).gen}.ContextMenu(func(m *Menu) { tb.cellMenu(m, r.item, d.menuCol) })
		open := x.onMenu
		x.onMenu = func(p Point, keys bool) {
			// With the keys, that of the row's first cell.
			d.menuCol = t.order()[0]
			if j := tb.columnAt(p); !keys && j >= 0 {
				d.menuCol = j
			}
			open(p, keys)
		}
	}
	x.access = func(a *platform.AccessNode) {
		a.States |= accessSelectable
		if tb.rowChosen(r.key) {
			a.States |= accessSelected
		} else {
			a.States &^= accessSelected
		}
		if a.Label == "" {
			// Named by its cells, as a row of elements is.
			var names []string
			tb.eachCellOf(r, func(c drawnCell) bool {
				if c.cell.Text != "" {
					names = append(names, c.cell.Text)
				}
				return true
			})
			a.Label = strings.Join(names, " ")
		}
	}
	x.accessIn = func(tree *platform.AccessTree, parent int) {
		if parent < 0 {
			return
		}
		tb.eachCellOf(r, func(c drawnCell) bool {
			n := platform.AccessNode{
				ID: drawnCellID | uint64(c.col)<<32 | uint64(r.node), Parent: parent, Role: platform.RoleCell,
				Label: c.cell.Text, ColIndex: t.pos[c.col] + 1, States: accessSelectable,
				Actions: platform.ActionScrollIntoView, Bounds: rectF(e.posedRect(tb.Rows.id, c.box)),
			}
			if t.cols[c.col].RowHeader {
				n.Role = platform.RoleRowHeader
			}
			if c.selected {
				n.States |= accessSelected
			}
			tree.Nodes = append(tree.Nodes, n)
			return true
		})
	}
	if d.on.ok && d.on.key == r.key || d.tip.ok && d.tip.key == r.key {
		tb.overStrip(r)
	}
}

// drawnCellID marks the IDs of the nodes standing for the cells of a
// DrawnTable, which hold their column and the node of their row.
const drawnCellID = 1 << 63

// drawnCellAt returns the row and the column an ID marked with
// drawnCellID holds, false for another's (childAccessID).
func (e *engine) drawnCellAt(id uint64) (row nodeID, col int, ok bool) {
	if id&drawnCellID == 0 || id&(linkNodeID|pageNodeID) != 0 {
		return 0, 0, false
	}
	row, col = nodeID(uint32(id)), int(id&^uint64(drawnCellID)>>32)
	if row == 0 || int(row) >= len(e.nodes) || e.n(row).flags&flagRemoved != 0 {
		return 0, 0, false
	}
	return row, col, true
}

// eachCellOf calls fn with the cells of row r in view, the pinned first,
// until it returns false, which it then does too.
func (tb *TableElement[T, K]) eachCellOf(r *vrow[T, K], fn func(c drawnCell) bool) bool {
	d, t := tb.drawn, tb.t
	e, v := t.e, tb.Rows.v
	if d.cell == nil || v.w <= 0 {
		return true
	}
	tb.resolveLooks()
	list := e.absRect(v.id)
	l, top, _, _ := e.style(v.id).edges()
	view := Rect{list.X + l, list.Y + top, v.w, v.h}
	st := tb.cellsNow()
	rtl := e.rtlAt(v.id)
	_, lo, hi := tb.columnsInView()
	chosen := tb.rowChosen(r.key)
	one := func(k int) bool {
		j := t.ord[k]
		b := tb.cellBox(j)
		box := Rect{list.X + b.X, list.Y + r.at, b.W, tb.cellHeight()}
		in := view
		if k >= t.frozenN {
			pinned := min(t.frozenW, view.W)
			if in.W -= pinned; !rtl {
				in.X += pinned
			}
		}
		c := d.cell(r.item, j)
		tl, tr := tb.placeText(c, box, j, rtl)
		return fn(drawnCell{cell: c, row: r.i, col: j, box: box, text: tr, shown: box.Intersect(in),
			cut: tl.Truncated, selected: chosen && tb.cellOn(&st, j)})
	}
	for k := range t.frozenN {
		if !one(k) {
			return false
		}
	}
	for k := lo; k < hi; k++ {
		if !one(k) {
			return false
		}
	}
	return true
}

func (tb *TableElement[T, K]) eachDrawn(fn func(c drawnCell) bool) {
	v := tb.Rows.v
	for _, r := range tb.rowsInView(v.h) {
		if !tb.eachCellOf(r, fn) {
			return
		}
	}
}

func (tb *TableElement[T, K]) cellAction(row nodeID, j int, action platform.AccessActionKind) {
	if j < 0 || j >= len(tb.t.cols) {
		return
	}
	for _, r := range tb.Rows.v.order {
		if r.node == row {
			tb.t.e.reveal(row)
			tb.revealColumn(j)
			return
		}
	}
}

// hoverCell follows the pointer over the rows, at x and y in the list's
// box, for the tip of a text cut.
func (tb *TableElement[T, K]) hoverCell(x, y float32) {
	d, t := tb.drawn, tb.t
	v := tb.Rows.v
	if d.cell == nil {
		return
	}
	var now drawnAt[K]
	var row *vrow[T, K]
	if y >= 0 && y < v.h {
		for _, r := range v.order {
			if y >= r.at && y < r.at+v.fixed {
				row = r
				break
			}
		}
	}
	if row != nil {
		if j := tb.columnAt(t.e.pointer); j >= 0 {
			now = drawnAt[K]{row.key, j, true}
		}
	}
	var tip string
	if now.ok {
		tb.resolveLooks()
		if c := d.cell(row.item, now.col); tb.layCell(c, t.geom(v.rowWidth()).w[t.pos[now.col]]-2*cellPad).Truncated {
			tip = c.Text
		} else {
			now = drawnAt[K]{}
		}
	}
	if now == d.tip && tip == d.tipText {
		return
	}
	was := d.tip
	d.tip, d.tipText = now, tip
	tb.placeOver(was, now)
}

// placeOver has the rows of was and now show what goes over their cells.
func (tb *TableElement[T, K]) placeOver(was, now drawnAt[K]) {
	e := tb.t.e
	for i, at := range [2]drawnAt[K]{was, now} {
		if !at.ok || i == 1 && was.ok && was.key == now.key {
			continue
		}
		if r := tb.Rows.v.rows[at.key]; r != nil && e.n(r.node).flags&flagRemoved == 0 {
			s := tb.overStrip(r)
			s.overs++
			e.mark(r.node, dirtyLayout|dirtyPaint|dirtyAccess)
		}
	}
}

// overStrip returns the strip of row r placing what goes over its cells,
// made if it is not.
func (tb *TableElement[T, K]) overStrip(r *vrow[T, K]) *tableStrip {
	d, t := tb.drawn, tb.t
	e, c := t.e, tb.c
	if s := t.strips[r.node]; s != nil {
		return s
	}
	var s *tableStrip
	r.owner.Run(func() { s = t.newStrip(r.node, false) })
	s.overs = 1
	s.over = func(j int) (over, tip bool) {
		return d.over != nil && d.on == drawnAt[K]{r.key, j, true}, d.tip == drawnAt[K]{r.key, j, true}
	}
	// made in parent under an owner of its own, disposed as it goes.
	made := func(parent, before nodeID, attrs []style.Attr, fn func(el Element)) nodeID {
		var id nodeID
		var owner *reactive.Owner
		r.owner.Run(func() { owner = reactive.NewRoot() })
		owner.Run(func() {
			c.in(parent, before, func() {
				el := c.add(kindBox).baseStyle(attrs...)
				id = el.id
				fn(el)
			})
		})
		e.x(id).owner = owner
		return id
	}
	s.make = func(j int, _ bool) nodeID {
		over, _ := s.over(j)
		cell := t.rowCellStyle(j)
		id := made(s.parentOf(j), 0, cell[:], func(el Element) {
			e.n(el.id).grp |= groupBoundary
			if over {
				el.Children(func() { d.over(r.item, j) })
			}
		})
		s.cells[j] = id
		s.made = append(s.made, j)
		s.linked = -1
		return id
	}
	s.makeTip = func(j int) nodeID {
		// Where the text is, for the tip to go by it.
		tb.resolveLooks()
		h := tb.layCell(TableCell{Text: "0", Style: d.cell(r.item, j).Style}, 1e6).Height
		at := []style.Attr{style.Position(style.Absolute), style.Left(cellPad), style.Right(cellPad), style.Top((tb.cellHeight() - h) / 2), style.Height(h)}
		return made(s.cells[j], e.n(s.cells[j]).first, at, func(el Element) { el.Tooltip(d.tipText).AccessHidden(true) })
	}
	Element{c: c, id: r.node, gen: e.n(r.node).gen}.Placer(s)
	return s
}

// windowOver makes what goes over the cells of a DrawnTable's row, and
// removes what no longer does.
func (s *tableStrip) windowOver() {
	e := s.t.e
	s.view = s.t.rowsW()
	if s.overAs == s.overs {
		return
	}
	s.overAs = s.overs
	drop := func(id nodeID) {
		if id != 0 && e.n(id).flags&flagRemoved == 0 {
			// The box it leaves, as that of the columns that scroll, would
			// show what it painted last.
			e.mark(e.detach(id), dirtyPaint|dirtyAccess)
			e.retire(id)
		}
	}
	drop(s.tip)
	s.tip = 0
	kept := s.made[:0]
	for _, j := range s.made {
		over, tip := s.over(j)
		if over != s.overAt[j] || !over && !tip {
			drop(s.cells[j])
			s.cells[j] = 0
			delete(s.overAt, j)
			continue
		}
		kept = append(kept, j)
	}
	s.made = kept
	for j := range s.t.cols {
		over, tip := s.over(j)
		if (over || tip) && s.cells[j] == 0 {
			s.make(j, true)
			if s.overAt == nil {
				s.overAt = map[int]bool{}
			}
			s.overAt[j] = over
		}
		if tip {
			s.tip = s.makeTip(j)
		}
	}
	e.mark(s.holder, dirtyPaint|dirtyAccess)
}
