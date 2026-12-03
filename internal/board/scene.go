// Package board implements a native, portable drawing scene without UI dependencies.
package board

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	Version       = 1
	MaxElements   = 10000
	MaxPoints     = 100000
	MaxTextBytes  = 64 << 10
	MaxSceneBytes = 16 << 20
	MaxCoordinate = 1e6
)

// Point is a position, or an element-relative offset in Element.Points.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Element describes one drawing primitive. Points are offsets from X/Y for
// line, arrow and pen. Without Points, line and arrow end at X+W/Y+H.
// Text uses the normalized rectangle, a fixed 20-unit font and 24-unit lines.
// Angle is in radians around the unrotated geometry center. Image accepts only
// PNG data URIs. Bindings name closed-shape IDs and are supported on arrows.
type Element struct {
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	W            float64 `json:"w"`
	H            float64 `json:"h"`
	Stroke       string  `json:"stroke"`
	Fill         string  `json:"fill"`
	StrokeWidth  float64 `json:"strokeWidth"`
	Text         string  `json:"text"`
	Points       []Point `json:"points"`
	Angle        float64 `json:"angle"`
	Image        string  `json:"image"`
	StartBinding string  `json:"startBinding"`
	EndBinding   string  `json:"endBinding"`
}

// Scene is the versioned, JSON-serializable drawing document.
type Scene struct {
	Version    int       `json:"version"`
	Elements   []Element `json:"elements"`
	Background string    `json:"background"`
}

// New returns an empty scene with a white background.
func New() Scene { return Scene{Version: Version, Elements: []Element{}, Background: "#ffffff"} }

// Parse rejects unknown fields, duplicate keys and unsupported scene contents.
func Parse(data []byte) (Scene, error) {
	if len(data) > MaxSceneBytes || !utf8.Valid(data) {
		return Scene{}, fmt.Errorf("board: scene exceeds size limit or is not UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := checkJSON(d, 0); err != nil {
		return Scene{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Scene{}, fmt.Errorf("board: trailing JSON data")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var s Scene
	if err := d.Decode(&s); err != nil {
		return Scene{}, fmt.Errorf("board: invalid scene JSON: %w", err)
	}
	if err := Validate(s); err != nil {
		return Scene{}, err
	}
	return s, nil
}

// checkJSON prevents duplicate properties from silently replacing user content.
func checkJSON(d *json.Decoder, depth int) error {
	if depth > 16 {
		return fmt.Errorf("board: JSON nesting exceeds limit")
	}
	t, err := d.Token()
	if err != nil {
		return fmt.Errorf("board: invalid JSON: %w", err)
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			if err != nil {
				return fmt.Errorf("board: invalid JSON key: %w", err)
			}
			name, ok := key.(string)
			if !ok || seen[strings.ToLower(name)] {
				return fmt.Errorf("board: duplicate or invalid JSON key %v", key)
			}
			seen[strings.ToLower(name)] = true
		}
		if err := checkJSON(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// Marshal validates before serializing; unsupported data is never discarded.
func Marshal(s Scene) ([]byte, error) {
	if err := Validate(s); err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxSceneBytes {
		return nil, fmt.Errorf("board: scene exceeds size limit")
	}
	return b, nil
}

var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

// Colors are literal paints only: external resources and CSS expressions are
// deliberately outside the scene format. Empty paints select renderer defaults.
func validColor(s string) bool {
	if s == "" || hexColor.MatchString(s) {
		return true
	}
	switch strings.ToLower(s) {
	case "none", "transparent", "black", "white", "red", "green", "blue", "yellow", "orange", "purple", "pink", "gray", "grey", "silver", "maroon", "olive", "lime", "aqua", "teal", "navy", "fuchsia", "cyan", "magenta", "brown":
		return true
	}
	return false
}

func finite(v float64) bool     { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func coordinate(v float64) bool { return finite(v) && math.Abs(v) <= MaxCoordinate }

// Validate checks the supported version, literal colors, unique nonempty IDs,
// finite coordinates (including endpoints), and bounded content. Limits count
// text in UTF-8 bytes and points across the entire scene.
func Validate(s Scene) error {
	if s.Version != Version {
		return fmt.Errorf("board: unsupported scene version %d", s.Version)
	}
	if len(s.Elements) > MaxElements {
		return fmt.Errorf("board: too many elements")
	}
	if !validColor(s.Background) {
		return fmt.Errorf("board: unsupported background color")
	}
	ids := make(map[string]string, len(s.Elements))
	points, content := 0, 0
	for i, e := range s.Elements {
		if e.ID == "" || len(e.ID) > 256 || !validXML(e.ID) || ids[e.ID] != "" {
			return fmt.Errorf("board: element %d has an invalid or duplicate ID", i)
		}
		ids[e.ID] = e.Kind
		switch e.Kind {
		case "rectangle", "ellipse", "diamond", "line", "arrow", "pen", "text", "image":
		default:
			return fmt.Errorf("board: unsupported element kind %q", e.Kind)
		}
		for _, v := range []float64{e.X, e.Y, e.W, e.H, e.X + e.W, e.Y + e.H} {
			if !coordinate(v) {
				return fmt.Errorf("board: element %q has an invalid coordinate", e.ID)
			}
		}
		if !finite(e.StrokeWidth) || e.StrokeWidth < 0 || e.StrokeWidth > 1000 {
			return fmt.Errorf("board: element %q has an invalid stroke width", e.ID)
		}
		if !validColor(e.Stroke) || !validColor(e.Fill) {
			return fmt.Errorf("board: element %q has an unsupported color", e.ID)
		}
		if len(e.Text) > MaxTextBytes || !validXML(e.Text) {
			return fmt.Errorf("board: element %q has invalid or oversized text", e.ID)
		}
		if e.Kind != "text" && e.Text != "" {
			return fmt.Errorf("board: text is only supported on text elements")
		}
		if e.Kind != "line" && e.Kind != "arrow" && e.Kind != "pen" && len(e.Points) != 0 {
			return fmt.Errorf("board: points are only supported on line, arrow and pen elements")
		}
		if (e.Kind == "pen" && len(e.Points) == 0) || ((e.Kind == "line" || e.Kind == "arrow") && len(e.Points) == 1) {
			return fmt.Errorf("board: element %q has insufficient points", e.ID)
		}
		if !finite(e.Angle) || math.Abs(e.Angle) > 2*math.Pi*1000 {
			return fmt.Errorf("board: invalid rotation angle")
		}
		if e.Kind == "image" {
			if _, err := imageData(e.Image); err != nil {
				return err
			}
		} else if e.Image != "" {
			return fmt.Errorf("board: image data requires an image element")
		}
		if e.Kind != "arrow" && (e.StartBinding != "" || e.EndBinding != "") {
			return fmt.Errorf("board: bindings require an arrow element")
		}
		points += len(e.Points)
		if points > MaxPoints {
			return fmt.Errorf("board: too many points")
		}
		content += len(e.ID) + len(e.Text) + len(e.Image)
		if content > MaxSceneBytes {
			return fmt.Errorf("board: scene content exceeds size limit")
		}
		for _, p := range e.Points {
			if !coordinate(p.X) || !coordinate(p.Y) || !coordinate(e.X+p.X) || !coordinate(e.Y+p.Y) {
				return fmt.Errorf("board: element %q has an invalid point", e.ID)
			}
		}
	}
	for _, e := range s.Elements {
		for _, id := range []string{e.StartBinding, e.EndBinding} {
			if id == "" {
				continue
			}
			kind := ids[id]
			if kind == "" || id == e.ID {
				return fmt.Errorf("board: invalid binding target %q", id)
			}
			if kind == "arrow" || kind == "line" || kind == "pen" {
				return fmt.Errorf("board: binding target must be a closed shape")
			}
		}
	}
	return nil
}

// XML 1.0 cannot represent all Unicode control characters, even when escaped.
func validXML(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != '\t' && r != '\n' && r != '\r' && (r < 0x20 || r == 0xfffe || r == 0xffff) {
			return false
		}
	}
	return true
}

func clone(s Scene) Scene {
	if s.Elements != nil {
		s.Elements = append([]Element{}, s.Elements...)
		for i := range s.Elements {
			if s.Elements[i].Points != nil {
				s.Elements[i].Points = append([]Point{}, s.Elements[i].Points...)
			}
		}
	}
	return s
}
