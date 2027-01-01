package commitgraph

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// buildRealisticHistory generates a deterministic DAG of n commits with
// active feature branches, merges (~15%), and occasional roots.
func buildRealisticHistory(n int) ([]Commit, map[string]bool) {
	rng := rand.New(rand.NewPCG(144, uint64(n)))
	hashes := make([]string, n)
	for i := range n {
		hashes[i] = fmt.Sprintf("commit-%06d", i)
	}
	commits := make([]Commit, n)
	collapsed := make(map[string]bool)
	for i := range n {
		remaining := n - 1 - i
		if remaining == 0 {
			commits[i] = Commit{Hash: hashes[i]}
			continue
		}
		var parents []string
		// First parent is usually nearby in date order.
		step := 1 + rng.IntN(min(4, remaining))
		p1 := i + step
		parents = append(parents, hashes[p1])
		// ~15% merges with a second parent further down.
		if remaining > 4 && rng.IntN(100) < 15 {
			step2 := 2 + rng.IntN(min(24, remaining-1))
			p2 := i + step2
			if p2 != p1 && p2 < n {
				parents = append(parents, hashes[p2])
				if rng.IntN(4) == 0 {
					collapsed[hashes[i]] = true
				}
			}
		}
		commits[i] = Commit{Hash: hashes[i], Parents: parents}
	}
	return commits, collapsed
}

func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{1000, 5000} {
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			commits, _ := buildRealisticHistory(n)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				rows := Layout(commits)
				if len(rows) != n {
					b.Fatalf("len(rows) = %d, want %d", len(rows), n)
				}
			}
		})
	}
}

func BenchmarkPaintRows(b *testing.B) {
	commits, collapsed := buildRealisticHistory(1000)
	rows := Layout(commits)
	palette := [8]core.Color{
		core.RGB(0xe06c75), core.RGB(0x98c379), core.RGB(0xe5c07b), core.RGB(0x61afef),
		core.RGB(0xc678dd), core.RGB(0x56b6c2), core.RGB(0xd19a66), core.RGB(0xabb2bf),
	}
	colorFn := func(line int) core.Color { return palette[line&7] }
	var d core.Drawing
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for i := range 500 {
			d.Reset()
			row := rows[i]
			w := core.Points(max(row.Columns-1, 0))*LaneWidth + 2*inset
			isMerge := len(commits[i].Parents) > 1 && row.Column >= 0
			isCollapsed := isMerge && collapsed[commits[i].Hash]
			painter{
				d:     &d,
				size:  core.Size{Width: w, Height: RowHeight},
				lane:  float32(LaneWidth),
				color: colorFn,
			}.row(row, isMerge, isCollapsed)
		}
	}
}
