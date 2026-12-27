package ui

// TableCellInfo is what a cell of a DrawnTable shows, as a Tester reads
// it.
type TableCellInfo struct {
	TableCell
	// Row and Column are the places of the cell's item among the items and
	// of its column among those given.
	Row, Column int
	// Bounds is the cell's box in the window and TextBounds that of its
	// text, as laid out; Visible is the part of the box the table shows,
	// beside the columns pinned.
	Bounds, TextBounds, Visible Rect
	// Cut says the text ends in "…", Selected that the cell is chosen.
	Cut, Selected bool
}

// TableCell returns the cell of row and column of the window's first
// DrawnTable, false for one not in view, which the table does not draw.
func (t *Tester) TableCell(row, column int) (TableCellInfo, bool) {
	return t.drawnCell(func(c TableCellInfo) bool { return c.Row == row && c.Column == column })
}

// TableCells returns the cells of the window's DrawnTables in view, row by
// row, the pinned columns first.
func (t *Tester) TableCells() []TableCellInfo {
	var all []TableCellInfo
	t.drawnCell(func(c TableCellInfo) bool { all = append(all, c); return false })
	return all
}

// drawnCell returns the first cell in view of the tables drawing theirs
// that match takes, those of the layers on top first.
func (t *Tester) drawnCell(match func(c TableCellInfo) bool) (found TableCellInfo, ok bool) {
	e := t.e
	st := e.more()
	if len(st.drawn) == 0 {
		return found, false
	}
	var walk func(id nodeID) bool
	walk = func(id nodeID) bool {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 {
			return false
		}
		if d := st.drawn[id]; d != nil {
			d.eachDrawn(func(c drawnCell) bool {
				if c.shown.Empty() {
					return true
				}
				at := func(r Rect) Rect { return e.windowRect(e.posedRect(id, r)) }
				info := TableCellInfo{TableCell: c.cell, Row: c.row, Column: c.col, Bounds: at(c.box), TextBounds: at(c.text),
					Visible: at(c.shown), Cut: c.cut, Selected: c.selected}
				if match(info) {
					found, ok = info, true
				}
				return !ok
			})
			if ok {
				return true
			}
		}
		for c := n.first; c != 0; c = e.n(c).next {
			if walk(c) {
				return true
			}
		}
		return false
	}
	for i := len(e.layers) - 1; i >= 0; i-- {
		if walk(e.layers[i].root) {
			return found, ok
		}
	}
	walk(e.root)
	return found, ok
}

// drawnText returns the cell drawn that shows s, whole or cut.
func (t *Tester) drawnText(s string) (TableCellInfo, bool) {
	if s == "" {
		return TableCellInfo{}, false
	}
	return t.drawnCell(func(c TableCellInfo) bool { return c.Text == s })
}

// drawnPoint returns where a click on the cell drawn showing s goes: the
// middle of what shows of it, false where something covers it.
func (t *Tester) drawnPoint(s string) (Point, bool) {
	c, ok := t.drawnText(s)
	if !ok || !t.reachable(c.Visible) {
		return Point{}, false
	}
	at := c.Visible.Center()
	e := t.e
	h := e.hit(at)
	e.hitScroller = 0
	for ; h != 0; h = e.n(h).parent {
		if e.more().drawn[h] != nil {
			return at, true
		}
	}
	return Point{}, false
}
