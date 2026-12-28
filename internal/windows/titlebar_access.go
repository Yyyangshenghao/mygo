//go:build windows && (amd64 || arm64)

package windows

import (
	"unsafe"

	"github.com/egoist/mygo/internal/caption"
	"github.com/egoist/mygo/internal/platform"
)

// Assistive technology finds the window controls of a hidden title bar in
// their own window, which answers WM_GETOBJECT with a button for each, as
// the surface of native UI does with its content (surface_access.go). They
// are named as the items of the window menu that do the same, in the
// system's language.

// captionObject answers WM_GETOBJECT for the window of the buttons: newSurface
// sets it, for apps without native UI not to link UI Automation.
var captionObject func(c *captionBar, wp, lp uintptr) (uintptr, bool)

func (c *captionBar) getObject(wp, lp uintptr) (uintptr, bool) {
	if c.access == nil {
		c.access = &surface{w: c.w, hwnd: c.buttons, caption: c}
	}
	return c.access.getObject(wp, lp)
}

// accessEvent takes what assistive technology asks of the buttons.
func (c *captionBar) accessEvent(ev platform.SurfaceEvent) bool {
	switch ev.Kind {
	case platform.AccessibilityOn:
		c.tellAccess()
		return true
	case platform.AccessAction:
		if i := int(ev.ID) - 1; ev.Action == platform.AccessPress && i >= 0 && i < len(c.shown) {
			// Once UI Automation has its answer: closing the window
			// destroys what it asked.
			b := c.shown[i]
			c.w.b.post(func() {
				if !c.w.closed {
					c.click(b)
				}
			})
			return true
		}
	}
	return false
}

// tellAccess shows assistive technology the buttons as they are.
func (c *captionBar) tellAccess() {
	w := c.w
	tree := &platform.AccessTree{}
	if w.fullScreen {
		c.access.UpdateAccessibility(tree)
		return
	}
	menu, _, _ := procGetSystemMenu.Call(w.hwnd, 0)
	for i, b := range c.shown {
		n := platform.AccessNode{ID: uint64(i + 1), Parent: -1, Role: platform.RoleButton, Actions: platform.ActionPress,
			Label:  systemMenuLabel(menu, b.Command(w.IsMaximized())),
			Bounds: platform.RectF{X: float64(i * captionButtonWidth), W: captionButtonWidth, H: float64(w.titleBarHeight())}}
		if !w.buttonEnabled(b) {
			n.States |= platform.AccessDisabled
		}
		tree.Nodes = append(tree.Nodes, n)
	}
	c.access.UpdateAccessibility(tree)
}

func systemMenuLabel(menu uintptr, cmd caption.Command) string {
	var buf [128]uint16
	n, _, _ := procGetMenuStringW.Call(menu, uintptr(cmd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), mfByCommand)
	if s := caption.Label(string(utf16Decode(buf[:n]))); s != "" {
		return s
	}
	return cmd.String()
}
