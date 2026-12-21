package popover

import "gioui.org/layout"

// Arbiter is a plain value with no lock, because every write and every read
// happens during layout, on the one goroutine Gio runs a frame on. Popovers
// arbitrate only with the popovers that share their Arbiter. One Arbiter per
// window is the only scope a lock-free value is safe at, so the package keeps
// no state for a second window to reach. Two popovers that both have no
// Arbiter stay open together.
//
// Claiming top dismisses the incumbent from inside the claimant's own layout
// pass. An incumbent laid out before the claimant keeps its input
// registration for that one frame; the claimant's absorbers are registered
// later and are on top, so the stale pair takes no press.
type Arbiter struct {
	// top is nil when no popover holds top. The state pointer is the identity: it
	// is unique per subscription for as long as anything can reference it.
	top *popoverState
}

// Create one per window and hand it to every popover in that window's tree.
func NewArbiter() *Arbiter { return new(Arbiter) }

// top is reassigned before the callback runs, so an OnDismiss that reaches
// back into release cannot clear the claim it was told about.
func (a *Arbiter) claim(gtx layout.Context, st *popoverState) {
	prev := a.top
	a.top = st
	if prev != nil && prev != st {
		fire(gtx, prev.dismiss)
	}
}

// A popover that was already overtaken does not hold top, so its release
// does nothing and cannot evict the popover that replaced it.
func (a *Arbiter) release(st *popoverState) {
	if a.top == st {
		a.top = nil
	}
}

func (a *Arbiter) isTop(st *popoverState) bool { return a.top == st }
