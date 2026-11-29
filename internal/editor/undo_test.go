package editor

import "testing"

// A stroke writes into the document outside the history. Undo while it is
// open used to leave pixels pointing at a palette entry that Undo had just
// removed: an invalid document, and a crash in the renderer.
func TestUndoWithOpenStrokeKeepsDocumentValid(t *testing.T) {
	e := newEd(t, 4, 4)
	idx, err := e.AddColor(nrgba(1, 2, 3, 255))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := e.BeginStroke(0, 0, nil)
	s.Set(1, 1, idx)
	if !e.Undo() { // removes the color the open stroke uses
		t.Fatal("nothing undone")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatalf("invalid after undo with an open stroke: %v", err)
	}
	if s.Commit() {
		t.Fatal("a stroke cancelled by undo must not commit")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if e.Hist.CanRedo() == false {
		t.Fatal("redo of the color must still be possible")
	}
	e.Redo()
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestUndoWithOpenStrokeOnRemovedLayer(t *testing.T) {
	e := newEd(t, 4, 4)
	if err := e.AddLayer(0, 1, "top"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.BeginStroke(0, 1, nil)
	s.Set(0, 0, cRed)
	e.Undo() // the layer goes away
	s.Set(1, 1, cRed)
	s.Commit()
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Redo()
	if got := e.Doc.At(0, 1, 0, 0); got != cClear {
		t.Fatalf("redone layer has stale pixel %d", got)
	}
}

func TestOpenStrokeIsCancelledByEdits(t *testing.T) {
	e := newEd(t, 3, 3)
	s, _ := e.BeginStroke(0, 0, nil)
	s.Set(0, 0, cRed)
	if err := e.FlipH(0, 0); err != nil {
		t.Fatal(err)
	}
	if e.Doc.At(0, 0, 0, 0) != cClear || e.Doc.At(0, 0, 2, 0) != cClear {
		t.Fatal("the open stroke's preview must be reverted before the edit")
	}
	s2, _ := e.BeginStroke(0, 0, nil)
	s2.Set(1, 1, cRed)
	s3, _ := e.BeginStroke(0, 0, nil) // only one stroke at a time
	if s2.Set(2, 2, cRed); e.Doc.At(0, 0, 1, 1) != cClear {
		t.Fatal("a new stroke must cancel the previous one")
	}
	s3.Cancel()
}
