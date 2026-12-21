package shell

import (
	"image"

	"gioui.org/layout"

	"github.com/vibrantgio/components/attachment"
)

// r is in gtx's own coordinates. A window's root sets it to the window's content
// area before it lays out its arrangement; every layout below moves it, with
// the floating surfaces, by [attachment.AvailableRoomAt] and
// [attachment.PlacingFlex]. A layout that pushes an offset without moving them
// places the surface away from its anchor.
//
// The value is defined in [github.com/vibrantgio/mvu/desktop], so
// [CapChrome] and every [github.com/vibrantgio/mvu/desktop.CapTop] move it by
// the inset they push. A window sets the room above the cap and makes no
// correction for the strip.
func WithAvailableRoom(gtx layout.Context, r image.Rectangle) layout.Context {
	return attachment.WithAvailableRoom(gtx, r)
}
