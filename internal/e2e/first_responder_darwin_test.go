//go:build darwin && !ios

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/ui"
)

// The surface of a window of native UI is its first responder from the
// start. Asking before the surface belongs to the window leaves the
// window itself as first responder.
func TestContentWindowFirstResponder(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Hidden: true, Width: 200, Height: 100, Content: ui.View(func() { ui.Text("Hello") })})
	if !onMain(func() bool { return darwin.TestSurfaceHasKeyboard(w.NativeHandle()) }) {
		t.Error("the surface of a new window is not its first responder")
	}
}
