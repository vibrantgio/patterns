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
	"github.com/vibrantgio/patterns/splitter"
	"github.com/vibrantgio/theme/tokens"
)

// A window states a deviation rather than a value, and [PlatformList] is what
// it deviates from.
type ListMetrics struct {
	// The column opens at this width where the window kept none.
	Width unit.Dp

	Min unit.Dp

	// ContentFloor stands in for a maximum, because the platform states no
	// maximum for the list.
	ContentFloor unit.Dp
}

// MEASURED off Mail at 1x in both appearances on a window 1400 wide:
// mail-three-column-light.png, mail-three-column-dark.png and the stored
// reference, "What Mail's window measures".
var PlatformList = ListMetrics{Width: 447, Min: 200, ContentFloor: 360}

func (m ListMetrics) resolve() ListMetrics {
	if m.Width <= 0 {
		m.Width = PlatformList.Width
	}
	if m.Min <= 0 {
		m.Min = PlatformList.Min
	}
	if m.ContentFloor <= 0 {
		m.ContentFloor = PlatformList.ContentFloor
	}
	return m
}

// The list column holds no header, MEASURED off Mail: what names the
// collection stands in the toolbar's share over the column, which is where a
// window puts it.
type ListColumn struct {
	// Rows is the one slot that stretches: it runs from the column's own top
	// to the footer or to the column's foot.
	Rows layout.Widget

	// The column draws a hairline of its own width over the footer slot. Nil
	// takes no height at all, hairline included.
	Footer layout.Widget

	// Zero with a Footer set takes the depth the slot reports.
	FooterDepth unit.Dp
}

// The rectangles are in window coordinates. An empty rectangle is a slot
// nothing stands in.
type ListColumnLayout struct {
	Rows, Footer image.Rectangle
}

// The rectangles are in window coordinates. It is its own type rather than
// [PaneLayout] with fields added, because a [PaneLayout] carrying a list
// rectangle would say every two-column window has a list standing empty.
type ThreeColumnLayout struct {
	// Pane is empty where the pane is away, and the list column beside it then
	// reflows to the window's own edge.
	Pane image.Rectangle

	// The seam is the pixel at ContentX-1, and it belongs to neither column.
	ListX, ContentX int

	// RowH and FootTop are the content column's: the height of its document
	// row and the line its footer begins on. The list column runs from RowTop
	// to the window's foot: its footer is its own and the content column's
	// status bar is not over it.
	RowTop, RowH, FootTop int

	ListToolbar, Toolbar image.Rectangle

	// Footer is the content column's footer. An empty rectangle is a slot
	// nothing stands in.
	List, Main, Footer image.Rectangle

	Column     PaneColumnLayout
	ListColumn ListColumnLayout

	// A toolbar carries no fill of its own, so what a control standing in it
	// flattens its foreground onto is the fill of the column under it,
	// continued upward.
	ListFill, ContentFill color.NRGBA
}

// x is a column of the window.
func (g ThreeColumnLayout) ToolbarFillAt(x int) color.NRGBA {
	if x < g.ContentX {
		return g.ListFill
	}
	return g.ContentFill
}

// The platform parts the list from the content with its plain seam, so this
// boundary draws the seam's own colour, unlike the pane's boundary, which
// rides the pane's rim. The hand-hold is shorter than the line: the toolbar is
// the window's own strip and carries the window's drag, so the hold is the
// document row alone.
type ListResize struct {
	// The window holds the state across frames.
	State *splitter.State

	// A zero Max states no ceiling, which is the platform's reading: the
	// content column's [ThreeColumn.ContentFloor] is the whole of the ceiling.
	Min, Max unit.Dp

	// OnChange gets the column's new width, already clamped, for every pointer
	// event that moves it.
	OnChange func(width unit.Dp)

	at      unit.Dp
	dragged bool
}

func (r *ListResize) moved(w unit.Dp) {
	r.at, r.dragged = w, true
	if r.OnChange != nil {
		r.OnChange(w)
	}
}

func (r *ListResize) width(have unit.Dp) unit.Dp {
	if r == nil || !r.dragged {
		return have
	}
	r.dragged = false
	return r.at
}

// The list column's width is absolute and keeps itself across a window resize,
// MEASURED off Mail: the stored reference, "What Mail's window measures".
type ThreeColumn struct {
	// The width is rim to rim. Zero takes [PaneWidthDp].
	PaneWidth unit.Dp

	PaneHidden bool

	Pane PaneColumn

	// Nil is a pane whose width is fixed.
	PaneResize *PaneResize

	// Zero takes [ListMetrics.Width].
	ListWidth unit.Dp

	// The list column may not squeeze the content column under ContentFloor,
	// both on a resize and under a hand on the seam. Zero takes
	// [ListMetrics.ContentFloor]. It is stated once here rather than on each
	// boundary, because it is one measure of one column and two statements of
	// it could disagree.
	ContentFloor unit.Dp

	List ListColumn

	// Nil is a list whose width is fixed.
	ListResize *ListResize

	// The Surface fill shows in the margins around the pane. A window already
	// standing on its surface leaves it zero.
	Surface color.NRGBA

	// ListFill is painted the window's full height, so the column does not
	// read as a block hanging off the toolbar. Zero takes ContentFill, which
	// is what Mail reads: the two columns carry one fill and the seam is what
	// parts them.
	ListFill color.NRGBA

	// ContentFill also stands behind the two corners the pane rounds away from
	// on its flush side, so neither reads as a nick bitten out of the
	// boundary.
	ContentFill color.NRGBA

	// The two shares are two values and not two groups of one, because
	// MEASURED off Mail each share is a composition in its own right. One
	// value with a list group added could state only one end of the list's
	// share.
	ListToolbar, Toolbar Toolbar

	// The button is drawn bare at the pane's trailing corner while the pane
	// stands, and bordered at the leading end of the list's share of the
	// toolbar once the pane is away. Nil is a pane that cannot be sent away.
	Toggle *ToggleSidebar

	// Radius and Density apply only to the bordered drawing of the Toggle
	// Sidebar button.
	Radius  tokens.RadiusScale
	Density tokens.Density

	Main layout.Widget

	// MainFirst records the main slot and replays it under the toolbar's ops,
	// for the reason [TwoColumn.MainFirst] gives.
	MainFirst bool

	// This Footer spans the content column alone. Nil takes no height. The
	// list column's own footer is [ListColumn.Footer].
	Footer      layout.Widget
	FooterDepth unit.Dp

	// Over is laid out last of all, after the shadow, at the box the two
	// document columns share: the surface a control in either share of the
	// toolbar hangs over what stands below it.
	Over layout.Widget

	// A live window leaves it nil and measures; [TwoColumn.WindowButtonsEnd]
	// gives the reason a static render pins it.
	WindowButtonsEnd func() unit.Dp

	// Sent holds the arrangement that the window's frames last sent to the
	// application's update, as [TwoColumn.Sent] does.
	Sent *SentArrangement

	// Report is called once the arrangement is laid out.
	Report func(ThreeColumnLayout)
}

func (f ThreeColumn) metrics() ListMetrics {
	return ListMetrics{Width: f.ListWidth, ContentFloor: f.ContentFloor}.resolve()
}

// Measure lays nothing out, so a window can assert where its columns stand
// without drawing them.
func (f ThreeColumn) Measure(gtx layout.Context, size image.Point) ThreeColumnLayout {
	h := max(size.Y, 0)
	barH := min(max(f.toolbarDepth(gtx), 0), h)
	footH := 0
	if f.Footer != nil {
		footH = min(max(gtx.Dp(f.FooterDepth), 0), h-barH)
	}
	g := ThreeColumnLayout{RowTop: barH, RowH: h - barH - footH, FootTop: h - footH}

	w := f.PaneWidth
	if w <= 0 {
		w = PaneWidthDp
	}
	g.Pane = pane.Bounds(gtx, size, w, f.PaneHidden)
	g.ListX = ContentX(g.Pane)
	listW := f.listWidth(gtx, size, g.ListX)
	g.ContentX = min(g.ListX+listW+splitter.SeamWidth(gtx), size.X)

	if barH > 0 {
		if listW > 0 {
			g.ListToolbar = toolbarBounds(g.ListX, listW, barH)
		}
		if rowW := max(size.X-g.ContentX, 0); rowW > 0 {
			g.Toolbar = toolbarBounds(g.ContentX, rowW, barH)
		}
	}
	if g.RowH > 0 {
		if listW > 0 {
			g.List = image.Rect(g.ListX, g.RowTop, g.ListX+listW, size.Y)
		}
		if g.ContentX < size.X {
			g.Main = image.Rect(g.ContentX, g.RowTop, size.X, g.RowTop+g.RowH)
		}
	}
	if footH > 0 && g.ContentX < size.X {
		g.Footer = image.Rect(g.ContentX, g.FootTop, size.X, size.Y)
	}
	g.ListFill, g.ContentFill = f.listFill(), f.ContentFill
	return g
}

func (f ThreeColumn) listFill() color.NRGBA {
	if f.ListFill.A > 0 {
		return f.ListFill
	}
	return f.ContentFill
}

// Both shares stand at one depth: a toolbar is one strip across the window,
// and two shares at two depths would be two strips.
func (f ThreeColumn) toolbarDepth(gtx layout.Context) int {
	return gtx.Dp(f.Toolbar.depth())
}

func (f ThreeColumn) listWidth(gtx layout.Context, size image.Point, listX int) int {
	m := f.metrics()
	avail := max(size.X-listX-splitter.SeamWidth(gtx), 0)
	w := min(gtx.Dp(m.Width), avail)
	if room := avail - gtx.Dp(m.ContentFloor); w > room {
		w = max(room, min(gtx.Dp(m.Min), avail))
	}
	return max(w, 0)
}

func (f ThreeColumn) buttonsEnd() unit.Dp {
	return TwoColumn{WindowButtonsEnd: f.WindowButtonsEnd}.buttonsEnd()
}

// Layout draws in the order the arrangement reads, which is the focus ring's
// order too. The pane's shadow is painted after every column has painted its
// own fill, for [TwoColumn.Layout]'s reason, and the two boundaries after even
// that, so neither the columns' rows nor the toolbar crossing over them can
// cover a line.
func (f ThreeColumn) Layout(gtx layout.Context, c tokens.PlatformColors) (layout.Dimensions, ThreeColumnLayout) {
	size := gtx.Constraints.Max
	g := f.Measure(gtx, size)

	// Both boundaries are taken hold of before anything is laid out, so the
	// whole frame is drawn where this frame's drag left them. The pane's goes
	// first: the list column is measured from where the pane ends, and a pane
	// that moved in this same frame has already moved that.
	if !g.Pane.Empty() && f.PaneResize != nil {
		f.PaneResize.State.Update(gtx, f.paneProps(gtx, c, size, g))
		if w := f.PaneResize.width(f.PaneWidth); w != f.PaneWidth {
			f.PaneWidth = w
			g = f.Measure(gtx, size)
		}
	}
	if f.ListResize != nil {
		f.ListResize.State.Update(gtx, f.listProps(gtx, c, size, g))
		if w := f.ListResize.width(f.ListWidth); w != f.ListWidth {
			f.ListWidth = w
			g = f.Measure(gtx, size)
		}
	}

	// One press on the one button, wherever this frame is about to put it.
	f.Toggle.drain(gtx)

	// The list's fill is painted first and the content's over the rest, both
	// the window's full height, so the toolbar lies on the fill of whichever
	// column is under it.
	column := g.Column
	PaneFrame{
		Surface:     f.Surface,
		ContentFill: f.listFill(),
		Sidebar: func(gtx layout.Context) layout.Dimensions {
			dims, cl := TwoColumn{Pane: f.Pane, Toggle: f.Toggle, PaneHidden: f.PaneHidden,
				Toolbar: f.listToolbar(), WindowButtonsEnd: f.WindowButtonsEnd}.
				paneColumn(gtx, c, g.Pane.Min)
			column = cl
			return dims
		},
	}.Under(gtx, c, size, g.Pane)
	g.Column = column
	if f.ContentFill.A > 0 && g.ContentX < size.X {
		paint.FillShape(gtx.Ops, f.ContentFill,
			clip.Rect(image.Rect(g.ContentX, 0, size.X, size.Y)).Op())
	}

	var (
		mainCall op.CallOp
		recorded bool
	)
	if f.Main != nil && f.MainFirst && !g.Main.Empty() {
		macro := op.Record(gtx.Ops)
		mgtx := attachment.AvailableRoomAt(gtx, g.Main.Min)
		mgtx = onFill(mgtx, f.ContentFill)
		mgtx.Constraints = layout.Exact(g.Main.Size())
		f.Main(mgtx)
		mainCall = macro.Stop()
		recorded = true
	}

	// Only the list's share leads past the window's control buttons, and only
	// while the pane is away: the pane carries the buttons otherwise, and the
	// content's share never stands at the window's leading edge.
	if !g.ListToolbar.Empty() {
		lead := f.listToolbar()
		buttons, gutter := ToolbarLead(gtx, g.ListX, lead.Lead, f.buttonsEnd(), lead.ButtonFallback)
		st := op.Offset(g.ListToolbar.Min).Push(gtx.Ops)
		bgtx := attachment.AvailableRoomAt(gtx, g.ListToolbar.Min)
		bgtx = onFill(bgtx, g.ListFill)
		bgtx.Constraints = layout.Exact(g.ListToolbar.Size())
		lead.layout(bgtx, buttons, gutter, f.toolbarLead(c))
		st.Pop()
	}
	if !g.Toolbar.Empty() {
		st := op.Offset(g.Toolbar.Min).Push(gtx.Ops)
		bgtx := attachment.AvailableRoomAt(gtx, g.Toolbar.Min)
		bgtx = onFill(bgtx, g.ContentFill)
		bgtx.Constraints = layout.Exact(g.Toolbar.Size())
		f.Toolbar.layout(bgtx, 0, gtx.Dp(f.Toolbar.Lead), nil)
		st.Pop()
	}

	if !g.List.Empty() {
		st := op.Offset(g.List.Min).Push(gtx.Ops)
		lgtx := attachment.AvailableRoomAt(gtx, g.List.Min)
		lgtx = onFill(lgtx, f.listFill())
		lgtx.Constraints = layout.Exact(g.List.Size())
		_, cl := f.List.Layout(lgtx, c)
		for _, r := range []*image.Rectangle{&cl.Rows, &cl.Footer} {
			if !r.Empty() {
				*r = r.Add(g.List.Min)
			}
		}
		g.ListColumn = cl
		st.Pop()
	}

	switch {
	case recorded:
		st := op.Offset(g.Main.Min).Push(gtx.Ops)
		mainCall.Add(gtx.Ops)
		st.Pop()
	case f.Main != nil && !g.Main.Empty():
		st := op.Offset(g.Main.Min).Push(gtx.Ops)
		mgtx := attachment.AvailableRoomAt(gtx, g.Main.Min)
		mgtx = onFill(mgtx, f.ContentFill)
		mgtx.Constraints = layout.Exact(g.Main.Size())
		f.Main(mgtx)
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
	if f.ListResize != nil && g.ContentX < size.X {
		f.layoutListSplitter(gtx, c, size, g)
	}

	if f.Over != nil && g.RowH > 0 {
		st := op.Offset(image.Pt(g.ListX, 0)).Push(gtx.Ops)
		ogtx := attachment.AvailableRoomAt(gtx, image.Pt(g.ListX, 0))
		ogtx.Constraints = layout.Exact(image.Pt(max(size.X-g.ListX, 0), size.Y))
		f.Over(ogtx)
		st.Pop()
	}

	// Sent last, so that a boundary that a hand moved earlier in this frame is
	// sent where it ended up.
	f.Sent.send(gtx, Arrangement{
		PaneWidth: f.PaneWidth,
		ListWidth: f.ListWidth,
		PaneShown: !f.PaneHidden,
	})
	if f.Report != nil {
		f.Report(g)
	}
	return layout.Dimensions{Size: size}, g
}

func (f ThreeColumn) listToolbar() Toolbar {
	t := f.ListToolbar
	t.Metrics.Depth = f.Toolbar.depth()
	return t
}

// The bordered Toggle Sidebar button stands at the list share's leading end
// while the pane is away, because the list is the leading column then.
func (f ThreeColumn) toolbarLead(c tokens.PlatformColors) []layout.Widget {
	t := f.Toggle
	if t == nil || t.Click == nil || !f.PaneHidden {
		return nil
	}
	return []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return ToolbarControl(gtx, c, f.Radius, f.Density, t.Click, t.Mark, t.ToolbarTitle, false)
	}}
}

// Layout reports in the column's own coordinates; [ThreeColumn] carries the
// result into the window's. It is exported because the column is a composition
// in its own right, and a test drives one without a window around it.
func (l ListColumn) Layout(gtx layout.Context, c tokens.PlatformColors) (layout.Dimensions, ListColumnLayout) {
	size := gtx.Constraints.Max
	var rowsH, footH int
	children := []layout.FlexChild{
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if l.Rows == nil {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			dims := l.Rows(gtx)
			rowsH = dims.Size.Y
			return dims
		}),
	}
	if l.Footer != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := l.footer(gtx, c, size.Y)
			footH = dims.Size.Y
			return dims
		}))
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)

	cl := ListColumnLayout{Rows: image.Rect(0, 0, size.X, min(rowsH, size.Y))}
	if footH > 0 {
		cl.Footer = image.Rect(0, max(size.Y-footH, 0), size.X, size.Y)
	}
	return layout.Dimensions{Size: size}, cl
}

// The list column's footer is the pane's footer's own composition: one window
// states one footer, and the two must read alike.
func (l ListColumn) footer(gtx layout.Context, c tokens.PlatformColors, colH int) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return FooterSeam(gtx, c)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return footerSlot(gtx, l.FooterDepth, colH, l.Footer)
		}),
	)
}

// The pane's maximum leaves room for the list column and the content column's
// floor. The list is absolute and does not give way to make room for a wider
// pane.
func (f ThreeColumn) paneProps(gtx layout.Context, c tokens.PlatformColors, size image.Point, g ThreeColumnLayout) splitter.Props {
	r := f.PaneResize
	seamPx := splitter.SeamWidth(gtx)
	marginPx := gtx.Dp(unit.Dp(pane.MarginDp))
	listW := g.ContentX - g.ListX - seamPx
	have := max(size.X-g.ContentX, 0)

	lo := gtx.Dp(r.Min)
	hi := max(min(gtx.Dp(r.Max), size.X-marginPx-seamPx-listW-floorOver(gtx, f.metrics().ContentFloor, have)), lo)
	scale := PxPerDp(gtx)
	return splitter.Props{
		Axis:     layout.Horizontal,
		Boundary: float32(g.Pane.Max.X - seamPx),
		Min:      float32(marginPx + lo - seamPx),
		Max:      float32(marginPx + hi - seamPx),
		Colors:   c,
		Rest:     pane.RimColor(c),
		OnChange: func(at float32) {
			r.moved(Clamp{Min: r.Min, Max: r.Max}.clamp(unit.Dp((at + float32(seamPx-marginPx)) / scale)))
		},
	}
}

// The hand-hold runs along the rows the pane's trailing edge runs straight,
// for [TwoColumn.layoutPaneSplitter]'s reason.
func (f ThreeColumn) layoutPaneSplitter(gtx layout.Context, c tokens.PlatformColors, size image.Point, g ThreeColumnLayout) {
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

// The boundary is the seam's own leading edge, because the splitter draws from
// the boundary outward.
func (f ThreeColumn) listProps(gtx layout.Context, c tokens.PlatformColors, size image.Point, g ThreeColumnLayout) splitter.Props {
	r := f.ListResize
	m := f.metrics()
	seamPx := splitter.SeamWidth(gtx)
	avail := max(size.X-g.ListX-seamPx, 0)
	have := max(size.X-g.ContentX, 0)

	lo := min(gtx.Dp(max(r.Min, m.Min)), avail)
	hi := avail - floorOver(gtx, m.ContentFloor, have)
	if r.Max > 0 {
		hi = min(hi, gtx.Dp(r.Max))
	}
	hi = max(hi, lo)
	scale := PxPerDp(gtx)
	return splitter.Props{
		Axis:     layout.Horizontal,
		Boundary: float32(g.ContentX - seamPx),
		Min:      float32(g.ListX + lo),
		Max:      float32(g.ListX + hi),
		Colors:   c,
		HitSpan:  splitter.Span{Min: g.RowTop, Max: size.Y},
		OnChange: func(at float32) {
			r.moved(unit.Dp((at - float32(g.ListX)) / scale))
		},
	}
}

// The seam runs the window's full height, MEASURED off Mail: it runs from the
// window's top edge to its foot, and up there the toolbar's two shares are
// what it parts (the stored reference, "What Mail's window measures").
func (f ThreeColumn) layoutListSplitter(gtx layout.Context, c tokens.PlatformColors, size image.Point, g ThreeColumnLayout) {
	sgtx := gtx
	sgtx.Constraints = layout.Exact(size)
	f.ListResize.State.Layout(sgtx, f.listProps(gtx, c, size, g))
}
