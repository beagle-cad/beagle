package autoroute

import (
	"fmt"
	"math"
	"os"
)

var ripDebug = os.Getenv("RIPDEBUG") != ""

// txOp is a lay (or unlay) recorded to be undone.
type txOp struct {
	rt  *route
	lay bool
}

// classicRipup is ripup and retry as Eagle describes it: a connection
// that can't be routed goes through the fewest other tracks, which are
// ripped up and routed again, recursively up to mnRipupLevel deep; if
// that fails everything is put back as it was.
func (r *router) classicRipup(c *costs) {
	r.hist = make([]int32, 2*len(r.layers)*r.g.cells())
	r.vhist = make([]int32, r.g.cells())
	for _, s := range r.signals {
		if !r.selected[s] {
			continue
		}
		for r.pieces(s) > 1 {
			if rt := r.connect(s, r.smallestPiece(s), -1, c, false, 0); rt != nil {
				r.lay(rt)
				continue
			}
			var log []txOp
			r.txn = &log
			steps := 0
			ok := r.ripupSignal(s, c, 0, map[*signal]bool{s: true}, &steps)
			r.txn = nil
			if !ok {
				for i := len(log) - 1; i >= 0; i-- {
					if log[i].lay {
						r.unlay(log[i].rt)
					} else {
						r.lay(log[i].rt)
					}
				}
				break
			}
		}
	}
	r.pres = 0
}

// ripupSignal routes the missing pieces of a signal, ripping up others in
// the way. locked are the signals of this ripup that may not be ripped.
func (r *router) ripupSignal(s *signal, c *costs, level int, locked map[*signal]bool, steps *int) bool {
	for r.pieces(s) > 1 {
		from := r.smallestPiece(s)
		if rt := r.connect(s, from, -1, c, false, 0); rt != nil {
			r.lay(rt)
			continue
		}
		*steps++
		if float64(level) >= float64(c.ripupLevel)*r.strat.LevelScale || *steps > r.params.Int("Route", "mnRipupSteps") {
			return false
		}
		r.pres = r.strat.SoftBase * r.strat.RipPrice
		rt := r.connect(s, from, -1, c, true, 0)
		r.pres = 0
		if rt == nil {
			return false
		}
		r.lay(rt)
		var victims []*route
		for _, v := range r.conflicts() {
			if v.sig != s {
				victims = append(victims, v)
			}
		}
		lock := map[*signal]bool{}
		for k := range locked {
			lock[k] = true
		}
		for _, v := range victims {
			if locked[v.sig] {
				return false
			}
		}
		var again []*signal
		seen := map[*signal]bool{}
		for _, v := range victims {
			if !v.laid {
				continue
			}
			for _, x := range r.cascade(v) {
				r.unlay(x)
				r.ripups++
			}
			if !seen[v.sig] {
				seen[v.sig] = true
				again = append(again, v.sig)
			}
		}
		lock[s] = true
		for _, v := range again {
			if !r.ripupSignal(v, c, level+1, lock, steps) {
				return false
			}
		}
	}
	return true
}

// eagleRipup is ripup and retry as Eagle's manual describes it, run as
// soon as a connection of signal s can't be laid: the connection takes the
// path through the fewest other tracks; if no more than mnRipupLevel are
// in the way they are ripped up and laid again in turn. Each one that
// can't be laid starts a ripup of its own, at most mnRipupSteps of them,
// and at most mnRipupTotal connections may be open at once. Past a limit,
// everything goes back to how it was and the connection stays unrouted.
func (r *router) eagleRipup(s *signal, c *costs) bool {
	var log []txOp
	r.txn = &log
	defer func() { r.txn = nil }()
	level := c.ripupLevel
	stepsMax := r.params.Int("Route", "mnRipupSteps")
	totalMax := r.params.Int("Route", "mnRipupTotal")
	pending := []*signal{s}
	queued := map[*signal]bool{s: true}
	// How many pieces each signal of the ripup must come back to: with
	// Strategy.RipupRestore a ripped signal only has to be as connected as
	// before it was ripped (not also join what was open already, such as
	// a pin nobody can reach), and the failed connection's signal one
	// piece fewer. Else every signal must end in one piece.
	want := map[*signal]int{s: 1}
	if r.strat.RipupRestore && !r.strat.RestoreVictimsOnly {
		want[s] = r.pieces(s) - 1
	}
	if r.strat.RipLock > 0 {
		r.locked = map[int32]bool{}
		defer func() { r.locked = nil }()
	}
	if r.strat.RipHist > 0 {
		r.ripCount = map[int32]int{}
		defer func() { r.ripCount = nil }()
	}
	steps := 0
	var marked []int
	if c.avoid > 0 && r.strat.Avoid {
		if r.avoided == nil {
			r.avoided = make([]uint8, len(r.layers)*r.g.cells())
		}
		defer func() {
			for _, i := range marked {
				r.avoided[i] = 0
			}
		}()
	}
	fail := func(why string) bool {
		if ripDebug {
			fmt.Printf("ripup %s failed: %s (steps %d, ripups %d, open %d)\n", s.src.Name, why, steps, len(log), len(pending))
		}
		for i := len(log) - 1; i >= 0; i-- {
			if log[i].lay {
				r.unlay(log[i].rt)
			} else {
				r.lay(log[i].rt)
			}
		}
		return false
	}
	open := func() int {
		n := 0
		for x := range queued {
			n += max(0, r.pieces(x)-max(want[x], 1))
		}
		return n
	}
	// Pieces of the failed connection's signal that have no path even
	// through other tracks (a pad whose only grid cell is blocked, e.g. a
	// connector pin past the board edge): Eagle leaves that connection
	// unrouted and routes the signal's others; so does Beagle with
	// Strategy.DeadPieces, instead of giving up on the whole signal.
	dead := map[*term]bool{}
	for len(pending) > 0 {
		t := pending[0]
		pending = pending[1:]
		delete(queued, t)
	pieces:
		for r.pieces(t) > max(want[t], 1) {
			from := r.livePiece(t, dead)
			if from < 0 {
				break // only unreachable pieces are left
			}
			if rt := r.connect(t, from, -1, c, false, 0); rt != nil {
				r.lay(rt)
				continue
			}
			steps++
			if steps > stepsMax {
				return fail("steps")
			}
			// The forced path, through the fewest other tracks: with
			// RipEntry, a path past mnRipupLevel tracks is searched again
			// with each track crossed priced higher (RipRetry times x4).
			var rt *route
			var victims []*route
			for try := 0; ; try++ {
				r.pres = r.strat.SoftBase * r.strat.RipPrice
				r.ripMul = math.Pow(4, float64(try))
				rt = r.connect(t, from, -1, c, true, 0)
				r.pres, r.ripMul = 0, 1
				if rt == nil {
					if r.strat.DeadPieces && (t == s || r.strat.DeadVictims) {
						for _, tm := range t.terms {
							if tm.pad && r.pieceOf(tm) == from {
								dead[tm] = true
							}
						}
						continue pieces
					}
					return fail("no path for " + t.src.Name)
				}
				r.lay(rt)
				victims = victims[:0]
				for _, v := range r.conflicts() {
					if v.sig != t && v.laid {
						victims = append(victims, v)
					}
				}
				if ripDebug {
					var names []string
					for _, v := range victims {
						names = append(names, fmt.Sprintf("%s(%d steps)", v.sig.src.Name, len(v.path)))
					}
					a, b := r.g.pt(rt.path[0].cell), r.g.pt(rt.path[len(rt.path)-1].cell)
					fmt.Printf("forced %s (%.2f %.2f)-(%.2f %.2f) %d steps through %v\n", t.src.Name, a.X, a.Y, b.X, b.Y, len(rt.path), names)
					seen := map[int32]bool{}
					for i, st := range rt.path {
						for _, o := range t.class.route[st.li].owners(st.cell) {
							if o != t.id && !seen[o] {
								seen[o] = true
								p := r.g.pt(st.cell)
								name := fmt.Sprint(o)
								for _, x := range r.signals {
									if x.id == o {
										name = x.src.Name
									}
								}
								fmt.Printf("    step %d L%d (%.2f %.2f) in %s\n", i, st.li, p.X, p.Y, name)
							}
						}
						if i > 0 && rt.path[i-1].cell == st.cell && t.class.vroute.blocks(st.cell, t.id) {
							p := r.g.pt(st.cell)
							fmt.Printf("    step %d via (%.2f %.2f) blocked by %v\n", i, p.X, p.Y, t.class.vroute.owners(st.cell))
						}
					}
				}
				if n := r.inWay(victims); n < level || n == level && !r.strat.LevelStrict {
					break
				}
				if r.strat.RipEntry == 0 || try >= r.strat.RipRetry {
					sigs := map[*signal]bool{}
					for _, v := range victims {
						sigs[v.sig] = true
					}
					return fail(fmt.Sprintf("level %d (%d signals)", len(victims), len(sigs)))
				}
				r.unlay(rt)
			}
			if r.strat.RipLock == 2 || r.strat.RipLock == 1 && t == s {
				r.locked[t.id] = true
			}
			r.maxLevel = max(r.maxLevel, r.inWay(victims))
			for _, v := range victims {
				if !v.laid {
					continue
				}
				if _, ok := want[v.sig]; !ok {
					want[v.sig] = 1
					if r.strat.RipupRestore {
						want[v.sig] = r.pieces(v.sig)
					}
				}
				if r.ripCount != nil {
					r.ripCount[v.sig.id]++
				}
				for _, x := range r.cascade(v) {
					r.unlay(x)
					r.ripups++
					if c.avoid > 0 && r.strat.Avoid {
						n := r.g.cells()
						for _, st := range x.path {
							i := st.li*n + st.cell
							if r.avoided[i] == 0 {
								marked = append(marked, i)
							}
							if r.avoided[i] < 255 {
								r.avoided[i]++
							}
						}
					}
				}
				if !queued[v.sig] {
					queued[v.sig] = true
					pending = append(pending, v.sig)
				}
			}
			if n := open() + r.pieces(t) - 1; n > totalMax {
				return fail("total")
			} else {
				r.maxTotal = max(r.maxTotal, n)
			}
		}
	}
	return true
}

// inWay is what mnRipupLevel counts of a forced path's victims: the routes,
// or with Strategy.LevelSignals the signals they belong to (a multi-pin
// net crossed in several places counts once).
func (r *router) inWay(victims []*route) int {
	if !r.strat.LevelSignals {
		return len(victims)
	}
	sigs := map[*signal]bool{}
	for _, v := range victims {
		sigs[v.sig] = true
	}
	return len(sigs)
}

// livePiece is the smallest piece of a signal holding no dead terminal
// (-1: none).
func (r *router) livePiece(s *signal, dead map[*term]bool) int {
	if len(dead) == 0 {
		return r.smallestPiece(s)
	}
	gone := map[int]bool{}
	for tm := range dead {
		if tm.sig == s {
			gone[r.pieceOf(tm)] = true
		}
	}
	if len(gone) == 0 {
		return r.smallestPiece(s)
	}
	tc, rc := r.comps(s)
	size := map[int]int{}
	pads := map[int]bool{}
	for i, t := range s.terms {
		if t.pad && !gone[tc[i]] {
			pads[tc[i]] = true
		}
	}
	for li := range r.layers {
		for _, a := range s.tcover[li] {
			size[tc[a.t.index]]++
		}
		for _, rt := range s.rcover[li] {
			size[rc[rt]]++
		}
	}
	best, bn := -1, math.MaxInt
	for k := range pads {
		if size[k] < bn || size[k] == bn && k < best {
			best, bn = k, size[k]
		}
	}
	return best
}
