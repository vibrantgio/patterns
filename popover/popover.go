package popover

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/effects/depth"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

type Placement = attachment.Side

const (
	Top    = attachment.Top
	Bottom = attachment.Bottom
	Left   = attachment.Left
	Right  = attachment.Right
)

// The anchor draws the shape it has, and the alignment sets that shape against
// an edge of the frame, so the popover knows the drawn rect and aims the tail
// at it. An anchor that widens its own report to reach an edge leaves the
// popover aiming at the middle of a box nothing was drawn in.
type Alignment int

const (
	// A frame cut to the anchor's own size wants AlignCenter.
	AlignCenter Alignment = iota

	AlignLeading

	AlignTrailing
)

// Presses land anywhere in the window, and every one outside this popover
// dismisses it, so the margin is larger than any display.
const outsideMargin = unit.Dp(8192)

// The tail's depth is not a constant: it is the gap the placement left
// between the surface and the anchor, so the tail always bridges exactly.
const tailRun = unit.Dp(12)

// strokeWidth is also the depth the tail's fill reaches back into the
// surface, so the outline is interrupted rather than drawn across the tail's
// base.
const strokeWidth = unit.Dp(1)

// Anchor must be non-nil. A nil Content draws an empty surface of minimum
// size. OnDismiss is called when a press lands outside both the anchor and
// the surface, or when another popover in the same Arbiter takes top. It is
// called once per dismissal, during layout, and must not draw. OnDismiss may
// be nil.
type Props struct {
	// A nil Open is a constant false. Use Open when open-ness is model state on a
	// stream, and OpenNow when it is frame-scoped state the caller owns.
	Open rx.Observable[bool]

	// OpenNow is read during layout, once per frame. A non-nil OpenNow is the whole
	// answer and Open is ignored; Popover then emits again only when the theme
	// changes.
	OpenNow func() bool

	Anchor    layout.Widget
	Content   layout.Widget
	Placement Placement
	OnDismiss func(gtx layout.Context)

	Align Alignment

	// AvailableRoom is asked on every frame the surface is drawn, in the
	// coordinates the popover is laid out in. A window passes
	// [attachment.AvailableRoom]. When no room is reported, by a nil AvailableRoom
	// or a window that set no room, the surface keeps the side asked for and is
	// shifted inside the frame across that side. Only a reported room has the
	// surface flip, scroll and stay inside the window.
	AvailableRoom func(gtx layout.Context) image.Rectangle

	// Give each window its own Arbiter. A nil Arbiter gets this popover one of its
	// own, so it arbitrates with nobody.
	Arbiter *Arbiter
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
}

// The arbitration hold and the event tags persist across emissions in the
// rx.Defer scope. With Props.OpenNow set, the stream carries only the theme.
func Popover(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	open := props.Open
	if open == nil || props.OpenNow != nil {
		open = rx.Of(false)
	}
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest3(t.Platform, t.Spacing, t.Radius),
			func(n rx.Tuple3[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale]) resolvedTokens {
				return resolvedTokens{color: n.First, spacing: n.Second, radius: n.Third}
			},
		)
	})
	inputs := rx.CombineLatest2(resolved, open)
	return rx.Defer(func() rx.Observable[layout.Widget] {
		st := newState(props)
		return rx.Map(inputs, func(next rx.Tuple2[resolvedTokens, bool]) layout.Widget {
			tok, emitted := next.First, next.Second
			return func(gtx layout.Context) layout.Dimensions {
				// Read here and not in the Map, because the point of OpenNow is that no
				// emission stands between the flag changing and the frame that shows it.
				openNow := emitted
				if props.OpenNow != nil {
					openNow = props.OpenNow()
				}
				// The claim and the release happen on the frame goroutine that will draw the
				// result, rather than where the Open observable emitted on another one. The
				// emitted layout.Widget runs every frame until the next emission replaces it,
				// so st.holds guards both transitions to run exactly once.
				switch {
				case openNow && !st.holds:
					st.holds = true
					st.rows = list.NewState()
					st.arb.claim(gtx, st)
				case !openNow && st.holds:
					st.holds = false
					st.arb.release(st)
				}
				// A popover overtaken by a later claimant was dismissed at that moment; it
				// keeps drawing until the caller's Open catches up, but it takes no input.
				live := openNow && st.arb.isTop(st)
				return drawPopover(gtx, props, tok, st, openNow, live)
			}
		})
	})
}

// Golden tests and static pictures call Render; production code calls
// Popover. The returned layout.Widget handles no input.
func Render(
	props Props,
	open bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
) layout.Widget {
	tok := resolvedTokens{color: colors, spacing: sp, radius: rad}
	st := newState(props)
	return func(gtx layout.Context) layout.Dimensions {
		return drawPopover(gtx, props, tok, st, open, false)
	}
}

// One instance is owned by each Popover subscription, and by each static
// Render call, where input and arbitration are inert. Its address is the
// popover's identity inside the Arbiter.
type popoverState struct {
	arb     *Arbiter
	dismiss func(gtx layout.Context)
	holds   bool

	rows *list.State

	outsideTag int
	anchorTag  int
	surfaceTag int
}

func newState(props Props) *popoverState {
	arb := props.Arbiter
	if arb == nil {
		arb = NewArbiter()
	}
	return &popoverState{arb: arb, dismiss: props.OnDismiss, rows: list.NewState()}
}

func drawPopover(
	gtx layout.Context,
	props Props,
	tok resolvedTokens,
	st *popoverState,
	openNow, live bool,
) layout.Dimensions {
	frame := gtx.Constraints.Max

	// The recorded rect is the DRAWN anchor: the surface's position and the
	// tail's aim both use it.
	anchorMacro := op.Record(gtx.Ops)
	anchorGtx := gtx
	anchorGtx.Constraints = layout.Constraints{Max: frame}
	var anchorDims layout.Dimensions
	if props.Anchor != nil {
		anchorDims = props.Anchor(anchorGtx)
	}
	anchorOps := anchorMacro.Stop()
	anchorPos := image.Pt(alignX(props.Align, frame.X, anchorDims.Size.X), (frame.Y-anchorDims.Size.Y)/2)
	anchorRect := image.Rectangle{Min: anchorPos, Max: anchorPos.Add(anchorDims.Size)}

	// The frame is the room this popover may use, not the window, so the
	// outside-press absorber reaches a wide margin beyond it on every side. It is
	// registered first so the anchor's tag, added after it, and the surface's,
	// deferred past it, both win for presses inside their own bounds.
	if live {
		margin := gtx.Dp(outsideMargin)
		outsideClip := clip.Rect{
			Min: image.Pt(-margin, -margin),
			Max: image.Pt(frame.X+margin, frame.Y+margin),
		}.Push(gtx.Ops)
		event.Op(gtx.Ops, &st.outsideTag)
		outsideClip.Pop()
	}

	// The anchor's absorber catches presses on the anchor so they do not reach
	// the outside absorber and dismiss.
	{
		anchorOff := op.Offset(anchorPos).Push(gtx.Ops)
		if live {
			anchorClip := clip.Rect{Max: anchorDims.Size}.Push(gtx.Ops)
			event.Op(gtx.Ops, &st.anchorTag)
			anchorClip.Pop()
		}
		anchorOps.Add(gtx.Ops)
		anchorOff.Pop()
	}

	// Where a layout set attachment.Surfaces on the context, the surface is
	// recorded there to be drawn in the room that layout passes.
	if openNow {
		draw := func(gtx layout.Context, room image.Rectangle) {
			room, bounded := roomOrFrame(room, props.Placement, frame)
			drawSurface(gtx, props, tok, st, live, anchorRect, frame, room, bounded)
		}
		if !attachment.Record(gtx, draw) {
			room := unreported
			if props.AvailableRoom != nil {
				room = props.AvailableRoom(gtx)
			}
			draw(gtx, room)
		}
	}

	if live {
		processInput(gtx, props, st)
	}

	return layout.Dimensions{Size: frame}
}

// A shape wider than the frame starts at the leading edge whatever the
// alignment says, because there is no room to stand it anywhere else.
func alignX(a Alignment, frameW, shapeW int) int {
	slack := frameW - shapeW
	if slack <= 0 {
		return 0
	}
	switch a {
	case AlignLeading:
		return 0
	case AlignTrailing:
		return slack
	default:
		return slack / 2
	}
}

// Far enough along the placement's axis that no surface is kept off the side
// asked for.
const unbounded = 1 << 20

// The height content is measured at inside a reported room. It is
// gioui.org/layout's own choice for a scrolled child's extent.
const unboundedContent = 1e6

// The unreported room bounds nothing, so a popover given it is placed
// against its own frame instead.
var unreported = attachment.AvailableRoom(layout.Context{})

// The room is in the popover's own coordinates. The room is known to be
// unreported by its size, not its position: a layout that records surfaces and
// places them at an offset moves the unbounded room by that offset, and the
// moved room still bounds nothing.
func roomOrFrame(room image.Rectangle, p Placement, frame image.Point) (image.Rectangle, bool) {
	if room.Size() != unreported.Size() {
		return room, true
	}
	if p.Vertical() {
		return image.Rect(0, -unbounded, frame.X, unbounded), false
	}
	return image.Rect(-unbounded, 0, unbounded, frame.Y), false
}

// The surface goes through op.Defer, so it paints above every sibling the
// window lays out after this popover's slot, and its input is topmost, so a
// press on the surface does not reach what it covers. Deferral keeps the
// transform and drops the clip, so the caller's frame, not an ancestor's clip,
// bounds where a popover may stand.
func drawSurface(
	gtx layout.Context,
	props Props,
	tok resolvedTokens,
	st *popoverState,
	live bool,
	anchor image.Rectangle,
	frame image.Point,
	room image.Rectangle,
	bounded bool,
) {
	r := gtx.Dp(unit.Dp(tok.radius.Md))
	pad := gtx.Dp(unit.Dp(tok.spacing.S3))
	gap := gtx.Dp(unit.Dp(tok.spacing.S2))
	tailW := gtx.Dp(tailRun)

	preferred := props.Placement
	bar := scrollbar.FromTokens(tok.color, tok.color.WindowBackground)
	lane := 0
	if list.AnchorFor(bar) == list.Occupy {
		lane = gtx.Dp(bar.Width())
	}
	contentMax := image.Pt(frame.X/2, frame.Y/2)
	if bounded {
		wide := room.Dx()
		if !preferred.Vertical() {
			wide = max(attachment.SideRoom(anchor, preferred, gap, room), attachment.SideRoom(anchor, preferred.Opposite(), gap, room))
		}
		contentMax = image.Pt(max(min(frame.X/2, wide-2*pad-lane), 0), unboundedContent)
	}
	contentMacro := op.Record(gtx.Ops)
	contentGtx := typeset.WithFill(gtx, tok.color.WindowBackground)
	contentGtx.Constraints = layout.Constraints{Max: contentMax}
	var contentDims layout.Dimensions
	if props.Content != nil {
		contentDims = props.Content(contentGtx)
	}
	contentOps := contentMacro.Stop()

	minW := gtx.Dp(unit.Dp(48))
	minH := gtx.Dp(unit.Dp(24))
	size := image.Pt(max(contentDims.Size.X+2*pad, minW), max(contentDims.Size.Y+2*pad, minH))

	side := attachment.TakeSide(anchor, size, preferred, gap, room)

	// A standing scroll bar takes a lane of its own, so the surface is that much
	// wider.
	limit := room.Dy()
	if side.Vertical() {
		limit = attachment.SideRoom(anchor, side, gap, room)
	}
	scrolls := bounded && size.Y > limit
	if scrolls {
		size.Y = limit
		size.X += lane
	}

	surfaceRect := attachment.ShiftInward(attachment.Beside(anchor, size, side, gap), side, room, 0)

	floating := op.Record(gtx.Ops)
	fill := tok.color.WindowBackground
	edge := vgcolor.Flatten(tok.color.Separator, fill)
	stroke := float32(gtx.Dp(strokeWidth))
	surfOff := op.Offset(surfaceRect.Min).Push(gtx.Ops)
	surfRRect := clip.RRect{
		Rect: image.Rectangle{Max: surfaceRect.Size()},
		SE:   r, SW: r, NE: r, NW: r,
	}
	castShadow(gtx, image.Rectangle{Max: surfaceRect.Size()}, r, tok.color)
	paint.FillShape(gtx.Ops, fill, surfRRect.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, edge, clip.Stroke{
		Path:  surfRRect.Path(gtx.Ops),
		Width: stroke,
	}.Op())
	if live {
		absorbClip := clip.Rect{Max: surfaceRect.Size()}.Push(gtx.Ops)
		event.Op(gtx.Ops, &st.surfaceTag)
		absorbClip.Pop()
	}
	contentOff := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	if scrolls && size.Y > 2*pad {
		viewGtx := gtx
		viewGtx.Constraints = layout.Exact(image.Pt(size.X-2*pad, size.Y-2*pad))
		list.LayoutScrollbar(viewGtx, st.rows, bar, list.AnchorFor(bar), []int{0}, func(gtx layout.Context, _ int) layout.Dimensions {
			contentOps.Add(gtx.Ops)
			return contentDims
		})
	} else if !scrolls {
		contentOps.Add(gtx.Ops)
	}
	contentOff.Pop()
	surfOff.Pop()

	drawTail(gtx, anchor, surfaceRect, side, tailW, r, fill, edge, stroke)
	op.Defer(gtx.Ops, floating.Stop())
}

// The tail's centre is held back from the surface's rounded corners by the
// radius, so the base always stands on the flat run of the edge. Coordinates
// are frame-absolute: no transform is on the stack when this is called.
func drawTail(gtx layout.Context, anchor, surface image.Rectangle, p attachment.Side, run, radius int, fill, edge color.NRGBA, stroke float32) {
	var (
		depth     int
		centre    int
		lo, hi    int
		base, tip float32
		vertical  = p.Vertical()
		toward    float32
	)
	switch p {
	case attachment.Top:
		depth = anchor.Min.Y - surface.Max.Y
		centre, lo, hi = (anchor.Min.X+anchor.Max.X)/2, surface.Min.X+radius, surface.Max.X-radius
		base, toward = float32(surface.Max.Y), 1
	case attachment.Bottom:
		depth = surface.Min.Y - anchor.Max.Y
		centre, lo, hi = (anchor.Min.X+anchor.Max.X)/2, surface.Min.X+radius, surface.Max.X-radius
		base, toward = float32(surface.Min.Y), -1
	case attachment.Left:
		depth = anchor.Min.X - surface.Max.X
		centre, lo, hi = (anchor.Min.Y+anchor.Max.Y)/2, surface.Min.Y+radius, surface.Max.Y-radius
		base, toward = float32(surface.Max.X), 1
	case attachment.Right:
		depth = surface.Min.X - anchor.Max.X
		centre, lo, hi = (anchor.Min.Y+anchor.Max.Y)/2, surface.Min.Y+radius, surface.Max.Y-radius
		base, toward = float32(surface.Min.X), -1
	}
	if depth <= 0 || hi-lo < run {
		return
	}
	tip = base + toward*float32(depth)
	half := float32(run) / 2
	c := float32(min(max(centre, lo+run/2), hi-run/2))

	// The base sits one stroke inside the surface so the fill covers the
	// outline it interrupts; the stroked sides start on the edge itself, so
	// the two outlines meet.
	inner := base - toward*stroke
	pt := func(along, across float32) f32.Point {
		if vertical {
			return f32.Point{X: along, Y: across}
		}
		return f32.Point{X: across, Y: along}
	}

	var body clip.Path
	body.Begin(gtx.Ops)
	body.MoveTo(pt(c-half, inner))
	body.LineTo(pt(c+half, inner))
	body.LineTo(pt(c, tip))
	body.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: body.End()}.Op())

	var sides clip.Path
	sides.Begin(gtx.Ops)
	sides.MoveTo(pt(c-half, base))
	sides.LineTo(pt(c, tip))
	sides.LineTo(pt(c+half, base))
	paint.FillShape(gtx.Ops, edge, clip.Stroke{Path: sides.End(), Width: stroke}.Op())
}

func processInput(gtx layout.Context, props Props, st *popoverState) {
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &st.anchorTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &st.surfaceTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &st.outsideTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press {
			fire(gtx, props.OnDismiss)
		}
	}
}

func fire(gtx layout.Context, cb func(gtx layout.Context)) {
	if cb != nil {
		cb(gtx)
	}
}

func castShadow(gtx layout.Context, bounds image.Rectangle, radius int, c tokens.PlatformColors) {
	depth.Shadow(gtx, bounds, radius, c.FloatingShadow)
}
