package board

import "testing"

func TestHistoryIsolationAndBranching(t *testing.T) {
	s := sceneOf(Element{ID: "p", Kind: "pen", Points: []Point{{1, 2}}})
	h := NewHistory(s)
	s.Elements[0].Points[0].X = 999
	if h.Current().Elements[0].Points[0].X != 1 {
		t.Fatal("constructor retained caller points")
	}
	if h.Undo() || h.Redo() || h.CanUndo() || h.CanRedo() {
		t.Fatal("new history has navigation")
	}
	current := h.Current()
	current.Elements[0].Points[0].X = 5
	if h.Current().Elements[0].Points[0].X != 1 {
		t.Fatal("Current returned shared memory")
	}
	if !h.Commit(current) {
		t.Fatal("change not committed")
	}
	current.Elements[0].Points[0].X = 10
	if h.Current().Elements[0].Points[0].X != 5 {
		t.Fatal("Commit retained caller memory")
	}
	if h.Commit(h.Current()) {
		t.Fatal("unchanged commit recorded")
	}
	if !h.Undo() || !h.CanRedo() {
		t.Fatal("undo failed")
	}
	if h.Commit(h.Current()) || !h.CanRedo() {
		t.Fatal("no-op cleared redo")
	}
	if !h.Redo() || h.Current().Elements[0].Points[0].X != 5 {
		t.Fatal("redo failed")
	}
	h.Undo()
	s = h.Current()
	s.Elements[0].W = 42
	h.Commit(s)
	if h.Redo() {
		t.Fatal("branch retained redo")
	}
	s = h.Current()
	s.Elements[0].Points = append(s.Elements[0].Points, Point{3, 4})
	if !h.Commit(s) {
		t.Fatal("point count change not recorded")
	}
	s = h.Current()
	s.Background = "red"
	if !h.Commit(s) {
		t.Fatal("background change not recorded")
	}
}

func TestHistoryRetentionAndZeroValue(t *testing.T) {
	h := NewHistory(New())
	s := New()
	s.Elements = nil
	if h.Commit(s) {
		t.Fatal("nil and empty elements differ")
	}
	s = sceneOf(shape("rectangle"))
	h.Commit(s)
	s.Elements[0].Points = []Point{}
	if h.Commit(s) {
		t.Fatal("nil and empty points differ")
	}
	h = NewHistory(New())
	for i := 0; i < 150; i++ {
		s := sceneOf(shape("rectangle"))
		s.Elements[0].X = float64(i)
		h.Commit(s)
	}
	count := 0
	for h.Undo() {
		count++
	}
	if count != 99 {
		t.Fatalf("retained %d undo states", count)
	}
	for h.Redo() {
	}
	if h.Current().Elements[0].X != 149 {
		t.Fatal("lost newest state")
	}
	var zero History
	if zero.Current().Version != Version || zero.CanUndo() || zero.CanRedo() {
		t.Fatal("invalid zero history")
	}
	if !zero.Commit(sceneOf(shape("rectangle"))) || !zero.Undo() {
		t.Fatal("zero history cannot record")
	}
}
