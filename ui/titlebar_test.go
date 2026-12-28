package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A right click on a DragWindow handle asks for the window's menu as the
// button lifts, but not on what takes it, nor where a context menu opens.
func TestTitleBarMenu(t *testing.T) {
	menus := 0
	tt := NewTester(func() {
		Row().DragWindow().Style(style.Width(style.Fill), style.Height(36)).Children(func() {
			Button("tab").Style(style.Width(100), style.Height(36))
			Box().Style(style.Width(100), style.Height(36)).ContextMenu(func(m *Menu) { menus++; m.Item("Close") })
		})
		Box().Style(style.Height(100))
	}, 400, 300)
	right := func(x, y float32) {
		tt.PressButton(Point{x, y}, 1, 1)
		if tt.TitleBarMenus() != 0 {
			t.Fatalf("the menu of %v,%v opened as the button went down", x, y)
		}
		tt.ReleaseButton(Point{x, y}, 1)
	}
	for _, at := range []Point{{50, 18}, {150, 18}, {300, 80}} {
		right(at.X, at.Y)
		tt.Key(0, KeyEscape)
	}
	if menus != 1 || tt.TitleBarMenus() != 0 {
		t.Fatalf("over a button, a context menu and the view: %d context menus, %d of the window", menus, tt.TitleBarMenus())
	}
	right(300, 18)
	if tt.TitleBarMenus() != 1 || tt.WindowDrags() != 0 {
		t.Errorf("a right click on the title bar: %d menus, %d drags", tt.TitleBarMenus(), tt.WindowDrags())
	}
}

// The title bar works under the backdrop of a dialog, which stays open, and
// not under the dialog's panel, nor where the view under it takes presses. A
// popover open closes first.
func TestTitleBarUnderDialog(t *testing.T) {
	open, over := NewSignal(true), NewSignal(false)
	pressed := 0
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Row().DragWindow().Style(style.Width(style.Fill), style.Height(36)).Children(func() {
			Button("tab").Style(style.Width(100), style.Height(36)).OnClick(func() { pressed++ })
		})
		Dialog(open, func(d Element) {
			d.Style(style.Width(200), style.Height(100))
			Popover(Text("dialog"), over, func(Element) { Box().Style(style.Width(50), style.Height(50)) })
		})
	}, 400, 300)
	bar := Point{300, 18}
	tt.ClickAt(bar)
	if tt.WindowDrags() != 1 || !open.Get() {
		t.Fatalf("%d drags with a dialog open, the dialog open %v", tt.WindowDrags(), open.Get())
	}
	tt.PressButton(bar, 1, 1)
	tt.ReleaseButton(bar, 1)
	if tt.TitleBarMenus() != 1 || !open.Get() {
		t.Fatalf("%d menus with a dialog open, the dialog open %v", tt.TitleBarMenus(), open.Get())
	}
	c.Toast("saved") // in a layer above, where it takes no other press
	tt.Frame()
	tt.ClickAt(bar)
	if tt.WindowDrags() != 2 || !open.Get() {
		t.Fatalf("%d drags with a toast too, the dialog open %v", tt.WindowDrags(), open.Get())
	}
	panel, _ := tt.Find("dialog")
	tt.ClickAt(panel.Center())
	if tt.WindowDrags() != 2 {
		t.Error("a press in the dialog moved the window")
	}
	over.Set(true)
	tt.Frame()
	tt.ClickAt(bar)
	if tt.WindowDrags() != 2 || over.Get() {
		t.Errorf("with a popover open: %d drags, the popover open %v", tt.WindowDrags(), over.Get())
	}
	open.Set(true)
	tt.Frame()
	tt.ClickAt(Point{50, 18})
	if tt.WindowDrags() != 2 || pressed != 0 || open.Get() {
		t.Errorf("on a button under the backdrop: %d drags, pressed %d, the dialog open %v", tt.WindowDrags(), pressed, open.Get())
	}
}

// A dialog as tall as the window keeps below the window controls, which
// show over it, and has the whole window without them.
func TestDialogBelowWindowControls(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Dialog(open, func(d Element) {
			d.Label("dialog").Style(style.Height(1000), style.MaxHeight(style.Percent(100)))
		})
	}, 400, 300)
	at := func() (top, bottom float32) {
		d, ok := tt.AccessByRole(RoleDialog, "dialog")
		if !ok {
			t.Fatal("no dialog")
		}
		return d.Bounds.Y, d.Bounds.Y + d.Bounds.H
	}
	if top, bottom := at(); top != 24 || bottom != 276 {
		t.Errorf("without controls from %v to %v", top, bottom)
	}
	tt.SetTitleBar(TitleBar{Height: 36, Right: 138, Bottom: 36})
	if top, bottom := at(); top != 44 || bottom != 276 {
		t.Errorf("under controls 36 high from %v to %v", top, bottom)
	}
}
