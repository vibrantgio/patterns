package shell

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// It is patterns/sidebar's ExpandedWidth and not a second statement of it: that
// package took the reading and owns it, and a pane frame standing a sidebar in
// its pane cannot be a column wider or narrower than the column it holds.
const PaneWidthDp = sidebar.ExpandedWidth

// The pane's own top strip is cut from the same measured inset as the band, one
// margin higher, so a control centred in the band and one centred in the strip
// stand on one line.
type PaneFrame struct {
	// The width is measured rim to rim. Zero means [PaneWidthDp].
	Width unit.Dp

	Hidden bool

	// It shows in the margins around the pane. A window that already paints its
	// surface in a layer beneath this frame leaves it zero and the frame paints
	// none.
	Surface color.NRGBA

	// It also stands behind the two corners the pane rounds away from on its flush
	// side, so that neither reads as a nick of the window's surface bitten out of
	// the boundary.
	ContentFill color.NRGBA

	// It stands behind the flush side's two corners over the band's rows, for a
	// window whose band paints a fill of its own. Zero leaves the whole flush side
	// on ContentFill, which is the arrangement of a band that carries no fill.
	BandFill color.NRGBA

	// It is laid out at the pane's full size and clipped to it.
	Sidebar layout.Widget

	// It is laid out [pane.BandDp] deep.
	Band layout.Widget

	Main layout.Widget
}

// The rectangle is in the coordinates of a window of the given size, and empty
// in every state where there is no pane to draw. It is separate from the
// drawing so that a window can measure its own arrangement without laying
// anything out.
func (f PaneFrame) Bounds(gtx layout.Context, size image.Point) image.Rectangle {
	w := f.Width
	if w <= 0 {
		w = PaneWidthDp
	}
	return pane.Bounds(gtx, size, w, f.Hidden)
}

// An empty bounds gives the window's own leading edge.
func ContentX(bounds image.Rectangle) int {
	if bounds.Empty() {
		return 0
	}
	return bounds.Max.X
}

// It is exported because a window whose columns are arranged its own way still
// passes this half of the frame through unchanged. Such a caller calls Under
// where the reading order wants the pane, first, before its own columns, lays
// its columns out, and casts the pane's shadow with [pane.PaintShadow] once they
// have painted.
func (f PaneFrame) Under(gtx layout.Context, c tokens.PlatformColors, size image.Point, bounds image.Rectangle) {
	if f.Surface.A > 0 {
		paint.FillShape(gtx.Ops, f.Surface, clip.Rect{Max: size}.Op())
	}
	x := ContentX(bounds)
	if f.ContentFill.A > 0 && x < size.X {
		paint.FillShape(gtx.Ops, f.ContentFill,
			clip.Rect(image.Rect(x, 0, size.X, size.Y)).Op())
	}
	if bounds.Empty() {
		return
	}
	if f.BandFill.A > 0 {
		band := min(max(gtx.Dp(unit.Dp(pane.BandDp)), bounds.Min.Y), bounds.Max.Y)
		top, rest := bounds, bounds
		top.Max.Y, rest.Min.Y = band, band
		pane.FillTrailingCorners(gtx, f.BandFill, top)
		pane.FillTrailingCorners(gtx, f.ContentFill, rest)
	} else {
		pane.FillTrailingCorners(gtx, f.ContentFill, bounds)
	}
	pane.Layout(gtx, c, bounds, f.Sidebar)
}

// The order of composition is the reading order, which is the focus ring's
// too.
//
// The shadow is cast after the columns because the ramp falls on what stands
// around the pane: a column that paints its own surface after the pane has laid
// out would cover it.
func (f PaneFrame) Layout(gtx layout.Context, c tokens.PlatformColors) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := f.Bounds(gtx, size)
	f.Under(gtx, c, size, bounds)

	x := ContentX(bounds)
	w := size.X - x
	if w <= 0 {
		pane.PaintShadow(gtx, c, bounds)
		return layout.Dimensions{Size: size}
	}
	band := min(gtx.Dp(unit.Dp(pane.BandDp)), size.Y)
	if f.Band != nil && band > 0 {
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		bgtx := attachment.AvailableRoomAt(gtx, image.Pt(x, 0))
		bgtx = onFill(bgtx, f.ContentFill)
		bgtx = onFill(bgtx, f.BandFill)
		bgtx.Constraints = layout.Exact(image.Pt(w, band))
		f.Band(bgtx)
		st.Pop()
	}
	if f.Main != nil && size.Y-band > 0 {
		st := op.Offset(image.Pt(x, band)).Push(gtx.Ops)
		mgtx := attachment.AvailableRoomAt(gtx, image.Pt(x, band))
		mgtx = onFill(mgtx, f.ContentFill)
		mgtx.Constraints = layout.Exact(image.Pt(w, size.Y-band))
		f.Main(mgtx)
		st.Pop()
	}
	pane.PaintShadow(gtx, c, bounds)
	return layout.Dimensions{Size: size}
}

// A zero fill is a region that paints nothing of its own, so gtx stays as it
// is.
func onFill(gtx layout.Context, fill color.NRGBA) layout.Context {
	if fill.A == 0 {
		return gtx
	}
	return typeset.WithFill(gtx, fill)
}
