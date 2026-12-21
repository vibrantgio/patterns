package shell

import (
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
)

// The caller's own options come after the treatment. Away from the treatment
// the platform keeps its decorations, the measurements report zero and the
// arrangement lays out from its own edge insets.
func PaneWindow(opts ...app.Option) []app.Option {
	return append(desktop.FullSizeContent(), opts...)
}

// The request is sent when the placement changes and not on every emission.
var buttonPlace atomic.Value

// Both values are in dp from the window's top-leading corner; zero on an axis
// means the platform's own geometry there.
type buttonPlacement struct{ leading, center unit.Dp }

// Gio re-hides the buttons on every configuration rebuild, so the re-assertion
// is registered on the mvu configure seam rather than made once. The buttons
// are measured from the window's own glass and from nothing drawn beneath
// them, so nothing the application draws may move them: not the pane arriving
// and not the pane leaving.
//
// standing is the screen's answer to whether the application lays out in the
// strip at all. A screen that lays its content out below the native strip asks
// for no placement, so the whole strip is the platform's there. A nil
// predicate is a window whose every screen stands in the strip.
func StandWindowButtons(w *mvu.Window, standing func() bool) {
	desktop.ShowWindowButtons(w)
	PlaceWindowButtons(standing == nil || standing())
}

// A window whose screens differ calls it as each comes up.
func PlaceWindowButtons(standing bool) {
	p := buttonPlacement{}
	if standing {
		p = buttonPlacement{leading: pane.Buttons.Leading, center: pane.Buttons.Center}
	}
	if prev, ok := buttonPlace.Load().(buttonPlacement); ok && prev == p {
		return
	}
	buttonPlace.Store(p)
	desktop.PlaceWindowButtonsAt(p.leading, p.center)
}

// With the pane away the buttons are back on the platform's own line, and the
// native strip they stand in can reach below a shallower strip of the
// screen's own. An overlay clears the larger of the screen's strip and the
// native strip, since either would put it on top of a live control.
//
// band is the depth the screen lays out itself, which is [ToolbarDepth] for a
// screen carrying a toolbar and zero for one laying out under the native
// strip.
func ChromeTop(band unit.Dp) unit.Dp {
	if inset := desktop.TopInset(); inset > band {
		return inset
	}
	return band
}

// A toast or a dialog stands in CapChrome, because either landing on the
// toolbar would cover controls that are live under it.
func CapChrome(band func() unit.Dp, w layout.Widget) layout.Widget {
	return desktop.CapTop(func() unit.Dp { return ChromeTop(band()) }, w)
}
