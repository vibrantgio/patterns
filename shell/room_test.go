package shell_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/tokens"
)

// A tooltip surface placed past the window's edge paints into this band.
const roomMargin = 96

// No arrangement or tooltip paints this colour.
var roomMarker = color.NRGBA{R: 0xff, G: 0x00, B: 0xff, A: 0xff}

const roomTrigger = 16

// The slot moves the available room by the offset it places the tooltip at, as
// a caller of the shell does. The tooltip is shown only while the context holds
// showTooltips, so one window is captured with its tooltip shown and hidden.
func cornerTooltip(c tokens.PlatformColors) layout.Widget {
	props := tooltip.Props{
		Text:          "A tooltip at the window's edge",
		Placement:     tooltip.Bottom,
		AvailableRoom: attachment.AvailableRoom,
		Trigger: func(gtx layout.Context) layout.Dimensions {
			sz := image.Pt(roomTrigger, roomTrigger)
			paint.FillShape(gtx.Ops, c.SystemBlue, clip.Rect{Max: sz}.Op())
			return layout.Dimensions{Size: sz}
		},
	}
	sh := tokens.DefaultTypography.DeterministicShaper()
	shown := tooltip.Render(sh, props, true, c, tokens.Spacing, tokens.Radius, tokens.DefaultTypography.SmallSystemFont)
	hidden := tooltip.Render(sh, props, false, c, tokens.Spacing, tokens.Radius, tokens.DefaultTypography.SmallSystemFont)
	return func(gtx layout.Context) layout.Dimensions {
		tip := hidden
		if gtx.Values[showTooltips] == true {
			tip = shown
		}
		size := gtx.Constraints.Max
		off := size.Sub(image.Pt(roomTrigger, roomTrigger))
		st := op.Offset(off).Push(gtx.Ops)
		tgtx := attachment.AvailableRoomAt(gtx, off)
		tgtx.Constraints = layout.Exact(image.Pt(roomTrigger, roomTrigger))
		tip(tgtx)
		st.Pop()
		return layout.Dimensions{Size: size}
	}
}

const showTooltips = "room-test.show-tooltips"

// The band's pixels that differ between the two captures are what a shown
// tooltip painted past the window's edge. The pane's shadow reaches past the
// window's foot in both captures and is not counted.
func pixelsPastWindow(t *testing.T, size image.Point, setRoom bool, window layout.Widget) int {
	t.Helper()
	outer := size.Add(image.Pt(2*roomMargin, 2*roomMargin))
	capture := func(show bool) *image.RGBA {
		return golden.Capture(t, outer, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, roomMarker, clip.Rect{Max: outer}.Op())
			st := op.Offset(image.Pt(roomMargin, roomMargin)).Push(gtx.Ops)
			wgtx := gtx
			wgtx.Constraints = layout.Exact(size)
			wgtx.Values = map[string]any{showTooltips: show}
			if setRoom {
				wgtx = shell.WithAvailableRoom(wgtx, image.Rectangle{Max: size})
			}
			window(wgtx)
			st.Pop()
			return layout.Dimensions{Size: outer}
		})
	}
	shown, hidden := capture(true), capture(false)
	win := image.Rectangle{Max: size}.Add(image.Pt(roomMargin, roomMargin))
	n := 0
	for y := 0; y < outer.Y; y++ {
		for x := 0; x < outer.X; x++ {
			if !image.Pt(x, y).In(win) && shown.RGBAAt(x, y) != hidden.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// With no available room set the corner tooltip is drawn past the window's
// edge, which shows the band sees it.
func assertTooltipInsideWindow(t *testing.T, size image.Point, window layout.Widget) {
	t.Helper()
	if n := pixelsPastWindow(t, size, false, window); n == 0 {
		t.Fatalf("with no available room the corner tooltip painted nothing past the window: the test does not see it")
	}
	if n := pixelsPastWindow(t, size, true, window); n != 0 {
		t.Errorf("with the window's available room set, %d pixels were painted past the window's edge, want 0", n)
	}
}

func TestTooltipInTrailingSlotIsInsideWindow(t *testing.T) {
	c := tokens.PlatformLight
	size := twoColSize
	for _, tc := range []struct {
		name   string
		window func(gtx layout.Context) layout.Dimensions
	}{
		{"two-column-main", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, Main: cornerTooltip(c)}.Layout(gtx, c)
			return d
		}},
		{"two-column-main-first", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, Main: cornerTooltip(c), MainFirst: true}.Layout(gtx, c)
			return d
		}},
		{"two-column-inspector", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, Main: fillNothing,
				Inspector: cornerTooltip(c), InspectorWidth: 160, InspectorGap: 6}.Layout(gtx, c)
			return d
		}},
		{"two-column-footer", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, Main: fillNothing,
				Footer: cornerTooltip(c), FooterDepth: 22}.Layout(gtx, c)
			return d
		}},
		{"two-column-over", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, Main: fillNothing, Over: cornerTooltip(c)}.Layout(gtx, c)
			return d
		}},
		{"pane-column-rows", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Header: probe(c.SystemBlue, 184, 24), Rows: cornerTooltip(c)},
				Main: fillNothing}.Layout(gtx, c)
			return d
		}},
		{"pane-column-footer", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.TwoColumn{PaneWidth: 200, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing, Footer: cornerTooltip(c), FooterDepth: 22},
				Main: fillNothing}.Layout(gtx, c)
			return d
		}},
		{"three-column-main", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.ThreeColumn{PaneWidth: 200, ListWidth: 240, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, List: shell.ListColumn{Rows: fillNothing},
				Main: cornerTooltip(c)}.Layout(gtx, c)
			return d
		}},
		{"three-column-main-first", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.ThreeColumn{PaneWidth: 200, ListWidth: 240, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, List: shell.ListColumn{Rows: fillNothing},
				Main: cornerTooltip(c), MainFirst: true}.Layout(gtx, c)
			return d
		}},
		{"three-column-footer", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.ThreeColumn{PaneWidth: 200, ListWidth: 240, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, List: shell.ListColumn{Rows: fillNothing},
				Main: fillNothing, Footer: cornerTooltip(c), FooterDepth: 22}.Layout(gtx, c)
			return d
		}},
		{"list-column-rows", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.ThreeColumn{PaneWidth: 200, ListWidth: 240, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing}, List: shell.ListColumn{Rows: cornerTooltip(c)},
				Main: fillNothing}.Layout(gtx, c)
			return d
		}},
		{"list-column-footer", func(gtx layout.Context) layout.Dimensions {
			d, _ := shell.ThreeColumn{PaneWidth: 200, ListWidth: 240, Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Pane: shell.PaneColumn{Rows: fillNothing},
				List: shell.ListColumn{Rows: fillNothing, Footer: cornerTooltip(c), FooterDepth: 22},
				Main: fillNothing}.Layout(gtx, c)
			return d
		}},
		{"pane-frame-main", func(gtx layout.Context) layout.Dimensions {
			return shell.PaneFrame{Surface: c.WindowBackground, ContentFill: c.TextBackground,
				Sidebar: fillNothing, Main: cornerTooltip(c)}.Layout(gtx, c)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertTooltipInsideWindow(t, size, tc.window)
		})
	}
}
