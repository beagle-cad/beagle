package editor

import (
	"errors"
	"strconv"

	"beagle/internal/autoroute"
)

// AutorouteJob is an autorouter run in the background, as Eagle's
// Routing Variants dialog follows it: the variants route in parallel
// while the user watches, then one of them is put on the board (End Job)
// or the job is cancelled.
type AutorouteJob struct {
	Live    *autoroute.Live
	e       *Editor
	done    chan struct{}
	ev      *autoroute.Evaluation
	err     error
	start   func()
	started bool
	// The variants, editable until Start (Routing Variants' >>), and the
	// board's parameters they start from.
	strats []autoroute.Strategy
	params *autoroute.Params
}

// StartAutoroute starts routing the named signals (all if none) with the
// board's parameters, at most threads variants at once (0: one per CPU).
func (e *Editor) StartAutoroute(signals []string, threads int) (*AutorouteJob, error) {
	if e.File == nil || e.File.Drawing.Board == nil {
		return nil, errors.New("AUTO: only in a board")
	}
	j, err := e.PrepareAutoroute(signals, threads)
	if err != nil {
		return nil, err
	}
	j.Start()
	return j, nil
}

// PrepareAutoroute makes a job whose variants wait for Start (Eagle's
// Routing Variants dialog lists them as waiting until Start is clicked).
func (e *Editor) PrepareAutoroute(signals []string, threads int) (*AutorouteJob, error) {
	if e.File == nil || e.File.Drawing.Board == nil {
		return nil, errors.New("AUTO: only in a board")
	}
	j := &AutorouteJob{Live: autoroute.NewLive(), e: e, done: make(chan struct{})}
	j.params = autoroute.FromBoard(e.File.Drawing.Board).WithDefaults()
	j.strats = append([]autoroute.Strategy(nil), AutorouteStrategies...)
	if len(j.strats) == 0 {
		j.strats = autoroute.BoardVariants(e.File)
	}
	j.Live.Preset(j.strats)
	j.start = func() {
		opt := autoroute.Options{Signals: signals, Strategies: j.strats, Live: j.Live, Threads: threads, Retries: e.AutorouteRetries()}
		go func() {
			defer close(j.done)
			j.ev, j.err = autoroute.Evaluate(e.File, opt)
		}()
	}
	return j, nil
}

// VariantParams is variant i's parameter set as the Routing Variants
// dialog shows it: its own, or the board's with the variant's routing grid
// and outer layers' directions.
func (j *AutorouteJob) VariantParams(i int) *autoroute.Params {
	if i < 0 || i >= len(j.strats) {
		return nil
	}
	s := j.strats[i]
	if s.Params != nil {
		return s.Params
	}
	p := j.params.Clone()
	if s.GridMM > 0 {
		// In mm for the metric grids, as Eagle's job (synth-base_00.job:
		// "0.5mm"), in mil for the others ("25mil").
		if s.GridMetric {
			p.Set("Default", "RoutingGrid", strconv.FormatFloat(s.GridMM, 'f', -1, 64)+"mm")
		} else {
			p.Set("Default", "RoutingGrid", strconv.FormatFloat(s.GridMM/0.0254, 'f', -1, 64)+"mil")
		}
	}
	if d := s.OuterDirs; len(d) == 2 {
		p.Set("Default", "PrefDir.1", d[:1])
		p.Set("Default", "PrefDir.16", d[1:])
	}
	return p
}

// SetVariantParams gives variant i its own parameters (before Start).
func (j *AutorouteJob) SetVariantParams(i int, p *autoroute.Params) {
	if j.started || i < 0 || i >= len(j.strats) {
		return
	}
	s := &j.strats[i]
	s.Params, s.OuterDirs, s.GridMM = p, "", p.Grid()
}

// DuplicateVariant adds a copy of variant i after the last (Routing
// Variants' Duplicate, before Start).
func (j *AutorouteJob) DuplicateVariant(i int) {
	if j.started || i < 0 || i >= len(j.strats) {
		return
	}
	s := j.strats[i]
	if s.Params != nil {
		s.Params = s.Params.Clone()
	}
	j.strats = append(j.strats, s)
	j.Live.Preset(j.strats)
}

// DeleteVariant removes variant i (Routing Variants' Delete, before
// Start); the last one stays.
func (j *AutorouteJob) DeleteVariant(i int) {
	if j.started || i < 0 || i >= len(j.strats) || len(j.strats) == 1 {
		return
	}
	j.strats = append(j.strats[:i], j.strats[i+1:]...)
	j.Live.Preset(j.strats)
}

// Start starts the variants routing (once).
func (j *AutorouteJob) Start() {
	if !j.started {
		j.started = true
		j.start()
	}
}

// Started reports whether Start was called.
func (j *AutorouteJob) Started() bool { return j.started }

// Running reports whether variants are still routing.
func (j *AutorouteJob) Running() bool {
	if !j.started {
		return false
	}
	select {
	case <-j.done:
		return false
	default:
		return true
	}
}

// Stop calls off the variants still running (completed ones stay).
func (j *AutorouteJob) Stop() { j.Live.Stop.Store(true) }

// Wait waits for the job to end (a job never started has nothing to wait
// for).
func (j *AutorouteJob) Wait() error {
	if !j.started {
		return nil
	}
	<-j.done
	return j.err
}

// Finish ends the job with variant i on the board (one undo step); with
// i < 0 the best variant is taken. Running variants are stopped first.
func (j *AutorouteJob) Finish(i int) error {
	j.Stop()
	if err := j.Wait(); err != nil {
		return err
	}
	if j.ev == nil {
		return nil // nothing to route
	}
	vs := j.ev.Variants()
	if i < 0 || i >= len(vs) || vs[i].Cancelled {
		i = j.ev.Best()
	}
	if vs[i].Cancelled {
		return errors.New("AUTO: no variant finished")
	}
	j.e.ApplyAutoroute(j.ev, i)
	return nil
}

// Best is the variant Finish(-1) puts on the board, once the job has
// ended (-1 before, or when there was nothing to route).
func (j *AutorouteJob) Best() int {
	if j.Running() || j.ev == nil {
		return -1
	}
	return j.ev.Best()
}

// Cancel stops the job and leaves the board unchanged.
func (j *AutorouteJob) Cancel() {
	j.Stop()
	j.Wait()
}
