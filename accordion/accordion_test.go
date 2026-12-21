package accordion_test

import (
	"context"
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/accordion"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

const (
	frameW = 240
	frameH = 240
)

var frameSize = image.Pt(frameW, frameH)

// The default typography's faces are pinned and system fonts are off, so the
// stored images are the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

func bodyRect(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

func scene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

// Titles are ASCII only so no symbol reaches a stored image. The header is a
// fixed 48 dp tall (headerHDp) whatever the title, so the geometry every
// interaction test here computes from that number holds for any title.
var sectionTitles = []string{"Overview", "Tokens", "Density"}

// The body colours are unrelated to the theme so the same fixture is reused
// for the light and dark goldens.
func threeSections() []accordion.Section {
	return []accordion.Section{
		{Title: sectionTitles[0], Body: bodyRect(color.NRGBA{R: 0xff, G: 0x40, B: 0x40, A: 0xff})},
		{Title: sectionTitles[1], Body: bodyRect(color.NRGBA{R: 0x40, G: 0xc0, B: 0x60, A: 0xff})},
		{Title: sectionTitles[2], Body: bodyRect(color.NRGBA{R: 0x40, G: 0x70, B: 0xff, A: 0xff})},
	}
}

func TestAccordionGolden(t *testing.T) {
	shaper := defaultShaper(t)
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	darkBG := color.NRGBA{R: 20, G: 20, B: 20, A: 255}

	cases := []struct {
		name   string
		open   map[int]bool
		colors tokens.PlatformColors
		bg     color.NRGBA
	}{
		{"light-three-sections-first-open", map[int]bool{0: true}, tokens.PlatformLight, lightBG},
		{"dark-three-sections-all-closed", map[int]bool{}, tokens.PlatformDark, darkBG},
		// The interaction test exercises SingleOpen; this golden pins only the
		// "one section open in the middle" appearance the mode produces.
		{"light-single-open-mode", map[int]bool{1: true}, tokens.PlatformLight, lightBG},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := accordion.Props{Sections: threeSections(), Shaper: shaper}
			w := accordion.Render(shaper, props, tc.open, tc.colors, tokens.Spacing, tokens.DefaultTypography.SystemFont)
			golden.Render(t, tc.name, frameSize, scene(w, tc.bg))
		})
	}
}

func TestAccordionChevronRotatesBetweenStates(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}

	render := func(open map[int]bool) *image.RGBA {
		// A Body of the accordion's own fill and a title identical in both renders
		// leave the chevron as the only source of a pixel diff.
		sections := []accordion.Section{{Title: sectionTitles[0], Body: bodyRect(tokens.PlatformLight.ControlBackground)}}
		props := accordion.Props{Sections: sections, Shaper: shaper}
		// The crop to the header strip keeps the body area out of the diff, however
		// the renderer pads.
		w := accordion.Render(shaper, props, open, tokens.PlatformLight, tokens.Spacing, tokens.DefaultTypography.SystemFont)
		return golden.Capture(t, image.Pt(48, 48), scene(w, bg))
	}

	closed := render(map[int]bool{})
	open := render(map[int]bool{0: true})
	if n := golden.PixelDiff(closed, open); n == 0 {
		t.Errorf("open and closed headers render identically; expected chevron pixels to rotate")
	}
}

func liveWidget(t *testing.T, obs rx.Observable[layout.Widget]) layout.Widget {
	t.Helper()
	var w layout.Widget
	if err := obs.Subscribe(context.Background(), func(next layout.Widget, _ error, done bool) {
		if !done && next != nil {
			w = next
		}
	}).Wait(); err != nil {
		t.Fatalf("Accordion subscribe: %v", err)
	}
	if w == nil {
		t.Fatal("Accordion did not emit an initial layout.Widget")
	}
	return w
}

func driveFrame(w layout.Widget, ops *op.Ops, r *gioinput.Router, size image.Point) layout.Dimensions {
	ops.Reset()
	gtx := layout.Context{
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Ops:         ops,
		Source:      r.Source(),
	}
	dims := w(gtx)
	r.Frame(ops)
	return dims
}

// With PxPerDp=1 each of the three headers is 240×48 px, and with no open
// bodies header i occupies y∈[48i, 48(i+1)]. A click at (96, 24) lands on
// header 0 and gives it focus, the seed for the arrow traversal.
func TestAccordionArrowSpaceEnter(t *testing.T) {
	var calls []int
	props := accordion.Props{
		Sections: []accordion.Section{
			{Title: sectionTitles[0]},
			{Title: sectionTitles[1]},
			{Title: sectionTitles[2]},
		},
		Open:     rx.Of(map[int]bool{}),
		OnToggle: func(_ layout.Context, idx int) { calls = append(calls, idx) },
		Shaper:   defaultShaper(t),
	}
	w := liveWidget(t, accordion.Accordion(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	// Two warm-up frames so the router has stable hit-test data for
	// each header's clip area before pointer events are queued.
	driveFrame(w, ops, r, frameSize)
	driveFrame(w, ops, r, frameSize)

	hit := f32.Pt(96, 24)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
		pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
	)
	driveFrame(w, ops, r, frameSize)

	r.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	driveFrame(w, ops, r, frameSize)
	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, frameSize)

	r.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	driveFrame(w, ops, r, frameSize)
	r.Queue(
		key.Event{Name: key.NameSpace, State: key.Press},
		key.Event{Name: key.NameSpace, State: key.Release},
	)
	driveFrame(w, ops, r, frameSize)

	r.Queue(key.Event{Name: key.NameUpArrow, State: key.Press})
	driveFrame(w, ops, r, frameSize)
	r.Queue(key.Event{Name: key.NameUpArrow, State: key.Press})
	driveFrame(w, ops, r, frameSize)
	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, frameSize)

	want := []int{0, 1, 2, 0}
	if !equalInts(calls, want) {
		t.Fatalf("OnToggle call sequence:\n got  %v\n want %v", calls, want)
	}
}

// Initial Open={0:true}, so the layout is:
//
//	header 0  y∈[0, 48]
//	body   0  y∈[48, 144]
//	header 1  y∈[144, 192]
//	header 2  y∈[192, 240]
//
// A click at (96, 168) lands on header 1, closed in the snapshot.
func TestAccordionSingleOpenCollapsesPrior(t *testing.T) {
	var calls []int
	props := accordion.Props{
		Sections: []accordion.Section{
			{Title: sectionTitles[0], Body: bodyRect(color.NRGBA{A: 0xff})},
			{Title: sectionTitles[1], Body: bodyRect(color.NRGBA{A: 0xff})},
			{Title: sectionTitles[2], Body: bodyRect(color.NRGBA{A: 0xff})},
		},
		Open:       rx.Of(map[int]bool{0: true}),
		OnToggle:   func(_ layout.Context, idx int) { calls = append(calls, idx) },
		SingleOpen: true,
		Shaper:     defaultShaper(t),
	}
	w := liveWidget(t, accordion.Accordion(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, frameSize)
	driveFrame(w, ops, r, frameSize)

	hit := f32.Pt(96, 168)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
		pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
	)
	driveFrame(w, ops, r, frameSize)

	want := []int{0, 1}
	if !equalInts(calls, want) {
		t.Fatalf("SingleOpen call sequence:\n got  %v\n want %v", calls, want)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
