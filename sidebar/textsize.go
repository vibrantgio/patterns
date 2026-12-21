package sidebar

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/theme/tokens"
)

// The zero value is the platform's text size. The platform's setting for the
// sidebar's icon size is not read: the rows at the platform's text size are
// the Medium setting's, which is the platform's default.
//
// DERIVED from two MEASURED settings, finder-sidebar-{small,medium}-{light,dark}.png:
// the platform draws the Small icon size with 11 pt text and Medium with
// 13 pt text. Between the two, the row grows 8 px, the icon 4 px and the
// title's first column 4 px. At 11 pt the content list's rule
// ([tokens.TextSize.Ratio] for every size) gives 27 px against the measured
// 24. The rule is linear past the two settings, which no capture holds.
//
// No capture holds a section heading at the Small setting, so the section's
// block, its heading's line and its disclosure take the text size's ratio.
// The insets keep their measured values: the symbol's leading edge stands
// at the same column at Small and at Medium, and the gap between the
// symbol's box and the title keeps its 7 dp.
type Rows struct {
	size tokens.TextSize
}

// MEASURED off finder-sidebar-{small,medium}-{light,dark}.png. The rows'
// pitch is 24 px at Small and 32 px at Medium, with 11 pt and 13 pt text:
// (32 − 24) ÷ 2 = 4. The icon runs 14 rows at Small and 18 at Medium:
// (18 − 14) ÷ 2 = 2. The titles' first full column is x 51 at Small and x 55
// at Medium, with the icon's leading edge at x 27 in both: (55 − 51) ÷ 2 = 2.
const (
	RowPerPoint    unit.Dp = 4
	SymbolPerPoint unit.Dp = 2
)

func RowsAt(size tokens.TextSize) Rows { return Rows{size: size.Clamp()} }

// Zero is the platform's text size. An application calls it before each
// layout with the text size of the frame's textsize.Value, and the next
// layout of the sidebar draws at it.
func (r *Rows) SetTextSize(size tokens.TextSize) { r.size = size.Clamp() }

func (r Rows) TextSize() tokens.TextSize { return r.size }

func (r Rows) points() unit.Dp {
	return unit.Dp(r.size.Points() - tokens.PlatformTextSizePt)
}

func (r Rows) scaled(d unit.Dp) unit.Dp {
	if r.size.IsPlatform() {
		return d
	}
	return d * unit.Dp(r.size.Ratio())
}

// MEASURED in finder-sidebar-small-{light,dark}.png: the platform's row at
// the Small icon size. Only the row's height stops here: the text, the
// symbol's box and the title's column keep the rule's values.
const smallestRow unit.Dp = 24

func (r Rows) Height() unit.Dp {
	return max(RowHeight+RowPerPoint*r.points(), smallestRow)
}

func (r Rows) SymbolBox() unit.Dp { return SymbolBox + SymbolPerPoint*r.points() }

// The result is in from the rail's leading edge. The title moves with the
// symbol's box, so the gap between them keeps its size.
func (r Rows) TitleInset() unit.Dp { return TitleInset + SymbolPerPoint*r.points() }

func (r Rows) SectionHeight() unit.Dp { return r.scaled(SectionHeight) }

func (r Rows) SectionCapTop() unit.Dp { return r.scaled(SectionCapTop) }

func (r Rows) SectionBaseline() unit.Dp { return r.scaled(SectionBaseline) }

func (r Rows) DisclosureBox() unit.Dp { return r.scaled(DisclosureBox) }

// Pass the role as [tokens.DefaultTypography] holds it, because a role
// already at the text size gets the ratio twice.
func (r Rows) Style(role tokens.TextStyle) tokens.TextStyle { return role.AtTextSize(r.size) }

// It reports the block it filled, [Rows.TitleInset] wide, the column the
// name beside it begins at.
func (r Rows) PaintSymbol(gtx layout.Context, mark icons.Painter, size image.Point, fg color.NRGBA) layout.Dimensions {
	paintSymbolAt(gtx, mark, size, gtx.Dp(SymbolInset), gtx.Dp(r.SymbolBox()), fg)
	return layout.Dimensions{Size: image.Pt(gtx.Dp(r.TitleInset()), size.Y)}
}

// style is the role at the platform's text size; the rows set it at theirs.
func (r Rows) PaintSection(gtx layout.Context, shaper *text.Shaper, heading string, style tokens.TextStyle, size image.Point, fg color.NRGBA) layout.Dimensions {
	return paintSection(gtx, shaper, heading, r.Style(style), size, gtx.Dp(r.SectionBaseline()), fg)
}

func (r Rows) PaintDisclosure(gtx layout.Context, open bool, size image.Point, fg color.NRGBA) layout.Dimensions {
	line := (gtx.Dp(r.SectionCapTop()) + gtx.Dp(r.SectionBaseline())) / 2
	return paintDisclosure(gtx, open, size, gtx.Dp(r.DisclosureBox()), line, fg)
}

// style is the role at the platform's text size; the rows set it at theirs.
func (r Rows) PaintCount(gtx layout.Context, shaper *text.Shaper, txt string, style tokens.TextStyle, size image.Point, fg color.NRGBA) int {
	return PaintCount(gtx, shaper, txt, r.Style(style), size, fg)
}

// It does what a content list does when its row height changes. n is the
// number of rows.
// before and after give row i's height in pixels at the previous layout and
// at the next one. A caller calls it before the next layout, and only when a
// height changed.
func KeepPlace(state *list.State, n int, before, after func(i int) int) {
	p := state.Position()
	vp := state.Viewport()
	if n == 0 || vp <= 0 || p.First < 0 || p.First >= n {
		return
	}
	sel := state.Selected()
	shown := false
	if sel >= p.First && sel < n {
		top := -p.Offset
		for i := p.First; i < sel && top < vp; i++ {
			top += before(i)
		}
		shown = top < vp && top+before(sel) > 0
	}
	first, off := p.First, p.Offset
	if b := before(first); b > 0 {
		off = off * after(first) / b
	}
	if shown {
		top := -off
		for i := first; i < sel; i++ {
			top += after(i)
		}
		h := after(sel)
		switch {
		case top < 0:
			first, off = sel, 0
		case top+h > vp:
			off += top + h - vp
		}
	}
	state.ScrollTo(first)
	state.ScrollPixels(off)
}

// The height is in pixels and includes the section block above a row that
// begins a section.
func (p place) heightOf(items []Item) func(i int) int {
	return func(i int) int {
		if i >= 0 && i < len(items) && items[i].Section != "" {
			return p.row + p.head
		}
		return p.row
	}
}
