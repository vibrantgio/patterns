package settings

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/group"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// rowOf returns a content that is as tall as height, in dp.
func rowOf(height unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))}
	}
}

// fixed returns a content that gives obs in each window's theme.
func fixed(obs rx.Observable[layout.Widget]) func(rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	return func(rx.Observable[theme.Theme]) rx.Observable[layout.Widget] { return obs }
}

// testLook is the look of the default theme, with a shaper that gives the
// same text on each machine.
func testLook() look {
	typ := tokens.DefaultTypography
	return look{
		colors:  tokens.PlatformLight,
		spacing: tokens.Spacing,
		radius:  tokens.Radius,
		title:   group.TitleStyle(typ),
		shaper:  typ.DeterministicShaper(),
	}
}

// drawnHeight lays out s's content at scale once, and returns the content
// height in dp that the layout gave to fix.
func drawnHeight(t *testing.T, s *Settings, scale float32, contents ...layout.Widget) int32 {
	t.Helper()
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Constraints: layout.Exact(image.Pt(int(Width*scale), int(100*scale))),
	}
	var got int32 = -1
	s.draw(gtx, testLook(), contents, func(h int32) { got = h })
	if got < 0 {
		t.Fatal("the layout gave fix no height")
	}
	return got
}

// The window is as tall as its groups: the margins, each group's padding
// and content, and the gap between two groups. The window's present height
// does not limit the height it asks for.
func TestTheWindowIsAsTallAsItsGroups(t *testing.T) {
	s := New(rx.Of(theme.Default()), Group{Content: fixed(rx.Of[layout.Widget](nil))}, Group{Content: fixed(rx.Of[layout.Widget](nil))})
	margin, pad := int32(tokens.Spacing.S5), int32(tokens.Spacing.S4)
	for _, scale := range []float32{1, 2} {
		got := drawnHeight(t, s, scale, rowOf(40), rowOf(80))
		if want := margin + (2*pad + 40) + margin + (2*pad + 80) + margin; got != want {
			t.Errorf("at scale %v two groups of 40 and 80 dp ask for %d dp, want %d", scale, got, want)
		}
		grown := drawnHeight(t, s, scale, rowOf(40), rowOf(200))
		if want := margin + (2*pad + 40) + margin + (2*pad + 200) + margin; grown != want {
			t.Errorf("at scale %v a group that grows to 200 dp asks for %d dp, want %d", scale, grown, want)
		}
	}
	if got, want := drawnHeight(t, New(rx.Of(theme.Default())), 1), 2*margin; got != want {
		t.Errorf("a window with no group asks for %d dp, want the margins, %d", got, want)
	}
	titled := New(rx.Of(theme.Default()), Group{Title: "General", Content: fixed(rx.Of[layout.Widget](nil))})
	if got, untitled := drawnHeight(t, titled, 1, rowOf(40)), drawnHeight(t, New(rx.Of(theme.Default()), Group{Content: fixed(rx.Of[layout.Widget](nil))}), 1, rowOf(40)); got <= untitled {
		t.Errorf("a titled group asks for %d dp, want more than the %d dp of an untitled one", got, untitled)
	}
}

// sizeFunc records the size requests of a window's layer.
type sizeFunc func(width, height unit.Dp)

func (f sizeFunc) FixSize(width, height unit.Dp) { f(width, height) }

// A window's layer asks for a new size only when its groups need a new
// height. A second window asks for the size of its own groups, and takes
// no height from the first.
func TestEachWindowAsksForTheSizeOfItsOwnGroups(t *testing.T) {
	contents := make(chan chan layout.Widget, 2)
	s := New(rx.Of(theme.Default()), Group{Content: func(rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
		return rx.Recv(<-contents)
	}})
	// open subscribes the layer as a window's Render does. frame gives the
	// group a content of row dp, draws the layer's value twice and returns
	// each height that the window's layout asked for.
	open := func() (frame func(row unit.Dp) []unit.Dp, stop func()) {
		content := make(chan layout.Widget, 1)
		contents <- content
		var asks []unit.Dp
		widgets := make(chan layout.Widget, 4)
		sub := s.layer(sizeFunc(func(width, height unit.Dp) {
			if width != Width {
				t.Errorf("the layout asked for a width of %v dp, want %v", width, Width)
			}
			asks = append(asks, height)
		}), s.windowTheme()).Subscribe(rx.GoroutineContext(), func(w layout.Widget, _ error, done bool) {
			if !done {
				widgets <- w
			}
		})
		frame = func(row unit.Dp) []unit.Dp {
			t.Helper()
			content <- rowOf(row)
			select {
			case w := <-widgets:
				for range 2 {
					w(layout.Context{
						Ops:         new(op.Ops),
						Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
						Constraints: layout.Exact(image.Pt(Width, 100)),
					})
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the layer gave no value for a new content")
			}
			return asks
		}
		return frame, sub.Unsubscribe
	}
	want := unit.Dp(2*tokens.Spacing.S5 + 2*tokens.Spacing.S4 + 40)

	frame, closeFirst := open()
	if got := frame(40); !slices.Equal(got, []unit.Dp{want}) {
		t.Fatalf("a group of 40 dp asked for %v, want [%v]", got, want)
	}
	if got := frame(100); !slices.Equal(got, []unit.Dp{want, want + 60}) {
		t.Fatalf("after the group grew by 60 dp the window asked for %v, want [%v %v]", got, want, want+60)
	}
	closeFirst()

	frame, closeSecond := open()
	defer closeSecond()
	if got := frame(100); !slices.Equal(got, []unit.Dp{want + 60}) {
		t.Fatalf("a second window with a group of 100 dp asked for %v, want [%v]", got, want+60)
	}
}

// The item opens one window, and a second use opens no second window.
func TestTheItemOpensOneWindow(t *testing.T) {
	s := New(rx.Of(theme.Default()))
	opened := make(chan *mvu.Window, 4)
	closeIt := make(chan struct{})
	s.render = func(w *mvu.Window, _ rx.Observable[layout.Widget]) error {
		opened <- w
		<-closeIt
		return nil
	}
	if got := s.Item().Msg; got != (Message{}) {
		t.Fatalf("the item sends %#v, want a Message", got)
	}
	s.Update(Message{})
	var first *mvu.Window
	select {
	case first = <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("the item opened no window")
	}
	s.Update(Message{})
	select {
	case w := <-opened:
		t.Fatalf("a second use opened a second window %p", w)
	case <-time.After(100 * time.Millisecond):
	}
	if s.one.Window() != first {
		t.Fatal("after a second use the open window is not the first one")
	}
	close(closeIt)
}

// The relay takes each message at once while nothing reads the stream, and
// the stream then gives every message once, in order.
func TestTheStreamHoldsEveryMessageInOrder(t *testing.T) {
	s := New(rx.Of(theme.Default()))
	const n = 1000
	sent := make(chan struct{})
	go func() {
		for i := range n {
			s.in <- mvu.MessageOp{Message: i}
		}
		close(sent)
	}()
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Fatal("a write waited for a reader of the stream")
	}
	got := make(chan int, n)
	sub := s.Messages().Subscribe(rx.GoroutineContext(), func(m mvu.Message, _ error, done bool) {
		if !done {
			got <- m.(int)
		}
	})
	defer sub.Unsubscribe()
	for i := range n {
		select {
		case m := <-got:
			if m != i {
				t.Fatalf("message %d is %d, want %d", i, m, i)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the stream gave %d of %d messages", i, n)
		}
	}
	select {
	case m := <-got:
		t.Fatalf("the stream gave a message twice: %d", m)
	case <-time.After(50 * time.Millisecond):
	}
}

// A message that is an error reaches the loop as a message and does not
// end the stream.
func TestAnErrorMessageDoesNotEndTheStream(t *testing.T) {
	s := New(rx.Of(theme.Default()))
	got := make(chan mvu.Message, 2)
	ended := make(chan struct{})
	sub := s.Messages().Subscribe(rx.GoroutineContext(), func(m mvu.Message, _ error, done bool) {
		if done {
			close(ended)
			return
		}
		got <- m
	})
	defer sub.Unsubscribe()
	s.in <- mvu.MessageOp{Message: errMessage{}}
	s.in <- mvu.MessageOp{Message: 2}
	for _, want := range []mvu.Message{errMessage{}, 2} {
		select {
		case m := <-got:
			if m != want {
				t.Fatalf("the stream gave %v, want %v", m, want)
			}
		case <-ended:
			t.Fatal("an error message ended the stream")
		case <-time.After(5 * time.Second):
			t.Fatal("the stream gave no message")
		}
	}
}

type errMessage struct{}

func (errMessage) Error() string { return "a message that is an error" }

// A content that fills its constraints makes the window as tall as the
// limit, and no taller.
func TestAContentThatFillsItsConstraintsStopsAtTheLimit(t *testing.T) {
	fill := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} }
	s := New(rx.Of(theme.Default()), Group{Content: fixed(rx.Of[layout.Widget](fill))}, Group{Content: fixed(rx.Of[layout.Widget](fill))})
	for _, scale := range []float32{1, 2} {
		if got := drawnHeight(t, s, scale, fill, fill); got != tallest {
			t.Errorf("at scale %v two filling groups ask for %d dp, want the limit, %d", scale, got, tallest)
		}
	}
}

// New refuses a group with no Content.
func TestNewRefusesAGroupWithNoContent(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New took a group with no Content")
		}
	}()
	New(rx.Of(theme.Default()), Group{Title: "General"})
}
