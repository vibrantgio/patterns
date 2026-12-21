package sidebar

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"golang.org/x/image/math/fixed"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/icon"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/pointershape"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// OnClick may be nil: activating the item then does nothing, and the row is
// still selectable, because the keyboard moves a selection over the whole list.
// At most one item should carry Active; the first one that does wins.
// Re-emitting Items with a different Active moves the selection back.
type Item struct {
	// A nil Icon is a row with no symbol, and the columns beside it do not move.
	Icon icons.Painter

	Title string

	// An empty Count is an entry with no count, and the row draws without one.
	Count string

	// Set it on the first item of the run and leave it empty on the rest. The
	// heading is not an item: it takes no selection, answers no click, and the
	// keyboard steps over it.
	Section string

	OnClick func(gtx layout.Context)
	Active  bool
}

// The result is -1 when no Item is marked Active.
func activeIndex(items []Item) int {
	for i := range items {
		if items[i].Active {
			return i
		}
	}
	return -1
}

type Props struct {
	Items []Item

	// A nil Collapsed is a constant false. The caller owns the state; the
	// sidebar does not hold it.
	Collapsed rx.Observable[bool]

	// May be nil. A nil OnToggleCollapse leaves a sidebar that cannot collapse.
	OnToggleCollapse func(gtx layout.Context)

	// Leave it nil in normal use: the sidebar then shapes with the theme's shaper.
	// A shaper is not safe to use from two goroutines; Gio lays every
	// layout.Widget out on the one goroutine that runs the event loop, which is
	// what makes sharing it correct.
	Shaper *text.Shaper

	// A still render processes no events, so gtx.Focused answers false for it.
	// Set it to draw the accent pill in a still; leave it alone in the live
	// pipeline, where the keyboard itself decides.
	Focused bool

	// A nil Rows is the platform's text size. The application calls
	// [Rows.SetTextSize] before each layout. The collapse toggle keeps the
	// platform's size.
	Rows *Rows
}

// The widths ignore the horizontal constraint and do not follow density: a
// clamp to the constraint would add a third, unpredictable width to the two
// the pattern swaps between. SpacingScale stops at S24 = 96 dp, so neither
// width is a spacing-token field.
//
// MEASURED, voicememos-multi-folder-2026-09-18.png at 1x: the pane spans
// x 64–283 inside a window at x 56–1031, 220 columns rim to rim. The stored
// reference holds the reading under "What the sidebar pane measures".
//
// collapsedDp is UNMEASURED: no stored capture holds a collapsed sidebar.
//
// ExpandedWidth is exported because the reading has one owner: a pane's own
// column reads it here and does not restate the number.
const (
	ExpandedWidth unit.Dp = 220
	collapsedDp           = 48
)

// A chrome rail draws a taller row than a content list, so Density.RowHeight
// (20 dp, the platform's list row) does not apply here.
//
// MEASURED at 1x, where one pixel is one point:
//   - RowHeight 32: Finder's selected sidebar row spans y 78–109 in
//     finder-window-untinted-light.png and y 90–121 in
//     finder-window-untinted-dark.png, and Voice Memos' spans y 363–394 in
//     voicememos-sidebar-light.png.
//   - SelectionInset 10: that Finder pill spans x 52–341 inside a sidebar
//     fill at x 42–351; the Voice Memos pill reads the same 10.
//   - SelectionRadius 8: a circular fit to the pill's top-left corner reads
//     7.9 in the Finder capture and 8.4 in the Voice Memos one. The platform's
//     corner is a continuous curve, which is why the two fits differ; 8 is
//     what a circular corner draws.
const (
	RowHeight       unit.Dp = 32
	SelectionInset  unit.Dp = 10
	SelectionRadius unit.Dp = 8
)

// MEASURED off voicememos-multi-folder-2026-09-18.png, the pane at x 64–283,
// and cross-checked against finder-window-untinted-dark.png and
// voicememos-sidebar-dark.png. The stored reference holds the readings under
// "What a sidebar row measures".
//
//   - SymbolBox 24 and SymbolInset 17: the folder mark's drawn box runs
//     x 83.0–103.0, centred on x=93.0, which is 29 in from the pane's x=64.
//     A 24 dp square set 17 in centres on 29.
//   - TitleInset 48: every row's name starts at x=112 or 113 against the
//     pane's x=64. Finder's rows start 47 in.
//   - CountInset 17: every count is drawn to x 266 or 267 against the pane's
//     trailing rim at x=283, and the selected row's count keeps that column.
//   - SectionHeight 42: the row above the heading ends at y=161 and the row
//     below it begins at y=203.
//   - SectionInset 17: "My Folders" starts at x=81, the symbol box's own
//     column, and Finder's three headings start there too.
//   - SectionCapTop 22 and SectionBaseline 30: the heading's cap band is
//     [183.0, 191.0] in a block beginning at y=161.
const (
	SymbolBox   unit.Dp = 24
	SymbolInset unit.Dp = 17
	TitleInset  unit.Dp = 48
	CountInset  unit.Dp = 17

	SectionHeight   unit.Dp = 42
	SectionInset    unit.Dp = 17
	SectionCapTop   unit.Dp = 22
	SectionBaseline unit.Dp = 30
)

// The space between the drawing of a count's last digit and the end of the
// count's advance, as a fraction of the count's size. [PaintCount] places
// the count by its advance box.
// No position reads a glyph's outline bound, because a glyph's outline in a
// widened face grows with the stem weight.
//
// DERIVED from the measured column and the typeface's bearing. The platform
// draws each count's last column [CountInset] (17) in from the pane's
// trailing edge. Roboto Regular as shipped leaves 76 of its 2048 units
// between the drawing of "2" and the end of its advance. "2" is the digit
// the reference measures in the dark rail. The other digits leave between 46
// and 135 units, except "1" at 422, so a count's drawn column follows its
// last digit.
const CountBearing = 76.0 / 2048

// size is in pt, and a pt is a dp at the library's scale. The result is in
// from the rail's trailing edge.
func CountAdvanceInset(size float32) unit.Dp {
	return CountInset - unit.Dp(size*CountBearing)
}

// UNMEASURED: no stored capture holds a sidebar section's disclosure.
// mail-window.png and mail-window-light.png show a Mail window whose sidebar
// is redacted, Finder's three headings show no control at rest, and the
// "My Folders" heading in voicememos-multi-folder-2026-09-18.png has none.
// The stored reference records the gap. Both numbers are DERIVED from
// readings the reference holds.
//
// DisclosureBox 20: the heading measures four fifths of the row's text
// (MEASURED, voicememos-multi-folder-2026-09-18.png, an 8 px cap against the
// row title's 10), so the heading's mark takes four fifths of the row's
// 24 dp symbol box.
//
// DisclosureInset 10: the rail has one trailing column, CountInset, and the
// heading's control stands in it. The chevron covers x 8 to 16 of the mark's
// 24-unit box, so at a 20 dp box it stands 6.7 inside each edge, and a box
// 10 in puts the closed mark's trailing column on CountInset to within one.
// An inset in whole dp cannot land 6.7 of clear space on a whole column.
//
// Turned a quarter for the open state, the same drawing measures 11.7 across
// about the box's centre, so it reaches 2 dp further out than the closed
// one. That is the turn's own geometry and not a second column.
const (
	DisclosureBox   unit.Dp = 20
	DisclosureInset unit.Dp = 10
)

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	title   tokens.TextStyle
	section tokens.TextStyle
	density tokens.Density
	shaper  *text.Shaper // the theme's shaper; nil in the Render path
}

func Sidebar(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	collapsed := props.Collapsed
	if collapsed == nil {
		collapsed = rx.Of(false)
	}
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest4(t.Platform, t.Spacing, t.Typography, t.Density),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.Typography, tokens.Density]) resolvedTokens {
				typ := n.Third
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					title:   typ.SystemFont,
					section: SectionStyle(typ),
					density: n.Fourth,
					shaper:  typ.Shaper(),
				}
			},
		)
	})
	inputs := rx.CombineLatest2(resolved, collapsed)
	return rx.Defer(func() rx.Observable[layout.Widget] {
		st := &liveState{
			clicks: make([]gesture.Click, len(props.Items)),
			list:   list.NewState(),
			// -2, not -1: -1 is the legitimate "no Active item" answer, and
			// the seed below must run once even for that.
			lastActive: -2,
		}
		return rx.Map(inputs, func(next rx.Tuple2[resolvedTokens, bool]) layout.Widget {
			tok, col := next.First, next.Second
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}
			return func(gtx layout.Context) layout.Dimensions {
				processInput(gtx, props, st)
				return drawSidebar(gtx, shaper, props, st, st.list, &st.place, col, tok.color, tok.spacing, tok.title, tok.section, tok.density)
			}
		})
	})
}

type liveState struct {
	clicks     []gesture.Click
	list       *list.State
	toggle     toggleTag
	lastActive int
	// The key is kept so that Enter and Space fire on release after a press, as
	// they do everywhere else in the library.
	pressedKey key.Name
	place      place
}

// The heights are in pixels, at the previous layout.
type place struct {
	row, head int
}

// It is for golden-image tests and static demonstrations; production code
// uses Sidebar, which reads the text styles and the density off the theme.
// It processes no events, so the keyboard is never on the rail it draws and
// the selected row is drawn in the grey pill: [Props.Focused] asks for the
// accent one. Pass tokens.DefaultTypography.SystemFont,
// SectionStyle(tokens.DefaultTypography) and tokens.Comfortable for the
// default desktop look.
func Render(
	shaper *text.Shaper,
	props Props,
	collapsed bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	title tokens.TextStyle,
	section tokens.TextStyle,
	d tokens.Density,
) layout.Widget {
	state := list.NewState()
	// Select and not Reveal: a prop declares which row is current, it does not
	// ask the viewport to move.
	state.Select(activeIndex(props.Items))
	var pl place
	return func(gtx layout.Context) layout.Dimensions {
		return drawSidebar(gtx, shaper, props, nil, state, &pl, collapsed, colors, sp, title, section, d)
	}
}

// toggleTag is a non-zero-size type so its address is a unique event tag.
type toggleTag struct{ _ byte }

func processInput(gtx layout.Context, props Props, st *liveState) {
	// Without the comparison a re-emission would drag the highlight back to
	// Active on every frame, and the keyboard could never move it.
	if a := activeIndex(props.Items); a != st.lastActive {
		st.lastActive = a
		st.list.Select(a)
	}

	// The rail's only focus tag is the list's, so a row click hands the keyboard
	// to the list.
	for i := range st.clicks {
		for {
			e, ok := st.clicks[i].Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind != gesture.KindClick {
				continue
			}
			st.list.Select(i)
			gtx.Execute(key.FocusCmd{Tag: st.list.Focus()})
			if props.Items[i].OnClick != nil {
				props.Items[i].OnClick(gtx)
			}
		}
	}

	// Activation is handled here and not in components/list, because the list
	// has no notion of what a row does.
	tag := st.list.Focus()
	for {
		e, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameReturn},
			key.Filter{Focus: tag, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok {
			continue
		}
		switch ke.State {
		case key.Press:
			st.pressedKey = ke.Name
		case key.Release:
			if st.pressedKey != ke.Name {
				break
			}
			st.pressedKey = ""
			sel := st.list.Selected()
			if sel >= 0 && sel < len(props.Items) && props.Items[sel].OnClick != nil {
				props.Items[sel].OnClick(gtx)
			}
		}
	}

	// The toggle has no focus tag, so it is never a Tab target and the rail
	// stays a single keyboard stop.
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &st.toggle, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press {
			if props.OnToggleCollapse != nil {
				props.OnToggleCollapse(gtx)
			}
		}
	}
}

func drawSidebar(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	st *liveState,
	state *list.State,
	pl *place,
	collapsed bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	style tokens.TextStyle,
	section tokens.TextStyle,
	d tokens.Density,
) layout.Dimensions {
	var rows Rows
	if props.Rows != nil {
		rows = *props.Rows
	}
	style, section = rows.Style(style), rows.Style(section)
	widthDp := float32(ExpandedWidth)
	if collapsed {
		widthDp = collapsedDp
	}
	w := gtx.Dp(unit.Dp(widthDp))
	h := gtx.Constraints.Max.Y
	size := image.Pt(w, h)

	paint.FillShape(gtx.Ops, colors.SidebarMaterial, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, colors.SidebarMaterial)

	toggleH := gtx.Dp(unit.Dp(d.ControlHeight))
	var tt *toggleTag
	if st != nil {
		tt = &st.toggle
	}
	drawToggle(gtx, tt, image.Pt(w, toggleH), colors, d)

	listH := h - toggleH
	if listH <= 0 {
		return layout.Dimensions{Size: size}
	}
	itemH := gtx.Dp(rows.Height())
	headH := 0
	if !collapsed {
		headH = gtx.Dp(rows.SectionHeight())
	}
	if (pl.row > 0 && pl.row != itemH) || (pl.head > 0 && pl.head != headH) {
		before, after := *pl, place{row: itemH, head: headH}
		KeepPlace(state, len(props.Items), before.heightOf(props.Items), after.heightOf(props.Items))
	}
	*pl = place{row: itemH, head: headH}
	stk := op.Offset(image.Pt(0, toggleH)).Push(gtx.Ops)
	lGtx := attachment.AvailableRoomAt(gtx, image.Pt(0, toggleH))
	lGtx.Constraints = layout.Exact(image.Pt(w, listH))
	idx := make([]int, len(props.Items))
	for i := range idx {
		idx[i] = i
	}
	unemphasized := !(props.Focused || gtx.Focused(state.Focus()))
	list.LayoutSelectable(lGtx, state, idx, func(rGtx layout.Context, i int, selected bool) layout.Dimensions {
		return drawItem(rGtx, shaper, rows, props.Items[i], clickFor(st, i), selected, unemphasized, image.Pt(w, itemH), collapsed, colors, sp, style, section)
	})
	stk.Pop()

	return layout.Dimensions{Size: size}
}

// Neither pill is SelectedContentBackground, which is what a content list's
// selected row is drawn in, and neither is ControlAccent: the platform lifts
// the accent pill above the accent's own blue over the chrome material, and
// the grey one is no name in the set. MEASURED: the accent pill off
// voicememos-sidebar-{light,dark}.png and the grey one off
// finder-sidebar-unfocused-{light,dark}.png, where the pill keeps the same
// geometry.
//
// The grey pill is a coverage over the rail in the capture, so it is
// flattened onto SidebarMaterial here, in encoded sRGB: Gio would blend a
// translucent fill in linear light where the platform blends the byte.
func SelectionFill(colors tokens.PlatformColors, unemphasized bool) color.NRGBA {
	if unemphasized {
		return vgcolor.Flatten(colors.SidebarSelectionUnemphasized, colors.SidebarMaterial)
	}
	return colors.SidebarSelection
}

// It is measured as the platform's vibrancy lands it on each pill. The caller
// flattens it onto the fill.
func SelectionLabel(colors tokens.PlatformColors, unemphasized bool) color.NRGBA {
	if unemphasized {
		return colors.SidebarSelectionUnemphasizedLabel
	}
	return colors.AlternateSelectedControlText
}

// It is exported so an application drawing its own chrome rail, such as a
// file tree or a list of feeds, draws the platform's pill and not one of its
// own.
func PaintSelection(gtx layout.Context, size image.Point, colors tokens.PlatformColors, unemphasized bool) {
	inset := gtx.Dp(SelectionInset)
	if 2*inset >= size.X {
		inset = 0
	}
	bounds := image.Rect(inset, 0, size.X-inset, size.Y)
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	r := gtx.Dp(SelectionRadius)
	if half := min(bounds.Dx(), bounds.Dy()) / 2; r > half {
		r = half
	}
	rr := clip.RRect{Rect: bounds, NE: r, NW: r, SE: r, SW: r}
	paint.FillShape(gtx.Ops, SelectionFill(colors, unemphasized), rr.Op(gtx.Ops))
}

// It is exported so an application drawing its own chrome rail wires the
// row the platform's way.
//
// click is a gesture.Click and not a widget.Clickable because a Clickable
// registers a focus filter of its own, and a rail is one focus target: with a
// filter per row Tab walks the rows one by one and the arrow keys go dead.
// A virtualised row has a focus tag only while it is in view, so per-row tags
// would also stop the arrow keys at the viewport's edge. The caller hands the
// keys to the rail's own tag with key.FocusCmd when a click lands.
//
// Rows tile edge to edge, so the target is the row bounds: anything added to
// one row would be taken off its neighbours.
func RowTarget(gtx layout.Context, click *gesture.Click, size image.Point, title string) {
	if click == nil {
		return
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semantic.LabelOp(title).Add(gtx.Ops)
	semantic.EnabledOp(true).Add(gtx.Ops)
	click.Add(gtx.Ops)
	area.Pop()
	pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
}

func clickFor(st *liveState, i int) *gesture.Click {
	if st == nil || i >= len(st.clicks) {
		return nil
	}
	return &st.clicks[i]
}

// A nil tt draws the symbol alone, with no hit area. The symbol is drawn in
// what a toolbar draws its own symbols in.
//
// MEASURED, voicememos-multi-folder-2026-09-18.png: the pane's own bare marks,
// a new-folder mark and this toggle, reach #4b4b4b at their darkest, a floor
// a 1 px stroke at 1x cannot pass, against the #4d4d4d the band's own
// symbols plateau at. The platform's secondary label over the light chrome
// would land near #818181, forty levels lighter than the capture.
func drawToggle(gtx layout.Context, tt *toggleTag, size image.Point, colors tokens.PlatformColors, d tokens.Density) {
	g := gtx.Dp(icon.Size(d))
	gx := (size.X - g) / 2
	gy := (size.Y - g) / 2
	if mark := icons.Mark(icons.SidebarLeft); mark != nil {
		st := op.Offset(image.Pt(gx, gy)).Push(gtx.Ops)
		mark(gtx, g, colors.ToolbarLabel)
		st.Pop()
	}

	if tt == nil {
		return
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tt)
	area.Pop()
	pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
}

func drawItem(
	gtx layout.Context,
	shaper *text.Shaper,
	rows Rows,
	item Item,
	click *gesture.Click,
	selected bool,
	unemphasized bool,
	size image.Point,
	collapsed bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	style tokens.TextStyle,
	section tokens.TextStyle,
) layout.Dimensions {
	head := 0
	if item.Section != "" && !collapsed {
		head = gtx.Dp(rows.SectionHeight())
	}
	cell := image.Pt(size.X, size.Y+head)
	gtx.Constraints = layout.Exact(cell)
	if head > 0 {
		hGtx := gtx
		hGtx.Constraints = layout.Exact(image.Pt(size.X, head))
		paintSection(hGtx, shaper, item.Section, section, image.Pt(size.X, head), gtx.Dp(rows.SectionBaseline()),
			vgcolor.Flatten(SectionForeground(colors), colors.SidebarMaterial))
	}
	defer op.Offset(image.Pt(0, head)).Push(gtx.Ops).Pop()
	gtx = attachment.AvailableRoomAt(gtx, image.Pt(0, head))

	// A row that is not selected takes no fill of its own and no hover tint: the
	// platform tints neither a list row nor a sidebar row under the pointer,
	// which the reference captures measure.
	rowFill := colors.SidebarMaterial
	label := colors.Label
	if selected {
		rowFill, label = SelectionFill(colors, unemphasized), SelectionLabel(colors, unemphasized)
	}
	foreground := vgcolor.Flatten(label, rowFill)
	countFG := vgcolor.Flatten(CountForeground(colors, selected, unemphasized), rowFill)
	symbolFG := vgcolor.Flatten(SymbolForeground(colors, selected, unemphasized), rowFill)

	inner := func(gtx layout.Context) layout.Dimensions {
		if selected {
			PaintSelection(gtx, size, colors, unemphasized)
		}
		gtx = typeset.WithFill(gtx, rowFill)

		drawSymbol(gtx, rows, item.Icon, size, collapsed, symbolFG)

		if collapsed {
			return layout.Dimensions{Size: size}
		}

		// The count is laid out first because it owns its column; the title may use
		// what is left of the row and is ellipsized past it.
		countW := 0
		if item.Count != "" {
			countW = PaintCount(gtx, shaper, item.Count, style, size, countFG)
		}
		lead := gtx.Dp(rows.TitleInset())
		gap := gtx.Dp(unit.Dp(sp.S2))
		room := size.X - lead - gtx.Dp(CountInset) - countW
		if countW > 0 {
			room -= gap
		}
		if room <= 0 {
			return layout.Dimensions{Size: size}
		}
		lGtx := gtx
		lGtx.Constraints.Min = image.Point{}
		lGtx.Constraints.Max = image.Pt(room, size.Y)
		rec := op.Record(gtx.Ops)
		dims := typeset.Text(lGtx, shaper, item.Title, style, foreground, 1)
		call := rec.Stop()
		stk := op.Offset(image.Pt(lead, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		stk.Pop()
		return layout.Dimensions{Size: size}
	}

	rGtx := gtx
	rGtx.Constraints = layout.Exact(size)
	if click == nil || item.OnClick == nil {
		inner(rGtx)
		return layout.Dimensions{Size: cell}
	}
	dims := inner(rGtx)
	RowTarget(gtx, click, dims.Size, item.Title)
	return layout.Dimensions{Size: cell}
}

func SectionStyle(t tokens.Typography) tokens.TextStyle { return t.SmallSectionHeading }

// In the reference capture the heading flattens to the platform's secondary
// label on the pane's own fill, to the byte, in both appearances. The caller
// flattens it onto the fill.
func SectionForeground(colors tokens.PlatformColors) color.NRGBA { return colors.SecondaryLabel }

// It is exported so an application drawing its own chrome rail draws the
// symbol at the platform's strength. The caller flattens it onto the fill.
// The platform draws the symbol
// stronger than the title beside it: 38 of 255 in light and 35 in dark.
func SymbolForeground(colors tokens.PlatformColors, selected, unemphasized bool) color.NRGBA {
	if selected {
		return SelectionLabel(colors, unemphasized)
	}
	return colors.SidebarSymbol
}

// The caller flattens it onto the fill.
func CountForeground(colors tokens.PlatformColors, selected, unemphasized bool) color.NRGBA {
	if selected {
		return SelectionLabel(colors, unemphasized)
	}
	return colors.SidebarCount
}

// It draws no line: the platform parts a section from the rows above it by
// air. It is exported so an application drawing its own chrome rail heads
// its sections the way the platform heads them.
func PaintSection(gtx layout.Context, shaper *text.Shaper, heading string, style tokens.TextStyle, size image.Point, fg color.NRGBA) layout.Dimensions {
	return paintSection(gtx, shaper, heading, style, size, gtx.Dp(SectionBaseline), fg)
}

// base is the baseline's distance in pixels from the block's top.
func paintSection(gtx layout.Context, shaper *text.Shaper, heading string, style tokens.TextStyle, size image.Point, base int, fg color.NRGBA) layout.Dimensions {
	if heading == "" || size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}
	lead := gtx.Dp(SectionInset)
	room := size.X - 2*lead
	if room <= 0 {
		return layout.Dimensions{Size: size}
	}
	lGtx := gtx
	lGtx.Constraints.Min = image.Point{}
	lGtx.Constraints.Max = image.Pt(room, size.Y)
	rec := op.Record(gtx.Ops)
	dims := typeset.Text(lGtx, shaper, heading, style, fg, 1)
	call := rec.Stop()
	// The distance from the block's top to the heading's baseline is what was
	// measured, and a line box is placed by its top, so the shaper's baseline
	// converts the one into the other.
	top := base - (dims.Size.Y - dims.Baseline)
	stk := op.Offset(image.Pt(lead, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stk.Pop()
	return layout.Dimensions{Size: size}
}

// It is the heading's colour, because the heading and the control that
// collapses it are one thing. The caller flattens it onto the fill.
func DisclosureForeground(colors tokens.PlatformColors) color.NRGBA {
	return SectionForeground(colors)
}

// The square is centred on the heading's own line and not on the block: the
// block has 22 dp of air above the heading's cap and 12 below its baseline,
// so a mark centred in it would stand half a cap height above its heading.
// A section that does not collapse does not call it.
//
// It reports the block it filled, so a caller lays the heading out against
// the room the control leaves and does not write the arithmetic again.
func PaintDisclosure(gtx layout.Context, open bool, size image.Point, fg color.NRGBA) layout.Dimensions {
	return paintDisclosure(gtx, open, size, gtx.Dp(DisclosureBox), (gtx.Dp(SectionCapTop)+gtx.Dp(SectionBaseline))/2, fg)
}

// box and line are in pixels; line is the distance from the block's top to
// the square's centre.
func paintDisclosure(gtx layout.Context, open bool, size image.Point, box, line int, fg color.NRGBA) layout.Dimensions {
	if box > size.X {
		box = size.X
	}
	if box <= 0 {
		return layout.Dimensions{Size: image.Pt(0, size.Y)}
	}
	name := icons.ChevronRight
	if open {
		name = icons.ChevronDown
	}
	mark := icons.Mark(name)
	if mark == nil {
		return layout.Dimensions{Size: image.Pt(box+gtx.Dp(DisclosureInset), size.Y)}
	}
	x := size.X - gtx.Dp(DisclosureInset) - box
	if x < 0 {
		x = 0
	}
	y := line - box/2
	if y < 0 || y+box > size.Y {
		y = (size.Y - box) / 2
	}
	stk := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	mark(gtx, box, fg)
	stk.Pop()
	return layout.Dimensions{Size: image.Pt(box+gtx.Dp(DisclosureInset), size.Y)}
}

// It reports the block it filled, [TitleInset] wide, the column the name
// beside it begins at, so a caller lays the name out against the same
// reading the symbol was painted from. It is exported so an application
// drawing its own row puts its symbol in the platform's column and does not
// write the offset arithmetic again.
//
// A row outside a chrome rail passes its own fg and not [SymbolForeground]:
// that value was read off a rail, where the platform draws the symbol
// stronger than the name beside it.
//
// The mark fills the square: the set's axis-aligned keyline is 18 of 24,
// which draws 18 across against the 20 the platform's own folder measures.
func PaintSymbol(gtx layout.Context, mark icons.Painter, size image.Point, fg color.NRGBA) layout.Dimensions {
	return Rows{}.PaintSymbol(gtx, mark, size, fg)
}

// A collapsed rail has no title to line the symbol up with, so there the
// square is centred in the rail.
func drawSymbol(gtx layout.Context, rows Rows, mark icons.Painter, size image.Point, collapsed bool, fg color.NRGBA) {
	if !collapsed {
		rows.PaintSymbol(gtx, mark, size, fg)
		return
	}
	box := min(gtx.Dp(rows.SymbolBox()), size.X)
	paintSymbolAt(gtx, mark, size, (size.X-box)/2, box, fg)
}

// x and box are in pixels.
func paintSymbolAt(gtx layout.Context, mark icons.Painter, size image.Point, x, box int, fg color.NRGBA) {
	if mark == nil {
		return
	}
	if box > size.X {
		box = size.X
	}
	if x < 0 {
		x = 0
	}
	stk := op.Offset(image.Pt(x, (size.Y-box)/2)).Push(gtx.Ops)
	mark(gtx, box, fg)
	stk.Pop()
}

// It is exported so an application drawing its own chrome rail puts its
// counts in the platform's column.
// The result is the count's width in pixels, so the caller knows what is
// left for the title. The text's width does not follow its colour or its
// fill, so neither does the count's place.
func PaintCount(gtx layout.Context, shaper *text.Shaper, txt string, style tokens.TextStyle, size image.Point, fg color.NRGBA) int {
	cGtx := gtx
	cGtx.Constraints.Min = image.Point{}
	cGtx.Constraints.Max = image.Pt(size.X, size.Y)
	rec := op.Record(gtx.Ops)
	dims := typeset.Text(cGtx, shaper, txt, style, fg, 1)
	call := rec.Stop()
	x := size.X - gtx.Dp(CountInset) - dims.Size.X
	if adv := advanceWidth(gtx, shaper, txt, style, size.X, fg); adv > 0 {
		bearing := float64(gtx.Metric.PxPerSp) * float64(style.Size) * CountBearing
		edge := float64(size.X) - float64(gtx.Metric.PxPerDp)*float64(CountInset) + bearing
		x = int(math.Round(edge - adv))
	}
	if x < 0 {
		x = 0
	}
	stk := op.Offset(image.Pt(x, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stk.Pop()
	return dims.Size.X
}

// The result is in px, or 0 when the run cannot be measured.
//
// It shapes the run with the parameters the paint pass will, so the paint
// pass is a hit in the shaper's cache. A shaper lays one document out at a
// time, so this runs to completion before the paint pass shapes anything.
func advanceWidth(gtx layout.Context, shaper *text.Shaper, txt string, style tokens.TextStyle, maxWidth int, fg color.NRGBA) float64 {
	if shaper == nil || txt == "" || style.Size <= 0 {
		return 0
	}
	lbl := typeset.Label(style, 1)
	shaper.LayoutString(text.Parameters{
		Font:       typeset.FontOn(gtx, style, font.Normal, fg),
		PxPerEm:    fixed.I(gtx.Sp(unit.Sp(style.Size))),
		MaxLines:   lbl.MaxLines,
		Truncator:  lbl.Truncator,
		Alignment:  lbl.Alignment,
		WrapPolicy: lbl.WrapPolicy,
		MaxWidth:   maxWidth,
		Locale:     gtx.Locale,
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
