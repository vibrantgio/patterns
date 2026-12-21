package notifications_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/toast"
	"github.com/vibrantgio/patterns/notifications"
	"github.com/vibrantgio/theme/tokens"
)

const (
	frameW, frameH = 320, 240
)

var (
	frameSize = image.Pt(frameW, frameH)
	// Sharp corner radius. Anti-aliased rounded corners vary slightly
	// between GPU contexts, breaking determinism.
	sharpRadius = tokens.RadiusScale{}
)

// The default typography's faces are pinned and system fonts are off, so
// the stored images are the same on every machine.
func defaultShaper(t *testing.T) *text.Shaper {
	t.Helper()
	return tokens.DefaultTypography.DeterministicShaper()
}

func scene(w layout.Widget, bg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(gtx)
	}
}

// ASCII only: Latin text in Roboto rasterises identically on every machine,
// and no symbol reaches a stored image.
func noteText(status toast.Status) string {
	switch status {
	case toast.Success:
		return "Workspace saved"
	case toast.Warning:
		return "Connection is slow"
	case toast.Error:
		return "Upload failed"
	default:
		return "Syncing tokens"
	}
}

func item(id int64, status toast.Status) notifications.Notification {
	return notifications.Notification{ID: id, Status: status, Text: noteText(status)}
}

// The scenes composite over the platform's chrome material, so a toast fill
// that stops separating from real app backgrounds fails the diff instead of
// hiding behind an arbitrary grey.
func TestColumnGolden(t *testing.T) {
	shaper := defaultShaper(t)
	lightBG := tokens.PlatformLight.SidebarMaterial
	darkBG := tokens.PlatformDark.SidebarMaterial

	cases := []struct {
		name   string
		props  notifications.Props
		items  []notifications.Notification
		colors tokens.PlatformColors
		bg     color.NRGBA
	}{
		{
			name:   "light-empty",
			props:  notifications.Props{Position: notifications.TopRight, Shaper: shaper},
			items:  nil,
			colors: tokens.PlatformLight,
			bg:     lightBG,
		},
		{
			name:  "light-three-stacked",
			props: notifications.Props{Position: notifications.TopRight, Shaper: shaper},
			items: []notifications.Notification{
				item(1, toast.Info),
				item(2, toast.Success),
				item(3, toast.Warning),
			},
			colors: tokens.PlatformLight,
			bg:     lightBG,
		},
		{
			name:   "dark-warning-toast",
			props:  notifications.Props{Position: notifications.BottomRight, Shaper: shaper},
			items:  []notifications.Notification{item(1, toast.Warning)},
			colors: tokens.PlatformDark,
			bg:     darkBG,
		},
		{
			name:  "light-bottom-center",
			props: notifications.Props{Position: notifications.BottomCenter, Shaper: shaper},
			items: []notifications.Notification{
				item(1, toast.Info),
				item(2, toast.Success),
			},
			colors: tokens.PlatformLight,
			bg:     lightBG,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := notifications.Render(shaper, tc.props, tc.items, tc.colors, tokens.Spacing, sharpRadius, tokens.DefaultTypography.SmallSystemFont)
			golden.Render(t, tc.name, frameSize, scene(w, tc.bg))
		})
	}
}

func TestEmptyAndPopulatedColumnsDiffer(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}
	props := notifications.Props{Position: notifications.TopRight, Shaper: shaper}

	empty := notifications.Render(shaper, props, nil, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography.SmallSystemFont)
	full := notifications.Render(shaper, props, []notifications.Notification{item(1, toast.Info)}, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography.SmallSystemFont)

	imgE := golden.Capture(t, frameSize, scene(empty, bg))
	imgF := golden.Capture(t, frameSize, scene(full, bg))
	if n := golden.PixelDiff(imgE, imgF); n == 0 {
		t.Error("empty and populated columns render identically; expected a toast to appear when populated")
	}
}

func TestColumnPositionAnchoring(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 128, G: 128, B: 128, A: 255}
	items := []notifications.Notification{item(1, toast.Info)}

	tr := notifications.Render(shaper, notifications.Props{Position: notifications.TopRight, Shaper: shaper}, items, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography.SmallSystemFont)
	bl := notifications.Render(shaper, notifications.Props{Position: notifications.BottomLeft, Shaper: shaper}, items, tokens.PlatformLight, tokens.Spacing, sharpRadius, tokens.DefaultTypography.SmallSystemFont)

	imgTR := golden.Capture(t, frameSize, scene(tr, bg))
	imgBL := golden.Capture(t, frameSize, scene(bl, bg))
	if n := golden.PixelDiff(imgTR, imgBL); n == 0 {
		t.Error("TopRight and BottomLeft columns render identically; expected corner anchoring")
	}
}
