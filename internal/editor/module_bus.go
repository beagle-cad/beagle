package editor

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/hier"
)

// Bus ports: a port named like a simple bus ("D[0..7]") connects to busses
// only. BUS connects to it at a wire's end (not where a bus wire merely
// passes over it); NET doesn't connect to it. The bus segment gets a
// portref, and moving the instance drags the bus wires ending there.

// sheetSegments returns the segments of a sheet's nets and busses.
func sheetSegments(sh *eagle.Sheet) []*eagle.Segment {
	var out []*eagle.Segment
	if sh == nil {
		return nil
	}
	if sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			out = append(out, n.Segments...)
		}
	}
	if sh.Busses != nil {
		for _, b := range sh.Busses.Buses {
			out = append(out, b.Segments...)
		}
	}
	return out
}

// dropPortrefsIn removes the portrefs for which drop is true from the
// nets and busses of a sheet.
func dropPortrefsIn(sh *eagle.Sheet, drop func(*eagle.Portref) bool) {
	for _, seg := range sheetSegments(sh) {
		items := seg.Items[:0]
		for _, it := range seg.Items {
			if pr, ok := it.(*eagle.Portref); ok && drop(pr) {
				continue
			}
			items = append(items, it)
		}
		seg.Items = items
	}
}

// busPortAt finds a bus port's connection point at p on the current sheet.
func (e *Editor) busPortAt(p geom.Pt) (pinHit, bool) {
	for _, mi := range e.sheetModuleinsts() {
		for _, c := range e.moduleinstPorts(mi) {
			if hier.IsBusPort(c.name) && c.at.Eq(p, 1e-6) {
				return pinHit{portMark + mi.Name, "", c.name, c.at}, true
			}
		}
	}
	return pinHit{}, false
}

// busPorts are the connection points of an instance's bus ports.
func (e *Editor) busPorts(mi *eagle.Moduleinst) []connPoint {
	var out []connPoint
	for _, c := range e.moduleinstPorts(mi) {
		if hier.IsBusPort(c.name) {
			out = append(out, c)
		}
	}
	return out
}

// dragBusWires moves the ends of bus wires (and bus junctions) at the old
// positions of bus ports to their new ones.
func (e *Editor) dragBusWires(before, after []connPoint) {
	sh := e.sheet()
	if sh == nil || sh.Busses == nil || len(before) == 0 || len(before) != len(after) {
		return
	}
	moveEnd := func(x, y *eagle.Coord) {
		p := pt(*x, *y)
		for i, c := range before {
			if p.Eq(c.at, 1e-6) {
				*x, *y = coord(after[i].at.X), coord(after[i].at.Y)
				return
			}
		}
	}
	for _, b := range sh.Busses.Buses {
		for _, s := range b.Segments {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					moveEnd(&o.X1, &o.Y1)
					moveEnd(&o.X2, &o.Y2)
				case *eagle.Junction:
					moveEnd(&o.X, &o.Y)
				}
			}
		}
	}
}
