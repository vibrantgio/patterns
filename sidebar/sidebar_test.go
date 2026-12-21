package sidebar_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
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
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
	"golang.org/x/image/math/fixed"
)

const (
	expandedW  = 220
	collapsedW = 48
	frameH     = 256
)

var (
	expandedSize  = image.Pt(expandedW, frameH)
	collapsedSize = image.Pt(collapsedW, frameH)
)

// The faces are pinned and system fonts are off, so the stored images are
// the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

// A deterministic shape avoids font rasterisation differences across
// platforms, and a colour of its own lets a scan tell the symbol's columns
// from the text's. That is why it ignores the colour the row hands it.
func testIcon() icons.Painter {
	return func(gtx layout.Context, box int, _ color.NRGBA) {
		defer op.Offset(image.Pt((box-16)/2, (box-16)/2)).Push(gtx.Ops).Pop()
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0xff},
			clip.Rect{Max: image.Pt(16, 16)}.Op())
	}
}

// Twenty titles, so the overflow goldens show distinct rows. ASCII only: no
// symbol reaches a stored image. The titles are short because the expanded
// rail is 220 px wide and a longer title is ellipsized, not wrapped.
var itemTitles = []string{
	"Overview", "Tokens", "Colour", "Type", "Density", "Motion",
	"Elevation", "Icons", "Layout", "Forms", "Tables", "Charts",
	"Lists", "Menus", "Panes", "Sheets", "Toasts", "Badges",
	"Fields", "Buttons",
}

// An activeIdx below zero marks no item Active.
func navItems(n, activeIdx int) []sidebar.Item {
	out := make([]sidebar.Item, n)
	for i := range out {
		out[i] = sidebar.Item{Icon: testIcon(), Title: itemTitles[i], OnClick: func(_ layout.Context) {}}
		out[i].Active = i == activeIdx
	}
	return out
}

func scene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

func TestSidebarGolden(t *testing.T) {
	shaper := defaultShaper(t)
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	darkBG := color.NRGBA{R: 20, G: 20, B: 20, A: 255}

	cases := []struct {
		name      string
		collapsed bool
		colors    tokens.PlatformColors
		bg        color.NRGBA
		size      image.Point
		activeIdx int
	}{
		{"light-expanded", false, tokens.PlatformLight, lightBG, expandedSize, -1},
		{"light-collapsed", true, tokens.PlatformLight, lightBG, collapsedSize, -1},
		{"dark-expanded-active-second", false, tokens.PlatformDark, darkBG, expandedSize, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := sidebar.Props{Items: navItems(3, tc.activeIdx), Shaper: shaper}
			w := sidebar.Render(shaper, props, tc.collapsed, tc.colors, tokens.Spacing, tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
			golden.Render(t, tc.name, tc.size, scene(w, tc.bg))
		})
	}
}

// A pill that resolved to the chrome material would silently break the
// active-item indicator.
func TestSidebarActiveSelectionIsVisible(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}

	// render takes the *testing.T it is called with: golden.Capture skips with
	// t.Skipf, which is runtime.Goexit, on a machine without a headless GPU.
	// Handed the parent's t from inside a subtest, that Goexit unwinds the
	// subtest's goroutine while marking the parent skipped, and the testing
	// package reports it as a failure, not a skip.
	render := func(t *testing.T, activeIdx int, colors tokens.PlatformColors) *image.RGBA {
		t.Helper()
		props := sidebar.Props{Items: navItems(2, activeIdx), Shaper: shaper}
		w := sidebar.Render(shaper, props, false, colors, tokens.Spacing, tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
		return golden.Capture(t, expandedSize, scene(w, bg))
	}

	for _, c := range []struct {
		name   string
		colors tokens.PlatformColors
	}{
		{"light", tokens.PlatformLight},
		{"dark", tokens.PlatformDark},
	} {
		t.Run(c.name, func(t *testing.T) {
			def := render(t, -1, c.colors)
			act := render(t, 0, c.colors)
			if n := golden.PixelDiff(def, act); n == 0 {
				t.Errorf("%s: active and default render identically; expected the selection pill's pixels", c.name)
			}
		})
	}
}

// State referenced by the layout.Widget closure stays valid for the test's
// lifetime because the rx.Defer scope captures it.
func liveWidget(t *testing.T, sb rx.Observable[layout.Widget]) layout.Widget {
	t.Helper()
	var w layout.Widget
	if err := sb.Subscribe(context.Background(), func(next layout.Widget, _ error, done bool) {
		if !done && next != nil {
			w = next
		}
	}).Wait(); err != nil {
		t.Fatalf("Sidebar subscribe: %v", err)
	}
	if w == nil {
		t.Fatal("Sidebar did not emit an initial layout.Widget")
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

func TestSidebarArrowTraversalAndEnter(t *testing.T) {
	var fired [3]int
	props := sidebar.Props{
		Items: []sidebar.Item{
			{Icon: testIcon(), Title: itemTitles[0], OnClick: func(_ layout.Context) { fired[0]++ }},
			{Icon: testIcon(), Title: itemTitles[1], OnClick: func(_ layout.Context) { fired[1]++ }},
			{Icon: testIcon(), Title: itemTitles[2], OnClick: func(_ layout.Context) { fired[2]++ }},
		},
		Collapsed: rx.Of(false),
		Shaper:    defaultShaper(t),
	}
	w := liveWidget(t, sidebar.Sidebar(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, expandedSize)
	driveFrame(w, ops, r, expandedSize)

	// The toggle and the items take different heights, so the point is derived
	// and not written down.
	hit := f32.Pt(96, float32(itemMid(0)))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
		pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired != [3]int{1, 0, 0} {
		t.Fatalf("after click on item 0, fired=%v; want [1 0 0]", fired)
	}

	r.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	driveFrame(w, ops, r, expandedSize)
	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired != [3]int{1, 1, 0} {
		t.Fatalf("after Down+Enter, fired=%v; want [1 1 0]", fired)
	}

	r.Queue(key.Event{Name: key.NameUpArrow, State: key.Press})
	driveFrame(w, ops, r, expandedSize)
	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired != [3]int{2, 1, 0} {
		t.Fatalf("after Up+Enter, fired=%v; want [2 1 0]", fired)
	}
}

// Twenty items in a 256 px rail: the last item has never been laid out, so
// it has no clip area and no focus tag for Tab to find.
func TestSidebarKeyboardReachesAnItemNeverLaidOut(t *testing.T) {
	const n = 20
	toggleH, rowH := int(tokens.Comfortable.ControlHeight), int(sidebar.RowHeight)
	if top := toggleH + rowH*(n-1); top <= frameH {
		t.Fatalf("item %d starts at y=%d, inside the %d px frame; this test needs it to be unlaid-out",
			n-1, top, frameH)
	}

	fired := make([]int, n)
	items := make([]sidebar.Item, n)
	for i := range items {
		i := i
		items[i] = sidebar.Item{Icon: indexIcon(i), Title: itemTitles[i], OnClick: func(_ layout.Context) { fired[i]++ }}
	}
	props := sidebar.Props{Items: items, Collapsed: rx.Of(false), Shaper: defaultShaper(t)}
	w := liveWidget(t, sidebar.Sidebar(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, expandedSize)
	driveFrame(w, ops, r, expandedSize)

	hit := f32.Pt(96, float32(itemMid(0)))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
		pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired[0] != 1 {
		t.Fatalf("click on item 0 fired %d time(s), want 1", fired[0])
	}

	before := golden.Capture(t, expandedSize, w)

	r.Queue(key.Event{Name: key.NameEnd, State: key.Press})
	driveFrame(w, ops, r, expandedSize)
	after := golden.Capture(t, expandedSize, w)
	if before != nil && after != nil {
		if d := golden.PixelDiff(before, after); d == 0 {
			t.Error("End changed nothing on screen: the selection did not move or the list did not follow it")
		}
	}

	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired[n-1] != 1 {
		t.Fatalf("after End+Enter, item %d fired %d time(s), want 1; fired=%v", n-1, fired[n-1], fired)
	}

	r.Queue(key.Event{Name: key.NameHome, State: key.Press})
	driveFrame(w, ops, r, expandedSize)
	r.Queue(
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	driveFrame(w, ops, r, expandedSize)
	if fired[0] != 2 {
		t.Fatalf("after Home+Enter, item 0 fired %d time(s), want 2; fired=%v", fired[0], fired)
	}
}

func TestSidebarActiveSeedsTheSelection(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}

	props := sidebar.Props{Items: navItems(3, 1), Collapsed: rx.Of(false), Shaper: shaper}
	w := liveWidget(t, sidebar.Sidebar(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, expandedSize)
	driveFrame(w, ops, r, expandedSize)

	live := golden.Capture(t, expandedSize, scene(w, bg))
	static := sidebar.Render(shaper, sidebar.Props{Items: navItems(3, 1), Shaper: shaper},
		false, tokens.PlatformLight, tokens.Spacing, tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
	want := golden.Capture(t, expandedSize, scene(static, bg))
	if live != nil && want != nil {
		if d := golden.PixelDiff(live, want); d != 0 {
			t.Errorf("live rail seeded from Active differs from the static render by %d pixel(s); want 0", d)
		}
	}

	// The rail is a single keyboard stop, so one FocusForward reaches it.
	r.MoveFocus(key.FocusForward)
	driveFrame(w, ops, r, expandedSize)

	r.Queue(key.Event{Name: key.NameHome, State: key.Press})
	driveFrame(w, ops, r, expandedSize)
	moved := golden.Capture(t, expandedSize, scene(w, bg))
	if live != nil && moved != nil {
		if d := golden.PixelDiff(live, moved); d == 0 {
			t.Error("Home left the highlight on the Active item; the selection is not driving it")
		}
	}
}

func TestSidebarToggleDispatchesOnToggleCollapse(t *testing.T) {
	var toggleCount int
	props := sidebar.Props{
		Items: []sidebar.Item{
			{Icon: testIcon(), Title: itemTitles[0], OnClick: func(_ layout.Context) {}},
		},
		Collapsed:        rx.Of(false),
		OnToggleCollapse: func(_ layout.Context) { toggleCount++ },
		Shaper:           defaultShaper(t),
	}
	w := liveWidget(t, sidebar.Sidebar(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	// Two warm-up frames, so the router has stable hit-test data for the
	// toggle's clip area before pointer events are queued.
	driveFrame(w, ops, r, expandedSize)
	driveFrame(w, ops, r, expandedSize)

	hit := f32.Pt(96, float32(int(tokens.Comfortable.ControlHeight)/2))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
		pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
	)
	driveFrame(w, ops, r, expandedSize)

	if toggleCount != 1 {
		t.Fatalf("OnToggleCollapse fired %d time(s), want 1", toggleCount)
	}
}

// Sharp corners keep the goldens deterministic.
func densityTheme(d tokens.Density) theme.Theme {
	th := theme.Default()
	th.Density = rx.Of(d)
	th.Radius = rx.Of(tokens.RadiusScale{})
	return th
}

// The static Render path is fixed at tokens.Comfortable, so this golden goes
// through the live pipeline.
func TestSidebarCompactGolden(t *testing.T) {
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	props := sidebar.Props{Items: navItems(3, 1), Collapsed: rx.Of(false), Shaper: defaultShaper(t)}
	w := liveWidget(t, sidebar.Sidebar(rx.Of(densityTheme(tokens.Compact)), props))
	golden.Render(t, "light-compact-expanded", expandedSize, scene(w, lightBG))
}

// The colour follows the index, so a scrolled-to-bottom viewport cannot be
// mistaken for the top.
func indexIcon(i int) icons.Painter {
	c := color.NRGBA{R: uint8(20 * i), G: 0x80, B: 0xf6, A: 0xff}
	return func(gtx layout.Context, box int, _ color.NRGBA) {
		defer op.Offset(image.Pt((box-16)/2, (box-16)/2)).Push(gtx.Ops).Pop()
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: image.Pt(16, 16)}.Op())
	}
}

// The pixel diff against the unscrolled frame guards the scroll itself: if
// the wheel event stopped moving the list, the golden would silently pin the
// top view.
func TestSidebarOverflowGolden(t *testing.T) {
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	// Enough rows to overrun the frame at BOTH densities: the sidebar's row
	// is 32 dp whatever the density, and the rail is 256 px less the
	// toggle, whose height is the density's control height.
	const n = 16

	cases := []struct {
		name      string
		collapsed bool
		density   tokens.Density
		size      image.Point
	}{
		{"light-overflow-expanded-comfortable", false, tokens.Comfortable, expandedSize},
		{"light-overflow-collapsed-comfortable", true, tokens.Comfortable, collapsedSize},
		{"light-overflow-expanded-compact", false, tokens.Compact, expandedSize},
		{"light-overflow-collapsed-compact", true, tokens.Compact, collapsedSize},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]sidebar.Item, n)
			for i := range items {
				items[i] = sidebar.Item{Icon: indexIcon(i), Title: itemTitles[i], OnClick: func(_ layout.Context) {}}
			}
			items[n-1].Active = true
			props := sidebar.Props{
				Items:     items,
				Collapsed: rx.Of(tc.collapsed),
				Shaper:    defaultShaper(t),
			}
			w := liveWidget(t, sidebar.Sidebar(rx.Of(densityTheme(tc.density)), props))

			r := new(gioinput.Router)
			ops := new(op.Ops)
			driveFrame(w, ops, r, tc.size)
			driveFrame(w, ops, r, tc.size)
			before := golden.Capture(t, tc.size, scene(w, lightBG))

			// One wheel event larger than the total overflow; the list clamps at the
			// end. The frame that absorbs the scroll still draws from the old first
			// index; the settled frame follows.
			r.Queue(pointer.Event{
				Kind:     pointer.Scroll,
				Position: f32.Pt(24, 128),
				Scroll:   f32.Pt(0, 600),
				Source:   pointer.Mouse,
			})
			driveFrame(w, ops, r, tc.size)
			driveFrame(w, ops, r, tc.size)

			after := golden.Capture(t, tc.size, scene(w, lightBG))
			if before != nil && after != nil {
				if d := golden.PixelDiff(before, after); d == 0 {
					t.Fatalf("scroll event moved nothing: overflowing list did not scroll")
				}
			}
			golden.Render(t, tc.name, tc.size, scene(w, lightBG))
		})
	}
}

// The result is in pixels at PxPerDp 1, in a Comfortable rail.
func itemMid(i int) int {
	toggleH, rowH := int(tokens.Comfortable.ControlHeight), int(sidebar.RowHeight)
	return toggleH + i*rowH + rowH/2
}

// One row has neither symbol nor count, to show that the columns do not
// move.
func sectionItems() []sidebar.Item {
	return []sidebar.Item{
		{Icon: testIcon(), Title: "Everything", Count: "128", Active: true, OnClick: func(_ layout.Context) {}},
		{Icon: testIcon(), Title: "Recently Deleted", Count: "2", OnClick: func(_ layout.Context) {}},
		{Icon: testIcon(), Title: "Tokens", Count: "46", Section: "My Folders", OnClick: func(_ layout.Context) {}},
		{Icon: testIcon(), Title: "Colour", Count: "16", OnClick: func(_ layout.Context) {}},
		{Title: "Type", OnClick: func(_ layout.Context) {}},
	}
}

func TestSidebarSectionGolden(t *testing.T) {
	shaper := defaultShaper(t)
	cases := []struct {
		name   string
		colors tokens.PlatformColors
		bg     color.NRGBA
	}{
		{"light-sections", tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255}},
		{"dark-sections", tokens.PlatformDark, color.NRGBA{R: 20, G: 20, B: 20, A: 255}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := sidebar.Props{Items: sectionItems(), Shaper: shaper}
			w := sidebar.Render(shaper, props, false, tc.colors, tokens.Spacing,
				tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
			golden.Render(t, tc.name, expandedSize, scene(w, tc.bg))
		})
	}
}

// The symbol is a flat blue square, so its columns are told from the text
// by colour.
//
// The test holds the count's advance edge and not the last covered column
// of the drawn digits: the widened face's outline grows with the stem weight,
// so its pixels can run a fraction of a pixel past the column.
func TestSidebarRowStandsInTheMeasuredColumns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		style tokens.TextStyle
	}{
		{"system font", tokens.DefaultTypography.SystemFont},
		{"title 2", tokens.DefaultTypography.Title2},
	} {
		t.Run(tc.name, func(t *testing.T) { rowStandsInTheMeasuredColumns(t, tc.style) })
	}
}

func rowStandsInTheMeasuredColumns(t *testing.T, style tokens.TextStyle) {
	shaper := defaultShaper(t)
	props := sidebar.Props{
		Items:  []sidebar.Item{{Icon: testIcon(), Title: "Tokens", Count: "46", OnClick: func(_ layout.Context) {}}},
		Shaper: shaper,
	}
	w := sidebar.Render(shaper, props, false, tokens.PlatformLight, tokens.Spacing,
		style, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
	img := golden.Capture(t, expandedSize, w)
	if img == nil {
		t.Skip("no capture backend")
	}
	top := int(tokens.Comfortable.ControlHeight)
	bottom := top + int(sidebar.RowHeight) - 1
	var symMin, symMax = expandedW, -1
	for y := top; y <= bottom; y++ {
		for x := 0; x < expandedW; x++ {
			if c := img.RGBAAt(x, y); c.B > c.R+0x40 && c.G > c.R {
				symMin, symMax = min(symMin, x), max(symMax, x)
			}
		}
	}
	fill := color.RGBA(tokens.PlatformLight.SidebarMaterial)
	titleFrom := int(sidebar.SymbolInset + sidebar.SymbolBox)
	textMin, titleOK := golden.FirstTextColumn(img, fill, titleFrom, expandedW/2, top, bottom)
	countX, countOK := countOrigin(t, shaper, img, "46", style, top, bottom)
	if symMax < 0 || !titleOK || !countOK {
		t.Fatalf("nothing drawn: symbol %d–%d, title %v, count %v", symMin, symMax, titleOK, countOK)
	}
	// The 16 px test symbol is centred in the 24 dp square.
	wantSym := int(sidebar.SymbolInset) + (int(sidebar.SymbolBox)-16)/2
	if symMin != wantSym {
		t.Errorf("the symbol starts at x=%d, want %d — SymbolInset %v and a 16 px mark centred in SymbolBox %v",
			symMin, wantSym, sidebar.SymbolInset, sidebar.SymbolBox)
	}
	if textMin < int(sidebar.TitleInset) {
		t.Errorf("the title starts at x=%d, before TitleInset %v", textMin, sidebar.TitleInset)
	}
	if textMin > int(sidebar.TitleInset)+2 {
		t.Errorf("the title starts at x=%d, want TitleInset %v or the glyph's own bearing past it", textMin, sidebar.TitleInset)
	}
	// The count stands at a whole column, so the edge cannot come nearer than
	// half a column at every size. The platform's own counts end in two adjacent
	// columns, x 266 or 267.
	inset := sidebar.CountAdvanceInset(style.Size)
	target := float64(expandedW) - float64(inset)
	edge := float64(countX) + countAdvance(shaper, "46", style)
	if math.Abs(edge-target) > 0.5 {
		t.Errorf("the count's advance edge is x=%.3f, want %.3f within half a column — CountAdvanceInset %v in from the rail's %d",
			edge, target, inset, expandedW)
	}
}

func countFill() color.NRGBA { return tokens.PlatformLight.SidebarMaterial }

func countForeground() color.NRGBA {
	return vgcolor.Flatten(sidebar.CountForeground(tokens.PlatformLight, false, false), countFill())
}

// It reports false when no shift or more than one shift matches.
func countOrigin(t *testing.T, shaper *text.Shaper, img *image.RGBA, txt string, style tokens.TextStyle, top, bottom int) (int, bool) {
	t.Helper()
	size := image.Pt(expandedW/2, int(sidebar.RowHeight))
	alone := golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, countFill(), clip.Rect{Max: size}.Op())
		gtx = typeset.WithFill(gtx, countFill())
		gtx.Constraints.Min = image.Point{}
		return typeset.Text(gtx, shaper, txt, style, countForeground(), 1)
	})
	if alone == nil {
		return 0, false
	}
	bg := color.RGBA(countFill())
	box := image.Rectangle{Min: size}
	for y := range size.Y {
		for x := range size.X {
			if alone.RGBAAt(x, y) != bg {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if box.Empty() {
		return 0, false
	}
	found, n := 0, 0
	for dy := top - box.Min.Y; dy+box.Max.Y <= bottom+1; dy++ {
		for dx := expandedW / 2; dx+box.Max.X <= expandedW; dx++ {
			match := true
			for y := box.Min.Y; y < box.Max.Y && match; y++ {
				for x := box.Min.X; x < box.Max.X; x++ {
					if img.RGBAAt(x+dx, y+dy) != alone.RGBAAt(x, y) {
						match = false
						break
					}
				}
			}
			if match {
				found, n = dx, n+1
			}
		}
	}
	return found, n == 1
}

// The advance is in px, in the font the light rail draws an unselected row's
// count in.
func countAdvance(shaper *text.Shaper, txt string, style tokens.TextStyle) float64 {
	gtx := typeset.WithFill(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, countFill())
	shaper.LayoutString(text.Parameters{
		Font:     typeset.FontOn(gtx, style, font.Normal, countForeground()),
		PxPerEm:  fixed.I(int(style.Size)),
		MaxLines: 1,
		MaxWidth: 1 << 20,
	}, txt)
	var end fixed.Int26_6
	for {
		g, ok := shaper.NextGlyph()
		if !ok {
			break
		}
		end = max(end, g.X+g.Advance)
	}
	return float64(end) / 64
}

func TestCountBearingIsRobotoAsShipped(t *testing.T) {
	shaper := defaultShaper(t)
	for _, style := range []tokens.TextStyle{tokens.DefaultTypography.SystemFont, tokens.DefaultTypography.Title2} {
		shaper.LayoutString(text.Parameters{
			Font:     typeset.Font(style, font.Normal),
			PxPerEm:  fixed.I(int(style.Size)),
			MaxLines: 1,
			MaxWidth: 1 << 20,
		}, "2")
		g, ok := shaper.NextGlyph()
		if !ok {
			t.Fatal("the shaper laid out no glyph for \"2\"")
		}
		for {
			if _, more := shaper.NextGlyph(); !more {
				break
			}
		}
		bearing := float64(g.Advance-g.Bounds.Max.X) / 64
		if want := float64(style.Size) * sidebar.CountBearing; math.Abs(bearing-want) > 1.0/64 {
			t.Errorf("at %v pt the shipped \"2\" leaves %.3f px after its drawing, want %.3f — CountBearing at that size", style.Size, bearing, want)
		}
		if got, want := float64(sidebar.CountInset-sidebar.CountAdvanceInset(style.Size)), float64(style.Size)*sidebar.CountBearing; math.Abs(got-want) > 1e-4 {
			t.Errorf("CountAdvanceInset(%v) stands %.4f in from CountInset, want %.4f", style.Size, got, want)
		}
	}
}

func TestSidebarSectionIsPartedByAirAlone(t *testing.T) {
	shaper := defaultShaper(t)
	props := sidebar.Props{Items: sectionItems(), Shaper: shaper}
	w := sidebar.Render(shaper, props, false, tokens.PlatformLight, tokens.Spacing,
		tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
	img := golden.Capture(t, expandedSize, w)
	if img == nil {
		t.Skip("no capture backend")
	}
	m := tokens.PlatformLight.SidebarMaterial
	fill := color.RGBA{R: m.R, G: m.G, B: m.B, A: m.A}
	// Two rows stand above the heading, under the toggle.
	blockTop := int(tokens.Comfortable.ControlHeight) + 2*int(sidebar.RowHeight)
	blockBottom := blockTop + int(sidebar.SectionHeight)
	for y := blockTop; y < blockBottom; y++ {
		same := 0
		for x := 1; x < expandedW-1; x++ {
			if img.RGBAAt(x, y) == fill {
				same++
			}
		}
		if same < expandedW-2-60 {
			t.Errorf("row y=%d of the heading's block holds %d columns of the rail's own fill; a run that wide is a line, and the platform draws none", y, same)
		}
	}
}

// The mark is the icon set's folder, the mark the reference capture
// measures, so the test reads a drawn vector and not a test shape.
func TestSidebarSymbolIsDrawnInTheMeasuredColour(t *testing.T) {
	shaper := defaultShaper(t)
	cases := []struct {
		name   string
		colors tokens.PlatformColors
		bg     color.NRGBA
		want   color.NRGBA
	}{
		{"light", tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255}, tokens.PlatformLight.SidebarSymbol},
		{"dark", tokens.PlatformDark, color.NRGBA{R: 20, G: 20, B: 20, A: 255}, tokens.PlatformDark.SidebarSymbol},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := sidebar.Props{
				Items: []sidebar.Item{
					{Icon: icons.Mark(icons.Folder), Title: "Notes"},
					{Icon: icons.Mark(icons.Folder), Title: "Archive", Active: true},
				},
				Shaper: shaper,
			}
			w := sidebar.Render(shaper, props, false, tc.colors, tokens.Spacing,
				tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
			img := golden.Capture(t, expandedSize, scene(w, tc.bg))
			if img == nil {
				t.Skip("no capture backend")
			}
			top := int(tokens.Comfortable.ControlHeight)
			plain := extremeInSymbolBox(img, top, tc.colors.SidebarMaterial)
			// A static render holds no focus, so the pill it draws is the
			// grey one and the symbol on it is drawn in that pill's foreground.
			onPill := extremeInSymbolBox(img, top+int(sidebar.RowHeight), sidebar.SelectionFill(tc.colors, true))
			if plain != tc.want {
				t.Errorf("the symbol reads %v, want the measured %v", plain, tc.want)
			}
			if want := sidebar.SelectionLabel(tc.colors, true); onPill != want {
				t.Errorf("the symbol on the pill reads %v, want the pill's own foreground %v", onPill, want)
			}
		})
	}
}

// A vector mark takes no stem darkening and reaches full coverage inside its
// stems, so the pixel furthest from fill is the mark's own plateau.
func extremeInSymbolBox(img *image.RGBA, top int, fill color.NRGBA) color.NRGBA {
	x0, x1 := int(sidebar.SymbolInset), int(sidebar.SymbolInset)+int(sidebar.SymbolBox)
	base := int(fill.R) + int(fill.G) + int(fill.B)
	best, bestD := color.NRGBA{}, -1
	for y := top; y < top+int(sidebar.RowHeight); y++ {
		for x := x0; x < x1; x++ {
			p := img.RGBAAt(x, y)
			if d := abs(int(p.R) + int(p.G) + int(p.B) - base); d > bestD {
				best, bestD = color.NRGBA{R: p.R, G: p.G, B: p.B, A: p.A}, d
			}
		}
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// The platform's sidebar is an inset pane whose rim and shadow, drawn by
// patterns/pane, are the boundary. A hairline down the rail's trailing edge
// would be a second boundary inside the first.
func TestSidebarDrawsNoTrailingLine(t *testing.T) {
	shaper := defaultShaper(t)
	props := sidebar.Props{Items: navItems(3, 1), Shaper: shaper}
	w := sidebar.Render(shaper, props, false, tokens.PlatformLight, tokens.Spacing,
		tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
	img := golden.Capture(t, expandedSize, w)
	if img == nil {
		t.Skip("no capture backend")
	}
	m := tokens.PlatformLight.SidebarMaterial
	fill := color.RGBA{R: m.R, G: m.G, B: m.B, A: m.A}
	for y := 0; y < frameH; y++ {
		if got := img.RGBAAt(expandedW-1, y); got != fill {
			t.Fatalf("the rail's last column at y=%d is %v, want the rail's own fill %v: nothing is drawn down the trailing edge", y, got, fill)
		}
	}
}

func TestTheRailDrawsThePlatformsTwoPills(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}
	for _, tc := range []struct {
		name   string
		colors tokens.PlatformColors
	}{
		{"light", tokens.PlatformLight},
		{"dark", tokens.PlatformDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The icon set's folder is the mark the reference capture measures, so what
			// is read on the pill is a drawn vector and not a test shape.
			props := sidebar.Props{
				Items: []sidebar.Item{
					{Icon: icons.Mark(icons.Folder), Title: itemTitles[0], Active: true, OnClick: func(layout.Context) {}},
					{Icon: icons.Mark(icons.Folder), Title: itemTitles[1], OnClick: func(layout.Context) {}},
				},
				Collapsed: rx.Of(false),
				Shaper:    shaper,
			}
			th := theme.Theme{
				Platform:   rx.Of(tc.colors),
				Spacing:    rx.Of(tokens.Spacing),
				Typography: rx.Of(tokens.DefaultTypography),
				Density:    rx.Of(tokens.Comfortable),
			}
			w := liveWidget(t, sidebar.Sidebar(rx.Of(th), props))
			r := new(gioinput.Router)
			ops := new(op.Ops)
			capture := func(t *testing.T) *image.RGBA {
				t.Helper()
				driveFrame(w, ops, r, expandedSize)
				return golden.Capture(t, expandedSize, scene(func(gtx layout.Context) layout.Dimensions {
					gtx.Source = r.Source()
					return w(gtx)
				}, bg))
			}

			// Nothing has handed the rail the keyboard, so it draws the
			// grey pill.
			bare := capture(t)
			if bare == nil {
				return // headless unavailable; Capture called t.Skip
			}
			// A click on the active row hands the list the keys, which is
			// what makes the pill the emphasized one.
			hit := f32.Pt(96, float32(itemMid(0)))
			r.Queue(
				pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
				pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
			)
			driveFrame(w, ops, r, expandedSize)
			held := capture(t)

			// Read well inside the pill and clear of the symbol and the title: the
			// row's trailing half holds no count in these items.
			x := expandedW - int(sidebar.SelectionInset) - 4
			y := itemMid(0)
			for _, c := range []struct {
				what string
				img  *image.RGBA
				want color.NRGBA
			}{
				{"while the rail does not hold the keyboard", bare, sidebar.SelectionFill(tc.colors, true)},
				{"while it does", held, sidebar.SelectionFill(tc.colors, false)},
			} {
				if got := c.img.RGBAAt(x, y); !sameColour(got, c.want) {
					t.Errorf("the pill %s reads %v at (%d, %d), want the measured %v", c.what, got, x, y, c.want)
				}
			}
			// A rail shows the keyboard in the pill's colour and draws no ring, so the
			// list's own edges must read the same in both frames. A ring would land on
			// the viewport's outermost columns and rows, which is where these four
			// points stand.
			listTop := int(tokens.Comfortable.ControlHeight)
			plainY := listTop + int(sidebar.RowHeight) + int(sidebar.RowHeight)/2
			for _, at := range []image.Point{
				{X: 0, Y: plainY},
				{X: expandedW - 1, Y: plainY},
				{X: 0, Y: listTop},
				{X: expandedW / 2, Y: frameH - 1},
			} {
				if bare.RGBAAt(at.X, at.Y) != held.RGBAAt(at.X, at.Y) {
					t.Errorf("the rail's edge at %v reads %v while it holds the keyboard and %v while it does not: a rail draws no ring",
						at, held.RGBAAt(at.X, at.Y), bare.RGBAAt(at.X, at.Y))
				}
			}

			// The pixel of the title's run that stands furthest from the fill under it
			// is the glyph's plateau.
			for _, c := range []struct {
				what string
				img  *image.RGBA
				fill color.NRGBA
				want color.NRGBA
			}{
				{"while the rail does not hold the keyboard", bare, sidebar.SelectionFill(tc.colors, true), sidebar.SelectionLabel(tc.colors, true)},
				{"while it does", held, sidebar.SelectionFill(tc.colors, false), sidebar.SelectionLabel(tc.colors, false)},
			} {
				got := extremeInSymbolBox(c.img, int(tokens.Comfortable.ControlHeight), c.fill)
				if !sameColour(color.RGBA{R: got.R, G: got.G, B: got.B, A: got.A}, c.want) {
					t.Errorf("the symbol on the pill %s reads %v, want the pill's own foreground %v", c.what, got, c.want)
				}
			}
		})
	}
}

// sameColour allows the rasterizer's rounding on an opaque pixel: the claim
// is which colour the pill carries, not which byte a blend landed on.
func sameColour(got color.RGBA, want color.NRGBA) bool {
	const slack = 2
	off := func(a, b uint8) bool {
		if a > b {
			return a-b > slack
		}
		return b-a > slack
	}
	return !off(got.R, want.R) && !off(got.G, want.G) && !off(got.B, want.B) && got.A == want.A
}

// The extent is read off the pixels, because the platform's column is
// measured against a drawn pixel and not a layout box. One column of slack
// is the set's own: the figure covers a third of its box, which at a 20 dp
// box is 6.67 dp of clear space at each end, and an inset in whole dp cannot
// land that on a whole column.
func TestSectionDisclosureStandsInTheRailsTrailingColumn(t *testing.T) {
	m := tokens.PlatformLight.SidebarMaterial
	fill := color.NRGBA{R: m.R, G: m.G, B: m.B, A: m.A}
	fg := sidebar.DisclosureForeground(tokens.PlatformLight)
	blockH := int(sidebar.SectionHeight)
	size := image.Pt(expandedW, blockH)

	draw := func(open bool) *image.RGBA {
		return golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
			return sidebar.PaintDisclosure(gtx, open, size, fg)
		})
	}
	extent := func(img *image.RGBA) (x0, x1, y0, y1 int) {
		x0, y0 = size.X, blockH
		x1, y1 = -1, -1
		for y := range blockH {
			for x := range size.X {
				c := img.RGBAAt(x, y)
				if int(c.R)+int(c.G)+int(c.B) < 3*int(fill.R)-0x18 {
					x0, x1 = min(x0, x), max(x1, x)
					y0, y1 = min(y0, y), max(y1, y)
				}
			}
		}
		return
	}

	closed := draw(false)
	if closed == nil {
		t.Skip("no capture backend")
	}
	cx0, cx1, cy0, cy1 := extent(closed)
	if cx1 < 0 {
		t.Fatal("the closed disclosure drew nothing")
	}
	if want := size.X - int(sidebar.CountInset) - 1; abs(cx1-want) > 1 {
		t.Errorf("the closed mark's last covered column is x=%d, want %d — CountInset %v in from the rail's %d, the column the counts below it are drawn to",
			cx1, want, sidebar.CountInset, size.X)
	}
	// The heading's own line, not the block's: the heading's cap band centres on
	// the middle of SectionCapTop and SectionBaseline, and the mark centres
	// there too.
	line := (int(sidebar.SectionCapTop) + int(sidebar.SectionBaseline)) / 2
	if mid := (cy0 + cy1 + 1) / 2; abs(mid-line) > 1 {
		t.Errorf("the closed mark centres on row %d, want the heading's own line %d (SectionCapTop %v, SectionBaseline %v)",
			mid, line, sidebar.SectionCapTop, sidebar.SectionBaseline)
	}

	open := draw(true)
	ox0, ox1, oy0, oy1 := extent(open)
	if ox1 < 0 {
		t.Fatal("the open disclosure drew nothing")
	}
	// One drawing turned a quarter, not two drawings: the closed mark is
	// taller than it is wide and the open one wider than it is tall, by the
	// same two extents swapped.
	cw, ch := cx1-cx0+1, cy1-cy0+1
	ow, oh := ox1-ox0+1, oy1-oy0+1
	if ch <= cw {
		t.Errorf("the closed mark measures %dx%d; it does not point along the row", cw, ch)
	}
	if ow <= oh {
		t.Errorf("the open mark measures %dx%d; it is not the closed one turned a quarter", ow, oh)
	}
	if abs(ow-ch) > 1 || abs(oh-cw) > 1 {
		t.Errorf("the open mark measures %dx%d against the closed one's %dx%d; the turn is not about the square's own centre",
			ow, oh, cw, ch)
	}
}

func TestSectionDisclosureDrawsTheSetsChevrons(t *testing.T) {
	m := tokens.PlatformLight.SidebarMaterial
	fill := color.NRGBA{R: m.R, G: m.G, B: m.B, A: m.A}
	fg := sidebar.DisclosureForeground(tokens.PlatformLight)
	size := image.Pt(expandedW, int(sidebar.SectionHeight))

	control := func(open bool) *image.RGBA {
		return golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
			return sidebar.PaintDisclosure(gtx, open, size, fg)
		})
	}
	set := func(name icons.Name) *image.RGBA {
		return golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
			box := gtx.Dp(sidebar.DisclosureBox)
			x := size.X - gtx.Dp(sidebar.DisclosureInset) - box
			y := (gtx.Dp(sidebar.SectionCapTop)+gtx.Dp(sidebar.SectionBaseline))/2 - box/2
			defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
			icons.Mark(name)(gtx, box, fg)
			return layout.Dimensions{Size: size}
		})
	}
	for _, tc := range []struct {
		open bool
		name icons.Name
	}{{false, icons.ChevronRight}, {true, icons.ChevronDown}} {
		got := control(tc.open)
		if got == nil {
			t.Skip("no capture backend")
		}
		want := set(tc.name)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("a section with open=%v does not draw the set's %s", tc.open, tc.name)
		}
	}
}

func TestSidebarSectionIsTheSmallSectionHeadingRole(t *testing.T) {
	typ := tokens.DefaultTypography
	if got := sidebar.SectionStyle(typ); got != typ.SmallSectionHeading {
		t.Errorf("SectionStyle = %+v, want the Small section heading role %+v", got, typ.SmallSectionHeading)
	}
}
