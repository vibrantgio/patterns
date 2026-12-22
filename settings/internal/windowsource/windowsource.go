// Go does not support cgo in test files, so the native part of the window
// tests is in an internal package, and nothing outside this module can see it.
// Each function except OnScreen runs from any goroutine that is not on the
// main thread.
package windowsource

// X and Y measure from the top-left corner of the primary screen, in points.
type Frame struct{ X, Y, Width, Height int }

type Seen struct {
	Number int
	Frame
}

// OnScreen gives the calling process's windows that the user can see, as the
// window server has them. A transparent window is not among them.
func OnScreen() []Seen { return onScreen() }

// Number is 0 when no visible window has the title.
func Number(title string) int { return number(title) }

// Room is the part of the screen of the window that the menu bar and the Dock
// leave.
func Room(title string) Frame { return room(title) }

// Fixed tells whether the user cannot resize the window.
func Fixed(title string) bool { return fixed(title) }

func Move(title string, x, y int) { move(title, x, y) }

func Close(title string) { closeWindow(title) }

// Press puts Cmd and the key in the process's event queue, as the keyboard
// does. False means that the process has no window on screen.
func Press(key string, code int) bool { return press(key, code) }
