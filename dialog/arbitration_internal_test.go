package dialog

import (
	"image"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/vibrantgio/theme/tokens"
)

func TestArbiterStacksAndRestores(t *testing.T) {
	var outer, inner dialogState
	arb := NewArbiter()

	arb.push(&outer)
	if !arb.isTop(&outer) {
		t.Fatal("the first dialog to open is not in front")
	}

	arb.push(&inner)
	if arb.isTop(&outer) || !arb.isTop(&inner) {
		t.Fatalf("after the inner dialog opened: isTop(outer) = %v, isTop(inner) = %v; want false, true",
			arb.isTop(&outer), arb.isTop(&inner))
	}
	if len(arb.open) != 2 {
		t.Fatalf("the covered dialog left the stack: open = %d, want 2", len(arb.open))
	}

	arb.pop(&inner)
	if !arb.isTop(&outer) {
		t.Fatal("closing the inner dialog did not hand the front back to the outer one")
	}

	arb.pop(&outer)
	if arb.isTop(&outer) || len(arb.open) != 0 {
		t.Fatalf("the last pop left open = %v; want empty", arb.open)
	}
}

func TestArbiterPushDoesNotClimb(t *testing.T) {
	var outer, inner dialogState
	arb := NewArbiter()
	arb.push(&outer)
	arb.push(&inner)

	for i := 0; i < 3; i++ {
		arb.push(&outer)
	}
	if !arb.isTop(&inner) {
		t.Fatal("a repeated push let the covered dialog climb over the one in front")
	}
	if len(arb.open) != 2 {
		t.Fatalf("a repeated push duplicated a stack entry: open = %d, want 2", len(arb.open))
	}
}

func TestArbiterPopFromTheMiddle(t *testing.T) {
	var outer, inner dialogState
	arb := NewArbiter()
	arb.push(&outer)
	arb.push(&inner)

	arb.pop(&outer)
	if !arb.isTop(&inner) {
		t.Fatal("the outer dialog's departure disturbed which dialog is in front")
	}
	if len(arb.open) != 1 {
		t.Fatalf("open = %d after a middle pop, want 1", len(arb.open))
	}

	arb.pop(&outer)
	if !arb.isTop(&inner) || len(arb.open) != 1 {
		t.Fatalf("a second pop of an absent dialog changed the stack: open = %v", arb.open)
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

func TestTrackPushesAndPopsOnTheEdge(t *testing.T) {
	arb := NewArbiter()
	st := newState(Props{Arbiter: arb})

	for i := 0; i < 3; i++ {
		if live := st.track(true); !live {
			t.Fatalf("frame %d: the only open dialog is not live", i)
		}
	}
	if len(arb.open) != 1 {
		t.Fatalf("three open frames pushed %d times, want 1", len(arb.open))
	}

	for i := 0; i < 3; i++ {
		if live := st.track(false); live {
			t.Fatalf("closed frame %d reported live", i)
		}
	}
	if len(arb.open) != 0 {
		t.Fatalf("the close left %d on the stack, want 0", len(arb.open))
	}

	st.wantInitialFocus = false
	if live := st.track(true); !live || len(arb.open) != 1 {
		t.Fatalf("re-open: live = %v, open = %d; want true, 1", live, len(arb.open))
	}
	if !st.wantInitialFocus {
		t.Error("re-opening did not request initial focus")
	}
}

// Pointer rather than keyboard, deliberately: a press needs no focus, so the
// test measures the stack and nothing else.
func TestOnlyTheFrontDialogTakesPointerInput(t *testing.T) {
	arb := NewArbiter()
	shaper := tokens.DefaultTypography.DeterministicShaper()
	tok := resolvedTokens{
		color:   tokens.PlatformLight,
		spacing: tokens.Spacing,
		radius:  tokens.RadiusScale{},
		title:   tokens.DefaultTypography.Title2,
	}

	var outerClosed, innerClosed int
	// HideClose keeps the header free of a live components/button: this test is
	// about the scrim absorber, and a dismissible dialog's backdrop is the dismissing one.
	outerProps := Props{Arbiter: arb, HideClose: true, OnClose: func(layout.Context) { outerClosed++ }}
	innerProps := Props{Arbiter: arb, HideClose: true, OnClose: func(layout.Context) { innerClosed++ }}
	outerSt, innerSt := newState(outerProps), newState(innerProps)

	// The two lines Dialog's own layout.Widget closure runs, over an open flag the
	// test owns instead of an rx emission.
	mk := func(props Props, st *dialogState, open *bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			live := st.track(*open)
			if !*open {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return drawDialog(gtx, shaper, props, tok, st, live, nil)
		}
	}
	outerOpen, innerOpen := true, true
	outerW := mk(outerProps, outerSt, &outerOpen)
	innerW := mk(innerProps, innerSt, &innerOpen)

	frameSize := image.Pt(320, 240)
	r := new(gioinput.Router)
	ops := new(op.Ops)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(frameSize),
			Ops:         ops,
			Source:      r.Source(),
		}
		outerW(gtx)
		innerW(gtx)
		r.Frame(ops)
	}
	// A corner press is guaranteed scrim and never surface.
	corner := f32.Pt(4, 4)
	clickCorner := func() {
		r.Queue(
			pointer.Event{Kind: pointer.Press, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
			pointer.Event{Kind: pointer.Release, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		)
		frame()
	}

	frame()
	if !arb.isTop(innerSt) {
		t.Fatal("the dialog laid out last is not the one in front")
	}

	clickCorner()
	if innerClosed != 1 {
		t.Fatalf("the backdrop press did not reach the dialog in front; innerClosed = %d, want 1", innerClosed)
	}
	if outerClosed != 0 {
		t.Fatalf("the covered dialog answered a press it must not see; outerClosed = %d, want 0", outerClosed)
	}

	innerOpen = false
	frame()
	if !arb.isTop(outerSt) {
		t.Fatal("closing the inner dialog did not hand the front back to the outer one")
	}

	// The outer dialog is laid out before the leaver, so on the frame of the pop it
	// has already been laid out inert and registered no absorbers; it registers
	// them on the frame after. A press in between reaches nothing rather than the
	// wrong dialog.
	frame()

	clickCorner()
	if outerClosed != 1 {
		t.Fatalf("the restored dialog did not answer a backdrop press; outerClosed = %d, want 1", outerClosed)
	}
	if innerClosed != 1 {
		t.Fatalf("the closed dialog answered a press after leaving; innerClosed = %d, want 1", innerClosed)
	}
}

// In TestOnlyTheFrontDialogTakesPointerInput the front dialog is also laid out
// last, so a regression that made covered dialogs live for pointer input would
// pass that test on z-order alone. Here the covered dialog is laid out LAST: it
// opened first from later in the tree, and the front one opened a frame later
// from earlier in the tree. If the covered dialog registered a scrim absorber
// at all, Gio's hit test would hand it the press.
func TestACoveredDialogDrawnLastTakesNoPointerInput(t *testing.T) {
	arb := NewArbiter()
	shaper := tokens.DefaultTypography.DeterministicShaper()
	tok := resolvedTokens{
		color:   tokens.PlatformLight,
		spacing: tokens.Spacing,
		radius:  tokens.RadiusScale{},
		title:   tokens.DefaultTypography.Title2,
	}

	var frontClosed, coveredClosed int
	frontProps := Props{Arbiter: arb, HideClose: true, OnClose: func(layout.Context) { frontClosed++ }}
	coveredProps := Props{Arbiter: arb, HideClose: true, OnClose: func(layout.Context) { coveredClosed++ }}
	frontSt, coveredSt := newState(frontProps), newState(coveredProps)

	mk := func(props Props, st *dialogState, open *bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			live := st.track(*open)
			if !*open {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return drawDialog(gtx, shaper, props, tok, st, live, nil)
		}
	}
	frontOpen, coveredOpen := false, true
	frontW := mk(frontProps, frontSt, &frontOpen)
	coveredW := mk(coveredProps, coveredSt, &coveredOpen)

	frameSize := image.Pt(320, 240)
	r := new(gioinput.Router)
	ops := new(op.Ops)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(frameSize),
			Ops:         ops,
			Source:      r.Source(),
		}
		frontW(gtx)
		coveredW(gtx)
		r.Frame(ops)
	}
	corner := f32.Pt(4, 4)
	clickCorner := func() {
		r.Queue(
			pointer.Event{Kind: pointer.Press, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
			pointer.Event{Kind: pointer.Release, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		)
		frame()
	}

	frame()
	frontOpen = true
	frame()
	if !arb.isTop(frontSt) {
		t.Fatal("the dialog pushed last is not the one in front")
	}

	clickCorner()
	if coveredClosed != 0 {
		t.Fatalf("the covered dialog answered a press because it was drawn last; coveredClosed = %d, want 0", coveredClosed)
	}
	if frontClosed != 1 {
		t.Fatalf("the backdrop press did not reach the dialog in front; frontClosed = %d, want 1", frontClosed)
	}
}
