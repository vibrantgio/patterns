package dialog

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/composite"
	pllayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/effects/depth"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

type Purpose int

const (
	PurposeDismissible Purpose = iota

	PurposeDecision
)

func (i Purpose) String() string {
	switch i {
	case PurposeDismissible:
		return "dismissible"
	case PurposeDecision:
		return "decision"
	}
	return fmt.Sprintf("purpose(%d)", int(i))
}

// The callbacks here are the KEYBOARD bindings, not the footer: the footer is
// still Props.Actions. List the same two actions in both places:
// Cancel and the primary action, in that order.
//
// A decision dialog needs at least one focusable action in ActionFocusTags.
// The dialog's key bindings are registered against the tags it holds focus
// with, so a decision that declares none is a dialog no key reaches.
type Decision struct {
	Confirm func(gtx layout.Context)

	// Destructive moves the Return binding to Cancel and nothing else: the
	// footer's own colours are the caller's to choose.
	Destructive bool

	// A nil Cancel falls back to Props.OnClose for Escape, so Escape always
	// leaves.
	Cancel func(gtx layout.Context)
}

// It returns nil when the destructive case has no Cancel to fall back to. Nil
// means Return does nothing: the dialog still claims the key, so it cannot
// fall through to a focused destructive button.
func (d Decision) DefaultAction() func(gtx layout.Context) {
	if d.Destructive {
		return d.Cancel
	}
	return d.Confirm
}

// Body and OnClose may both be nil; a nil entry in Actions is skipped. Title
// may be empty.
type Props struct {
	// A nil Open is treated as a constant false (dialog never opens).
	//
	// The dialog has no accelerator: the shortcut that opens a settings dialog has
	// to be live when no dialog exists. Bind it in app chrome with Gio's
	// key.ModShortcut, and send a message that sets the flag Open reads.
	Open rx.Observable[bool]

	Title   string
	Body    layout.Widget
	OnClose func(gtx layout.Context)

	Actions []layout.Widget

	Decision *Decision

	// A nil Arbiter gets this dialog a stack of its own, so it is always the
	// dialog in front of it.
	Arbiter *Arbiter

	// On a dismissible dialog, Escape and a scrim click still trigger OnClose
	// when the X is hidden. A decision dialog does not consult HideClose.
	//
	// Deprecated: a dialog that hides its X because its footer answers for it
	// is describing a decision dialog. Say so with Decision and get the inert
	// backdrop and the key bindings that belong with it; the X goes away on
	// its own. HideClose keeps working for dismissible dialogs that genuinely want no X.
	HideClose bool

	// It is how the BODY declares its own focusables, in the order it lays them
	// out. It is called every frame because a body's controls are often rebuilt
	// per open: a components TextField rebuilt on each open is a new editor with
	// a new tag. Its tags join the Tab cycle after the close button and before
	// ActionFocusTags, and the first one is the control the dialog opens with the
	// keyboard on. A body that declares none leaves the opening focus to the
	// first tag in the cycle: the close affordance on a dismissible dialog, the
	// first action on a decision.
	DynamicFocusTags func() []event.Tag

	// The two slices are independent: list a tag here only for an action that
	// takes keyboard focus, in the order it joins the Tab cycle. A nil entry is
	// skipped. A components/button action passes its caller-owned
	// *widget.Clickable here, which adds it to the Tab cycle with no doubled outer
	// ring.
	ActionFocusTags []event.Tag

	// A nil Shaper means the theme's shaper (Typography.Shaper()) for the title,
	// and the close button likewise falls back to the theme shaper. Set it only
	// when this instance must shape with a different shaper than the theme
	// provides.
	Shaper *text.Shaper
}

func (p Props) Purpose() Purpose {
	if p.Decision != nil {
		return PurposeDecision
	}
	return PurposeDismissible
}

func (p Props) showsClose() bool {
	return p.Purpose() == PurposeDismissible && !p.HideClose
}

// On a decision dialog dismissal is one of the answers, and a stray click
// must not give it.
func (p Props) dismissOnBackdrop() bool {
	return p.Purpose() == PurposeDismissible
}

func (p Props) onEscape() func(gtx layout.Context) {
	if p.Decision != nil && p.Decision.Cancel != nil {
		return p.Decision.Cancel
	}
	return p.OnClose
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	title   tokens.TextStyle
	shaper  *text.Shaper // nil in the Render path
}

// Compose the dialog into the tree unconditionally: the closed layout.Widget
// paints nothing. A dialog that is open but never laid out neither joins the
// stack nor covers anything, and one whose Open goes false while it is off the
// tree keeps its place until it is laid out again.
func Dialog(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	open := props.Open
	if open == nil {
		open = rx.Of(false)
	}

	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest4(t.Platform, t.Spacing, t.Radius, t.Typography),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					radius:  n.Third,
					title:   typ.Title2,
					shaper:  typ.Shaper(),
				}
			},
		)
	})

	return rx.Defer(func() rx.Observable[layout.Widget] {
		st := newState(props)

		// The dialog owns the close button's clickable (&st.closeClick) so the focus
		// trap stays keyed to a single tag and no doubled focus ring is drawn. Build
		// the button once here in the rx.Defer scope; never subscribe inside the
		// per-frame layout.Widget closure.
		closeBtn := rx.Of[layout.Widget](nil)
		if props.showsClose() {
			closeBtn = button.Button(th, button.Props{
				Icon:        crossIcon,
				Description: "Close",
				Emphasis:    button.Ghost,
				// The dialog's plane is the window background, which is also what a button
				// assumes when it is told no surface, so a borderless close X lays its press
				// overlay onto the right fill without being told.
				Clickable: &st.closeClick,
				OnClick:   props.OnClose,
				// A nil Shaper lets the button default to the theme's shaper on its own.
				Shaper: props.Shaper,
			})
		}

		inputs := rx.CombineLatest3(resolved, open, closeBtn)

		return rx.Map(inputs, func(next rx.Tuple3[resolvedTokens, bool, layout.Widget]) layout.Widget {
			tok, openNow, closeW := next.First, next.Second, next.Third

			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}

			return func(gtx layout.Context) layout.Dimensions {
				live := st.track(openNow)
				if !openNow {
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}
				return drawDialog(gtx, shaper, props, tok, st, live, closeW)
			}
		})
	})
}

// open=false renders nothing: the result consumes the constraints but paints
// no pixels. d is the density the close button draws at, the one thing density
// sizes here.
func Render(
	shaper *text.Shaper,
	props Props,
	open bool,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	title tokens.TextStyle,
	d tokens.Density,
) layout.Widget {
	tok := resolvedTokens{color: colors, spacing: sp, radius: rad, title: title}
	st := newState(props)
	// The close affordance renders through button.RenderIcon so goldens stay
	// text-free and deterministic.
	var closeW layout.Widget
	if props.showsClose() {
		closeW = button.RenderIcon(crossIcon, colors, sp, rad, d, button.RenderState{Emphasis: button.Ghost, Surface: colors.WindowBackground})
	}
	return func(gtx layout.Context) layout.Dimensions {
		if !open {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		return drawDialog(gtx, shaper, props, tok, st, false, closeW)
	}
}

// Its address is the dialog's identity inside the Arbiter.
type dialogState struct {
	arb *Arbiter
	// pushed is the edge over Open: one opening buys one push, and the matching
	// pop is exact because of it.
	pushed           bool
	wantInitialFocus bool

	// Stable tags so the router can route events across frames. The close
	// button's clickable doubles as its focus tag.
	scrimTag   int
	surfaceTag int
	closeClick widget.Clickable
}

func newState(props Props) *dialogState {
	arb := props.Arbiter
	if arb == nil {
		arb = NewArbiter()
	}
	return &dialogState{arb: arb}
}

// Dialogs behind the front one keep painting and get false: live gates
// event.Op registration and key draining, never drawing. The emitted
// layout.Widget is re-invoked every frame until the next emission replaces it,
// so st.pushed guards both transitions and each runs exactly once.
func (st *dialogState) track(open bool) bool {
	switch {
	case open && !st.pushed:
		st.pushed = true
		st.wantInitialFocus = true
		st.arb.push(st)
	case !open && st.pushed:
		st.pushed = false
		st.arb.pop(st)
	}
	return open && st.arb.isTop(st)
}

func focusCount(props Props) int {
	n := 0
	if props.showsClose() {
		n = 1
	}
	for _, t := range props.ActionFocusTags {
		if t != nil {
			n++
		}
	}
	return n
}

func drawDialog(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	st *dialogState,
	live bool,
	closeWidget layout.Widget,
) layout.Dimensions {
	frame := gtx.Constraints.Max
	r := gtx.Dp(unit.Dp(dialogCornerDp))
	gap := gtx.Dp(unit.Dp(tok.spacing.S3))

	// The default action is drained BEFORE the footer lays out. Gio delivers a
	// key event to the first caller whose filter matches and then removes it from
	// the queue, and a focused widget.Clickable filters Return on its own tag, so
	// whoever asks first wins. So Return activates the default action whatever
	// holds focus, while Space activates the focused control.
	if live {
		processDefaultAction(gtx, props, st)
	}

	// Everything the dialog paints goes into one macro handed to op.Defer, so
	// the scrim and the surface land above every operation the window's content
	// recorded, the deferred ones included. Deferred ops run in the order they were
	// deferred and the dialog is laid out after the page it interrupts, so it
	// lands above them.
	//
	// Only the painting moves. The content is laid out into its own macro before
	// this one is recorded, so stateful components process their events exactly
	// once, and processInput drains this frame's events after the defer.
	floating := op.Record(gtx.Ops)

	// The scrim is composited over the page rather than handed to Gio as a
	// coverage: the page is mixed content, so there is no one fill to flatten the
	// scrim onto.
	scrimRect := image.Rectangle{Max: frame}
	scrimClip := clip.Rect(scrimRect).Push(gtx.Ops)
	composite.Flatten(gtx, scrimRect, tok.color.Scrim)
	if live {
		event.Op(gtx.Ops, &st.scrimTag)
	}
	scrimClip.Pop()

	// The content is laid out once into a macro, because stateful components
	// process their events exactly once; the surface is sized to the recorded dims
	// and the macro is replayed inside it.
	surfW := clampInt(frame.X*3/4, gtx.Dp(unit.Dp(180)), gtx.Dp(unit.Dp(560)))
	if surfW > frame.X {
		surfW = frame.X
	}
	// 560 dp so tall forms, such as an alert plus four fields plus actions, fit
	// before the overflow clip engages.
	maxH := clampInt(frame.Y*3/4, gtx.Dp(unit.Dp(120)), gtx.Dp(unit.Dp(560)))
	if maxH > frame.Y {
		maxH = frame.Y
	}
	inset := gtx.Dp(unit.Dp(tok.spacing.S5))
	colW := surfW - 2*inset

	// The content and the footer's band are laid out before the surface's
	// position is known, because the surface's height is the content's. A
	// floating surface in them is therefore recorded in a Surfaces of their own
	// and placed in the available room once the surface is placed.
	collect := attachment.HasSurfaces(gtx) || attachment.HasAvailableRoom(gtx)
	var contentSurfaces, bandSurfaces *attachment.Surfaces

	gtx = typeset.WithFill(gtx, tok.color.WindowBackground)

	// The decision footer's band is laid out before the content so the room left
	// for the content is what the band does not take. Its actions are stateful
	// components, so it is laid out ONCE into a macro and replayed where the band
	// lands.
	footer := footerWidget(props, tok)
	hairline, air, bandH := 0, 0, 0
	var band op.CallOp
	var bandDims layout.Dimensions
	if footer != nil {
		hairline = max(gtx.Dp(footerHairlineDp), 1)
		air = gtx.Dp(unit.Dp(footerAirDp))
		bandGtx := gtx
		if collect {
			bandGtx, bandSurfaces = attachment.WithSurfaces(gtx)
		}
		bandGtx.Constraints = layout.Constraints{
			Min: image.Pt(colW, 0),
			Max: image.Pt(colW, maxH),
		}
		bandMacro := op.Record(gtx.Ops)
		bandDims = footer(bandGtx)
		band = bandMacro.Stop()
		bandH = air + bandDims.Size.Y + inset
	}

	below := inset
	if footer != nil {
		below = gap + hairline + bandH
	}

	contentGtx := gtx
	if collect {
		contentGtx, contentSurfaces = attachment.WithSurfaces(gtx)
	}
	contentGtx.Constraints = layout.Constraints{
		Min: image.Pt(colW, 0),
		Max: image.Pt(colW, maxH-inset-below),
	}
	contentMacro := op.Record(gtx.Ops)
	contentDims := drawSurfaceContents(contentGtx, shaper, props, tok, gap, closeWidget)
	content := contentMacro.Stop()

	surfH := clampInt(contentDims.Size.Y+inset+below, gtx.Dp(unit.Dp(120)), maxH)
	surfPos := image.Pt((frame.X-surfW)/2, (frame.Y-surfH)/2)

	// The surface is registered as a pointer absorber so presses on its area do
	// not reach the scrim and dismiss the dialog.
	off := op.Offset(surfPos).Push(gtx.Ops)
	surfRRect := clip.RRect{Rect: image.Rectangle{Max: image.Pt(surfW, surfH)}, SE: r, SW: r, NE: r, NW: r}
	castShadow(gtx, image.Rectangle{Max: image.Pt(surfW, surfH)}, r, tok.color)
	paint.FillShape(gtx.Ops, tok.color.WindowBackground, surfRRect.Op(gtx.Ops))

	if live {
		absorbClip := clip.Rect{Max: image.Pt(surfW, surfH)}.Push(gtx.Ops)
		event.Op(gtx.Ops, &st.surfaceTag)
		absorbClip.Pop()
	}

	contentClip := clip.Rect{Max: image.Pt(surfW, surfH)}.Push(gtx.Ops)
	contentOff := op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	contentOff.Pop()
	contentClip.Pop()
	contentOff = op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
	attachment.PlaceSurfacesAt(gtx, contentSurfaces, surfPos.Add(image.Pt(inset, inset)))
	contentOff.Pop()

	// The line is the sheet's and runs its full width, so it is drawn here rather
	// than inside the inset column; the band's actions keep the column's trailing
	// edge.
	if footer != nil {
		bandTop := surfH - bandH
		lineTop := bandTop - hairline
		paint.FillShape(gtx.Ops, vgcolor.Flatten(tok.color.Separator, tok.color.WindowBackground),
			clip.Rect(image.Rect(0, lineTop, surfW, bandTop)).Op())
		bandOff := op.Offset(image.Pt(inset, bandTop+air)).Push(gtx.Ops)
		band.Add(gtx.Ops)
		attachment.PlaceSurfacesAt(gtx, bandSurfaces, surfPos.Add(image.Pt(inset, bandTop+air)))
		bandOff.Pop()
	}
	off.Pop()

	op.Defer(gtx.Ops, floating.Stop())

	if live {
		processInput(gtx, props, st)
	}

	return layout.Dimensions{Size: frame}
}

func drawSurfaceContents(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	gap int,
	closeWidget layout.Widget,
) layout.Dimensions {
	children := []attachment.PlacedChild{
		attachment.PlacedRigid(headerWidget(shaper, props, tok, closeWidget)),
		attachment.PlacedRigid(spacerV(gap)),
	}
	if props.Body != nil {
		children = append(children, attachment.PlacedRigid(props.Body))
	}
	return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Vertical}, children...)
}

func headerWidget(shaper *text.Shaper, props Props, tok resolvedTokens, closeWidget layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		titleFlex := attachment.PlacedFlexed(1, func(gtx layout.Context) layout.Dimensions {
			if props.Title == "" {
				// Empty title contributes no height; the Rigid close button
				// drives the header row height via Middle alignment.
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}
			fg := vgcolor.Flatten(tok.color.Label, tok.color.WindowBackground)
			// SemiBold is the fallback so a size-only style still draws the
			// title's emphasis against the body.
			return typeset.TextWeight(gtx, shaper, props.Title, tok.title, fg, 1, font.SemiBold)
		})
		if closeWidget == nil {
			return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, titleFlex)
		}
		closeFlex := attachment.PlacedRigid(closeWidget)
		return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, titleFlex, closeFlex)
	}
}

// MEASURED, save-dialog-{light,dark}.png, the stored reference's "What the
// dialog captures measure": the platform's minimum for a dialog button.
//
// It is a budget and not a cap: a title that does not fit widens its button by
// the title's own measure alone, components/button reporting the wider box
// rather than eliding into this one.
const dialogButtonWDp = 74

// MEASURED, save-dialog-{light,dark}.png, the stored reference's "What the
// sheet's own hairlines measure".
const footerHairlineDp = 1

// MEASURED, save-dialog-{light,dark}.png, the stored reference's "What the
// sheet's own hairlines measure": 21 clear rows between the line and the
// buttons. The band is this air, the row's own height and the S5 inset, so it
// follows the density down with the control.
const footerAirDp = 21

// It returns nil when there are no non-nil actions. The row draws nothing of
// its own: the hairline above it and the band it stands in are the surface's,
// drawn by drawDialog at the sheet's own width, because the line runs edge to
// edge and the row does not.
func footerWidget(props Props, tok resolvedTokens) layout.Widget {
	any := false
	for _, a := range props.Actions {
		if a != nil {
			any = true
			break
		}
	}
	if !any {
		return nil
	}
	gap := tok.spacing.S2

	return func(gtx layout.Context) layout.Dimensions {
		btnW := gtx.Dp(unit.Dp(dialogButtonWDp))
		// The right-alignment filler must claim NO cross-axis height: with a
		// content-sized surface the row's Max.Y is all remaining space, and a
		// Constraints.Max-sized filler would inflate the footer to fill it.
		filler := func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
		}
		children := []attachment.PlacedChild{attachment.PlacedFlexed(1, filler)}
		first := true
		for _, a := range props.Actions {
			a := a
			if a == nil {
				continue
			}
			if !first {
				children = append(children, attachment.PlacedRigid(pllayout.HSpacer(gap)))
			}
			first = false
			children = append(children, attachment.PlacedRigid(actionBox(a, btnW)))
		}
		return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}, children...)
	}
}

// The box is stated as the MAXIMUM alone, the minimum released, because a
// components/button fills the width it is given: a minimum of wPx would let
// the flex hand it the whole row.
func actionBox(a layout.Widget, wPx int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		if wPx < gtx.Constraints.Max.X {
			gtx.Constraints.Max.X = wPx
		}
		return a(gtx)
	}
}

func processInput(gtx layout.Context, props Props, st *dialogState) {
	// Drain FocusFilter events for each focus tag so the router retains focus
	// when set, mirroring components/layout.FocusGroup.Update.
	tags, bodyFirst := focusTags(props, st)
	for _, tag := range tags {
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
				break
			}
		}
	}

	if st.wantInitialFocus {
		// The cycle can be empty (HideClose with no action tags and no body
		// tags) — nothing to focus then, but never panic.
		if tag := initialFocus(tags, bodyFirst); tag != nil {
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		st.wantInitialFocus = false
	}

	// A decision dialog drains the scrim's presses so they reach nothing behind
	// the scrim, and answers none of them.
	dismiss := props.dismissOnBackdrop()
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &st.scrimTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press && dismiss {
			fire(gtx, props.OnClose)
		}
	}

	// Drain surface presses so they are not re-dispatched anywhere else.
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &st.surfaceTag, Kinds: pointer.Press}); !ok {
			break
		}
	}

	// The close button drains its own Clicked() and invokes props.OnClose via its
	// OnClick. The dialog must NOT also check st.closeClick.Clicked here: the
	// button has already consumed the event, so this check would always be false.

	// The Escape filter is registered against every dialog focus tag so the event
	// fires whenever any dialog element has focus.
	escape := props.onEscape()
	for _, tag := range tags {
		for {
			e, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				fire(gtx, escape)
			}
		}
	}

	// Tab / Shift+Tab focus cycling among dialog tags. Registering the
	// filter with Focus: tag traps Tab before the router's default
	// MoveFocus advances focus to background content.
	curIdx := currentFocusIdx(gtx, tags)
	for i, tag := range tags {
		for {
			e, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				dir := 1
				if ke.Modifiers.Contain(key.ModShift) {
					dir = -1
				}
				n := len(tags)
				if n == 0 {
					continue
				}
				base := curIdx
				if base < 0 {
					base = i
				}
				nextIdx := (base + dir + n) % n
				gtx.Execute(key.FocusCmd{Tag: tags[nextIdx]})
				curIdx = nextIdx
			}
		}
	}
}

// The claim holds even when Decision.DefaultAction is nil, the
// destructive-primary case with no Cancel. Letting Return fall through there
// would hand it to whichever footer button has focus, and on a "Discard
// changes?" dialog that is the destruction Return must never reach.
func processDefaultAction(gtx layout.Context, props Props, st *dialogState) {
	if props.Decision == nil {
		return
	}
	act := props.Decision.DefaultAction()
	tags, _ := focusTags(props, st)
	for _, tag := range tags {
		for {
			e, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameReturn},
				key.Filter{Focus: tag, Name: key.NameEnter},
			)
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				fire(gtx, act)
			}
		}
	}
}

// bodyFirst is the index of the body's first focusable within tags, or -1
// when the body declares none.
func focusTags(props Props, st *dialogState) (tags []event.Tag, bodyFirst int) {
	tags = make([]event.Tag, 0, focusCount(props))
	bodyFirst = -1
	if props.showsClose() {
		tags = append(tags, &st.closeClick)
	}
	if props.DynamicFocusTags != nil {
		for _, t := range props.DynamicFocusTags() {
			if t != nil {
				if bodyFirst < 0 {
					bodyFirst = len(tags)
				}
				tags = append(tags, t)
			}
		}
	}
	for _, t := range props.ActionFocusTags {
		if t != nil {
			tags = append(tags, t)
		}
	}
	return tags, bodyFirst
}

func initialFocus(tags []event.Tag, bodyFirst int) event.Tag {
	if bodyFirst >= 0 {
		return tags[bodyFirst]
	}
	if len(tags) == 0 {
		return nil
	}
	return tags[0]
}

// It returns -1 if no dialog element holds focus.
func currentFocusIdx(gtx layout.Context, tags []event.Tag) int {
	for i, tag := range tags {
		if gtx.Focused(tag) {
			return i
		}
	}
	return -1
}

// 4 dp puts the cross 12 dp corner to corner in the 20 dp icon box a
// comfortable icon button hands it, and 14 dp across once the 2 dp stroke is
// counted: the size of this platform's own window close control.
const crossPadDp = 4

// MEASURED, save-dialog-{light,dark}.png, the sheet's own corner: a circle
// through the sub-pixel leading edge, the sheet's extremes pinned, fits r =
// 27.05 light and r = 27.04 dark, rms 0.37 px over 26 rows in each. The
// corner's topmost row is left out of the fit: the curve crosses it almost
// horizontally, so one row of partial coverage stands for six px of inset and
// carries a +6 px residual where every other row lands inside one.
//
// Read as a drawn shape, the circular coverage of a 40x40 corner block
// differs from the capture's by 17.2 summed over 1600 px at r = 27, by 21.7 at
// r = 28 and by 23.7 at r = 26, in both appearances, so 27 is the circle the
// platform's corner is closest to. The coverage missing from that block reads
// r = 28.0, because the platform's corner is a continuous curve with a tail;
// Gio draws a clipped circle, so the radius drawn is the one the arc fits.
const dialogCornerDp = 27

// The cross is clip.Path and clip.Stroke only, no font or SVG rasterisation,
// so goldens stay deterministic across GPU contexts.
func crossIcon(gtx layout.Context, sizePx int, col color.NRGBA) {
	w := float32(sizePx)
	h := float32(sizePx)
	pad := float32(gtx.Dp(unit.Dp(crossPadDp)))
	stroke := float32(gtx.Dp(unit.Dp(2)))
	if stroke < 1 {
		stroke = 1
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(pad, pad))
	p.LineTo(f32.Pt(w-pad, h-pad))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: stroke}.Op())

	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(w-pad, pad))
	p.LineTo(f32.Pt(pad, h-pad))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: stroke}.Op())
}

func castShadow(gtx layout.Context, bounds image.Rectangle, radius int, c tokens.PlatformColors) {
	depth.Shadow(gtx, bounds, radius, c.FloatingShadow)
}

func spacerV(hPx int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, hPx)}
	}
}

func fire(gtx layout.Context, cb func(gtx layout.Context)) {
	if cb != nil {
		cb(gtx)
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
