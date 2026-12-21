package dialog_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/dialog"
	themecolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

// A dismissible dialog's close mark is a drawn cross, not a symbol and not a
// filled control, so it clears the floor for a mark that carries meaning
// without being read as text; the text floor is the wrong criterion. The
// colours are the platform's, so this is a guard against a future mapping and
// not a derivation.
const closeMarkFloor = tokens.GraphicFloor

// The mark is drawn in an ordinary components/button at the density's control
// height, and a control's target is the control.
var closeTargetDp = int(tokens.Comfortable.ControlHeight)

// The inset keeps the search for the close mark clear of the scrim that shows
// through the surface's rounded corners.
var cornerInset = int(tokens.Radius.Lg) + 1

// No title and no body leave the close mark as the only thing drawn inside
// the surface, so the mark is found in the pixels with no coordinate written
// down.
func markOnly() dialog.Props {
	return dialog.Props{Title: "", Body: nil}
}

// inset is how far in the mark search starts: far enough to clear the corner
// arcs, where the scrim shows through.
func surfaceAndMark(img *image.RGBA, fill color.NRGBA, inset int) (surface, mark image.Rectangle, markColor color.NRGBA, contrast float64) {
	at := func(x, y int) color.NRGBA {
		p := img.RGBAAt(x, y)
		return color.NRGBA{R: p.R, G: p.G, B: p.B, A: 255}
	}
	b := img.Bounds()
	surface = image.Rectangle{Min: image.Pt(b.Max.X, b.Max.Y), Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if at(x, y) != fill {
				continue
			}
			surface.Min.X = min(surface.Min.X, x)
			surface.Min.Y = min(surface.Min.Y, y)
			surface.Max.X = max(surface.Max.X, x+1)
			surface.Max.Y = max(surface.Max.Y, y+1)
		}
	}
	if surface.Empty() {
		return surface, image.Rectangle{}, markColor, 0
	}

	inner := surface.Inset(inset)
	mark = image.Rectangle{Min: image.Pt(inner.Max.X, inner.Max.Y), Max: inner.Min}
	for y := inner.Min.Y; y < inner.Max.Y; y++ {
		for x := inner.Min.X; x < inner.Max.X; x++ {
			px := at(x, y)
			// Six levels of departure: below that is the dither and the
			// rounding a solid fill picks up on its way through the GPU.
			if absDiffU8(px.R, fill.R) < 6 && absDiffU8(px.G, fill.G) < 6 && absDiffU8(px.B, fill.B) < 6 {
				continue
			}
			mark.Min.X = min(mark.Min.X, x)
			mark.Min.Y = min(mark.Min.Y, y)
			mark.Max.X = max(mark.Max.X, x+1)
			mark.Max.Y = max(mark.Max.Y, y+1)
			if cr := themecolor.Magnitude(px, fill); cr > contrast {
				contrast, markColor = cr, px
			}
		}
	}
	return surface, mark, markColor, contrast
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func captureDismissible(t *testing.T, c tokens.PlatformColors, bg color.NRGBA) (*image.RGBA, color.NRGBA) {
	t.Helper()
	shaper := defaultShaper(t)
	// The default radius rather than the goldens' sharp one: this is a
	// measurement and not a stored image, and the pointer half of these tests
	// drives the live pipeline, so both halves measure one dialog.
	w := dialog.Render(shaper, markOnly(), true, c, tokens.Spacing, tokens.Radius,
		tokens.DefaultTypography.Title2, tokens.Comfortable)
	return golden.Capture(t, frameSize, scene(w, bg)), c.WindowBackground
}

// The test reads the rendered pixels rather than the tokens: a mark that
// clears the floor in theory but is drawn thinner than it measures is a mark
// nobody can see. Run it with -v to read the numbers.
func TestCloseMarkContrast(t *testing.T) {
	for _, sc := range []struct {
		name string
		c    tokens.PlatformColors
		bg   color.NRGBA
	}{
		{"light", tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255}},
		{"dark", tokens.PlatformDark, color.NRGBA{R: 20, G: 20, B: 20, A: 255}},
	} {
		t.Run(sc.name, func(t *testing.T) {
			img, fill := captureDismissible(t, sc.c, sc.bg)
			surface, mark, markColor, contrast := surfaceAndMark(img, fill, cornerInset)
			if surface.Empty() {
				t.Fatal("no surface found: nothing in the frame holds the dialog's own fill")
			}
			if mark.Empty() {
				t.Fatal("no close mark found: the dismissible dialog's surface is bare")
			}
			t.Logf("surface %v, mark %v (%d×%d px), colour %v on fill %v, |Lc| %.2f",
				surface, mark, mark.Dx(), mark.Dy(), markColor, fill, contrast)

			if contrast < closeMarkFloor {
				t.Errorf("close mark on the dialog surface = |Lc| %.2f, want at least |Lc| %.1f",
					contrast, closeMarkFloor)
			}
			// The mark is square by construction — two diagonals of one
			// length — and a stretched one would mean the icon box stopped
			// being square somewhere upstream.
			if mark.Dx() != mark.Dy() {
				t.Errorf("close mark measures %d×%d px, want a square mark", mark.Dx(), mark.Dy())
			}
			// Contrast alone never shows a mark and not a speck, because the mark colour
			// is the same however little of it gets drawn. A window close control measures
			// 14 dp where one pixel is one dp; 13 rather than 14 only so a stroke that
			// antialiases a shade differently is not a failure.
			const markFloor = 13
			if mark.Dx() < markFloor {
				t.Errorf("close mark measures %d px across, want at least %d", mark.Dx(), markFloor)
			}
		})
	}
}

// Presses walk outward from the mark's own centre until one stops arriving,
// so the result is the live target and not a restatement of the constant that
// produced it. The walk stays well inside the surface: past it a press lands
// on the scrim, which closes a dismissible dialog too.
func TestCloseTargetMeetsTheStandaloneFloor(t *testing.T) {
	// The mark's centre comes from the static render, which lays the header out
	// exactly as the live pipeline does.
	img, fill := captureDismissible(t, tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255})
	surface, mark, _, _ := surfaceAndMark(img, fill, cornerInset)
	if mark.Empty() {
		t.Fatal("no close mark found to measure the target of")
	}
	cx := (mark.Min.X + mark.Max.X) / 2
	cy := (mark.Min.Y + mark.Max.Y) / 2

	var closed int
	w := liveDialog(t, dialog.Props{
		Open:    rx.Of(true),
		OnClose: func(_ layout.Context) { closed++ },
	})
	r := new(gioinput.Router)
	ops := new(op.Ops)
	// Frame 1 registers the areas, frame 2 settles the focus the dialog takes
	// on opening. Presses land from frame 3 on.
	driveFrame(w, ops, r, frameSize)
	driveFrame(w, ops, r, frameSize)

	press := func(x, y int) bool {
		before := closed
		pt := f32.Pt(float32(x), float32(y))
		r.Queue(
			pointer.Event{Kind: pointer.Press, Position: pt, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
			pointer.Event{Kind: pointer.Release, Position: pt, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		)
		driveFrame(w, ops, r, frameSize)
		return closed > before
	}

	if !press(cx, cy) {
		t.Fatalf("a press on the mark itself at (%d,%d) did not close the dismissible dialog", cx, cy)
	}

	// bound keeps the walk clear of the surface's edge by a margin wider than
	// the floor it is measuring, so a target that overshot would still be
	// seen rather than being cut off at the bound.
	const bound = 30
	reach := func(dx, dy int) int {
		for n := 1; n <= bound; n++ {
			x, y := cx+n*dx, cy+n*dy
			if !image.Pt(x, y).In(surface.Inset(2)) {
				t.Fatalf("the walk (%d,%d) left the surface at n=%d before the target ended", dx, dy, n)
			}
			if !press(x, y) {
				return n - 1
			}
		}
		return bound
	}
	left, right := reach(-1, 0), reach(1, 0)
	up, down := reach(0, -1), reach(0, 1)
	width, height := left+right+1, up+down+1
	t.Logf("close target measures %d×%d dp around (%d,%d): %d left, %d right, %d up, %d down",
		width, height, cx, cy, left, right, up, down)

	if width < closeTargetDp {
		t.Errorf("close target is %d dp wide, want at least %d", width, closeTargetDp)
	}
	if height < closeTargetDp {
		t.Errorf("close target is %d dp tall, want at least %d", height, closeTargetDp)
	}
	// The drawn mark is a fraction of the target it answers to, which is the
	// point of the slop and is worth failing on if it ever inverts.
	if width <= mark.Dx() || height <= mark.Dy() {
		t.Errorf("close target %d×%d does not exceed the %d×%d mark drawn in it",
			width, height, mark.Dx(), mark.Dy())
	}
}
