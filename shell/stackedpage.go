package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/patterns/navbar"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

func stackedPageObservable(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	nb := navbar.Navbar(th, props.Navbar)
	colorObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	sectionObs := make([]rx.Observable[layout.Widget], len(props.Sections))
	for i, s := range props.Sections {
		if s == nil {
			s = rx.Of[layout.Widget](emptyWidget)
		}
		sectionObs[i] = s
	}
	sections := rx.Of([]layout.Widget(nil))
	if len(sectionObs) > 0 {
		sections = rx.CombineLatest(sectionObs...)
	}
	inputs := rx.CombineLatest3(colorObs, nb, sections)
	return rx.Defer(func() rx.Observable[layout.Widget] {
		// The scroll position is captured once per subscription so it
		// survives re-emissions for the lifetime of the Shell instance.
		list := &layout.List{Axis: layout.Vertical}
		return rx.Map(inputs, func(next rx.Tuple3[tokens.PlatformColors, layout.Widget, []layout.Widget]) layout.Widget {
			colors, nbW, secW := next.First, next.Second, next.Third
			navH := NavbarHeight()
			footer := props.Footer
			maxW := props.ContentMaxWidth
			return func(gtx layout.Context) layout.Dimensions {
				return drawStackedPage(gtx, nbW, secW, footer, colors, maxW, list, navH)
			}
		})
	})
}

// Golden tests and static pictures call RenderStackedPage; production code
// calls Shell. Props.Sections is not consulted: sections are the pre-built
// layout.Widget values of the scroll region.
//
// linkTitle is the SystemFont role, because a link is text on a control. d is
// the density whose toolbar control height sets a link cell's height. The
// navbar's band is the platform's measured depth and takes no density.
func RenderStackedPage(
	shaper *text.Shaper,
	props Props,
	sections []layout.Widget,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	linkTitle tokens.TextStyle,
	d tokens.Density,
) layout.Widget {
	nbW := navbar.Render(shaper, props.Navbar, colors, sp, linkTitle, d)
	list := &layout.List{Axis: layout.Vertical}
	footer := props.Footer
	maxW := props.ContentMaxWidth
	return func(gtx layout.Context) layout.Dimensions {
		return drawStackedPage(gtx, nbW, sections, footer, colors, maxW, list, NavbarHeight())
	}
}

// The list keeps child order in the op stream, so Tab focus goes from the
// navbar through the sections top to bottom to the footer. Offscreen sections
// are not laid out at all.
func drawStackedPage(
	gtx layout.Context,
	nb layout.Widget,
	sections []layout.Widget,
	footer layout.Widget,
	colors tokens.PlatformColors,
	maxW unit.Dp,
	list *layout.List,
	navbarH unit.Dp,
) layout.Dimensions {
	size := gtx.Constraints.Max
	navH := gtx.Dp(navbarH)
	if navH > size.Y {
		navH = size.Y
	}
	bodyH := size.Y - navH

	// Page fill behind content shorter than the viewport.
	paint.FillShape(gtx.Ops, colors.ControlBackground, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, colors.ControlBackground)

	// The navbar centres what it holds in rows of its own, which place their
	// children only after measuring them. So the navbar is given no available room,
	// and the page places its rows' surfaces in the window's area once the navbar
	// is drawn.
	ngtx, navSurfaces := attachment.WithSurfaces(gtx)
	ngtx.Constraints = layout.Exact(image.Pt(size.X, navH))
	nb(ngtx)
	attachment.PlaceSurfacesAt(gtx, navSurfaces, image.Point{})

	children := len(sections)
	if footer != nil {
		children++
	}
	if bodyH > 0 && children > 0 {
		contentW := size.X
		if px := gtx.Dp(maxW); maxW > 0 && px < contentW {
			contentW = px
		}
		margin := (size.X - contentW) / 2
		st := op.Offset(image.Pt(0, navH)).Push(gtx.Ops)
		body := attachment.AvailableRoomAt(gtx, image.Pt(0, navH))
		// The list places each section only after it is laid out and scrolled, so the
		// tooltip surfaces in the sections shown are placed once the list has placed
		// them.
		bgtx := body
		// Exact viewport constraints force every child to the full page width.
		bgtx.Constraints = layout.Exact(image.Pt(size.X, bodyH))
		surfaces := make([]*attachment.Surfaces, children)
		heights := make([]int, children)
		list.Layout(bgtx, children, func(gtx layout.Context, i int) layout.Dimensions {
			w := footer
			if i < len(sections) {
				w = sections[i]
			}
			if w == nil {
				heights[i] = 0
				return layout.Dimensions{}
			}
			gtx, surfaces[i] = attachment.WithSurfaces(gtx)
			if margin == 0 {
				dims := w(gtx)
				heights[i] = dims.Size.Y
				return dims
			}
			// The returned dimensions claim the full page width so the list's cross-axis
			// geometry and scrolling are unchanged.
			cgtx := gtx
			cgtx.Constraints.Min.X = contentW
			cgtx.Constraints.Max.X = contentW
			off := op.Offset(image.Pt(margin, 0)).Push(gtx.Ops)
			dims := w(cgtx)
			off.Pop()
			heights[i] = dims.Size.Y
			return layout.Dimensions{
				Size:     image.Pt(size.X, dims.Size.Y),
				Baseline: dims.Baseline,
			}
		})
		// The sections shown are the list's Count from First on, the first
		// moved up by the distance it is scrolled past the viewport's top.
		y := -list.Position.Offset
		for i := list.Position.First; i < min(list.Position.First+list.Position.Count, children); i++ {
			at := image.Pt(margin, y)
			off := op.Offset(at).Push(gtx.Ops)
			attachment.PlaceSurfacesAt(body, surfaces[i], at)
			off.Pop()
			y += heights[i]
		}
		st.Pop()
	}

	return layout.Dimensions{Size: size}
}
