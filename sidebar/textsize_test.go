package sidebar_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/theme/tokens"
)

// TestRowsAtThePlatformsTextSizeAreTheMeasuredConstants holds the zero Rows
// to the package's measured constants, so a sidebar that never sets a text
// size draws as the platform's Medium setting does.
func TestRowsAtThePlatformsTextSizeAreTheMeasuredConstants(t *testing.T) {
	for _, r := range []sidebar.Rows{{}, sidebar.RowsAt(0)} {
		got := []unit.Dp{r.Height(), r.SymbolBox(), r.TitleInset(), r.SectionHeight(), r.SectionCapTop(), r.SectionBaseline(), r.DisclosureBox()}
		want := []unit.Dp{sidebar.RowHeight, sidebar.SymbolBox, sidebar.TitleInset, sidebar.SectionHeight, sidebar.SectionCapTop, sidebar.SectionBaseline, sidebar.DisclosureBox}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("size %d, value %d: got %v, want %v", r.TextSize(), i, got[i], want[i])
			}
		}
		if s := r.Style(tokens.DefaultTypography.SystemFont); s != tokens.DefaultTypography.SystemFont {
			t.Errorf("the title's role moved at the platform's text size: %+v", s)
		}
	}
}

// TestRowsGiveTheSmallSettingAt11Points holds the rule to the platform's
// Small setting: at 11 pt text the row is 24 dp and the title's column moves
// 4 dp toward the symbol, as finder-sidebar-small-{light,dark}.png measures.
// The row stops at the Small row below 11 pt; the other sizes follow the same rates.
func TestRowsGiveTheSmallSettingAt11Points(t *testing.T) {
	cases := []struct {
		size                 tokens.TextSize
		row, box, title, txt float32
	}{
		{tokens.TextSizeSmallest, 24, 18, 42, 10},
		{-2, 24, 20, 44, 11},
		{0, 32, 24, 48, 13},
		{tokens.TextSizeLargest, 44, 30, 54, 16},
	}
	for _, c := range cases {
		r := sidebar.RowsAt(c.size)
		if r.Height() != unit.Dp(c.row) || r.SymbolBox() != unit.Dp(c.box) || r.TitleInset() != unit.Dp(c.title) {
			t.Errorf("size %d: row %v box %v title %v, want %v %v %v", c.size, r.Height(), r.SymbolBox(), r.TitleInset(), c.row, c.box, c.title)
		}
		if got := r.Style(tokens.DefaultTypography.SystemFont).Size; got != c.txt {
			t.Errorf("size %d: the title is %v pt, want %v", c.size, got, c.txt)
		}
		// The gap between the symbol's box and the title keeps its size.
		if gap := r.TitleInset() - sidebar.SymbolInset - r.SymbolBox(); gap != sidebar.TitleInset-sidebar.SymbolInset-sidebar.SymbolBox {
			t.Errorf("size %d: the gap is %v", c.size, gap)
		}
	}
	var r sidebar.Rows
	r.SetTextSize(99)
	if r.TextSize() != tokens.TextSizeLargest {
		t.Errorf("SetTextSize(99) gave %d, want the largest", r.TextSize())
	}
}

// TestSidebarAtThePlatformsTextSizeDrawsAsWithout holds a sidebar given the
// platform's text size to the pixels of one given none.
func TestSidebarAtThePlatformsTextSizeDrawsAsWithout(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	draw := func(rows *sidebar.Rows) *image.RGBA {
		props := sidebar.Props{Items: sectionItems(), Shaper: shaper, Rows: rows}
		w := sidebar.Render(shaper, props, false, tokens.PlatformLight, tokens.Spacing,
			tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
		return golden.Capture(t, expandedSize, scene(w, bg))
	}
	zero := sidebar.RowsAt(0)
	if d := golden.PixelDiff(draw(nil), draw(&zero)); d != 0 {
		t.Fatalf("the platform's text size moved %d pixels", d)
	}
}

// textSizeItems are the rows the text size goldens show: symbols, counts, a
// section heading and the selected row.
func textSizeItems() []sidebar.Item {
	folder := icons.Mark(icons.Folder)
	click := func(_ layout.Context) {}
	return []sidebar.Item{
		{Icon: icons.Mark(icons.Document), Title: "All Notes", Count: "128", OnClick: click},
		{Icon: icons.Mark(icons.Document), Title: "Recently Deleted", Count: "2", OnClick: click},
		{Icon: folder, Title: "Tokens", Count: "46", Section: "My Folders", Active: true, OnClick: click},
		{Icon: folder, Title: "Colour", Count: "16", OnClick: click},
		{Icon: folder, Title: "Type", OnClick: click},
	}
}

// TestSidebarTextSizeGolden records or diffs a sidebar with a section
// heading, rows with symbols and counts and a selected row, at the smallest,
// the platform's and the largest text size, in light and in dark.
func TestSidebarTextSizeGolden(t *testing.T) {
	shaper := defaultShaper(t)
	frame := image.Pt(expandedW, 320)
	schemes := []struct {
		name   string
		colors tokens.PlatformColors
		bg     color.NRGBA
	}{
		{"light", tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255}},
		{"dark", tokens.PlatformDark, color.NRGBA{R: 20, G: 20, B: 20, A: 255}},
	}
	sizes := []struct {
		name string
		size tokens.TextSize
	}{
		{"smallest", tokens.TextSizeSmallest},
		{"platform", 0},
		{"largest", tokens.TextSizeLargest},
	}
	for _, sc := range schemes {
		for _, sz := range sizes {
			name := "textsize-" + sz.name + "-" + sc.name
			t.Run(name, func(t *testing.T) {
				rows := sidebar.RowsAt(sz.size)
				props := sidebar.Props{Items: textSizeItems(), Shaper: shaper, Rows: &rows}
				w := sidebar.Render(shaper, props, false, sc.colors, tokens.Spacing,
					tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)
				golden.Render(t, name, frame, scene(w, sc.bg))
			})
		}
	}
}

// pillRun returns the first and last rows of the frame, down column x, that
// hold the selected row's grey pill, and -1, -1 when none does.
func pillRun(img image.Image, x int) (int, int) {
	want := sidebar.SelectionFill(tokens.PlatformLight, true)
	first, last := -1, -1
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		r, g, bl, _ := img.At(x, y).RGBA()
		if uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(bl>>8) == want.B {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	return first, last
}

// TestSidebarTextSizeKeepsTheSelectedRowInView changes the text size of a
// rail longer than its frame, with a section above the selected row, from
// the platform's to the largest between two layouts. A selected row that the
// viewport showed in part comes whole into view at the new height. A
// selected row out of view stays out of view.
func TestSidebarTextSizeKeepsTheSelectedRowInView(t *testing.T) {
	shaper := defaultShaper(t)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	toggle := int(tokens.Comfortable.ControlHeight)
	x := expandedW - 50 // inside the pill, clear of its corners and of the titles

	for _, tc := range []struct {
		name   string
		active int
		shown  bool
	}{
		{"shown in part", 5, true},
		{"out of view", 15, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := navItems(20, tc.active)
			items[3].Section = "My Folders"
			var rows sidebar.Rows
			props := sidebar.Props{Items: items, Shaper: shaper, Rows: &rows}
			w := sidebar.Render(shaper, props, false, tokens.PlatformLight, tokens.Spacing,
				tokens.DefaultTypography.SystemFont, sidebar.SectionStyle(tokens.DefaultTypography), tokens.Comfortable)

			first, last := pillRun(golden.Capture(t, expandedSize, scene(w, bg)), x)
			if tc.shown && (first < 0 || last != frameH-1) {
				t.Fatalf("at the platform's text size the pill runs %d–%d, want it cut by the frame's bottom", first, last)
			}
			if !tc.shown && first >= 0 {
				t.Fatalf("at the platform's text size the pill shows at %d–%d", first, last)
			}

			rows.SetTextSize(tokens.TextSizeLargest)
			first, last = pillRun(golden.Capture(t, expandedSize, scene(w, bg)), x)
			if !tc.shown {
				if first >= 0 {
					t.Fatalf("a selected row out of view came into view at %d–%d", first, last)
				}
				return
			}
			h := int(rows.Height())
			if first < toggle || last != frameH-1 || last-first+1 != h {
				t.Fatalf("at the largest text size the pill runs %d–%d, want %d rows ending on the frame's last row %d", first, last, h, frameH-1)
			}
		})
	}
}
