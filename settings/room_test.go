package settings

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/picker"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// beyond is the band of the capture around the window. The capture is larger
// than the window, so a surface that the window clips shows where it lands.
const beyond = 300

// opened is one picker in the Settings window, closed and then open.
type opened struct {
	window image.Rectangle
	closed *image.RGBA
	open   *image.RGBA
	// scroll gives a scroll of dy pixels at p over the open picker, and
	// gives the capture after it.
	scroll func(p image.Point, dy float32) *image.RGBA
}

// openPicker lays out a Settings window with a tall group and, at the foot,
// a titled group that holds a picker with n options and the first one
// selected. It captures the window closed, clicks the trigger, and captures
// it open. The capture puts the window at (beyond, beyond).
func openPicker(t *testing.T, n int, p tokens.PlatformColors) opened {
	t.Helper()
	options := make([]string, n)
	for i := range options {
		options[i] = fmt.Sprintf("Option %02d", i)
	}
	field := func(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
		return picker.Field(th, picker.FieldProps{
			Description:   "Model",
			Options:       options,
			AvailableRoom: attachment.AvailableRoom,
		})
	}
	s := New(nil,
		Group{Title: "General", Content: fixed(rx.Of(rowOf(400)))},
		Group{Title: "Model", Content: field},
	)
	w, asked := resolved(t, s, golden.StaticTheme(p))
	w(layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(Width, 200)),
	})
	win := image.Rect(beyond, beyond, beyond+Width, beyond+int(*asked))
	frameSize := win.Max.Add(image.Pt(beyond, beyond))

	r := new(gioinput.Router)
	scene := func(gtx layout.Context) layout.Dimensions {
		gtx.Source = r.Source()
		off := op.Offset(win.Min).Push(gtx.Ops)
		wgtx := gtx
		wgtx.Constraints = layout.Exact(win.Size())
		w(wgtx)
		off.Pop()
		r.Frame(gtx.Ops)
		return layout.Dimensions{Size: frameSize}
	}
	frame := func() *image.RGBA { return golden.Capture(t, frameSize, scene) }

	closed := frame()
	margin, pad := int(tokens.Spacing.S5), int(tokens.Spacing.S4)
	trigger := int(tokens.Comfortable.ControlHeight)
	at := f32.Pt(float32(win.Min.X+Width/2), float32(win.Max.Y-margin-pad-trigger/2))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: at, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: at, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	frame()
	return opened{
		window: win,
		closed: closed,
		open:   frame(),
		scroll: func(q image.Point, dy float32) *image.RGBA {
			pos := f32.Pt(float32(q.X), float32(q.Y))
			r.Queue(
				pointer.Event{Kind: pointer.Move, Position: pos, Source: pointer.Mouse},
				pointer.Event{Kind: pointer.Scroll, Position: pos, Scroll: f32.Pt(0, dy), Source: pointer.Mouse},
			)
			frame()
			return frame()
		},
	}
}

// changed gives the bounds of the pixels that differ between a and b and,
// when edge is not nil, that edge accepts in b.
func changed(a, b *image.RGBA, edge func(color.RGBA) bool) image.Rectangle {
	var box image.Rectangle
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if ca == cb || (edge != nil && !edge(cb)) {
				continue
			}
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return box
}

// distances gives the distance from r to the left, top, right and bottom
// edges of win. A negative distance is the part of r outside win.
func distances(r, win image.Rectangle) [4]int {
	return [4]int{r.Min.X - win.Min.X, r.Min.Y - win.Min.Y, win.Max.X - r.Max.X, win.Max.Y - r.Max.Y}
}

// DERIVED: a picker in a group at the foot of the Settings window opens fully
// inside the window, through the window's own layout. The attachment puts the
// surface on the side that has room, and a list taller than the window
// scrolls inside itself. The test finds the rectangle of the surface without
// its shadow by its edge: the colours give the edge magenta. The group's
// hairline is magenta too, but it is the same closed and open, so the
// comparison of the two captures leaves it out. The colours give the shadow
// no coverage. A second capture with the platform's shadow finds where the
// shadow is. No measured inset from the
// window's edge exists, so the test asserts none.
func TestAPickerAtTheFootOfTheWindowOpensInsideIt(t *testing.T) {
	edge := color.NRGBA{R: 0xff, B: 0xff, A: 0xff}
	plain := tokens.PlatformLight
	plain.Separator = edge
	plain.FloatingShadow.Peak = color.NRGBA{}
	// The edge is drawn with antialiasing: a pixel that it covers at
	// least half shows as magenta over the window's white.
	mark := func(c color.RGBA) bool { return int(c.R)-int(c.G) > 100 && int(c.B)-int(c.G) > 100 }
	for _, c := range []struct {
		name    string
		options int
	}{{"short", 6}, {"long", 60}} {
		t.Run(c.name, func(t *testing.T) {
			o := openPicker(t, c.options, plain)
			surface := changed(o.closed, o.open, mark)
			if surface.Empty() {
				t.Fatal("the picker opened no surface")
			}
			d := distances(surface, o.window)
			shadowed := openPicker(t, c.options, tokens.PlatformLight)
			shadow := changed(shadowed.closed, shadowed.open, nil)
			t.Logf("window %v; surface %v in the window's coordinates; distance left %d, top %d, right %d, bottom %d; surface and shadow %v, clipped by the window to %v",
				o.window.Size(), surface.Sub(o.window.Min), d[0], d[1], d[2], d[3],
				shadow.Sub(o.window.Min), shadow.Intersect(o.window).Sub(o.window.Min))
			if !surface.In(o.window) {
				t.Fatalf("the surface %v is not inside the window %v", surface.Sub(o.window.Min), image.Rectangle{Max: o.window.Size()})
			}
			if c.options < 60 {
				return
			}
			middle := surface.Min.Add(surface.Size().Div(2))
			after := o.scroll(middle, 120)
			if moved := changed(o.closed, after, mark); moved != surface {
				t.Errorf("after a scroll the surface is at %v, want %v", moved.Sub(o.window.Min), surface.Sub(o.window.Min))
			}
			if rows := changed(o.open, after, nil); rows.Empty() || !rows.In(surface) {
				t.Errorf("a scroll over the surface changed the pixels in %v, want a change inside the surface %v", rows.Sub(o.window.Min), surface.Sub(o.window.Min))
			}
		})
	}
}
