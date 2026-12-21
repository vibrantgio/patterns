package pane

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/effects/depth"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// No number here reads a density or a spacing step: a pane's inset belongs
// to the window it is set into, not to how tightly its rows are set.
const (
	// MarginDp is also the air the strip keeps at its trailing end. MEASURED,
	// voicememos-multi-folder-2026-09-18.png: eight pixels of the window's own
	// plane show on the leading, top and bottom sides. Those slivers claim no
	// window drag: a move action there would promise a handle too thin to hit.
	MarginDp = 8

	// MEASURED, voicememos-multi-folder-2026-09-18.png: a circle fitted to the
	// rim's centreline gives r=17.35, and the window's own corner fits r=25.94,
	// so the pane's rounding is the window's own less the inset it stands at.
	RadiusDp = 26 - MarginDp

	// The platform draws the rim at one pixel on every side of every stored pane.
	RimDp = 1

	// MEASURED, voicememos-multi-folder-2026-09-18.png: the three 14 px circles
	// run x 75-134 and y 57-70, nineteen pixels in from the glass on both axes.
	// Finder, Mail, Notes and Voice Memos all draw the circles nineteen pixels in
	// from the glass on both axes. Unasked, the toolkit puts the buttons at nine,
	// the inset of the platform's compact windows, so a window that wants this
	// placement states it.
	ButtonInsetDp = 19

	// The buttons' inset is measured from the glass and the strip from the
	// pane's own edge, so the strip gives the margin back at both ends. That puts
	// the buttons' centre line on the strip's middle.
	StripDp = 2*(ButtonInsetDp-MarginDp) + desktop.WindowButtonDiameter

	// 52 is the band every stored toolbar capture measures: 8 px above a 36 px
	// control and 8 below it. The pane's own top edge is one margin inside it.
	BandDp = 2*ButtonInsetDp + desktop.WindowButtonDiameter

	// MEASURED at 1x, voicememos-window.png: the three circles run x 19-78 and the
	// sidebar toggle's capsule begins at x=96. [desktop.LeadingInset] reports the
	// bare glass where the third circle ends, with no air of its own, so the air
	// is a number of the strip's own.
	ButtonGapDp = 17

	// MEASURED, voicememos-multi-folder-2026-09-18.png: the two marks' drawn
	// centres are 42 apart, which leaves eighteen between the 24 dp mark boxes. A
	// caller passes it between two controls given to the shell's placing row.
	MarkGapDp = 18
)

// No pane state, screen or content enters into these numbers, so dismissing
// the pane moves none of the window's buttons.
var Buttons = desktop.ButtonRunAt(ButtonInsetDp)

// Surface is a function of the set rather than a field, so that code holding
// a whole set and code holding a frame-time snapshot name the same fill.
func Surface(c tokens.PlatformColors) color.NRGBA {
	return c.SidebarMaterial
}

// The platform's rim is opaque in both appearances, so nothing is flattened
// here.
func RimColor(c tokens.PlatformColors) color.NRGBA {
	return c.PaneRim
}

// The three values were fitted together off one capture, and [PaintShadow]
// uses them together.
func Shadow(c tokens.PlatformColors) tokens.DropShadow {
	return c.PaneShadow
}

// Bounds is separate from the drawing so that a frame can measure its
// arrangement without laying anything out. The rectangle is empty when the
// pane is hidden, when the window has no area, and when the window is too
// small to set anything into; a caller reads the emptiness rather than a flag.
// Hidden, the pane takes no width, and the caller lays its content out from
// the window's own leading edge. The pane and its margin never take more than
// half the window: a narrow window owes its document a readable column first.
func Bounds(gtx layout.Context, size image.Point, width unit.Dp, hidden bool) image.Rectangle {
	if hidden || size.X <= 0 || size.Y <= 0 {
		return image.Rectangle{}
	}
	margin := gtx.Dp(unit.Dp(MarginDp))
	w := gtx.Dp(width)
	if maxW := size.X/2 - margin; w > maxW {
		w = maxW
	}
	if w <= 0 || size.Y <= 2*margin {
		return image.Rectangle{}
	}
	return image.Rect(margin, margin, margin+w, size.Y-margin)
}

// Layout does not paint the shadow: the ramp falls on the column around the
// pane, whose surface is painted after the pane and would cover it. The caller
// calls [PaintShadow] where its own painting is done.
//
// The contents are clipped to the fill, so a scrolled row cannot cross an
// edge, poke through a corner or paint over the rim. An empty rectangle draws
// nothing; a nil contents draws the pane with nothing in it. Layout moves the
// available room and the floating surfaces to the pane's origin with
// [attachment.AvailableRoomAt], so a floating surface in the contents is
// placed against the window, not clipped by the fill.
func Layout(gtx layout.Context, c tokens.PlatformColors, bounds image.Rectangle, contents layout.Widget) {
	if bounds.Empty() {
		return
	}
	r := gtx.Dp(unit.Dp(RadiusDp))
	w := max(gtx.Dp(unit.Dp(RimDp)), 1)

	// Two concentric fills rather than a stroke: a stroke is centred on its path
	// and antialiases both of its sides, so a one-pixel stroke arrives as two rows
	// of half-strength colour. The rim is inside the pane's rectangle, because
	// half a line on the plane outside would blur the boundary that shows where
	// the pane stops.
	rr := clip.RRect{Rect: bounds, NE: r, NW: r, SE: r, SW: r}
	paint.FillShape(gtx.Ops, RimColor(c), rr.Op(gtx.Ops))
	inner := clip.RRect{Rect: bounds.Inset(w), NE: max(r-w, 0), NW: max(r-w, 0), SE: max(r-w, 0), SW: max(r-w, 0)}
	paint.FillShape(gtx.Ops, Surface(c), inner.Op(gtx.Ops))
	if contents == nil {
		return
	}
	defer inner.Push(gtx.Ops).Pop()
	defer op.Offset(bounds.Min).Push(gtx.Ops).Pop()
	gtx = attachment.AvailableRoomAt(gtx, bounds.Min)
	gtx = typeset.WithFill(gtx, Surface(c))
	gtx.Constraints = layout.Exact(bounds.Size())
	contents(gtx)
}

// Call it after whatever stands around the pane is painted: a document column
// fills its own surface after the pane has laid out, and that fill covers the
// ramp. A caller that paints nothing over the ramp calls it wherever it
// likes. The pane's own box is cut out of the drawing, and the pane's fill is
// opaque, so a late call lands the same image as an early one.
func PaintShadow(gtx layout.Context, c tokens.PlatformColors, bounds image.Rectangle) {
	if bounds.Empty() {
		return
	}
	sh := Shadow(c)
	extent := gtx.Dp(unit.Dp(sh.Reach))
	if sh.Peak.A == 0 || extent <= 0 {
		return
	}
	r := gtx.Dp(unit.Dp(RadiusDp))
	sunk := bounds.Add(image.Pt(0, gtx.Dp(unit.Dp(sh.Offset))))
	// One pixel of slack keeps the ramp's last column inside the outer contour.
	all := bounds.Union(sunk).Inset(-extent - 1)
	defer clip.Outline{Path: ringPath(gtx.Ops, all, bounds, r)}.Op().Push(gtx.Ops).Pop()
	depth.Shadow(gtx, bounds, r, sh)
}

// 4/3·(√2−1): the control-point ratio that best approximates a quarter circle.
const bezierCircle = 0.55228475

// The inner contour is wound the other way from the outer, so it is a hole
// under the non-zero winding rule Gio fills outlines by.
func ringPath(ops *op.Ops, outer, box image.Rectangle, radius int) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)

	// The outer contour, clockwise on a screen whose y runs down.
	p.MoveTo(f32.Pt(float32(outer.Min.X), float32(outer.Min.Y)))
	p.LineTo(f32.Pt(float32(outer.Max.X), float32(outer.Min.Y)))
	p.LineTo(f32.Pt(float32(outer.Max.X), float32(outer.Max.Y)))
	p.LineTo(f32.Pt(float32(outer.Min.X), float32(outer.Max.Y)))
	p.Close()

	// The pane's box, counter-clockwise.
	x0, y0 := float32(box.Min.X), float32(box.Min.Y)
	x1, y1 := float32(box.Max.X), float32(box.Max.Y)
	r := float32(radius)
	k := bezierCircle * r
	p.MoveTo(f32.Pt(x0, y0+r))
	p.LineTo(f32.Pt(x0, y1-r))
	p.CubeTo(f32.Pt(x0, y1-r+k), f32.Pt(x0+r-k, y1), f32.Pt(x0+r, y1))
	p.LineTo(f32.Pt(x1-r, y1))
	p.CubeTo(f32.Pt(x1-r+k, y1), f32.Pt(x1, y1-r+k), f32.Pt(x1, y1-r))
	p.LineTo(f32.Pt(x1, y0+r))
	p.CubeTo(f32.Pt(x1, y0+r-k), f32.Pt(x1-r+k, y0), f32.Pt(x1-r, y0))
	p.LineTo(f32.Pt(x0+r, y0))
	p.CubeTo(f32.Pt(x0+r-k, y0), f32.Pt(x0, y0+r-k), f32.Pt(x0, y0+r))
	p.Close()

	return p.End()
}

// Behind a corner arc on the flush side stands the region the pane abuts,
// not the window's surface; without this fill the two arcs read as nicks in
// the boundary. Call it before [Layout]. A caller that shows the surface on
// all four sides of the pane does not call it.
func FillTrailingCorners(gtx layout.Context, fill color.NRGBA, bounds image.Rectangle) {
	r := gtx.Dp(unit.Dp(RadiusDp))
	if bounds.Empty() || r <= 0 {
		return
	}
	strip := image.Rect(bounds.Max.X-r, bounds.Min.Y, bounds.Max.X, bounds.Max.Y)
	paint.FillShape(gtx.Ops, fill, clip.Rect(strip).Op())
}

// The rows are in the coordinates bounds is stated in. A splitter on that
// edge draws and takes hold over these rows and no others, so its line neither
// crosses a rounded corner nor leaves a pixel on the window's plane. The
// answer is empty where the pane is too short to have a straight run.
func EdgeSpan(gtx layout.Context, bounds image.Rectangle) (top, bottom int) {
	r := gtx.Dp(unit.Dp(RadiusDp))
	top, bottom = bounds.Min.Y+r, bounds.Max.Y-r
	if bottom < top {
		return 0, 0
	}
	return top, bottom
}

// SeamTop does not say where a seam starts: a seam between two columns runs
// the window's full height, as the platform's own three-column windows draw it.
func SeamTop(gtx layout.Context, bounds image.Rectangle) int {
	top := bounds.Min.Y + gtx.Dp(unit.Dp(BandDp))
	return min(top, bounds.Max.Y)
}

// Under a full-size content treatment the top strip gets no drag of its own,
// so the window's top edge is a handle only where the pane places one. Place
// it over empty space only: a move action takes the press before any control
// beneath it sees it.
func DragSpacer(w unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return desktop.DragRun(gtx, gtx.Dp(w))
	}
}

func DragFill(gtx layout.Context) layout.Dimensions {
	return desktop.DragRun(gtx, gtx.Constraints.Min.X)
}
