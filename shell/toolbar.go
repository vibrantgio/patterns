package shell

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/components/attachment"
	complayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// ToolbarDepth is [pane.BandDp] and not a second statement of it: the window's
// three control buttons stand a measured inset in from the glass, and the
// depth that holds them centred follows from that one number. It takes no
// tokens: the depth is the platform's and the same in every density, as the
// pane's strip beside it is.
const ToolbarDepth = pane.BandDp

// A window states a deviation rather than a value; [PlatformToolbar] carries
// the platform's readings.
type ToolbarMetrics struct {
	// Trail is applied between the toolbar's last control and the window's own
	// trailing edge. MEASURED at 1x in finder-window-light.png,
	// finder-window-untinted-dark.png, mail-window.png and
	// voicememos-window.png: the stored reference, "What the toolbar band's
	// composition measures".
	Trail unit.Dp

	// ControlGap is applied between two bordered controls standing merely
	// adjacent. MEASURED off Finder: finder-window-light.png, the stored
	// reference, "What a toolbar control's symbol measures".
	ControlGap unit.Dp

	// PairGap is applied between two bordered controls that belong together,
	// through [ToolbarPair]. MEASURED, Notes.
	PairGap unit.Dp

	// TitleGap is applied between a bare title and a bordered control beside
	// it. MEASURED at 1x in finder-window-light.png and
	// finder-window-untinted-dark.png: the stored reference, "What the band's
	// segmented control measures".
	TitleGap unit.Dp

	// Zero takes [ToolbarDepth].
	Depth unit.Dp
}

var PlatformToolbar = ToolbarMetrics{
	Trail:      8,
	ControlGap: 16,
	PairGap:    14,
	TitleGap:   14,
	Depth:      ToolbarDepth,
}

func (m ToolbarMetrics) resolve() ToolbarMetrics {
	if m.Trail <= 0 {
		m.Trail = PlatformToolbar.Trail
	}
	if m.ControlGap <= 0 {
		m.ControlGap = PlatformToolbar.ControlGap
	}
	if m.PairGap <= 0 {
		m.PairGap = PlatformToolbar.PairGap
	}
	if m.TitleGap <= 0 {
		m.TitleGap = PlatformToolbar.TitleGap
	}
	if m.Depth <= 0 {
		m.Depth = PlatformToolbar.Depth
	}
	return m
}

// Toolbar is a value spent into [TwoColumn] rather than a layout call, because
// the arrangement decides where it starts, and the arrangement is what knows
// which start applies. Every control in the leading and the trailing group
// states its own width, and the toolbar lays it out once: a control titled
// with a symbol alone draws the capsule ([ToolbarControl]), and a control
// titled with text is laid out through [ToolbarTitled]. The middle and every
// gap carry the window's drag, since under the full-size-content treatment the
// native title bar hands none over, and a toolbar may claim it back over the
// parts of itself that hold no control.
type Toolbar struct {
	// ButtonFallback is the leading inset where the window has no control
	// buttons to clear: away from the full-size-content treatment, in headless
	// rendering, and on every platform that keeps its own decorations.
	ButtonFallback unit.Dp

	// The window states Lead as the content column's own inset, so a control
	// at the toolbar's leading end stands over the first column of the content
	// beneath it. Lead has no platform default: the number is the column's,
	// not the toolbar's.
	Lead unit.Dp

	// The Toggle Sidebar button is not one of these: the arrangement puts it
	// in front of them while the pane is away.
	Leading []layout.Widget

	// Nothing is laid out in the Center's place when it is nil.
	Center layout.Widget

	Trailing []layout.Widget

	// An unstated measurement takes the platform's.
	Metrics ToolbarMetrics
}

func (t Toolbar) depth() unit.Dp { return t.Metrics.resolve().Depth }

// buttons is the run at the leading end that the window's control buttons
// claim, in pixels, over which no drag is declared; gutter is what the toolbar
// leaves after it. The toolbar's depth is the platform's toolbar, and the
// platform puts the window buttons on that strip's own middle, so a control
// centred here stands on the buttons' line without being told to. What reaches
// past the toolbar's foot is the drop shadow its controls cast, which the
// platform does not cut off at the lower edge either.
func (t Toolbar) layout(gtx layout.Context, buttons, gutter int, lead []layout.Widget) layout.Dimensions {
	m := t.Metrics.resolve()
	// The row centres every control and places the trailing group from the
	// end, so a control's offset is decided only after it is laid out: the row
	// places the tooltip surfaces of its controls once it has placed them.
	children := make([]attachment.PlacedChild, 0, len(lead)+len(t.Leading)+len(t.Trailing)+6)
	if buttons > 0 {
		// The buttons' own run is left alone: a move action declared over them
		// would fight them for the press.
		children = append(children, attachment.PlacedRigid(complayout.HSpacer(float32(buttons))))
	}
	if gutter > 0 {
		children = append(children, attachment.PlacedRigid(dragRun(gutter)))
	}
	group := append(append([]layout.Widget{}, lead...), t.Leading...)
	for i, w := range group {
		if i > 0 {
			children = append(children, attachment.PlacedRigid(pane.DragSpacer(m.ControlGap)))
		}
		children = append(children, attachment.PlacedRigid(w))
	}
	if t.Center != nil {
		if len(group) > 0 {
			children = append(children, attachment.PlacedRigid(pane.DragSpacer(m.TitleGap)))
		}
		children = append(children, attachment.PlacedRigid(t.Center))
	}
	// The bare run between the centre and the trailing group carries nothing,
	// MEASURED: finder-window-light.png reads 255 at every column of its
	// toolbar clear of a control.
	children = append(children, attachment.PlacedFlexed(1, pane.DragFill))
	for i, w := range t.Trailing {
		if i > 0 {
			children = append(children, attachment.PlacedRigid(pane.DragSpacer(m.ControlGap)))
		}
		children = append(children, attachment.PlacedRigid(w))
	}
	children = append(children, attachment.PlacedRigid(pane.DragSpacer(m.Trail)))
	// The toolbar hands what stands in it room and not a depth. Left at the
	// row's own minimum, every child would be cut to the full depth and drawn
	// from its top edge, which centres nothing.
	gtx.Constraints.Min.Y = 0
	return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, children...)
}

func ToolbarPair(controls ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]attachment.PlacedChild, 0, 2*len(controls))
		for i, w := range controls {
			if i > 0 {
				children = append(children, attachment.PlacedRigid(pane.DragSpacer(PlatformToolbar.PairGap)))
			}
			children = append(children, attachment.PlacedRigid(w))
		}
		return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, children...)
	}
}

// The inset is applied on each side of a toolbar control's text.
// components/button draws that control, and a push button never draws narrower
// than its title and the regular push button's title inset each side: 13 px,
// MEASURED in save-panel-untinted-{light,dark}.png and
// save-panel-footer-untinted-{light,dark}.png. A slot narrower than that floor
// makes the control overflow it.
const ToolbarTitleInsetDp unit.Dp = 13

// The shaper sets the text alone; the control is not laid out. The weight is
// font.Normal where style states none.
func ToolbarTitleWidth(gtx layout.Context, sh *text.Shaper, style tokens.TextStyle, title string) int {
	return typeset.LineWidth(gtx, sh, title, style, font.Normal) + 2*gtx.Dp(ToolbarTitleInsetDp)
}

// control draws its text in style through sh, so the width it is given is the
// width its text needs. Where the row has less room, control takes the room
// the row has.
func ToolbarTitled(sh *text.Shaper, style tokens.TextStyle, title string, control layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := min(ToolbarTitleWidth(gtx, sh, style, title), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return control(gtx)
	}
}

// ToolbarLead answers in pixels from the content column's leading edge, with
// the toolbar's own gutter and the inset past the window's control buttons
// both expressed as columns of the window. Read instead as a flag at either
// end, the leading edge steps at the instant the pane reaches zero, which is
// what a pane that collapses and expands rather than switching makes visible.
// The larger-of-two reading gives the same answer in both rests and passes
// between them without a step. Both halves of the Toggle Sidebar button lead
// from this one answer, so the control stands in one window column whichever
// way the pane goes.
//
// contentX is where the content column begins in the window. buttonsEnd is the
// trailing edge of the window's control buttons, or 0 where the window has
// none; fallback is what the toolbar leads from there. The two runs are
// reported apart because the buttons' own run may carry no window drag.
func ToolbarLead(gtx layout.Context, contentX int, gutter, buttonsEnd, fallback unit.Dp) (buttons, gutterRun int) {
	past := gtx.Dp(desktop.BandLeadFrom(buttonsEnd, pane.ButtonGapDp, fallback)) - contentX
	buttons = max(past, 0)
	return buttons, max(max(gtx.Dp(gutter), buttons)-buttons, 0)
}

func dragRun(w int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return desktop.DragRun(gtx, w)
	}
}

func toolbarBounds(x, w, depth int) image.Rectangle {
	return image.Rect(x, 0, x+w, depth)
}
