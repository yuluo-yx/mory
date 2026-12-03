package board

import "math"

// Rect is an axis-aligned bounding rectangle with nonnegative dimensions.
type Rect struct{ X, Y, W, H float64 }

func normalized(e Element) Rect {
	return Rect{math.Min(e.X, e.X+e.W), math.Min(e.Y, e.Y+e.H), math.Abs(e.W), math.Abs(e.H)}
}

func pathPoints(e Element) []Point {
	if len(e.Points) == 0 {
		return []Point{{e.X, e.Y}, {e.X + e.W, e.Y + e.H}}
	}
	p := make([]Point, len(e.Points))
	for i, v := range e.Points {
		p[i] = Point{e.X + v.X, e.Y + v.Y}
	}
	return p
}

func pointsBounds(p []Point) Rect {
	r := Rect{X: p[0].X, Y: p[0].Y}
	maxX, maxY := r.X, r.Y
	for _, v := range p[1:] {
		r.X = math.Min(r.X, v.X)
		r.Y = math.Min(r.Y, v.Y)
		maxX = math.Max(maxX, v.X)
		maxY = math.Max(maxY, v.Y)
	}
	r.W, r.H = maxX-r.X, maxY-r.Y
	return r
}

func localBounds(e Element) Rect {
	switch e.Kind {
	case "line", "arrow", "pen":
		return pointsBounds(pathPoints(e))
	}
	return normalized(e)
}
func center(e Element) Point { r := localBounds(e); return Point{r.X + r.W/2, r.Y + r.H/2} }
func rotate(p, c Point, a float64) Point {
	s, co := math.Sincos(a)
	x, y := p.X-c.X, p.Y-c.Y
	return Point{c.X + x*co - y*s, c.Y + x*s + y*co}
}
func corners(r Rect) []Point {
	return []Point{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X + r.W, r.Y + r.H}, {r.X, r.Y + r.H}}
}
func diamond(r Rect) []Point {
	return []Point{{r.X + r.W/2, r.Y}, {r.X + r.W, r.Y + r.H/2}, {r.X + r.W/2, r.Y + r.H}, {r.X, r.Y + r.H/2}}
}

func arrowHead(e Element) []Point {
	p := pathPoints(e)
	end := p[len(p)-1]
	for i := len(p) - 2; i >= 0; i-- {
		dx, dy := end.X-p[i].X, end.Y-p[i].Y
		length := math.Hypot(dx, dy)
		if length == 0 {
			continue
		}
		size := math.Max(10, e.StrokeWidth*4)
		x, y := dx/length*size, dy/length*size
		return []Point{{end.X - x + y/2, end.Y - y - x/2}, end, {end.X - x - y/2, end.Y - y + x/2}}
	}
	return nil
}

// Bounds returns world-space geometry bounds, including arrowheads and rotation,
// but excluding stroke thickness. Negative dimensions are normalized.
func Bounds(e Element) Rect {
	r := localBounds(e)
	c := center(e)
	var p []Point
	switch e.Kind {
	case "ellipse":
		s, co := math.Sincos(e.Angle)
		w := math.Hypot(r.W/2*co, r.H/2*s)
		h := math.Hypot(r.W/2*s, r.H/2*co)
		return Rect{c.X - w, c.Y - h, 2 * w, 2 * h}
	case "diamond":
		p = diamond(r)
	case "line", "arrow", "pen":
		p = pathPoints(e)
		if e.Kind == "arrow" {
			p = append(p, arrowHead(e)...)
		}
	default:
		p = corners(r)
	}
	for i := range p {
		p[i] = rotate(p[i], c, e.Angle)
	}
	return pointsBounds(p)
}

// Bounds returns the union of element geometry, or the zero rectangle if empty.
func (s Scene) Bounds() Rect {
	if len(s.Elements) == 0 {
		return Rect{}
	}
	r := Bounds(s.Elements[0])
	for _, e := range s.Elements[1:] {
		b := Bounds(e)
		right, bottom := math.Max(r.X+r.W, b.X+b.W), math.Max(r.Y+r.H, b.Y+b.H)
		r.X = math.Min(r.X, b.X)
		r.Y = math.Min(r.Y, b.Y)
		r.W = right - r.X
		r.H = bottom - r.Y
	}
	return r
}

func distance(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	if dx == 0 && dy == 0 {
		return math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy)
}
func nearPath(p Point, points []Point, tolerance float64, closed bool) bool {
	if len(points) == 1 {
		return distance(p, points[0], points[0]) <= tolerance
	}
	for i := 1; i < len(points); i++ {
		if distance(p, points[i-1], points[i]) <= tolerance {
			return true
		}
	}
	return closed && distance(p, points[len(points)-1], points[0]) <= tolerance
}

// Hit selects closed shapes by their interior (even when unfilled), and open
// paths by distance to their strokes. Negative tolerance is treated as zero.
func Hit(e Element, p Point, tolerance float64) bool {
	if !finite(p.X) || !finite(p.Y) || !finite(tolerance) || !finite(e.Angle) {
		return false
	}
	p = rotate(p, center(e), -e.Angle)
	t := math.Max(0, tolerance) + e.StrokeWidth/2
	r := localBounds(e)
	switch e.Kind {
	case "line", "pen", "arrow":
		if nearPath(p, pathPoints(e), t, false) {
			return true
		}
		return e.Kind == "arrow" && len(arrowHead(e)) > 0 && nearPath(p, arrowHead(e), t, false)
	case "ellipse":
		if r.W == 0 || r.H == 0 {
			return distance(p, Point{r.X, r.Y}, Point{r.X + r.W, r.Y + r.H}) <= t
		}
		x, y := math.Abs(p.X-r.X-r.W/2), math.Abs(p.Y-r.Y-r.H/2)
		a, b := r.W/2, r.H/2
		if x*x/(a*a)+y*y/(b*b) <= 1 {
			return true
		}
		// The closest ellipse point satisfies a monotone Lagrange multiplier
		// equation. Bisection keeps tolerance in world units for thin ellipses.
		lo, hi := 0.0, math.Max(a, b)*math.Hypot(x, y)
		for i := 0; i < 64; i++ {
			m := (lo + hi) / 2
			v := math.Pow(a*x/(m+a*a), 2) + math.Pow(b*y/(m+b*b), 2)
			if v > 1 {
				lo = m
			} else {
				hi = m
			}
		}
		return math.Hypot(x-a*a*x/(hi+a*a), y-b*b*y/(hi+b*b)) <= t
	case "diamond":
		if r.W > 0 && r.H > 0 && math.Abs(p.X-r.X-r.W/2)/(r.W/2)+math.Abs(p.Y-r.Y-r.H/2)/(r.H/2) <= 1 {
			return true
		}
		return nearPath(p, diamond(r), t, true)
	case "rectangle", "text", "image":
		dx := math.Max(math.Max(r.X-p.X, p.X-r.X-r.W), 0)
		dy := math.Max(math.Max(r.Y-p.Y, p.Y-r.Y-r.H), 0)
		return math.Hypot(dx, dy) <= t
	}
	return false
}

func bindingEdge(e Element, toward Point) Point {
	c := center(e)
	p := rotate(toward, c, -e.Angle)
	dx, dy := p.X-c.X, p.Y-c.Y
	r := localBounds(e)
	a, b := r.W/2, r.H/2
	if (dx == 0 && dy == 0) || a == 0 || b == 0 {
		return c
	}
	var scale float64
	switch e.Kind {
	case "ellipse":
		scale = 1 / math.Hypot(dx/a, dy/b)
	case "diamond":
		scale = 1 / (math.Abs(dx)/a + math.Abs(dy)/b)
	default:
		scale = 1 / math.Max(math.Abs(dx)/a, math.Abs(dy)/b)
	}
	return rotate(Point{c.X + dx*scale, c.Y + dy*scale}, c, e.Angle)
}

// NormalizeBindings moves bound arrow endpoints to target edges. It bakes an
// arrow's rotation into its points before connecting; intermediate points stay
// in world position. Missing targets are left untouched and rejected by Validate.
func (s *Scene) NormalizeBindings() {
	targets := make(map[string]Element, len(s.Elements))
	for _, e := range s.Elements {
		targets[e.ID] = e
	}
	for i := range s.Elements {
		e := &s.Elements[i]
		if e.Kind != "arrow" || (e.StartBinding == "" && e.EndBinding == "") {
			continue
		}
		p := pathPoints(*e)
		if len(p) < 2 { // An in-progress arrow is not yet a valid scene element.
			continue
		}
		c := center(*e)
		for j := range p {
			p[j] = rotate(p[j], c, e.Angle)
		}
		start, hasStart := targets[e.StartBinding]
		end, hasEnd := targets[e.EndBinding]
		last := len(p) - 1
		startToward, endToward := p[1], p[last-1]
		if last == 1 {
			if hasEnd {
				startToward = center(end)
			}
			if hasStart {
				endToward = center(start)
			}
		}
		if hasStart {
			p[0] = bindingEdge(start, startToward)
		}
		if hasEnd {
			p[last] = bindingEdge(end, endToward)
		}
		e.X, e.Y = p[0].X, p[0].Y
		e.W, e.H = p[last].X-e.X, p[last].Y-e.Y
		e.Angle = 0
		e.Points = make([]Point, len(p))
		for j, v := range p {
			e.Points[j] = Point{v.X - e.X, v.Y - e.Y}
		}
	}
}
