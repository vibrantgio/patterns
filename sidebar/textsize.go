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

// Rows is a list in sidebar rows at one text size: the rows of a sidebar,
// with their text and symbols, and its section headings. The zero value is
// the platform's text size, where every size is the package's measured
// constant. A sidebar takes it through [Props.Rows]. A list in sidebar rows
// outside a sidebar reads its sizes here and paints its parts through the
// methods below.
//
// The rows follow the text size from the platform's sidebar row. The
// platform's setting for the sidebar's icon size is not read: the rows at
// the platform's text size are the Medium setting's, which is the
// platform's default.
//
// The rule, DERIVED from two MEASURED settings. The platform draws a sidebar
// at the Small icon size with 11 pt text and at Medium with 13 pt text, in
// finder-sidebar-{small,medium}-{light,dark}.png. Between the two, the row
// grows 8 px, the icon 4 px and the title's first column 4 px. The rule
// takes these as rates per point of text: [RowPerPoint] for the row, and
// [SymbolPerPoint] for the symbol's box and the title's column. The text
// takes the text size's ratio, as every typography role does: 11 pt is the
// Small setting's text exactly. The rule gives the Small setting's row at
// 11 pt, where the content list's rule ([tokens.TextSize.Ratio] for every
// size) gives 27 px against the measured 24. The rule is linear past the two
// settings, which no capture holds.
//
// The section's block, its heading's line and its disclosure take the text
// size's ratio, as the content list's rule does. No capture holds a section
// heading at the Small setting. The insets keep their measured values:
// [SymbolInset], [CountInset], [SectionInset], [SelectionInset],
// [SelectionRadius] and [DisclosureInset]. The symbol's leading edge stands
// at the same column at Small and at Medium, and the gap between the
// symbol's box and the title keeps its 7 dp.
type Rows struct {
	size tokens.TextSize
}

// RowPerPoint and SymbolPerPoint are how much a sidebar's row and its symbol
// grow for each point of the rows' text.
//
// MEASURED off finder-sidebar-{small,medium}-{light,dark}.png. The rows'
// pitch is 24 px at Small and 32 px at Medium, with 11 pt and 13 pt text:
// (32 − 24) ÷ 2 = 4. The icon runs 14 rows at Small and 18 at Medium:
// (18 − 14) ÷ 2 = 2. The titles' first full column is x 51 at Small and x 55
// at Medium, with the icon's leading edge at x 27 in both: (55 − 51) ÷ 2 = 2.
const (
	RowPerPoint    unit.Dp = 4
	SymbolPerPoint unit.Dp = 2
)

// RowsAt returns the rows at the text size size.
func RowsAt(size tokens.TextSize) Rows { return Rows{size: size.Clamp()} }

// SetTextSize gives r the text size size. Zero is the platform's text size.
// It is cheap: an application calls it before each layout with the text
// size of the frame's textsize.Value, and the next layout of the sidebar
// draws at it.
func (r *Rows) SetTextSize(size tokens.TextSize) { r.size = size.Clamp() }

// TextSize returns the text size r is at.
func (r Rows) TextSize() tokens.TextSize { return r.size }

// points returns how many points the rows' text is above the platform's.
func (r Rows) points() unit.Dp {
	return unit.Dp(r.size.Points() - tokens.PlatformTextSizePt)
}

// scaled returns d times the text size's ratio.
func (r Rows) scaled(d unit.Dp) unit.Dp {
	if r.size.IsPlatform() {
		return d
	}
	return d * unit.Dp(r.size.Ratio())
}

// smallestRow is the row's lowest height: the platform's row at the Small
// icon size, 24 dp, MEASURED in finder-sidebar-small-{light,dark}.png. The
// rule stops there. Only the row's height stops: the text, the symbol's box
// and the title's column keep the rule's values.
const smallestRow unit.Dp = 24

// Height returns the row's height: [RowHeight] at the platform's text size,
// and never under the platform's Small row.
func (r Rows) Height() unit.Dp {
	return max(RowHeight+RowPerPoint*r.points(), smallestRow)
}

// SymbolBox returns the side of the symbol's square: [SymbolBox] at the
// platform's text size.
func (r Rows) SymbolBox() unit.Dp { return SymbolBox + SymbolPerPoint*r.points() }

// TitleInset returns the title's column, in from the rail's leading edge:
// [TitleInset] at the platform's text size. The title moves with the
// symbol's box, so the gap between them keeps its size.
func (r Rows) TitleInset() unit.Dp { return TitleInset + SymbolPerPoint*r.points() }

// SectionHeight returns the block a section's heading stands in above its
// first row: [SectionHeight] at the platform's text size.
func (r Rows) SectionHeight() unit.Dp { return r.scaled(SectionHeight) }

// SectionCapTop returns how far down the block the heading's cap top
// stands: [SectionCapTop] at the platform's text size.
func (r Rows) SectionCapTop() unit.Dp { return r.scaled(SectionCapTop) }

// SectionBaseline returns how far down the block the heading's baseline
// stands: [SectionBaseline] at the platform's text size.
func (r Rows) SectionBaseline() unit.Dp { return r.scaled(SectionBaseline) }

// DisclosureBox returns the side of a section's disclosure square:
// [DisclosureBox] at the platform's text size.
func (r Rows) DisclosureBox() unit.Dp { return r.scaled(DisclosureBox) }

// Style returns a role at the rows' text size: the role as given at the
// platform's text size. A row's title, its count and a section's heading
// take the role through it. Pass the role as [tokens.DefaultTypography]
// holds it, because a role already at the text size gets the ratio twice.
func (r Rows) Style(role tokens.TextStyle) tokens.TextStyle { return role.AtTextSize(r.size) }

// PaintSymbol is [PaintSymbol] at the rows' text size: a [Rows.SymbolBox]
// square [SymbolInset] in from the block's leading edge, centred on its
// height. It reports the block it filled, [Rows.TitleInset] wide.
func (r Rows) PaintSymbol(gtx layout.Context, mark icons.Painter, size image.Point, fg color.NRGBA) layout.Dimensions {
	paintSymbolAt(gtx, mark, size, gtx.Dp(SymbolInset), gtx.Dp(r.SymbolBox()), fg)
	return layout.Dimensions{Size: image.Pt(gtx.Dp(r.TitleInset()), size.Y)}
}

// PaintSection is [PaintSection] at the rows' text size: the heading at
// [SectionInset], its baseline [Rows.SectionBaseline] down the block. style
// is the role at the platform's text size; the rows set it at theirs.
func (r Rows) PaintSection(gtx layout.Context, shaper *text.Shaper, heading string, style tokens.TextStyle, size image.Point, fg color.NRGBA) layout.Dimensions {
	return paintSection(gtx, shaper, heading, r.Style(style), size, gtx.Dp(r.SectionBaseline()), fg)
}

// PaintDisclosure is [PaintDisclosure] at the rows' text size: a
// [Rows.DisclosureBox] square [DisclosureInset] in from the block's
// trailing edge, centred on the heading's line.
func (r Rows) PaintDisclosure(gtx layout.Context, open bool, size image.Point, fg color.NRGBA) layout.Dimensions {
	line := (gtx.Dp(r.SectionCapTop()) + gtx.Dp(r.SectionBaseline())) / 2
	return paintDisclosure(gtx, open, size, gtx.Dp(r.DisclosureBox()), line, fg)
}

// PaintCount is [PaintCount] at the rows' text size. style is the role at
// the platform's text size; the rows set it at theirs. The count keeps its
// measured column.
func (r Rows) PaintCount(gtx layout.Context, shaper *text.Shaper, txt string, style tokens.TextStyle, size image.Point, fg color.NRGBA) int {
	return PaintCount(gtx, shaper, txt, r.Style(style), size, fg)
}

// KeepPlace keeps the reader's place in a list in sidebar rows when the
// rows' heights change between two layouts of n rows, as a change of text
// size changes them. before and after give row i's height in pixels at the
// previous layout and at the next one. A caller calls it before the next
// layout, and only when a height changed.
//
// It does what a content list does when its row height changes. The row at
// the top of the viewport stays at the top, and the offset into it keeps
// its share of the row. A selected row that the viewport showed, whole or in
// part, then moves the short way into view at the new heights. A selected
// row out of view stays out of view.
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
			// The selected row's bottom lands on the viewport's bottom.
			// The list moves past the rows the offset covers.
			off += top + h - vp
		}
	}
	state.ScrollTo(first)
	state.ScrollPixels(off)
}

// heightOf returns the height in pixels of each of items' rows at p: the
// row, and the section block above a row that begins a section.
func (p place) heightOf(items []Item) func(i int) int {
	return func(i int) int {
		if i >= 0 && i < len(items) && items[i].Section != "" {
			return p.row + p.head
		}
		return p.row
	}
}
