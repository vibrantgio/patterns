package table_test

import (
	"context"
	"image"
	"image/color"
	"strconv"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/patterns/table"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// The body fits far fewer rows than the smallest dataset, so the visible-row
// bound stays well below it.
const (
	viewW = 480
	viewH = 360
)

// The faces are pinned and system fonts are off, so the stored images are
// the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

func liveWidget(t *testing.T, obs rx.Observable[layout.Widget]) layout.Widget {
	t.Helper()
	var w layout.Widget
	if err := obs.Subscribe(context.Background(), func(next layout.Widget, _ error, done bool) {
		if !done && next != nil {
			w = next
		}
	}).Wait(); err != nil {
		t.Fatalf("Table subscribe: %v", err)
	}
	if w == nil {
		t.Fatal("Table did not emit an initial layout.Widget")
	}
	return w
}

func driveFrame(w layout.Widget, ops *op.Ops, r *gioinput.Router, size image.Point) {
	ops.Reset()
	gtx := layout.Context{
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Ops:         ops,
		Source:      r.Source(),
	}
	w(gtx)
	r.Frame(ops)
}

// A bound well under 50 for 10 000 rows: a count near N would mean the table
// iterates rows itself.
func TestRowFnCalledOnlyForVisibleItems(t *testing.T) {
	shaper := defaultShaper(t)
	const n = 10000
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}

	var calls int
	cols := []table.Column[int]{
		{
			Header: "ID",
			Cell: func(item int) layout.Widget {
				calls++
				return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, strconv.Itoa(item))
			},
		},
	}

	w := table.Render(shaper, cols, items, table.Sort{Column: -1},
		tokens.PlatformLight, tokens.Spacing, tokens.DefaultTypography.SystemFont, tokens.Comfortable, nil)
	var ops op.Ops
	gtx := layout.Context{
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(viewW, viewH)),
		Ops:         &ops,
	}
	w(gtx)

	const maxVisible = 50
	if calls > maxVisible {
		t.Errorf("Cell called %d times for N=%d (body %dpx); want ≤ %d (O(visible))",
			calls, n, viewH, maxVisible)
	}
	if calls == 0 {
		t.Error("Cell never called; table should render at least one row")
	}
}

// At PxPerDp 1 and viewW 480 the columns are ID 80, Name 280 and Value 120
// wide. The click's y is derived from Density.RowHeight and not written
// down.
func TestHeaderClickFiresOnSort(t *testing.T) {
	shaper := defaultShaper(t)
	var calls []int
	cols := []table.Column[int]{
		{Header: "ID", Width: unit.Dp(80), Sortable: true, Cell: cellAs(shaper)},
		{Header: "Name", Sortable: true, Cell: cellAs(shaper)},
		{Header: "Value", Width: unit.Dp(120), Sortable: false, Cell: cellAs(shaper)},
	}
	props := table.Props[int]{
		Columns: cols,
		Items:   rx.Of([]int{1, 2, 3}),
		Shaper:  shaper,
		OnSort:  func(_ layout.Context, col int) { calls = append(calls, col) },
	}
	w := liveWidget(t, table.Table(rx.Of(theme.Default()), props))

	r := new(gioinput.Router)
	ops := new(op.Ops)
	driveFrame(w, ops, r, image.Pt(viewW, viewH))
	driveFrame(w, ops, r, image.Pt(viewW, viewH))

	clickAt := func(x, y float32) {
		hit := f32.Pt(x, y)
		r.Queue(
			pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Touch},
			pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Touch},
		)
		driveFrame(w, ops, r, image.Pt(viewW, viewH))
	}

	headerMid := tokens.Comfortable.RowHeight / 2
	clickAt(40, headerMid)  // ID header (sortable, col 0)
	clickAt(220, headerMid) // Name header (sortable, col 1)
	clickAt(420, headerMid) // Value header (NOT sortable)

	want := []int{0, 1}
	if !equalInts(calls, want) {
		t.Fatalf("OnSort call sequence:\n got  %v\n want %v", calls, want)
	}
}

// It guards the rx.Of[[]T](nil) fallback in Table.
func TestNilItemsObservableRenders(t *testing.T) {
	shaper := defaultShaper(t)
	cols := []table.Column[int]{{Header: "ID", Cell: cellAs(shaper)}}
	props := table.Props[int]{Columns: cols, Shaper: shaper}
	w := liveWidget(t, table.Table(rx.Of(theme.Default()), props))
	var ops op.Ops
	gtx := layout.Context{
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(viewW, viewH)),
		Ops:         &ops,
	}
	w(gtx)
}

// Sharp corners keep the goldens deterministic.
func densityTheme(d tokens.Density) theme.Theme {
	th := theme.Default()
	th.Density = rx.Of(d)
	th.Radius = rx.Of(tokens.RadiusScale{})
	return th
}

// ASCII only, so no symbol reaches a stored image; the sort chevron is a clip
// path the package draws itself.
var rowNames = []string{"Tokens", "Density", "Elevation", "Motion"}

// The cells go through RenderTextCell, so the goldens exercise the cell's own
// padding and clamping.
func textCell(shaper *text.Shaper, f func(int) string) func(int) layout.Widget {
	return func(item int) layout.Widget {
		return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, f(item))
	}
}

// The static Render path is fixed at tokens.Comfortable, so these goldens go
// through the live pipeline.
func TestTableGolden(t *testing.T) {
	shaper := defaultShaper(t)
	lightBG := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	size := image.Pt(360, 200)

	cols := []table.Column[int]{
		{Header: "ID", Width: unit.Dp(80), Sortable: true, Cell: textCell(shaper, func(i int) string { return strconv.Itoa(i + 1) })},
		{Header: "Name", Sortable: true, Cell: textCell(shaper, func(i int) string { return rowNames[i] })},
		{Header: "Steps", Width: unit.Dp(96), Cell: textCell(shaper, func(i int) string { return strconv.Itoa(4 * (i + 1)) })},
	}

	cases := []struct {
		name    string
		density tokens.Density
	}{
		{"light-comfortable", tokens.Comfortable},
		{"light-compact", tokens.Compact},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := table.Props[int]{
				Columns: cols,
				Items:   rx.Of([]int{0, 1, 2, 3}),
				Sort:    rx.Of(table.Sort{Column: 0, Asc: true}),
				Shaper:  shaper,
			}
			w := liveWidget(t, table.Table(rx.Of(densityTheme(tc.density)), props))
			golden.Render(t, tc.name, size, scene(w, lightBG))
		})
	}
}

func scene(w layout.Widget, bgColor color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

func cellAs(shaper *text.Shaper) func(int) layout.Widget {
	return func(v int) layout.Widget {
		return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, strconv.Itoa(v))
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

// The corner sampled is outside every cell's text, over a sentinel no fill in
// this package resolves to, so a plane that went unpainted is caught as
// surely as one painted wrong.
func TestThePlaneIsTheContentsFill(t *testing.T) {
	shaper := defaultShaper(t)
	sentinel := color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	size := image.Pt(360, 200)
	cols := []table.Column[int]{
		{Header: "ID", Width: unit.Dp(80), Cell: textCell(shaper, func(i int) string { return strconv.Itoa(i + 1) })},
	}
	for _, tc := range []struct {
		name   string
		colors tokens.PlatformColors
		theme  theme.Theme
	}{
		{"light", tokens.PlatformLight, densityTheme(tokens.Comfortable)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			props := table.Props[int]{
				Columns: cols,
				Items:   rx.Of([]int{0, 1, 2, 3}),
				Sort:    rx.Of(table.Sort{Column: -1}),
				Shaper:  shaper,
			}
			w := liveWidget(t, table.Table(rx.Of(tc.theme), props))
			img := golden.Capture(t, size, scene(w, sentinel))
			got := pixelAt(img, size.X-2, size.Y-2)
			if got == sentinel {
				t.Fatalf("bottom-right pixel is the sentinel; the table painted no plane")
			}
			// The last body row may be striped, so either the content's own
			// fill or the alternating one is the right answer here.
			plain := tc.colors.ControlBackground
			striped := vgcolor.Flatten(tc.colors.AlternatingContentBackground, plain)
			if got != plain && got != striped {
				t.Errorf("plane fill = %v, want the content %v or its alternating row %v", got, plain, striped)
			}
		})
	}
}

// The sample is past the column's text, where only a row fill can reach.
// Row 0 is even, so it has no alternating stripe either.
func TestCurrentFillsTheChosenRow(t *testing.T) {
	shaper := defaultShaper(t)
	size := image.Pt(360, 200)
	cols := []table.Column[int]{
		{Header: "ID", Cell: textCell(shaper, func(i int) string { return strconv.Itoa(i + 1) })},
	}
	// Row 0 sits directly under the header band, and both bands are exactly
	// Density.RowHeight; PxPerDp is 1 here.
	rowH := int(tokens.Comfortable.RowHeight)
	rowMid := image.Pt(size.X-8, rowH+rowH/2)

	render := func(current func(int) bool) color.NRGBA {
		props := table.Props[int]{
			Columns: cols,
			Items:   rx.Of([]int{0, 1, 2, 3}),
			Sort:    rx.Of(table.Sort{Column: -1}),
			Shaper:  shaper,
			Current: current,
		}
		w := liveWidget(t, table.Table(rx.Of(densityTheme(tokens.Comfortable)), props))
		img := golden.Capture(t, size, scene(w, color.NRGBA{R: 255, G: 0, B: 255, A: 255}))
		return pixelAt(img, rowMid.X, rowMid.Y)
	}

	surface := tokens.PlatformLight.ControlBackground
	if got := render(nil); got != surface {
		t.Errorf("unmarked table row = %v, want the plane %v; a nil Current must mark nothing", got, surface)
	}
	want := tokens.PlatformLight.SelectedContentBackground
	if got := render(func(i int) bool { return i == 0 }); got != want {
		t.Errorf("current row = %v, want the platform's selection %v", got, want)
	}
	if got := render(func(i int) bool { return i == 1 }); got != surface {
		t.Errorf("row 0 = %v while row 1 is current; the mark followed the wrong item", got)
	}
}

// The sort chevron is drawn at the active column's trailing edge, so its
// place proves that the header's titles stay over their columns. PxPerDp is
// 1 here.
func TestTheBarStandsBesideTheRows(t *testing.T) {
	shaper := defaultShaper(t)
	size := image.Pt(360, 360)
	c := tokens.PlatformLight
	standing := scrollbar.FromTokens(c, c.ControlBackground).Always()
	lane := int(standing.Width())
	rowH := int(tokens.Comfortable.RowHeight)
	cols := []table.Column[int]{
		{Header: "ID", Width: unit.Dp(80), Cell: textCell(shaper, func(i int) string { return strconv.Itoa(i + 1) })},
		{Header: "Name", Cell: textCell(shaper, func(i int) string { return rowNames[i%len(rowNames)] })},
		{Header: "Steps", Width: unit.Dp(96), Sortable: true, Cell: textCell(shaper, func(i int) string { return strconv.Itoa(4 * (i + 1)) })},
	}
	// The chevron's centre is half a chevron and one cell padding inside
	// the end of the last column.
	const cellPad, chevron = 12, 10
	chevronAt := func(colEnd int) image.Point { return image.Pt(colEnd-cellPad-chevron/2, rowH/2) }
	// The header's hairline is the last pixel row of the header.
	hairline := vgcolor.Flatten(c.Separator, c.ControlBackground)
	footY := rowH - 1

	render := func(rows int) *image.RGBA {
		items := make([]int, rows)
		for i := range items {
			items[i] = i
		}
		props := table.Props[int]{
			Columns:   cols,
			Items:     rx.Of(items),
			Sort:      rx.Of(table.Sort{Column: 2, Asc: true}),
			Shaper:    shaper,
			Scrollbar: func(s scrollbar.Style) scrollbar.Style { return s.Always() },
		}
		w := liveWidget(t, table.Table(rx.Of(densityTheme(tokens.Comfortable)), props))
		return golden.Capture(t, size, scene(w, color.NRGBA{R: 255, G: 0, B: 255, A: 255}))
	}

	t.Run("rows overflow", func(t *testing.T) {
		img := render(30)
		// The thumb is at the top of the track, so the foot of the lane
		// shows the track.
		if got, want := pixelAt(img, size.X-lane/2, size.Y-rowH), standing.TrackColor; got != want {
			t.Errorf("lane = %v, want the standing track %v", got, want)
		}
		if p := chevronAt(size.X - lane); pixelAt(img, p.X, p.Y) == c.ControlBackground {
			t.Errorf("no chevron at %v; the header's columns must end where the rows end, short of the lane", p)
		}
		if p := chevronAt(size.X); pixelAt(img, p.X, p.Y) != c.ControlBackground {
			t.Errorf("chevron at %v, over the lane; the header's columns must end where the rows end", p)
		}
		if got := pixelAt(img, size.X-lane-1, footY); got != hairline {
			t.Errorf("header foot short of the lane = %v, want the hairline %v", got, hairline)
		}
		for _, x := range []int{size.X - lane, size.X - lane/2, size.X - 1} {
			if got := pixelAt(img, x, footY); got != c.ControlBackground {
				t.Errorf("header foot at x %d in the lane = %v, want the header's fill %v; the hairline ends at the lane", x, got, c.ControlBackground)
			}
		}
		if got := pixelAt(img, size.X-lane/2, rowH/2); got != c.ControlBackground {
			t.Errorf("header over the lane = %v, want the header's fill %v; the fill spans the lane", got, c.ControlBackground)
		}
	})
	t.Run("rows fit", func(t *testing.T) {
		img := render(4)
		// Row 0 is not striped, so the row runs to the edge in the plane's
		// own fill.
		if got, want := pixelAt(img, size.X-lane/2, rowH+rowH/2), c.ControlBackground; got != want {
			t.Errorf("trailing edge of row 0 = %v, want the plane %v; rows that fit take no lane", got, want)
		}
		if p := chevronAt(size.X); pixelAt(img, p.X, p.Y) == c.ControlBackground {
			t.Errorf("no chevron at %v; rows that fit give the columns the full width", p)
		}
		if p := chevronAt(size.X - lane); pixelAt(img, p.X, p.Y) != c.ControlBackground {
			t.Errorf("chevron at %v, short of a lane that rows that fit do not take", p)
		}
		for _, x := range []int{0, size.X - lane, size.X - 1} {
			if got := pixelAt(img, x, footY); got != hairline {
				t.Errorf("header foot at x %d = %v, want the hairline %v; rows that fit take the hairline to the trailing edge", x, got, hairline)
			}
		}
	})
}

// PxPerDp is 1 here.
func TestRenderDrawsTheBarItIsGiven(t *testing.T) {
	shaper := defaultShaper(t)
	size := image.Pt(360, 360)
	c := tokens.PlatformLight
	standing := scrollbar.FromTokens(c, c.ControlBackground).Always()
	lane := int(standing.Width())
	rowH := int(tokens.Comfortable.RowHeight)
	cols := []table.Column[int]{
		{Header: "ID", Cell: textCell(shaper, func(i int) string { return strconv.Itoa(i + 1) })},
	}
	items := make([]int, 30)
	for i := range items {
		items[i] = i
	}
	render := func(bar func(scrollbar.Style) scrollbar.Style) *image.RGBA {
		w := table.Render(shaper, cols, items, table.Sort{Column: -1},
			c, tokens.Spacing, tokens.DefaultTypography.SystemFont, tokens.Comfortable, bar)
		return golden.Capture(t, size, scene(w, color.NRGBA{R: 255, G: 0, B: 255, A: 255}))
	}
	foot := image.Pt(size.X-lane/2, size.Y-rowH)

	if got, want := pixelAt(render(func(s scrollbar.Style) scrollbar.Style { return s.Always() }), foot.X, foot.Y), standing.TrackColor; got != want {
		t.Errorf("lane at Always = %v, want the standing track %v", got, want)
	}
	if got := pixelAt(render(nil), foot.X, foot.Y); got == standing.TrackColor {
		t.Errorf("lane with a nil bar = %v, want no standing track", got)
	}
}

// Every token in the set is an opaque NRGBA.
func pixelAt(img *image.RGBA, x, y int) color.NRGBA {
	r, g, b, _ := img.At(x, y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}
}
