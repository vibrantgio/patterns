package popover_test

import (
	"context"
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/popover"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const (
	frameW, frameH = 320, 240
)

var (
	frameSize = image.Pt(frameW, frameH)
	// Anti-aliased rounded corners vary slightly between GPU contexts, breaking
	// determinism.
	sharpRadius = tokens.RadiusScale{}
)

// Sharp-edged so that the hit rects are predictable and the goldens stay
// deterministic.
func fixedRect(c color.NRGBA, widthDp, heightDp float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(unit.Dp(widthDp)), gtx.Dp(unit.Dp(heightDp)))
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
		return layout.Dimensions{Size: size}
	}
}

// The default typography's faces are pinned and system fonts are off, so the
// stored images are the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

// ASCII only: no symbol reaches a stored image.
//
// The string length is load-bearing: Left placement puts the surface between
// the centred anchor and the frame edge, and "Sort ascending" leaves 3 px of
// clearance there. A longer line would run off the left of left-dark, where
// the frame cannot grow, because the interaction tests address the anchor by
// hardcoded coordinates in this 320×240 frame.
func textContent(t *testing.T, fg color.NRGBA) layout.Widget {
	t.Helper()
	shaper := defaultShaper(t)
	style := tokens.DefaultTypography.Callout
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		paint.ColorOp{Color: fg}.Add(gtx.Ops)
		material := m.Stop()

		f := typeset.Font(style, font.Normal)
		lbl := typeset.Label(style, 1)
		// Min is dropped so the content reports its own size rather than the
		// popover's.
		gtx.Constraints.Min = image.Point{}
		return typeset.Layout(gtx, shaper, lbl, f, unit.Sp(style.Size), "Sort ascending", material)
	}
}

func scene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

func TestPopoverGolden(t *testing.T) {
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)

	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	darkBG := color.NRGBA{R: 20, G: 20, B: 20, A: 255}

	cases := []struct {
		name      string
		placement popover.Placement
		colors    tokens.PlatformColors
		bg        color.NRGBA
	}{
		{"top-light", popover.Top, tokens.PlatformLight, lightBG},
		{"bottom-light", popover.Bottom, tokens.PlatformLight, lightBG},
		{"left-dark", popover.Left, tokens.PlatformDark, darkBG},
		{"right-dark", popover.Right, tokens.PlatformDark, darkBG},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := popover.Props{
				Anchor:    anchor,
				Content:   textContent(t, tc.colors.Text),
				Placement: tc.placement,
			}
			w := popover.Render(props, true, tc.colors, tokens.Spacing, sharpRadius)
			golden.Render(t, tc.name, frameSize, scene(w, tc.bg))
		})
	}
}

func TestPopoverOpenAndClosedDiffer(t *testing.T) {
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	props := popover.Props{Anchor: anchor, Content: textContent(t, tokens.PlatformLight.Text), Placement: popover.Top}

	open := popover.Render(props, true, tokens.PlatformLight, tokens.Spacing, sharpRadius)
	closed := popover.Render(props, false, tokens.PlatformLight, tokens.Spacing, sharpRadius)

	imgOpen := golden.Capture(t, frameSize, scene(open, bg))
	imgClosed := golden.Capture(t, frameSize, scene(closed, bg))
	if n := golden.PixelDiff(imgOpen, imgClosed); n == 0 {
		t.Error("open and closed popover render identically; expected the surface + tail to appear when open")
	}
}

// State referenced by the layout.Widget closure remains valid for the test's
// lifetime because the rx.Defer scope captures it.
func livePopover(t *testing.T, props popover.Props) layout.Widget {
	t.Helper()
	obs := popover.Popover(rx.Of(theme.Default()), props)
	var w layout.Widget
	if err := obs.Subscribe(context.Background(), func(next layout.Widget, _ error, done bool) {
		if !done && next != nil {
			w = next
		}
	}).Wait(); err != nil {
		t.Fatalf("Popover subscribe: %v", err)
	}
	if w == nil {
		t.Fatal("Popover did not emit an initial layout.Widget")
	}
	return w
}

// ops is reset before layout. Events queued on the router before the call are
// delivered during w's layout pass and r.Frame.
func driveFrame(w layout.Widget, ops *op.Ops, r *gioinput.Router, size image.Point) layout.Dimensions {
	ops.Reset()
	gtx := layout.Context{
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Ops:         ops,
		Source:      r.Source(),
	}
	dims := w(gtx)
	r.Frame(ops)
	return dims
}

func TestOutsideClickInvokesOnDismiss(t *testing.T) {
	var dismissed int
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)
	content := fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36)

	w := livePopover(t, popover.Props{
		Open:      rx.Of(true),
		Anchor:    anchor,
		Content:   content,
		Placement: popover.Top,
		Arbiter:   popover.NewArbiter(),
		OnDismiss: func(_ layout.Context) { dismissed++ },
	})

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, frameSize)
	driveFrame(w, ops, r, frameSize)

	// The frame corner is outside both the anchor, centred ~30 dp around the
	// frame centre, and the surface, above the anchor for Placement=Top.
	corner := f32.Pt(4, 4)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: corner, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(w, ops, r, frameSize)
	if dismissed == 0 {
		t.Fatalf("outside click did not invoke OnDismiss; dismissed = %d", dismissed)
	}
	outsideHits := dismissed

	// The frame centre is inside the anchor.
	centre := f32.Pt(frameW/2, frameH/2)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: centre, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: centre, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(w, ops, r, frameSize)
	if dismissed != outsideHits {
		t.Errorf("anchor click bled through to outside-absorber; OnDismiss went from %d to %d", outsideHits, dismissed)
	}
}

// The caller hands the popover an Exact anchor-sized box, so the anchor
// covers the whole frame and an outside press can only land beyond it.
func TestOutsideClickDismissesWithChipSizedFrame(t *testing.T) {
	var dismissed int
	chip := image.Pt(60, 28)
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)
	content := fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36)

	w := livePopover(t, popover.Props{
		Open:      rx.Of(true),
		Anchor:    anchor,
		Content:   content,
		Placement: popover.Bottom,
		Arbiter:   popover.NewArbiter(),
		OnDismiss: func(_ layout.Context) { dismissed++ },
	})

	chipPos := image.Pt(200, 8)
	coupled := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		defer op.Offset(chipPos).Push(gtx.Ops).Pop()
		cg := gtx
		cg.Constraints = layout.Exact(chip)
		w(cg)
		return layout.Dimensions{Size: size}
	}

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(coupled, ops, r, frameSize)
	driveFrame(coupled, ops, r, frameSize)

	far := f32.Pt(8, float32(frameH-8))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: far, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: far, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(coupled, ops, r, frameSize)
	if dismissed == 0 {
		t.Fatalf("press outside the chip-sized frame did not invoke OnDismiss; dismissed = %d", dismissed)
	}
	outsideHits := dismissed

	centre := f32.Pt(float32(chipPos.X+chip.X/2), float32(chipPos.Y+chip.Y/2))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: centre, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: centre, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(coupled, ops, r, frameSize)
	if dismissed != outsideHits {
		t.Errorf("anchor press bled through to the outside-absorber; OnDismiss went from %d to %d", outsideHits, dismissed)
	}
}

// The claim is a layout-time event, so entering B into the tree is what
// "opening B" means here. Both layout.Widget values are laid out against one
// gtx, the way mvu lays out its layers.
func TestArbitrationDismissesPriorPopover(t *testing.T) {
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)
	content := fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36)

	for _, tc := range []struct {
		name          string
		claimantFirst bool
	}{
		{"incumbent laid out first", false},
		{"claimant laid out first", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var aDismissed, bDismissed int
			// One arbitration set for this test: the scope of arbitration is
			// the scope of the value, so the test cannot disturb, or be
			// disturbed by, any other popover in the process.
			arb := popover.NewArbiter()

			aWidget := livePopover(t, popover.Props{
				Open:      rx.Of(true),
				Anchor:    anchor,
				Content:   content,
				Placement: popover.Top,
				Arbiter:   arb,
				OnDismiss: func(_ layout.Context) { aDismissed++ },
			})
			bWidget := livePopover(t, popover.Props{
				Open:      rx.Of(true),
				Anchor:    anchor,
				Content:   content,
				Placement: popover.Bottom,
				Arbiter:   arb,
				OnDismiss: func(_ layout.Context) { bDismissed++ },
			})

			r := new(gioinput.Router)
			ops := new(op.Ops)

			driveFrame(aWidget, ops, r, frameSize)
			if aDismissed != 0 {
				t.Fatalf("A dismissed before B entered the tree; aDismissed = %d", aDismissed)
			}

			frame := func(gtx layout.Context) layout.Dimensions {
				if tc.claimantFirst {
					bWidget(gtx)
					aWidget(gtx)
				} else {
					aWidget(gtx)
					bWidget(gtx)
				}
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			driveFrame(frame, ops, r, frameSize)
			if aDismissed != 1 {
				t.Fatalf("B's claim did not dismiss A in the same frame; aDismissed = %d, want 1", aDismissed)
			}
			if bDismissed != 0 {
				t.Fatalf("the claimant dismissed itself; bDismissed = %d, want 0", bDismissed)
			}

			driveFrame(frame, ops, r, frameSize)
			if aDismissed != 1 {
				t.Fatalf("dismissal re-fired on a later frame; aDismissed = %d, want 1 (it is an event, not a poll)", aDismissed)
			}
		})
	}
}

// It is the SAME layout.Widget value on all four frames: the one the stream
// emitted for the theme.
func TestOpenNowIsReadEveryFrame(t *testing.T) {
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)

	var open bool
	var contentDraws int
	content := func(gtx layout.Context) layout.Dimensions {
		contentDraws++
		return fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36)(gtx)
	}

	w := livePopover(t, popover.Props{
		OpenNow:   func() bool { return open },
		Anchor:    anchor,
		Content:   content,
		Placement: popover.Top,
		Arbiter:   popover.NewArbiter(),
	})

	r := new(gioinput.Router)
	ops := new(op.Ops)

	driveFrame(w, ops, r, frameSize)
	if contentDraws != 0 {
		t.Fatalf("closed popover laid out its content; contentDraws = %d, want 0", contentDraws)
	}

	open = true
	driveFrame(w, ops, r, frameSize)
	if contentDraws != 1 {
		t.Fatalf("OpenNow flipped true but the same layout.Widget did not open; contentDraws = %d, want 1", contentDraws)
	}
	driveFrame(w, ops, r, frameSize)
	if contentDraws != 2 {
		t.Fatalf("popover did not stay open; contentDraws = %d, want 2", contentDraws)
	}

	open = false
	driveFrame(w, ops, r, frameSize)
	if contentDraws != 2 {
		t.Fatalf("OpenNow flipped false but the popover stayed open; contentDraws = %d, want 2", contentDraws)
	}
}

func TestOpenNowArbitratesOnTheEdge(t *testing.T) {
	anchor := fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28)
	content := fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36)
	arb := popover.NewArbiter()

	var aOpen, bOpen bool
	var aDismissed, bDismissed int
	aWidget := livePopover(t, popover.Props{
		OpenNow:   func() bool { return aOpen },
		Anchor:    anchor,
		Content:   content,
		Arbiter:   arb,
		OnDismiss: func(layout.Context) { aDismissed++; aOpen = false },
	})
	bWidget := livePopover(t, popover.Props{
		OpenNow:   func() bool { return bOpen },
		Anchor:    anchor,
		Content:   content,
		Placement: popover.Bottom,
		Arbiter:   arb,
		OnDismiss: func(layout.Context) { bDismissed++; bOpen = false },
	})
	frame := func(gtx layout.Context) layout.Dimensions {
		aWidget(gtx)
		bWidget(gtx)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	r := new(gioinput.Router)
	ops := new(op.Ops)

	aOpen = true
	driveFrame(frame, ops, r, frameSize)
	if aDismissed != 0 {
		t.Fatalf("A dismissed with nobody to dismiss it; aDismissed = %d", aDismissed)
	}

	bOpen = true
	driveFrame(frame, ops, r, frameSize)
	if aDismissed != 1 || bDismissed != 0 {
		t.Fatalf("B's claim: aDismissed = %d, bDismissed = %d; want 1, 0", aDismissed, bDismissed)
	}

	// B's flag is still true, so a level-guarded claim would re-take top every
	// frame and the two would trade it forever.
	for i := 0; i < 3; i++ {
		driveFrame(frame, ops, r, frameSize)
	}
	if aDismissed != 1 || bDismissed != 0 {
		t.Fatalf("a level-guarded claim re-fired: aDismissed = %d, bDismissed = %d; want 1, 0", aDismissed, bDismissed)
	}
}

// A Props that sets both gets the frame-owned answer, not a silent mixture.
func TestOpenNowWinsOverOpen(t *testing.T) {
	var contentDraws int
	w := livePopover(t, popover.Props{
		Open:    rx.Of(true),
		OpenNow: func() bool { return false },
		Anchor:  fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28),
		Content: func(gtx layout.Context) layout.Dimensions {
			contentDraws++
			return layout.Dimensions{}
		},
		Arbiter: popover.NewArbiter(),
	})
	driveFrame(w, new(op.Ops), new(gioinput.Router), frameSize)
	if contentDraws != 0 {
		t.Fatalf("Open won over OpenNow; contentDraws = %d, want 0", contentDraws)
	}
}

// The scene is wider so an unclamped surface has somewhere to spill to and
// the capture records it.
const roomW = 200

// Nothing clips the frame: a surface that ran off it would still be drawn,
// which is what makes the clamp assertions mean anything.
func inRoom(w layout.Widget, width int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(width, frameH))
		return w(gtx)
	}
}

func fillRun(img *image.RGBA, y int, c color.NRGBA) (lo, hi int, ok bool) {
	b := img.Bounds()
	for x := b.Min.X; x < b.Max.X; x++ {
		r, g, bl, _ := img.At(x, y).RGBA()
		if uint8(r>>8) != c.R || uint8(g>>8) != c.G || uint8(bl>>8) != c.B {
			continue
		}
		if !ok {
			lo, ok = x, true
		}
		hi = x
	}
	return lo, hi, ok
}

// The row's background is read off the row rather than passed in, and only
// across the room the popover was given: a floating surface's shadow carries
// 24 px past it, which is most of that room's width. The background is the
// value the row holds most often, which is the shadow alongside the surface.
// Darker than that is something drawn; lighter is the shadow thinning out
// towards the room's edge.
func drawnRun(img *image.RGBA, y, from, to int) (lo, hi int, ok bool) {
	from = max(from, img.Bounds().Min.X)
	to = min(to, img.Bounds().Max.X)
	sum := func(x int) int {
		r, g, b, _ := img.At(x, y).RGBA()
		return int(r>>8) + int(g>>8) + int(b>>8)
	}
	count := map[int]int{}
	for x := from; x < to; x++ {
		count[sum(x)]++
	}
	bg, best := 0, -1
	for v, n := range count {
		if n > best {
			bg, best = v, n
		}
	}
	for x := from; x < to; x++ {
		if sum(x) == bg {
			continue
		}
		if !ok {
			lo, ok = x, true
		}
		hi = x
	}
	return lo, hi, ok
}

func placementScene(t *testing.T, align popover.Alignment, contentW float32, room int) (*image.RGBA, color.NRGBA) {
	t.Helper()
	colors := tokens.PlatformLight
	props := popover.Props{
		Anchor:    fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28),
		Content:   fixedRect(color.NRGBA{R: 120, G: 120, B: 120, A: 255}, contentW, 36),
		Placement: popover.Bottom,
		Align:     align,
	}
	w := popover.Render(props, true, colors, tokens.Spacing, sharpRadius)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	return golden.Capture(t, frameSize, scene(inRoom(w, room), bg)), colors.WindowBackground
}

// The anchor is 60 wide against a 200-wide frame, so trailing-aligned it
// spans [140, 200] with its midline at 170; the surface is 160 + 2*S3 = 184
// wide, which centred on 170 would run to 262. Clamped it ends on 200.
func TestSurfaceIsNudgedBackInsideTheFrame(t *testing.T) {
	img, fill := placementScene(t, popover.AlignTrailing, 160, roomW)
	// A row between the surface's top edge and its content: the anchor's
	// foot is at 134, the gap is S2, so the surface starts at 142.
	lo, hi, ok := fillRun(img, 148, fill)
	if !ok {
		t.Fatal("no surface pixels on the row under the surface's top edge")
	}
	if hi >= roomW {
		t.Errorf("surface runs to x=%d, past the %d-wide frame it was given", hi, roomW)
	}
	if hi < roomW-3 {
		t.Errorf("surface ends at x=%d; a clamped surface stands on the frame edge at %d", hi, roomW-1)
	}
	if lo < 0 {
		t.Errorf("surface starts at x=%d, off the frame's leading edge", lo)
	}
}

func TestSurfaceWiderThanItsFrameIsLeftAlone(t *testing.T) {
	const room = 60
	img, fill := placementScene(t, popover.AlignTrailing, 160, room)
	lo, hi, ok := fillRun(img, 148, fill)
	if !ok {
		t.Fatal("no surface pixels on the row under the surface's top edge")
	}
	if lo >= 0 && hi < room {
		t.Errorf("surface at [%d,%d] was squeezed into a %d-wide frame it cannot fit", lo, hi, room)
	}
}

// The tail aims at the drawn control's midline, 170 for a 60-wide anchor
// against a 200-wide frame, rather than at the frame's own, 100.
func TestTailPointsAtTheDrawnAnchor(t *testing.T) {
	img, fill := placementScene(t, popover.AlignTrailing, 160, roomW)
	// Mid-tail: the anchor's foot is at 134 and the tail bridges the S2 gap
	// to the surface at 142.
	lo, hi, ok := fillRun(img, 138, fill)
	if !ok {
		t.Fatal("no tail pixels between the anchor's foot and the surface")
	}
	const drawnMid = roomW - 30
	if mid := (lo + hi) / 2; mid < drawnMid-1 || mid > drawnMid+1 {
		t.Errorf("tail centred on x=%d (run [%d,%d]); the drawn anchor's midline is %d", mid, lo, hi, drawnMid)
	}
}

func TestTailMeetsTheAnchorAndTheSurface(t *testing.T) {
	img, fill := placementScene(t, popover.AlignTrailing, 160, roomW)
	const (
		foot     = 134 // the anchor is 28 tall centred in a 240 frame
		edge     = 142 // and the surface stands S2 below it
		drawnMid = roomW - 30
	)
	// Across the surface's own width, where the shadow's band is flat: the
	// corner tiles either side of it are a ramp of their own, and the tail's
	// tip is a sliver a coarser measure would drown.
	surfLo, surfHi, ok := fillRun(img, edge+8, fill)
	if !ok {
		t.Fatalf("no surface fill %d px below its top edge; the scene is not what this reads", 8)
	}
	lo, hi, ok := drawnRun(img, foot, surfLo, surfHi+1)
	if !ok {
		t.Fatalf("the row at the anchor's foot (y=%d) is bare; the tail floats above the anchor", foot)
	}
	if mid := (lo + hi) / 2; mid < drawnMid-2 || mid > drawnMid+2 {
		t.Errorf("what is drawn at the anchor's foot runs [%d,%d]; the tail's tip belongs on %d", lo, hi, drawnMid)
	}
	lo, hi, ok = fillRun(img, edge, fill)
	if !ok {
		t.Fatalf("the surface's top edge (y=%d) is unbroken outline; the tail's base is drawn through", edge)
	}
	if lo > drawnMid-4 || hi < drawnMid+4 {
		t.Errorf("the outline gives way only over [%d,%d]; the tail's base is %d wide about %d", lo, hi, 12, drawnMid)
	}
}

const (
	// The room the popover is handed, across the top of the scene, with the
	// covering sibling filling everything below it.
	stripH = 40

	// The anchor is 60x28 centred in a 320x40 strip, so it spans
	// x [130,190], y [6,34]; Bottom places an 80x36 content in a
	// 80+2*S3 = 104 by 36+2*S3 = 60 surface, centred on x=160 and standing
	// S2 = 8 below the anchor's foot.
	coveredSurfMinX, coveredSurfMinY = 108, 42
	coveredSurfMaxX, coveredSurfMaxY = 212, 102
	// tailRow is between the cover's top edge and the surface's: only the
	// tail is drawn there, and only if it too was deferred.
	tailRow = 41
)

var coverColor = color.NRGBA{R: 255, G: 0, B: 255, A: 255}

// The opaque sibling stands in for a shell's main column, which a shell
// paints after the navigation bar's actions.
func coveredScene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		strip := gtx
		strip.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, stripH))
		w(strip)
		off := op.Offset(image.Pt(0, stripH)).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, coverColor, clip.Rect{
			Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y-stripH),
		}.Op())
		off.Pop()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

func TestSurfaceIsWholeOverALaterSibling(t *testing.T) {
	colors := tokens.PlatformLight
	fill := colors.WindowBackground
	content := color.NRGBA{R: 120, G: 120, B: 120, A: 255}
	props := popover.Props{
		Anchor:    fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28),
		Content:   fixedRect(content, 80, 36),
		Placement: popover.Bottom,
	}
	w := popover.Render(props, true, colors, tokens.Spacing, sharpRadius)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	img := golden.Capture(t, frameSize, coveredScene(w, bg))

	if got := at(img, 8, frameH-8); got != coverColor {
		t.Fatalf("the covering sibling did not paint: (8,%d) is %v, want %v", frameH-8, got, coverColor)
	}
	// Inside the surface, two pixels in from its edge so the outline and its
	// anti-aliasing are out of the way, every pixel is the surface's own
	// fill or its content. A cover pixel here is the defect.
	for y := coveredSurfMinY + 2; y < coveredSurfMaxY-2; y++ {
		for x := coveredSurfMinX + 2; x < coveredSurfMaxX-2; x++ {
			got := at(img, x, y)
			if got == fill || got == content {
				continue
			}
			t.Fatalf("(%d,%d) inside the surface is %v; want the surface fill %v or its content %v", x, y, got, fill, content)
		}
	}
	lo, hi, ok := fillRun(img, tailRow, fill)
	if !ok {
		t.Fatalf("row %d, between the cover's top edge and the surface's, has no tail pixels", tailRow)
	}
	if mid := (lo + hi) / 2; mid < frameW/2-2 || mid > frameW/2+2 {
		t.Errorf("the tail on row %d runs [%d,%d], centred on %d; the anchor's midline is %d", tailRow, lo, hi, mid, frameW/2)
	}
}

func at(img *image.RGBA, x, y int) color.NRGBA {
	r, g, b, _ := img.At(x, y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func pressCounter(tag *int, count *int, c color.NRGBA, widthDp, heightDp float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(unit.Dp(widthDp)), gtx.Dp(unit.Dp(heightDp)))
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		area.Pop()
		for {
			e, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press {
				*count++
			}
		}
		return layout.Dimensions{Size: size}
	}
}

func TestPressOnTheSurfaceReachesTheSurface(t *testing.T) {
	var (
		contentTag, siblingTag int
		contentHits, sibHits   int
		dismissed              int
	)
	props := popover.Props{
		Open:      rx.Of(true),
		Anchor:    fixedRect(color.NRGBA{R: 80, G: 160, B: 220, A: 255}, 60, 28),
		Content:   pressCounter(&contentTag, &contentHits, color.NRGBA{R: 120, G: 120, B: 120, A: 255}, 80, 36),
		Placement: popover.Bottom,
		Arbiter:   popover.NewArbiter(),
		OnDismiss: func(_ layout.Context) { dismissed++ },
	}
	pop := livePopover(t, props)

	sibling := pressCounter(&siblingTag, &sibHits, coverColor, frameW, frameH-stripH)
	scene := func(gtx layout.Context) layout.Dimensions {
		strip := gtx
		strip.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, stripH))
		pop(strip)
		off := op.Offset(image.Pt(0, stripH)).Push(gtx.Ops)
		sibling(gtx)
		off.Pop()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(scene, ops, r, frameSize)
	driveFrame(scene, ops, r, frameSize)

	// The centre of the popover's content, which is also well inside the
	// sibling's band.
	onSurface := f32.Pt((coveredSurfMinX+coveredSurfMaxX)/2, (coveredSurfMinY+coveredSurfMaxY)/2)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: onSurface, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: onSurface, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(scene, ops, r, frameSize)

	if contentHits != 1 {
		t.Errorf("press at %v reached the popover's content %d times, want 1", onSurface, contentHits)
	}
	if sibHits != 0 {
		t.Errorf("press at %v also reached the sibling under the surface %d times", onSurface, sibHits)
	}
	if dismissed != 0 {
		t.Errorf("press on the surface was read as a press outside it; OnDismiss fired %d times", dismissed)
	}

	offSurface := f32.Pt(20, frameH-20)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: offSurface, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: offSurface, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	driveFrame(scene, ops, r, frameSize)
	if contentHits != 1 {
		t.Errorf("press at %v away from the surface reached the popover's content; hits = %d", offSurface, contentHits)
	}
}
