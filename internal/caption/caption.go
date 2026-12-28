// Package caption is what a hidden title bar on Windows needs to work out
// without asking Windows: the colors of the window controls, which of them a
// point is on, the edges that resize the window, the client area of a
// maximized window and what the window menu offers. It holds no system
// calls, so that every platform tests it.
package caption

import "strings"

// Button is a window control.
type Button int

const (
	Minimize Button = iota
	Maximize
	Close
)

// RGBA is a color with straight alpha.
type RGBA struct{ R, G, B, A uint8 }

// Contrast is the palette of a contrast theme.
type Contrast struct{ Face, Text, Highlight, HighlightText, Gray RGBA }

// State is what the look of a button follows.
type State struct {
	// Active tells that the window is the active one, Dark that the
	// controls lie over a dark background, and Fluent that Windows is 11,
	// whose close button is another red than Windows 10's.
	Active, Dark, Fluent bool
	Enabled              bool
	// Hot is a button under the pointer, and Pressed one held.
	Hot, Pressed bool
	// Contrast is the palette of the contrast theme that is on, or nil.
	Contrast *Contrast
}

// Windows 11's close button is red on hover, and Windows 10's a brighter red.
var (
	closeRed11 = RGBA{0xC4, 0x2B, 0x1C, 0xFF}
	closeRed10 = RGBA{0xE8, 0x11, 0x23, 0xFF}
)

// Colors returns the backplate and glyph colors of a button, after Windows'
// own: the glyph in the appearance's text color, fainter while the window is
// inactive or the button disabled; on hover and press a backplate of the
// glyph's color at 10% and 20%, or red behind a white glyph for close. At
// rest the backplate is all but transparent, which keeps the buttons' window
// taking the mouse there. In a contrast theme they are the theme's, opaque,
// and the hover and press its highlight.
func Colors(b Button, s State) (back, fore RGBA) {
	if c := s.Contrast; c != nil {
		switch {
		case !s.Enabled:
			return c.Face, c.Gray
		case s.Hot:
			return c.Highlight, c.HighlightText
		case !s.Active:
			return c.Face, c.Gray
		}
		return c.Face, c.Text
	}
	white := RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	fore = RGBA{0, 0, 0, 0xE4}
	if s.Dark {
		fore = white
	}
	back = RGBA{0, 0, 0, 1}
	red := closeRed10
	if s.Fluent {
		red = closeRed11
	}
	switch {
	case !s.Enabled:
		fore.A = 0x5C
	case s.Hot && s.Pressed && b == Close:
		back, fore = RGBA{red.R, red.G, red.B, 0xCC}, white
	case s.Hot && b == Close:
		back, fore = red, white
	case s.Hot && s.Pressed:
		back = RGBA{fore.R, fore.G, fore.B, 0x33}
	case s.Hot:
		back = RGBA{fore.R, fore.G, fore.B, 0x1A}
	case !s.Active:
		fore.A = 0x72
	}
	return back, fore
}

// ButtonAt returns which of n buttons, each width by height pixels from the
// left, is at x, y, or -1.
func ButtonAt(x, y, width, height int32, n int) int {
	if x < 0 || y < 0 || y >= height || width <= 0 || int(x/width) >= n {
		return -1
	}
	return int(x / width)
}

// Hit is a code WM_NCHITTEST answers.
type Hit uintptr

const (
	HitMinimize    Hit = 8
	HitMaximize    Hit = 9
	HitLeft        Hit = 10
	HitRight       Hit = 11
	HitTop         Hit = 12
	HitTopLeft     Hit = 13
	HitTopRight    Hit = 14
	HitBottom      Hit = 15
	HitBottomLeft  Hit = 16
	HitBottomRight Hit = 17
	HitClose       Hit = 20
)

// Hit is the code over the button: the maximize button's brings Windows
// 11's snap layouts.
func (b Button) Hit() Hit {
	switch b {
	case Minimize:
		return HitMinimize
	case Maximize:
		return HitMaximize
	}
	return HitClose
}

// TopEdge returns the code at x, in pixels from the left of the window's
// client area, on a top edge edgeWidth pixels wide in a client area
// clientWidth wide: the corner within corner pixels of the left, or of the
// right where the edge reaches it (no window controls there), and the top
// elsewhere.
func TopEdge(x, edgeWidth, clientWidth, corner int32) Hit {
	switch {
	case x < corner:
		return HitTopLeft
	case edgeWidth >= clientWidth && x >= clientWidth-corner:
		return HitTopRight
	}
	return HitTop
}

// Rect is a rectangle in pixels.
type Rect struct{ Left, Top, Right, Bottom int32 }

// The edges of a monitor, as the shell numbers them (ABE_*).
const (
	EdgeLeft = iota
	EdgeTop
	EdgeRight
	EdgeBottom
)

// barRoom is how many pixels a maximized window leaves a taskbar that hides
// itself, as Chromium's: the pointer reaches it there, and Windows does not
// take the window for one in full screen, which keeps the taskbar away.
const barRoom = 2

// MaximizedClient returns the client area of a maximized window without a
// caption: the work area of its monitor, less the room for the taskbars that
// hide themselves along the edges in hiding, which the work area does not
// leave out.
func MaximizedClient(work Rect, hiding [4]bool) Rect {
	if hiding[EdgeLeft] {
		work.Left += barRoom
	}
	if hiding[EdgeTop] {
		work.Top += barRoom
	}
	if hiding[EdgeRight] {
		work.Right -= barRoom
	}
	if hiding[EdgeBottom] {
		work.Bottom -= barRoom
	}
	return work
}

// Command is a command of the window menu (SC_*).
type Command uint32

const (
	CommandSize     Command = 0xF000
	CommandMove     Command = 0xF010
	CommandMinimize Command = 0xF020
	CommandMaximize Command = 0xF030
	CommandClose    Command = 0xF060
	CommandRestore  Command = 0xF120
)

// Command is what a click on the button does.
func (b Button) Command(maximized bool) Command {
	switch {
	case b == Minimize:
		return CommandMinimize
	case b == Close:
		return CommandClose
	case maximized:
		return CommandRestore
	}
	return CommandMaximize
}

// String is what the command is called where the system's menu says nothing.
func (c Command) String() string {
	switch c {
	case CommandSize:
		return "Size"
	case CommandMove:
		return "Move"
	case CommandMinimize:
		return "Minimize"
	case CommandMaximize:
		return "Maximize"
	case CommandClose:
		return "Close"
	case CommandRestore:
		return "Restore"
	}
	return ""
}

// Commands are those of the window menu whose state the window's follows.
var Commands = [...]Command{CommandRestore, CommandMove, CommandSize, CommandMinimize, CommandMaximize, CommandClose}

// Window is what the window menu offers follows.
type Window struct{ Maximized, Resizable, Movable, Minimizable, Maximizable, Closable bool }

// Offers reports whether the window menu of w offers c. Windows works it out
// itself only as it opens the menu.
func (w Window) Offers(c Command) bool {
	switch c {
	case CommandRestore:
		return w.Maximized
	case CommandMove:
		return w.Movable && !w.Maximized
	case CommandSize:
		return w.Resizable && !w.Maximized
	case CommandMinimize:
		return w.Minimizable
	case CommandMaximize:
		return w.Maximizable && !w.Maximized
	case CommandClose:
		return w.Closable
	}
	return true
}

// Label returns the words of an item of the window menu, for assistive
// technology to name the button that does the same in the system's language:
// without the key after a tab, the mark of its letter, and a letter added in
// parentheses, as in "最小化(&N)".
func Label(item string) string {
	item, _, _ = strings.Cut(item, "\t")
	if i := strings.LastIndex(item, "(&"); i >= 0 {
		if j := strings.IndexByte(item[i:], ')'); j >= 0 {
			item = item[:i] + item[i+j+1:]
		}
	}
	return strings.TrimSpace(strings.ReplaceAll(item, "&", ""))
}
