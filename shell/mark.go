package shell

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/theme/tokens"
)

// Both drawings of a chrome mark centre their figure in this box. The set the
// figures come from was weight-matched against the platform's own symbols at
// 16, 20 and 24 dp, and a mark with axis-aligned edges takes the top of that
// range: those edges land on whole device pixels at 16 and 24 and between them
// at 20, where a figure's faint lines smear into one grey column.
const MarkDp = 24

// A mark standing on the pane is bare because the pane is not a toolbar.
// MEASURED, voicememos-multi-folder-2026-09-18.png: the pane's two marks carry
// no capsule, no fill and no rim, while every mark in the toolbar beside them
// does, and the bare marks reach #4b4b4b at their darkest — a floor a 1 px
// stroke at 1x cannot pass — against the #4d4d4d the toolbar's own symbols
// plateau at.
func PaneMark(gtx layout.Context, c tokens.PlatformColors, click *widget.Clickable, mark icons.Painter, title string) layout.Dimensions {
	box := gtx.Dp(unit.Dp(MarkDp))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(title).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
		pointershape.OverSize(gtx.Ops, image.Pt(box, box), pointer.CursorPointer)
		if mark != nil {
			mark(gtx, box, c.ToolbarLabel)
		}
		return layout.Dimensions{Size: image.Pt(box, box)}
	})
}

// checked is the persistent state of a control that records a yes.
//
// Its width is the capsule's, whatever room the row gives it, so a toolbar lays
// it out once.
//
// The shadow is cast around the clickable and never inside it: it falls outside
// the control's own box, and a clickable clips what it wraps to the box it
// reports.
func ToolbarControl(gtx layout.Context, c tokens.PlatformColors, rad tokens.RadiusScale, den tokens.Density,
	click *widget.Clickable, mark icons.Painter, title string, checked bool) layout.Dimensions {
	state := button.RenderState{
		Variant: button.Chrome,
		Hovered: click.Hovered(),
		Pressed: click.Pressed(),
		Focused: gtx.Focused(click),
		Checked: checked,
	}
	face := button.BorderedFace(mark, c, rad, den, state)
	return button.BorderedShadow(gtx, c, state, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.ClassOp(semantic.Button).Add(gtx.Ops)
			semantic.LabelOp(title).Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			return face(gtx)
		})
	})
}

// Only one of the button's two places is ever on screen, so there is one
// clickable and one message: a second gesture source for one affordance gains
// nothing and costs the loop its single source.
//
// The window hands the button over and [TwoColumn] puts it where the pane's
// state says.
type ToggleSidebar struct {
	// The window holds it across frames.
	Click *widget.Clickable

	// Both places draw this figure, so the two read as one control and not as two.
	// Nil draws no figure. The figure never morphs, as on the platform: a mark that
	// changed would leave the reader guessing whether it shows the present state or
	// the next one.
	Mark icons.Painter

	// PaneTitle is spoken and shown while the button stands on the pane,
	// ToolbarTitle while it stands in the toolbar. The two differ because the act
	// does: one sends the pane away and the other brings it back.
	PaneTitle, ToolbarTitle string

	// The window sends its own message from here, so the one gesture source
	// produces one message op. Nil answers nothing, which is the static render
	// path.
	OnPress func(gtx layout.Context)
}

// The arrangement calls it once per frame, wherever the button stands, so the
// one clickable is read in one place whichever of its two places is on screen.
func (t *ToggleSidebar) drain(gtx layout.Context) {
	if t == nil || t.Click == nil || !t.Click.Clicked(gtx) {
		return
	}
	if t.OnPress != nil {
		t.OnPress(gtx)
	}
}
