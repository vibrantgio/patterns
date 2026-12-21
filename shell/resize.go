package shell

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/vibrantgio/patterns/splitter"
)

// The line this splitter draws at rest is the pane's rim: the same pixel, in
// the rim's colour, drawn over it rather than beside it. A resting window is
// unchanged by the splitter being there, and a second line a few dp off the
// first would read as a stray edge.
//
// The boundary is the rim's own leading edge and not the pane's trailing one,
// which is the pixel after it: the splitter draws from the boundary outward, so
// the pane's edge as the boundary would put the line in the content column
// instead of on the pane.
//
// A nil *PaneResize is a pane whose width is fixed. A nil State is a boundary
// nothing can take hold of, which is the static render path.
type PaneResize struct {
	// The window holds it across frames.
	State *splitter.State

	// The content column's floor stands over them: the pane stops where widening it
	// further would take the main column under the narrowest measure it may lay
	// out at.
	Min, Max unit.Dp

	// The main column's narrowest measure gives way to what the main column already
	// has, so a window too narrow for every column's minimum together does not jump
	// the boundary out from under the hand taking hold of it: a boundary may always
	// be dragged the way that gives the main column room, and never the way that
	// takes more of it away.
	Floor unit.Dp

	// It reports the width for every pointer event that moves it, already
	// clamped.
	OnChange func(width unit.Dp)

	at      unit.Dp
	dragged bool
}

// The inspector is flush, with no button and no way to leave, so it is not
// outlined the way the pane is. What parts it from the content column is the
// platform's plain seam, which is why this boundary draws the seam's own colour
// where the pane's draws the rim's.
//
// The line runs from the toolbar's lower edge to the window's foot, because no
// line crosses a toolbar. The hand-hold is the document row alone: the strips
// above and below the columns are the window's own, and this boundary resizes
// neither.
type InspectorResize struct {
	// The window holds it across frames.
	State *splitter.State

	// The main column's floor stands over them.
	Min, Max unit.Dp

	// The main column's narrowest measure gives way as [PaneResize.Floor] does.
	Floor unit.Dp

	// The width is already clamped.
	OnChange func(width unit.Dp)

	at      unit.Dp
	dragged bool
}

// The result is never zero.
func PxPerDp(gtx layout.Context) float32 {
	if gtx.Metric.PxPerDp <= 0 {
		return 1
	}
	return gtx.Metric.PxPerDp
}

func floorOver(gtx layout.Context, floor unit.Dp, have int) int {
	return min(gtx.Dp(floor), have)
}

// The arrangement is a value built fresh every frame, so moved keeps the width
// and the rest of the frame lays out at where this frame's drag left the
// boundary rather than where the last one did.
func (r *PaneResize) moved(w unit.Dp) {
	r.at, r.dragged = w, true
	if r.OnChange != nil {
		r.OnChange(w)
	}
}

func (r *PaneResize) width(have unit.Dp) unit.Dp {
	if r == nil || !r.dragged {
		return have
	}
	r.dragged = false
	return r.at
}

func (r *InspectorResize) moved(w unit.Dp) {
	r.at, r.dragged = w, true
	if r.OnChange != nil {
		r.OnChange(w)
	}
}

func (r *InspectorResize) width(have unit.Dp) unit.Dp {
	if r == nil || !r.dragged {
		return have
	}
	r.dragged = false
	return r.at
}
