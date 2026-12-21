package card

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	pllayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/patterns/internal/surface"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Nil slots are dropped from the stack entirely, and the S3 gaps fall only
// between the slots that survive: a Body-only card is not padded as though the
// Header and Footer were there but empty.
type Props struct {
	Header layout.Widget
	Body   layout.Widget
	Footer layout.Widget
	// True draws the card as the card chosen among the cards around it. The look
	// is the same whether or not the card holds the keyboard.
	Selected bool
}

// A caller draws the text in a slot over this fill, so the text keeps the
// card's own text colour on a selected card too.
func Fill(props Props, colors tokens.PlatformColors) color.NRGBA {
	if props.Selected {
		return vgcolor.Flatten(colors.ContentListSelection, colors.CardFill)
	}
	return colors.CardFill
}

// The card fills the constraints it is given rather than shrinking to its
// content, so a Card handed a full-height column takes the whole column.
// Constrain it yourself.
func Card(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest3(t.Platform, t.Spacing, t.Radius),
			func(n rx.Tuple3[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale]) resolvedTokens {
				return resolvedTokens{color: n.First, spacing: n.Second, radius: n.Third}
			},
		)
	})
	return rx.Map(resolved, func(tok resolvedTokens) layout.Widget {
		return Render(props, tok.color, tok.spacing, tok.radius)
	})
}

func Render(props Props, colors tokens.PlatformColors, sp tokens.SpacingScale, rad tokens.RadiusScale) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return drawCard(gtx, props, colors, sp, rad)
	}
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
}

func drawCard(gtx layout.Context, props Props, colors tokens.PlatformColors, sp tokens.SpacingScale, rad tokens.RadiusScale) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	r := gtx.Dp(unit.Dp(rad.Lg))
	gap := gtx.Dp(unit.Dp(sp.S3))

	fill := Fill(props, colors)
	surface.Card(gtx, bounds, r, fill)
	gtx = typeset.WithFill(gtx, fill)

	layout.UniformInset(unit.Dp(sp.S4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return stack(gtx, gap, props.Header, props.Body, props.Footer)
	})

	return layout.Dimensions{Size: size}
}

func stack(gtx layout.Context, gapPx int, children ...layout.Widget) layout.Dimensions {
	ws := make([]layout.Widget, 0, len(children)*2)
	for _, c := range children {
		if c == nil {
			continue
		}
		if len(ws) > 0 {
			ws = append(ws, gapWidget(gapPx))
		}
		ws = append(ws, c)
	}
	if len(ws) == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return pllayout.Col(gtx, ws...)
}

func gapWidget(gapPx int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gapPx)}
	}
}
