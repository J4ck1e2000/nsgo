package plot

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDefaultTickTextParity(t *testing.T) {
	ref := func(value float64, precision int) string {
		if !isFinite(value) {
			return ""
		}
		scale := math.Pow(10, float64(precision))
		fixed := strconv.FormatFloat(math.Round(math.Abs(value)*scale)/scale, 'f', precision, 64)
		whole, fraction, dotted := strings.Cut(fixed, ".")
		var b strings.Builder
		if value < 0 && strings.Trim(fixed, "0.") != "" {
			b.WriteRune('−')
		}
		for i, c := range whole {
			if i > 0 && (len(whole)-i)%3 == 0 {
				b.WriteByte(',')
			}
			b.WriteRune(c)
		}
		if dotted {
			fmt.Fprintf(&b, ".%s", fraction)
		}
		return b.String()
	}
	vals := []float64{
		math.NaN(), math.Inf(1), math.Inf(-1),
		0, -0.0, -0.0001, -0.005, -0.01, -1, -999, -1000, -1234567.89,
		0.0001, 1, 99, 100, 999, 1000, 12345.6789, 1000000000.5,
	}
	for _, prec := range []int{0, 1, 2, 3, 4, 6} {
		for _, v := range vals {
			if got, want := defaultTickText(v, prec), ref(v, prec); got != want {
				t.Fatalf("defaultTickText(%v, %d) = %q, want %q", v, prec, got, want)
			}
		}
	}
}

func TestScaleTicksParity(t *testing.T) {
	refTicks := func(m axisMap, n int, values []float64) []float32 {
		if m.kind == axisLinear && values != nil {
			n = len(values)
		}
		out := make([]float32, n)
		for i := range out {
			v := float64(i)
			if m.kind == axisLinear && values != nil {
				v = values[i]
			}
			at, ok := m.tick(v)
			if !ok {
				at = float32(math.NaN())
			}
			out[i] = at
		}
		return out
	}
	sameFloat32s := func(a, b []float32) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if math.IsNaN(float64(a[i])) && math.IsNaN(float64(b[i])) {
				continue
			}
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	vals := []float64{-10, 0, math.NaN(), 25.5, math.Inf(1), 100}
	maps := []axisMap{
		{kind: axisLinear, linear: newLinear([2]float64{0, 100}, [2]float32{10, 510})},
		{kind: axisLinear, linear: newLinear([2]float64{5, 5}, [2]float32{0, 200})},
		{kind: axisLinear, linear: newLinear([2]float64{0, 100}, [2]float32{400, 0})},
		{kind: axisPoint, len: 0, rng: [2]float32{0, 100}},
		{kind: axisPoint, len: 1, rng: [2]float32{10, 110}},
		{kind: axisPoint, len: 10, rng: [2]float32{100, 0}},
		{kind: axisBand, bands: newBands(0, [2]float32{0, 200}, Band{}, false)},
		{kind: axisBand, bands: newBands(8, [2]float32{0, 200}, Band{PaddingInner: 0.2, PaddingOuter: 0.1, MaxBandWidth: 20}, false)},
		{kind: axisBand, bands: newBands(8, [2]float32{0, 200}, Band{PaddingInner: 0.2}, true)},
	}
	for idx, m := range maps {
		for _, v := range [][]float64{nil, vals} {
			got := m.ticks(8, v)
			want := refTicks(m, 8, v)
			if !sameFloat32s(got, want) {
				t.Fatalf("map %d vals=%v: got %v, want %v", idx, v != nil, got, want)
			}
		}
	}
}

func TestDotAtAndCellAtParity(t *testing.T) {
	rng := rand.New(rand.NewPCG(144, 99))
	dots := make([]dotPlaced, 500)
	for i := range dots {
		dots[i] = dotPlaced{
			row: i,
			x:   float32(rng.Float64() * 200),
			y:   float32(rng.Float64() * 200),
			r:   float32(rng.IntN(8)),
		}
	}
	// Include exact ties and zero-radius dots.
	dots = append(dots, dotPlaced{row: 500, x: 50, y: 50, r: 0}, dotPlaced{row: 501, x: 50, y: 50, r: 0})
	refDotAt := func(dots []dotPlaced, at core.Point, reach float32) (int, bool) {
		found, best := -1, float32(math.Inf(1))
		for _, d := range slices.Backward(dots) {
			center := float32(math.Hypot(float64(d.x-float32(at.X)), float64(d.y-float32(at.Y))))
			if center-d.r <= reach && center < best {
				found, best = d.row, center
			}
		}
		return found, found >= 0
	}
	for range 200 {
		pt := core.Point{X: core.Points(rng.Float64()*220 - 10), Y: core.Points(rng.Float64()*220 - 10)}
		gRow, gOK := dotAt(dots, pt, 8)
		wRow, wOK := refDotAt(dots, pt, 8)
		if gRow != wRow || gOK != wOK {
			t.Fatalf("dotAt(%v) = (%d,%v), want (%d,%v)", pt, gRow, gOK, wRow, wOK)
		}
	}
	if r, ok := dotAt(dots, core.Point{X: 50, Y: 50}, 0); !ok || r != 501 {
		t.Fatalf("dotAt tie = (%d,%v), want (501,true)", r, ok)
	}
	if _, ok := dotAt(dots, core.Point{X: core.Points(math.NaN()), Y: 50}, 8); ok {
		t.Fatal("dotAt(NaN) should not match")
	}

	cells := make([]cellPlaced, 0, 100)
	for r := range 10 {
		for c := range 10 {
			cells = append(cells, cellPlaced{
				row: r*10 + c,
				bounds: core.Bounds{
					Origin: core.Point{X: core.Points(c * 15), Y: core.Points(r * 15)},
					Size:   core.Size{Width: 12, Height: 12},
				},
			})
		}
	}
	refCellAt := func(cells []cellPlaced, at core.Point, reach float32) (int, bool) {
		found, best := -1, float32(math.Inf(1))
		for _, c := range cells {
			b := c.bounds
			dx := max(float64(b.Origin.X-at.X), float64(at.X-b.Origin.X-b.Size.Width), 0)
			dy := max(float64(b.Origin.Y-at.Y), float64(at.Y-b.Origin.Y-b.Size.Height), 0)
			if d := float32(math.Hypot(dx, dy)); d <= reach && d < best {
				found, best = c.row, d
			}
		}
		return found, found >= 0
	}
	for range 200 {
		pt := core.Point{X: core.Points(rng.Float64()*170 - 10), Y: core.Points(rng.Float64()*170 - 10)}
		gRow, gOK := cellAt(cells, pt, 8)
		wRow, wOK := refCellAt(cells, pt, 8)
		if gRow != wRow || gOK != wOK {
			t.Fatalf("cellAt(%v) = (%d,%v), want (%d,%v)", pt, gRow, gOK, wRow, wOK)
		}
	}
}
