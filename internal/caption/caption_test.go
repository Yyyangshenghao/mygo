package caption

import "testing"

func TestColors(t *testing.T) {
	normal := State{Active: true, Enabled: true, Fluent: true}
	with := func(fn func(s *State)) State { s := normal; fn(&s); return s }
	contrast := &Contrast{Face: RGBA{1, 1, 1, 255}, Text: RGBA{2, 2, 2, 255}, Highlight: RGBA{3, 3, 3, 255}, HighlightText: RGBA{4, 4, 4, 255}, Gray: RGBA{5, 5, 5, 255}}
	clear, white := RGBA{0, 0, 0, 1}, RGBA{255, 255, 255, 255}
	for _, c := range []struct {
		name       string
		b          Button
		s          State
		back, fore RGBA
	}{
		{"at rest", Minimize, normal, clear, RGBA{0, 0, 0, 0xE4}},
		{"dark", Minimize, with(func(s *State) { s.Dark = true }), clear, white},
		{"inactive", Close, with(func(s *State) { s.Active = false }), clear, RGBA{0, 0, 0, 0x72}},
		{"hover", Maximize, with(func(s *State) { s.Hot = true }), RGBA{0, 0, 0, 0x1A}, RGBA{0, 0, 0, 0xE4}},
		{"dark hover", Maximize, with(func(s *State) { s.Hot, s.Dark = true, true }), RGBA{255, 255, 255, 0x1A}, white},
		{"press", Maximize, with(func(s *State) { s.Hot, s.Pressed = true, true }), RGBA{0, 0, 0, 0x33}, RGBA{0, 0, 0, 0xE4}},
		{"close hover", Close, with(func(s *State) { s.Hot = true }), RGBA{0xC4, 0x2B, 0x1C, 255}, white},
		{"close hover, inactive", Close, with(func(s *State) { s.Hot, s.Active = true, false }), RGBA{0xC4, 0x2B, 0x1C, 255}, white},
		{"close hover on 10", Close, with(func(s *State) { s.Hot, s.Fluent = true, false }), RGBA{0xE8, 0x11, 0x23, 255}, white},
		{"close press", Close, with(func(s *State) { s.Hot, s.Pressed = true, true }), RGBA{0xC4, 0x2B, 0x1C, 0xCC}, white},
		{"disabled", Maximize, with(func(s *State) { s.Enabled, s.Hot = false, true }), clear, RGBA{0, 0, 0, 0x5C}},
		{"contrast", Close, with(func(s *State) { s.Contrast = contrast }), contrast.Face, contrast.Text},
		{"contrast hover", Close, with(func(s *State) { s.Contrast, s.Hot = contrast, true }), contrast.Highlight, contrast.HighlightText},
		{"contrast inactive", Close, with(func(s *State) { s.Contrast, s.Active = contrast, false }), contrast.Face, contrast.Gray},
		{"contrast disabled", Close, with(func(s *State) { s.Contrast, s.Enabled, s.Hot = contrast, false, true }), contrast.Face, contrast.Gray},
	} {
		if back, fore := Colors(c.b, c.s); back != c.back || fore != c.fore {
			t.Errorf("%s: %v on %v, want %v on %v", c.name, fore, back, c.fore, c.back)
		}
	}
}

func TestButtonAt(t *testing.T) {
	// 46 by 36 DIPs at 100, 125, 150 and 175%.
	for _, dpi := range []int32{96, 120, 144, 168} {
		w, h := (46*dpi+48)/96, (36*dpi+48)/96
		for _, c := range []struct {
			x, y int32
			want int
		}{{0, 0, 0}, {w - 1, h - 1, 0}, {w, 0, 1}, {2*w - 1, 5, 1}, {2 * w, 5, 2}, {3*w - 1, h - 1, 2}, {3 * w, 5, -1}, {-1, 5, -1}, {5, -1, -1}, {5, h, -1}} {
			if got := ButtonAt(c.x, c.y, w, h, 3); got != c.want {
				t.Errorf("at %d DPI, %d,%d is button %d, want %d", dpi, c.x, c.y, got, c.want)
			}
		}
	}
	if ButtonAt(0, 0, 0, 36, 3) != -1 {
		t.Error("a button in a window with no room")
	}
	if Minimize.Hit() != 8 || Maximize.Hit() != 9 || Close.Hit() != 20 {
		t.Error("the buttons answer other codes than HTMINBUTTON, HTMAXBUTTON and HTCLOSE")
	}
}

func TestTopEdge(t *testing.T) {
	for _, c := range []struct {
		x, edge, client int32
		want            Hit
	}{{0, 1062, 1200, HitTopLeft}, {15, 1062, 1200, HitTopLeft}, {16, 1062, 1200, HitTop}, {1061, 1062, 1200, HitTop}, {1199, 1200, 1200, HitTopRight}, {1184, 1200, 1200, HitTopRight}, {1183, 1200, 1200, HitTop}} {
		if got := TopEdge(c.x, c.edge, c.client, 16); got != c.want {
			t.Errorf("%d on an edge of %d in %d: %d, want %d", c.x, c.edge, c.client, got, c.want)
		}
	}
}

func TestMaximizedClient(t *testing.T) {
	// A second monitor, on the left.
	work := Rect{-1920, 0, 0, 1080}
	for _, c := range []struct {
		hiding [4]bool
		want   Rect
	}{
		{[4]bool{}, work},
		{[4]bool{EdgeBottom: true}, Rect{-1920, 0, 0, 1078}},
		{[4]bool{EdgeTop: true}, Rect{-1920, 2, 0, 1080}},
		{[4]bool{EdgeLeft: true}, Rect{-1918, 0, 0, 1080}},
		{[4]bool{EdgeRight: true, EdgeBottom: true}, Rect{-1920, 0, -2, 1078}},
	} {
		if got := MaximizedClient(work, c.hiding); got != c.want {
			t.Errorf("taskbars hiding %v: %v, want %v", c.hiding, got, c.want)
		}
	}
}

func TestOffers(t *testing.T) {
	all := Window{Resizable: true, Movable: true, Minimizable: true, Maximizable: true, Closable: true}
	max := all
	max.Maximized = true
	for _, c := range []struct {
		name string
		w    Window
		want [len(Commands)]bool // restore, move, size, minimize, maximize, close
	}{
		{"restored", all, [6]bool{false, true, true, true, true, true}},
		{"maximized", max, [6]bool{true, false, false, true, false, true}},
		{"fixed", Window{Movable: true, Closable: true}, [6]bool{false, true, false, false, false, true}},
		{"not closable", Window{Resizable: true, Movable: true, Minimizable: true, Maximizable: true}, [6]bool{false, true, true, true, true, false}},
	} {
		for i, cmd := range Commands {
			if got := c.w.Offers(cmd); got != c.want[i] {
				t.Errorf("%s: %#x offered %v", c.name, uint32(cmd), got)
			}
		}
	}
	if !all.Offers(0x1000) {
		t.Error("an item of the app's own is not offered")
	}
}

func TestLabel(t *testing.T) {
	for item, want := range map[string]string{
		"最小化(&N)": "最小化", "&Close\tAlt+F4": "Close", "关闭(&C)\tAlt+F4": "关闭", "Mi&nimize": "Minimize",
		"最大化": "最大化", "元に戻す(&R)": "元に戻す", "": "",
	} {
		if got := Label(item); got != want {
			t.Errorf("Label(%q) = %q, want %q", item, got, want)
		}
	}
}

func TestButtonCommand(t *testing.T) {
	for _, c := range []struct {
		b                   Button
		restored, maximized Command
	}{{Minimize, CommandMinimize, CommandMinimize}, {Maximize, CommandMaximize, CommandRestore}, {Close, CommandClose, CommandClose}} {
		if r, m := c.b.Command(false), c.b.Command(true); r != c.restored || m != c.maximized {
			t.Errorf("button %d: %#x, and %#x maximized; want %#x and %#x", c.b, uint32(r), uint32(m), uint32(c.restored), uint32(c.maximized))
		}
	}
}
