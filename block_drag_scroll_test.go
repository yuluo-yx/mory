package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBlockDragScroll(t *testing.T) {
	var source strings.Builder
	for i := range 80 {
		fmt.Fprintf(&source, "<p>Paragraph %03d with enough text to select.</p>", i)
	}
	a, tt := xmlApp(t, source.String())
	first := firstBlock(a, "p")
	from := blockDragCaretPoint(t, a, tt, first.ID, 10)
	r, ok := tt.Find("Document blocks")
	if !ok {
		t.Fatal("missing document")
	}
	tt.Press(from.X, from.Y)
	tt.Move(from.X, r.Y+r.H-3)
	for range 40 {
		tt.Frame()
	}
	tt.Release(from.X, r.Y+r.H-3)
	settleBlockDragLayout(tt)
	if a.pageScroll.Y <= 0 {
		t.Fatal("drag at viewport edge did not scroll")
	}
	tt.Command("copy")
	if got := tt.Clipboard(); !strings.HasPrefix(got, "000") || !strings.Contains(got, "Paragraph 010") {
		t.Fatalf("cross-viewport selection lost origin or endpoint: %q, scroll=%v", got, a.pageScroll.Y)
	}
	before := a.pageScroll.Y
	for range 5 {
		tt.Frame()
	}
	if a.pageScroll.Y != before {
		t.Fatal("scroll continued after release")
	}
	tt.Key(0, ui.KeyBackspace)
	a.capture()
	if strings.Contains(a.current.Source, "Paragraph 005") {
		t.Fatal("delete did not consume scrolled range")
	}
	tt.Command("undo")
	settleBlockDragLayout(tt)
	a.capture()
	if a.current.Source != source.String() {
		t.Fatal("undo did not restore scrolled selection")
	}
}
