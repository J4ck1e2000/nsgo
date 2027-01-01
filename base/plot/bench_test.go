package plot

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func benchLinePoints(n int, width float32) []core.Point {
	pts := make([]core.Point, n)
	step := float64(width) / float64(max(n-1, 1))
	for i := range n {
		x := float64(i) * step
		y := 120 + 80*math.Sin(float64(i)*0.07) + 20*math.Cos(float64(i)*0.31)
		pts[i] = core.Point{X: core.Points(x), Y: core.Points(y)}
	}
	return pts
}

func BenchmarkLineEdgesAndTrace(b *testing.B) {
	for _, tc := range []struct {
		name  string
		n     int
		width float32
		curve Curve
	}{
		{"N=1000/Linear/Sparse", 1000, 1200, CurveLinear},
		{"N=1000/Natural/Sparse", 1000, 1200, CurveNatural},
		{"N=10000/Linear/Dense", 10000, 600, CurveLinear},
		{"N=10000/Natural/Dense", 10000, 600, CurveNatural},
	} {
		pts := benchLinePoints(tc.n, tc.width)
		b.Run(tc.name, func(b *testing.B) {
			var d core.Drawing
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				le := buildEdges(pts, nil, tc.curve, 2)
				d.Reset()
				d.BeginPath()
				start := le.top.start()
				d.MoveTo(float32(start.X), float32(start.Y))
				le.top.trace(&d)
				d.Stroke()
			}
		})
	}
}

func BenchmarkAxisTickFormat(b *testing.B) {
	values := []float64{-1234567.89, -42.5, -0.0001, 0, 12, 1250, 9876543.21, 100000000}
	precisions := []int{2, 1, 4, 0, 0, 0, 2, 0}
	b.Run("defaultTickText", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sink string
		for b.Loop() {
			for i, v := range values {
				sink = defaultTickText(v, precisions[i])
			}
		}
		_ = sink
	})
	b.Run("linearTicksAndAlign", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = linearTicks(-150, 12345, 10)
			_ = tickPrecision(-150, 12345, 10)
			_, _, _ = align([2]float64{-150, 12345}, [2]float64{-20, 87}, 8)
		}
	})
}

func BenchmarkScaleTicks10000(b *testing.B) {
	const n = 10000
	vals := make([]float64, n)
	for i := range n {
		vals[i] = float64(i) * 1.37
	}
	b.Run("Linear", func(b *testing.B) {
		m := axisMap{kind: axisLinear, linear: newLinear([2]float64{0, vals[n-1]}, [2]float32{0, 1000})}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = m.ticks(n, vals)
		}
	})
	b.Run("Point", func(b *testing.B) {
		m := axisMap{kind: axisPoint, len: n, rng: [2]float32{0, 1000}}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = m.ticks(n, nil)
		}
	})
	b.Run("Band", func(b *testing.B) {
		m := axisMap{kind: axisBand, bands: newBands(n, [2]float32{0, 1000}, Band{PaddingInner: 0.2, PaddingOuter: 0.1}, false)}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = m.ticks(n, nil)
		}
	})
}

func BenchmarkHoverIndex10000(b *testing.B) {
	const n = 10000
	ascPts := benchLinePoints(n, 1000)
	ascIdx := newPointIndex(ascPts)
	rng := rand.New(rand.NewPCG(144, 1))
	unsortedPts := make([]core.Point, n)
	for i := range n {
		unsortedPts[i] = core.Point{X: core.Points(rng.Float64() * 1000), Y: core.Points(rng.Float64() * 300)}
	}
	unsortedIdx := newPointIndex(unsortedPts)

	b.Run("PointNear/Ascending", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for q := range 64 {
				_, _ = ascIdx.near(float32(q) * 15.5)
			}
		}
	})
	b.Run("PointNear/Unsorted", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for q := range 64 {
				_, _ = unsortedIdx.near(float32(q) * 15.5)
			}
		}
	})
}

func BenchmarkDotHit10000(b *testing.B) {
	const n = 10000
	rng := rand.New(rand.NewPCG(144, 2))
	dots := make([]dotPlaced, n)
	for i := range n {
		dots[i] = dotPlaced{
			row: i,
			x:   float32(rng.Float64() * 1000),
			y:   float32(rng.Float64() * 500),
			r:   3 + float32(rng.IntN(6)),
		}
	}
	queries := make([]core.Point, 64)
	for i := range queries {
		queries[i] = core.Point{X: core.Points(rng.Float64() * 1000), Y: core.Points(rng.Float64() * 500)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for _, q := range queries {
			_, _ = dotAt(dots, q, 8)
		}
	}
}

func BenchmarkCellHit2500(b *testing.B) {
	const side = 50
	cells := make([]cellPlaced, 0, side*side)
	for r := range side {
		for c := range side {
			cells = append(cells, cellPlaced{
				row: r*side + c,
				bounds: core.Bounds{
					Origin: core.Point{X: core.Points(c * 14), Y: core.Points(r * 14)},
					Size:   core.Size{Width: 12, Height: 12},
				},
			})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for i := range 32 {
			_, _ = cellAt(cells, core.Point{X: core.Points(i*21 + 5), Y: core.Points(i*19 + 5)}, 8)
		}
	}
}

func BenchmarkBarLayout1000x4(b *testing.B) {
	const n = 1000
	series := make([][]float64, 4)
	for s := range 4 {
		series[s] = make([]float64, n)
		for i := range n {
			series[s][i] = float64(10 + (i*7+s*13)%90)
		}
	}
	entries := []*barEntry{
		{key: 1, stack: "a", scale: ScaleY, values: func() []float64 { return series[0] }},
		{key: 2, stack: "a", scale: ScaleY, values: func() []float64 { return series[1] }},
		{key: 3, stack: "b", scale: ScaleY, values: func() []float64 { return series[2] }},
		{key: 4, stack: "", scale: ScaleY, values: func() []float64 { return series[3] }},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		l := layOutBars(entries)
		if l.slots != 3 {
			b.Fatalf("slots = %d, want 3", l.slots)
		}
	}
}

func BenchmarkPlotUpdateAndPaint(b *testing.B) {
	for _, kind := range []string{"LineArea2000", "Dot2000"} {
		b.Run(kind, func(b *testing.B) {
			const n = 2000
			y0 := make([]float64, n)
			y1 := make([]float64, n)
			for i := range n {
				y0[i] = 50 + 30*math.Sin(float64(i)*0.05)
				y1[i] = 55 + 25*math.Cos(float64(i)*0.05)
			}
			var step *core.Signal[int]
			app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
				step = core.NewSignal(cx, 0)
				ys := func() []float64 {
					if step.Get()%2 == 0 {
						return y0
					}
					return y1
				}
				var marks []core.Node
				if kind == "LineArea2000" {
					marks = []core.Node{
						Area{Curve: CurveLinear},
						Line{Curve: CurveNatural},
					}
				} else {
					marks = []core.Node{
						Dot{R: 3},
					}
				}
				return core.View{
					Style: core.Style{Width: core.Pt(800), Height: core.Pt(320)},
					Children: []core.Node{Plot{
						Style:    core.Style{Width: core.Pt(800), Height: core.Pt(320)},
						Y:        ys,
						NoHover:  true,
						Children: marks,
					}},
				}
			}, nsgotest.Size(800, 320))
			app.Settle()

			b.ReportAllocs()
			b.ResetTimer()
			for i := 1; b.Loop(); i++ {
				app.Post(func() { step.Set(i) })
				app.Settle()
			}
		})
	}
}
