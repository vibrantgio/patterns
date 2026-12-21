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
