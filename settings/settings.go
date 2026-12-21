// Package settings provides the application's one Settings window and the
// Settings item of the application menu that opens it.
//
// The application gives the window its groups, in its own order. Each
// group has an optional title and builds the stream of its content from
// the theme of the window, and the window
// draws each group as a group of the group pattern: a hairline around the
// content. The window draws the latest value of each group's stream in the
// theme's latest values. A change of a setting comes back to the window in
// its group's stream: the window keeps no copy of a choice. The library
// puts no group in the window by itself.
//
// A control in a group sends an mvu message during the window's layout.
// [Settings.Messages] gives each message to the application's loop once,
// in the order that the user made the changes. The application writes the
// item in its menu bar, the stream in its merge, and its own cases in its
// update:
//
//	// general builds the group's content from the window's theme:
//	// func general(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget]
//	prefs := settings.New(th, settings.Group{Title: "General", Content: general})
//	menu := desktop.NewMenuBar(w, append(own, prefs.Item())...)
//	models, runner := mvu.Loop(rx.Merge(w.Messages(), menu.Messages(), prefs.Messages()), init, update)
//
//	// In the update function:
//	case settings.Message:
//		prefs.Update(m)
//
// The window is a window of its own, never a sheet on the main window. Its
// title is [Title]. Its content is [Width] wide and as tall as its groups
// need, and the user does not resize it. A change applies when the user
// makes it: the window has no OK, no Cancel and no Save.
package settings

import (
	"fmt"
	"image"
	"math"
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

// Title is the title of the Settings window. TextEdit's and Dictionary's
// settings files hold the same title.
const Title = "Settings"

// Width is the width of the window's content, in dp. Provenance: DERIVED,
// in `organisation/reference/macos/controls.md` under "What the Settings
// window holds".
const Width = 400

// tallest is the content height, in dp, that the window does not pass. A
// content that fills its constraints would otherwise ask Gio for a window
// size that overflows. No screen is as tall.
const tallest = 4000

// Group is one group of the Settings window. Content draws what the group
// holds, under its title. The window draws its groups when each content
// and the theme have given a value. Each window that the item opens calls
// Content again, so the streams that Content uses give their latest value
// to each subscriber, as an mvu/stream Value does.
type Group struct {
	// Title names what the group holds. Empty leaves the group without a
	// title.
	Title string
	// Content builds the stream of what the group holds from the theme of
	// the window. The window lays out on a goroutine of its own, and Gio's
	// shaper is not safe on two goroutines: so the content draws its text
	// only from this theme, never from the theme of the main window. A
	// content is as wide as the group, and it reports the height it needs;
	// it does not fill the height of its constraints. The content stands
	// on the window's fill, and the window gives it that fill with
	// typeset.WithFill. New panics when Content is nil.
	Content func(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget]
}

// Message is the message of the Settings item. The application gives it to
// [Settings.Update].
type Message struct{}

// Settings is the application's one Settings window. The application makes
// it once, before its loop starts.
type Settings struct {
	theme  rx.Observable[theme.Theme]
	groups []Group
	one    *mvu.OneWindow

	// in and out carry the windows' messages to the application's loop.
	// Each window's forward writes in, and the relay reads it. They carry
	// a MessageOp, because rx.Recv ends its stream at a value that is an
	// error, and a message can be one.
	in, out chan mvu.MessageOp

	// render draws the window w from layer until the user closes it. A test
	// replaces it.
	render func(w *mvu.Window, layer rx.Observable[layout.Widget]) error
}

// New returns the application's Settings window, closed. The window draws
// groups in their order, in the theme th. The application calls New once,
// before its loop starts.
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

// Item returns the application menu's Settings item: "Settings…" with
// Cmd-comma. It sends [Message], and [Settings.Update] opens the window, or
// brings the open window to the front. Two calls return items that open
// the same window.
func (s *Settings) Item() desktop.MenuItem {
	return desktop.SettingsItem(Message{})
}

// Update opens the Settings window when none is open, and brings the open
// window to the front otherwise. It never blocks. The application calls it
// from its update function.
func (s *Settings) Update(Message) {
	s.one.Show()
}

// Messages is the stream of the messages that the controls in the
// window's groups send, from every window that the item opens. The
// application merges it into its loop once. It gives each message once,
// in the order that the controls sent them. The window never waits for
// the loop: the stream holds the messages that the loop has not read.
func (s *Settings) Messages() rx.Observable[mvu.Message] {
	return rx.Map(rx.Recv(s.out), func(m mvu.MessageOp) mvu.Message { return m.Message })
}

// relay moves the messages from in to out, in order. It holds in a queue
// the messages that out has not taken, so a write to in waits only while
// relay appends to the queue. One goroutine owns the queue, so it has no
// lock.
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

// run draws the window w until the user closes it.
func (s *Settings) run(w *mvu.Window) error {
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

// opening is the content height, in dp, that each window opens at. The
// window has no theme value and no group content before its layer
// subscribes, so it opens at the default spacing's margins and takes the
// height of its groups after its first frame.
func opening() int32 {
	return int32(2 * tokens.Spacing.S5)
}

// windowTheme returns the values of the application's theme with a shaper
// of their own. Each window calls it once, because each window lays out on
// its own goroutine.
func (s *Settings) windowTheme() rx.Observable[theme.Theme] {
	shapers := new(tokens.Shapers)
	return rx.Map(s.theme, func(t theme.Theme) theme.Theme {
		t.Typography = rx.Map(t.Typography, shapers.Of)
		return t
	})
}

// sizer is the window that the layer asks for its size. A test records
// the requests in place of an mvu window.
type sizer interface {
	FixSize(width, height unit.Dp)
}

// look is the theme's latest values that the window draws in.
type look struct {
	colors  tokens.PlatformColors
	spacing tokens.SpacingScale
	radius  tokens.RadiusScale
	title   tokens.TextStyle
	shaper  *text.Shaper
}

// layer is the window's one layer: its groups' latest contents in the
// latest values of the window's theme th. Its layout asks w for the
// window's size, on the window's goroutine, when the groups need a new
// height. Each subscription starts from the opening height, so no height
// goes from one window to the next.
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
		asked := opening()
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

// draw lays out the window's content: the window's fill and the groups
// with contents in a column. It gives ask the content height in dp that
// the groups need.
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
