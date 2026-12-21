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
	complayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/splitter"
	"github.com/vibrantgio/theme/tokens"
)

// The strip is reserved by the column's arrangement and drawn afterwards,
// which is a statement about the keyboard and not about paint. Focus follows
// the order the ops are written in, and a pane reads header, rows, then the
// strip's marks: a reader who tabs out of the pane's own field means to reach
// what they just filtered for, and the pane's marks come after everything the
// pane is for.
type PaneColumn struct {
	// The Toggle Sidebar button is not one of these: the arrangement puts it
	// last.
	Marks []layout.Widget

	// The header takes the depth it reports. Nil takes none.
	Header layout.Widget

	// Rows is the one slot that stretches: it runs from under the header to
	// the footer or to the pane's own foot.
	Rows layout.Widget

	// The column draws a hairline of the pane's own width over the footer
	// slot. Nil takes no height at all, hairline included.
	Footer layout.Widget

	// Zero with a Footer set takes the depth the slot reports.
	FooterDepth unit.Dp
}

// The rectangles are in window coordinates.
type PaneColumnLayout struct {
	Strip, Header, Rows, Footer image.Rectangle
}

// The rectangles are in window coordinates. A window measures its composition
// against this value rather than recomputing it from the tokens that placed
// it.
type PaneLayout struct {
	// Pane is empty in every state where there is no pane to draw, above all
	// while the pane is away; the content beside it then reflows to the
	// window's own edge.
	Pane image.Rectangle

	// ContentX is the pane's trailing edge, or the window's own edge where
	// there is no pane.
	ContentX int

	// The document row stands between the toolbar and the footer. FootTop is
	// the line that row stops on, which is where the footer begins.
	RowTop, RowH, FootTop int

	// An empty rectangle is a slot nothing stands in.
	Toolbar, Main, Inspector, Footer image.Rectangle

	Column PaneColumnLayout

	// A toolbar carries no fill of its own, so what a control standing in it
	// flattens its foreground onto is the fill of whatever region lies under
	// it, continued upward.
	ToolbarFill, InspectorFill color.NRGBA
}

// x is a column of the window.
func (g PaneLayout) ToolbarFillAt(x int) color.NRGBA {
	if !g.Inspector.Empty() && x >= g.Inspector.Min.X {
		return g.InspectorFill
	}
	return g.ToolbarFill
}

type TwoColumn struct {
	// The width is rim to rim. Zero takes [PaneWidthDp].
	PaneWidth unit.Dp

	PaneHidden bool

	Pane PaneColumn

	// Nil is a pane whose width is fixed.
	PaneResize *PaneResize

	// The Surface fill shows in the margins around the pane. A window already
	// standing on its surface leaves it zero.
	Surface color.NRGBA

	// ContentFill also stands behind the two corners the pane rounds away from
	// on its flush side, so neither reads as a nick bitten out of the
	// boundary.
	ContentFill color.NRGBA

	// InspectorFill is painted the window's full height, so the column does
	// not read as a block hanging off the toolbar. The inspector is chrome, so
	// the fill a window passes here is the platform's chrome material.
	InspectorFill color.NRGBA

	Toolbar Toolbar

	// The button is drawn bare at the pane's trailing corner while the pane
	// stands, and bordered at the toolbar's leading end once the pane is away.
	// Nil is a pane that cannot be sent away.
	Toggle *ToggleSidebar

	// Radius and Density apply only to the bordered drawing of the Toggle
	// Sidebar button.
	Radius  tokens.RadiusScale
	Density tokens.Density

	Main layout.Widget

	// MainFirst records the main slot and replays it under the toolbar's ops,
	// so the toolbar's ops still stand ahead of the column's in the reading
	// order while the column's code has already run. A toolbar that carries a
	// control whose state is the document's answer needs it, such as a find
	// whose count the document settles.
	MainFirst bool

	// This Footer spans the content column's whole width. Nil takes no height.
	Footer      layout.Widget
	FooterDepth unit.Dp

	// Nil takes no width at all, the gap before the inspector included.
	Inspector layout.Widget

	// The width is absolute, so a window resize leaves it alone and the main
	// column absorbs the change.
	InspectorWidth unit.Dp

	// The splitter's band is wider than its line and reaches into both
	// columns, so this gap is not the band: it stops the main column's last
	// pixel standing hard against the seam.
	InspectorGap unit.Dp

	// Nil is an inspector whose width is fixed.
	InspectorResize *InspectorResize

	// Over is laid out last of all, after the shadow, at the content column's
	// own box: the surface a control in the toolbar hangs over what stands
	// below it.
	Over layout.Widget

	// The measurement is a live window's: off a frame it reports zero, and on
	// one it reports whatever the host puts the buttons at. A stored image may
	// depend on neither, so a static render states one. A live window leaves
	// it nil and measures.
	WindowButtonsEnd func() unit.Dp

	// The application's update gives the arrangement sent here to
	// [ArrangementMemory.Update]. A nil Sent sends nothing: a stored render
	// must not write over the file of a real window.
	Sent *SentArrangement

	// Report is called once the arrangement is laid out.
	Report func(PaneLayout)
}

// Measure lays nothing out, so a window can assert where its columns stand
// without drawing them.
func (f TwoColumn) Measure(gtx layout.Context, size image.Point) PaneLayout {
	h := max(size.Y, 0)
	barH := min(max(gtx.Dp(f.Toolbar.depth()), 0), h)
	footH := 0
	if f.Footer != nil {
		footH = min(max(gtx.Dp(f.FooterDepth), 0), h-barH)
	}
	// The two strips are taken in the order they matter when there is no room
	// for either: the toolbar first, because it carries the button that brings
	// a dismissed pane back, and the footer out of what is left, because a
	// window with no height for a document has nothing to report about one.
	g := PaneLayout{RowTop: barH, RowH: h - barH - footH, FootTop: h - footH}
	w := f.PaneWidth
	if w <= 0 {
		w = PaneWidthDp
	}
	g.Pane = pane.Bounds(gtx, size, w, f.PaneHidden)
	g.ContentX = ContentX(g.Pane)

	rowW := max(size.X-g.ContentX, 0)
	if rowW > 0 {
		if barH > 0 {
			g.Toolbar = toolbarBounds(g.ContentX, rowW, barH)
		}
		if footH > 0 {
			g.Footer = image.Rect(g.ContentX, g.FootTop, size.X, size.Y)
		}
	}
	insp, mainW, inspX := f.columns(gtx, size, g.ContentX)
	if g.RowH > 0 {
		g.Main = image.Rect(g.ContentX, g.RowTop, g.ContentX+mainW, g.RowTop+g.RowH)
		if insp > 0 {
			g.Inspector = image.Rect(inspX, g.RowTop, inspX+insp, g.RowTop+g.RowH)
		}
	}
	g.ToolbarFill, g.InspectorFill = f.ContentFill, f.InspectorFill
	return g
}

func (f TwoColumn) columns(gtx layout.Context, size image.Point, contentX int) (inspector, main, inspectorX int) {
	if f.Inspector == nil {
		return 0, max(size.X-contentX, 0), size.X
	}
	gap := max(gtx.Dp(f.InspectorGap), 1)
	insp := gtx.Dp(f.InspectorWidth)
	if avail := size.X - contentX - gap; insp > avail {
		insp = avail
	}
	insp = max(insp, 0)
	main = max(size.X-contentX-gap-insp, 0)
	return insp, main, contentX + main + gap
}

func (f TwoColumn) buttonsEnd() unit.Dp {
	if f.WindowButtonsEnd != nil {
		return f.WindowButtonsEnd()
	}
	return desktop.LeadingInset()
}

// Layout draws in the order the arrangement reads, which is the focus ring's
// order too. The shadow the pane casts is painted after every column has
// painted its own fill: it falls on what stands around the pane, and a column
// painting its fill after the pane has laid out would cover it. patterns/pane
// cuts the pane's own box out of the drawing, so casting it late lands what
// casting it early landed. The boundaries come after even that, so neither the
// columns' rows nor the toolbar crossing over them can cover a line, and a
// press this close to a boundary reaches the boundary.
func (f TwoColumn) Layout(gtx layout.Context, c tokens.PlatformColors) (layout.Dimensions, PaneLayout) {
	size := gtx.Constraints.Max
	g := f.Measure(gtx, size)

	// Both boundaries are taken hold of before anything is laid out, so the
	// whole frame is drawn where this frame's drag left them rather than where
	// the last one did. The pane's goes first: the inspector's bounds are
	// measured from where the pane ends, and a pane that moved in this same
	// frame has already moved that.
	if !g.Pane.Empty() && f.PaneResize != nil {
		f.PaneResize.State.Update(gtx, f.paneProps(gtx, c, size, g))
		// The arrangement is a value built fresh every frame, so a drag
		// this frame reports into the window's own state and back into
		// this value before anything is measured off it.
		if w := f.PaneResize.width(f.PaneWidth); w != f.PaneWidth {
			f.PaneWidth = w
			g = f.Measure(gtx, size)
		}
	}
	if f.Inspector != nil && f.InspectorResize != nil {
		f.InspectorResize.State.Update(gtx, f.inspectorProps(gtx, c, size, g))
		if w := f.InspectorResize.width(f.InspectorWidth); w != f.InspectorWidth {
			f.InspectorWidth = w
		}
	}

	// One press on the one button, wherever this frame is about to put it.
	f.Toggle.drain(gtx)

	column := g.Column
	PaneFrame{
		Surface:     f.Surface,
		ContentFill: f.ContentFill,
		Sidebar: func(gtx layout.Context) layout.Dimensions {
			dims, cl := f.paneColumn(gtx, c, g.Pane.Min)
			column = cl
			return dims
		},
	}.Under(gtx, c, size, g.Pane)
	g.Column = column

	insp, mainW, inspX := f.columns(gtx, size, g.ContentX)

	// The inspector's fill is painted before the toolbar and runs the window's
	// full height, so the two chrome columns are the same shape: one down each
	// edge, with the document between them.
	if insp > 0 && f.InspectorFill.A > 0 {
		paint.FillShape(gtx.Ops, f.InspectorFill,
			clip.Rect(image.Rect(inspX, 0, size.X, size.Y)).Op())
	}

	var (
		mainCall op.CallOp
		recorded bool
	)
	if f.Main != nil && f.MainFirst && g.RowH > 0 && mainW > 0 {
		macro := op.Record(gtx.Ops)
		mgtx := attachment.AvailableRoomAt(gtx, image.Pt(g.ContentX, g.RowTop))
		mgtx = onFill(mgtx, f.ContentFill)
		mgtx.Constraints = layout.Exact(image.Pt(mainW, g.RowH))
		f.Main(mgtx)
		mainCall = macro.Stop()
		recorded = true
	}

	if !g.Toolbar.Empty() {
		buttons, gutter := ToolbarLead(gtx, g.ContentX, f.Toolbar.Lead, f.buttonsEnd(), f.Toolbar.ButtonFallback)
		st := op.Offset(g.Toolbar.Min).Push(gtx.Ops)
		bgtx := attachment.AvailableRoomAt(gtx, g.Toolbar.Min)
		bgtx.Constraints = layout.Exact(g.Toolbar.Size())
		f.Toolbar.layout(bgtx, buttons, gutter, f.toolbarLead(c))
		st.Pop()
	}

	switch {
	case recorded:
		st := op.Offset(image.Pt(g.ContentX, g.RowTop)).Push(gtx.Ops)
		mainCall.Add(gtx.Ops)
		st.Pop()
	case f.Main != nil && g.RowH > 0 && mainW > 0:
		st := op.Offset(image.Pt(g.ContentX, g.RowTop)).Push(gtx.Ops)
		mgtx := attachment.AvailableRoomAt(gtx, image.Pt(g.ContentX, g.RowTop))
		mgtx = onFill(mgtx, f.ContentFill)
		mgtx.Constraints = layout.Exact(image.Pt(mainW, g.RowH))
		f.Main(mgtx)
		st.Pop()
	}

	if f.Inspector != nil && insp > 0 && g.RowH > 0 {
		st := op.Offset(image.Pt(inspX, g.RowTop)).Push(gtx.Ops)
		agtx := attachment.AvailableRoomAt(gtx, image.Pt(inspX, g.RowTop))
		agtx = onFill(agtx, f.InspectorFill)
		agtx.Constraints = layout.Exact(image.Pt(insp, g.RowH))
		f.Inspector(agtx)
		st.Pop()
	}

	if f.Footer != nil && !g.Footer.Empty() {
		st := op.Offset(g.Footer.Min).Push(gtx.Ops)
		fgtx := attachment.AvailableRoomAt(gtx, g.Footer.Min)
		fgtx.Constraints = layout.Exact(g.Footer.Size())
		f.Footer(fgtx)
		st.Pop()
	}

	if !g.Pane.Empty() {
		pane.PaintShadow(gtx, c, g.Pane)
	}

	if !g.Pane.Empty() && f.PaneResize != nil {
		f.layoutPaneSplitter(gtx, c, size, g)
	}
	if f.Inspector != nil && insp > 0 && f.InspectorResize != nil {
		f.layoutInspectorSplitter(gtx, c, size, g)
	}

	if f.Over != nil && g.RowH > 0 {
		st := op.Offset(image.Pt(g.ContentX, 0)).Push(gtx.Ops)
		ogtx := attachment.AvailableRoomAt(gtx, image.Pt(g.ContentX, 0))
		ogtx.Constraints = layout.Exact(image.Pt(max(size.X-g.ContentX, 0), size.Y))
		f.Over(ogtx)
		st.Pop()
	}

	// Sent last, so that a boundary that a hand moved earlier in this frame is
	// sent where it ended up.
	f.Sent.send(gtx, Arrangement{
		PaneWidth:      f.PaneWidth,
		InspectorWidth: f.InspectorWidth,
		PaneShown:      !f.PaneHidden,
	})
	if f.Report != nil {
		f.Report(g)
	}
	return layout.Dimensions{Size: size}, g
}

func (f TwoColumn) toolbarLead(c tokens.PlatformColors) []layout.Widget {
	t := f.Toggle
	if t == nil || t.Click == nil || !f.PaneHidden {
		return nil
	}
	return []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return ToolbarControl(gtx, c, f.Radius, f.Density, t.Click, t.Mark, t.ToolbarTitle, false)
	}}
}

// The result is in window coordinates; origin is the pane's own top-leading
// corner.
func (f TwoColumn) paneColumn(gtx layout.Context, c tokens.PlatformColors, origin image.Point) (layout.Dimensions, PaneColumnLayout) {
	t := f.Toggle
	if f.PaneHidden {
		t = nil
	}
	lead := desktop.BandLeadFrom(f.buttonsEnd(), pane.ButtonGapDp, f.Toolbar.ButtonFallback)
	dims, cl := f.Pane.Layout(gtx, c, lead, t)
	for _, r := range []*image.Rectangle{&cl.Strip, &cl.Header, &cl.Rows, &cl.Footer} {
		if !r.Empty() {
			*r = r.Add(origin)
		}
	}
	return dims, cl
}

// Layout reports in the column's own coordinates; [TwoColumn] carries the
// result into the window's by the pane's origin.
//
// lead is where the strip's content may start, in from the window's leading
// edge: what [ToolbarLead] answers for the toolbar beside it, so the two
// halves of a window's Toggle Sidebar button stand in one window column.
// toggle is that button, drawn bare last of the strip's marks; nil is a pane
// that cannot be sent away, and the arrangement passes nil while the pane is
// already away.
//
// It is exported because the pane's column is a composition in its own right:
// a window renders a picture of its own pane alone, and a test drives one
// without a window around it.
func (p PaneColumn) Layout(gtx layout.Context, c tokens.PlatformColors, lead unit.Dp, toggle *ToggleSidebar) (layout.Dimensions, PaneColumnLayout) {
	size := gtx.Constraints.Max
	stripH := min(gtx.Dp(unit.Dp(pane.StripDp)), size.Y)

	// The header's offset is the strip's depth, and the rows' offset is known
	// by the time they are laid out, so each child is given the available room
	// moved by its own offset.
	var headH, rowsH, footH int
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(size.X, stripH)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.Header == nil {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			dims := p.Header(attachment.AvailableRoomAt(gtx, image.Pt(0, stripH)))
			headH = dims.Size.Y
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if p.Rows == nil {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			dims := p.Rows(attachment.AvailableRoomAt(gtx, image.Pt(0, stripH+headH)))
			rowsH = dims.Size.Y
			return dims
		}),
	}
	if p.Footer != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := p.footer(gtx, c, size.Y)
			footH = dims.Size.Y
			return dims
		}))
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)

	// The strip is drawn after the slots it was reserved ahead of, which is
	// a statement about focus order and not about paint.
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(size.X, stripH))
	p.strip(sgtx, c, lead, toggle)

	headTop := stripH
	rowsTop := min(headTop+headH, size.Y)
	rowsBot := min(rowsTop+rowsH, size.Y)
	cl := PaneColumnLayout{
		Strip: image.Rect(0, 0, size.X, stripH),
		Rows:  image.Rect(0, rowsTop, size.X, rowsBot),
	}
	if headH > 0 {
		cl.Header = image.Rect(0, headTop, size.X, rowsTop)
	}
	if footH > 0 {
		cl.Footer = image.Rect(0, max(size.Y-footH, 0), size.X, size.Y)
	}
	return layout.Dimensions{Size: size}, cl
}

// The pane's own marks come first and the Toggle Sidebar button last, because
// a pane's own Toggle Sidebar button is the pane talking about itself and
// nothing the pane is for may stand behind it.
func (p PaneColumn) strip(gtx layout.Context, c tokens.PlatformColors, lead unit.Dp, toggle *ToggleSidebar) layout.Dimensions {
	marks := p.Marks
	if t := toggle; t != nil && t.Click != nil {
		marks = append(append([]layout.Widget{}, marks...), func(gtx layout.Context) layout.Dimensions {
			return PaneMark(gtx, c, t.Click, t.Mark, t.PaneTitle)
		})
	}
	// The row centres the marks and places them from the end, so a mark's
	// offset is decided only after it is laid out: the row places the tooltip
	// surfaces of the marks once it has placed them.
	skip := max(lead-pane.MarginDp, 0)
	children := make([]attachment.PlacedChild, 0, 2*len(marks)+2)
	children = append(children,
		attachment.PlacedRigid(complayout.HSpacer(float32(skip))),
		attachment.PlacedFlexed(1, pane.DragFill))
	for i, w := range marks {
		if i > 0 {
			children = append(children, attachment.PlacedRigid(pane.DragSpacer(pane.MarkGapDp)))
		}
		children = append(children, attachment.PlacedRigid(w))
	}
	children = append(children, attachment.PlacedRigid(pane.DragSpacer(pane.MarginDp)))
	return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, children...)
}

// colH is the column's height, the edge the footer is placed against.
func (p PaneColumn) footer(gtx layout.Context, c tokens.PlatformColors, colH int) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return FooterSeam(gtx, c)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return footerSlot(gtx, p.FooterDepth, colH, p.Footer)
		}),
	)
}

// gtx's available room is in the column's coordinates. A slot that takes its
// own depth is placed only after it is laid out: it is laid out with an
// [attachment.Surfaces] set, and its tooltip surfaces are placed once its
// depth is known, in the area moved by the offset that depth gives. The slot's
// ops are replayed at that offset, so the surfaces are placed from inside
// them.
func footerSlot(gtx layout.Context, depth unit.Dp, colH int, slot layout.Widget) layout.Dimensions {
	if depth <= 0 {
		sgtx, s := attachment.WithSurfaces(gtx)
		dims := slot(sgtx)
		attachment.PlaceSurfacesAt(gtx, s, image.Pt(0, colH-dims.Size.Y))
		return dims
	}
	h := gtx.Dp(depth)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
	return slot(attachment.AvailableRoomAt(gtx, image.Pt(0, colH-h)))
}

// FooterSeam draws the seam's own width in the seam's own colour, so neither
// footer in a window states which line it is.
func FooterSeam(gtx layout.Context, c tokens.PlatformColors) layout.Dimensions {
	h := splitter.SeamWidth(gtx)
	w := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, splitter.SeamColor(c), clip.Rect(image.Rect(0, 0, w, h)).Op())
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// The pane stands one margin inside the window's leading edge, so its width
// and its trailing edge differ by that margin, which is what the boundary
// carries and the report takes back off.
func (f TwoColumn) paneProps(gtx layout.Context, c tokens.PlatformColors, size image.Point, g PaneLayout) splitter.Props {
	r := f.PaneResize
	seamPx := splitter.SeamWidth(gtx)
	marginPx := gtx.Dp(unit.Dp(pane.MarginDp))
	insp, mainW, _ := f.columns(gtx, size, g.ContentX)
	gap := 0
	if f.Inspector != nil {
		gap = max(gtx.Dp(f.InspectorGap), 1)
	}

	lo := gtx.Dp(r.Min)
	hi := max(min(gtx.Dp(r.Max), size.X-marginPx-gap-insp-floorOver(gtx, r.Floor, mainW)), lo)
	scale := PxPerDp(gtx)
	return splitter.Props{
		Axis:     layout.Horizontal,
		Boundary: float32(g.Pane.Max.X - seamPx),
		Min:      float32(marginPx + lo - seamPx),
		Max:      float32(marginPx + hi - seamPx),
		Colors:   c,
		// At rest the line IS the pane's rim, so it draws the rim's own
		// colour; under a hand it firms as every other boundary does.
		Rest: pane.RimColor(c),
		OnChange: func(at float32) {
			r.moved(Clamp{Min: r.Min, Max: r.Max}.clamp(unit.Dp((at + float32(seamPx-marginPx)) / scale)))
		},
	}
}

// The line is the pane's rim, so it stops where the rim curves away: a line
// carried through a rounded corner would leave a pixel of itself out on the
// window's own surface. The hand-hold runs the same rows as the line, since a
// boundary a reader may take hold of along part of the length it is drawn at
// reads as two boundaries, one live and one not.
func (f TwoColumn) layoutPaneSplitter(gtx layout.Context, c tokens.PlatformColors, size image.Point, g PaneLayout) {
	top, bottom := pane.EdgeSpan(gtx, g.Pane)
	h := bottom - top
	if g.Pane.Dy() <= 0 || h <= 0 {
		return
	}
	st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(size.X, h))
	f.PaneResize.State.Layout(sgtx, f.paneProps(gtx, c, size, g))
	st.Pop()
}

func (f TwoColumn) inspectorProps(gtx layout.Context, c tokens.PlatformColors, size image.Point, g PaneLayout) splitter.Props {
	r := f.InspectorResize
	gap := max(gtx.Dp(f.InspectorGap), 1)
	_, mainW, inspX := f.columns(gtx, size, g.ContentX)

	lo := gtx.Dp(r.Min)
	hi := max(min(gtx.Dp(r.Max), size.X-g.ContentX-gap-floorOver(gtx, r.Floor, mainW)), lo)
	scale := PxPerDp(gtx)
	return splitter.Props{
		Axis:     layout.Horizontal,
		Boundary: float32(inspX),
		Min:      float32(size.X - hi),
		Max:      float32(size.X - lo),
		Colors:   c,
		HitSpan:  splitter.Span{Min: g.RowTop, Max: g.RowTop + g.RowH},
		OnChange: func(at float32) {
			r.moved(Clamp{Min: r.Min, Max: r.Max}.clamp(unit.Dp((float32(size.X) - at) / scale)))
		},
	}
}

// The line runs the window's whole height, the toolbar included: the inspector
// and the main column are two regions floor to ceiling and the one toolbar
// lies across both of them. MEASURED off Mail: the stored reference, "What
// Mail's window measures". The hand-hold is shorter than the line: the toolbar
// is the window's own strip and carries the window's drag, so the hold is the
// document row alone.
func (f TwoColumn) layoutInspectorSplitter(gtx layout.Context, c tokens.PlatformColors, size image.Point, g PaneLayout) {
	if size.Y <= 0 {
		return
	}
	sgtx := gtx
	sgtx.Constraints = layout.Exact(size)
	f.InspectorResize.State.Layout(sgtx, f.inspectorProps(gtx, c, size, g))
}
