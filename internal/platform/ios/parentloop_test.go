package ios

import (
	"slices"
	"testing"
)

// parentLoop returns the controllers that c's chain of parents repeats for ever, nil where it ends at a controller with no parent, the zero C.
func parentLoop[C comparable](c C, parent func(C) C) []C {
	var none C
	var seen []C
	for ; c != none; c = parent(c) {
		if i := slices.Index(seen, c); i >= 0 {
			return seen[i:]
		}
		seen = append(seen, c)
	}
	return nil
}

func TestParentLoop(t *testing.T) {
	parents := map[string]string{"stack": "column", "column": "wrapper", "wrapper": "split", "a": "b", "b": "c", "c": "b", "self": "self"}
	for from, want := range map[string][]string{"stack": nil, "": nil, "a": {"b", "c"}, "self": {"self"}} {
		if got := parentLoop(from, func(c string) string { return parents[c] }); !slices.Equal(got, want) {
			t.Errorf("the chain from %q repeats %q, want %q", from, got, want)
		}
	}
}
