//go:build darwin

package windowsource

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework CoreGraphics

#include <stdlib.h>
#include "window_darwin.h"
*/
import "C"

import (
	"math"
	"unsafe"
)

func frameOf(f C.VgioSeen) Frame {
	r := func(v C.double) int { return int(math.Round(float64(v))) }
	return Frame{X: r(f.x), Y: r(f.y), Width: r(f.width), Height: r(f.height)}
}

func onScreen() []Seen {
	var buf [16]C.VgioSeen
	n := int(C.vgio_windowsource_on_screen(&buf[0], C.int(len(buf))))
	seen := make([]Seen, 0, n)
	for _, s := range buf[:n] {
		seen = append(seen, Seen{Number: int(s.number), Frame: frameOf(s)})
	}
	return seen
}

func withTitle(title string, f func(*C.char)) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	f(t)
}

func number(title string) (n int) {
	withTitle(title, func(t *C.char) { n = int(C.vgio_windowsource_number(t)) })
	return n
}

func room(title string) (f Frame) {
	withTitle(title, func(t *C.char) { f = frameOf(C.vgio_windowsource_room(t)) })
	return f
}

func fixed(title string) (ok bool) {
	withTitle(title, func(t *C.char) { ok = C.vgio_windowsource_fixed(t) != 0 })
	return ok
}

func move(title string, x, y int) {
	withTitle(title, func(t *C.char) { C.vgio_windowsource_move(t, C.double(x), C.double(y)) })
}

func closeWindow(title string) {
	withTitle(title, func(t *C.char) { C.vgio_windowsource_close(t) })
}

func press(key string, code int) (ok bool) {
	withTitle(key, func(k *C.char) { ok = C.vgio_windowsource_press(k, C.int(code)) != 0 })
	return ok
}
