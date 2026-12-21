package splitter

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/pointershape"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

const (
	// The platform's own splitters take this width. At a hairline the seam
	// crosses a band the way a platform splitter does; anything wider severs the
	// band into two pieces. A pane's rim is drawn at this width too, so a
	// window's boundaries draw at one weight.
	SeamDp = 1

	// Thick enough to read as a change of state and not as a second edge. The
	// hit area does not grow with it: a target that grew under the hand holding
	// it would be a target that jumped.
	GrabbedDp = 2

	// A hairline is an impossible pointer target, so the band reaches into both
	// regions and reserves no gutter. It is added to the op stream after the
	// regions, so the band takes a press this close to the boundary.
	HitDp = 6
)

// The result is in pixels and never less than one: a hairline that rounds to
// nothing is no line at all.
func SeamWidth(gtx layout.Context) int {
	return max(gtx.Dp(unit.Dp(SeamDp)), 1)
}

// The result is in pixels and never narrower than the line: the target is
// wider than what it drags, or it is not a target.
func HitWidth(gtx layout.Context) int {
	return max(gtx.Dp(unit.Dp(HitDp)), SeamWidth(gtx))
}

// Every seam the library draws reads this one function, so two lines of
// one kind cannot disagree.
func SeamColor(c tokens.PlatformColors) color.NRGBA {
	return c.Seam
}

// The line firms with the platform's hover overlay and does not change to a
// colour of its own.
func GrabbedColor(c tokens.PlatformColors) color.NRGBA {
	return vgcolor.Flatten(c.HoverOverlay, SeamColor(c))
}

// In pixels from the origin of the context the splitter is laid out in. The
// zero value is the whole cross extent and not an empty range.
type Span struct{ Min, Max int }

type Props struct {
	// layout.Horizontal is a vertical line between side-by-side regions;
	// layout.Vertical is a horizontal line between stacked regions.
	Axis layout.Axis

	// In pixels along Axis from the origin of the context the splitter is laid
	// out in. The line is drawn there and a drag is measured from there. The
	// splitter keeps no boundary: the caller passes back the value OnChange
	// reported. A caller holding dp converts with gtx.Dp on the way in and
	// divides by gtx.Metric.PxPerDp on the way out.
	Boundary float32

	// In the same pixels. A drag is reported clamped to them, so a caller that
	// states neither pins the boundary at zero.
	Min, Max float32

	Colors tokens.PlatformColors

	// For a boundary that is not a seam, such as a pane's trailing edge, where
	// the splitter rides the pane's own rim. The zero value is the seam. It
	// reaches the resting line alone: under a hand the line firms the way every
	// other splitter's does.
	Rest color.NRGBA

	// For a seam that crosses the bands a window has above and below its
	// regions. The line still runs the whole extent, because a seam that
	// stopped at a band would show the window divided in one place and joined in
	// another. The zero value is the whole extent.
	HitSpan Span

	// It is called with the boundary already clamped, during Update, on the
	// frame goroutine.
	OnChange func(boundary float32)
}

// The caller holds one per splitter for the lifetime of the composition it
// belongs to and touches it only on the frame goroutine. A nil *State draws
// the resting line and adds no hit area and no pointer: a stored image has
// no hand in it.
type State struct {
	// tag is non-zero-size so its address is a unique event tag.
	tag      struct{ _ byte }
	press    float32 // main-axis pointer position at press
	start    float32 // boundary at press
	dragging bool
	hovering bool
}

func (s *State) Dragging() bool { return s != nil && s.dragging }

func (s *State) Grabbed() bool { return s != nil && (s.dragging || s.hovering) }

// Layout calls it. A caller whose regions are arranged from the boundary
// calls Update first, so that the whole frame is drawn at the position this
// frame's drag reached. A second call in a frame is harmless: it finds the
// queue drained.
func (s *State) Update(gtx layout.Context, p Props) {
	if s == nil {
		return
	}
	for {
		e, ok := gtx.Event(pointer.Filter{
			Target: &s.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave,
		})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			s.press = p.Axis.FConvert(pe.Position).X
			s.start = p.Boundary
			s.dragging = true
		case pointer.Drag:
			if !s.dragging {
				continue
			}
			at := clamp(s.start+p.Axis.FConvert(pe.Position).X-s.press, p.Min, p.Max)
			if p.OnChange != nil {
				p.OnChange(at)
			}
		case pointer.Release, pointer.Cancel:
			s.dragging = false
		case pointer.Enter:
			s.hovering = true
		case pointer.Leave:
			s.hovering = false
		}
	}
}

// The caller lays out the two regions; the splitter reserves no space for
// them.
// The result is the rectangle the line paints, the only space the splitter
// takes; the hit area overlaps the regions on either side and takes none.
// The line runs the full cross extent of the constraints, so a caller that
// wants a shorter line constrains a copy of the context.
//
// The regions are drawn first and the line after them, so a region that
// overruns its constraints cannot erase it; the hit area comes last, because
// it is the only one of the three whose rectangle overlaps its neighbours.
func (s *State) Layout(gtx layout.Context, p Props) layout.Dimensions {
	s.Update(gtx, p)

	axis := p.Axis
	total := axis.Convert(gtx.Constraints.Max).X
	cross := axis.Convert(gtx.Constraints.Max).Y
	seamPx := SeamWidth(gtx)

	at := int(p.Boundary + 0.5)
	if at < 0 {
		at = 0
	}
	if at > total {
		at = total
	}

	// The thickening grows from the resting pixel and does not replace it.
	width, fill := seamPx, SeamColor(p.Colors)
	if p.Rest.A != 0 {
		fill = p.Rest
	}
	if s.Grabbed() {
		width, fill = max(gtx.Dp(unit.Dp(GrabbedDp)), seamPx), GrabbedColor(p.Colors)
	}
	lineMin := at - (width-seamPx)/2
	line := image.Rectangle{
		Min: axis.Convert(image.Pt(lineMin, 0)),
		Max: axis.Convert(image.Pt(lineMin+width, cross)),
	}
	paint.FillShape(gtx.Ops, fill, clip.Rect(line).Op())

	if s == nil {
		return layout.Dimensions{Size: line.Size()}
	}

	// The hit area is centred on the resting line, not on the drawn one,
	// so that taking hold of the splitter does not move what is held.
	hitPx := HitWidth(gtx)
	hitMin := max(at-(hitPx-seamPx)/2, 0)
	hitMax := min(hitMin+hitPx, total)
	hitFrom, hitTo := 0, cross
	if p.HitSpan != (Span{}) {
		hitFrom, hitTo = max(p.HitSpan.Min, 0), min(p.HitSpan.Max, cross)
	}
	if hitTo <= hitFrom {
		return layout.Dimensions{Size: line.Size()}
	}
	hit := image.Rectangle{
		Min: axis.Convert(image.Pt(hitMin, hitFrom)),
		Max: axis.Convert(image.Pt(hitMax, hitTo)),
	}
	area := clip.Rect(hit).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	area.Pop()
	shape := pointer.CursorColResize
	if axis == layout.Vertical {
		shape = pointer.CursorRowResize
	}
	pointershape.Over(gtx.Ops, hit, shape)

	return layout.Dimensions{Size: line.Size()}
}

func clamp(v, lo, hi float32) float32 {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
