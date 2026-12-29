package autoroute

import (
	"sync"
	"sync/atomic"
)

// memGate holds variants back until their grids fit in memory: all of
// Eagle's variants run at once where memory allows, and the fine-grid ones
// (a gigabyte or more each on a large board) wait for others otherwise.
type memGate struct {
	mu           sync.Mutex
	cond         *sync.Cond
	used, budget uint64
}

func newMemGate(budget uint64) *memGate {
	m := &memGate{budget: budget}
	m.cond = sync.NewCond(&m.mu)
	return m
}

// acquire waits until w bytes fit (a variant alone always fits) or stop
// is set; it tells whether the bytes were taken.
func (m *memGate) acquire(w uint64, stop *atomic.Bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.used > 0 && m.used+w > m.budget {
		if stop.Load() {
			return false
		}
		m.cond.Wait()
	}
	m.used += w
	return true
}

func (m *memGate) release(w uint64) {
	m.mu.Lock()
	m.used -= w
	m.mu.Unlock()
	m.cond.Broadcast()
}

// memEstimate is about what a variant takes, in bytes, for a grid of
// cells on nl layers with classes net classes: each class keeps zones for
// the layers, the diagonal midpoints and vias (6 bytes a cell, as much
// again for the owners of mixed cells), plus the per-cell arrays (measured
// on a large board: 1.47 GB of heap for 1.84 million cells, 6 classes).
func memEstimate(cells, nl, classes int) uint64 {
	perCell := classes*(4*nl+2)*12 + nl*20 + 40
	return uint64(cells) * uint64(perCell)
}

// wake lets waiting variants see that they were called off.
func (m *memGate) wake() { m.cond.Broadcast() }
