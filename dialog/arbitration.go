package dialog

// A plain value with no mutex, no atomics and no observable: every write and
// every read happens during layout, on the single goroutine Gio runs a frame
// on. A window is one layout.Widget tree laid out by one goroutine, so one
// Arbiter per window is the only scope a lock-free value is safe at.
type Arbiter struct {
	// Each entry is a dialog's own state pointer, unique for as long as anything
	// can reference it.
	open []*dialogState
}

// Create one per window and hand it to every dialog in that window's tree.
func NewArbiter() *Arbiter { return new(Arbiter) }

// A dialog already on the stack keeps the position it has: a dialog that
// climbed over the one covering it would be the wrong answer.
func (a *Arbiter) push(st *dialogState) {
	for _, x := range a.open {
		if x == st {
			return
		}
	}
	a.open = append(a.open, st)
}

// Popping from the middle is the ordinary case, not an error: an outer dialog
// whose Open goes false while an inner one is still up leaves without
// disturbing which dialog is in front.
func (a *Arbiter) pop(st *dialogState) {
	for i, x := range a.open {
		if x == st {
			a.open = append(a.open[:i], a.open[i+1:]...)
			return
		}
	}
}

func (a *Arbiter) isTop(st *dialogState) bool {
	n := len(a.open)
	return n > 0 && a.open[n-1] == st
}
