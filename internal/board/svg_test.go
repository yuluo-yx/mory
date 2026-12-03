package board

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSVGNativeParser(t *testing.T) {
	s := New()
	for i, kind := range []string{"rectangle", "ellipse", "diamond", "line", "arrow", "pen", "text"} {
		e := shape(kind)
		e.ID = kind
		e.X = float64(i * 120)
		e.Angle = math.Pi / 6
		if kind == "rectangle" {
			e.W = -100
			e.H = -60
		}
		if kind == "pen" {
			e.Points = []Point{{0, 0}, {20, 30}, {40, 20}}
		}
		if kind == "text" {
			e.Text = "<script> & \"quote\"\n你好"
		}
		s.Elements = append(s.Elements, e)
	}
	data, err := SVG(s)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("<script>")) || !bytes.Contains(data, []byte("&lt;script&gt; &amp;")) {
		t.Fatal("text not escaped")
	}
	if !bytes.Contains(data, []byte("<polyline")) || !bytes.Contains(data, []byte("rotate(")) {
		t.Fatal("missing paths or rotation")
	}
	parsed, err := ui.ParseSVG(data)
	if err != nil {
		t.Fatal(err)
	}
	if unsupported := parsed.Unsupported(); len(unsupported) != 0 {
		t.Fatalf("unsupported vector SVG: %v", unsupported)
	}
	w, h := parsed.Size()
	r := ViewBox(s)
	if math.Abs(float64(w)-r.W) > 1e-3 || math.Abs(float64(h)-r.H) > 1e-3 {
		t.Fatal("SVG dimensions differ")
	}
	// Verify the XML preserves the actual text after escaping.
	d := xml.NewDecoder(bytes.NewReader(data))
	var text strings.Builder
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if c, ok := token.(xml.CharData); ok {
			text.Write(c)
		}
	}
	if text.String() != "<script> & \"quote\"你好" {
		t.Fatalf("text changed: %q", text.String())
	}
}

func TestSVGDefaultsImagesAndDots(t *testing.T) {
	data, err := SVG(New())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`viewBox="0 0 640 480"`)) {
		t.Fatal(string(data))
	}
	closeRect(t, ViewBox(New()), Rect{0, 0, 640, 480})
	e := shape("pen")
	e.Points = []Point{{2, 3}}
	e.Stroke = ""
	e.Fill = ""
	s := sceneOf(e)
	s.Background = ""
	data, err = SVG(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("<circle")) || !bytes.Contains(data, []byte("#202124")) {
		t.Fatal(string(data))
	}
	closeRect(t, ViewBox(s), Rect{-13, -2, 50, 50})
	e = shape("image")
	e.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t))
	s = sceneOf(e)
	data, err = SVG(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(e.Image)) {
		t.Fatal("missing embedded image")
	}
	e = shape("arrow")
	e.W = 0
	e.H = 0
	s = sceneOf(e)
	if _, err = SVG(s); err != nil {
		t.Fatal(err)
	}
	_, err = SVG(Scene{})
	requireError(t, err)
}
