package settings

import (
	"errors"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"slices"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/group"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// TextEdit's and Dictionary's settings files hold the same title.
const Title = "Settings"

// Width is in dp. DERIVED in the stored reference, controls.md, under "What
// the Settings window holds".
const Width = 400

// tallest is the content height, in dp, that the window does not pass. A
// content that fills its constraints would otherwise ask Gio for a window
// size that overflows. No screen is as tall.
const tallest = 4000

// The window draws its groups when each content and the theme have given a
// value. On macOS the window is not visible before that, so a content whose
// first value is slow gives a placeholder first. Each window that the item
// opens calls Content again, so the streams that Content uses give their
// latest value to each subscriber, as an mvu/stream Value does.
type Group struct {
	// An empty Title leaves the group without a title.
	Title string
	// The window lays out on a goroutine of its own, and Gio's shaper is not safe
	// on two goroutines: so the content draws its text only from this theme, never
	// from the theme of the main window. A content reports the height it needs; it
	// does not fill the height of its constraints. A change of a setting comes back
	// to the window in its group's stream: the window keeps no copy of a choice.
	// New panics when Content is nil.
	Content func(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget]
}

// The application gives Message to [Settings.Update].
type Message struct{}

type Settings struct {
	theme  rx.Observable[theme.Theme]
	groups []Group
	one    *mvu.OneWindow
	// The name that Keep takes. Empty keeps no place.
	appName string

	// in and out carry a MessageOp, because rx.Recv ends its stream at a value
	// that is an error, and a message can be one.
	in, out chan mvu.MessageOp

	// A test replaces render.
	render func(w *mvu.Window, layer rx.Observable[layout.Widget]) error
}

// The application calls New once, before its loop starts.
func New(th rx.Observable[theme.Theme], groups ...Group) *Settings {
	for i, g := range groups {
		if g.Content == nil {
			panic(fmt.Sprintf("settings: group %d has no Content", i))
		}
	}
	s := &Settings{
		theme:  th,
		groups: append([]Group(nil), groups...),
		in:     make(chan mvu.MessageOp),
		out:    make(chan mvu.MessageOp),
		render: func(w *mvu.Window, layer rx.Observable[layout.Widget]) error {
			return w.Render(layer).Wait()
		},
	}
	s.one = mvu.NewOneWindow(s.run, app.Title(Title))
	go relay(s.in, s.out)
	return s
}

// Keep keeps the window's place between two openings and between launches,
// under the name that the application gives for its main window's kept frame.
// The application calls it once, before its loop starts. Without it the
// window opens at the centre of the screen each time. The size is not kept:
// the groups give it.
func (s *Settings) Keep(appName string) error {
	if appName == "" {
		return errors.New("settings: Keep needs an application name")
	}
	if _, err := os.UserConfigDir(); err != nil {
		return err
	}
	s.appName = appName
	return nil
}

// Two calls return items that open the same window.
func (s *Settings) Item() desktop.MenuItem {
	return desktop.SettingsItem(Message{})
}

// Update never blocks. The application calls it from its update function.
func (s *Settings) Update(Message) {
	s.one.Show()
}

// The application merges the stream into its loop once. It gives each message
// once, in the order that the controls sent them. The window never waits for
// the loop: the stream holds the messages that the loop has not read.
func (s *Settings) Messages() rx.Observable[mvu.Message] {
	return rx.Map(rx.Recv(s.out), func(m mvu.MessageOp) mvu.Message { return m.Message })
}

// relay moves the messages in order. The queue holds the messages that out
// has not taken, so a write to in waits only while relay appends to the
// queue. One goroutine owns the queue, so it has no lock.
func relay(in <-chan mvu.MessageOp, out chan<- mvu.MessageOp) {
	var queue []mvu.MessageOp
	for {
		if len(queue) == 0 {
			queue = append(queue, <-in)
			continue
		}
		select {
		case m := <-in:
			queue = append(queue, m)
		case out <- queue[0]:
			queue[0] = mvu.MessageOp{}
			queue = queue[1:]
		}
	}
}

func (s *Settings) run(w *mvu.Window) error {
	// Each window reads the place again, because the run of the window before
	// it wrote the file before it ended.
	if err := mvu.RememberFrame(w, s.appName, mvu.FrameOptions{Window: "settings", PlaceOnly: true}); err != nil {
		log.Printf("settings: the window does not keep its place: %v", err)
	}
	h := unit.Dp(opening())
	w.Option(app.Size(Width, h), app.MinSize(Width, h), app.MaxSize(Width, h))
	// The window's frame loop waits when its one-message channel is full,
	// so the forward reads the channel always. The window closes the
	// channel when it is destroyed, after its last message: the run waits
	// for the forward to end, so a later window's messages come after
	// this window's.
	forward := w.Messages().Subscribe(rx.GoroutineContext(), func(m mvu.Message, _ error, done bool) {
		if !done {
			s.in <- mvu.MessageOp{Message: m}
		}
	})
	err := s.render(w, s.layer(w, s.windowTheme()))
	forward.Wait()
	return err
}

// opening is a content height in dp. The window has no theme value and no
// group content before its layer subscribes, so it opens at the default
// spacing's margins and takes the height of its groups after its first frame.
// On macOS the user does not see the window before it has that height.
func opening() int32 {
	return int32(2 * tokens.Spacing.S5)
}

// Each window calls windowTheme once, because each window lays out on its own
// goroutine.
func (s *Settings) windowTheme() rx.Observable[theme.Theme] {
	shapers := new(tokens.Shapers)
	return rx.Map(s.theme, func(t theme.Theme) theme.Theme {
		t.Typography = rx.Map(t.Typography, shapers.Of)
		return t
	})
}

// A test records the size requests in place of an mvu window.
type sizer interface {
	FixSize(width, height unit.Dp)
}

type look struct {
	colors  tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	title   tokens.TextStyle
	shaper  *text.Shaper
}

// The layer's layout asks w for the window's size, on the window's goroutine,
// when the groups need a new height. Each subscription asks at its first
// frame, also when the window has that height already: mvu shows the window
// only after a request.
func (s *Settings) layer(w sizer, th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	looks := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[look] {
		return rx.Map(rx.CombineLatest4(t.Platform, t.Spacing, t.Radius, t.Typography),
			func(n rx.Tuple4[tokens.PlatformColors, tokens.SpacingScale, tokens.RadiusScale, tokens.Typography]) look {
				return look{colors: n.First, spacing: n.Second, radius: n.Third, title: group.TitleStyle(n.Fourth), shaper: n.Fourth.Shaper()}
			})
	})
	contents := rx.Of([]layout.Widget{})
	if len(s.groups) > 0 {
		streams := make([]rx.Observable[layout.Widget], len(s.groups))
		for i, g := range s.groups {
			streams[i] = g.Content(th)
		}
		contents = rx.CombineLatest(streams...)
	}
	return rx.Defer(func() rx.Observable[layout.Widget] {
		asked := int32(0)
		// Each request makes the runtime apply an option, and an option
		// makes Gio draw a frame: a request at each frame never ends.
		ask := func(height int32) {
			if height != asked {
				asked = height
				w.FixSize(Width, unit.Dp(height))
			}
		}
		return rx.Map(rx.CombineLatest2(looks, contents), func(c rx.Tuple2[look, []layout.Widget]) layout.Widget {
			// CombineLatest gives the same slice at each value and writes
			// it on the groups' goroutines, while the window's goroutine
			// reads the slice that this layout.Widget holds.
			contents := slices.Clone(c.Second)
			return func(gtx layout.Context) layout.Dimensions {
				return s.draw(gtx, c.First, contents, ask)
			}
		})
	})
}

// draw gives ask the content height in dp that the groups need.
func (s *Settings) draw(gtx layout.Context, lk look, contents []layout.Widget, ask func(height int32)) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx = attachment.WithAvailableRoom(gtx, image.Rectangle{Max: size})
	paint.FillShape(gtx.Ops, lk.colors.WindowBackground, clip.Rect{Max: size}.Op())
	// A group paints no fill, so its content stands on the window's fill.
	gtx = typeset.WithFill(gtx, lk.colors.WindowBackground)

	margin := gtx.Dp(unit.Dp(lk.spacing.S5))
	gap := gtx.Dp(unit.Dp(lk.spacing.S5))
	y := margin
	limit := gtx.Dp(tallest) - margin
	for i, content := range contents {
		if i > 0 {
			y += gap
		}
		ggtx := attachment.AvailableRoomAt(gtx, image.Pt(margin, y))
		// A group is as tall as it needs, whatever the window's height is
		// now: the window takes the height of its groups.
		ggtx.Constraints = layout.Constraints{
			Min: image.Pt(size.X-2*margin, 0),
			Max: image.Pt(size.X-2*margin, max(limit-y, 0)),
		}
		props := group.Props{
			Title:   s.groups[i].Title,
			Content: []layout.Widget{content},
			Surface: lk.colors.WindowBackground,
			Fit:     true,
		}
		off := op.Offset(image.Pt(margin, y)).Push(gtx.Ops)
		dims := group.Render(lk.shaper, props, lk.colors, lk.spacing, lk.radius, lk.title)(ggtx)
		off.Pop()
		y += dims.Size.Y
	}
	y = min(y, limit) + margin
	ask(int32(math.Ceil(float64(y) / float64(gtx.Metric.PxPerDp))))
	return layout.Dimensions{Size: size}
}
