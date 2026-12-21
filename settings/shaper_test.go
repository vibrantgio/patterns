package settings

import (
	"image"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

func textContent(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	typ := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] { return t.Typography })
	return rx.Map(typ, func(t tokens.Typography) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return typeset.Text(gtx, t.Shaper(), "The quick brown fox jumps over the lazy dog", t.Body, tokens.PlatformLight.Label, 1)
		}
	})
}

func first[T any](t *testing.T, obs rx.Observable[T]) T {
	t.Helper()
	got := make(chan T, 1)
	sub := obs.Subscribe(rx.GoroutineContext(), func(v T, _ error, done bool) {
		if !done {
			select {
			case got <- v:
			default:
			}
		}
	})
	t.Cleanup(sub.Unsubscribe)
	select {
	case v := <-got:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("the stream gave no value")
		var zero T
		return zero
	}
}

func shaperOf(t *testing.T, th rx.Observable[theme.Theme]) *text.Shaper {
	t.Helper()
	typ := first(t, first(t, th).Typography)
	return typ.Shaper()
}

func TestEachWindowHasAShaperOfItsOwn(t *testing.T) {
	th := rx.Of(theme.Default())
	s := New(th)
	window := s.windowTheme()
	sh := shaperOf(t, window)
	if sh == shaperOf(t, th) {
		t.Error("the Settings window draws with the shaper of the main window")
	}
	if again := shaperOf(t, window); again != sh {
		t.Error("two groups or two theme values of one window give two shapers")
	}
	if next := shaperOf(t, s.windowTheme()); next == sh {
		t.Error("a second window draws with the shaper of the first")
	}
}

func TestTheItemsWindowGivesItsGroupsItsTheme(t *testing.T) {
	th := rx.Of(theme.Default())
	given := make(chan rx.Observable[theme.Theme], 1)
	s := New(th, Group{Content: func(wth rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
		given <- wth
		return rx.Of[layout.Widget](nil)
	}})
	closeIt := make(chan struct{})
	defer close(closeIt)
	s.render = func(_ *mvu.Window, layer rx.Observable[layout.Widget]) error {
		sub := layer.Subscribe(rx.GoroutineContext(), func(layout.Widget, error, bool) {})
		defer sub.Unsubscribe()
		<-closeIt
		return nil
	}
	s.Update(Message{})
	select {
	case wth := <-given:
		if shaperOf(t, wth) == shaperOf(t, th) {
			t.Error("the window gives its groups the shaper of the main window")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window built no group")
	}
}

// The race run shows a shaper that the two windows share.
func TestTwoWindowsLayOutTextAtOneTime(t *testing.T) {
	th := rx.Of(theme.Default())
	s := New(th, Group{Title: "General", Content: textContent})
	main := first(t, textContent(th))
	window := first(t, s.layer(sizeFunc(func(unit.Dp, unit.Dp) {}), s.windowTheme()))

	frames := func(draw layout.Widget) {
		for range 200 {
			draw(layout.Context{
				Ops:         new(op.Ops),
				Metric:      unit.Metric{PxPerDp: 2, PxPerSp: 2},
				Constraints: layout.Exact(image.Pt(2*Width, 400)),
			})
		}
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); frames(main) }()
	go func() { defer wg.Done(); frames(window) }()
	wg.Wait()
}
