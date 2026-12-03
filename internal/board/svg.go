package board

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func paint(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
func pointList(p []Point) string {
	var b strings.Builder
	for i, v := range p {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(number(v.X))
		b.WriteByte(',')
		b.WriteString(number(v.Y))
	}
	return b.String()
}

// ViewBox returns the shared export viewport: geometry bounds plus 24 units and
// half the largest stroke on every side. An empty scene uses 0,0,640,480.
func ViewBox(s Scene) Rect {
	if len(s.Elements) == 0 {
		return Rect{0, 0, 640, 480}
	}
	r := s.Bounds()
	padding := 24.0
	for _, e := range s.Elements {
		padding = math.Max(padding, 24+e.StrokeWidth/2)
	}
	return Rect{r.X - padding, r.Y - padding, r.W + 2*padding, r.H + 2*padding}
}

// SVG exports a self-contained SVG, with literal paints and escaped text.
// Images use embedded PNG data; consumers must support SVG image elements.
func SVG(s Scene) ([]byte, error) {
	if err := Validate(s); err != nil {
		return nil, err
	}
	r := ViewBox(s)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="%s %s %s %s">`, number(r.W), number(r.H), number(r.X), number(r.Y), number(r.W), number(r.H))
	fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, number(r.X), number(r.Y), number(r.W), number(r.H), paint(s.Background, "#ffffff"))
	for _, e := range s.Elements {
		r := localBounds(e)
		c := center(e)
		fmt.Fprintf(&b, `<g transform="rotate(%s %s %s)" stroke="%s" stroke-width="%s" fill="%s" stroke-linecap="round" stroke-linejoin="round">`, number(e.Angle*180/math.Pi), number(c.X), number(c.Y), paint(e.Stroke, "#202124"), number(e.StrokeWidth), paint(e.Fill, "none"))
		switch e.Kind {
		case "rectangle":
			fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s"/>`, number(r.X), number(r.Y), number(r.W), number(r.H))
		case "ellipse":
			fmt.Fprintf(&b, `<ellipse cx="%s" cy="%s" rx="%s" ry="%s"/>`, number(c.X), number(c.Y), number(r.W/2), number(r.H/2))
		case "diamond":
			fmt.Fprintf(&b, `<polygon points="%s"/>`, pointList(diamond(r)))
		case "line", "arrow", "pen":
			p := pathPoints(e)
			if len(p) == 1 {
				fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" stroke="none"/>`, number(p[0].X), number(p[0].Y), number(e.StrokeWidth/2), paint(e.Stroke, "#202124"))
			} else {
				fmt.Fprintf(&b, `<polyline points="%s" fill="none"/>`, pointList(p))
			}
			if e.Kind == "arrow" && len(arrowHead(e)) > 0 {
				fmt.Fprintf(&b, `<polyline points="%s" fill="none"/>`, pointList(arrowHead(e)))
			}
		case "text":
			fmt.Fprintf(&b, `<text font-family="sans-serif" font-size="20" fill="%s" stroke="none" xml:space="preserve">`, paint(e.Stroke, "#202124"))
			for i, line := range strings.Split(strings.ReplaceAll(e.Text, "\r\n", "\n"), "\n") {
				fmt.Fprintf(&b, `<tspan x="%s" y="%s">%s</tspan>`, number(r.X), number(r.Y+20+float64(i)*24), escape(line))
			}
			b.WriteString(`</text>`)
		case "image":
			fmt.Fprintf(&b, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none" href="%s"/>`, number(r.X), number(r.Y), number(r.W), number(r.H), e.Image)
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg>`)
	if b.Len() > MaxPNGBytes {
		return nil, fmt.Errorf("board: SVG exceeds size limit")
	}
	return []byte(b.String()), nil
}
