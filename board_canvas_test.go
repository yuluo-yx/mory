package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/board"
)

func nativeBoardTestEditor(t *testing.T, scene board.Scene, width int) (*nativeBoardEditor, *ui.Tester) {
	t.Helper()
	b := newNativeBoardEditor(scene)
	// Geometry interaction tests use a fixed transform; initial fitting is tested separately.
	b.fitPending = false
	tt := ui.NewTester(func(c *ui.Context) { b.View(c, false, nil, func() { b.CommitText() }, func() {}) }, width, 700)
	return b, tt
}
func nativeBoardClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}
func nativeBoardCanvas(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := tt.Find("Board canvas")
	if !ok || r.W < 50 || r.H < 50 {
		t.Fatalf("invalid canvas: %+v", r)
	}
	return r
}
func nativeBoardDragAt(tt *ui.Tester, r ui.Rect, x, y, x2, y2 float32) {
	tt.Press(r.X+x, r.Y+y)
	tt.Move(r.X+(x+x2)/2, r.Y+(y+y2)/2)
	tt.Move(r.X+x2, r.Y+y2)
	tt.Release(r.X+x2, r.Y+y2)
}
func nativeBoardFixture(kind string) board.Scene {
	s := board.New()
	s.Elements = []board.Element{{ID: "first", Kind: kind, X: 50, Y: 50, W: 100, H: 80, Stroke: "#1f2937", Fill: "#dbeafe", StrokeWidth: 2}}
	return s
}

func TestNativeBoardPointerHistoryAndCancellation(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, board.New(), 600)
	nativeBoardClick(t, tt, "Rectangle")
	r := nativeBoardCanvas(t, tt)
	tt.Press(r.X+70, r.Y+70)
	tt.Move(r.X+110, r.Y+100)
	if !b.Busy() || b.Revision() != 0 {
		t.Fatal("intermediate pointer move committed")
	}
	tt.Move(r.X+180, r.Y+150)
	tt.Release(r.X+180, r.Y+150)
	if b.Busy() || b.Revision() != 1 || len(b.Scene().Elements) != 1 {
		t.Fatal("gesture was not committed once")
	}
	saved := b.Scene()
	tt.Press(r.X+220, r.Y+80)
	tt.Move(r.X+280, r.Y+140)
	tt.CancelPress()
	if !reflect.DeepEqual(saved, b.Scene()) || b.Revision() != 1 {
		t.Fatal("cancel must restore the pre-drag scene")
	}
	tt.Command("undo")
	if len(b.Scene().Elements) != 0 {
		t.Fatal("native undo did not remove the whole gesture")
	}
	tt.Command("redo")
	if !reflect.DeepEqual(saved, b.Scene()) {
		t.Fatal("native redo did not restore the gesture")
	}
	b.tool = "ellipse"
	tt.Frame()
	nativeBoardDragAt(tt, r, 240, 90, 300, 150)
	if b.scene.Elements[1].Kind != "ellipse" {
		t.Fatal("ellipse was not created")
	}
	b.Undo()
	b.tool = "diamond"
	nativeBoardDragAt(tt, r, 240, 90, 300, 150)
	if b.history.CanRedo() {
		t.Fatal("new gesture retained a stale redo branch")
	}
}

func TestNativeBoardSelectionMoveResizeDuplicateDelete(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, nativeBoardFixture("rectangle"), 600)
	r := nativeBoardCanvas(t, tt)
	nativeBoardDragAt(tt, r, 100, 100, 130, 120)
	e := b.scene.Elements[0]
	if e.X != 80 || e.Y != 70 || b.Revision() != 1 {
		t.Fatalf("move: %+v", e)
	}
	nativeBoardDragAt(tt, r, 212, 182, 242, 202)
	if b.scene.Elements[0].W != 130 || b.scene.Elements[0].H != 100 {
		t.Fatalf("resize: %+v", b.scene.Elements[0])
	}
	tt.Key(ui.Cmd, ui.KeyD)
	if len(b.scene.Elements) != 2 || b.scene.Elements[1].ID == e.ID {
		t.Fatal("duplicate failed")
	}
	tt.Command("selectAll")
	if len(b.selected) != 2 {
		t.Fatal("select all failed")
	}
	tt.Key(0, ui.KeyDelete)
	if len(b.scene.Elements) != 0 {
		t.Fatal("delete failed")
	}
	b.Undo()
	if len(b.scene.Elements) != 2 {
		t.Fatal("delete undo failed")
	}
	// Shift toggles an existing selection without replacing the other one.
	tt.ClickAt(r.X+115, r.Y+115)
	tt.ClickAtWith(ui.Shift, r.X+115, r.Y+115)
	if len(b.selected) != 0 {
		t.Fatal("shift deselection failed")
	}
	nativeBoardDragAt(tt, r, 60, 60, 330, 300)
	if len(b.selected) != 2 {
		t.Fatal("marquee did not select both objects")
	}
}

func TestNativeBoardTextUsesNativeIMEAndLocalUndo(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, board.New(), 600)
	nativeBoardClick(t, tt, "Text")
	r := nativeBoardCanvas(t, tt)
	tt.ClickAt(r.X+80, r.Y+70)
	if active, noIME := tt.TextInputActive(); !active || noIME {
		t.Fatal("native IME is not active")
	}
	tt.Compose("中文", 2)
	if b.Revision() != 0 || !b.Busy() {
		t.Fatal("composition must remain an editing transaction")
	}
	tt.Compose("", 0)
	tt.Type("中文")
	tt.Key(ui.Cmd, ui.KeyD)
	if len(b.scene.Elements) != 1 {
		t.Fatal("canvas stole a native text shortcut")
	}
	tt.Type(" title")
	tt.Command("selectAll")
	tt.Type("中文画板")
	nativeBoardClick(t, tt, "Apply text")
	if b.Busy() || b.scene.Elements[0].Text != "中文画板" || b.Revision() != 1 {
		t.Fatalf("native text commit: %+v", b.scene)
	}
	b.Undo()
	if len(b.scene.Elements) != 0 {
		t.Fatal("text edit was not one transaction")
	}
	b.Redo()
	b.tool = "select"
	tt.Frame()
	r = nativeBoardCanvas(t, tt)
	tt.ClickAt(r.X+90, r.Y+80)
	if !b.Busy() {
		t.Fatal("selecting text did not open the native input")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	b.CommitText()
	tt.Frame()
	if len(b.scene.Elements) != 0 {
		t.Fatal("empty text should be removed")
	}
}

func TestNativeBoardPanZoomAndSmallToolbar(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, nativeBoardFixture("rectangle"), 600)
	canvas := nativeBoardCanvas(t, tt)
	tt.ClickAt(canvas.X+100, canvas.Y+100)
	for _, label := range []string{"Rectangle", "Rotate 15°", "Fit", "Done", "Expand", "Stroke width 8"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 601 {
			t.Fatalf("toolbar item unavailable at 600px: %s %+v", label, r)
		}
	}
	r := nativeBoardCanvas(t, tt)
	old := b.Scene()
	tt.Scroll(r.X+100, r.Y+100, 15, 25)
	if b.panX != 17 || b.panY != 7 {
		t.Fatalf("wheel did not pan: %g %g", b.panX, b.panY)
	}
	tt.PressButton(2, r.X+100, r.Y+100)
	tt.Move(r.X+150, r.Y+130)
	tt.ReleaseButton(2, r.X+150, r.Y+130)
	if b.panX != 67 || b.panY != 37 {
		t.Fatal("middle-button pan failed")
	}
	nativeBoardClick(t, tt, "Hand")
	nativeBoardDragAt(tt, r, 100, 100, 120, 115)
	if b.panX != 87 || b.panY != 52 {
		t.Fatal("hand pan failed")
	}
	p := b.world(100, 100)
	b.zoomAt(99, 100, 100)
	if b.zoom != 4 || b.world(100, 100) != p {
		t.Fatal("zoom anchor/clamp failed")
	}
	b.zoomAt(.01, 100, 100)
	if b.zoom != .25 {
		t.Fatal("minimum zoom failed")
	}
	b.zoomAt(math.NaN(), 0, 0)
	if b.zoom != .25 {
		t.Fatal("invalid zoom accepted")
	}
	b.fit()
	if b.Revision() != 0 || !reflect.DeepEqual(old, b.Scene()) {
		t.Fatal("view changes dirtied the document")
	}
}

func TestNativeBoardClipboardPropertiesLayersAndRotation(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, nativeBoardFixture("rectangle"), 600)
	r := nativeBoardCanvas(t, tt)
	tt.ClickAt(r.X+100, r.Y+100)
	nativeBoardClick(t, tt, "Rotate 15°")
	if math.Abs(b.scene.Elements[0].Angle-math.Pi/12) > 1e-8 {
		t.Fatal("rotation was cosmetic")
	}
	nativeBoardClick(t, tt, "Stroke #dc2626")
	nativeBoardClick(t, tt, "Fill #fef3c7")
	nativeBoardClick(t, tt, "Stroke width 4")
	e := b.scene.Elements[0]
	if e.Stroke != "#dc2626" || e.Fill != "#fef3c7" || e.StrokeWidth != 4 {
		t.Fatal("properties did not update selection")
	}
	tt.ClickAt(r.X+110, r.Y+110)
	tt.Command("copy")
	if !strings.HasPrefix(tt.Clipboard(), nativeBoardClipboard) {
		t.Fatal("native copy did not publish board data")
	}
	tt.Command("paste")
	if len(b.scene.Elements) != 2 {
		t.Fatal("native paste failed")
	}
	id := b.scene.Elements[1].ID
	b.layer(false)
	if b.scene.Elements[0].ID != id {
		t.Fatal("send back failed")
	}
	b.layer(true)
	if b.scene.Elements[1].ID != id {
		t.Fatal("bring front failed")
	}
	tt.Command("cut")
	if len(b.scene.Elements) != 1 {
		t.Fatal("cut failed")
	}
	tt.SetClipboard("unrelated text")
	tt.Command("paste")
	tt.SetClipboard(nativeBoardClipboard + "{}")
	tt.Command("paste")
	if len(b.scene.Elements) != 1 {
		t.Fatal("invalid clipboard changed scene")
	}
}

func TestNativeBoardArrowBindingsAndPen(t *testing.T) {
	s := nativeBoardFixture("rectangle")
	second := s.Elements[0]
	second.ID = "second"
	second.X = 300
	s.Elements = append(s.Elements, second)
	b, tt := nativeBoardTestEditor(t, s, 800)
	nativeBoardClick(t, tt, "Arrow")
	r := nativeBoardCanvas(t, tt)
	nativeBoardDragAt(tt, r, 130, 120, 380, 120)
	a := b.scene.Elements[2]
	if a.StartBinding != "first" || a.EndBinding != "second" {
		t.Fatalf("missing bindings: %+v", a)
	}
	before := a.Points[len(a.Points)-1]
	b.selected = map[string]bool{"second": true}
	b.property(func(e *board.Element) { e.X += 70 })
	a = b.scene.Elements[2]
	if a.Points[len(a.Points)-1] == before {
		t.Fatal("moving a bound shape did not update arrow")
	}
	b.selected = map[string]bool{"first": true, "second": true, a.ID: true}
	b.insertCopies(b.selection())
	copyArrow := b.scene.Elements[5]
	if copyArrow.StartBinding != "native-2" || copyArrow.EndBinding != "native-3" {
		t.Fatalf("copied links not remapped: %+v", copyArrow)
	}
	nativeBoardClick(t, tt, "Pen")
	nativeBoardDragAt(tt, r, 100, 240, 240, 300)
	pen := b.scene.Elements[len(b.scene.Elements)-1]
	if pen.Kind != "pen" || len(pen.Points) < 3 {
		t.Fatal("pen lost intermediate pointer points")
	}
	copyScene := b.Scene()
	copyScene.Elements[len(copyScene.Elements)-1].Points[0].X = 999
	if b.scene.Elements[len(b.scene.Elements)-1].Points[0].X == 999 {
		t.Fatal("Scene exposed mutable point storage")
	}
	b.tool = "line"
	nativeBoardDragAt(tt, r, 280, 280, 320, 320)
	if b.scene.Elements[len(b.scene.Elements)-1].Kind != "line" {
		t.Fatal("line tool failed")
	}
	if err := board.Validate(b.Scene()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBoardSaveFinishesDragAndCanceledPan(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, board.New(), 600)
	b.tool = "rectangle"
	tt.Frame()
	r := nativeBoardCanvas(t, tt)
	tt.Press(r.X+60, r.Y+60)
	tt.Move(r.X+140, r.Y+130)
	b.CommitText()
	if b.Busy() || b.Revision() != 1 {
		t.Fatal("save failed to finish pending gesture")
	}
	tt.Release(r.X+140, r.Y+130)
	if b.Revision() != 1 {
		t.Fatal("release committed twice after save")
	}
	b.tool = "hand"
	tt.Frame()
	x, y := b.panX, b.panY
	tt.Press(r.X+60, r.Y+60)
	tt.Move(r.X+130, r.Y+160)
	tt.CancelPress()
	if b.panX != x || b.panY != y || b.Busy() {
		t.Fatal("canceled pan was not restored")
	}
	b.tool = "rectangle"
	tt.ClickAt(r.X+200, r.Y+200)
	if len(b.scene.Elements) != 1 {
		t.Fatal("click created a zero-size shape")
	}
}

func TestNativeBoardImageCachingAndValidation(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, board.New(), 600)
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes())
	b.AddImage("https://example.invalid/image.png", 20, 20)
	b.AddImage("data:image/png;base64,invalid", 20, 20)
	b.AddImage(uri, math.NaN(), 20)
	if b.Revision() != 0 {
		t.Fatal("invalid image changed scene")
	}
	b.AddImage(uri, 200, 100)
	tt.Frame()
	if len(b.scene.Elements) != 1 || b.scene.Elements[0].Kind != "image" || b.Revision() != 1 {
		t.Fatal("image insertion failed")
	}
	bitmap := b.bitmap(uri)
	tt.Frame()
	if b.bitmap(uri) != bitmap {
		t.Fatal("image decoded on every frame")
	}
	b.selected = map[string]bool{b.scene.Elements[0].ID: true}
	b.property(func(e *board.Element) { e.Angle = .4 })
	tt.Frame()
	if err := board.Validate(b.Scene()); err != nil {
		t.Fatal(err)
	}
	b.Undo()
	b.Redo()
}

func TestNativeBoardInitialFitAndImportedColors(t *testing.T) {
	s := nativeBoardFixture("rectangle")
	s.Elements[0].X = 10000
	s.Elements[0].Y = -20000
	s.Elements[0].Stroke = "red"
	s.Elements[0].Fill = "white"
	b := newNativeBoardEditor(s)
	tt := ui.NewTester(func(c *ui.Context) { b.View(c, false, nil, nil, nil) }, 600, 500)
	r := nativeBoardCanvas(t, tt)
	bounds := b.scene.Bounds()
	x := b.panX + (bounds.X+bounds.W/2)*b.zoom
	y := b.panY + (bounds.Y+bounds.H/2)*b.zoom
	if math.Abs(x-float64(r.W)/2) > 1 || math.Abs(y-float64(r.H)/2) > 1 || b.Revision() != 0 {
		t.Fatal("initial fit did not center distant content")
	}
	if nativeBoardColor("none", "#fff").A != 0 || nativeBoardColor("", "#fff") != ui.Hex("#fff") {
		t.Fatal("imported paints differ")
	}
}

func TestNativeBoardDeleteBindingRollbackAndJitter(t *testing.T) {
	s := nativeBoardFixture("rectangle")
	s.Elements = append(s.Elements, board.Element{ID: "arrow", Kind: "arrow", X: 150, Y: 90, W: 100, Stroke: "blue", StartBinding: "first"})
	s.NormalizeBindings()
	b, tt := nativeBoardTestEditor(t, s, 600)
	b.selected = map[string]bool{"first": true}
	b.remove()
	if len(b.scene.Elements) != 1 || b.scene.Elements[0].StartBinding != "" {
		t.Fatal("deleting target did not detach arrow")
	}
	if err := board.Validate(b.Scene()); err != nil {
		t.Fatal(err)
	}
	b.Undo()
	r := nativeBoardCanvas(t, tt)
	before := b.Scene()
	revision := b.Revision()
	nativeBoardDragAt(tt, r, 100, 100, 101, 100)
	if !reflect.DeepEqual(before, b.Scene()) || b.Revision() != revision {
		t.Fatal("pointer jitter dirtied scene")
	}
	b.selected = map[string]bool{"first": true}
	b.property(func(e *board.Element) { e.X = math.NaN() })
	if !reflect.DeepEqual(before, b.Scene()) || b.Revision() != revision {
		t.Fatal("invalid mutation was not rolled back")
	}
}
