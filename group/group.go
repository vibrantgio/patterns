// Package group provides the Patterns Group pattern: a hairline drawn
// around related components so the eye chunks them, optionally titled.
//
// A group divides the page. It is drawn at the level of the surface it is
// in and takes that surface's own fill — it paints nothing inside itself,
// only the line at its edge — so it raises nothing: what a group holds
// stands on the surface the group is in. The hairline is the seam of two
// regions that share one fill: the platform's separator, black or white at
// a tenth laid over that fill, which is the understated line the platform
// draws and not the 3:1 mark a graphic carrying meaning owes.
//
// A group is drawn in no role. It is not operated, so it has no emphasis to
// speak with, and a role-coloured hairline would borrow the accent's
// grammar for something the user never chose.
//
// A group may hold a card; it never holds another group. Which of the two
// a developer reaches for answers one question: am I dividing the page, or
// singling something out?
//
// Group is a callable Go function consuming a components theme observable
// and returning a stream of layout.Widget. The source is intentionally
// short and free of opaque configuration — copy it into your own app and
// modify as needed.
//
// Apart from its own title a group draws no text: the Content slots are
// caller-supplied layout.Widgets, so the typeface of anything inside a
// group is settled by whoever builds them. Nil slots are dropped from the
// stack entirely, and the S3 gaps fall only between the slots that
// survive.
//
// The group fills the constraints it is given rather than shrinking to its
// content — it reports gtx.Constraints.Max as its size — so a Group handed
// a full-height column takes the whole column. Constrain it yourself, or
// set Props.Fit to make it as tall as what it holds.
package group

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	pllayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/patterns/internal/surface"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Props configures a Group.
type Props struct {
	// Title names what the group holds. Empty leaves the group without a
	// title and its hairline unbroken.
	//
	// It is drawn top-leading, inside the hairline, as the first row of
	// the group's own stack — the platform's current idiom for a section
	// header over a bordered container. A title cut into the top line is
	// the fieldset legend's idiom, which has no native counterpart here
	// and does not survive a Lg corner radius.
	Title string

	// Count is the number of things the group holds, as the text to show
	// after the title, an S2 gap apart. Empty shows no count, and a group
	// without a Title shows no count either.
	//
	// The count is set in the title's style at the regular weight, in the
	// platform's secondary label colour. A title too long for the row is
	// cut short before the count, so the count always shows.
	Count string

	// Content is what the group holds, stacked top to bottom under the
	// title with S3 gaps. Nil entries are dropped.
	Content []layout.Widget

	// Scroll is content that scrolls, laid out under the title and the
	// Content slots. Its frame runs from there to the group's bottom edge,
	// across the group's full width, and the group clips it inside the
	// hairline. A bar that Scroll draws at its frame's trailing edge thus
	// stands at the group's edge, beside the scrolled content only.
	//
	// pad is the group's padding around the frame's content. Scroll insets
	// what it scrolls by pad, so the padding is inside the scrolled content
	// and moves with it, and the group insets everything it holds the same.
	// Nil is no scrolled content.
	Scroll func(gtx layout.Context, pad layout.Inset) layout.Dimensions

	// Fit makes the group as tall as its title and Content need, up to the
	// constraints' maximum height, and the group reports that height. A
	// group with Scroll ignores Fit: it fills the constraints.
	Fit bool

	// Shaper is an explicit per-instance override of the text shaper.
	// Leave it nil in normal use: the group then shapes its title with the
	// theme's shaper, which is built once for the process and shared by
	// every component reading that typography.
	//
	// A shaper is not safe to use from two goroutines; Gio lays every
	// layout.Widget out on the one goroutine that runs the event loop,
	// which is what makes sharing it correct.
	Shaper *text.Shaper

	// Surface is the opaque fill the group is drawn on. The platform's
	// separator is a coverage rather than a colour, so the hairline is
	// flattened onto this before it is painted; a group inside a card or a
	// dialog states that fill here. The zero value — no colour — is the
	// content.
	Surface color.NRGBA
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	title   tokens.TextStyle
	shaper  *text.Shaper // the theme's shaper; nil in the Render path
}

// Group returns an rx.Observable[layout.Widget] that emits a new one
// whenever any consumed theme token changes.
func Group(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest4(t.Platform, t.Spacing, t.Radius, t.Typography),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					radius:  n.Third,
					title:   TitleStyle(typ),
					shaper:  typ.Shaper(),
				}
			},
		)
	})
	return rx.Map(resolved, func(tok resolvedTokens) layout.Widget {
		shaper := props.Shaper
		if shaper == nil {
			shaper = tok.shaper
		}
		return Render(shaper, props, tok.color, tok.spacing, tok.radius, tok.title)
	})
}

// TitleStyle reports the text style a group's title is set in: the Section
// heading role.
func TitleStyle(t tokens.Typography) tokens.TextStyle { return t.SectionHeading }

// Render produces a layout.Widget for a group with pre-resolved tokens.
// Intended for golden-image testing and static demonstrations; production
// code should use Group.
//
// title is the Section heading role's whole text style — typeface, weight, size
// and line height all reach the shaper, exactly as they do on the live
// path. A group with no Title never asks the shaper anything, so a nil
// shaper is only an error for a group that has one.
func Render(
	shaper *text.Shaper,
	props Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	title tokens.TextStyle,
) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return draw(gtx, shaper, props, colors, sp, rad, title)
	}
}

func draw(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	title tokens.TextStyle,
) layout.Dimensions {
	size := gtx.Constraints.Max
	r := gtx.Dp(unit.Dp(rad.Lg))
	gap := gtx.Dp(unit.Dp(sp.S3))

	plane := surface.Or(props.Surface, colors.ControlBackground)
	hairline := vgcolor.Flatten(colors.Separator, plane)

	ws := make([]layout.Widget, 0, len(props.Content)+1)
	if props.Title != "" {
		fg := vgcolor.Flatten(colors.Label, plane)
		countFg := vgcolor.Flatten(colors.SecondaryLabel, plane)
		ws = append(ws, titleWidget(shaper, props.Title, props.Count, title, gtx.Dp(unit.Dp(sp.S2)), fg, countFg, plane))
	}
	ws = append(ws, props.Content...)

	pad := unit.Dp(sp.S4)
	if props.Fit && props.Scroll == nil {
		// The content is laid out once, into a recording, because a
		// control that is laid out twice in a frame takes its events twice.
		// The hairline is painted under the content, so the recording
		// is added after it.
		rec := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min.Y = 0
		dims := inset(cgtx, layout.UniformInset(pad), func(gtx layout.Context) layout.Dimensions {
			if len(ws) == 0 {
				return layout.Dimensions{}
			}
			return stack(gtx, gap, ws...)
		})
		content := rec.Stop()
		size.Y = min(dims.Size.Y, size.Y)
		surface.Group(gtx, image.Rectangle{Max: size}, r, hairline)
		content.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
	surface.Group(gtx, image.Rectangle{Max: size}, r, hairline)

	if props.Scroll == nil {
		inset(gtx, layout.UniformInset(pad), func(gtx layout.Context) layout.Dimensions {
			return stack(gtx, gap, ws...)
		})
		return layout.Dimensions{Size: size}
	}

	top, scrollPad := 0, layout.UniformInset(pad)
	if len(ws) > 0 {
		in := layout.Inset{Top: pad, Left: pad, Right: pad}
		dims := inset(gtx, in, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return stack(gtx, gap, ws...)
		})
		top = min(dims.Size.Y, size.Y)
		scrollPad.Top = unit.Dp(sp.S3)
	}
	defer surface.GroupInside(gtx, image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	frame := image.Rect(0, top, size.X, size.Y)
	defer clip.Rect(frame).Push(gtx.Ops).Pop()
	defer op.Offset(frame.Min).Push(gtx.Ops).Pop()
	sgtx := attachment.AvailableRoomAt(gtx, frame.Min)
	sgtx.Constraints = layout.Exact(frame.Size())
	props.Scroll(sgtx, scrollPad)

	return layout.Dimensions{Size: size}
}

// titleWidget draws the group's own title: the Section heading role in the
// platform's label colour, MEASURED in reference/macos/controls.md from
// System Settings' group titles. It is not the accent, because a group is
// drawn in no role.
//
// A non-empty count follows the title after gapPx, at the regular weight
// and in countFg. The count is measured first, and the title gets the width
// that is left.
func titleWidget(shaper *text.Shaper, s, count string, style tokens.TextStyle, gapPx int, foreground, countFg, plane color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// Min is dropped so the text reports what it drew rather than the
		// group's own minimum, which is what keeps the S3 gap under it the
		// gap and not the rest of the column.
		gtx.Constraints.Min = image.Point{}
		gtx = typeset.WithFill(gtx, plane)
		if count == "" {
			return typeset.Text(gtx, shaper, s, style, foreground, 1)
		}
		countStyle := style
		countStyle.Weight = tokens.WeightRegular
		record := func(gtx layout.Context, txt string, st tokens.TextStyle, fg color.NRGBA, maxX int) (op.CallOp, image.Point) {
			gtx.Constraints.Max.X = max(maxX, 0)
			rec := op.Record(gtx.Ops)
			dims := typeset.Text(gtx, shaper, txt, st, fg, 1)
			return rec.Stop(), dims.Size
		}
		countOp, countSize := record(gtx, count, countStyle, countFg, gtx.Constraints.Max.X)
		titleOp, titleSize := record(gtx, s, style, foreground, gtx.Constraints.Max.X-countSize.X-gapPx)
		h := max(titleSize.Y, countSize.Y)
		place := func(call op.CallOp, x int, sz image.Point) {
			defer op.Offset(image.Pt(x, (h-sz.Y)/2)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
		}
		place(titleOp, 0, titleSize)
		x := titleSize.X + gapPx
		place(countOp, x, countSize)
		return layout.Dimensions{Size: image.Pt(x+countSize.X, h)}
	}
}

// stack lays out the non-nil children top-to-bottom with a gap of gapPx
// pixels between adjacent children. Nil children are skipped.
func stack(gtx layout.Context, gapPx int, children ...layout.Widget) layout.Dimensions {
	ws := make([]layout.Widget, 0, len(children)*2)
	for _, c := range children {
		if c == nil {
			continue
		}
		if len(ws) > 0 {
			ws = append(ws, gapWidget(gapPx))
		}
		ws = append(ws, c)
	}
	if len(ws) == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	// The column of rigid children, with the default spacing and the start
	// alignment, places each child at the sum of the heights before it, and
	// it lays the children out in order. So that sum is known when a child
	// is laid out, and the available room moves by it.
	y := 0
	for i, w := range ws {
		ws[i] = func(gtx layout.Context) layout.Dimensions {
			dims := w(attachment.AvailableRoomAt(gtx, image.Pt(0, y)))
			y += dims.Size.Y
			return dims
		}
	}
	return pllayout.Col(gtx, ws...)
}

// inset lays w out inside in, as in.Layout does. A floating surface in w is
// placed in the window's available room, so the room moves by the offset at
// which in.Layout places w: the left and top inset, or zero on an axis where
// the constraints are too small for the inset.
func inset(gtx layout.Context, in layout.Inset, w layout.Widget) layout.Dimensions {
	off := image.Pt(gtx.Dp(in.Left), gtx.Dp(in.Top))
	if gtx.Constraints.Max.X < off.X+gtx.Dp(in.Right) {
		off.X = 0
	}
	if gtx.Constraints.Max.Y < off.Y+gtx.Dp(in.Bottom) {
		off.Y = 0
	}
	return in.Layout(attachment.AvailableRoomAt(gtx, off), w)
}

// gapWidget reserves gapPx vertical pixels and zero horizontal space.
func gapWidget(gapPx int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gapPx)}
	}
}
