package testimonial

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	pllayout "github.com/vibrantgio/components/layout"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

type Variant int

const (
	// The zero Variant value is Single so a caller that forgets to set
	// Props.Variant still gets a sensible layout.
	Single Variant = iota
	// Grid does not collapse to a vertical stack on a narrow viewport: render it
	// at a width that fits the cells, or adopt a caller-side breakpoint.
	Grid
)

type Item struct {
	// An empty quote collapses to zero height.
	Quote string

	AuthorName string

	AuthorRole string

	// Nil draws a circular placeholder containing the first letter of AuthorName
	// instead.
	AuthorAvatar layout.Widget
}

type Props struct {
	Variant Variant

	// In Single mode only Items[0] is rendered; an empty slice collapses to zero
	// dimensions.
	Items []Item

	// Leave Shaper nil to shape with the theme's shaper. A shaper is not safe to
	// use from two goroutines; Gio lays every layout.Widget out on the one
	// goroutine that runs the event loop, which is what makes sharing it correct.
	Shaper *text.Shaper
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	quote   tokens.TextStyle // the Body role
	body    tokens.TextStyle // the Callout role (author name, placeholder letter)
	small   tokens.TextStyle // the Subheadline role (author role)
	shaper  *text.Shaper     // the theme's shaper; nil in the Render path
}

func Testimonial(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest4(t.Platform, t.Spacing, t.Radius, t.Typography),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					radius:  n.Third,
					quote:   typ.Body,
					body:    typ.Callout,
					small:   typ.Subheadline,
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
			return drawTestimonial(gtx, shaper, props, tok)
		}
	})
}

// Golden tests and static pictures call Render; production code calls
// Testimonial.
//
// A pattern that uses more than one role takes the whole tokens.Typography
// rather than a role's tokens.TextStyle each: the roles it picks stay its own
// business, as they are on the live path. There is no density parameter: a
// testimonial card sizes no control.
func Render(
	shaper *text.Shaper,
	props Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	typo tokens.Typography,
) layout.Widget {
	tok := resolvedTokens{
		color:   colors,
		spacing: sp,
		radius:  rad,
		quote:   typo.Body,
		body:    typo.Callout,
		small:   typo.Subheadline,
	}
	return func(gtx layout.Context) layout.Dimensions {
		return drawTestimonial(gtx, shaper, props, tok)
	}
}

func drawTestimonial(gtx layout.Context, shaper *text.Shaper, props Props, tok resolvedTokens) layout.Dimensions {
	if len(props.Items) == 0 {
		return layout.Dimensions{}
	}
	switch props.Variant {
	case Grid:
		return drawGrid(gtx, shaper, props.Items, tok)
	default:
		return drawSingle(gtx, shaper, props.Items[0], tok)
	}
}

func drawSingle(gtx layout.Context, shaper *text.Shaper, item Item, tok resolvedTokens) layout.Dimensions {
	pad := unit.Dp(tok.spacing.S6)
	return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return drawCard(gtx, shaper, item, tok)
	})
}

func drawGrid(gtx layout.Context, shaper *text.Shaper, items []Item, tok resolvedTokens) layout.Dimensions {
	gap := pllayout.HSpacer(tok.spacing.S4)
	children := make([]layout.FlexChild, 0, 2*len(items)-1)
	for i := range items {
		if i > 0 {
			children = append(children, layout.Rigid(gap))
		}
		item := items[i]
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return drawCard(gtx, shaper, item, tok)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, children...)
}

func drawCard(gtx layout.Context, shaper *text.Shaper, item Item, tok resolvedTokens) layout.Dimensions {
	pad := gtx.Dp(unit.Dp(tok.spacing.S5))
	width := gtx.Constraints.Max.X

	inner := typeset.WithFill(gtx, tok.color.CardFill)
	inner.Constraints.Min = image.Point{}
	inner.Constraints.Max.X = max(0, width-2*pad)
	inner.Constraints.Max.Y = math.MaxInt32

	macro := op.Record(gtx.Ops)
	innerDims := drawCardContent(inner, shaper, item, tok)
	contentCall := macro.Stop()

	height := innerDims.Size.Y + 2*pad
	r := gtx.Dp(unit.Dp(tok.radius.Lg))
	rrect := clip.RRect{Rect: image.Rectangle{Max: image.Pt(width, height)}, SE: r, SW: r, NE: r, NW: r}

	// A testimonial is a card, so it is drawn in the platform's box: one step of
	// fill from the content it stands on, no hairline and no shadow. The box's own
	// step of fill is the whole of what singles it out.
	paint.FillShape(gtx.Ops, tok.color.CardFill, rrect.Op(gtx.Ops))

	off := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	contentCall.Add(gtx.Ops)
	off.Pop()

	return layout.Dimensions{Size: image.Pt(width, height)}
}

func drawCardContent(gtx layout.Context, shaper *text.Shaper, item Item, tok resolvedTokens) layout.Dimensions {
	ws := []layout.Widget{
		quoteSymbolWidget(tok),
		quoteBodyWidget(shaper, item.Quote, tok),
		authorBlockWidget(shaper, item, tok),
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

func quoteSymbolWidget(tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		commaW := gtx.Dp(unit.Dp(tok.spacing.S3))
		gap := gtx.Dp(unit.Dp(tok.spacing.S1))
		h := gtx.Dp(unit.Dp(tok.spacing.S4))
		totalW := 2*commaW + gap

		var path clip.Path
		path.Begin(gtx.Ops)
		appendComma(&path, 0, 0, commaW, h)
		appendComma(&path, commaW+gap, 0, commaW, h)
		// The opening quotation mark is decoration, not a mark carrying
		// meaning, so it is set at the platform's third label strength over
		// the card's own fill rather than in the accent.
		paint.FillShape(gtx.Ops, vgcolor.Flatten(tok.color.TertiaryLabel, tok.color.CardFill), clip.Outline{Path: path.End()}.Op())

		return layout.Dimensions{Size: image.Pt(totalW, h)}
	}
}

func appendComma(path *clip.Path, x, y, w, h int) {
	fx, fy := float32(x), float32(y)
	fw, fh := float32(w), float32(h)
	path.MoveTo(f32.Pt(fx, fy))
	path.LineTo(f32.Pt(fx+fw, fy))
	path.LineTo(f32.Pt(fx+fw, fy+fh*0.55))
	path.LineTo(f32.Pt(fx+fw*0.3, fy+fh))
	path.LineTo(f32.Pt(fx, fy+fh*0.55))
	path.Close()
}

// The quote wraps to up to four lines, so longer testimonials remain readable
// without growing the card unboundedly.
func quoteBodyWidget(shaper *text.Shaper, quote string, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if quote == "" {
			return layout.Dimensions{}
		}
		fg := vgcolor.Flatten(tok.color.Label, tok.color.CardFill)
		return typeset.Text(gtx, shaper, quote, tok.quote, fg, 4)
	}
}

func authorBlockWidget(shaper *text.Shaper, item Item, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(avatarWidget(shaper, item, tok)),
			layout.Rigid(pllayout.HSpacer(tok.spacing.S3)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return pllayout.Col(gtx,
					textWidget(shaper, item.AuthorName, vgcolor.Flatten(tok.color.Label, tok.color.CardFill), tok.body, font.SemiBold),
					textWidget(shaper, item.AuthorRole, vgcolor.Flatten(tok.color.SecondaryLabel, tok.color.CardFill), tok.small, font.Normal),
				)
			}),
		)
	}
}

func avatarWidget(shaper *text.Shaper, item Item, tok resolvedTokens) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(unit.Dp(tok.spacing.S8))
		box := image.Pt(size, size)
		if item.AuthorAvatar != nil {
			cgtx := gtx
			cgtx.Constraints = layout.Exact(box)
			defer clip.UniformRRect(image.Rectangle{Max: box}, size/2).Push(gtx.Ops).Pop()
			item.AuthorAvatar(cgtx)
			return layout.Dimensions{Size: box}
		}
		drawPlaceholder(gtx, shaper, item.AuthorName, size, tok)
		return layout.Dimensions{Size: box}
	}
}

// The circle is hollow, so the surface on both sides of its line is the card's
// own fill, which is what the platform's separator is flattened onto.
func drawPlaceholder(gtx layout.Context, shaper *text.Shaper, name string, size int, tok resolvedTokens) {
	r := size / 2
	stroke := float32(gtx.Dp(unit.Dp(1)))
	circle := clip.RRect{Rect: image.Rectangle{Max: image.Pt(size, size)}, SE: r, SW: r, NE: r, NW: r}
	paint.FillShape(gtx.Ops, vgcolor.Flatten(tok.color.Separator, tok.color.CardFill), clip.Stroke{Path: circle.Path(gtx.Ops), Width: stroke}.Op())
	if name == "" {
		return
	}
	first, _ := utf8.DecodeRuneInString(name)
	if first == utf8.RuneError {
		return
	}
	letter := string(first)

	letterGtx := gtx
	letterGtx.Constraints = layout.Constraints{Max: image.Pt(size, size)}
	mLetter := op.Record(gtx.Ops)
	letterDims := typeset.TextAligned(letterGtx, shaper, letter, tok.body,
		vgcolor.Flatten(tok.color.SecondaryLabel, tok.color.CardFill), 1, font.SemiBold, text.Middle)
	letterCall := mLetter.Stop()

	off := op.Offset(image.Pt((size-letterDims.Size.X)/2, (size-letterDims.Size.Y)/2)).Push(gtx.Ops)
	letterCall.Add(gtx.Ops)
	off.Pop()
}

// It goes through theme/typeset so the role's line height is the height of the
// line box. Empty text collapses to zero dimensions so adjacent section gaps
// are the only vertical contribution. A zero style weight falls back to
// fallbackWeight.
func textWidget(shaper *text.Shaper, txt string, fg color.NRGBA, style tokens.TextStyle, fallbackWeight font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if txt == "" {
			return layout.Dimensions{}
		}
		return typeset.TextWeight(gtx, shaper, txt, style, fg, 1, fallbackWeight)
	}
}
