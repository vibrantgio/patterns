package pricing

import (
	"image"
	"image/color"
	"math"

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
	"github.com/vibrantgio/components/badge"
	"github.com/vibrantgio/components/button"
	pllayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/patterns/internal/surface"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Title is the button's title and seeds its accessibility name.
type CTA struct {
	Title   string
	OnClick func(gtx layout.Context)
}

type Tier struct {
	Name string

	Price string

	Cadence string

	// Each entry is drawn with a leading checkmark.
	Features []string

	// A nil CTA omits the button.
	CTA *CTA

	// The recommended tier is drawn as a card, raised a step on the content the
	// other tiers divide, with a "Popular" badge on its name row.
	Recommended bool
}

type Props struct {
	// Length 0 renders an empty row; length 1 renders a single full-width tier.
	Tiers []Tier

	// Leave Shaper nil to shape with the theme's shaper. A shaper is not safe to
	// use from two goroutines; Gio lays every layout.Widget out on the one
	// goroutine that runs the event loop, which is what makes sharing it correct.
	Shaper *text.Shaper
}

type resolvedTokens struct {
	color    tokens.PlatformColors
	spacing  tokens.SpacingScale
	radius   tokens.RadiusScale
	popular  tokens.TextStyle // the badge's role, at the density
	name     tokens.TextStyle
	price    tokens.TextStyle
	body     tokens.TextStyle // the cadence suffix and the features
	ctaTitle tokens.TextStyle
	density  tokens.Density // the CTA's height and inner padding
	shaper   *text.Shaper   // nil in the Render path
}

// CTA click state survives across emissions: one widget.Clickable per tier is
// allocated once per subscription inside the rx.Defer scope.
func Pricing(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest5(t.Platform, t.Spacing, t.Radius, t.Typography, t.Density),
			func(n rx.Tuple5[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography, tokens.Density]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:    n.First,
					spacing:  n.Second,
					radius:   n.Third,
					popular:  badge.Style(typ, n.Fifth),
					name:     typ.Title2,
					price:    typ.Title1,
					body:     typ.Callout,
					ctaTitle: typ.SystemFont,
					density:  n.Fifth,
					shaper:   typ.Shaper(),
				}
			},
		)
	})

	return rx.Defer(func() rx.Observable[layout.Widget] {
		clicks := make([]widget.Clickable, len(props.Tiers))

		return rx.Map(resolved, func(tok resolvedTokens) layout.Widget {
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}
			return func(gtx layout.Context) layout.Dimensions {
				for i := range props.Tiers {
					tier := &props.Tiers[i]
					if tier.CTA != nil && tier.CTA.OnClick != nil && clicks[i].Clicked(gtx) {
						tier.CTA.OnClick(gtx)
					}
				}
				return drawPricing(gtx, shaper, props, tok, clicks)
			}
		})
	})
}

// Golden tests and static pictures call Render; production code calls
// Pricing. The CTAs render as inert visuals.
//
// A pattern that uses more than one role takes the whole tokens.Typography
// rather than a role's tokens.TextStyle each: the roles it picks stay its own
// business, as they are on the live path.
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
		popular:  badge.Style(typo, d),
		name:     typo.Title2,
		price:    typo.Title1,
		body:     typo.Callout,
		ctaTitle: typo.SystemFont,
		density:  d,
	}
	return func(gtx layout.Context) layout.Dimensions {
		return drawPricing(gtx, shaper, props, tok, nil)
	}
}

func drawPricing(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	clicks []widget.Clickable,
) layout.Dimensions {
	if len(props.Tiers) == 0 {
		return layout.Dimensions{}
	}
	// The Flex row's own Size.Y is constrained to the incoming Min and cannot be
	// the source of the tallest tier's height: an Exact frame would stretch every
	// tier to the window.
	rec := op.Record(gtx.Ops)
	_, maxH := layoutTiers(gtx, shaper, props, tok, clicks, 0)
	rec.Stop()
	dims, _ := layoutTiers(gtx, shaper, props, tok, clicks, maxH)
	return dims
}

func layoutTiers(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	clicks []widget.Clickable,
	minCardH int,
) (layout.Dimensions, int) {
	gap := pllayout.HSpacer(tok.spacing.S4)
	children := make([]layout.FlexChild, 0, 2*len(props.Tiers)-1)
	maxH := 0
	for i := range props.Tiers {
		if i > 0 {
			children = append(children, layout.Rigid(gap))
		}
		i := i
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			// Flex forwards the parent's cross-axis Min, and an Exact frame would
			// stretch every tier to the window.
			if minCardH > 0 {
				gtx.Constraints.Min.Y = minCardH
				if gtx.Constraints.Max.Y < minCardH {
					gtx.Constraints.Max.Y = minCardH
				}
			} else {
				gtx.Constraints.Min.Y = 0
			}
			var click *widget.Clickable
			if i < len(clicks) {
				click = &clicks[i]
			}
			d := drawTier(gtx, shaper, props.Tiers[i], tok, click)
			if d.Size.Y > maxH {
				maxH = d.Size.Y
			}
			return d
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, children...), maxH
}

// Every colour a tier lays over its own fill asks here, so what a tier paints
// and what is read on it cannot drift apart.
func tierFill(c tokens.PlatformColors, tier Tier) color.NRGBA {
	if tier.Recommended {
		return c.CardFill
	}
	return c.ControlBackground
}

func drawTier(
	gtx layout.Context,
	shaper *text.Shaper,
	tier Tier,
	tok resolvedTokens,
	click *widget.Clickable,
) layout.Dimensions {
	pad := gtx.Dp(unit.Dp(tok.spacing.S5))
	width := gtx.Constraints.Max.X
	minH := gtx.Constraints.Min.Y

	inner := typeset.WithFill(gtx, tierFill(tok.color, tier))
	inner.Constraints.Min = image.Point{}
	inner.Constraints.Max.X = max(0, width-2*pad)
	if minH > 2*pad {
		innerH := minH - 2*pad
		inner.Constraints.Min.Y = innerH
		inner.Constraints.Max.Y = innerH
	} else {
		inner.Constraints.Max.Y = math.MaxInt32
	}

	macro := op.Record(gtx.Ops)
	innerDims := drawTierContent(inner, shaper, tier, tok, click)
	contentCall := macro.Stop()

	height := innerDims.Size.Y + 2*pad
	if height < minH {
		height = minH
	}
	r := gtx.Dp(unit.Dp(tok.radius.Lg))
	bounds := image.Rectangle{Max: image.Pt(width, height)}
	if tier.Recommended {
		surface.Card(gtx, bounds, r, tok.color.CardFill)
	} else {
		surface.Group(gtx, bounds, r, vgcolor.Flatten(tok.color.Separator, tok.color.ControlBackground))
	}

	off := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	contentCall.Add(gtx.Ops)
	off.Pop()

	return layout.Dimensions{Size: image.Pt(width, height)}
}

func drawTierContent(
	gtx layout.Context,
	shaper *text.Shaper,
	tier Tier,
	tok resolvedTokens,
	click *widget.Clickable,
) layout.Dimensions {
	var top []layout.Widget
	top = append(top, nameRowWidget(shaper, tier, tok))
	top = append(top, priceRowWidget(shaper, tier.Price, tier.Cadence, tier, tok))
	for _, f := range tier.Features {
		top = append(top, featureRowWidget(shaper, f, tier, tok))
	}

	gap := tok.spacing.S3
	if tier.CTA != nil {
		top = append(top, ctaWidget(shaper, tier.CTA, tier, tok, click))
	}
	if tier.CTA == nil || gtx.Constraints.Min.Y <= 0 {
		return spacedCol(gtx, top, gap)
	}
	// The S3 above the CTA is the minimum gap, already in spacedCol's last slot,
	// so the extra space goes above that gap.
	head, cta := top[:len(top)-1], top[len(top)-1]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return spacedCol(gtx, head, gap)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, gtx.Constraints.Min.Y)}
		}),
		layout.Rigid(pllayout.VSpacer(gap)),
		layout.Rigid(cta),
	)
}

func spacedCol(gtx layout.Context, ws []layout.Widget, gap float32) layout.Dimensions {
	if len(ws) == 0 {
		return layout.Dimensions{}
	}
	spaced := make([]layout.Widget, 0, 2*len(ws)-1)
	for i, w := range ws {
		if i > 0 {
			spaced = append(spaced, pllayout.VSpacer(gap))
		}
		spaced = append(spaced, w)
	}
	return pllayout.Col(gtx, spaced...)
}

// Aligned on the baseline rather than the middle: Title2 and the badge's
// label role have boxes of different heights around different faces, and
// centring the boxes puts the two runs of text three pixels apart. The badge
// reports its title's baseline so that it can be asked.
func nameRowWidget(shaper *text.Shaper, tier Tier, tok resolvedTokens) layout.Widget {
	name := tierNameWidget(shaper, tier.Name, tier, tok)
	if !tier.Recommended {
		return name
	}
	mark := popularBadgeWidget(shaper, tier, tok)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(name),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}),
			layout.Rigid(pllayout.HSpacer(tok.spacing.S2)),
			layout.Rigid(mark),
		)
	}
}

// No status, because the card's own raise is what recommends the tier: a
// badge indicating Success on top of it would say it twice, in a vocabulary
// that means something else.
func popularBadgeWidget(shaper *text.Shaper, tier Tier, tok resolvedTokens) layout.Widget {
	return badge.Render(shaper, "Popular", nil, badge.Neutral, tok.color, tok.spacing,
		tok.radius, tok.popular, badge.RenderState{Surface: tierFill(tok.color, tier)})
}

func tierNameWidget(shaper *text.Shaper, name string, tier Tier, tok resolvedTokens) layout.Widget {
	return textWidget(shaper, name, vgcolor.Flatten(tok.color.Label, tierFill(tok.color, tier)), tok.name, font.SemiBold)
}

// Cross-axis Alignment.End approximates baseline alignment for the price
// next to its smaller cadence suffix.
func priceRowWidget(shaper *text.Shaper, price, cadence string, tier Tier, tok resolvedTokens) layout.Widget {
	fill := tierFill(tok.color, tier)
	return func(gtx layout.Context) layout.Dimensions {
		priceW := textWidget(shaper, price, vgcolor.Flatten(tok.color.Label, fill), tok.price, font.SemiBold)
		cadenceW := textWidget(shaper, cadence, vgcolor.Flatten(tok.color.SecondaryLabel, fill), tok.body, font.Normal)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(priceW),
			layout.Rigid(pllayout.HSpacer(tok.spacing.S1)),
			layout.Rigid(cadenceW),
		)
	}
}

func featureRowWidget(shaper *text.Shaper, feature string, tier Tier, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(checkmarkWidget(tier, tok)),
			layout.Rigid(pllayout.HSpacer(tok.spacing.S2)),
			layout.Rigid(textWidget(shaper, feature, vgcolor.Flatten(tok.color.Label, tierFill(tok.color, tier)), tok.body, font.Normal)),
		)
	}
}

func checkmarkWidget(tier Tier, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		box := gtx.Dp(unit.Dp(tok.spacing.S4))
		stroke := float32(gtx.Dp(unit.Dp(2)))
		s := float32(box)

		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(s*0.2, s*0.55))
		path.LineTo(f32.Pt(s*0.45, s*0.8))
		path.LineTo(f32.Pt(s*0.8, s*0.25))
		// A checkmark carries meaning by itself, so it is the platform's accent, the
		// colour the platform marks an affirmative with, and not a tint of the tier's
		// fill.
		paint.FillShape(gtx.Ops, tok.color.ControlAccent, clip.Stroke{
			Path:  path.End(),
			Width: stroke,
		}.Op())
		return layout.Dimensions{Size: image.Pt(box, box)}
	}
}

func ctaWidget(shaper *text.Shaper, cta *CTA, tier Tier, tok resolvedTokens, click *widget.Clickable) layout.Widget {
	rendered := button.Render(shaper, cta.Title, tok.color, tok.spacing, tok.radius, tok.ctaTitle, tok.density,
		button.RenderState{Surface: tierFill(tok.color, tier)})
	return func(gtx layout.Context) layout.Dimensions {
		if click == nil {
			return rendered(gtx)
		}
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(cta.Title).Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			dims := rendered(gtx)
			pointershape.OverSize(gtx.Ops, dims.Size, pointer.CursorPointer)
			return dims
		})
	}
}

// Empty text collapses to zero dimensions so adjacent section gaps are the
// only vertical contribution.
func textWidget(shaper *text.Shaper, txt string, fg color.NRGBA, style tokens.TextStyle, fallbackWeight font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if txt == "" {
			return layout.Dimensions{}
		}
		return typeset.TextWeight(gtx, shaper, txt, style, fg, 1, fallbackWeight)
	}
}
