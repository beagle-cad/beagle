package editor

import (
	"bytes"
	"compress/gzip"
	"io"
	"time"

	"beagle/internal/eagle"
)

// history stores compressed snapshots of the drawing for UNDO and REDO.
// A snapshot is taken before the first change of each operation (one
// click or one command), which gives Eagle's undo granularity. A
// schematic and its board share one history, and each entry holds both
// drawings, so undoing an annotated change restores both.
type history struct {
	undo, redo         []histEntry
	undoInfo, redoInfo []Step // what each entry's operation was
	limit              int
}

// Step describes an operation in the history (Eagle's Undo/Redo list:
// "Move (13s ago)").
type Step struct {
	Command string    // the command that made it ("MOVE")
	At      time.Time // when
}

// History returns the operations that can be undone (oldest first) and
// those that can be redone (the next one to redo first).
func (e *Editor) History() (undo, redo []Step) {
	undo = append(undo, e.hist.undoInfo...)
	for i := len(e.hist.redoInfo) - 1; i >= 0; i-- {
		redo = append(redo, e.hist.redoInfo[i])
	}
	return undo, redo
}

// histEntry holds snapshots by drawing kind.
type histEntry map[DrawingKind][]byte

func snapshot(e *eagle.Eagle) []byte {
	var raw bytes.Buffer
	eagle.Write(&raw, e)
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, gzip.BestSpeed)
	w.Write(raw.Bytes())
	w.Close()
	return z.Bytes()
}

func restore(b []byte) (*eagle.File, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return eagle.Read(bytes.NewReader(raw))
}

// editors returns this editor and its annotated partner.
func (e *Editor) editors() []*Editor {
	if e.Pair != nil {
		return []*Editor{e, e.Pair}
	}
	return []*Editor{e}
}

func (e *Editor) capture() histEntry {
	h := histEntry{}
	for _, x := range e.editors() {
		restore := x.mainFile() // whole drawings, also while a module is edited
		h[x.Kind] = snapshot(x.File.Eagle)
		restore()
	}
	e.captureView(h)
	return h
}

// clearHistory drops the undo and redo buffers.
func (e *Editor) clearHistory() {
	e.hist.undo, e.hist.redo = nil, nil
	e.hist.undoInfo, e.hist.redoInfo = nil, nil
}

// Change must be called by commands before they modify the drawing. The
// first call within an operation records an undo snapshot.
func (e *Editor) Change() {
	e.modified()
	e.selected = nil
	e.noteSignals()
	if e.opOpen || !e.settings().UndoLog() {
		return
	}
	e.opOpen = true
	if e.Pair != nil {
		e.Pair.opOpen = true
	}
	e.hist.redo, e.hist.redoInfo = nil, nil
	e.hist.undo = append(e.hist.undo, e.capture())
	e.hist.undoInfo = append(e.hist.undoInfo, Step{Command: e.activeName, At: time.Now()})
	limit := e.hist.limit
	if limit == 0 {
		limit = 100
	}
	if len(e.hist.undo) > limit {
		e.hist.undo = e.hist.undo[1:]
		e.hist.undoInfo = e.hist.undoInfo[1:]
	}
}

// apply restores the drawings of a history entry.
func (e *Editor) apply(h histEntry) bool {
	for _, x := range e.editors() {
		if b, ok := h[x.Kind]; ok {
			f, err := restore(b)
			if err != nil {
				return false
			}
			x.replace(f)
		}
	}
	e.applyView(h)
	return true
}

// abandonChange puts back the drawing as it was before the open
// operation's Change (an input waiting for a question's answer).
func (e *Editor) abandonChange() {
	n := len(e.hist.undo)
	if !e.opOpen || n == 0 {
		return
	}
	e.apply(e.hist.undo[n-1])
	e.hist.undo = e.hist.undo[:n-1]
	e.opOpen = false
}

// askedNow reports (once) whether a question went to the UI.
func (e *Editor) askedNow() bool {
	a := e.askPending
	e.askPending = false
	return a
}

// Undo reverts the last operation.
func (e *Editor) Undo() bool {
	e.settle()
	n := len(e.hist.undo)
	if n == 0 {
		return false
	}
	cur := e.capture()
	if !e.apply(e.hist.undo[n-1]) {
		return false
	}
	e.hist.undo = e.hist.undo[:n-1]
	e.hist.redo = append(e.hist.redo, cur)
	if k := len(e.hist.undoInfo); k > 0 {
		e.hist.redoInfo = append(e.hist.redoInfo, e.hist.undoInfo[k-1])
		e.hist.undoInfo = e.hist.undoInfo[:k-1]
	}
	return true
}

// Redo re-applies an undone operation.
func (e *Editor) Redo() bool {
	e.settle()
	n := len(e.hist.redo)
	if n == 0 {
		return false
	}
	cur := e.capture()
	if !e.apply(e.hist.redo[n-1]) {
		return false
	}
	e.hist.redo = e.hist.redo[:n-1]
	e.hist.undo = append(e.hist.undo, cur)
	if k := len(e.hist.redoInfo); k > 0 {
		e.hist.undoInfo = append(e.hist.undoInfo, e.hist.redoInfo[k-1])
		e.hist.redoInfo = e.hist.redoInfo[:k-1]
	}
	return true
}

// replace swaps in a restored drawing; references into the old one
// (group, active command state) are dropped.
func (e *Editor) replace(f *eagle.File) {
	e.File = f
	e.Group = nil
	e.ratsPending = nil
	e.modified()
	e.rev++
	e.reenterModule()
	if c, ok := e.active.(Canceler); ok {
		c.Cancel(e)
	}
}

// endOp closes the current operation. Boards get their airwires
// recomputed after commands that change connectivity, as Eagle does;
// moves only drag the airwire ends along.
func (e *Editor) endOp() {
	// Forward annotation: the board follows every schematic change.
	if e.opOpen && e.Kind == Schematic && e.Pair != nil {
		e.syncBoard()
	}
	if e.Pair != nil {
		e.Pair.opOpen = false
	}
	if e.ratsDirty && e.File != nil && e.File.Drawing != nil && e.File.Drawing.Board != nil {
		e.updateAirwires()
	}
	e.sigBefore = nil
	e.ratsDirty = false
	e.opOpen = false
	e.rev++
	if e.edits != e.editsAtOp {
		// An operation that changed the drawing (a drag's drop moves what
		// its start marked) counts again at its end.
		e.edits++
		e.editsAtOp = e.edits
	}
	e.registerContext()
}
