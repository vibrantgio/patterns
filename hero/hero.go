package hero

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/button"
	pllayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/components/pointershape"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// A CTA cell is at least this wide, so components/button's sizing, which
// fills the available Max, gives a short title a deliberate footprint
// rather than a button the width of the word in it.
const ctaIntrinsicWidth = unit.Dp(120)

// Title is also the accessibility name.
type CTA struct {
	Title   string
	OnClick func(gtx layout.Context)
}

// Any field may be its zero value; the layout adapts to the presence of
// each slot.
type Props struct {
	// An empty Eyebrow omits the eyebrow row.
	Eyebrow string

	Title    string
	Subtitle string

	// Either or both may be nil.
	PrimaryCTA   *CTA
	SecondaryCTA *CTA

	// A nil Visual makes the hero a centred single-column text block. A
	// non-nil Visual splits the layout into two equal columns, text leading and
	// the visual trailing.
	Visual layout.Widget

	// A nil Shaper means the theme's shaper (Typography.Shaper()). Set it only
	// when this instance must shape with a different shaper than the theme
	// provides.
	Shaper *text.Shaper
}

type resolvedTokens struct {
	color    tokens.PlatformColors
	spacing  tokens.SpacingScale
	radius   tokens.RadiusScale
	eyebrow  tokens.TextStyle
	title    tokens.TextStyle
	subtitle tokens.TextStyle
	ctaTitle tokens.TextStyle
	density  tokens.Density // CTA control height and inner padding
	shaper   *text.Shaper   // nil in the Render path
}

// CTA click state survives across emissions: the widget.Clickable for each
// CTA is allocated once per subscription inside the rx.Defer scope.
func Hero(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest5(t.Platform, t.Spacing, t.Radius, t.Typography, t.Density),
			func(n rx.Tuple5[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography, tokens.Density]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:    n.First,
					spacing:  n.Second,
					radius:   n.Third,
					eyebrow:  typ.SmallSystemFont,
					title:    typ.LargeTitle,
					subtitle: typ.Body,
					ctaTitle: typ.SystemFont,
					density:  n.Fifth,
					shaper:   typ.Shaper(),
				}
			},
		)
	})

	return rx.Defer(func() rx.Observable[layout.Widget] {
		var primaryClick, secondaryClick widget.Clickable

		return rx.Map(resolved, func(tok resolvedTokens) layout.Widget {
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}
			return func(gtx layout.Context) layout.Dimensions {
				if props.PrimaryCTA != nil && props.PrimaryCTA.OnClick != nil && primaryClick.Clicked(gtx) {
					props.PrimaryCTA.OnClick(gtx)
				}
				if props.SecondaryCTA != nil && props.SecondaryCTA.OnClick != nil && secondaryClick.Clicked(gtx) {
					props.SecondaryCTA.OnClick(gtx)
				}
				return drawHero(gtx, shaper, props, tok, &primaryClick, &secondaryClick)
			}
		})
	})
}

// No event work is performed: the CTAs render as inert visuals. d is the
// density both CTAs draw at.
// A pattern that uses more than one role takes the whole tokens.Typography
// rather than a role's tokens.TextStyle each: the roles it picks stay its
// own business, as they are on the live path.
func Render(
	shaper *text.Shaper,
	props Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	typo tokens.Typography,
	d tokens.Density,
) layout.Widget {
	tok := resolvedTokens{
		color:    colors,
		spacing:  sp,
		radius:   rad,
		eyebrow:  typo.SmallSystemFont,
		title:    typo.LargeTitle,
		subtitle: typo.Body,
		ctaTitle: typo.SystemFont,
		density:  d,
	}
	return func(gtx layout.Context) layout.Dimensions {
		return drawHero(gtx, shaper, props, tok, nil, nil)
	}
}

func drawHero(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	primaryClick, secondaryClick *widget.Clickable,
) layout.Dimensions {
	pad := unit.Dp(tok.spacing.S6)
	return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		textCol := textColumn(shaper, props, tok, primaryClick, secondaryClick)
		if props.Visual == nil {
			return textCol(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, textCol),
			layout.Rigid(pllayout.HSpacer(tok.spacing.S6)),
			layout.Flexed(1, props.Visual),
		)
	})
}

func textColumn(
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	primaryClick, secondaryClick *widget.Clickable,
) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var ws []layout.Widget
		if props.Eyebrow != "" {
			ws = append(ws, eyebrowWidget(shaper, props.Eyebrow, tok))
		}
		ws = append(ws, titleWidget(shaper, props.Title, tok))
		ws = append(ws, subtitleWidget(shaper, props.Subtitle, tok))
		if cta := ctaRowWidget(shaper, props, tok, primaryClick, secondaryClick); cta != nil {
			ws = append(ws, cta)
		}
		gap := tok.spacing.S3
		spaced := make([]layout.Widget, 0, len(ws)*2-1)
		for i, w := range ws {
			if i > 0 {
				spaced = append(spaced, pllayout.VSpacer(gap))
			}
			spaced = append(spaced, w)
		}
		return pllayout.Col(gtx, spaced...)
	}
}

func eyebrowWidget(shaper *text.Shaper, eyebrow string, tok resolvedTokens) layout.Widget {
	foreground := vgcolor.Flatten(tok.color.SecondaryLabel, tok.color.ControlBackground)
	return textWidget(shaper, eyebrow, foreground, tok.eyebrow, font.Normal)
}

func titleWidget(shaper *text.Shaper, title string, tok resolvedTokens) layout.Widget {
	return textWidget(shaper, title, vgcolor.Flatten(tok.color.Label, tok.color.ControlBackground), tok.title, font.SemiBold)
}

func subtitleWidget(shaper *text.Shaper, subtitle string, tok resolvedTokens) layout.Widget {
	return textWidget(shaper, subtitle, vgcolor.Flatten(tok.color.SecondaryLabel, tok.color.ControlBackground), tok.subtitle, font.Normal)
}

func textWidget(shaper *text.Shaper, txt string, fg color.NRGBA, style tokens.TextStyle, fallbackWeight font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if txt == "" {
			return layout.Dimensions{}
		}
		return typeset.TextWeight(gtx, shaper, txt, style, fg, 2, fallbackWeight)
	}
}

// Returns nil when both CTAs are nil.
func ctaRowWidget(
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	primaryClick, secondaryClick *widget.Clickable,
) layout.Widget {
	if props.PrimaryCTA == nil && props.SecondaryCTA == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if props.PrimaryCTA != nil {
			children = append(children, layout.Rigid(primaryCTAWidget(shaper, props.PrimaryCTA.Title, tok, primaryClick)))
		}
		if props.PrimaryCTA != nil && props.SecondaryCTA != nil {
			children = append(children, layout.Rigid(pllayout.HSpacer(tok.spacing.S3)))
		}
		if props.SecondaryCTA != nil {
			children = append(children, layout.Rigid(secondaryCTAWidget(shaper, props.SecondaryCTA.Title, tok, secondaryClick)))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func primaryCTAWidget(shaper *text.Shaper, title string, tok resolvedTokens, click *widget.Clickable) layout.Widget {
	rendered := button.Render(shaper, title, tok.color, tok.spacing, tok.radius, tok.ctaTitle, tok.density, button.RenderState{})
	return func(gtx layout.Context) layout.Dimensions {
		cgtx := ctaGtx(gtx, shaper, title, tok)
		if click == nil {
			return rendered(cgtx)
		}
		return click.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(title).Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			dims := rendered(gtx)
			pointershape.OverSize(gtx.Ops, dims.Size, pointer.CursorPointer)
			return dims
		})
	}
}

// The Secondary CTA is the platform's ordinary push button beside the
// default action, components/button's Tonal, so the pair is the two buttons
// a dialog draws rather than one button and a hand-painted lookalike.
func secondaryCTAWidget(shaper *text.Shaper, title string, tok resolvedTokens, click *widget.Clickable) layout.Widget {
	draw := button.Render(shaper, title, tok.color, tok.spacing, tok.radius, tok.ctaTitle, tok.density,
		button.RenderState{Emphasis: button.Tonal, Surface: tok.color.ControlBackground})
	return func(gtx layout.Context) layout.Dimensions {
		cgtx := ctaGtx(gtx, shaper, title, tok)
		if click == nil {
			return draw(cgtx)
		}
		return click.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(title).Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			dims := draw(gtx)
			pointershape.OverSize(gtx.Ops, dims.Size, pointer.CursorPointer)
			return dims
		})
	}
}

// [ctaIntrinsicWidth] is the floor, so the two CTAs, both components/button
// visuals that fill their Max.X, share a deterministic footprint inside the
// CTA row. Title + 2×PaddingX applies when the title needs more than that,
// so no CTA is ever ellipsised by its own cell. The row's available width
// caps both: a title too long for the hero still truncates, but only
// against the hero, never against a constant.
func ctaGtx(gtx layout.Context, shaper *text.Shaper, title string, tok resolvedTokens) layout.Context {
	avail := gtx.Constraints.Max.X

	w := gtx.Dp(ctaIntrinsicWidth)
	if need := typeset.LineWidth(gtx, shaper, title, tok.ctaTitle, font.Normal) + 2*gtx.Dp(unit.Dp(tok.density.PaddingX)); need > w {
		w = need
	}
	if avail > 0 && w > avail {
		w = avail
	}

	gtx.Constraints.Min = image.Point{}
	if w < gtx.Constraints.Max.X || gtx.Constraints.Max.X == 0 {
		gtx.Constraints.Max.X = w
	}
	return gtx
}
