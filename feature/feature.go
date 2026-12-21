package feature

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	pllayout "github.com/vibrantgio/components/layout"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const defaultColumns = 3

type Item struct {
	// Drawn in an S8 × S8 square at the top of the cell. A nil Icon omits the
	// icon row.
	Icon layout.Widget

	// Drawn in the Title2 role in Label.
	Title string

	// Drawn in the Callout role in SecondaryLabel.
	Body string
}

type Props struct {
	// Zero means 3. The grid does not collapse to fewer columns on a narrow
	// width: render it at a width that fits Columns cells, or choose the column
	// count in the caller.
	Columns int

	// An empty Items renders an empty grid.
	Items []Item

	// A nil Shaper means the theme's shaper (Typography.Shaper()). Set it only
	// when this instance must shape with a different shaper than the theme
	// provides.
	Shaper *text.Shaper
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	title   tokens.TextStyle
	body    tokens.TextStyle
	shaper  *text.Shaper // nil in the Render path
}

func Feature(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	if props.Columns <= 0 {
		props.Columns = defaultColumns
	}

	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest3(t.Platform, t.Spacing, t.Typography),
			func(n rx.Tuple3[tokens.PlatformColors, tokens.SpacingScale, tokens.Typography]) resolvedTokens {
				typ := n.Third
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					title:   typ.Title2,
					body:    typ.Callout,
					shaper:  typ.Shaper(),
				}
			},
		)
	})

	return rx.Map(resolved, func(tok resolvedTokens) layout.Widget {
		shaper := props.Shaper
		if shaper == nil {
			shaper = tok.shaper
		}
		return func(gtx layout.Context) layout.Dimensions {
			return drawFeature(gtx, shaper, props, tok)
		}
	})
}

// A pattern that uses more than one role takes the whole tokens.Typography
// rather than a role's tokens.TextStyle each: the roles it picks stay its
// own business, as they are on the live path.
func Render(
	shaper *text.Shaper,
	props Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	typo tokens.Typography,
) layout.Widget {
	if props.Columns <= 0 {
		props.Columns = defaultColumns
	}
	tok := resolvedTokens{
		color:   colors,
		spacing: sp,
		title:   typo.Title2,
		body:    typo.Callout,
	}
	return func(gtx layout.Context) layout.Dimensions {
		return drawFeature(gtx, shaper, props, tok)
	}
}

func drawFeature(gtx layout.Context, shaper *text.Shaper, props Props, tok resolvedTokens) layout.Dimensions {
	if len(props.Items) == 0 {
		return layout.Dimensions{}
	}
	pad := unit.Dp(tok.spacing.S6)
	return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cols := props.Columns
		rowCount := (len(props.Items) + cols - 1) / cols

		rows := make([]layout.Widget, 0, rowCount)
		for r := range rowCount {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return drawRow(gtx, shaper, props, tok, r)
			})
		}

		gap := tok.spacing.S5
		spaced := make([]layout.Widget, 0, 2*len(rows)-1)
		for i, w := range rows {
			if i > 0 {
				spaced = append(spaced, pllayout.VSpacer(gap))
			}
			spaced = append(spaced, w)
		}
		return pllayout.Col(gtx, spaced...)
	})
}

// Every cell reserves the row's tallest icon, title and body, so the titles
// share a top line and the bodies start under the tallest title.
type rowSlots struct {
	iconH  int
	titleH int
	bodyH  int
}

func drawRow(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	r int,
) layout.Dimensions {
	cols := props.Columns
	gapPx := gtx.Dp(unit.Dp(tok.spacing.S5))
	avail := max(0, gtx.Constraints.Max.X-gapPx*(cols-1))
	cellW := avail / cols
	slots := measureRow(gtx, shaper, props, tok, r, cellW)

	children := make([]layout.FlexChild, 0, 2*cols-1)
	for c := range cols {
		if c > 0 {
			children = append(children, layout.Rigid(pllayout.HSpacer(tok.spacing.S5)))
		}
		idx := r*cols + c
		if idx < len(props.Items) {
			item := props.Items[idx]
			children = append(children, layout.Flexed(1, cellWidget(shaper, item, tok, slots)))
		} else {
			children = append(children, layout.Flexed(1, emptyCell))
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, children...)
}

func measureRow(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	r, cellW int,
) rowSlots {
	rec := op.Record(gtx.Ops)
	defer rec.Stop()
	var slots rowSlots
	cols := props.Columns
	for c := range cols {
		idx := r*cols + c
		if idx >= len(props.Items) {
			continue
		}
		item := props.Items[idx]
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(cellW, 1<<20)}
		if item.Icon != nil {
			if h := iconCellWidget(item.Icon, tok)(cgtx).Size.Y; h > slots.iconH {
				slots.iconH = h
			}
		}
		if h := titleWidget(shaper, item.Title, tok)(cgtx).Size.Y; h > slots.titleH {
			slots.titleH = h
		}
		if h := bodyWidget(shaper, item.Body, tok)(cgtx).Size.Y; h > slots.bodyH {
			slots.bodyH = h
		}
	}
	return slots
}

func cellWidget(shaper *text.Shaper, item Item, tok resolvedTokens, slots rowSlots) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var ws []layout.Widget
		if slots.iconH > 0 {
			if item.Icon != nil {
				ws = append(ws, topBand(slots.iconH, iconCellWidget(item.Icon, tok)))
			} else {
				ws = append(ws, topBand(slots.iconH, emptyCell))
			}
		}
		if slots.titleH > 0 {
			ws = append(ws, topBand(slots.titleH, titleWidget(shaper, item.Title, tok)))
		}
		if slots.bodyH > 0 {
			ws = append(ws, topBand(slots.bodyH, bodyWidget(shaper, item.Body, tok)))
		}
		gap := tok.spacing.S3
		spaced := make([]layout.Widget, 0, 2*len(ws)-1)
		for i, w := range ws {
			if i > 0 {
				spaced = append(spaced, pllayout.VSpacer(gap))
			}
			spaced = append(spaced, w)
		}
		return pllayout.Col(gtx, spaced...)
	}
}

// Extra space sits below the content so the next band starts on a shared
// line.
func topBand(h int, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		rec := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		if cgtx.Constraints.Max.Y < 1 {
			cgtx.Constraints.Max.Y = 1 << 20
		}
		d := w(cgtx)
		call := rec.Stop()
		call.Add(gtx.Ops)
		return layout.Dimensions{
			Size:     image.Pt(gtx.Constraints.Max.X, max(d.Size.Y, h)),
			Baseline: d.Baseline,
		}
	}
}

// The icon receives a fixed-size constraint so callers can draw freely
// without measuring.
func iconCellWidget(icon layout.Widget, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(unit.Dp(tok.spacing.S8))
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(size, size))
		icon(cgtx)
		return layout.Dimensions{Size: image.Pt(size, size)}
	}
}

func titleWidget(shaper *text.Shaper, title string, tok resolvedTokens) layout.Widget {
	return textWidget(shaper, title, vgcolor.Flatten(tok.color.Label, tok.color.ControlBackground), tok.title, font.SemiBold)
}

func bodyWidget(shaper *text.Shaper, body string, tok resolvedTokens) layout.Widget {
	return textWidget(shaper, body, vgcolor.Flatten(tok.color.SecondaryLabel, tok.color.ControlBackground), tok.body, font.Normal)
}

// A zero style weight falls back to fallbackWeight, and a zero line height
// stays at the shaper's default. The text is laid out through theme/typeset,
// so the role's line height is the height of each line box rather than a
// value that widget.Label applies only to the gaps between wrapped lines.
func textWidget(shaper *text.Shaper, txt string, fg color.NRGBA, style tokens.TextStyle, fallbackWeight font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if txt == "" {
			return layout.Dimensions{}
		}
		return typeset.TextWeight(gtx, shaper, txt, style, fg, 3, fallbackWeight)
	}
}

// The full Flex allocation keeps the cell widths uniform in the last row
// when len(Items) is not a multiple of Columns.
func emptyCell(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
}
