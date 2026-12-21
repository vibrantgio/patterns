package pane_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

// Wide enough that the pane is a column beside a document rather than half
// the window, and deep enough that the backdrop shows past both of its ends.
const (
	windowW = 420
	windowH = 260
	paneW   = 160
)

var windowSize = image.Pt(windowW, windowH)

// Nothing in this package names a scheme, so a rule that held in one and not
// the other would be a rule that is not derived.
var themeCases = []struct {
	name   string
	colors tokens.PlatformColors
}{
	{"light", tokens.PlatformLight},
	{"dark", tokens.PlatformDark},
}

// At one pixel per dp a dp and a pixel are the same number, so the arithmetic
// under test is visible in the numbers.
func ctx(ops *op.Ops, size image.Point) layout.Context {
	gtx := layout.Context{Ops: ops}
	gtx.Metric.PxPerDp = 1
	gtx.Metric.PxPerSp = 1
	gtx.Constraints = layout.Exact(size)
	return gtx
}

func scene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

// MEASURED, voicememos-multi-folder-2026-09-18.png: the pane at x 64-283,
// y 46-786 in a window at x 56-1031, y 38-794.
func TestBoundsStandsInsideTheWindow(t *testing.T) {
	var ops op.Ops
	gtx := ctx(&ops, windowSize)
	got := pane.Bounds(gtx, windowSize, paneW, false)
	want := image.Rect(pane.MarginDp, pane.MarginDp, pane.MarginDp+paneW, windowH-pane.MarginDp)
	if got != want {
		t.Errorf("the pane stands at %v, want %v — one margin inside the window's leading, top and bottom edges", got, want)
	}
}

func TestHiddenTakesNoWidth(t *testing.T) {
	var ops op.Ops
	gtx := ctx(&ops, windowSize)
	if got := pane.Bounds(gtx, windowSize, paneW, true); !got.Empty() {
		t.Errorf("hidden, the pane occupies %v; it takes no width at all", got)
	}
	col := tokens.PlatformLight
	backdrop := col.WindowBackground
	w := func(gtx layout.Context) layout.Dimensions {
		pane.Layout(gtx, col, pane.Bounds(gtx, gtx.Constraints.Max, paneW, true),
			func(gtx layout.Context) layout.Dimensions {
				t.Error("a dismissed pane laid out its contents")
				return layout.Dimensions{}
			})
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	img := golden.Capture(t, windowSize, scene(w, backdrop))
	for x := 0; x < windowW; x++ {
		for y := 0; y < windowH; y++ {
			if got := img.RGBAAt(x, y); !sameColor(got, backdrop) {
				t.Fatalf("a dismissed pane painted %v at (%d,%d); the window shows its own bare plane", got, x, y)
			}
		}
	}
}

func TestBoundsNeverTakesMoreThanHalfTheWindow(t *testing.T) {
	var ops op.Ops
	narrow := image.Pt(200, windowH)
	gtx := ctx(&ops, narrow)
	got := pane.Bounds(gtx, narrow, 400, false)
	if want := narrow.X/2 - pane.MarginDp; got.Dx() != want {
		t.Errorf("in a %d-wide window the pane took %d, want the half-window clamp less its margin, %d", narrow.X, got.Dx(), want)
	}
	for _, tc := range []struct {
		what string
		size image.Point
	}{
		{"no area", image.Pt(0, 0)},
		{"no width to stand in", image.Pt(1, windowH)},
		{"no height to set anything into", image.Pt(windowW, 2*pane.MarginDp)},
	} {
		sgtx := ctx(&ops, tc.size)
		if got := pane.Bounds(sgtx, tc.size, paneW, false); !got.Empty() {
			t.Errorf("a window with %s laid out a pane at %v", tc.what, got)
		}
	}
}

func TestStripHoldsTheWindowButtons(t *testing.T) {
	buttonsTop := pane.ButtonInsetDp - pane.MarginDp
	buttonsBottom := buttonsTop + desktop.WindowButtonDiameter
	stripTop, stripBottom := 0, pane.StripDp
	if stripTop > buttonsTop {
		t.Errorf("the strip begins at y=%d, below the buttons' top edge at y=%d — the pane's content would start under them", stripTop, buttonsTop)
	}
	if stripBottom < buttonsBottom {
		t.Errorf("the strip ends at y=%d, above the buttons' bottom edge at y=%d — the pane's content would run under them", stripBottom, buttonsBottom)
	}
	if mid := pane.MarginDp + pane.StripDp/2; unit.Dp(mid) != pane.Buttons.Center {
		t.Errorf("the strip's middle line is y=%d in the window and the buttons' is y=%v; a control centred in the strip would sit off their line", mid, pane.Buttons.Center)
	}
	// MEASURED: the band runs 52 in voicememos-multi-folder-2026-09-18.png and
	// the pane starts at row 8 of it.
	if got, want := pane.MarginDp+pane.StripDp+pane.MarginDp, pane.BandDp; got != want {
		t.Errorf("the pane's strip with a margin either side measures %d and the band %d; the pane's top edge does not sit inside the band", got, want)
	}
	if mid := pane.BandDp / 2; unit.Dp(mid) != pane.Buttons.Center {
		t.Errorf("the band's middle line is y=%d and the buttons' is y=%v; a control centred in the band would sit off their line", mid, pane.Buttons.Center)
	}
}

func TestRimAndShadowAreThePlatformsNames(t *testing.T) {
	for _, tc := range themeCases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := pane.RimColor(tc.colors), tc.colors.PaneRim; got != want {
				t.Errorf("the pane's rim is %v, want the platform's measured rim %v", got, want)
			}
			if got := pane.RimColor(tc.colors); got.A != 0xff {
				t.Errorf("the pane's rim has coverage %d, want an opaque answer — the measured pixel is the colour", got.A)
			}
			if got, want := pane.Shadow(tc.colors), tc.colors.PaneShadow; got != want {
				t.Errorf("the pane's shadow is %v, want the platform's measured reading %v", got, want)
			}
		})
	}
}

func TestSurfaceIsTheChromeMaterial(t *testing.T) {
	for _, tc := range themeCases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := pane.Surface(tc.colors), tc.colors.SidebarMaterial; got != want {
				t.Errorf("the pane fills %v, want the chrome material %v", got, want)
			}
		})
	}
}

func TestThePaneDrawsARimOnEverySideAndNoSeam(t *testing.T) {
	for _, tc := range themeCases {
		t.Run(tc.name, func(t *testing.T) {
			var bounds image.Rectangle
			w := func(gtx layout.Context) layout.Dimensions {
				bounds = pane.Bounds(gtx, gtx.Constraints.Max, paneW, false)
				pane.Layout(gtx, tc.colors, bounds, nil)
				pane.PaintShadow(gtx, tc.colors, bounds)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			plane := tc.colors.WindowBackground
			img := golden.Capture(t, windowSize, scene(w, plane))
			rim, fill := pane.RimColor(tc.colors), pane.Surface(tc.colors)
			seam := vgcolor.Flatten(tc.colors.Separator, fill)

			// Mid-run on each edge, clear of the corners' arcs.
			midY := (bounds.Min.Y + bounds.Max.Y) / 2
			midX := (bounds.Min.X + bounds.Max.X) / 2
			for _, probe := range []struct {
				what     string
				x, y     int
				inX, inY int
			}{
				{"leading", bounds.Min.X, midY, 1, 0},
				{"trailing", bounds.Max.X - 1, midY, -1, 0},
				{"trailing, in the band", bounds.Max.X - 1, bounds.Min.Y + pane.StripDp/2, -1, 0},
				{"top", midX, bounds.Min.Y, 0, 1},
				{"bottom", midX, bounds.Max.Y - 1, 0, -1},
			} {
				if got := img.RGBAAt(probe.x, probe.y); !sameColor(got, rim) {
					t.Errorf("the pane's %s edge at (%d,%d) draws %v, want the rim %v", probe.what, probe.x, probe.y, got, rim)
				}
				if got := img.RGBAAt(probe.x+probe.inX, probe.y+probe.inY); !sameColor(got, fill) {
					t.Errorf("one pixel inside the pane's %s edge draws %v, want the chrome material %v — the rim is wider than a hairline", probe.what, got, fill)
				}
				if got := img.RGBAAt(probe.x, probe.y); sameColor(got, seam) && rim != seam {
					t.Errorf("the pane's %s edge draws the separator %v; an inset pane is bounded by its rim, not by a seam", probe.what, seam)
				}
			}

			// The shadowed plane is not told apart from the fill here, because in the
			// dark appearance the platform's chrome material and its shadowed plane are
			// two of 255 apart.
			outside := img.RGBAAt(bounds.Min.X-1, midY)
			if sameColor(outside, plane) {
				t.Errorf("the column beside the pane's leading rim draws the bare surface %v; the pane casts a shadow on it", plane)
			}
			far := img.RGBAAt(bounds.Max.X+2*int(pane.Shadow(tc.colors).Reach), midY)
			if !sameColor(far, plane) {
				t.Errorf("twice the shadow's reach past the pane the window draws %v, want its bare surface %v", far, plane)
			}
		})
	}
}

// One step of slack per channel, because a rounded fill's straight runs come
// back that way.
func sameColor(got color.RGBA, want color.NRGBA) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a) - int(b)
		}
		return int(b) - int(a)
	}
	return d(got.R, want.R) <= 1 && d(got.G, want.G) <= 1 && d(got.B, want.B) <= 1
}

func TestPaneGolden(t *testing.T) {
	contents := func(c color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			// A block in the pane's body shows that the contents get the pane's own size
			// and are clipped to its inside.
			defer op.Offset(image.Pt(0, pane.StripDp)).Push(gtx.Ops).Pop()
			size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y-pane.StripDp)
			paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
			return layout.Dimensions{Size: size}
		}
	}
	for _, tc := range themeCases {
		t.Run(tc.name, func(t *testing.T) {
			w := func(gtx layout.Context) layout.Dimensions {
				b := pane.Bounds(gtx, gtx.Constraints.Max, paneW, false)
				pane.Layout(gtx, tc.colors, b, contents(tc.colors.SelectedContentBackground))
				pane.PaintShadow(gtx, tc.colors, b)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			golden.Render(t, tc.name+"-pane", windowSize, scene(w, tc.colors.WindowBackground))
		})
	}
}
