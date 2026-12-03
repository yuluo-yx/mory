package board

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func shape(kind string) Element {
	return Element{ID: "a", Kind: kind, X: 10, Y: 20, W: 100, H: 60, Stroke: "#123456", StrokeWidth: 2}
}
func sceneOf(e ...Element) Scene { s := New(); s.Elements = e; return s }
func requireError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestSceneRoundTrip(t *testing.T) {
	s := New()
	for i, kind := range []string{"rectangle", "ellipse", "diamond", "line", "arrow", "pen", "text", "image"} {
		e := shape(kind)
		e.ID = fmt.Sprint(i)
		e.Angle = .3
		if kind == "pen" {
			e.Points = []Point{{0, 0}, {10, 20}}
		}
		if kind == "text" {
			e.Text = "Hello <world> & \"friends\"\n你好"
		}
		if kind == "image" {
			e.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t))
		}
		s.Elements = append(s.Elements, e)
	}
	s.Elements[4].StartBinding = "0"
	s.Elements[4].EndBinding = "1"
	data, err := Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"strokeWidth"`, `"startBinding"`, `"endBinding"`, `"angle"`, `"image"`} {
		if !bytes.Contains(data, []byte(key)) {
			t.Errorf("missing key %s", key)
		}
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("scene changed during round trip")
	}
	if _, err = Marshal(New()); err != nil {
		t.Fatal(err)
	}
}

func TestSceneValidation(t *testing.T) {
	cases := map[string]func(*Scene){
		"version":                func(s *Scene) { s.Version = 2 },
		"element count":          func(s *Scene) { s.Elements = make([]Element, MaxElements+1) },
		"background":             func(s *Scene) { s.Background = "url(https://example.com/image)" },
		"empty id":               func(s *Scene) { s.Elements[0].ID = "" },
		"duplicate id":           func(s *Scene) { s.Elements = append(s.Elements, s.Elements[0]) },
		"long id":                func(s *Scene) { s.Elements[0].ID = strings.Repeat("a", 257) },
		"kind":                   func(s *Scene) { s.Elements[0].Kind = "video" },
		"nan":                    func(s *Scene) { s.Elements[0].X = math.NaN() },
		"infinity":               func(s *Scene) { s.Elements[0].H = math.Inf(1) },
		"coordinate":             func(s *Scene) { s.Elements[0].X = MaxCoordinate + 1 },
		"endpoint":               func(s *Scene) { s.Elements[0].X = MaxCoordinate },
		"stroke negative":        func(s *Scene) { s.Elements[0].StrokeWidth = -1 },
		"stroke huge":            func(s *Scene) { s.Elements[0].StrokeWidth = 1001 },
		"stroke nan":             func(s *Scene) { s.Elements[0].StrokeWidth = math.NaN() },
		"color":                  func(s *Scene) { s.Elements[0].Fill = `red\" onload=\"bad` },
		"oversized text":         func(s *Scene) { s.Elements[0].Text = strings.Repeat("a", MaxTextBytes+1) },
		"invalid utf8":           func(s *Scene) { s.Elements[0].Text = string([]byte{255}) },
		"xml control":            func(s *Scene) { s.Elements[0].Text = "\x01" },
		"text on shape":          func(s *Scene) { s.Elements[0].Text = "lost text" },
		"points on shape":        func(s *Scene) { s.Elements[0].Points = []Point{{1, 2}} },
		"empty pen":              func(s *Scene) { s.Elements[0].Kind = "pen" },
		"short line":             func(s *Scene) { s.Elements[0].Kind = "line"; s.Elements[0].Points = []Point{{1, 2}} },
		"point limit":            func(s *Scene) { s.Elements[0].Kind = "pen"; s.Elements[0].Points = make([]Point, MaxPoints+1) },
		"point nan":              func(s *Scene) { s.Elements[0].Kind = "pen"; s.Elements[0].Points = []Point{{math.NaN(), 0}} },
		"point world coordinate": func(s *Scene) { s.Elements[0].Kind = "pen"; s.Elements[0].Points = []Point{{MaxCoordinate, 0}} },
		"angle":                  func(s *Scene) { s.Elements[0].Angle = math.Inf(1) },
		"image url":              func(s *Scene) { s.Elements[0].Kind = "image"; s.Elements[0].Image = "https://example.com/image.png" },
		"image on shape":         func(s *Scene) { s.Elements[0].Image = "data:image/png;base64,abc" },
		"binding on shape":       func(s *Scene) { s.Elements[0].StartBinding = "a" },
		"missing binding":        func(s *Scene) { s.Elements[0].Kind = "arrow"; s.Elements[0].StartBinding = "missing" },
		"self binding":           func(s *Scene) { s.Elements[0].Kind = "arrow"; s.Elements[0].EndBinding = "a" },
		"open target": func(s *Scene) {
			s.Elements[0].Kind = "line"
			e := shape("arrow")
			e.ID = "b"
			e.StartBinding = "a"
			s.Elements = append(s.Elements, e)
		},
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			s := sceneOf(shape("rectangle"))
			modify(&s)
			requireError(t, Validate(s))
			_, err := Marshal(s)
			requireError(t, err)
		})
	}
	for _, color := range []string{"", "none", "transparent", "RED", "#fff", "#ffff", "#aabbcc", "#aabbccdd"} {
		s := sceneOf(shape("rectangle"))
		s.Background = color
		if err := Validate(s); err != nil {
			t.Fatal(color, err)
		}
	}
}

func TestParseRejectsUnsupportedJSON(t *testing.T) {
	for _, data := range []string{"", `{`, `null`, `[]`, `{"version":1,"surprise":true}`, `{"version":1,"version":1}`, `{"version":1,"Version":2}`, `{"version":1} {}`, `{"version":1,"elements":[{"id":"a","kind":"rectangle","x":"wrong"}]}`, `{"version":1,"elements":[{"id":"a","kind":"rectangle","w":1e999}]}`, strings.Repeat("[", 18) + strings.Repeat("]", 18), `{"version":1,"elements":[{"id":"a","kind":"rectangle","points":[{"x":1,"bad":2}]}]}`} {
		_, err := Parse([]byte(data))
		requireError(t, err)
	}
	_, err := Parse([]byte{255})
	requireError(t, err)
	_, err = Parse(bytes.Repeat([]byte(" "), MaxSceneBytes+1))
	requireError(t, err)
}

func TestAggregateLimits(t *testing.T) {
	s := New()
	for i := 0; i < 257; i++ {
		e := shape("text")
		e.ID = fmt.Sprint(i)
		e.Text = strings.Repeat("a", MaxTextBytes)
		s.Elements = append(s.Elements, e)
	}
	requireError(t, Validate(s))
	// Escaping can make a structurally valid scene exceed the serialized limit.
	s.Elements = s.Elements[:50]
	for i := range s.Elements {
		s.Elements[i].Text = strings.Repeat("<", MaxTextBytes)
	}
	if err := Validate(s); err != nil {
		t.Fatal(err)
	}
	_, err := Marshal(s)
	requireError(t, err)
}

func TestImageValidation(t *testing.T) {
	for _, uri := range []string{"data:image/jpeg;base64,AAAA", "data:image/png;base64,%%%", "data:image/png;base64,YQ==", "data:image/png;base64,YQ==\n"} {
		_, err := imageData(uri)
		requireError(t, err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t))
	if _, err := imageData(uri); err != nil {
		t.Fatal(err)
	}
}
