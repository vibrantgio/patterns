package accordion

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/key"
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
	"github.com/vibrantgio/components/pointershape"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// A nil Body renders the header row only, even when the Section is open.
type Section struct {
	Title string
	Body  layout.Widget
}

type Props struct {
	Sections []Section

	// A nil Open is treated as a constant empty map (all sections closed).
	// Absent keys are equivalent to false.
	Open rx.Observable[map[int]bool]

	// OnToggle may be nil. In SingleOpen mode, opening a closed Section first
	// invokes OnToggle for every currently-open peer Section before invoking
	// OnToggle for the activated index.
	OnToggle func(gtx layout.Context, idx int)

	SingleOpen bool

	// A nil Shaper means the theme's shaper (Typography.Shaper()). Set it only
	// when this instance must shape with a different shaper than the theme provides.
	Shaper *text.Shaper
}

// headerHDp and bodyHDp are chosen so a three-section accordion with one open
// body packs to 240 dp tall, matching the canonical golden frame.
const (
	headerHDp     = 48
	bodyHDp       = 96
	chevronColDp  = 32
	chevronSizeDp = 10
	seamDp        = 1
)

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	style   tokens.TextStyle
	shaper  *text.Shaper // nil in the Render path
}

func Accordion(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	open := props.Open
	if open == nil {
		open = rx.Of(map[int]bool{})
	}
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest3(t.Platform, t.Spacing, t.Typography),
			func(n rx.Tuple3[tokens.PlatformColors, tokens.SpacingScale, tokens.Typography]) resolvedTokens {
				typ := n.Third
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					style:   typ.SystemFont,
					shaper:  typ.Shaper(),
				}
			},
		)
	})
	inputs := rx.CombineLatest2(resolved, open)
	return rx.Defer(func() rx.Observable[layout.Widget] {
		clicks := make([]widget.Clickable, len(props.Sections))
		return rx.Map(inputs, func(n rx.Tuple2[resolvedTokens, map[int]bool]) layout.Widget {
			tok, openMap := n.First, n.Second
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}
			return func(gtx layout.Context) layout.Dimensions {
				processInput(gtx, props, clicks, openMap)
				return drawAccordion(gtx, shaper, props, clicks, openMap, tok.color, tok.spacing, tok.style)
			}
		})
	})
}

func Render(
	shaper *text.Shaper,
	props Props,
	open map[int]bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	title tokens.TextStyle,
) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return drawAccordion(gtx, shaper, props, nil, open, colors, sp, title)
	}
}

// widget.Clickable's default key filters cover both Enter and Space, so a
// single Clicked() check captures pointer and keyboard activation.
func processInput(gtx layout.Context, props Props, clicks []widget.Clickable, openMap map[int]bool) {
	activate := func(i int) {
		// Closes are emitted in ascending index order so the OnToggle call sequence
		// is deterministic. The captured openMap is a snapshot from the emission that
		// produced this layout.Widget; the parent's handler reaches a single-open state
		// on the next emission regardless of how many sections were open in the
		// snapshot.
		if props.SingleOpen && !openMap[i] && props.OnToggle != nil {
			for j := range props.Sections {
				if j != i && openMap[j] {
					props.OnToggle(gtx, j)
				}
			}
		}
		if props.OnToggle != nil {
			props.OnToggle(gtx, i)
		}
	}
	for i := range props.Sections {
		if clicks[i].Clicked(gtx) {
			activate(i)
			// Pull focus to the activated header so subsequent arrow
			// traversal is anchored to it.
			gtx.Execute(key.FocusCmd{Tag: &clicks[i]})
		}
		for {
			e, ok := gtx.Event(key.Filter{Focus: &clicks[i], Name: key.NameUpArrow})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				if prev := i - 1; prev >= 0 {
					gtx.Execute(key.FocusCmd{Tag: &clicks[prev]})
				}
			}
		}
		for {
			e, ok := gtx.Event(key.Filter{Focus: &clicks[i], Name: key.NameDownArrow})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				if next := i + 1; next < len(props.Sections) {
					gtx.Execute(key.FocusCmd{Tag: &clicks[next]})
				}
			}
		}
	}
}

func drawAccordion(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	clicks []widget.Clickable,
	openMap map[int]bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	style tokens.TextStyle,
) layout.Dimensions {
	size := gtx.Constraints.Max
	// An accordion holds content, so its own plane is the content's fill
	// and what shows between and behind its header rows is that.
	paint.FillShape(gtx.Ops, colors.ControlBackground, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, colors.ControlBackground)

	headerH := gtx.Dp(unit.Dp(headerHDp))
	bodyH := gtx.Dp(unit.Dp(bodyHDp))

	y := 0
	for i, sec := range props.Sections {
		hSize := image.Pt(size.X, headerH)
		stH := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		hGtx := attachment.AvailableRoomAt(gtx, image.Pt(0, y))
		hGtx.Constraints = layout.Exact(hSize)
		drawHeader(hGtx, shaper, sec, clickFor(clicks, i), openMap[i], hSize, colors, sp, style)
		stH.Pop()
		y += headerH

		if openMap[i] && sec.Body != nil {
			bSize := image.Pt(size.X, bodyH)
			stB := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			bGtx := attachment.AvailableRoomAt(gtx, image.Pt(0, y))
			bGtx.Constraints = layout.Exact(bSize)
			sec.Body(bGtx)
			stB.Pop()
			y += bodyH
		}
	}

	return layout.Dimensions{Size: size}
}

func clickFor(clicks []widget.Clickable, i int) *widget.Clickable {
	if i >= len(clicks) {
		return nil
	}
	return &clicks[i]
}

func drawHeader(
	gtx layout.Context,
	shaper *text.Shaper,
	sec Section,
	click *widget.Clickable,
	open bool,
	size image.Point,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	style tokens.TextStyle,
) layout.Dimensions {
	chevW := gtx.Dp(unit.Dp(chevronColDp))
	if chevW > size.X {
		chevW = size.X
	}
	padH := gtx.Dp(unit.Dp(sp.S3))

	inner := func(gtx layout.Context) layout.Dimensions {
		plane := colors.ControlBackground
		drawChevron(gtx, open, image.Pt(chevW, size.Y), vgcolor.Flatten(colors.SecondaryLabel, plane))

		titleMaxW := size.X - chevW - padH
		if titleMaxW > 0 {
			titleGtx := gtx
			titleGtx.Constraints.Min = image.Point{}
			titleGtx.Constraints.Max.X = titleMaxW
			titleGtx.Constraints.Max.Y = size.Y

			fg := vgcolor.Flatten(colors.Label, plane)
			mTitle := op.Record(gtx.Ops)
			titleDims := typeset.Text(titleGtx, shaper, sec.Title, style, fg, 1)
			titleCall := mTitle.Stop()

			offY := (size.Y - titleDims.Size.Y) / 2
			if offY < 0 {
				offY = 0
			}
			st := op.Offset(image.Pt(chevW, offY)).Push(gtx.Ops)
			titleCall.Add(gtx.Ops)
			st.Pop()
		}

		// Bottom seam so adjacent headers are visually separated even
		// when no body is rendered between them.
		seamH := gtx.Dp(unit.Dp(seamDp))
		if seamH < 1 {
			seamH = 1
		}
		seamRect := image.Rect(0, size.Y-seamH, size.X, size.Y)
		paint.FillShape(gtx.Ops, vgcolor.Flatten(colors.Separator, plane), clip.Rect(seamRect).Op())

		return layout.Dimensions{Size: size}
	}

	gtx.Constraints = layout.Exact(size)
	if click == nil {
		return inner(gtx)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(sec.Title).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
		pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
		return inner(gtx)
	})
}

func drawChevron(gtx layout.Context, open bool, col image.Point, c color.NRGBA) {
	chev := gtx.Dp(unit.Dp(chevronSizeDp))
	if chev > col.X {
		chev = col.X
	}
	if chev > col.Y {
		chev = col.Y
	}
	ox := (col.X - chev) / 2
	oy := (col.Y - chev) / 2

	var p clip.Path
	p.Begin(gtx.Ops)
	if open {
		p.MoveTo(f32.Pt(float32(ox), float32(oy)))
		p.LineTo(f32.Pt(float32(ox+chev/2), float32(oy+chev)))
		p.LineTo(f32.Pt(float32(ox+chev), float32(oy)))
	} else {
		p.MoveTo(f32.Pt(float32(ox), float32(oy)))
		p.LineTo(f32.Pt(float32(ox+chev), float32(oy+chev/2)))
		p.LineTo(f32.Pt(float32(ox), float32(oy+chev)))
	}
	p.Close()
	spec := p.End()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: spec}.Op())
}
