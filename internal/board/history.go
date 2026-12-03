package board

import "reflect"

const historyLimit = 100

// History stores at most 100 independent snapshots, including the current one.
// Callers should validate scenes before committing. History is not concurrent.
type History struct {
	scenes []Scene
	index  int
}

func NewHistory(scene Scene) *History { return &History{scenes: []Scene{clone(scene)}} }

// Current returns a deep copy so editing cannot mutate recorded snapshots.
func (h *History) Current() Scene {
	if len(h.scenes) == 0 {
		return New()
	}
	return clone(h.scenes[h.index])
}

// Commit records a changed snapshot and drops the redo branch. Nil and empty
// slices have identical drawing semantics and do not create extra snapshots.
func (h *History) Commit(scene Scene) bool {
	if sameScene(h.Current(), scene) {
		return false
	}
	if len(h.scenes) == 0 {
		h.scenes = []Scene{New()}
		h.index = 0
	}
	clear(h.scenes[h.index+1:]) // Release abandoned redo snapshots immediately.
	h.scenes = append(h.scenes[:h.index+1], clone(scene))
	if len(h.scenes) > historyLimit {
		copy(h.scenes, h.scenes[1:])
		h.scenes[len(h.scenes)-1] = Scene{}
		h.scenes = h.scenes[:historyLimit]
	}
	h.index = len(h.scenes) - 1
	return true
}

func sameScene(a, b Scene) bool {
	if a.Version != b.Version || a.Background != b.Background || len(a.Elements) != len(b.Elements) {
		return false
	}
	for i, e := range a.Elements {
		f := b.Elements[i]
		if len(e.Points) != len(f.Points) {
			return false
		}
		for j, p := range e.Points {
			if p != f.Points[j] {
				return false
			}
		}
		e.Points, f.Points = nil, nil
		if !reflect.DeepEqual(e, f) {
			return false
		}
	}
	return true
}

func (h *History) CanUndo() bool { return h.index > 0 }
func (h *History) CanRedo() bool { return h.index+1 < len(h.scenes) }
func (h *History) Undo() bool {
	if !h.CanUndo() {
		return false
	}
	h.index--
	return true
}
func (h *History) Redo() bool {
	if !h.CanRedo() {
		return false
	}
	h.index++
	return true
}
