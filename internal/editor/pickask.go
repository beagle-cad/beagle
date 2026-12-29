package editor

import (
	"fmt"
	"math"
	"sort"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Eagle's selection question: a click of a command choosing an object, with
// several objects within the select radius, does not take the nearest but
// asks in the status bar, "Select 'Signal: GND, Class: 1 PWR, Via: 1-16'?
// (left=yes, right=next, ESC=cancel)", highlighting that object: a left
// click takes it, a right click offers the next, Esc gives up. Typed
// coordinates (scripts) never ask; they take the nearest.

// pickQuestion is a question being asked.
type pickQuestion struct {
	cands []Hit
	idx   int
	click Click // the click to replay with the chosen object
	idle  bool  // asked by a click with no command: the answer selects
}

// askCommands are the commands that ask while choosing an object (their
// first step; Eagle asked for INFO, SHOW, DELETE, NAME, VALUE...). Others
// take the nearest object.
var askCommands = map[string]bool{
	"INFO": true, "SHOW": true, "DELETE": true, "NAME": true, "VALUE": true, "MOVE": true, "COPY": true,
	"ROTATE": true, "MIRROR": true, "SMASH": true, "REPOSITION": true, "LOCK": true, "CHANGE": true,
	"SPLIT": true, "RIPUP": true, "ATTRIBUTE": true, "PAINTROLLER": true, "PATTERN": true, "MITER": true,
	"MEANDER": true, "SIGNAL": true,
}

// asks reports whether the active command would ask on a left click now.
func (e *Editor) asks() bool {
	if !askCommands[e.activeName] || e.idleDrag != "" {
		return false
	}
	// Part way through (MOVE with an object attached): no longer choosing.
	// Some prompts only add to the first one (CHANGE's property, what SHOW
	// showed, LOCK locked, RIPUP without GO).
	if p, ok := e.active.(StatusPrompter); ok && !decoratedPrompts[e.activeName] && p.StatusPrompt(e) != "" {
		return false
	}
	return true
}

var decoratedPrompts = map[string]bool{"CHANGE": true, "SHOW": true, "LOCK": true, "RIPUP": true, "SIGNAL": true}

// hubPick: MOVE at a via or junction where wires end takes the via or
// junction without asking (Eagle: the wires' ends follow it; NAME and
// DELETE there do ask).
func (e *Editor) hubPick(hits []Hit) (Hit, bool) {
	if e.activeName != "MOVE" || len(hits) < 2 {
		return Hit{}, false
	}
	for _, h := range hits {
		var at geom.Pt
		switch o := h.Obj.(type) {
		case *eagle.Via:
			at = pt(o.X, o.Y)
		case *eagle.Junction:
			at = pt(o.X, o.Y)
		default:
			continue
		}
		hub := true
		for _, o := range hits {
			if o.Obj == h.Obj {
				continue
			}
			w, ok := o.Obj.(*eagle.Wire)
			if !ok || !pt(w.X1, w.Y1).Eq(at, 1e-6) && !pt(w.X2, w.Y2).Eq(at, 1e-6) {
				hub = false
				break
			}
		}
		if hub && e.padTrackAt(h, hits) < 0 {
			return h, true
		}
	}
	return Hit{}, false
}

// padTrackAt: MOVE at a via where one track ends that comes from a pad
// takes the track, not the via (Eagle: tools/parity
// synth-brd-move-via-one, -via-one-pad; a track from a free end, or two
// tracks, and the via is taken: -via-one-free, -via-two-layers). It is
// the index in hits of that track, or -1.
func (e *Editor) padTrackAt(h Hit, hits []Hit) int {
	v, ok := h.Obj.(*eagle.Via)
	if !ok || e.activeName != "MOVE" || e.Kind != Board {
		return -1
	}
	at := pt(v.X, v.Y)
	found := -1
	for i, o := range hits {
		w, ok := o.Obj.(*eagle.Wire)
		if !ok || w.Layer == 19 {
			continue
		}
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		var far geom.Pt
		switch {
		case a.Eq(at, 1e-6):
			far = b
		case b.Eq(at, 1e-6):
			far = a
		default:
			continue
		}
		if found >= 0 || !e.endFixed(far) {
			return -1
		}
		found = i
	}
	return found
}

// asksAmong reports whether the question is worth asking among hits:
// RIPUP takes a whole signal, so objects of one signal need no choice
// (Eagle at a via where wires end: no question).
func (e *Editor) asksAmong(hits []Hit) bool {
	if e.activeName != "RIPUP" {
		return true
	}
	for _, h := range hits[1:] {
		if h.Owner != hits[0].Owner {
			return true
		}
	}
	return false
}

// pickAll returns the objects within the select radius of p that accept
// takes, each object once, in the order the selection question offers
// them.
func (e *Editor) pickAll(p geom.Pt, accept func(Ref) bool) []Hit {
	tol := e.pickTolerance()
	var hits []Hit
	seen := map[any]int{}
	e.eachObject(func(r Ref) {
		// Hidden attributes cannot be clicked.
		if a, ok := r.Obj.(*eagle.Attribute); ok && a.Display == "off" {
			return
		}
		if !e.selectableByFilter(r) {
			return
		}
		h, ok := e.hitTest(r, p)
		if !ok || h.Dist > tol || accept != nil && !accept(h.Ref) {
			return
		}
		if i, dup := seen[r.Obj]; dup {
			if h.Dist < hits[i].Dist {
				hits[i] = h
			}
			return
		}
		seen[r.Obj] = len(hits)
		hits = append(hits, h)
	})
	// Ordered by the distance to each object (a wire's centre line, a
	// via's centre), the via first on a tie, as Eagle offers them: at a
	// via where wires end, clicked beyond their ends, the via comes first;
	// clicked beside the wire, the wire (Eagle: a click 0.06 mm from the
	// wire and 0.12 mm from the via).
	grab := func(h Hit) float64 { return math.Round(h.Dist*1e6) / 1e6 }
	sort.SliceStable(hits, func(i, j int) bool {
		if gi, gj := grab(hits[i]), grab(hits[j]); math.Abs(gi-gj) > 1e-3 {
			return gi < gj
		}
		return hits[i].Kind > hits[j].Kind
	})
	if len(hits) > 1 {
		if i := e.padTrackAt(hits[0], hits); i > 0 && math.Abs(grab(hits[i])-grab(hits[0])) <= 1e-3 {
			hits[0], hits[i] = hits[i], hits[0]
		}
	}
	return hits
}

// Question is the selection question being asked: what the status bar
// names and the object to highlight.
func (e *Editor) Question() (label string, r Ref, ok bool) {
	q := e.question
	if q == nil {
		return "", Ref{}, false
	}
	h := q.cands[q.idx]
	return e.candidateLabel(h.Ref), h.Ref, true
}

// candidateLabel names an object in the question: Eagle's label where
// known (ObjectLabel), else Beagle's (the kind of object and its name).
func (e *Editor) candidateLabel(r Ref) string {
	if l := e.ObjectLabel(r); l != "" {
		return l
	}
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		if n, ok := r.Owner.(*eagle.Net); ok {
			return "Net: " + n.Name
		}
		return fmt.Sprintf("Wire: layer %d", o.Layer)
	case *eagle.Text:
		return "Text: " + o.Text
	case *eagle.Label:
		if n, ok := r.Owner.(*eagle.Net); ok {
			return "Label: " + n.Name
		}
	case *eagle.Junction:
		if n, ok := r.Owner.(*eagle.Net); ok {
			return "Junction: " + n.Name
		}
	}
	return fmt.Sprintf("%T", r.Obj)[len("*eagle."):]
}

// questionPrompt is the status bar's question.
func (e *Editor) questionPrompt() string {
	l, _, ok := e.Question()
	if !ok {
		return ""
	}
	q := "Select '" + l + "'? (left=yes, right=next, ESC=cancel)"
	if _, ok := e.question.cands[e.question.idx].Ref.Obj.(highlightedSet); ok {
		q = "Select highlighted object? (left=yes, right=next, ESC=cancel)"
	}
	if c, ok := e.active.(*signalCmd); ok && c.first != nil {
		// SIGNAL part way: Eagle's question, then its prompt.
		q += " " + c.StatusPrompt(e)
	}
	return q
}

// Asking reports whether the selection question is up (a right click then
// offers the next object instead of opening a context menu).
func (e *Editor) Asking() bool { return e.question != nil }

// highlightedSet stands for the objects PASTE just placed in the idle
// question: Eagle 9.6.1 offers "highlighted object" first, then the
// objects in reach one by one.
type highlightedSet struct{}

// inGroup reports whether an object, or the element or signal it belongs
// to (wires PASTE placed may be joined into new ones), is in the group.
func (e *Editor) inGroup(r Ref) bool {
	for _, g := range e.Group {
		if g.Obj == r.Obj || (r.Owner != nil && (g.Obj == r.Owner || g.Owner == r.Owner)) {
			return true
		}
	}
	return false
}

// anyInGroup reports whether one of the hits is in the group.
func (e *Editor) anyInGroup(hs []Hit) bool {
	for _, h := range hs {
		if e.inGroup(h.Ref) {
			return true
		}
	}
	return false
}
