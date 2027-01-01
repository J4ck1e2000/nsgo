package flow

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHitSpatialIndexMatchesLinearScan(t *testing.T) {
	nodes, edges := multiRankGraph()
	for _, dir := range []Direction{TopToBottom, LeftToRight} {
		res := layout(nodes, edges, dir, testGaps)
		rnodes := make([]renderNode, len(nodes))
		for i, nd := range nodes {
			rnodes[i] = renderNode{
				id:       fmt.Sprintf("n%d", i),
				width:    nd.width,
				height:   nd.height,
				measured: true,
			}
		}
		var v *view
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			v = &view{cx: cx, nodes: rnodes, result: res, ready: core.NewSignal(cx, true)}
			return core.View{}
		}, nsgotest.Size(100, 100))
		app.Settle()

		linearHit := func(p core.Point) int {
			gx, gy := float64(p.X), float64(p.Y)
			for i, v0 := range slices.Backward(v.nodes) {
				w, h := v0.width, v0.height
				if x, y := v.result.x[i], v.result.y[i]; gx >= x && gx <= x+w && gy >= y && gy <= y+h {
					return i
				}
			}
			return -1
		}

		rng := rand.New(rand.NewPCG(144, uint64(dir)+7))
		for i := range len(nodes) {
			// Center and corners of every node.
			x, y, w, h := res.x[i], res.y[i], nodes[i].width, nodes[i].height
			for _, pt := range []core.Point{
				{X: core.Points(x + w/2), Y: core.Points(y + h/2)},
				{X: core.Points(x), Y: core.Points(y)},
				{X: core.Points(x + w), Y: core.Points(y + h)},
			} {
				if got, want := v.hit(pt), linearHit(pt); got != want {
					t.Fatalf("dir=%d node=%d pt=%v: hit=%d want=%d", dir, i, pt, got, want)
				}
			}
		}
		for range 500 {
			pt := core.Point{
				X: core.Points((rng.Float64()*1.2 - 0.1) * res.width),
				Y: core.Points((rng.Float64()*1.2 - 0.1) * res.height),
			}
			if got, want := v.hit(pt), linearHit(pt); got != want {
				t.Fatalf("dir=%d random pt=%v: hit=%d want=%d", dir, pt, got, want)
			}
		}
	}
}
