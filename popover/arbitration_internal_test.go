package popover

import (
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
)

// The arbiter never draws; it only hands the context to an OnDismiss
// callback.
func frameCtx() layout.Context { return layout.Context{Ops: new(op.Ops)} }

func TestArbiterClaimDismissesIncumbent(t *testing.T) {
	var a, b popoverState
	var aDismissed, bDismissed int
	a.dismiss = func(layout.Context) { aDismissed++ }
	b.dismiss = func(layout.Context) { bDismissed++ }

	arb := NewArbiter()
	arb.claim(frameCtx(), &a)
	if aDismissed != 0 || !arb.isTop(&a) {
		t.Fatalf("first claim: aDismissed = %d, isTop(a) = %v; want 0, true", aDismissed, arb.isTop(&a))
	}

	arb.claim(frameCtx(), &b)
	if aDismissed != 1 {
		t.Fatalf("b's claim did not dismiss a; aDismissed = %d, want 1", aDismissed)
	}
	if bDismissed != 0 {
		t.Fatalf("b dismissed itself on claiming; bDismissed = %d, want 0", bDismissed)
	}
	if arb.isTop(&a) || !arb.isTop(&b) {
		t.Fatalf("after b's claim: isTop(a) = %v, isTop(b) = %v; want false, true", arb.isTop(&a), arb.isTop(&b))
	}

	arb.claim(frameCtx(), &b)
	if bDismissed != 0 || !arb.isTop(&b) {
		t.Fatalf("re-claim by the holder: bDismissed = %d, isTop(b) = %v; want 0, true", bDismissed, arb.isTop(&b))
	}
}

func TestArbiterReleaseOnlyByHolder(t *testing.T) {
	var a, b popoverState
	arb := NewArbiter()
	arb.claim(frameCtx(), &a)
	arb.claim(frameCtx(), &b)

	arb.release(&a)
	if !arb.isTop(&b) {
		t.Fatal("a's release evicted b, which had already taken top")
	}
	arb.release(&b)
	if arb.isTop(&b) || arb.top != nil {
		t.Fatalf("b's release left top = %v; want nil", arb.top)
	}
}

func TestArbiterReleaseFromDismissKeepsNewTop(t *testing.T) {
	var a, b popoverState
	arb := NewArbiter()
	a.dismiss = func(layout.Context) { arb.release(&a) }

	arb.claim(frameCtx(), &a)
	arb.claim(frameCtx(), &b)
	if !arb.isTop(&b) {
		t.Fatalf("a's re-entrant release cleared b's claim; top = %v", arb.top)
	}
}

func TestNilArbiterArbitratesAlone(t *testing.T) {
	first, second := newState(Props{}), newState(Props{})
	if first.arb == nil || second.arb == nil {
		t.Fatal("a nil Props.Arbiter left the state with no arbiter at all")
	}
	if first.arb == second.arb {
		t.Errorf("two nil-Arbiter states share an arbiter (%p); each must get its own", first.arb)
	}

	own := NewArbiter()
	if st := newState(Props{Arbiter: own}); st.arb != own {
		t.Errorf("explicit Arbiter was not used; got %p, want %p", st.arb, own)
	}
}
