package autoroute

import (
	"sync"
	"sync/atomic"
	"time"

	"beagle/internal/geom"
)

// Live follows a routing job while its variants run, as Eagle's Routing
// Variants dialog and board window do: each variant's state and progress,
// and the tracks of one variant (the one selected in the dialog) for
// drawing. Stop calls the job off; variants that are running end as
// cancelled.
type Live struct {
	mu       sync.Mutex
	variants []VariantStatus
	// Watch is the variant whose tracks are published (-1: none).
	Watch  atomic.Int32
	tracks atomic.Pointer[Tracks]
	Stop   atomic.Bool
	done   atomic.Bool
}

// NewLive returns a Live watching the first variant.
func NewLive() *Live {
	l := &Live{}
	return l
}

// VariantState is where a variant is.
type VariantState int

const (
	Waiting VariantState = iota
	Running
	Completed
	Cancelled
)

func (s VariantState) String() string {
	return [...]string{"waiting", "running", "completed", "cancelled"}[s]
}

// VariantStatus is one line of the variants list.
type VariantStatus struct {
	Name        string
	State       VariantState
	Pass        string  // the pass running (or the last one)
	Percent     float64 // connections routed
	Vias        int
	Connections int
	Unrouted    int
	TopRouter   bool
}

// Tracks are a variant's routes at one moment, for display.
type Tracks struct {
	Variant int
	Wires   []LiveWire
	Vias    []LiveVia
}

// LiveVia is a via, with its diameter and drill (mm), drawn as a via.
type LiveVia struct {
	At         geom.Pt
	Dia, Drill float64
}

// LiveWire is one straight piece of track.
type LiveWire struct {
	Layer int
	A, B  geom.Pt
	Width float64
}

// Variants returns a copy of the variants' states.
func (l *Live) Variants() []VariantStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]VariantStatus(nil), l.variants...)
}

// Tracks returns the latest tracks of the watched variant (nil if none
// were published yet).
func (l *Live) Tracks() *Tracks { return l.tracks.Load() }

// Done reports whether the job has finished.
func (l *Live) Done() bool { return l.done.Load() }

// Preset lists a job's variants as waiting before it starts.
func (l *Live) Preset(strats []Strategy) {
	names := make([]string, len(strats))
	for i, s := range strats {
		names[i] = s.Name
	}
	l.start(names)
	for i, s := range strats {
		l.set(i, func(v *VariantStatus) { v.TopRouter = s.TopRouter })
	}
}

func (l *Live) start(names []string) {
	l.mu.Lock()
	l.variants = make([]VariantStatus, len(names))
	for i, n := range names {
		l.variants[i] = VariantStatus{Name: n}
	}
	l.mu.Unlock()
}

func (l *Live) set(i int, f func(*VariantStatus)) {
	l.mu.Lock()
	if i < len(l.variants) {
		f(&l.variants[i])
	}
	l.mu.Unlock()
}

// publish reports a variant's progress (at most a few times a second
// unless forced) and, if it is watched, its tracks.
func (r *router) publish(force bool) {
	l := r.live
	if l == nil || (!force && time.Since(r.lastPub) < 250*time.Millisecond) {
		return
	}
	r.lastPub = time.Now()
	n := r.stats.Connections
	un := r.unrouted()
	pct := 100.0
	if n > 0 {
		pct = 100 * float64(n-un) / float64(n)
		pct = max(0, min(100, pct))
	}
	vias := r.vias()
	l.set(r.index, func(v *VariantStatus) {
		v.State, v.Pass, v.Percent, v.Vias, v.Connections, v.Unrouted = Running, r.pass, pct, vias, n, un
	})
	if int(l.Watch.Load()) != r.index {
		return
	}
	t := &Tracks{Variant: r.index}
	for _, s := range r.signals {
		w, dia, drill := 0.0, 0.0, 0.0
		if s.class != nil {
			w, dia, drill = s.class.width, s.class.dia, s.class.drill
		}
		for _, rt := range s.routes {
			segs, vs := r.geometry(rt)
			rw := w
			if rt.cls != nil {
				rw = rt.cls.width // laid at another class's width (Strategy.TopNarrow)
			}
			for _, sg := range segs {
				t.Wires = append(t.Wires, LiveWire{Layer: r.layers[sg.li], A: sg.a, B: sg.b, Width: rw})
			}
			for _, v := range vs {
				t.Vias = append(t.Vias, LiveVia{At: v, Dia: dia, Drill: drill})
			}
		}
	}
	l.tracks.Store(t)
}
