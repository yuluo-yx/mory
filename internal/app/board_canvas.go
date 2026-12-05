package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/board"
)

// nativeBoardEditor owns only the editing session. The host owns persistence.
// Pointer gestures and native text edits are transactions, never frame snapshots.
type nativeBoardEditor struct {
	scene                  board.Scene
	history                *board.History
	selected               map[string]bool
	tool, stroke, fill     string
	width                  float64
	zoom, panX, panY       float64
	viewport               ui.Rect
	fitPending             bool
	drag                   *nativeBoardDrag
	textID, text           string
	textFocus, canvasFocus bool
	revision, nextID       uint64
	services               ui.Services
	images                 map[string]*ui.Bitmap
	ChooseImage            func()
	lastError              string
}

type nativeBoardDrag struct {
	before      board.Scene
	mode, id    string
	handle      int
	start, last board.Point
	panX, panY  float64
	moved       bool
	selection   map[string]bool
}

func newNativeBoardEditor(scene board.Scene) *nativeBoardEditor {
	h := board.NewHistory(scene)
	return &nativeBoardEditor{scene: h.Current(), history: h, selected: map[string]bool{}, tool: "select", stroke: "#1f2937", fill: "none", width: 2, zoom: 1, panX: 32, panY: 32, fitPending: len(scene.Elements) > 0, images: map[string]*ui.Bitmap{}}
}

func nativeBoardClone(s board.Scene) board.Scene {
	s.Elements = append([]board.Element(nil), s.Elements...)
	for i := range s.Elements {
		s.Elements[i].Points = append([]board.Point(nil), s.Elements[i].Points...)
	}
	return s
}

func (b *nativeBoardEditor) Scene() board.Scene { return nativeBoardClone(b.scene) }
func (b *nativeBoardEditor) Revision() uint64   { return b.revision }
func (b *nativeBoardEditor) Busy() bool         { return b.drag != nil || b.textID != "" }

func (b *nativeBoardEditor) commit() {
	// Deleting a target detaches its arrows while preserving their last endpoints.
	ids := make(map[string]bool, len(b.scene.Elements))
	for _, e := range b.scene.Elements {
		ids[e.ID] = true
	}
	for i := range b.scene.Elements {
		e := &b.scene.Elements[i]
		if !ids[e.StartBinding] {
			e.StartBinding = ""
		}
		if !ids[e.EndBinding] {
			e.EndBinding = ""
		}
	}
	b.scene.NormalizeBindings()
	if _, err := board.Marshal(b.scene); err != nil {
		b.lastError = err.Error()
		b.scene = b.history.Current()
		b.selected = map[string]bool{}
		return
	}
	b.lastError = ""
	if b.history.Commit(b.scene) {
		b.revision++
	}
}

// CommitText saves text already committed by the platform IME. Unconfirmed
// candidates remain the platform's responsibility, not a second text buffer.
// Saving or closing also finishes a captured pointer gesture exactly once.
func (b *nativeBoardEditor) CommitText() {
	if b.drag != nil {
		b.finishDrag(false)
	}
	if b.textID == "" {
		return
	}
	for i := range b.scene.Elements {
		e := &b.scene.Elements[i]
		if e.ID != b.textID {
			continue
		}
		e.Text = b.text
		if strings.TrimSpace(e.Text) == "" {
			delete(b.selected, e.ID)
			b.scene.Elements = append(b.scene.Elements[:i], b.scene.Elements[i+1:]...)
		} else {
			e.W = math.Max(e.W, float64(utf8.RuneCountInString(e.Text))*12)
			e.H = math.Max(e.H, 28)
		}
		break
	}
	b.textID, b.text = "", ""
	b.textFocus, b.canvasFocus = false, true
	b.commit()
}

func (b *nativeBoardEditor) Undo() {
	b.CommitText()
	if b.history.Undo() {
		b.scene = b.history.Current()
		b.revision++
		b.selected = map[string]bool{}
	}
}
func (b *nativeBoardEditor) Redo() {
	b.CommitText()
	if b.history.Redo() {
		b.scene = b.history.Current()
		b.revision++
		b.selected = map[string]bool{}
	}
}

func (b *nativeBoardEditor) id() string {
	for {
		b.nextID++
		id := fmt.Sprintf("native-%d", b.nextID)
		found := false
		for _, e := range b.scene.Elements {
			if e.ID == id {
				found = true
				break
			}
		}
		if !found {
			return id
		}
	}
}

func (b *nativeBoardEditor) AddImage(dataURI string, w, h float64) error {
	if !strings.HasPrefix(dataURI, "data:image/png;base64,") || !nativeBoardFinite(w, h) || w <= 0 || h <= 0 {
		return fmt.Errorf("board: invalid image data or dimensions")
	}
	b.CommitText()
	// Reserve the property strip when insertion makes it visible for the first time.
	viewportHeight := float64(b.viewport.H)
	if len(b.selected) == 0 && (b.tool == "select" || b.tool == "hand") {
		viewportHeight = math.Max(1, viewportHeight-54)
	}
	// Keep every corner reachable at the current zoom without enlarging small images.
	if b.viewport.W > 0 && b.viewport.H > 0 {
		scale := math.Min(1, math.Min(math.Max(1, float64(b.viewport.W)-64)/(w*b.zoom), math.Max(1, viewportHeight-64)/(h*b.zoom)))
		w, h = w*scale, h*scale
	}
	p := b.world(float64(b.viewport.W)/2, viewportHeight/2)
	e := board.Element{ID: b.id(), Kind: "image", X: p.X - w/2, Y: p.Y - h/2, W: w, H: h, Image: dataURI, Stroke: b.stroke, Fill: "none", StrokeWidth: b.width}
	candidate := b.Scene()
	candidate.Elements = append(candidate.Elements, e)
	// Validate encoded size and image dimensions before decoding a bitmap.
	if _, err := board.Marshal(candidate); err != nil {
		return err
	}
	if b.bitmap(dataURI) == nil {
		return fmt.Errorf("board: could not decode PNG image")
	}
	b.scene = candidate
	b.selected = map[string]bool{e.ID: true}
	b.tool = "select"
	b.commit()
	return nil
}

func nativeBoardFinite(v ...float64) bool {
	for _, n := range v {
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return false
		}
	}
	return true
}

func (b *nativeBoardEditor) world(x, y float64) board.Point {
	return board.Point{X: (x - b.panX) / b.zoom, Y: (y - b.panY) / b.zoom}
}
func (b *nativeBoardEditor) hit(p board.Point) int {
	for i := len(b.scene.Elements) - 1; i >= 0; i-- {
		if board.Hit(b.scene.Elements[i], p, 6/b.zoom) {
			return i
		}
	}
	return -1
}
func (b *nativeBoardEditor) bind(p board.Point) string {
	for i := len(b.scene.Elements) - 1; i >= 0; i-- {
		e := b.scene.Elements[i]
		if e.Kind == "rectangle" || e.Kind == "ellipse" || e.Kind == "diamond" || e.Kind == "image" || e.Kind == "text" {
			if board.Hit(e, p, 8/b.zoom) {
				return e.ID
			}
		}
	}
	return ""
}

func (b *nativeBoardEditor) startText(id string) {
	for _, e := range b.scene.Elements {
		if e.ID == id {
			b.textID, b.text, b.textFocus = id, e.Text, true
			return
		}
	}
}

func (b *nativeBoardEditor) begin(ev ui.InputEvent) bool {
	if ev.Button != 0 && ev.Button != 2 {
		return false
	}
	b.CommitText()
	b.canvasFocus = true
	p := b.world(float64(ev.X), float64(ev.Y))
	d := &nativeBoardDrag{before: b.Scene(), start: p, last: p, panX: b.panX, panY: b.panY, selection: map[string]bool{}}
	for id, selected := range b.selected {
		d.selection[id] = selected
	}
	if b.tool == "hand" || ev.Button == 2 {
		d.mode = "pan"
		b.drag = d
		return true
	}
	if b.tool == "eraser" {
		d.mode = "erase"
		b.drag = d
		b.eraseBetween(p, p)
		return true
	}
	if b.tool == "select" {
		for i := len(b.scene.Elements) - 1; i >= 0; i-- {
			e := b.scene.Elements[i]
			if !b.selected[e.ID] {
				continue
			}
			nearest := 9.0
			for _, h := range nativeBoardHandles(e) {
				distance := math.Hypot(p.X-h.point.X, p.Y-h.point.Y) * b.zoom
				if distance < nearest {
					nearest = distance
					d.mode, d.id, d.handle = h.mode, e.ID, h.index
				}
			}
			if d.mode != "" {
				b.drag = d
				return true
			}
		}
		i := b.hit(p)
		if i < 0 {
			if ev.Mods&ui.Shift == 0 {
				b.selected = map[string]bool{}
			}
			d.mode = "marquee"
		} else {
			e := b.scene.Elements[i]
			if ev.Mods&ui.Shift != 0 {
				if b.selected[e.ID] {
					delete(b.selected, e.ID)
				} else {
					b.selected[e.ID] = true
				}
			} else if !b.selected[e.ID] {
				b.selected = map[string]bool{e.ID: true}
			}
			d.mode, d.id = "move", e.ID
			b.stroke, b.fill, b.width = e.Stroke, e.Fill, e.StrokeWidth
		}
		b.drag = d
		return true
	}
	e := board.Element{ID: b.id(), Kind: b.tool, X: p.X, Y: p.Y, Stroke: b.stroke, Fill: b.fill, StrokeWidth: b.width}
	if b.tool == "text" {
		e.W, e.H = 160, 28
		b.scene.Elements = append(b.scene.Elements, e)
		b.selected = map[string]bool{e.ID: true}
		b.startText(e.ID)
		return true
	}
	if b.tool == "line" || b.tool == "arrow" || b.tool == "pen" {
		e.Points = []board.Point{{}, {}}
	}
	if b.tool == "arrow" {
		e.StartBinding = b.bind(p)
	}
	b.scene.Elements = append(b.scene.Elements, e)
	b.selected = map[string]bool{e.ID: true}
	d.mode, d.id = "draw", e.ID
	b.drag = d
	return true
}

func (b *nativeBoardEditor) move(ev ui.InputEvent) bool {
	d := b.drag
	if d == nil {
		return false
	}
	p := b.world(float64(ev.X), float64(ev.Y))
	previous := d.last
	d.last = p
	if d.mode == "erase" {
		b.eraseBetween(previous, p)
		return true
	}
	dx, dy := p.X-d.start.X, p.Y-d.start.Y
	d.moved = d.moved || math.Hypot(dx, dy)*b.zoom > 2
	if d.mode == "pan" {
		b.panX = float64(ev.X) - d.start.X*b.zoom
		b.panY = float64(ev.Y) - d.start.Y*b.zoom
		return true
	}
	if d.mode == "marquee" {
		return true
	}
	if d.mode == "move" || d.mode == "resize" || d.mode == "vertex" || d.mode == "insert" {
		b.scene = nativeBoardClone(d.before)
		if !d.moved {
			return true
		}
	}
	for i := range b.scene.Elements {
		e := &b.scene.Elements[i]
		switch d.mode {
		case "move":
			if b.selected[e.ID] {
				e.X = d.before.Elements[i].X + dx
				e.Y = d.before.Elements[i].Y + dy
			}
		case "resize":
			if e.ID != d.id {
				continue
			}
			nativeBoardResize(e, d.handle, dx, dy)
		case "vertex", "insert":
			if e.ID != d.id {
				continue
			}
			// Bake rotation before changing the path bounds, so untouched vertices
			// stay fixed even when the path's center changes.
			points := nativeBoardWorldPoints(*e)
			index := d.handle
			if d.mode == "insert" {
				mid := board.Point{X: (points[index].X + points[index+1].X) / 2, Y: (points[index].Y + points[index+1].Y) / 2}
				index++
				points = append(points, board.Point{})
				copy(points[index+1:], points[index:])
				points[index] = mid
			}
			points[index].X += dx
			points[index].Y += dy
			if index == 0 {
				e.StartBinding = ""
			}
			if index == len(points)-1 {
				e.EndBinding = ""
			}
			nativeBoardSetWorldPoints(e, points)
		case "draw":
			if e.ID != d.id {
				continue
			}
			if e.Kind == "pen" {
				q := board.Point{X: dx, Y: dy}
				last := e.Points[len(e.Points)-1]
				if math.Hypot(q.X-last.X, q.Y-last.Y)*b.zoom >= 1 {
					e.Points = append(e.Points, q)
				}
				e.W, e.H = dx, dy
			} else if e.Kind == "line" || e.Kind == "arrow" {
				e.W, e.H = dx, dy
				e.Points[1] = board.Point{X: dx, Y: dy}
			} else {
				e.X, e.Y = math.Min(d.start.X, p.X), math.Min(d.start.Y, p.Y)
				e.W, e.H = math.Abs(dx), math.Abs(dy)
			}
		}
	}
	if d.mode != "draw" {
		b.scene.NormalizeBindings()
	}
	return true
}

func (b *nativeBoardEditor) finishDrag(cancel bool) {
	d := b.drag
	if d == nil {
		return
	}
	b.drag = nil
	if cancel {
		b.scene = d.before
		b.panX, b.panY = d.panX, d.panY
		b.selected = d.selection
		return
	}
	switch d.mode {
	case "pan":
		return
	case "marquee":
		if d.moved {
			x, y := math.Min(d.start.X, d.last.X), math.Min(d.start.Y, d.last.Y)
			w, h := math.Abs(d.last.X-d.start.X), math.Abs(d.last.Y-d.start.Y)
			for _, e := range b.scene.Elements {
				r := board.Bounds(e)
				if r.X >= x && r.Y >= y && r.X+r.W <= x+w && r.Y+r.H <= y+h {
					b.selected[e.ID] = true
				}
			}
		}
		return
	case "draw":
		if !d.moved {
			b.scene = d.before
			b.selected = d.selection
			return
		}
		for i := range b.scene.Elements {
			e := &b.scene.Elements[i]
			if e.ID == d.id && e.Kind == "arrow" {
				e.EndBinding = b.bind(d.last)
			}
		}
	case "resize", "vertex", "insert":
		if !d.moved {
			b.scene = d.before
			return
		}
		if d.mode == "vertex" {
			for i := range b.scene.Elements {
				e := &b.scene.Elements[i]
				if e.ID != d.id || e.Kind != "arrow" {
					continue
				}
				points := nativeBoardWorldPoints(*e)
				if d.handle == 0 {
					e.StartBinding = b.bind(points[0])
				} else if d.handle == len(points)-1 {
					e.EndBinding = b.bind(points[len(points)-1])
				}
			}
		}
	case "move":
		if !d.moved {
			// Sub-threshold pointer jitter must not silently dirty the scene.
			b.scene = d.before
			for _, e := range b.scene.Elements {
				if e.ID == d.id && e.Kind == "text" && b.selected[e.ID] && len(b.selected) == 1 {
					b.startText(e.ID)
				}
			}
			return
		}
	}
	b.commit()
}

// Sample the swept eraser at less than its hit radius, so fast pointer events
// cannot skip thin strokes between their reported positions.
func (b *nativeBoardEditor) eraseBetween(from, to board.Point) {
	steps := int(math.Ceil(math.Hypot(to.X-from.X, to.Y-from.Y) * b.zoom / 4))
	steps = max(1, steps)
	kept := b.scene.Elements[:0]
	for _, e := range b.scene.Elements {
		erased := false
		for step := 0; step <= steps; step++ {
			t := float64(step) / float64(steps)
			p := board.Point{X: from.X + (to.X-from.X)*t, Y: from.Y + (to.Y-from.Y)*t}
			if board.Hit(e, p, 6/b.zoom) {
				erased = true
				break
			}
		}
		if erased {
			delete(b.selected, e.ID)
		} else {
			kept = append(kept, e)
		}
	}
	b.scene.Elements = kept
}

func (b *nativeBoardEditor) remove() {
	b.CommitText()
	kept := b.scene.Elements[:0]
	for _, e := range b.scene.Elements {
		if !b.selected[e.ID] {
			kept = append(kept, e)
		}
	}
	b.scene.Elements = kept
	b.selected = map[string]bool{}
	b.commit()
}

func (b *nativeBoardEditor) insertCopies(elements []board.Element) {
	b.CommitText()
	ids := map[string]string{}
	selected := map[string]bool{}
	for _, src := range elements {
		e := src
		e.Points = append([]board.Point(nil), src.Points...)
		e.ID = b.id()
		ids[src.ID] = e.ID
		selected[e.ID] = true
		e.X += 20
		e.Y += 20
		b.scene.Elements = append(b.scene.Elements, e)
	}
	for i := len(b.scene.Elements) - len(elements); i < len(b.scene.Elements); i++ {
		e := &b.scene.Elements[i]
		// Preserve internal links in a copied group; external links detach.
		e.StartBinding = ids[e.StartBinding]
		e.EndBinding = ids[e.EndBinding]
	}
	b.selected = selected
	b.commit()
}
func (b *nativeBoardEditor) selection() []board.Element {
	var elements []board.Element
	for _, e := range b.scene.Elements {
		if b.selected[e.ID] {
			elements = append(elements, e)
		}
	}
	return elements
}

const nativeBoardClipboard = "mory-board-v1:"

func (b *nativeBoardEditor) command(command string) bool {
	switch command {
	case "undo":
		b.Undo()
	case "redo":
		b.Redo()
	case "delete":
		b.remove()
	case "selectAll":
		for _, e := range b.scene.Elements {
			b.selected[e.ID] = true
		}
	case "duplicate":
		b.insertCopies(b.selection())
	case "copy", "cut":
		s := board.New()
		s.Elements = b.selection()
		if len(s.Elements) > 0 {
			if data, err := json.Marshal(s); err == nil {
				b.services.WriteClipboard(nativeBoardClipboard + string(data))
				if command == "cut" {
					b.remove()
				}
			}
		}
	case "paste":
		text := b.services.ReadClipboard()
		if strings.HasPrefix(text, nativeBoardClipboard) {
			if s, err := board.Parse([]byte(strings.TrimPrefix(text, nativeBoardClipboard))); err == nil {
				b.insertCopies(s.Elements)
			}
		}
	default:
		return false
	}
	return true
}

func (b *nativeBoardEditor) input(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		return b.begin(ev)
	case ui.InputPointerMove:
		return b.move(ev)
	case ui.InputPointerUp:
		if b.drag != nil {
			if !ev.Canceled {
				b.move(ev)
			}
			b.finishDrag(ev.Canceled)
			return true
		}
	case ui.InputScroll:
		if b.drag != nil {
			return true
		}
		if ev.Mods&(ui.Ctrl|ui.Super) != 0 {
			b.zoomAt(b.zoom*math.Exp(-float64(ev.DY)*0.01), float64(ev.X), float64(ev.Y))
		} else {
			b.panX -= float64(ev.DX)
			b.panY -= float64(ev.DY)
		}
		return true
	case ui.InputZoom:
		b.zoomAt(b.zoom*float64(ev.Scale), float64(ev.X), float64(ev.Y))
		return true
	case ui.InputCommand:
		return b.command(ev.Text)
	case ui.InputKeyDown:
		if ev.Key == ui.KeyEscape {
			b.finishDrag(true)
			b.selected = map[string]bool{}
			return true
		}
		if ev.Mods&(ui.Super|ui.Ctrl) != 0 {
			switch ev.Key {
			case ui.KeyZ:
				if ev.Mods&ui.Shift != 0 {
					b.Redo()
				} else {
					b.Undo()
				}
				return true
			case ui.KeyY:
				b.Redo()
				return true
			case ui.KeyA:
				return b.command("selectAll")
			case ui.KeyD:
				return b.command("duplicate")
			case ui.KeyC:
				return b.command("copy")
			case ui.KeyX:
				return b.command("cut")
			case ui.KeyV:
				return b.command("paste")
			}
		}
		if ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete {
			b.remove()
			return true
		}
	}
	return false
}

func (b *nativeBoardEditor) zoomAt(z, x, y float64) {
	if !nativeBoardFinite(z, x, y) {
		return
	}
	p := b.world(x, y)
	b.zoom = math.Max(0.25, math.Min(4, z))
	b.panX, b.panY = x-p.X*b.zoom, y-p.Y*b.zoom
}
func (b *nativeBoardEditor) fit() {
	if len(b.scene.Elements) == 0 {
		b.zoom, b.panX, b.panY = 1, 32, 32
		return
	}
	r := b.scene.Bounds()
	b.zoom = math.Max(.25, math.Min(4, math.Min(math.Max(1, float64(b.viewport.W)-64)/math.Max(1, r.W), math.Max(1, float64(b.viewport.H)-64)/math.Max(1, r.H))))
	b.panX = float64(b.viewport.W)/2 - (r.X+r.W/2)*b.zoom
	b.panY = float64(b.viewport.H)/2 - (r.Y+r.H/2)*b.zoom
}
func (b *nativeBoardEditor) property(fn func(*board.Element)) {
	b.CommitText()
	for i := range b.scene.Elements {
		if b.selected[b.scene.Elements[i].ID] {
			fn(&b.scene.Elements[i])
		}
	}
	b.commit()
}
func (b *nativeBoardEditor) layer(front bool) {
	b.CommitText()
	// Move the selection one layer, retaining the relative order of a group.
	elements := b.scene.Elements
	if front {
		for i := len(elements) - 2; i >= 0; i-- {
			if b.selected[elements[i].ID] && !b.selected[elements[i+1].ID] {
				elements[i], elements[i+1] = elements[i+1], elements[i]
			}
		}
	} else {
		for i := 1; i < len(elements); i++ {
			if b.selected[elements[i].ID] && !b.selected[elements[i-1].ID] {
				elements[i], elements[i-1] = elements[i-1], elements[i]
			}
		}
	}
	b.commit()
}

func (b *nativeBoardEditor) View(c *ui.Context, expanded bool, tr func(string) string, onDone func(), onExpand func()) {
	if tr == nil {
		tr = func(s string) string { return s }
	}
	b.services = c.Services()
	button := func(label string, disabled bool, fn func()) {
		caption := tr(label)
		symbols := map[string]string{"Undo": "↶", "Redo": "↷", "Duplicate": "⧉", "Delete": "×", "Send backward": "↓", "Bring forward": "↑", "Rotate 15°": "↻", "Zoom out": "−", "Zoom in": "+"}
		fontSize := float32(15)
		if symbol, ok := symbols[label]; ok {
			caption = symbol
			fontSize = 18
		}
		if ghostButton(c, caption).Label(tr(label)).Tooltip(tr(label)).Disabled(disabled).FontSize(fontSize).Height(36).MinWidth(34).Padding(6, 9).Clicked() {
			fn()
		}
	}
	surface := ui.Column(c.Key("native-board-editor")).FillWidth().Grow(1).MinHeight(0).Gap(10).
		Background(c.Theme().Background).TextColor(c.Theme().Text).Padding(12).Radius(14)
	surface.Children(func() {
		// A centered floating tool strip stays clear of the drawing surface.
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Row(c.Key("board-tools")).Wrap().Gap(3).Padding(5).Radius(12).Background(c.Theme().Background).
				Border(1, c.Theme().Border).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, .07)).Label(tr("Drawing tools")).Children(func() {
				ghostButton(c, "☰").Label(tr("Board menu")).Tooltip(tr("Board menu")).FontSize(18).Size(34, 34).Padding(0).PopoverMenuButton(func(m *ui.Menu) {
					if m.Item(tr("Reset canvas")).Chosen() {
						b.CommitText()
						b.scene.Elements = []board.Element{}
						b.selected = map[string]bool{}
						b.commit()
					}
					m.Submenu(tr("Canvas background"), func(m *ui.Menu) {
						for _, color := range []struct{ name, value string }{{"White", "#ffffff"}, {"Light gray", "#f3f4f6"}, {"Light blue", "#eff6ff"}, {"Light yellow", "#fffbeb"}, {"Light pink", "#fdf2f8"}} {
							if m.Item(tr(color.name)).Checked(b.scene.Background == color.value).Chosen() {
								b.CommitText()
								b.scene.Background = color.value
								b.commit()
							}
						}
					})
				})
				for _, tool := range []string{"select", "hand", "rectangle", "ellipse", "diamond", "line", "arrow", "pen", "eraser", "text"} {
					name := strings.ToUpper(tool[:1]) + tool[1:]
					toolButton := ghostButton(c.Key(tool), "").Label(tr(name)).Tooltip(tr(name)).Size(34, 34).Padding(0).AccessSelected(b.tool == tool)
					color := c.Theme().Text
					if b.tool == tool {
						toolButton.Background(c.Theme().Accent.Alpha(.10))
						color = c.Theme().Accent
					} else if toolButton.Hovered() {
						toolButton.Background(c.Theme().Surface)
					}
					toolButton.DrawOver(func(p *ui.Painter, r ui.Rect) { nativeBoardToolIcon(p, r, tool, color) })
					if toolButton.Clicked() {
						b.CommitText()
						b.tool = tool
					}
				}
				imageButton := ghostButton(c, "").Label(tr("Image")).Tooltip(tr("Image")).Size(34, 34).Padding(8).Disabled(b.ChooseImage == nil)
				imageButton.Children(func() { ui.Icon(c, iconImage()).Size(18, 18) })
				if imageButton.Clicked() {
					b.CommitText()
					b.ChooseImage()
				}
			})
		})
		canvas := ui.Box(c.Key("board-canvas")).FillWidth().Grow(1).MinHeight(100).Clip().Radius(10).Background(ui.Hex("#ffffff")).Border(1, c.Theme().Border).Focusable().Label(tr("Board canvas"))
		canvas.HandleInput(b.input).Draw(b.paint)
		canvas.Children(func() { b.textInputOverlay(c, canvas, tr) })
		if b.canvasFocus {
			canvas.Focus()
			b.canvasFocus = false
		}
		if len(b.selected) > 0 || (b.tool != "select" && b.tool != "hand") {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Row(c).Wrap().Gap(6).Padding(6, 10).Radius(10).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr("Stroke")).FontSize(15)
					for _, color := range []string{"#1f2937", "#dc2626", "#2563eb", "#16a34a"} {
						b.colorButton(c, tr("Stroke"), color, b.stroke == color, func() { b.stroke = color; b.property(func(e *board.Element) { e.Stroke = color }) })
					}
					ui.Text(c, tr("Fill")).FontSize(15)
					for _, color := range []string{"none", "#ffffff", "#dbeafe", "#fef3c7", "#dcfce7"} {
						b.colorButton(c, tr("Fill"), color, b.fill == color, func() { b.fill = color; b.property(func(e *board.Element) { e.Fill = color }) })
					}
					for _, w := range []float64{1, 2, 4, 8} {
						if ui.Button(c, fmt.Sprintf("%g", w)).Label(fmt.Sprintf("%s %g", tr("Stroke width"), w)).FontSize(15).Height(32).MinWidth(30).Padding(5, 8).Selected(b.width == w).Clicked() {
							b.width = w
							b.property(func(e *board.Element) { e.StrokeWidth = w })
						}
					}
				})
			})
		}
		ui.Row(c).FillWidth().Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
			button("Undo", !b.history.CanUndo() && !b.Busy(), b.Undo)
			button("Redo", !b.history.CanRedo(), b.Redo)
			if len(b.selected) > 0 {
				button("Duplicate", false, func() { b.insertCopies(b.selection()) })
				button("Delete", false, b.remove)
				button("Send backward", false, func() { b.layer(false) })
				button("Bring forward", false, func() { b.layer(true) })
				button("Rotate 15°", false, func() { b.property(func(e *board.Element) { e.Angle = math.Mod(e.Angle+math.Pi/12, 2*math.Pi) }) })
			}
			ui.Box(c).Grow(1)
			button("Zoom out", b.zoom <= .25, func() { b.zoomAt(b.zoom/1.25, float64(b.viewport.W)/2, float64(b.viewport.H)/2) })
			ui.Text(c, fmt.Sprintf("%.0f%%", b.zoom*100)).FontSize(15)
			button("Zoom in", b.zoom >= 4, func() { b.zoomAt(b.zoom*1.25, float64(b.viewport.W)/2, float64(b.viewport.H)/2) })
			button("Fit", false, b.fit)
			ui.Box(c).Grow(1)
			label := "Expand"
			if expanded {
				label = "Collapse"
			}
			button(label, onExpand == nil, func() { b.CommitText(); onExpand() })
			button("Done", onDone == nil, func() { b.CommitText(); onDone() })
		})
		if b.lastError != "" {
			ui.Text(c, tr("This change exceeds the drawing limits and was not applied.")).FontSize(15).TextColor(c.Theme().Danger)
		}
	})
}

// Tool glyphs use native paths and inherit the surrounding theme's foreground.
func nativeBoardToolIcon(p *ui.Painter, r ui.Rect, tool string, color ui.Color) {
	x, y := r.X+(r.W-18)/2, r.Y+(r.H-18)/2
	var path ui.Path
	switch tool {
	case "select":
		path.MoveTo(x+2, y+1).LineTo(x+14, y+10).LineTo(x+9, y+11).LineTo(x+7, y+16).Close()
	case "hand":
		path.MoveTo(x+4, y+11).LineTo(x+4, y+5).QuadTo(x+6, y+2, x+7, y+5).LineTo(x+7, y+2).QuadTo(x+9, y, x+10, y+3).LineTo(x+10, y+4).QuadTo(x+13, y+1, x+13, y+6).QuadTo(x+16, y+3, x+16, y+8).LineTo(x+16, y+12).QuadTo(x+13, y+19, x+7, y+16).LineTo(x+1, y+10).QuadTo(x+1, y+7, x+4, y+11)
	case "rectangle":
		path.MoveTo(x+1, y+3).LineTo(x+17, y+3).LineTo(x+17, y+15).LineTo(x+1, y+15).Close()
	case "ellipse":
		path.Circle(x+9, y+9, 7)
	case "diamond":
		path.MoveTo(x+9, y+1).LineTo(x+17, y+9).LineTo(x+9, y+17).LineTo(x+1, y+9).Close()
	case "line":
		path.MoveTo(x+2, y+16).LineTo(x+16, y+2)
	case "arrow":
		path.MoveTo(x+2, y+16).LineTo(x+16, y+2).LineTo(x+16, y+9).MoveTo(x+16, y+2).LineTo(x+9, y+2)
	case "pen":
		path.MoveTo(x+1, y+14).CubeTo(x+15, y-4, x+2, y+21, x+17, y+5)
	case "eraser":
		path.MoveTo(x+2, y+10).LineTo(x+10, y+2).LineTo(x+17, y+9).LineTo(x+9, y+17).LineTo(x+6, y+17).Close().MoveTo(x+6, y+6).LineTo(x+13, y+13)
	case "text":
		path.MoveTo(x+2, y+3).LineTo(x+16, y+3).MoveTo(x+9, y+3).LineTo(x+9, y+16).MoveTo(x+5, y+16).LineTo(x+13, y+16)
	}
	p.StrokePath(&path, 1.7, color)
}

func (b *nativeBoardEditor) colorButton(c *ui.Context, kind, color string, selected bool, fn func()) {
	label := ""
	if color == "none" {
		label = "×"
	}
	button := ui.Button(c.Key(kind+color), label).Label(kind+" "+color).Tooltip(kind+" "+color).FontSize(18).Size(28, 28).Padding(0).Selected(selected)
	if color != "none" {
		button.Background(ui.Hex(color))
	}
	if button.Clicked() {
		fn()
	}
}

func (b *nativeBoardEditor) bitmap(uri string) *ui.Bitmap {
	if bitmap, ok := b.images[uri]; ok {
		return bitmap
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/png;base64,"))
	if err != nil {
		b.images[uri] = nil
		return nil
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		b.images[uri] = nil
		return nil
	}
	b.images[uri] = bitmap
	return bitmap
}

func (b *nativeBoardEditor) paint(p *ui.Painter, r ui.Rect) {
	b.viewport = r
	if b.fitPending && r.W > 0 && r.H > 0 {
		b.fit()
		b.fitPending = false
		b.services.Invalidate()
	}
	p.Clip(r, 0, func() {
		p.Fill(r, nativeBoardColor(b.scene.Background, "#ffffff"), 0)
		step := 24 * b.zoom
		// A quiet dot grid provides alignment cues without competing with shapes.
		for x := math.Mod(b.panX, step); x < float64(r.W); x += step {
			for y := math.Mod(b.panY, step); y < float64(r.H); y += step {
				if x >= 0 && y >= 0 {
					p.Fill(ui.Rect{X: r.X + float32(x), Y: r.Y + float32(y), W: 1.5, H: 1.5}, ui.Hex("#e5e7eb"), .75)
				}
			}
		}
		for _, e := range b.scene.Elements {
			x, y := r.X+float32(b.panX+e.X*b.zoom), r.Y+float32(b.panY+e.Y*b.zoom)
			w, h := float32(e.W*b.zoom), float32(e.H*b.zoom)
			bounds := nativeBoardLocalBounds(e)
			cx, cy := r.X+float32(b.panX+(bounds.X+bounds.W/2)*b.zoom), r.Y+float32(b.panY+(bounds.Y+bounds.H/2)*b.zoom)
			p.Transform(ui.Rotation(float32(e.Angle*180/math.Pi)), cx, cy, func() { b.paintElement(p, e, x, y, w, h) })
			if b.selected[e.ID] {
				handles := nativeBoardHandles(e)
				if e.Kind != "line" && e.Kind != "arrow" {
					var outline ui.Path
					for i, h := range handles {
						x, y := r.X+float32(b.panX+h.point.X*b.zoom), r.Y+float32(b.panY+h.point.Y*b.zoom)
						if i == 0 {
							outline.MoveTo(x, y)
						} else {
							outline.LineTo(x, y)
						}
					}
					outline.Close()
					p.StrokePath(&outline, 1, ui.Hex("#2563eb"))
				}
				for _, h := range handles {
					size := float32(10)
					if h.mode == "insert" {
						size = 7
					}
					box := ui.Rect{X: r.X + float32(b.panX+h.point.X*b.zoom) - size/2, Y: r.Y + float32(b.panY+h.point.Y*b.zoom) - size/2, W: size, H: size}
					p.Fill(box, ui.Hex("#ffffff"), size/2)
					p.Stroke(box, ui.Hex("#2563eb"), size/2, 1.5)
				}
			}
		}
		if d := b.drag; d != nil && d.mode == "marquee" {
			box := ui.Rect{X: r.X + float32(b.panX+math.Min(d.start.X, d.last.X)*b.zoom), Y: r.Y + float32(b.panY+math.Min(d.start.Y, d.last.Y)*b.zoom), W: float32(math.Abs(d.last.X-d.start.X) * b.zoom), H: float32(math.Abs(d.last.Y-d.start.Y) * b.zoom)}
			p.Fill(box, ui.RGBA(37, 99, 235, .10), 0)
			p.Stroke(box, ui.Hex("#2563eb"), 0, 1)
		}
	})
}

type nativeBoardHandle struct {
	point board.Point
	mode  string
	index int
}

func nativeBoardRotate(p, center board.Point, angle float64) board.Point {
	s, c := math.Sincos(angle)
	x, y := p.X-center.X, p.Y-center.Y
	return board.Point{X: center.X + x*c - y*s, Y: center.Y + x*s + y*c}
}

func nativeBoardWorldPoints(e board.Element) []board.Point {
	points := e.Points
	if len(points) == 0 {
		points = []board.Point{{}, {X: e.W, Y: e.H}}
	}
	r := nativeBoardLocalBounds(e)
	center := board.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	world := make([]board.Point, len(points))
	for i, p := range points {
		world[i] = nativeBoardRotate(board.Point{X: e.X + p.X, Y: e.Y + p.Y}, center, e.Angle)
	}
	return world
}

func nativeBoardSetWorldPoints(e *board.Element, points []board.Point) {
	e.X, e.Y, e.Angle = points[0].X, points[0].Y, 0
	last := points[len(points)-1]
	e.W, e.H = last.X-e.X, last.Y-e.Y
	e.Points = make([]board.Point, len(points))
	for i, p := range points {
		e.Points[i] = board.Point{X: p.X - e.X, Y: p.Y - e.Y}
	}
}

// Drawing and hit testing share world-space handles; their screen size is zoom independent.
func nativeBoardHandles(e board.Element) []nativeBoardHandle {
	var handles []nativeBoardHandle
	if e.Kind == "line" || e.Kind == "arrow" {
		points := nativeBoardWorldPoints(e)
		for i, p := range points {
			handles = append(handles, nativeBoardHandle{p, "vertex", i})
		}
		for i := 0; i < len(points)-1; i++ {
			p, q := points[i], points[i+1]
			handles = append(handles, nativeBoardHandle{board.Point{X: (p.X + q.X) / 2, Y: (p.Y + q.Y) / 2}, "insert", i})
		}
		return handles
	}
	r := nativeBoardLocalBounds(e)
	center := board.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	for i, p := range []board.Point{{X: r.X, Y: r.Y}, {X: r.X + r.W, Y: r.Y}, {X: r.X + r.W, Y: r.Y + r.H}, {X: r.X, Y: r.Y + r.H}} {
		handles = append(handles, nativeBoardHandle{nativeBoardRotate(p, center, e.Angle), "resize", i})
	}
	return handles
}

func nativeBoardResize(e *board.Element, corner int, dx, dy float64) {
	old := *e
	r := nativeBoardLocalBounds(old)
	center := board.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	s, c := math.Sincos(old.Angle)
	lx, ly := dx*c+dy*s, -dx*s+dy*c
	left, top := corner == 0 || corner == 3, corner < 2
	if left {
		lx = -lx
	}
	if top {
		ly = -ly
	}
	w, h := math.Max(8, r.W+lx), math.Max(8, r.H+ly)
	sx, sy := 1.0, 1.0
	if r.W > 0 {
		sx = w / r.W
	}
	if r.H > 0 {
		sy = h / r.H
	}
	cx, cy := (w-r.W)/2, (h-r.H)/2
	if left {
		cx = -cx
	}
	if top {
		cy = -cy
	}
	// Move the rotation center along the rotated axes to keep the opposite
	// corner fixed in world space, including negative dimensions and pen paths.
	newCenter := board.Point{X: center.X + cx*c - cy*s, Y: center.Y + cx*s + cy*c}
	e.X, e.Y = newCenter.X+(old.X-center.X)*sx, newCenter.Y+(old.Y-center.Y)*sy
	e.W, e.H = old.W*sx, old.H*sy
	for i, p := range old.Points {
		e.Points[i] = board.Point{X: p.X * sx, Y: p.Y * sy}
	}
}

func nativeBoardLocalBounds(e board.Element) board.Rect {
	e.Angle = 0
	// Arrowheads contribute to selection bounds, but not the rotation pivot.
	if e.Kind == "arrow" {
		e.Kind = "line"
	}
	return board.Bounds(e)
}

func nativeBoardColor(value, fallback string) ui.Color {
	value = strings.ToLower(value)
	if value == "" {
		value = fallback
	}
	if value == "none" || value == "transparent" {
		return ui.Color{}
	}
	names := map[string]string{"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#008000", "blue": "#0000ff", "yellow": "#ffff00", "orange": "#ffa500", "purple": "#800080", "pink": "#ffc0cb", "gray": "#808080", "grey": "#808080", "silver": "#c0c0c0", "maroon": "#800000", "olive": "#808000", "lime": "#00ff00", "aqua": "#00ffff", "teal": "#008080", "navy": "#000080", "fuchsia": "#ff00ff", "cyan": "#00ffff", "magenta": "#ff00ff", "brown": "#a52a2a"}
	if hex, ok := names[value]; ok {
		value = hex
	}
	return ui.Hex(value)
}

func (b *nativeBoardEditor) paintElement(p *ui.Painter, e board.Element, x, y, w, h float32) {
	stroke := nativeBoardColor(e.Stroke, "#202124")
	width := float32(e.StrokeWidth * b.zoom)
	if e.Kind != "line" && e.Kind != "arrow" && e.Kind != "pen" {
		if w < 0 {
			x += w
			w = -w
		}
		if h < 0 {
			y += h
			h = -h
		}
	}
	var path ui.Path
	switch e.Kind {
	case "image":
		if img := b.bitmap(e.Image); img != nil {
			p.Image(img, ui.Rect{X: x, Y: y, W: w, H: h}, ui.FillBox)
		}
		return
	case "text":
		text := e.Text
		if e.ID == b.textID {
			text = b.text
		}
		p.Text(x, y, text, float32(20*b.zoom), stroke)
		return
	case "ellipse":
		const k = float32(.5522847498)
		rx, ry := w/2, h/2
		cx, cy := x+rx, y+ry
		path.MoveTo(cx+rx, cy).CubeTo(cx+rx, cy+k*ry, cx+k*rx, cy+ry, cx, cy+ry).CubeTo(cx-k*rx, cy+ry, cx-rx, cy+k*ry, cx-rx, cy).CubeTo(cx-rx, cy-k*ry, cx-k*rx, cy-ry, cx, cy-ry).CubeTo(cx+k*rx, cy-ry, cx+rx, cy-k*ry, cx+rx, cy).Close()
	case "diamond":
		path.MoveTo(x+w/2, y).LineTo(x+w, y+h/2).LineTo(x+w/2, y+h).LineTo(x, y+h/2).Close()
	case "line", "arrow", "pen":
		points := e.Points
		if len(points) == 0 {
			points = []board.Point{{}, {X: e.W, Y: e.H}}
		}
		if len(points) == 1 {
			path.Circle(x+float32(points[0].X*b.zoom), y+float32(points[0].Y*b.zoom), width/2)
			p.FillPath(&path, stroke)
			return
		}
		for i, q := range points {
			px, py := x+float32(q.X*b.zoom), y+float32(q.Y*b.zoom)
			if i == 0 {
				path.MoveTo(px, py)
			} else {
				path.LineTo(px, py)
			}
		}
		p.StrokePath(&path, width, stroke)
		if e.Kind == "arrow" {
			z := points[len(points)-1]
			for i := len(points) - 2; i >= 0; i-- {
				dx, dy := z.X-points[i].X, z.Y-points[i].Y
				length := math.Hypot(dx, dy)
				if length == 0 {
					continue
				}
				size := math.Max(10, e.StrokeWidth*4) * b.zoom
				vx, vy := float32(dx/length*size), float32(dy/length*size)
				ex, ey := x+float32(z.X*b.zoom), y+float32(z.Y*b.zoom)
				var tip ui.Path
				tip.MoveTo(ex-vx+vy/2, ey-vy-vx/2).LineTo(ex, ey).LineTo(ex-vx-vy/2, ey-vy+vx/2)
				p.StrokePath(&tip, width, stroke)
				break
			}
		}
		return
	default:
		path.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close()
	}
	if e.Fill != "" && e.Fill != "none" && e.Fill != "transparent" {
		p.FillPath(&path, nativeBoardColor(e.Fill, "none"))
	}
	p.StrokePath(&path, width, stroke)
}
