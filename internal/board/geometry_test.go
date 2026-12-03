package board

import (
	"math"
	"testing"
)

func closeRect(t *testing.T, got, want Rect) {
	t.Helper()
	if math.Abs(got.X-want.X) > 1e-8 || math.Abs(got.Y-want.Y) > 1e-8 || math.Abs(got.W-want.W) > 1e-8 || math.Abs(got.H-want.H) > 1e-8 {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestBounds(t *testing.T) {
	e := shape("rectangle")
	e.W = -100
	e.H = -60
	closeRect(t, Bounds(e), Rect{-90, -40, 100, 60})
	e = shape("rectangle")
	e.Angle = math.Pi / 2
	closeRect(t, Bounds(e), Rect{30, 0, 60, 100})
	e.Kind = "ellipse"
	closeRect(t, Bounds(e), Rect{30, 0, 60, 100})
	e.Kind = "diamond"
	closeRect(t, Bounds(e), Rect{30, 0, 60, 100})
	e = shape("pen")
	e.Points = []Point{{-20, 1}, {30, -5}, {10, 80}}
	closeRect(t, Bounds(e), Rect{-10, 15, 50, 85})
	e = Element{Kind: "arrow", W: 100, StrokeWidth: 2}
	closeRect(t, Bounds(e), Rect{0, -5, 100, 10})
	e.Points = []Point{{0, 0}, {100, 0}, {100, 0}}
	closeRect(t, Bounds(e), Rect{0, -5, 100, 10})
	e.Points = []Point{{0, 0}, {0, 0}}
	closeRect(t, Bounds(e), Rect{})
	closeRect(t, New().Bounds(), Rect{})
	s := sceneOf(shape("rectangle"), Element{Kind: "rectangle", X: -30, Y: -40, W: 20, H: 20})
	closeRect(t, s.Bounds(), Rect{-30, -40, 140, 120})
}

func TestHitGeometry(t *testing.T) {
	cases := []struct {
		name string
		e    Element
		p    Point
		t    float64
		want bool
	}{
		{"rectangle center", shape("rectangle"), Point{50, 50}, 0, true},
		{"rectangle outside", shape("rectangle"), Point{0, 0}, 0, false},
		{"rectangle tolerance", shape("rectangle"), Point{8, 20}, 1, true},
		{"ellipse center", shape("ellipse"), Point{60, 50}, 0, true},
		{"ellipse corner", shape("ellipse"), Point{10, 20}, 0, false},
		{"ellipse tolerance", shape("ellipse"), Point{112, 50}, 1, true},
		{"diamond center", shape("diamond"), Point{60, 50}, 0, true},
		{"diamond corner", shape("diamond"), Point{10, 20}, 0, false},
		{"line midpoint", shape("line"), Point{60, 50}, 0, true},
		{"line far", shape("line"), Point{60, 70}, 1, false},
		{"arrow tip", Element{Kind: "arrow", W: 100, StrokeWidth: 2}, Point{90, 5}, 0, true},
		{"arrow outside", Element{Kind: "arrow", W: 100, StrokeWidth: 2}, Point{90, 20}, 0, false},
		{"single pen", Element{Kind: "pen", Points: []Point{{3, 4}}, StrokeWidth: 4}, Point{4, 4}, 0, true},
		{"single pen outside", Element{Kind: "pen", Points: []Point{{3, 4}}, StrokeWidth: 4}, Point{8, 4}, 0, false},
		{"zero ellipse", Element{Kind: "ellipse", H: 10}, Point{0, 5}, 0, true},
		{"zero diamond", Element{Kind: "diamond", H: 10}, Point{0, 5}, 0, true},
		{"zero line", Element{Kind: "line"}, Point{0, 0}, -1, true},
		{"unknown", Element{Kind: "unknown"}, Point{0, 0}, 0, false},
		{"nan", shape("rectangle"), Point{math.NaN(), 0}, 0, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Hit(tt.e, tt.p, tt.t); got != tt.want {
				t.Fatalf("hit=%v want %v", got, tt.want)
			}
		})
	}
	for _, kind := range []string{"rectangle", "ellipse", "diamond", "image", "text", "line", "arrow", "pen"} {
		e := shape(kind)
		if kind == "pen" {
			e.Points = []Point{{0, 0}, {100, 60}}
		}
		e.Angle = .73
		p := rotate(Point{60, 50}, center(e), e.Angle)
		if !Hit(e, p, 0) {
			t.Errorf("rotated %s center missed", kind)
		}
		if Hit(e, Point{1000, 1000}, 0) {
			t.Errorf("rotated %s false positive", kind)
		}
	}
}

func TestBindings(t *testing.T) {
	left := Element{ID: "left", Kind: "rectangle", W: 100, H: 100}
	right := Element{ID: "right", Kind: "ellipse", X: 200, W: 100, H: 100}
	arrow := Element{ID: "arrow", Kind: "arrow", X: 50, Y: 50, W: 200, StartBinding: "left", EndBinding: "right"}
	s := sceneOf(left, right, arrow)
	s.NormalizeBindings()
	a := s.Elements[2]
	if a.X != 100 || a.Y != 50 || a.W != 100 || a.H != 0 {
		t.Fatalf("incorrect endpoints %+v", a)
	}
	before := s.Elements[2]
	s.NormalizeBindings()
	if !sameScene(sceneOf(before), sceneOf(s.Elements[2])) {
		t.Fatal("normalization is not idempotent")
	}
	if err := Validate(s); err != nil {
		t.Fatal(err)
	}
	s.Elements[0].Kind = "diamond"
	s.Elements[0].Angle = math.Pi / 2
	s.Elements[1].Y = 100
	s.NormalizeBindings()
	if !Hit(s.Elements[0], Point{s.Elements[2].X, s.Elements[2].Y}, 1e-8) {
		t.Fatal("binding misses rotated target")
	}
	// Bent arrows retain their middle vertex and remove only baked rotation.
	a = arrow
	a.Points = []Point{{0, 0}, {70, 80}, {200, 0}}
	a.Angle = .4
	middle := rotate(Point{a.X + 70, a.Y + 80}, center(a), a.Angle)
	s.Elements[2] = a
	s.NormalizeBindings()
	a = s.Elements[2]
	if a.Angle != 0 || math.Hypot(a.X+a.Points[1].X-middle.X, a.Y+a.Points[1].Y-middle.Y) > 1e-8 {
		t.Fatal("middle vertex moved")
	}
	a.StartBinding = "missing"
	a.EndBinding = ""
	s.Elements[2] = a
	s.NormalizeBindings()
	requireError(t, Validate(s))
	if got := bindingEdge(Element{W: 0, H: 10}, Point{4, 4}); got != (Point{0, 5}) {
		t.Fatal(got)
	}
	if got := bindingEdge(left, Point{50, 50}); got != (Point{50, 50}) {
		t.Fatal(got)
	}
	s.Elements[2].Points = []Point{{0, 0}}
	s.NormalizeBindings() // In-progress UI arrows must not panic.
	requireError(t, Validate(s))
}
