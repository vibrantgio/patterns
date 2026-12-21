package settings

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/textsize"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// resolved returns the first layout.Widget of the window's own layer for s, in
// the theme th, with a sizer that records the height that the layer asks
// for.
func resolved(t *testing.T, s *Settings, th theme.Theme) (layout.Widget, *unit.Dp) {
	t.Helper()
	s.theme = rx.Of(th)
	asked := new(unit.Dp)
	w, err := golden.Resolve(s.layer(sizeFunc(func(_, h unit.Dp) { *asked = h }), s.windowTheme()))
	if err != nil {
		t.Fatal(err)
	}
	return w, asked
}

// A group's content stands on the window's fill: the window's own layout
// gives the fill to each group's content, with no fill set by the test.
func TestAGroupsContentStandsOnTheWindowsFill(t *testing.T) {
	for _, p := range []tokens.PlatformColors{tokens.PlatformLight, tokens.PlatformDark} {
		var got []any
		probe := func(rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
			return rx.Of[layout.Widget](func(gtx layout.Context) layout.Dimensions {
				fill, ok := typeset.Fill(gtx)
				got = append(got, fill, ok)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(40))}
			})
		}
		s := New(nil, Group{Title: "General", Content: probe}, Group{Content: probe})
		w, _ := resolved(t, s, golden.StaticTheme(p))
		w(layout.Context{
			Ops:         new(op.Ops),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(Width, 300)),
		})
		want := []any{p.WindowBackground, true, p.WindowBackground, true}
		if len(got) != len(want) {
			t.Fatalf("the contents drew %d times, want 2", len(got)/2)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("the contents saw the fill %v, want %v", got, want)
				break
			}
		}
	}
}

// Goldens of the whole Settings window with the text size's group, in
// light and in dark, drawn through the window's own layout: the hairline
// group, its padding and the row. The window is as tall as the layer asks.
func TestSettingsWindowWithTheTextSizeGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		p    tokens.PlatformColors
	}{{"window-textsize-light", tokens.PlatformLight}, {"window-textsize-dark", tokens.PlatformDark}} {
		t.Run(c.name, func(t *testing.T) {
			size := textsize.New()
			s := New(nil, Group{Content: size.SettingsContent})
			w, asked := resolved(t, s, golden.StaticTheme(c.p))
			// The first layout asks for the height that the group needs.
			golden.Capture(t, image.Pt(Width, 200), w)
			margin, pad := unit.Dp(tokens.Spacing.S5), unit.Dp(tokens.Spacing.S4)
			if want := margin + pad + 40 + pad + margin; *asked != want {
				t.Fatalf("the window asks for %v dp, want %v", *asked, want)
			}
			golden.Render(t, c.name, image.Pt(Width, int(*asked)), w)
		})
	}
}
