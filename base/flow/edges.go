package flow

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultEdgeWidth = 1.5
	mutedEdgeOpacity = .35
	cornerRadius     = 12
	cornerSteps      = 6
	arrowLength      = 6
	arrowHalfWidth   = 3.5
	dashLength       = 4
	dashGap          = 5
	labelSize        = 11
	labelPadX        = 6
	labelPadY        = 2
	// canvasBleed is the room around the diagram its strokes and labels
	// may reach into.
	canvasBleed = 32
)

var labelFont = core.Font{Size: labelSize, Weight: 500}

// segLen returns the Euclidean length of (dx, dy), avoiding math.Hypot for
// axis-aligned orthogonal segments.
func segLen(dx, dy float64) float64 {
	if dx == 0 {
		return math.Abs(dy)
	}
	if dy == 0 {
		return math.Abs(dx)
	}
	return math.Hypot(dx, dy)
}

// edgeCanvas draws the edges beneath the nodes, emphasizing those of the
// hovered and selected nodes. While nodes move to a new layout each point
// of a route follows the end it is nearer along the route: its arguments
// are bound to the nodes' places, so the platform moves the edges with
// the nodes on its own frame clock.
func (v *view) edgeCanvas() core.Node {
	return core.Canvas{
		StyleFunc: func() core.Style {
			v.laidOut.Get()
			return core.Style{Position: core.Absolute, Left: core.Pt(-canvasBleed), Top: core.Pt(-canvasBleed),
				Width: core.Pt(core.Points(v.result.width) + 2*canvasBleed), Height: core.Pt(core.Points(v.result.height) + 2*canvasBleed),
				// A Look's zero fields draw in the text color (ink), which the canvas's own paints take whatever paints the views around it set.
				Fill: core.PaintCurrentColor, Stroke: core.PaintCurrentColor}
		},
		Draw: func(d *core.Drawing, _ core.Size) {
			v.laidOut.Get()
			v.measured.Get()
			look := v.look()
			emphA, emphB := -1, -1
			if id := v.hovered.Get(); id != "" {
				if i, ok := v.index[id]; ok {
					emphA = i
				}
			}
			if id := v.selected(); id != "" {
				if i, ok := v.index[id]; ok {
					emphB = i
				}
			}
			isEmph := func(e renderEdge) bool {
				return e.source == emphA || e.target == emphA || e.source == emphB || e.target == emphB
			}
			moving := v.moving.Get()
			d.Translate(canvasBleed, canvasBleed)
			d.SetLineCap(core.CapRound).SetLineJoin(core.JoinRound)
			var lineStack [16]point
			lineBuf := lineStack[:0]
			if !moving {
				numRoutes := len(v.result.routes)
				for pass := range 2 {
					wantEmph := pass == 1
					for i, e := range v.edges {
						if i >= numRoutes || !v.nodes[e.source].measured || !v.nodes[e.target].measured {
							continue
						}
						laid := v.result.routes[i]
						if len(laid) < 2 || isEmph(e) != wantEmph {
							continue
						}
						color, width := look.line, e.width
						if width <= 0 {
							width = defaultEdgeWidth
						}
						if wantEmph {
							width += .5
							color = look.emphasis
						}
						if e.color != 0 {
							color = ink{color: e.color, alpha: 1}
						}
						if v.nodes[e.source].muted || v.nodes[e.target].muted {
							color = color.faded(mutedEdgeOpacity)
						}
						lineBuf = drawStaticEdge(d, laid, lineBuf, float32(width), color, e.dashed)
					}
				}
				for i, e := range v.edges {
					if e.label == "" || i >= numRoutes || !v.nodes[e.source].measured || !v.nodes[e.target].measured {
						continue
					}
					laid := v.result.routes[i]
					if len(laid) < 2 {
						continue
					}
					alpha := float32(1)
					if v.nodes[e.source].muted || v.nodes[e.target].muted {
						alpha = mutedEdgeOpacity
					}
					drawStaticLabel(d, laid, e.label, look, alpha)
				}
				return
			}
			routes := make([]*route, len(v.edges))
			for i, e := range v.edges {
				routes[i] = v.route(i, e, true)
			}
			for pass := range 2 {
				wantEmph := pass == 1
				for i, e := range v.edges {
					r := routes[i]
					if r == nil || isEmph(e) != wantEmph {
						continue
					}
					color, width := look.line, e.width
					if width <= 0 {
						width = defaultEdgeWidth
					}
					if wantEmph {
						width += .5
						color = look.emphasis
					}
					if e.color != 0 {
						color = ink{color: e.color, alpha: 1}
					}
					if v.nodes[e.source].muted || v.nodes[e.target].muted {
						color = color.faded(mutedEdgeOpacity)
					}
					lineBuf = r.draw(d, lineBuf, float32(width), color, e.dashed)
				}
			}
			for i, e := range v.edges {
				if r := routes[i]; r != nil && e.label != "" {
					alpha := float32(1)
					if v.nodes[e.source].muted || v.nodes[e.target].muted {
						alpha = mutedEdgeOpacity
					}
					r.label(d, e.label, look, alpha)
				}
			}
		}}
}

func drawStaticEdge(d *core.Drawing, points []point, lineBuf []point, width float32, c ink, dashed bool) []point {
	n := len(points)
	end, before := points[n-1], points[n-2]
	dx, dy := end.x-before.x, end.y-before.y
	length := segLen(dx, dy)
	if length == 0 {
		return lineBuf
	}
	ux, uy := dx/length, dy/length
	head := math.Min(arrowLength, length)
	line := append(lineBuf[:0], points...)
	line[n-1] = point{end.x - ux*head*.8, end.y - uy*head*.8}

	c.stroke(d)
	d.SetLineWidth(width)
	if dashed {
		drawStaticDashes(d, line)
		d.SetLineDash()
	} else {
		d.BeginPath()
		d.MoveTo(float32(line[0].x), float32(line[0].y))
		for k := 1; k+1 < n; k++ {
			prev, at, next := line[k-1], line[k], line[k+1]
			in, out := segLen(at.x-prev.x, at.y-prev.y), segLen(next.x-at.x, next.y-at.y)
			if in == 0 || out == 0 {
				continue
			}
			rad := math.Min(cornerRadius, math.Min(in, out)/2)
			ax, ay := at.x-(at.x-prev.x)/in*rad, at.y-(at.y-prev.y)/in*rad
			bx, by := at.x+(next.x-at.x)/out*rad, at.y+(next.y-at.y)/out*rad
			d.LineTo(float32(ax), float32(ay))
			d.QuadTo(float32(at.x), float32(at.y), float32(bx), float32(by))
		}
		d.LineTo(float32(line[n-1].x), float32(line[n-1].y))
		d.Stroke()
	}

	c.fill(d)
	c.stroke(d)
	d.SetLineWidth(1)
	d.BeginPath().MoveTo(float32(end.x), float32(end.y)).
		LineTo(float32(end.x-ux*head-uy*arrowHalfWidth), float32(end.y-uy*head+ux*arrowHalfWidth)).
		LineTo(float32(end.x-ux*head+uy*arrowHalfWidth), float32(end.y-uy*head-ux*arrowHalfWidth)).
		ClosePath().Fill().Stroke()
	return line
}

func drawStaticDashes(d *core.Drawing, line []point) {
	const period = dashLength + dashGap
	d.SetLineDash(dashLength, dashGap)
	phase := 0.0
	piece := func(a, b point) {
		length := segLen(b.x-a.x, b.y-a.y)
		if length == 0 {
			return
		}
		ux, uy := (b.x-a.x)/length, (b.y-a.y)/length
		if math.Abs(ux) > .999 || math.Abs(uy) > .999 {
			anchor := ux*a.x + uy*a.y
			if ux < 0 || uy < 0 {
				anchor += dashLength
			}
			phase = math.Mod(math.Mod(anchor, period)+period, period)
		}
		d.SetLineDashOffset(float32(phase))
		d.BeginPath().MoveTo(float32(a.x), float32(a.y)).LineTo(float32(b.x), float32(b.y)).Stroke()
		phase = math.Mod(phase+length, period)
	}
	from := line[0]
	n := len(line)
	for k := 1; k+1 < n; k++ {
		prev, at, next := line[k-1], line[k], line[k+1]
		in, out := segLen(at.x-prev.x, at.y-prev.y), segLen(next.x-at.x, next.y-at.y)
		if in == 0 || out == 0 {
			continue
		}
		rad := math.Min(cornerRadius, math.Min(in, out)/2)
		a := point{at.x - (at.x-prev.x)/in*rad, at.y - (at.y-prev.y)/in*rad}
		b := point{at.x + (next.x-at.x)/out*rad, at.y + (next.y-at.y)/out*rad}
		piece(from, a)
		length, prevPt := 0.0, a
		for step := 1; step <= cornerSteps; step++ {
			t := float64(step) / cornerSteps
			u := 1 - t
			q := point{u*u*a.x + 2*u*t*at.x + t*t*b.x, u*u*a.y + 2*u*t*at.y + t*t*b.y}
			length += segLen(q.x-prevPt.x, q.y-prevPt.y)
			prevPt = q
		}
		d.SetLineDashOffset(float32(phase))
		d.BeginPath().MoveTo(float32(a.x), float32(a.y)).QuadTo(float32(at.x), float32(at.y), float32(b.x), float32(b.y)).Stroke()
		phase = math.Mod(phase+length, period)
		from = b
	}
	piece(from, line[n-1])
}

func drawStaticLabel(d *core.Drawing, points []point, text string, look inks, alpha float32) {
	best, length := 1, -1.0
	for k := 1; k < len(points); k++ {
		if l := segLen(points[k].x-points[k-1].x, points[k].y-points[k-1].y); l > length {
			best, length = k, l
		}
	}
	a, b := points[best-1], points[best]
	x, y := (a.x+b.x)/2, (a.y+b.y)/2
	m := d.TextMetrics(text, labelFont)
	tw, th := float64(m.Width), float64(m.LineHeight)
	bx, by, bw, bh := float32(x-tw/2-labelPadX), float32(y-th/2-labelPadY), float32(tw+2*labelPadX), float32(th+2*labelPadY)
	d.BeginPath().RoundRect(bx, by, bw, bh, bh/2)
	if look.labelBackground.color == 0 {
		d.Save().SetComposite(core.CompositeDestinationOut).SetAlpha(alpha).SetFillColor(core.RGB(0)).Fill().Restore()
	} else {
		look.labelBackground.faded(alpha).fill(d)
		d.Fill()
	}
	look.labelBorder.faded(alpha).stroke(d)
	d.SetLineWidth(1).Stroke()
	look.label.faded(alpha).fill(d)
	d.SetTextBaseline(core.BaselineTop).FillText(text, bx+labelPadX, by+labelPadY, labelFont)
}

// route is an edge's laid out points and, while its ends move, the nodes
// that follow them: a point at weight w along the route shows at
// itself + s + w·(t - s), where s and t are how far its source and target
// show from their laid out places.
type route struct {
	points  []point
	weights []float64
	s       [2]core.AnimatedNode
	diff    [2]core.AnimatedNode
	t       [2]core.AnimatedNode
}

func (v *view) route(i int, e renderEdge, moving bool) *route {
	if i >= len(v.result.routes) || !v.nodes[e.source].measured || !v.nodes[e.target].measured {
		return nil
	}
	laid := v.result.routes[i]
	if len(laid) < 2 {
		return nil
	}
	r := &route{points: laid, weights: make([]float64, len(laid))}
	total := 0.0
	for k := 1; k < len(laid); k++ {
		total += segLen(laid[k].x-laid[k-1].x, laid[k].y-laid[k-1].y)
		r.weights[k] = total
	}
	if total > 0 {
		inv := 1 / total
		for k := 1; k < len(laid); k++ {
			r.weights[k] *= inv
		}
	}
	if moving {
		sa, ta := v.anim(v.nodes[e.source].id), v.anim(v.nodes[e.target].id)
		r.s = [2]core.AnimatedNode{core.Sub(sa.x, core.Constant(v.result.x[e.source])), core.Sub(sa.y, core.Constant(v.result.y[e.source]))}
		r.t = [2]core.AnimatedNode{core.Sub(ta.x, core.Constant(v.result.x[e.target])), core.Sub(ta.y, core.Constant(v.result.y[e.target]))}
		r.diff = [2]core.AnimatedNode{core.Sub(r.t[0], r.s[0]), core.Sub(r.t[1], r.s[1])}
	}
	return r
}

// at binds the last operation's arguments ax and ay to where p, at weight
// w along the route, shows under the source's shift.
func (r *route) at(d *core.Drawing, ax, ay core.DrawArg, p point, w float64) {
	if r.diff[0] == nil || w == 0 {
		return
	}
	for axis, arg := range [2]core.DrawArg{ax, ay} {
		c := p.x
		if axis == 1 {
			c = p.y
		}
		d.Bind(arg, core.Interpolate(r.diff[axis], core.Interpolation{Input: []float64{0, 1}, Output: []float64{c, c + w},
			Extrapolate: core.ExtrapolateExtend}))
	}
}

// shifted runs draw under the translation of the point at weight w.
func (r *route) shifted(d *core.Drawing, w float64, draw func()) {
	d.Save()
	if r.s[0] != nil {
		d.Translate(0, 0)
		for axis, arg := range [2]core.DrawArg{core.ArgX, core.ArgY} {
			n := r.s[axis]
			if w > 0 {
				n = core.Add(n, core.Mul(r.diff[axis], core.Constant(w)))
			}
			d.Bind(arg, n)
		}
	}
	draw()
	d.Restore()
}

func (r *route) moveTo(d *core.Drawing, p point, w float64) {
	d.MoveTo(float32(p.x), float32(p.y))
	r.at(d, core.ArgX, core.ArgY, p, w)
}

func (r *route) lineTo(d *core.Drawing, p point, w float64) {
	d.LineTo(float32(p.x), float32(p.y))
	r.at(d, core.ArgX, core.ArgY, p, w)
}

func (r *route) quadTo(d *core.Drawing, c point, cw float64, p point, w float64) {
	d.QuadTo(float32(c.x), float32(c.y), float32(p.x), float32(p.y))
	r.at(d, core.ArgX1, core.ArgY1, c, cw)
	r.at(d, core.ArgX, core.ArgY, p, w)
}

// draw strokes the route with rounded bends, ending in an arrowhead.
func (r *route) draw(d *core.Drawing, lineBuf []point, width float32, c ink, dashed bool) []point {
	points := r.points
	n := len(points)
	end, before := points[n-1], points[n-2]
	dx, dy := end.x-before.x, end.y-before.y
	length := segLen(dx, dy)
	if length == 0 {
		return lineBuf
	}
	ux, uy := dx/length, dy/length
	head := math.Min(arrowLength, length)
	line := append(lineBuf[:0], points...)
	line[n-1] = point{end.x - ux*head*.8, end.y - uy*head*.8}
	weights := r.weights
	r.shifted(d, 0, func() {
		c.stroke(d)
		d.SetLineWidth(width)
		if dashed {
			r.dashes(d, line, weights)
		} else {
			d.BeginPath()
			r.moveTo(d, line[0], weights[0])
			corners(line, weights, func(a, control, b point, wa, wc, wb float64) {
				r.lineTo(d, a, wa)
				r.quadTo(d, control, wc, b, wb)
			})
			r.lineTo(d, line[n-1], weights[n-1])
			d.Stroke()
		}
		d.SetLineDash()
	})
	// The arrowhead moves with the target; the stroke's round joins soften
	// its points.
	r.shifted(d, 1, func() {
		c.fill(d)
		c.stroke(d)
		d.SetLineWidth(1)
		d.BeginPath().MoveTo(float32(end.x), float32(end.y)).
			LineTo(float32(end.x-ux*head-uy*arrowHalfWidth), float32(end.y-uy*head+ux*arrowHalfWidth)).
			LineTo(float32(end.x-ux*head+uy*arrowHalfWidth), float32(end.y-uy*head-ux*arrowHalfWidth)).
			ClosePath().Fill().Stroke()
	})
	return line
}

// dashes strokes a dashed route a piece at a time: a straight piece along
// an axis anchors the pattern to the plane, so edges sharing a track dash
// in step whichever way they run, and a bend continues it.
func (r *route) dashes(d *core.Drawing, line []point, weights []float64) {
	const period = dashLength + dashGap
	d.SetLineDash(dashLength, dashGap)
	phase := 0.0
	piece := func(a point, wa float64, b point, wb float64) {
		length := segLen(b.x-a.x, b.y-a.y)
		if length == 0 {
			return
		}
		ux, uy := (b.x-a.x)/length, (b.y-a.y)/length
		if math.Abs(ux) > .999 || math.Abs(uy) > .999 {
			// Along the axis a dash covers [k·period, k·period+dashLength]
			// of the plane's coordinate, entered from either end.
			anchor := ux*a.x + uy*a.y
			if ux < 0 || uy < 0 {
				anchor += dashLength
			}
			phase = math.Mod(math.Mod(anchor, period)+period, period)
		}
		d.SetLineDashOffset(float32(phase))
		d.BeginPath()
		r.moveTo(d, a, wa)
		r.lineTo(d, b, wb)
		d.Stroke()
		phase = math.Mod(phase+length, period)
	}
	from, fw := line[0], weights[0]
	corners(line, weights, func(a, control, b point, wa, wc, wb float64) {
		piece(from, fw, a, wa)
		// The bend continues the pattern over its length.
		length, prev := 0.0, a
		for step := 1; step <= cornerSteps; step++ {
			t := float64(step) / cornerSteps
			u := 1 - t
			q := point{u*u*a.x + 2*u*t*control.x + t*t*b.x, u*u*a.y + 2*u*t*control.y + t*t*b.y}
			length += segLen(q.x-prev.x, q.y-prev.y)
			prev = q
		}
		d.SetLineDashOffset(float32(phase))
		d.BeginPath()
		r.moveTo(d, a, wa)
		r.quadTo(d, control, wc, b, wb)
		d.Stroke()
		phase = math.Mod(phase+length, period)
		from, fw = b, wb
	})
	piece(from, fw, line[len(line)-1], weights[len(line)-1])
}

// label draws an edge's label in a pill on the middle of the route's
// longest segment.
func (r *route) label(d *core.Drawing, text string, look inks, alpha float32) {
	points := r.points
	best, length := 1, -1.0
	for k := 1; k < len(points); k++ {
		if l := segLen(points[k].x-points[k-1].x, points[k].y-points[k-1].y); l > length {
			best, length = k, l
		}
	}
	a, b := points[best-1], points[best]
	x, y := (a.x+b.x)/2, (a.y+b.y)/2
	w := (r.weights[best-1] + r.weights[best]) / 2
	m := d.TextMetrics(text, labelFont)
	tw, th := float64(m.Width), float64(m.LineHeight)
	box := struct{ x, y, w, h float32 }{float32(x - tw/2 - labelPadX), float32(y - th/2 - labelPadY), float32(tw + 2*labelPadX), float32(th + 2*labelPadY)}
	r.shifted(d, w, func() {
		d.BeginPath().RoundRect(box.x, box.y, box.w, box.h, box.h/2)
		if look.labelBackground.color == 0 {
			// With no background of its own, the label clears the edges under it, so it reads on whatever is behind the canvas.
			d.Save().SetComposite(core.CompositeDestinationOut).SetAlpha(alpha).SetFillColor(core.RGB(0)).Fill().Restore()
		} else {
			look.labelBackground.faded(alpha).fill(d)
			d.Fill()
		}
		look.labelBorder.faded(alpha).stroke(d)
		d.SetLineWidth(1).Stroke()
		look.label.faded(alpha).fill(d)
		d.SetTextBaseline(core.BaselineTop).FillText(text, box.x+labelPadX, box.y+labelPadY, labelFont)
	})
}

// corners calls bend for each interior point of a route with where its
// curve leaves the incoming segment, the point itself as control and where
// it joins the outgoing one, with their weights along the route. Bends
// take at most half of either segment, so short jogs become smooth steps.
func corners(points []point, weights []float64, bend func(a, control, b point, wa, wc, wb float64)) {
	for k := 1; k+1 < len(points); k++ {
		prev, at, next := points[k-1], points[k], points[k+1]
		in, out := segLen(at.x-prev.x, at.y-prev.y), segLen(next.x-at.x, next.y-at.y)
		if in == 0 || out == 0 {
			continue
		}
		r := math.Min(cornerRadius, math.Min(in, out)/2)
		wa := weights[k] - (weights[k]-weights[k-1])*r/in
		wb := weights[k] + (weights[k+1]-weights[k])*r/out
		bend(point{at.x - (at.x-prev.x)/in*r, at.y - (at.y-prev.y)/in*r}, at,
			point{at.x + (next.x-at.x)/out*r, at.y + (next.y-at.y)/out*r}, wa, weights[k], wb)
	}
}

// ink is what the edge canvas paints a part with: color at alpha, or the
// canvas's text color when current is true, which it takes from its view
// (Drawing.FillFromView) as a recorded color cannot.
type ink struct {
	color   core.Color
	current bool
	alpha   float32
}

// inks are a Look's colors as the edge canvas paints them.
type inks struct {
	line, emphasis, label, labelBackground, labelBorder ink
}

// faded returns k with its opacity scaled by f.
func (k ink) faded(f float32) ink {
	if k.current {
		k.alpha *= f
	} else {
		k.color = k.color.Faded(f)
	}
	return k
}

// fill and stroke make k the paint of the fills or strokes that follow; each sets the drawing's alpha, which a current color fades by.
func (k ink) fill(d *core.Drawing) {
	d.SetAlpha(k.alpha)
	if k.current {
		d.FillFromView(core.PaintCurrentColor)
	} else {
		d.SetFillColor(k.color)
	}
}

func (k ink) stroke(d *core.Drawing) {
	d.SetAlpha(k.alpha)
	if k.current {
		d.StrokeFromView(core.PaintCurrentColor)
	} else {
		d.SetStrokeColor(k.color)
	}
}
