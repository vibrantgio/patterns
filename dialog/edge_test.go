package dialog_test

import (
	"image/color"
	"testing"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/dialog"
	"github.com/vibrantgio/theme/tokens"
)

// MEASURED, save-dialog-{light,dark}.png, the stored reference's "What the
// dialog captures measure": the sheet has no rim. The row read runs through the
// dialog's vertical middle, clear of both corners, and a rim would land a
// third value on its first covered column.
func TestTheDialogHasNoRimAgainstTheWindowBehindIt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		colors tokens.PlatformColors
	}{
		{"light", tokens.PlatformLight},
		{"dark", tokens.PlatformDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shaper := defaultShaper(t)
			props := dialog.Props{Title: decisionTitle, Body: fillRect(tc.colors.ControlAccent, 40), Shaper: shaper}
			img := golden.Capture(t, frameSize, scene(
				dialog.Render(shaper, props, true, tc.colors,
					tokens.Spacing, sharpRadius, tokens.DefaultTypography.Title2, tokens.Comfortable),
				tc.colors.WindowBackground))

			at := func(x, y int) color.NRGBA {
				o := y*img.Stride + x*4
				return color.NRGBA{R: img.Pix[o], G: img.Pix[o+1], B: img.Pix[o+2], A: img.Pix[o+3]}
			}
			mid := frameH / 2
			fill := tc.colors.WindowBackground
			lead := -1
			for x := 0; x < frameW; x++ {
				if at(x, mid) == fill {
					lead = x
					break
				}
			}
			if lead <= 0 {
				t.Fatalf("no column on row %d carries the dialog's fill %v", mid, fill)
			}
			if got := at(lead+1, mid); got != fill {
				t.Errorf("the column beside the dialog's leading edge reads %v, want its own fill %v: the dialog has no rim", got, fill)
			}
			trail := -1
			for x := frameW - 1; x >= 0; x-- {
				if at(x, mid) == fill {
					trail = x
					break
				}
			}
			if trail <= lead {
				t.Fatalf("the dialog's trailing edge came back at %d against a leading edge at %d", trail, lead)
			}
			if got := at(trail-1, mid); got != fill {
				t.Errorf("the column beside the dialog's trailing edge reads %v, want its own fill %v: the dialog has no rim", got, fill)
			}
			// And the window behind it keeps the measured dim rather than
			// meeting the dialog at some value of its own: the dialog is
			// told from it by the scrim.
			dimmed := at(4, mid)
			if dimmed == fill {
				t.Fatalf("the frame's leading margin reads the dialog's own fill %v", fill)
			}
			if got := at(lead-1, mid); got == fill {
				t.Errorf("the column outside the dialog's leading edge reads its fill %v", got)
			}
		})
	}
}
