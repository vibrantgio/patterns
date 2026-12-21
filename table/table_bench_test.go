package table_test

import (
	"fmt"
	"image"
	"strconv"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/patterns/table"
	"github.com/vibrantgio/theme/tokens"
)

// ns/op stays roughly flat as N grows from 10 to 10000; a table that
// iterated rows during header or width computation would show O(N) growth.
func BenchmarkTableLayout(b *testing.B) {
	shaper := tokens.DefaultTypography.DeterministicShaper()
	cols := []table.Column[row]{
		{Header: "ID", Width: unit.Dp(80), Sortable: true, Cell: idCell(shaper)},
		{Header: "Name", Sortable: true, Cell: nameCell(shaper)},
		{Header: "Value", Width: unit.Dp(120), Cell: valueCell(shaper)},
	}
	frame := image.Pt(viewW, viewH)

	for _, n := range []int{10, 100, 1000, 10000} {
		items := makeRows(n)
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			w := table.Render(shaper, cols, items, table.Sort{Column: 1, Asc: true},
				tokens.PlatformLight, tokens.Spacing, tokens.DefaultTypography.SystemFont, tokens.Comfortable, nil)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var ops op.Ops
				gtx := layout.Context{
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(frame),
					Ops:         &ops,
				}
				w(gtx)
			}
		})
	}
}

// The 4× tolerance absorbs GC and timer jitter, and a real O(N) regression
// shows about 100× growth.
func TestBenchmarkConfirmsConstantCost(t *testing.T) {
	shaper := tokens.DefaultTypography.DeterministicShaper()
	cols := []table.Column[row]{
		{Header: "ID", Width: unit.Dp(80), Sortable: true, Cell: idCell(shaper)},
		{Header: "Name", Sortable: true, Cell: nameCell(shaper)},
		{Header: "Value", Width: unit.Dp(120), Cell: valueCell(shaper)},
	}

	measure := func(n int) int64 {
		items := makeRows(n)
		w := table.Render(shaper, cols, items, table.Sort{Column: 1, Asc: true},
			tokens.PlatformLight, tokens.Spacing, tokens.DefaultTypography.SystemFont, tokens.Comfortable, nil)
		result := testing.Benchmark(func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var ops op.Ops
				gtx := layout.Context{
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(image.Pt(viewW, viewH)),
					Ops:         &ops,
				}
				w(gtx)
			}
		})
		return result.NsPerOp()
	}

	small := measure(100)
	large := measure(10000)
	if small <= 0 {
		t.Skip("benchmark produced no samples")
	}
	const maxRatio = 4
	if large > small*maxRatio {
		t.Errorf("layout cost not O(visible): N=100 → %d ns/op, N=10000 → %d ns/op (%.1f×); want ≤ %d×",
			small, large, float64(large)/float64(small), maxRatio)
	}
}

type row struct {
	ID    int
	Name  string
	Value float64
}

func makeRows(n int) []row {
	out := make([]row, n)
	for i := range out {
		out[i] = row{ID: i, Name: "row-" + strconv.Itoa(i), Value: float64(i) * 1.5}
	}
	return out
}

func idCell(shaper *text.Shaper) func(row) layout.Widget {
	return func(r row) layout.Widget {
		return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, strconv.Itoa(r.ID))
	}
}

func nameCell(shaper *text.Shaper) func(row) layout.Widget {
	return func(r row) layout.Widget {
		return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, r.Name)
	}
}

func valueCell(shaper *text.Shaper) func(row) layout.Widget {
	return func(r row) layout.Widget {
		return table.RenderTextCell(shaper, tokens.PlatformLight, tokens.DefaultTypography.SystemFont, strconv.FormatFloat(r.Value, 'f', 2, 64))
	}
}
