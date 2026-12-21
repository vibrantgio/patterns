// [TwoColumn] is the application shell the platform's own sidebar windows
// stand in, and the one a window with a pane composes itself from: the pane
// down the leading edge with its own column and its bare marks, the content
// column beside it carrying one [Toolbar] across its top, an optional
// inspector down the trailing edge, a footer under each column, a splitter
// on each boundary, and the one [ToggleSidebar] button that stands bare on
// the pane while it is there and bordered in the toolbar once it is away.
// It reports a [PaneLayout] — the arrangement in window coordinates — and
// sends a changed arrangement to the application's update, where an
// [ArrangementMemory] keeps the widths and the shown state.
//
// [ThreeColumn] is the arrangement beside it, for a window whose document is
// chosen from a list: the same pane, then a list column of absolute width on
// a splitter of its own with its rows and its footer, then the content
// column absorbing the rest, with one toolbar across the two of them and one
// share per column. It reports a [ThreeColumnLayout] and sends its two
// widths in the same way.
package shell

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/patterns/navbar"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/theme/theme"
)

type Props struct {
	Navbar navbar.Props

	// A nil Footer omits the strip.
	Footer layout.Widget

	// Each entry is a stream, so a section re-renders on a theme change without a
	// layer-boundary adapter. Nil entries render empty. Each section receives an
	// unbounded height, so it must return its natural height.
	Sections []rx.Observable[layout.Widget]

	// Zero keeps sections at the full page width, and each section then owns its
	// own max width and centring. The navbar stays full-bleed.
	ContentMaxWidth unit.Dp
}

// An app needs this number when it caps a shell window's top edge at the depth
// of the navbar band. patterns/navbar fills whatever it is handed, so the bar
// stands in the band rather than settling it.
func NavbarHeight() unit.Dp {
	return unit.Dp(pane.BandDp)
}

func Shell(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	return stackedPageObservable(th, props)
}

func emptyWidget(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: gtx.Constraints.Min}
}
