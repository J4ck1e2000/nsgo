package flow

import "slices"

import "github.com/nsgo-dev/nsgo/core"

// hit returns the node at a point of the diagram, or -1.
func (v *view) hit(p core.Point) int {
	if !v.ready.GetUntracked() {
		return -1
	}
	gx, gy := float64(p.X), float64(p.Y)
	if gx < 0 || gy < 0 || gx > v.result.width || gy > v.result.height {
		return -1
	}
	if nr := len(v.result.rankTop); nr > 0 {
		d := gy
		if v.result.direction == LeftToRight {
			d = gx
		}
		// Binary search for the first rank whose bottom edge is >= d.
		lo, hi := 0, nr
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if v.result.rankBottom[mid] < d {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo >= nr || d < v.result.rankTop[lo] {
			return -1
		}
		nodes := v.result.rankNodes[v.result.rankOff[lo]:v.result.rankOff[lo+1]]
		for _, i := range slices.Backward(nodes) {

			if i >= len(v.nodes) || i >= len(v.result.x) || !v.nodes[i].measured {
				continue
			}
			w, h := v.nodes[i].width, v.nodes[i].height
			if x, y := v.result.x[i], v.result.y[i]; gx >= x && gx <= x+w && gy >= y && gy <= y+h {
				return i
			}
		}
		return -1
	}
	for i, v0 := range slices.Backward(v.nodes) {
		if i >= len(v.result.x) || !v0.measured {
			continue
		}
		w, h := v0.width, v0.height
		if x, y := v.result.x[i], v.result.y[i]; gx >= x && gx <= x+w && gy >= y && gy <= y+h {
			return i
		}
	}
	return -1
}

// press selects and opens the node at a point of the diagram, or selects
// "" for empty space, and says a node took it.
func (v *view) press(p core.Point, e core.PressEvent) bool {
	if i := v.hit(p); i >= 0 {
		if f := v.pressHandler(v.nodes[i].id); f != nil {
			f(e)
		}
		return true
	}
	v.lastPress = ""
	if v.spec.OnSelect != nil && v.selected() != "" {
		v.spec.OnSelect("")
	}
	return false
}

// reveal has the camera show the node with id: centered, or only when it
// does not show whole.
func (v *view) reveal(id string, center bool) {
	cam := v.spec.Camera
	b, ok := v.s.Bounds(id)
	if cam == nil || !ok {
		return
	}
	if v.spec.Origin != nil {
		o := core.Untracked(v.cx, v.spec.Origin)
		b.Origin.X += o.X
		b.Origin.Y += o.Y
	}
	if center {
		cam.Center(b)
		return
	}
	cam.Reveal(b)
}
