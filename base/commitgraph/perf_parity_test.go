package commitgraph

import (
	"slices"
	"testing"
)

func TestLayoutSlabIsolation(t *testing.T) {
	commits, _ := buildRealisticHistory(200)
	rows := Layout(commits)
	assertDistinctLaneIDs(t, rows)
	// Appending to one row's Lines must never overwrite the following row.
	for i := 0; i+1 < len(rows); i++ {
		if len(rows[i].Lines) == 0 || len(rows[i+1].Lines) == 0 {
			continue
		}
		wantNext := slices.Clone(rows[i+1].Lines)
		_ = append(rows[i].Lines, Line{ID: 99, Top: 99, Column: 99, Bottom: 99})
		if !slices.Equal(rows[i+1].Lines, wantNext) {
			t.Fatalf("row %d append clobbered row %d lines", i, i+1)
		}
	}
}
