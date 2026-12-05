package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/board"
)

func nativeBoardHandleEvent(b *nativeBoardEditor, p board.Point) ui.InputEvent {
	return ui.InputEvent{X: float32(b.panX + p.X*b.zoom), Y: float32(b.panY + p.Y*b.zoom)}
}

func nativeBoardAssertPoint(t *testing.T, got, want board.Point) {
	t.Helper()
	if math.Hypot(got.X-want.X, got.Y-want.Y) > .001 {
		t.Fatalf("point = %+v, want %+v", got, want)
	}
}

func TestNativeBoardCornerHandlesAnchorRotatedGeometry(t *testing.T) {
	for _, angle := range []float64{0, math.Pi / 2, .63} {
		for corner := range 4 {
			for _, reversed := range []bool{false, true} {
				t.Run(fmt.Sprintf("angle%.2f/corner%d/reversed%v", angle, corner, reversed), func(t *testing.T) {
					s := nativeBoardFixture("rectangle")
					s.Elements[0].Angle = angle
					if reversed {
						s.Elements[0].X += s.Elements[0].W
						s.Elements[0].Y += s.Elements[0].H
						s.Elements[0].W *= -1
						s.Elements[0].H *= -1
					}
					b := newNativeBoardEditor(s)
					b.zoom = 1.75
					b.selected["first"] = true
					handles := nativeBoardHandles(s.Elements[0])
					start := handles[corner].point
					dx, dy := 30.0, 20.0
					if corner == 0 || corner == 3 {
						dx = -dx
					}
					if corner < 2 {
						dy = -dy
					}
					delta := nativeBoardRotate(board.Point{X: dx, Y: dy}, board.Point{}, angle)
					end := board.Point{X: start.X + delta.X, Y: start.Y + delta.Y}
					b.begin(nativeBoardHandleEvent(b, start))
					if b.drag.mode != "resize" || b.drag.handle != corner {
						t.Fatalf("wrong handle: %+v", b.drag)
					}
					b.move(nativeBoardHandleEvent(b, end))
					got := nativeBoardHandles(b.scene.Elements[0])
					nativeBoardAssertPoint(t, got[corner].point, end)
					nativeBoardAssertPoint(t, got[(corner+2)%4].point, handles[(corner+2)%4].point)
					if b.Revision() != 0 {
						t.Fatal("resize committed before release")
					}
					b.finishDrag(true)
					if !reflect.DeepEqual(b.Scene(), s) || !b.selected["first"] {
						t.Fatal("cancel did not restore geometry and selection")
					}
					b.begin(nativeBoardHandleEvent(b, start))
					b.move(nativeBoardHandleEvent(b, end))
					b.finishDrag(false)
					resized := b.Scene()
					if b.Revision() != 1 || math.Abs(math.Abs(resized.Elements[0].W)-130) > .001 || math.Abs(math.Abs(resized.Elements[0].H)-100) > .001 {
						t.Fatalf("resize result: %+v", resized)
					}
					b.Undo()
					if !reflect.DeepEqual(b.Scene(), s) {
						t.Fatal("undo lost original geometry")
					}
					b.Redo()
					if !reflect.DeepEqual(b.Scene(), resized) {
						t.Fatal("redo lost resized geometry")
					}
				})
			}
		}
	}
}

func TestNativeBoardPathVerticesAndSegmentInsertion(t *testing.T) {
	for _, kind := range []string{"line", "arrow"} {
		for _, angle := range []float64{0, .7} {
			t.Run(fmt.Sprintf("%s/%.1f", kind, angle), func(t *testing.T) {
				s := board.New()
				s.Elements = []board.Element{{ID: "path", Kind: kind, X: 300, Y: 200, W: -220, H: -100, Angle: angle, Stroke: "blue", StrokeWidth: 2}}
				for endpoint := range 2 {
					b := newNativeBoardEditor(s)
					b.zoom = .5
					b.selected["path"] = true
					points := nativeBoardWorldPoints(s.Elements[0])
					start := points[endpoint]
					end := board.Point{X: start.X + 32, Y: start.Y - 48}
					b.begin(nativeBoardHandleEvent(b, start))
					b.move(nativeBoardHandleEvent(b, end))
					b.finishDrag(false)
					got := nativeBoardWorldPoints(b.scene.Elements[0])
					nativeBoardAssertPoint(t, got[endpoint], end)
					nativeBoardAssertPoint(t, got[1-endpoint], points[1-endpoint])
					b.Undo()
					if !reflect.DeepEqual(b.Scene(), s) {
						t.Fatal("endpoint undo lost reverse path or rotation")
					}
				}
				b := newNativeBoardEditor(s)
				b.selected["path"] = true
				points := nativeBoardWorldPoints(s.Elements[0])
				mid := nativeBoardHandles(s.Elements[0])[2].point
				end := board.Point{X: mid.X, Y: mid.Y + 60}
				b.begin(nativeBoardHandleEvent(b, mid))
				if b.drag.mode != "insert" {
					t.Fatal("midpoint did not start node insertion")
				}
				b.move(nativeBoardHandleEvent(b, end))
				b.finishDrag(false)
				got := nativeBoardWorldPoints(b.scene.Elements[0])
				if len(got) != 3 {
					t.Fatalf("expected three vertices, got %d", len(got))
				}
				nativeBoardAssertPoint(t, got[0], points[0])
				nativeBoardAssertPoint(t, got[1], end)
				nativeBoardAssertPoint(t, got[2], points[1])
				inserted := b.Scene()
				b.begin(nativeBoardHandleEvent(b, end))
				b.move(nativeBoardHandleEvent(b, board.Point{X: end.X + 40, Y: end.Y + 20}))
				b.finishDrag(true)
				if !reflect.DeepEqual(inserted, b.Scene()) {
					t.Fatal("canceled vertex drag changed path")
				}
				b.begin(nativeBoardHandleEvent(b, end))
				moved := board.Point{X: end.X + 40, Y: end.Y + 20}
				b.move(nativeBoardHandleEvent(b, moved))
				b.finishDrag(false)
				nativeBoardAssertPoint(t, nativeBoardWorldPoints(b.scene.Elements[0])[1], moved)
				b.Undo()
				if !reflect.DeepEqual(inserted, b.Scene()) {
					t.Fatal("vertex undo changed other points")
				}
				b.Undo()
				if !reflect.DeepEqual(s, b.Scene()) {
					t.Fatal("insertion undo did not remove vertex")
				}
			})
		}
	}
}

func TestNativeBoardArrowEndpointDetachRebindAndCancel(t *testing.T) {
	for endpoint := range 2 {
		t.Run(fmt.Sprintf("endpoint%d", endpoint), func(t *testing.T) {
			s := nativeBoardFixture("rectangle")
			s.Elements = append(s.Elements,
				board.Element{ID: "second", Kind: "ellipse", X: 300, Y: 50, W: 100, H: 80},
				board.Element{ID: "third", Kind: "diamond", X: 190, Y: 300, W: 100, H: 80, Angle: .4},
				board.Element{ID: "arrow", Kind: "arrow", X: 100, Y: 90, W: 250, Stroke: "blue", StartBinding: "first", EndBinding: "second"})
			s.NormalizeBindings()
			b := newNativeBoardEditor(s)
			b.selected["arrow"] = true
			start := nativeBoardWorldPoints(s.Elements[3])[endpoint]
			free := board.Point{X: 230, Y: 220}
			b.begin(nativeBoardHandleEvent(b, start))
			b.move(nativeBoardHandleEvent(b, free))
			b.scene.NormalizeBindings()
			nativeBoardAssertPoint(t, nativeBoardWorldPoints(b.scene.Elements[3])[endpoint], free)
			b.finishDrag(true)
			if !reflect.DeepEqual(s, b.Scene()) {
				t.Fatal("cancel did not restore binding")
			}
			b.begin(nativeBoardHandleEvent(b, start))
			b.move(nativeBoardHandleEvent(b, free))
			b.finishDrag(false)
			a := b.scene.Elements[3]
			if endpoint == 0 && (a.StartBinding != "" || a.EndBinding != "second") || endpoint == 1 && (a.EndBinding != "" || a.StartBinding != "first") {
				t.Fatalf("wrong endpoint detached: %+v", a)
			}
			nativeBoardAssertPoint(t, nativeBoardWorldPoints(a)[endpoint], free)
			detached := b.Scene()
			b.begin(nativeBoardHandleEvent(b, free))
			b.move(nativeBoardHandleEvent(b, board.Point{X: 240, Y: 340}))
			b.finishDrag(false)
			a = b.scene.Elements[3]
			if endpoint == 0 && a.StartBinding != "third" || endpoint == 1 && a.EndBinding != "third" {
				t.Fatalf("endpoint did not rebind: %+v", a)
			}
			bound := nativeBoardWorldPoints(a)[endpoint]
			if !board.Hit(b.scene.Elements[2], bound, .001) {
				t.Fatal("binding missed rotated target")
			}
			b.Undo()
			if !reflect.DeepEqual(detached, b.Scene()) {
				t.Fatal("rebind undo failed")
			}
			b.Undo()
			if !reflect.DeepEqual(s, b.Scene()) {
				t.Fatal("detach undo failed")
			}
		})
	}
}

func TestNativeBoardBoundArrowBendKeepsBindingsAndJitterIsNoop(t *testing.T) {
	s := nativeBoardFixture("rectangle")
	s.Elements = append(s.Elements,
		board.Element{ID: "second", Kind: "rectangle", X: 350, Y: 50, W: 100, H: 80},
		board.Element{ID: "arrow", Kind: "arrow", X: 150, Y: 90, W: 200, Stroke: "blue", StartBinding: "first", EndBinding: "second"})
	s.NormalizeBindings()
	b := newNativeBoardEditor(s)
	b.selected["arrow"] = true
	mid := nativeBoardHandles(s.Elements[2])[2].point
	b.begin(nativeBoardHandleEvent(b, mid))
	b.move(nativeBoardHandleEvent(b, board.Point{X: mid.X + 1, Y: mid.Y}))
	b.finishDrag(false)
	if !reflect.DeepEqual(s, b.Scene()) || b.Revision() != 0 {
		t.Fatal("midpoint click or jitter inserted a vertex")
	}
	b.begin(nativeBoardHandleEvent(b, mid))
	bend := board.Point{X: mid.X, Y: mid.Y + 120}
	b.move(nativeBoardHandleEvent(b, bend))
	b.finishDrag(false)
	a := b.scene.Elements[2]
	if a.StartBinding != "first" || a.EndBinding != "second" || len(a.Points) != 3 {
		t.Fatalf("bend lost endpoint bindings: %+v", a)
	}
	nativeBoardAssertPoint(t, nativeBoardWorldPoints(a)[1], bend)
	b.scene.NormalizeBindings()
	nativeBoardAssertPoint(t, nativeBoardWorldPoints(b.scene.Elements[2])[1], bend)
	if err := board.Validate(b.Scene()); err != nil {
		t.Fatal(err)
	}
	b.Undo()
	if !reflect.DeepEqual(s, b.Scene()) {
		t.Fatal("bound bend undo failed")
	}
	b.selected["first"] = true
	b.selected["arrow"] = false
	corner := nativeBoardHandles(s.Elements[0])[0].point
	b.begin(nativeBoardHandleEvent(b, corner))
	b.move(nativeBoardHandleEvent(b, board.Point{X: corner.X + 1, Y: corner.Y}))
	b.finishDrag(false)
	if !reflect.DeepEqual(s, b.Scene()) {
		t.Fatal("corner jitter changed geometry")
	}
}

func TestNativeBoardImageViewportFitAndCornerResize(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes())
	for _, zoom := range []float64{.25, 1, 4} {
		for _, size := range [][2]float64{{4000, 3000}, {3000, 8000}, {16, 8}} {
			t.Run(fmt.Sprintf("zoom%g/%gx%g", zoom, size[0], size[1]), func(t *testing.T) {
				b, tt := nativeBoardTestEditor(t, board.New(), 1000)
				b.zoom, b.panX, b.panY = zoom, -120, 80
				if err := b.AddImage(uri, size[0], size[1]); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				r := nativeBoardCanvas(t, tt)
				e := b.scene.Elements[0]
				if e.W > size[0] || e.H > size[1] || math.Abs(e.W/e.H-size[0]/size[1]) > 1e-8 {
					t.Fatalf("image enlarged or aspect ratio changed: %+v", e)
				}
				for _, h := range nativeBoardHandles(e) {
					x, y := b.panX+h.point.X*zoom, b.panY+h.point.Y*zoom
					if x < 5 || y < 5 || x > float64(r.W)-5 || y > float64(r.H)-5 {
						t.Fatalf("image handle outside viewport: %g,%g in %+v", x, y, r)
					}
				}
				if size[0] == 16 && (e.W != 16 || e.H != 8) {
					t.Fatal("small image was resized")
				}
				if size[0] > 16 {
					start := nativeBoardHandles(e)[0].point
					end := board.Point{X: start.X + 20/zoom, Y: start.Y + 20/zoom}
					b.begin(nativeBoardHandleEvent(b, start))
					b.move(nativeBoardHandleEvent(b, end))
					b.finishDrag(false)
					nativeBoardAssertPoint(t, nativeBoardHandles(b.scene.Elements[0])[2].point, nativeBoardHandles(e)[2].point)
					b.Undo()
					if !reflect.DeepEqual(b.scene.Elements[0], e) {
						t.Fatal("image resize undo failed")
					}
				}
			})
		}
	}
}

func TestNativeBoardMenuBackgroundAndResetHistory(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, nativeBoardFixture("rectangle"), 1000)
	nativeBoardClick(t, tt, "Board menu")
	if err := tt.ChooseMenuItem("Canvas background", "Light blue"); err != nil {
		t.Fatal(err)
	}
	if b.scene.Background != "#eff6ff" || len(b.scene.Elements) != 1 {
		t.Fatal("background selection altered objects")
	}
	colored := b.Scene()
	b.selected["first"] = true
	tt.Frame()
	nativeBoardClick(t, tt, "Board menu")
	if err := tt.ChooseMenuItem("Reset canvas"); err != nil {
		t.Fatal(err)
	}
	if len(b.scene.Elements) != 0 || len(b.selected) != 0 || b.Busy() || b.scene.Background != colored.Background {
		t.Fatal("reset did not preserve background or clear state")
	}
	b.Undo()
	if !reflect.DeepEqual(b.Scene(), colored) {
		t.Fatal("reset undo lost objects")
	}
	b.Undo()
	if b.scene.Background != "#ffffff" {
		t.Fatal("background undo failed")
	}
}

func TestNativeBoardEraserSweepsCancelBindingsAndUndo(t *testing.T) {
	s := nativeBoardFixture("rectangle")
	s.Elements = append(s.Elements,
		board.Element{ID: "thin", Kind: "line", X: 230, Y: 40, H: 120, Stroke: "blue", StrokeWidth: 1},
		board.Element{ID: "arrow", Kind: "arrow", X: 150, Y: 90, W: 200, H: 140, StartBinding: "first", Stroke: "blue"})
	s.NormalizeBindings()
	b := newNativeBoardEditor(s)
	b.tool = "eraser"
	b.selected["first"] = true
	start, end := board.Point{X: 10, Y: 70}, board.Point{X: 300, Y: 70}
	b.begin(nativeBoardHandleEvent(b, start))
	b.move(nativeBoardHandleEvent(b, end))
	if len(b.scene.Elements) != 1 || b.Revision() != 0 {
		t.Fatal("fast eraser sweep skipped geometry or committed early")
	}
	b.finishDrag(true)
	if !reflect.DeepEqual(s, b.Scene()) || !b.selected["first"] {
		t.Fatal("eraser cancel did not restore scene and selection")
	}
	b.begin(nativeBoardHandleEvent(b, start))
	b.move(nativeBoardHandleEvent(b, end))
	b.finishDrag(false)
	if len(b.scene.Elements) != 1 || b.scene.Elements[0].StartBinding != "" || b.Revision() != 1 {
		t.Fatal("erasing target did not detach arrow in one transaction")
	}
	b.Undo()
	if !reflect.DeepEqual(s, b.Scene()) {
		t.Fatal("eraser undo lost bound geometry")
	}
	b.begin(nativeBoardHandleEvent(b, board.Point{X: 100, Y: 70}))
	b.finishDrag(false)
	if len(b.scene.Elements) != 2 {
		t.Fatal("eraser click did not remove object")
	}
}

func TestNativeBoardEnlargedControlsRemainVisible(t *testing.T) {
	for _, width := range []int{600, 1000} {
		b, tt := nativeBoardTestEditor(t, nativeBoardFixture("rectangle"), width)
		b.selected["first"] = true
		tt.Frame()
		for _, label := range []string{"Board menu", "Eraser", "Image", "Stroke width 8", "Fill #dcfce7", "Rotate 15°", "Zoom in", "Fit", "Expand", "Done"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 700 {
				t.Fatalf("%s unavailable at %dpx: %+v", label, width, r)
			}
		}
		if r, _ := tt.Find("Rotate 15°"); r.H < 36 || r.W < 34 {
			t.Fatalf("operation button too small: %+v", r)
		}
		if r := nativeBoardCanvas(t, tt); r.H < 350 {
			t.Fatalf("controls consumed drawing surface: %+v", r)
		}
	}
}
