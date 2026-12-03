package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/board"
	"github.com/yuluo-yx/mory/internal/document"
	"github.com/yuluo-yx/mory/internal/library"
)

func boardDocumentPicture(t *testing.T, source, format string) *blocks.Node {
	t.Helper()
	doc, err := blocks.Parse(source, format)
	if err != nil {
		t.Fatal(err)
	}
	var pictures []*blocks.Node
	doc.Root.Walk(func(n *blocks.Node) {
		if n.Kind == "img" {
			pictures = append(pictures, n)
		}
	})
	if len(pictures) != 1 {
		t.Fatalf("expected one drawing image, got %d in %q", len(pictures), source)
	}
	return pictures[0]
}

func boardDocumentRead(t *testing.T, root, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func boardDocumentScene(t *testing.T, data []byte, want board.Scene) {
	t.Helper()
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("drawing preview is not a readable PNG: %v", err)
	}
	got, err := board.DecodePNG(data)
	if err != nil {
		t.Fatalf("drawing has no recoverable scene: %v", err)
	}
	// Compare elements independently so an empty JSON array and nil slice agree.
	if got.Version != want.Version || got.Background != want.Background || len(got.Elements) != len(want.Elements) {
		t.Fatalf("scene changed during persistence: got %#v, want %#v", got, want)
	}
	for i := range want.Elements {
		if !reflect.DeepEqual(got.Elements[i], want.Elements[i]) {
			t.Fatalf("element %d changed: got %#v, want %#v", i, got.Elements[i], want.Elements[i])
		}
	}
}

func boardDocumentAddRectangle(t *testing.T, a *app, id string) {
	t.Helper()
	if a.board == nil {
		t.Fatalf("drawing session did not open: %s", a.problem)
	}
	editor := a.board.editor
	before := editor.Revision()
	editor.scene.Elements = append(editor.scene.Elements, board.Element{
		ID: id, Kind: "rectangle", X: 20, Y: 30, W: 120, H: 70,
		Stroke: "#112233", Fill: "#99ccff", StrokeWidth: 2,
	})
	editor.commit()
	if editor.Revision() <= before {
		t.Fatal("drawing edit did not advance its revision")
	}
}

func TestBoardDocumentSaveReopenAndUndo(t *testing.T) {
	for _, kind := range []string{"Markdown", "MDX", "DocxXML"} {
		t.Run(kind, func(t *testing.T) {
			a := testApp(t)
			a.createBlankNote(kind, "", "")
			if a.current == nil {
				t.Fatal(a.problem)
			}
			a.openBoard(nil)
			if a.board == nil {
				t.Fatal("blank drawing did not open", a.problem)
			}
			id, blockID := a.current.ID, a.board.blockID
			blankPath := a.board.path
			boardDocumentScene(t, boardDocumentRead(t, a.assetRoot(), blankPath), board.New())
			inserted, err := library.Open(a.lib.Dir)
			if err != nil {
				t.Fatal(err)
			}
			if n := inserted.Get(id); n == nil || boardPicturePath(boardDocumentPicture(t, n.Source, n.Format)) != blankPath {
				t.Fatal("inserting a drawing did not persist its reference")
			}

			boardDocumentAddRectangle(t, a, "first")
			firstScene := a.board.editor.Scene()
			if !a.finishBoard() || a.board != nil {
				t.Fatal("finishing did not save and close the drawing", a.problem)
			}
			node := a.blockEditor.doc.Find(blockID)
			if node == nil || !a.isBoardPicture(node) {
				t.Fatal("saved drawing is not recognized")
			}
			firstPath := boardPicturePath(node)
			firstPNG := boardDocumentRead(t, a.assetRoot(), firstPath)
			boardDocumentScene(t, firstPNG, firstScene)
			if firstPath == blankPath {
				t.Fatal("editing overwrote the initial drawing asset")
			}

			a.openBoard(node)
			if a.board == nil || !reflect.DeepEqual(a.board.editor.Scene(), firstScene) {
				t.Fatal("reopening did not restore the editable scene", a.problem)
			}
			boardDocumentAddRectangle(t, a, "second")
			secondScene := a.board.editor.Scene()
			if !a.finishBoard() {
				t.Fatal(a.problem)
			}
			secondPath := boardPicturePath(a.blockEditor.doc.Find(blockID))
			if secondPath == firstPath || !bytes.Equal(boardDocumentRead(t, a.assetRoot(), firstPath), firstPNG) {
				t.Fatal("editing modified the PNG referenced by the previous document version")
			}
			boardDocumentScene(t, boardDocumentRead(t, a.assetRoot(), secondPath), secondScene)
			if !a.blockEditor.doc.Undo() {
				t.Fatal("drawing replacement has no document undo step")
			}
			a.captureBlocks()
			if boardPicturePath(a.blockEditor.doc.Find(blockID)) != firstPath || !a.save() {
				t.Fatal("undo did not restore and save the old PNG reference", a.problem)
			}
			fresh, err := newApp(a.lib.Dir)
			if err != nil {
				t.Fatal(err)
			}
			fresh.updates.checked = true
			fresh.openNote(fresh.lib.Get(id))
			if fresh.current == nil || fresh.blockEditor == nil {
				t.Fatal("saved drawing did not reopen in a new app", fresh.problem)
			}
			var restored *blocks.Node
			fresh.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
				if n.Kind == "img" {
					restored = n
				}
			})
			if restored == nil || boardPicturePath(restored) != firstPath || !fresh.isBoardPicture(restored) {
				t.Fatal("new app lost the saved drawing reference")
			}
			fresh.openBoard(restored)
			if fresh.board == nil || !reflect.DeepEqual(fresh.board.editor.Scene(), firstScene) {
				t.Fatal("new app could not recover the scene from the old asset", fresh.problem)
			}
		})
	}
}

func TestBoardDocumentAssetWriteFailureCanRetry(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("Markdown", "", "")
	a.openBoard(nil)
	boardDocumentAddRectangle(t, a, "unsaved")
	session, source := a.board, a.current.Source
	want := session.editor.Scene()
	oldPath := session.path
	oldPNG := boardDocumentRead(t, a.assetRoot(), oldPath)
	assets := filepath.Join(a.assetRoot(), "assets")
	// A regular file in place of the asset directory fails even for privileged users.
	if err := os.Rename(assets, assets+".held"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assets, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a.finishBoard() || a.board != session || a.problem == "" {
		t.Fatal("asset write failure closed the drawing or went unreported")
	}
	if a.current.Source != source || session.path != oldPath || !reflect.DeepEqual(session.editor.Scene(), want) {
		t.Fatal("failed asset write changed the document or discarded scene edits")
	}
	if err := os.Remove(assets); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(assets+".held", assets); err != nil {
		t.Fatal(err)
	}
	if !a.finishBoard() || a.board != nil || a.dirty {
		t.Fatal("retry did not save and close the drawing", a.problem)
	}
	path := boardPicturePath(boardDocumentPicture(t, a.current.Source, a.current.Format))
	boardDocumentScene(t, boardDocumentRead(t, a.assetRoot(), path), want)
	if !bytes.Equal(boardDocumentRead(t, a.assetRoot(), oldPath), oldPNG) {
		t.Fatal("retry overwrote the prior asset")
	}
}

func TestBoardDocumentSaveFailureRetainsSessionAndRetries(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "drawing.md")
	writeTest(t, path, "Original document\n")
	a.openExternal(path)
	a.openBoard(nil)
	boardDocumentAddRectangle(t, a, "pending")
	session := a.board
	want := session.editor.Scene()
	onDisk := boardDocumentRead(t, filepath.Dir(path), filepath.Base(path))
	if err := os.Rename(path, path+".held"); err != nil {
		t.Fatal(err)
	}
	if a.finishBoard() || a.board != session || !a.dirty || !a.saveFailed {
		t.Fatal("failed document save did not retain the dirty drawing session", a.problem)
	}
	if !reflect.DeepEqual(session.editor.Scene(), want) || !bytes.Equal(boardDocumentRead(t, filepath.Dir(path), filepath.Base(path)+".held"), onDisk) {
		t.Fatal("save failure lost scene edits or modified the original document")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("missing external document was recreated: %v", err)
	}
	if err := os.Rename(path+".held", path); err != nil {
		t.Fatal(err)
	}
	if !a.finishBoard() || a.board != nil || a.dirty || a.saveFailed {
		t.Fatal("retry did not complete document persistence", a.problem)
	}
	saved := boardDocumentRead(t, filepath.Dir(path), filepath.Base(path))
	n := boardDocumentPicture(t, string(saved), "markdown")
	boardDocumentScene(t, boardDocumentRead(t, filepath.Dir(path), boardPicturePath(n)), want)
	other, err := library.Open(a.lib.Dir)
	if err != nil || other.Get(a.current.ID) == nil || other.Get(a.current.ID).Source != string(saved) {
		t.Fatal("retry did not persist the library record", err)
	}
}

func TestBoardDocumentExternalConflictDoesNotOverwrite(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "conflict.md")
	writeTest(t, path, "Original document\n")
	a.openExternal(path)
	a.openBoard(nil)
	boardDocumentAddRectangle(t, a, "local-change")
	session, want := a.board, a.board.editor.Scene()
	const external = "Changed by another editor\n"
	writeTest(t, path, external)
	for range 2 {
		if a.finishBoard() || a.board != session || !a.saveFailed || !a.dirty {
			t.Fatal("conflicting save did not retain unsaved drawing changes", a.problem)
		}
		if string(boardDocumentRead(t, filepath.Dir(path), filepath.Base(path))) != external {
			t.Fatal("drawing save overwrote an external edit")
		}
		if !reflect.DeepEqual(session.editor.Scene(), want) {
			t.Fatal("conflict discarded the recoverable drawing")
		}
	}
}

func TestBoardDocumentRejectsChangedTarget(t *testing.T) {
	for _, mutation := range []string{"deleted", "replaced-path", "changed-kind", "different-session", "different-note"} {
		t.Run(mutation, func(t *testing.T) {
			a := testApp(t)
			a.createBlankNote("Markdown", "", "")
			a.openBoard(nil)
			boardDocumentAddRectangle(t, a, "pending")
			session := a.board
			oldPNG := boardDocumentRead(t, a.assetRoot(), session.path)
			var err error
			switch mutation {
			case "deleted":
				err = a.blockEditor.doc.Remove(session.blockID)
			case "replaced-path":
				err = a.blockEditor.doc.Transform(session.blockID, func(n *blocks.Node) { n.Set("href", "other.png") })
			case "changed-kind":
				err = a.blockEditor.doc.Transform(session.blockID, func(n *blocks.Node) { n.Kind = "p" })
			case "different-session":
				a.loadEditors()
			case "different-note":
				copy := *a.current
				copy.ID = "another-document"
				a.current = &copy
			}
			if err != nil {
				t.Fatal(err)
			}
			before := session.session.doc.Source()
			if a.flushBoard() || a.board != session || a.problem == "" {
				t.Fatal("drawing flush accepted a stale target")
			}
			if session.session.doc.Source() != before || !bytes.Equal(boardDocumentRead(t, a.assetRoot(), session.path), oldPNG) {
				t.Fatal("stale drawing session rewrote a document or existing asset")
			}
		})
	}
}

func TestBoardDocumentCommitsPendingTextAndAutosaves(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("MDX", "", "")
	a.openBoard(nil)
	if a.board == nil {
		t.Fatal(a.problem)
	}
	editor := a.board.editor
	editor.scene.Elements = append(editor.scene.Elements, board.Element{
		ID: "label", Kind: "text", X: 10, Y: 20, W: 40, H: 28, Stroke: "#112233",
	})
	editor.textID, editor.text = "label", "Committed text"
	if !a.save() || editor.Busy() {
		t.Fatal("save did not commit pending text", a.problem)
	}
	want := editor.Scene()
	if len(want.Elements) != 1 || want.Elements[0].Text != "Committed text" {
		t.Fatal("pending text was lost")
	}
	boardDocumentScene(t, boardDocumentRead(t, a.assetRoot(), a.board.path), want)
	boardDocumentAddRectangle(t, a, "autosaved")
	a.tickBoard()
	a.board.changedAt = time.Now().Add(-2 * time.Second)
	a.tickBoard()
	other, err := library.Open(a.lib.Dir)
	if err != nil {
		t.Fatal(err)
	}
	n := other.Get(a.current.ID)
	if n == nil || a.dirty {
		t.Fatal("autosave did not persist drawing edits")
	}
	picture := boardDocumentPicture(t, n.Source, n.Format)
	boardDocumentScene(t, boardDocumentRead(t, a.assetRoot(), boardPicturePath(picture)), editor.Scene())
}

func TestBoardDocumentRecognitionAndInvalidOpen(t *testing.T) {
	a := testApp(t)
	a.openBoard(nil)
	if a.board != nil || !a.flushBoard() || !a.finishBoard() {
		t.Fatal("drawing operations without a document were not harmless")
	}
	a.createBlankNote("Markdown", "", "")
	var plain bytes.Buffer
	if err := png.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"plain.png", plain.Bytes()},
		{"corrupt.png", []byte("not a PNG")},
	} {
		t.Run(test.name, func(t *testing.T) {
			writePath := filepath.Join(a.assetRoot(), test.name)
			if err := os.WriteFile(writePath, test.data, 0o600); err != nil {
				t.Fatal(err)
			}
			n := blocks.New("img")
			n.Set("href", test.name)
			if a.isBoardPicture(n) {
				t.Fatal("ordinary or corrupt PNG was recognized as an editable drawing")
			}
			before := a.current.Source
			a.openBoard(n)
			if a.board != nil || a.problem == "" || a.current.Source != before {
				t.Fatal("invalid drawing open changed the document or hid its error")
			}
		})
	}
	for _, path := range []string{"missing.png", "https://example.com/board.png", "board.svg", "../outside.png"} {
		n := blocks.New("img")
		n.Set("href", path)
		if a.isBoardPicture(n) {
			t.Fatalf("invalid drawing reference was accepted: %s", path)
		}
	}
}

func boardAssetStripedPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			c := color.NRGBA{255, 0, 0, 255}
			if x >= 40 {
				c = color.NRGBA{0, 0, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestBoardAssetImageWithBoundArrow(t *testing.T) {
	scene := board.New()
	scene.Elements = []board.Element{
		{ID: "box", Kind: "rectangle", W: 100, H: 80, Stroke: "black", StrokeWidth: 2},
		{ID: "arrow", Kind: "arrow", X: 100, Y: 40, W: 100, Points: []board.Point{{}, {X: 100}}, Stroke: "black", StrokeWidth: 2, StartBinding: "box"},
		{ID: "picture", Kind: "image", X: 210, W: 20, H: 20, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(boardAssetStripedPNG(t))},
	}
	scene.NormalizeBindings()
	data, err := renderBoardAsset(scene)
	if err != nil {
		t.Fatal(err)
	}
	boardDocumentScene(t, data, scene)
}

func TestBoardAssetImageVectorLayersAndRotation(t *testing.T) {
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(boardAssetStripedPNG(t))
	for _, imageOnTop := range []bool{false, true} {
		name := "vector-on-top"
		if imageOnTop {
			name = "image-on-top"
		}
		t.Run(name, func(t *testing.T) {
			scene := board.New()
			background := board.Element{ID: "background", Kind: "rectangle", W: 200, H: 160, Stroke: "none", Fill: "#00ff00"}
			picture := board.Element{ID: "image", Kind: "image", X: 40, Y: 40, W: 80, H: 40, Angle: math.Pi / 2, Image: uri}
			foreground := board.Element{ID: "foreground", Kind: "rectangle", X: 70, Y: 70, W: 40, H: 40, Stroke: "none", Fill: "#ffff00"}
			scene.Elements = []board.Element{background, picture, foreground}
			if imageOnTop {
				scene.Elements = []board.Element{background, foreground, picture}
			}
			data, err := renderBoardAsset(scene)
			if err != nil {
				t.Fatal(err)
			}
			boardDocumentScene(t, data, scene)
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			// The fixed 200x160 backdrop leaves 24 units of padding at 2x scale.
			if img.Bounds().Dx() != 496 || img.Bounds().Dy() != 416 {
				t.Fatalf("unexpected export bounds: %v", img.Bounds())
			}
			overlap := color.NRGBA{255, 255, 0, 255}
			if imageOnTop {
				overlap = color.NRGBA{0, 0, 255, 255}
			}
			for _, sample := range []struct {
				name string
				x, y int
				want color.NRGBA
			}{
				{"rotated-red-half", 80, 35, color.NRGBA{255, 0, 0, 255}},
				{"rotated-blue-half", 65, 85, color.NRGBA{0, 0, 255, 255}},
				{"layer-overlap", 85, 85, overlap},
				{"outside-rotated-image", 45, 50, color.NRGBA{0, 255, 0, 255}},
				{"vector-only-region", 105, 105, color.NRGBA{255, 255, 0, 255}},
				{"padding", -10, -10, color.NRGBA{255, 255, 255, 255}},
			} {
				got := color.NRGBAModel.Convert(img.At((sample.x+24)*2, (sample.y+24)*2)).(color.NRGBA)
				if got != sample.want {
					t.Errorf("%s: pixel = %v, want %v", sample.name, got, sample.want)
				}
			}
		})
	}
}

func TestBoardDocumentExportAndDuplicateCarryEditableAsset(t *testing.T) {
	for _, kind := range []string{"Markdown", "MDX", "DocxXML"} {
		t.Run(kind, func(t *testing.T) {
			a := testApp(t)
			a.createBlankNote(kind, "", "")
			a.openBoard(nil)
			boardDocumentAddRectangle(t, a, "vector")
			a.board.editor.AddImage("data:image/png;base64,"+base64.StdEncoding.EncodeToString(boardAssetStripedPNG(t)), 80, 40)
			want := a.board.editor.Scene()
			if len(want.Elements) != 2 || want.Elements[1].Kind != "image" {
				t.Fatal("native image insertion did not add an image element")
			}
			if !a.finishBoard() {
				t.Fatal(a.problem)
			}
			original := a.current
			picture := boardDocumentPicture(t, original.Source, original.Format)
			originalPNG := boardDocumentRead(t, a.assetRoot(), boardPicturePath(picture))
			t.Run("document-export", func(t *testing.T) {
				exportedRoot := t.TempDir()
				// Exercise the same attachment transfer used by Markdown and XML export.
				exported, err := document.CopyAssets(original.Source, original.Format, a.assetRoot(), exportedRoot)
				if err != nil {
					t.Fatal(err)
				}
				exportedPicture := boardDocumentPicture(t, exported, original.Format)
				exportedPNG := boardDocumentRead(t, exportedRoot, boardPicturePath(exportedPicture))
				if !bytes.Equal(exportedPNG, originalPNG) {
					t.Fatal("document export changed the self-contained drawing PNG")
				}
				boardDocumentScene(t, exportedPNG, want)
			})
			t.Run("html-export", func(t *testing.T) {
				page, err := renderExport(original, a.assetRoot())
				if err != nil {
					t.Fatal(err)
				}
				match := regexp.MustCompile(`data:image/png;base64,([A-Za-z0-9+/=]+)`).FindStringSubmatch(page)
				if len(match) != 2 {
					t.Fatal("HTML export did not embed the drawing preview")
				}
				embedded, err := base64.StdEncoding.DecodeString(match[1])
				if err != nil {
					t.Fatal(err)
				}
				boardDocumentScene(t, embedded, want)
			})

			t.Run("external-duplicate", func(t *testing.T) {
				ext := ".md"
				if kind == "MDX" {
					ext = ".mdx"
				} else if kind == "DocxXML" {
					ext = ".xml"
				}
				// Use the original resource root so export failures cannot mask duplicate failures.
				exportedPath := filepath.Join(a.assetRoot(), "drawing"+ext)
				writeTest(t, exportedPath, original.Source)
				// Import into another library so duplication must actually copy assets.
				consumer := testApp(t)
				consumer.openExternal(exportedPath)
				if consumer.current == nil {
					t.Fatal(consumer.problem)
				}
				duplicate, err := consumer.duplicateWithAssets(consumer.current)
				if err != nil {
					t.Fatal(err)
				}
				if duplicate.External != "" || duplicate.ID == consumer.current.ID {
					t.Fatal("external duplicate did not become an independent library note")
				}
				dupPicture := boardDocumentPicture(t, duplicate.Source, duplicate.Format)
				dupPNG := boardDocumentRead(t, consumer.lib.Dir, boardPicturePath(dupPicture))
				if !bytes.Equal(dupPNG, originalPNG) {
					t.Fatal("duplication changed or lost the drawing resource")
				}
				if err := os.Rename(filepath.Join(a.assetRoot(), "assets"), filepath.Join(a.assetRoot(), "assets-unavailable")); err != nil {
					t.Fatal(err)
				}
				consumer.openNote(duplicate)
				if consumer.current != duplicate || consumer.blockEditor == nil {
					t.Fatal("duplicated note did not open", consumer.problem)
				}
				var target *blocks.Node
				consumer.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
					if n.Kind == "img" {
						target = n
					}
				})
				if target == nil || !consumer.isBoardPicture(target) {
					t.Fatal("duplicate still depends on external drawing assets")
				}
				consumer.openBoard(target)
				if consumer.board == nil || !reflect.DeepEqual(consumer.board.editor.Scene(), want) {
					t.Fatal("duplicate did not preserve the editable scene", consumer.problem)
				}
				if !strings.Contains(duplicate.Source, boardPicturePath(target)) {
					t.Fatal("duplicate resource reference is missing")
				}
			})
		})
	}
}
