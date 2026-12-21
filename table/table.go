package table

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Cell is called once per visible row per frame, so the table holds no
// per-row state: a Cell keeps it through components/keyed.Defer in the rx.Defer
// scope that holds the Items observable. A zero Width shares the remainder
// equally with the other zero-width columns.
type Column[T any] struct {
	Header   string
	Cell     func(item T) layout.Widget
	Width    unit.Dp
	Sortable bool
}

// Column is zero-based; -1 is no active sort.
type Sort struct {
	Column int
	Asc    bool
}

type Props[T any] struct {
	Columns []Column[T]

	// Already filtered and sorted: the table renders only what it receives.
	Items rx.Observable[[]T]

	// A nil Sort is a constant Sort{Column: -1}.
	Sort rx.Observable[Sort]

	// May be nil. The table does not sort: the consumer re-emits Sort and a
	// re-sorted Items slice.
	OnSort func(gtx layout.Context, col int)

	// Set it for a window that is not frontmost. The zero value is the
	// frontmost window.
	Unemphasized bool

	// It is called once per visible row per frame; nil marks nothing. The table
	// stores no selection, and body rows take no focus tag. Keyboard traversal
	// over rows is still unbuilt; build it on components/list's
	// LayoutSelectable, which moves an index over every row, not on a focus tag
	// per row, which cannot exist for a row the frame skipped.
	Current func(item T) bool

	// Nil draws the theme's bar, which fades. An application applies the
	// platform's "Show scroll bars" setting here, read through the platform
	// bridge above this library. It is asked once per theme emission, so the bar
	// keeps the colours of the current appearance.
	Scrollbar func(scrollbar.Style) scrollbar.Style

	// Leave it nil in normal use: the table then shapes with the theme's shaper.
	// A shaper is not safe to use from two goroutines; Gio lays every
	// layout.Widget out on the one goroutine that runs the event loop, which is
	// what makes sharing it correct.
	Shaper *text.Shaper
}

// Row and header heights are Density.RowHeight, so the body's extent stays
// deterministic and the components/list viewport can serve constant-time
// look-aheads. Header cells tile the band edge to edge, so their hit area
// stays the cell bounds. cellPadDp is 12 dp, shadcn's px-3 on inputs, and
// does not follow density.
const (
	cellPadDp     = 12
	chevronSizeDp = 10
	hairlineDp    = 1
	minColumnDp   = 64
)

type resolvedTokens struct {
	color        tokens.PlatformColors
	spacing      tokens.SpacingScale
	header       tokens.TextStyle
	density      tokens.Density
	shaper       *text.Shaper // the theme's shaper; nil in the Render path
	unemphasized bool
	bar          scrollbar.Style
}

// spend, when non-nil, receives the theme's bar and returns the one to draw.
func rowsBar(c tokens.PlatformColors, spend func(scrollbar.Style) scrollbar.Style) scrollbar.Style {
	bar := scrollbar.FromTokens(c, c.ControlBackground)
	if spend == nil {
		return bar
	}
	return spend(bar)
}

func Table[T any](th rx.Observable[theme.Theme], props Props[T]) rx.Observable[layout.Widget] {
	items := props.Items
	if items == nil {
		items = rx.Of[[]T](nil)
	}
	sort := props.Sort
	if sort == nil {
		sort = rx.Of(Sort{Column: -1})
	}
	tokensObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest4(t.Platform, t.Spacing, t.Typography, t.Density),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.Typography, tokens.Density]) resolvedTokens {
				typ := n.Third
				return resolvedTokens{
					color:        n.First,
					spacing:      n.Second,
					header:       typ.SystemFont,
					density:      n.Fourth,
					shaper:       typ.Shaper(),
					unemphasized: props.Unemphasized,
					bar:          rowsBar(n.First, props.Scrollbar),
				}
			},
		)
	})
	inputs := rx.CombineLatest3(tokensObs, items, sort)
	return rx.Defer(func() rx.Observable[layout.Widget] {
		state := list.NewState()
		rows := &rowIndex{}
		clicks := make([]widget.Clickable, len(props.Columns))
		return rx.Map(inputs, func(n rx.Tuple3[resolvedTokens, []T, Sort]) layout.Widget {
			tok, items, sk := n.First, n.Second, n.Third
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}
			return func(gtx layout.Context) layout.Dimensions {
				processHeaderClicks(gtx, props.Columns, clicks, props.OnSort)
				return drawTable(gtx, shaper, props.Columns, items, sk, state, rows, clicks, tok, props.Current)
			}
		})
	})
}

// It is for golden-image tests and static demonstrations; production code
// uses Table, which reads the text style and the density off the theme.
// A nil bar draws the bar that fades; a non-nil bar receives the theme's bar
// and returns the one to draw. Pass tokens.DefaultTypography.SystemFont and
// tokens.Comfortable for the default desktop look. A zero header Weight
// falls back to bold.
func Render[T any](
	shaper *text.Shaper,
	columns []Column[T],
	items []T,
	sk Sort,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	header tokens.TextStyle,
	d tokens.Density,
	bar func(scrollbar.Style) scrollbar.Style,
) layout.Widget {
	tok := resolvedTokens{color: colors, spacing: sp, header: header, density: d, bar: rowsBar(colors, bar)}
	state := list.NewState()
	rows := &rowIndex{}
	return func(gtx layout.Context) layout.Dimensions {
		return drawTable(gtx, shaper, columns, items, sk, state, rows, nil, tok, nil)
	}
}

// A column that is not sortable has a nil click in the slice.
func processHeaderClicks[T any](
	gtx layout.Context,
	columns []Column[T],
	clicks []widget.Clickable,
	onSort func(gtx layout.Context, col int),
) {
	for i := range columns {
		if !columns[i].Sortable {
			continue
		}
		if clicks[i].Clicked(gtx) && onSort != nil {
			onSort(gtx, i)
		}
	}
}

// components/list hands its row function the item and not the position,
// and the alternating stripe follows the position. The slice is rebuilt only
// when the row count changes, so the per-frame cost stays O(visible).
type rowIndex struct{ idx []int }

func (r *rowIndex) upTo(n int) []int {
	if len(r.idx) != n {
		r.idx = make([]int, n)
		for i := range r.idx {
			r.idx[i] = i
		}
	}
	return r.idx
}

// The body is laid out before the header, because the header's columns
// follow the width the rows got. The body's ops are recorded and added after
// the header's, so the body still paints over the header.
func drawTable[T any](
	gtx layout.Context,
	shaper *text.Shaper,
	columns []Column[T],
	items []T,
	sk Sort,
	state *list.State,
	rows *rowIndex,
	clicks []widget.Clickable,
	tok resolvedTokens,
	current func(item T) bool,
) layout.Dimensions {
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, tok.color.ControlBackground, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, tok.color.ControlBackground)

	rowH := unit.Dp(tok.density.RowHeight)
	headerH := gtx.Dp(rowH)
	if headerH > size.Y {
		headerH = size.Y
	}

	// Every row is exactly Density.RowHeight, so the bar reads the content's
	// length from that height and not from the rows laid out.
	bodyY := headerH
	bodyH := size.Y - bodyY
	var body op.CallOp
	if bodyH > 0 {
		state.SetHeightOfRow(func(m unit.Metric, _ int) int { return m.Dp(rowH) })
		var rowWidths []int
		rowW := -1
		macro := op.Record(gtx.Ops)
		bStack := op.Offset(image.Pt(0, bodyY)).Push(gtx.Ops)
		bGtx := attachment.AvailableRoomAt(gtx, image.Pt(0, bodyY))
		bGtx.Constraints = layout.Exact(image.Pt(size.X, bodyH))
		list.LayoutScrollbar(bGtx, state, tok.bar, list.AnchorFor(tok.bar), rows.upTo(len(items)), func(rGtx layout.Context, i int) layout.Dimensions {
			// The list lays the rows out short of a lane, and again across
			// the full width when they fit, so the widths follow the row.
			if w := rGtx.Constraints.Max.X; w != rowW {
				rowW, rowWidths = w, columnWidths(rGtx, columns, w)
			}
			item := items[i]
			return drawRow(rGtx, columns, rowWidths, item, tok, current != nil && current(item), i%2 == 1)
		})
		bStack.Pop()
		body = macro.Stop()
	}

	// The header's columns and its hairline end where the rows end, so each
	// title stays over its column.
	lane := 0
	if bodyH > 0 {
		lane = state.Lane()
	}
	widths := columnWidths(gtx, columns, size.X-lane)
	hSize := image.Pt(size.X, headerH)
	hGtx := gtx
	hGtx.Constraints = layout.Exact(hSize)
	drawHeaderRow(hGtx, shaper, columns, widths, size.X-lane, sk, clicks, tok)

	body.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func columnWidths[T any](gtx layout.Context, columns []Column[T], totalW int) []int {
	n := len(columns)
	out := make([]int, n)
	if n == 0 || totalW <= 0 {
		return out
	}
	minW := gtx.Dp(unit.Dp(minColumnDp))
	used := 0
	flexed := 0
	for i := range columns {
		if columns[i].Width > 0 {
			w := gtx.Dp(columns[i].Width)
			if w < minW {
				w = minW
			}
			out[i] = w
			used += w
		} else {
			flexed++
		}
	}
	remaining := totalW - used
	if flexed > 0 {
		if remaining < flexed*minW {
			remaining = flexed * minW
		}
		share := remaining / flexed
		extra := remaining - share*flexed
		for i := range columns {
			if columns[i].Width == 0 {
				w := share
				if extra > 0 {
					w++
					extra--
				}
				out[i] = w
			}
		}
	}
	return out
}

// The header's hairline is its own edge, not a seam. It stops short of a
// standing bar's lane, as Finder's header measures.
func drawHeaderRow[T any](
	gtx layout.Context,
	shaper *text.Shaper,
	columns []Column[T],
	widths []int,
	rowsW int,
	sk Sort,
	clicks []widget.Clickable,
	tok resolvedTokens,
) layout.Dimensions {
	size := gtx.Constraints.Max
	// On this platform a table's header takes no fill of its own: it is the
	// content's fill under the header text, closed by a hairline along its foot.
	paint.FillShape(gtx.Ops, tok.color.ControlBackground, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, tok.color.ControlBackground)

	x := 0
	for i, col := range columns {
		w := widths[i]
		if w <= 0 {
			continue
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cellGtx := attachment.AvailableRoomAt(gtx, image.Pt(x, 0))
		cellGtx.Constraints = layout.Exact(image.Pt(w, size.Y))
		drawHeaderCell(cellGtx, shaper, col, i == sk.Column, sk.Asc, clickFor(clicks, i, col.Sortable), tok)
		st.Pop()
		x += w
	}

	edgeH := gtx.Dp(unit.Dp(hairlineDp))
	if edgeH < 1 {
		edgeH = 1
	}
	edgeRect := image.Rect(0, size.Y-edgeH, rowsW, size.Y)
	paint.FillShape(gtx.Ops, vgcolor.Flatten(tok.color.Separator, tok.color.ControlBackground), clip.Rect(edgeRect).Op())

	return layout.Dimensions{Size: size}
}

func drawHeaderCell[T any](
	gtx layout.Context,
	shaper *text.Shaper,
	col Column[T],
	active bool,
	asc bool,
	click *widget.Clickable,
	tok resolvedTokens,
) layout.Dimensions {
	size := gtx.Constraints.Max
	padH := gtx.Dp(unit.Dp(cellPadDp))

	inner := func(gtx layout.Context) layout.Dimensions {
		titleMaxW := size.X - 2*padH
		if active && col.Sortable {
			titleMaxW -= gtx.Dp(unit.Dp(chevronSizeDp)) + padH/2
		}
		if titleMaxW > 0 {
			titleGtx := gtx
			titleGtx.Constraints.Min = image.Point{}
			titleGtx.Constraints.Max.X = titleMaxW
			titleGtx.Constraints.Max.Y = size.Y

			fg := vgcolor.Flatten(tok.color.HeaderText, tok.color.ControlBackground)
			mTitle := op.Record(gtx.Ops)
			// Bold is the fallback so a hand-built size-only style still
			// draws the header's weight.
			titleDims := typeset.TextWeight(titleGtx, shaper, col.Header, tok.header, fg, 1, font.Bold)
			titleCall := mTitle.Stop()

			offY := (size.Y - titleDims.Size.Y) / 2
			if offY < 0 {
				offY = 0
			}
			st := op.Offset(image.Pt(padH, offY)).Push(gtx.Ops)
			titleCall.Add(gtx.Ops)
			st.Pop()
		}

		if active && col.Sortable {
			chev := gtx.Dp(unit.Dp(chevronSizeDp))
			cx := size.X - padH - chev/2
			cy := size.Y / 2
			drawSortChevron(gtx, cx, cy, chev, vgcolor.Flatten(tok.color.HeaderText, tok.color.ControlBackground), asc)
		}

		return layout.Dimensions{Size: size}
	}

	gtx.Constraints = layout.Exact(size)
	if click == nil {
		return inner(gtx)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(col.Header).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
		pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
		return inner(gtx)
	})
}

// rowH is the density's row height and not the cell's intrinsic size, so
// per-row layout cost stays bounded whatever the cell holds. The platform
// lays its alternating content background under every second row of a list,
// as Finder's list view draws. current fills the row before the cells draw,
// so a Cell's own painting lands on top of it and the grid line still closes
// the row.
func drawRow[T any](
	gtx layout.Context,
	columns []Column[T],
	widths []int,
	item T,
	tok resolvedTokens,
	current bool,
	odd bool,
) layout.Dimensions {
	rowH := gtx.Dp(unit.Dp(tok.density.RowHeight))
	totalW := gtx.Constraints.Max.X
	rowSize := image.Pt(totalW, rowH)

	fill := tok.color.ControlBackground
	if odd {
		fill = vgcolor.Flatten(tok.color.AlternatingContentBackground, tok.color.ControlBackground)
		paint.FillShape(gtx.Ops, fill, clip.Rect{Max: rowSize}.Op())
	}
	if current {
		fill = rowFill(tok)
		paint.FillShape(gtx.Ops, fill, clip.Rect{Max: rowSize}.Op())
	}
	gtx = typeset.WithFill(gtx, fill)

	x := 0
	for i, col := range columns {
		w := widths[i]
		if w <= 0 {
			continue
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cellGtx := attachment.AvailableRoomAt(gtx, image.Pt(x, 0))
		cellGtx.Constraints = layout.Exact(image.Pt(w, rowH))
		if col.Cell != nil {
			cw := col.Cell(item)
			if cw != nil {
				cw(cellGtx)
			}
		}
		st.Pop()
		x += w
	}

	seamH := gtx.Dp(unit.Dp(hairlineDp))
	if seamH < 1 {
		seamH = 1
	}
	seamRect := image.Rect(0, rowH-seamH, totalW, rowH)
	paint.FillShape(gtx.Ops, tok.color.Grid, clip.Rect(seamRect).Op())

	return layout.Dimensions{Size: rowSize}
}

func rowFill(tok resolvedTokens) color.NRGBA {
	if tok.unemphasized {
		return tok.color.UnemphasizedSelectedContentBackground
	}
	return tok.color.SelectedContentBackground
}

// It is exported so a consumer building its own Cell closures can match the
// table's stock text style.
// Pass tokens.DefaultTypography.SystemFont for the default desktop look.
// There is no density parameter: density sizes the row that owns the cell,
// and a cell only fills the rectangle it is handed.
func RenderTextCell(
	shaper *text.Shaper,
	colors tokens.PlatformColors,
	body tokens.TextStyle,
	s string,
) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		padH := gtx.Dp(unit.Dp(cellPadDp))
		textMaxW := size.X - 2*padH
		if textMaxW <= 0 {
			return layout.Dimensions{Size: size}
		}
		textGtx := gtx
		textGtx.Constraints.Min = image.Point{}
		textGtx.Constraints.Max.X = textMaxW
		textGtx.Constraints.Max.Y = size.Y

		fg := vgcolor.Flatten(colors.Label, colors.ControlBackground)
		mText := op.Record(gtx.Ops)
		textDims := typeset.Text(textGtx, shaper, s, body, fg, 1)
		textCall := mText.Stop()

		offY := (size.Y - textDims.Size.Y) / 2
		if offY < 0 {
			offY = 0
		}
		st := op.Offset(image.Pt(padH, offY)).Push(gtx.Ops)
		textCall.Add(gtx.Ops)
		st.Pop()
		return layout.Dimensions{Size: size}
	}
}

func drawSortChevron(gtx layout.Context, cx, cy, sz int, c color.NRGBA, asc bool) {
	half := float32(sz) / 2
	fcx := float32(cx)
	fcy := float32(cy)
	var p clip.Path
	p.Begin(gtx.Ops)
	if asc {
		p.MoveTo(f32.Pt(fcx-half, fcy+half/2))
		p.LineTo(f32.Pt(fcx, fcy-half/2))
		p.LineTo(f32.Pt(fcx+half, fcy+half/2))
	} else {
		p.MoveTo(f32.Pt(fcx-half, fcy-half/2))
		p.LineTo(f32.Pt(fcx, fcy+half/2))
		p.LineTo(f32.Pt(fcx+half, fcy-half/2))
	}
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

func clickFor(clicks []widget.Clickable, i int, sortable bool) *widget.Clickable {
	if !sortable || i < 0 || i >= len(clicks) {
		return nil
	}
	return &clicks[i]
}
