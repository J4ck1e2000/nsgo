package flow

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func mediumRankGraph() ([]layoutNode, []layoutEdge) {
	const (
		numNodes = 100
		numEdges = 250
		numRanks = 10
	)
	rng := rand.New(rand.NewPCG(144, 250))
	nodes := cards(numNodes)
	perRank := numNodes / numRanks
	edges := make([]layoutEdge, 0, numEdges)
	for r := 0; r+1 < numRanks; r++ {
		edges = append(edges, layoutEdge{source: r * perRank, target: (r + 1) * perRank})
	}
	for len(edges) < numEdges {
		r1 := rng.IntN(numRanks - 1)
		span := 1 + rng.IntN(min(3, numRanks-1-r1))
		r2 := r1 + span
		u := r1*perRank + rng.IntN(perRank)
		v := r2*perRank + rng.IntN(perRank)
		edges = append(edges, layoutEdge{source: u, target: v, dashed: len(edges)%6 == 0})
	}
	return nodes, edges
}

func BenchmarkLayout100Nodes250Edges(b *testing.B) {
	nodes, edges := mediumRankGraph()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		layout(nodes, edges, TopToBottom, testGaps)
	}
}

func buildFlowData(numNodes, numEdges, numRanks int) Data {
	rng := rand.New(rand.NewPCG(144, uint64(numNodes*100+numEdges)))
	nodes := make([]Node, numNodes)
	for i := range numNodes {
		nodes[i] = Node{
			ID:     fmt.Sprintf("n%d", i),
			Label:  fmt.Sprintf("Step %d", i),
			Width:  160,
			Height: 56,
			Muted:  i%17 == 0,
		}
	}
	perRank := numNodes / numRanks
	edges := make([]Edge, 0, numEdges)
	for r := 0; r+1 < numRanks; r++ {
		edges = append(edges, Edge{Source: nodes[r*perRank].ID, Target: nodes[(r+1)*perRank].ID})
	}
	for len(edges) < numEdges {
		r1 := rng.IntN(numRanks - 1)
		span := 1 + rng.IntN(min(4, numRanks-1-r1))
		r2 := r1 + span
		u := r1*perRank + rng.IntN(perRank)
		v := r2*perRank + rng.IntN(perRank)
		label := ""
		if len(edges)%15 == 0 {
			label = "next"
		}
		edges = append(edges, Edge{
			Source: nodes[u].ID,
			Target: nodes[v].ID,
			Dashed: len(edges)%7 == 0,
			Label:  label,
		})
	}
	return Data{Nodes: nodes, Edges: edges}
}

func BenchmarkEdgeCanvasPaint200Nodes600Edges(b *testing.B) {
	data := buildFlowData(200, 600, 10)
	var state State
	app := nsgotest.Start(b, func(*core.Scope) core.Node {
		return View{
			State:    &state,
			Data:     func() Data { return data },
			Selected: func() string { return "n42" },
		}
	}, nsgotest.Size(1200, 800))
	app.Settle()
	if !state.Ready() {
		b.Fatal("flow view not ready")
	}
	canvasNode := state.v.edgeCanvas().(core.Canvas)
	size := core.Size{
		Width:  core.Points(state.v.result.width) + 2*canvasBleed,
		Height: core.Points(state.v.result.height) + 2*canvasBleed,
	}
	var d core.Drawing
	b.ReportAllocs()
	app.Post(func() {
		b.ResetTimer()
		for b.Loop() {
			d.Reset()
			canvasNode.Draw(&d, size)
		}
		b.StopTimer()
	})
	app.Settle()
}

func BenchmarkHitTest500Nodes(b *testing.B) {
	nodes, edges := multiRankGraph()
	res := layout(nodes, edges, TopToBottom, testGaps)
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
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = &view{
			cx:     cx,
			nodes:  rnodes,
			result: res,
			ready:  core.NewSignal(cx, true),
		}
		return core.View{}
	}, nsgotest.Size(100, 100))
	app.Settle()

	queries := make([]core.Point, 64)
	for i := range queries {
		if i%2 == 0 {
			idx := (i * 13) % len(nodes)
			queries[i] = core.Point{
				X: core.Points(res.x[idx] + nodes[idx].width/2),
				Y: core.Points(res.y[idx] + nodes[idx].height/2),
			}
		} else {
			// Miss points across the diagram.
			queries[i] = core.Point{
				X: core.Points(float64(i) * res.width / 64),
				Y: core.Points(float64(i) * res.height / 64),
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for _, q := range queries {
			_ = v.hit(q)
		}
	}
}
