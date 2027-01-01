//go:build linux && !android

package linux

import (
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// local uses the same placement GTK draws and picks, including native animation values, the current frame and a parent's perspective.
func (v *view) local(p driver.Point) driver.Point {
	local, ok := v.placement(0, 0).Unproject(p)
	if !ok {
		return driver.Point{X: driver.Points(math.Inf(1)), Y: driver.Points(math.Inf(1))}
	}
	return local
}

// surfacePoint maps a point of the window into v's viewport.
func (v *view) surfacePoint(p driver.Point) driver.Point {
	if parent := v.parent; parent != nil {
		p = parent.contentPoint(parent.surfacePoint(p))
	}
	return v.local(p)
}

// outOfView maps a point of v's viewport into the window: surfacePoint's inverse.
func (v *view) outOfView(p driver.Point) driver.Point {
	for ; v != nil; v = v.parent {
		x, y := v.placement(0, 0).Apply(float64(p.X), float64(p.Y))
		p = driver.Point{X: driver.Points(x), Y: driver.Points(y)}
		if o := v.parent; o != nil {
			z := driver.Points(o.zoomScale())
			p = driver.Point{X: p.X*z - o.offset.X, Y: p.Y*z - o.offset.Y}
		}
	}
	return p
}

// drawnAway reports whether v is drawn elsewhere in its parent than its layout puts it: transformed, zoomed by the scroll view around it or on its way to its place.
func (v *view) drawnAway() bool {
	return v.parent != nil && v.parent.zoomScale() != 1 ||
		v.placement(0, 0) != driver.Translate3D(float64(v.frame.Origin.X), float64(v.frame.Origin.Y), 0)
}
