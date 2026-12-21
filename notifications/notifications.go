package notifications

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/toast"
	"github.com/vibrantgio/effects/depth"
	"github.com/vibrantgio/effects/tween"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// The newest notification renders nearest the anchored edge; older ones sit
// further from it.
type Position int

const (
	TopRight Position = iota
	BottomRight
	TopLeft
	BottomLeft
	// BottomCenter is last in the enum because the four corners' values are
	// what callers have compiled against; a centred anchor is an addition, not
	// a renumbering.
	BottomCenter
)

// Queue.Add applies it to a Requested that names no Lifetime.
const DefaultLifetime = 4 * time.Second

// Model state: Queue.Add builds it from a Requested and nothing mutates it
// afterwards.
//
// At is gtx.Now inside a frame and time.Now elsewhere, and the fade is
// measured from it. A zero At disables fading for that notification (the
// Render path, and any Notification built by hand): it paints fully opaque
// until something removes it from the queue.
type Notification struct {
	ID       int64
	Status   toast.Status
	Text     string
	At       time.Time
	Lifetime time.Duration
}

// A zero Lifetime defaults to DefaultLifetime when Queue.Add sees it.
type Requested struct {
	Status   toast.Status
	Text     string
	At       time.Time
	Lifetime time.Duration
}

// The Expire command emits it once the Lifetime has run; an application may
// also emit it itself to dismiss a notification early.
type Expired struct{ ID int64 }

// The message is collected off gtx.Ops, and mvu's collector is keyed on the
// exact buffer the frame is being recorded into: a call made from a
// layout.Widget recording somewhere else (inside a
// components/cache.FrameCache body, most of all) is dropped silently. Emit
// from the layout.Widget that owns gtx.Ops.
func Notify(gtx layout.Context, status toast.Status, text string) {
	mvu.MessageOp{Message: Requested{Status: status, Text: text, At: gtx.Now}}.Add(gtx.Ops)
}

// For use outside a frame, such as a command goroutine or a test: Request
// stamps the message with the wall clock. A command that returns one raises
// a notification without touching the renderer or knowing which goroutine it
// is on.
func Request(status toast.Status, text string) Requested {
	return Requested{Status: status, Text: text, At: time.Now()}
}

// rx.Timer (not time.Sleep) keeps the command cancellable, so quitting the
// app with a toast on screen does not block the runner's teardown. Removing
// a notification the application already removed is a no-op, so a late
// timer is harmless and needs no generation guard.
func Expire(id int64, after time.Duration) mvu.Command {
	return mvu.Command{Observable: rx.Map(rx.Timer[int](after), func(int) any {
		return Expired{ID: id}
	})}
}

// Oldest first, newest last. The zero Queue is empty and ready to use. The
// queue is model state, so a notification is reproducible from a message
// log, assertable through Update without a frame, and visible in any model
// dump.
//
// Add and Remove return a new Queue whose slice is freshly allocated at
// exactly its own length, so no Queue ever aliases another, a previous model
// still shows the notifications that were up when it was current, and an
// append by a caller holding Items cannot reach into it.
type Queue struct {
	items []Notification
	next  int64
}

// The returned notification's ID is what Expire and Expired name, and its
// Lifetime is r's or DefaultLifetime: read it rather than re-deriving it, so
// the timer and the fade cannot disagree.
func (q Queue) Add(r Requested) (Queue, Notification) {
	q.next++
	n := Notification{ID: q.next, Status: r.Status, Text: r.Text, At: r.At, Lifetime: r.Lifetime}
	if n.Lifetime <= 0 {
		n.Lifetime = DefaultLifetime
	}
	items := make([]Notification, 0, len(q.items)+1)
	q.items = append(append(items, q.items...), n)
	return q, n
}

// An ID that is not queued is a no-op: an Expired arriving after the
// notification was dismissed some other way changes nothing.
func (q Queue) Remove(id int64) Queue {
	for i, n := range q.items {
		if n.ID != id {
			continue
		}
		items := make([]Notification, 0, len(q.items)-1)
		items = append(items, q.items[:i]...)
		q.items = append(items, q.items[i+1:]...)
		return q
	}
	return q
}

// Oldest first.
func (q Queue) Items() []Notification { return q.items }

func (q Queue) Len() int { return len(q.items) }

type Props struct {
	Position Position

	// A Column with no Notifications renders an empty column forever.
	Notifications rx.Observable[[]Notification]

	// The fallback for notifications that carry no Lifetime of their own:
	// hand-built queues, demos, goldens. Notification.Lifetime wins where it is
	// set, which is everything Queue.Add produces, and DefaultLifetime applies
	// when neither is.
	Lifetime time.Duration

	// A nil Shaper means the theme's shaper (Typography.Shaper()). Set it only
	// when this instance must shape with a different shaper than the theme
	// provides.
	Shaper *text.Shaper
}

type resolvedTokens struct {
	color   tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	style   tokens.TextStyle
	shaper  *text.Shaper // nil in the Render path
	// The trailing slice of Lifetime during which a toast fades, the motion
	// scale's DurSlow stop (400 ms): short enough that the dismiss feels snappy
	// but long enough that the fade is perceptible at 60 fps. Zero (the Render
	// path) disables fading: toasts paint fully opaque until they leave the
	// queue.
	fade time.Duration
}

// A notification past its Lifetime paints nothing and waits for the Expired
// message to take it out of the model.
func Column(th rx.Observable[theme.Theme], props Props) rx.Observable[layout.Widget] {
	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest5(t.Platform, t.Spacing, t.Radius, t.Typography, t.Motion),
			func(n rx.Tuple5[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography, tokens.MotionScale]) resolvedTokens {
				typ := n.Fourth
				return resolvedTokens{
					color:   n.First,
					spacing: n.Second,
					radius:  n.Third,
					style:   typ.SmallSystemFont,
					shaper:  typ.Shaper(),
					fade:    n.Fifth.DurSlow,
				}
			},
		)
	})
	queue := props.Notifications
	if queue == nil {
		queue = rx.Of([]Notification(nil))
	}
	return rx.Map(rx.CombineLatest2(resolved, queue), func(n rx.Tuple2[resolvedTokens, []Notification]) layout.Widget {
		tok, queued := n.First, n.Second
		shaper := props.Shaper
		if shaper == nil {
			shaper = tok.shaper
		}
		return func(gtx layout.Context) layout.Dimensions {
			return drawColumnLive(gtx, shaper, props, tok, queued)
		}
	})
}

// The returned layout.Widget performs no input handling, no fading, and
// schedules no invalidation. style is the SmallSystemFont role's whole text
// style. There is no density parameter: a toast's height is a legibility
// floor around its message, not a control height.
func Render(
	shaper *text.Shaper,
	props Props,
	queued []Notification,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	style tokens.TextStyle,
) layout.Widget {
	tok := resolvedTokens{color: colors, spacing: sp, radius: rad, style: style}
	return func(gtx layout.Context) layout.Dimensions {
		return drawColumnStatic(gtx, shaper, props, tok, queued)
	}
}

// Alpha is derived, not stored: nothing here survives the frame it was
// computed on.
type placed struct {
	note  Notification
	alpha float64
}

func drawColumnLive(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	queued []Notification,
) layout.Dimensions {
	now := gtx.Now
	items := make([]placed, len(queued))
	var nextFade time.Time
	fading := false
	for i, n := range queued {
		lifetime := lifetimeOf(n, props)
		items[i] = placed{note: n, alpha: fadeAlpha(n.At, lifetime, tok.fade, now)}
		if n.At.IsZero() || tok.fade <= 0 {
			continue
		}
		switch start := n.At.Add(lifetime - tok.fade); {
		case now.Before(start):
			if nextFade.IsZero() || start.Before(nextFade) {
				nextFade = start
			}
		case items[i].alpha > 0:
			fading = true
		}
	}
	// A toast mid-fade redraws every frame so the alpha animates; otherwise
	// one scheduled wake at the earliest fade start is enough. Everything
	// past expiry is the model's business and arrives as a message.
	if fading {
		gtx.Execute(op.InvalidateCmd{})
	} else if !nextFade.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: nextFade})
	}
	return paintColumn(gtx, shaper, props, tok, items)
}

func drawColumnStatic(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	queued []Notification,
) layout.Dimensions {
	items := make([]placed, len(queued))
	for i, n := range queued {
		items[i] = placed{note: n, alpha: 1}
	}
	return paintColumn(gtx, shaper, props, tok, items)
}

func lifetimeOf(n Notification, props Props) time.Duration {
	if n.Lifetime > 0 {
		return n.Lifetime
	}
	if props.Lifetime > 0 {
		return props.Lifetime
	}
	return DefaultLifetime
}

// The shadow is the column's rather than the toast's because only the
// placement knows where the surface landed. It rounds to the toast's own
// radius so the interior cannot show through the corners, and it is scaled
// by the same alpha so it never outlives the surface it belongs to.
func paintColumn(
	gtx layout.Context,
	shaper *text.Shaper,
	props Props,
	tok resolvedTokens,
	items []placed,
) layout.Dimensions {
	frame := gtx.Constraints.Max
	edgePad := gtx.Dp(unit.Dp(tok.spacing.S4))
	gap := gtx.Dp(unit.Dp(tok.spacing.S2))
	radius := gtx.Dp(unit.Dp(tok.radius.Md))
	width := gtx.Dp(unit.Dp(toast.WidthDp))
	if width > frame.X-2*edgePad {
		width = frame.X - 2*edgePad
		if width < 0 {
			width = 0
		}
	}

	// The two anchors are read separately because they do not pair up: a
	// centred column hugs neither side edge, so the horizontal question
	// has three answers where the vertical still has two.
	topAnchored := props.Position == TopLeft || props.Position == TopRight

	var x int
	switch props.Position {
	case TopLeft, BottomLeft:
		x = edgePad
	case BottomCenter:
		// Width is already clamped to the space between the two edge margins, so a
		// frame too narrow for the full width centres what is left rather than
		// overhanging either edge.
		x = (frame.X - width) / 2
	default:
		x = frame.X - edgePad - width
	}

	// Newest nearest the anchored edge; items[len-1] is the newest.
	order := make([]int, len(items))
	if topAnchored {
		for i := range items {
			order[i] = len(items) - 1 - i
		}
	} else {
		for i := range items {
			order[i] = i
		}
	}

	// Every toast is measured first so bottom-anchored columns can position
	// from the bottom up.
	sizes := make([]image.Point, len(items))
	alphas := make([]float64, len(items))
	macros := make([]op.CallOp, len(items))
	for vis, idx := range order {
		macro := op.Record(gtx.Ops)
		toastGtx := gtx
		toastGtx.Constraints = layout.Constraints{
			Min: image.Pt(width, gtx.Dp(unit.Dp(toast.MinHeightDp))),
			Max: image.Pt(width, frame.Y),
		}
		alphas[vis] = items[idx].alpha
		dims := toast.Render(shaper, toast.Props{
			Status: items[idx].note.Status,
			Text:   items[idx].note.Text,
			Alpha:  alphas[vis],
		}, tok.color, tok.spacing, tok.radius, tok.style)(toastGtx)
		macros[vis] = macro.Stop()
		sizes[vis] = dims.Size
	}

	var y int
	if topAnchored {
		y = edgePad
	} else {
		total := 0
		for i, s := range sizes {
			total += s.Y
			if i > 0 {
				total += gap
			}
		}
		y = frame.Y - edgePad - total
	}

	for vis := range order {
		// A notification past its lifetime keeps its place in the column
		// and paints nothing, so the queue on screen and the queue in the
		// model stay the same list.
		if alphas[vis] > 0 {
			off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			depth.Shadow(gtx, image.Rectangle{Max: sizes[vis]}, radius, fadedShadow(tok.color, float32(alphas[vis])))
			macros[vis].Add(gtx.Ops)
			off.Pop()
		}
		y += sizes[vis].Y + gap
	}

	return layout.Dimensions{Size: frame}
}

// The alpha is in [0,1]. A zero at (the Render path, or a hand-built
// Notification) means fully opaque. The alpha stays at 0 past expiry while
// the Expired message travels the loop; a zero fade window paints fully
// opaque until then.
func fadeAlpha(at time.Time, lifetime, fade time.Duration, now time.Time) float64 {
	if at.IsZero() || lifetime <= 0 {
		return 1
	}
	age := now.Sub(at)
	if age >= lifetime {
		return 0
	}
	if fade <= 0 || age < lifetime-fade {
		return 1
	}
	tw := tween.Tween[float64]{
		From:   1,
		To:     0,
		Frames: int(fade / time.Millisecond),
		Lerp:   tween.LerpFloat64,
	}
	frame := int((age - (lifetime - fade)) / time.Millisecond)
	return tw.At(frame)
}

// A toast on its way in or out shows this share of the shadow's coverage,
// which is how a surface that fades takes its shadow with it.
func fadedShadow(c tokens.PlatformColors, share float32) tokens.DropShadow {
	peak := c.FloatingShadow.Peak
	peak.A = uint8(float32(peak.A)*share + 0.5)
	return c.FloatingShadow.WithPeak(peak)
}
