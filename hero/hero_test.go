package hero_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/hero"
	"github.com/vibrantgio/theme/tokens"
)

const (
	frameW, frameH = 480, 240
)

var (
	frameSize = image.Pt(frameW, frameH)
	// Sharp corner radius keeps the goldens deterministic — anti-aliased
	// rounded corners and the CTA radii both vary slightly
	// between GPU contexts, breaking pixel-exact diffs.
	sharpRadius = tokens.RadiusScale{}
)

// The default typography's faces are pinned and system fonts are off, so
// the stored images are the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

// The hero's four text slots. ASCII only: Latin text in Roboto rasterises
// identically on every machine when shaped with DeterministicShaper, so no
// symbol reaches a stored image.
//
// The title is short on purpose: with a Visual the text column is half of a
// 480 px frame, and LargeTitle is the largest role in the scale, so a
// longer title would wrap to three lines and push the subtitle off the bottom.
const (
	heroEyebrow  = "Design system"
	heroTitle    = "Vibrant Gio"
	heroSubtitle = "One coherent system for native desktop apps."
	primaryCTA   = "Get started"
	secondaryCTA = "Read docs"
)

func heroText(shaper *text.Shaper) hero.Props {
	return hero.Props{Title: heroTitle, Subtitle: heroSubtitle, Shaper: shaper}
}

func withVisual(p hero.Props, visual layout.Widget) hero.Props {
	p.Visual = visual
	return p
}

func withEyebrowAndCTAs(p hero.Props) hero.Props {
	p.Eyebrow = heroEyebrow
	p.PrimaryCTA = &hero.CTA{Title: primaryCTA}
	p.SecondaryCTA = &hero.CTA{Title: secondaryCTA}
	return p
}

// A Visual stand-in: Visual is a caller-supplied illustration slot, so a
// flat block keeps it a structural marker while the hero's own four roles
// carry the text.
func fillRect(c color.NRGBA, heightDp float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(unit.Dp(heightDp))
		size := image.Pt(gtx.Constraints.Max.X, h)
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
		return layout.Dimensions{Size: size}
	}
}

func scene(w layout.Widget, bgColor color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return golden.On(bgColor, w)(gtx)
	}
}

func TestHeroGolden(t *testing.T) {
	shaper := defaultShaper(t)
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	darkBG := color.NRGBA{R: 20, G: 20, B: 20, A: 255}
	visual := fillRect(color.NRGBA{R: 60, G: 110, B: 200, A: 255}, 120)

	cases := []struct {
		name   string
		colors tokens.PlatformColors
		bg     color.NRGBA
		props  hero.Props
	}{
		{
			name:   "light-text-only",
			colors: tokens.PlatformLight,
			bg:     lightBG,
			props:  heroText(shaper),
		},
		{
			name:   "dark-text-only",
			colors: tokens.PlatformDark,
			bg:     darkBG,
			props:  heroText(shaper),
		},
		{
			name:   "light-with-visual",
			colors: tokens.PlatformLight,
			bg:     lightBG,
			props:  withVisual(heroText(shaper), visual),
		},
		{
			name:   "light-eyebrow-and-dual-cta",
			colors: tokens.PlatformLight,
			bg:     lightBG,
			props:  withEyebrowAndCTAs(heroText(shaper)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := hero.Render(shaper, tc.props, tc.colors, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)
			golden.Render(t, tc.name, frameSize, scene(w, tc.bg))
		})
	}
}

func TestHeroVisualSlotShiftsLayout(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	visual := fillRect(color.NRGBA{R: 60, G: 110, B: 200, A: 255}, 120)

	textOnly := hero.Render(shaper, heroText(shaper), tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)
	split := hero.Render(shaper, withVisual(heroText(shaper), visual), tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)

	imgA := golden.Capture(t, frameSize, scene(textOnly, bg))
	imgB := golden.Capture(t, frameSize, scene(split, bg))
	if n := golden.PixelDiff(imgA, imgB); n == 0 {
		t.Error("text-only and with-visual hero render identically; expected the Visual slot to introduce a two-column split")
	}
}

func TestHeroLightDarkDiffer(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}

	props := withEyebrowAndCTAs(heroText(shaper))
	light := hero.Render(shaper, props, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)
	dark := hero.Render(shaper, props, tokens.PlatformDark, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)

	imgLight := golden.Capture(t, frameSize, scene(light, bg))
	imgDark := golden.Capture(t, frameSize, scene(dark, bg))
	if n := golden.PixelDiff(imgLight, imgDark); n == 0 {
		t.Error("light and dark hero render identically; expected colour differences")
	}
}

// The measurement is the default CTA's own pixels: the widest unbroken run
// of the accent fill on any scanline is the button's width, since the
// default action is the only accent-filled block in a hero and sharpRadius
// keeps its corners square.
func TestLongCTATitleGrowsTheButton(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	fill := tokens.PlatformLight.DefaultButtonFill

	ctaWidth := func(title string) int {
		p := heroText(shaper)
		p.PrimaryCTA = &hero.CTA{Title: title}
		w := hero.Render(shaper, p, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography, tokens.Comfortable)
		img := golden.Capture(t, frameSize, scene(w, bg))
		return widestRunOf(img, fill)
	}

	const floor = 120 // ctaIntrinsicWidth in px at the 1:1 metric capture uses

	short := ctaWidth("Go")
	if short < 0 {
		return // headless unavailable; capture called t.Skip
	}
	if short != floor {
		t.Errorf("short CTA drew %d px wide, want the %d px intrinsic floor", short, floor)
	}

	// Long enough to drive the width at the platform's 8 dp inset: the
	// floor is 120 px and the title plus both insets has to beat it.
	const longTitle = "Read the documentation"
	long := ctaWidth(longTitle)
	if long <= floor {
		t.Errorf("CTA titled %q drew %d px wide, still at or under the %d px floor: the title is being clipped to the cell instead of sizing it",
			longTitle, long, floor)
	}
	if long <= short {
		t.Errorf("a long CTA title (%d px) is no wider than a short one (%d px)", long, short)
	}
}

func widestRunOf(img *image.RGBA, c color.NRGBA) int {
	want := color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	b := img.Bounds()
	best := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		run := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				run++
				if run > best {
					best = run
				}
			} else {
				run = 0
			}
		}
	}
	return best
}
