package shell

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/scrollbar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The description gap is applied between the line and the description, and the
// actions gap above the actions row. UNMEASURED: no stored capture holds the
// platform's content unavailable view. Both are steps of the spacing scale,
// which keeps the description tied to its line and the controls parted from
// both.
var (
	EmptyStateDescriptionGap = unit.Dp(tokens.Spacing.S2)
	EmptyStateActionsGap     = unit.Dp(tokens.Spacing.S4)
)

type EmptyStateProps struct {
	// The line names no control: a control is handed in through Actions. An empty
	// Line paints nothing.
	Line string

	// The platform's content unavailable view sets its description in the body
	// text style one step of label contrast below its own line. No capture of that
	// view is stored, so the body role is the nearest the type set carries.
	Description string

	Actions []layout.Widget

	// The zero value is the column's reading: the EmptyStateLine role, with no line
	// height. A pane's section or a sheet's field hands in the style of the rows it
	// stands for instead, so that a line replacing four rows is set at the size
	// those rows are.
	//
	// It is one field rather than a second constructor because the two sizes are
	// one pattern in two frames, not two patterns.
	LineStyle tokens.TextStyle
}

// The caller hands it the column's full frame, the toolbar's share included,
// because that is the frame the group centres in. MEASURED,
// mail-empty-column-light.png and mail-empty-column-dark.png: the line's own
// frame is 35 px tall at window y 450 and the column's spans y 30–905, so both
// centres stand at 467.5, where a line centred on the row below the toolbar
// would stand 26 px lower.
//
// The line's colour is TertiaryLabel over fill, the fill the region paints.
// MEASURED off the same pair: the glyphs plateau at #bdbdbd light on #ffffff
// and #595f62 dark on #232a2e, which is TertiaryLabel flattened over the column
// and no coverage of SecondaryLabel.
func EmptyState(gtx layout.Context, sh *text.Shaper, c tokens.PlatformColors, typ tokens.Typography,
	fill color.NRGBA, p EmptyStateProps) layout.Dimensions {
	frame := gtx.Constraints.Max
	if p.Line == "" || frame.X <= 0 || frame.Y <= 0 {
		return layout.Dimensions{Size: frame}
	}
	// The group is laid out at its own height and then moved down as one block,
	// which centres the parts together rather than each in a share of its own.
	//
	// No part's offset is known while the group is laid out, so the tooltip
	// surfaces in it are placed once the group is placed.
	ggtx, surfaces := attachment.WithSurfaces(gtx)
	ggtx = typeset.WithFill(ggtx, fill)
	ggtx.Constraints = layout.Constraints{Min: image.Pt(frame.X, 0), Max: frame}
	rec := op.Record(gtx.Ops)
	height := emptyStateGroup(ggtx, sh, c, typ, fill, p)
	call := rec.Stop()
	above := 0
	if surplus := frame.Y - height; surplus > 0 {
		// Half above rounded down, as typeset splits a floor's surplus, so a line
		// standing alone lands where typeset alone puts it.
		above = surplus / 2
	}
	off := op.Offset(image.Pt(0, above)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	attachment.PlaceSurfacesAt(gtx, surfaces, image.Pt(0, above))
	off.Pop()
	return layout.Dimensions{Size: frame}
}

// An empty region shows no bar, and a lane exists only for a bar that is drawn,
// so the region takes no lane whether bar stands or fades.
func EmptyStateFrame(gtx layout.Context, frame image.Point, bar scrollbar.Style) image.Point {
	return frame
}

// Each part is recorded and replayed at the running offset, so no part is laid
// out twice.
func emptyStateGroup(gtx layout.Context, sh *text.Shaper, c tokens.PlatformColors, typ tokens.Typography,
	fill color.NRGBA, p EmptyStateProps) int {
	y := 0
	stack := func(gap int, w layout.Widget) {
		if y > 0 {
			y += gap
		}
		rec := op.Record(gtx.Ops)
		dims := w(attachment.AvailableRoomAt(gtx, image.Pt(0, y)))
		call := rec.Stop()
		if y > 0 {
			off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		y += dims.Size.Y
	}

	stack(0, func(gtx layout.Context) layout.Dimensions {
		return typeset.TextAligned(gtx, sh, p.Line, emptyStateLineStyle(typ, p.LineStyle),
			vgcolor.Flatten(c.TertiaryLabel, fill), 0, font.Normal, text.Middle)
	})
	if p.Description != "" {
		stack(gtx.Dp(EmptyStateDescriptionGap), func(gtx layout.Context) layout.Dimensions {
			return typeset.TextAligned(gtx, sh, p.Description, typ.Body,
				vgcolor.Flatten(c.SecondaryLabel, fill), 0, font.Normal, text.Middle)
		})
	}
	if len(p.Actions) > 0 {
		stack(gtx.Dp(EmptyStateActionsGap), func(gtx layout.Context) layout.Dimensions {
			return emptyStateActions(gtx, p.Actions, gtx.Dp(PlatformToolbar.ControlGap))
		})
	}
	return y
}

func emptyStateLineStyle(typ tokens.Typography, style tokens.TextStyle) tokens.TextStyle {
	if style.Size > 0 {
		return style
	}
	style = typ.EmptyStateLine
	// The line box is the text's own, so the group's own height is what
	// centres it rather than a role's leading above and below the glyphs.
	style.LineHeight = 0
	return style
}

// A control's offset is decided only after every control is measured, so the
// tooltip surfaces in each control are placed once the control is placed.
func emptyStateActions(gtx layout.Context, actions []layout.Widget, gap int) layout.Dimensions {
	full := gtx.Constraints.Max
	agtx := gtx
	// The controls take their own sizes, so the row's floor is dropped:
	// a Min of the frame's width would stretch the first control across it.
	agtx.Constraints = layout.Constraints{Max: full}
	var calls []op.CallOp
	var sizes []image.Point
	var surfaces []*attachment.Surfaces
	width, height := 0, 0
	for _, a := range actions {
		if a == nil {
			continue
		}
		cgtx, s := attachment.WithSurfaces(agtx)
		rec := op.Record(gtx.Ops)
		dims := a(cgtx)
		calls = append(calls, rec.Stop())
		surfaces = append(surfaces, s)
		sizes = append(sizes, dims.Size)
		if len(calls) > 1 {
			width += gap
		}
		width += dims.Size.X
		height = max(height, dims.Size.Y)
	}
	if len(calls) == 0 {
		return layout.Dimensions{}
	}
	x := 0
	if surplus := full.X - width; surplus > 0 {
		x = surplus / 2
	}
	for i, call := range calls {
		at := image.Pt(x, (height-sizes[i].Y)/2)
		off := op.Offset(at).Push(gtx.Ops)
		call.Add(gtx.Ops)
		attachment.PlaceSurfacesAt(gtx, surfaces[i], at)
		off.Pop()
		x += sizes[i].X + gap
	}
	return layout.Dimensions{Size: image.Pt(full.X, height)}
}
