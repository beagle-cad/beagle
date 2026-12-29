package autoroute

import (
	"beagle/internal/eagle"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Strategy holds the router's own tuning, beyond Eagle's parameters. The
// router can run several strategies at once and keep the best result
// (Eagle runs its variants in parallel, too).
type Strategy struct {
	Name       string
	Order      string // connection order: "short" (shortest first) or "long"
	Hug        bool   // apply cfHugging
	HugPref    bool   // with Hug: cfHugging only on steps along the layer's preferred direction
	HugRipup   bool   // with Hug: cfHugging only while a ripup lays tracks again
	HugDirOnly bool   // with Hug: only on layers with a direction (| or -)
	// with Hug: running beside other tracks counts, not beside pads and other
	// fixed copper
	HugTracks bool
	HugScale  float64 // with Hug: factor on cfHugging (0: 1)
	// with Hug: cfHugging only where other copper is closed within this many
	// steps beside the step (0: everywhere)
	HugNear int
	// with Hug: every Route price this many times and cfHugging 1, hugging only
	// breaking ties (0, 1: off)
	HugTie    int32
	PadImpact float64 // reach of cfPadImpact/cfSmdImpact around pads, in grid steps
	// cfPadImpact/cfSmdImpact only beside a pad, across the layer's direction,
	// this many grid steps out (0: all around, PadImpact)
	PadAcross float64
	// with PadAcross, on layers without a direction: 0 no pad impact, 1 all
	// around (PadImpact)
	PadAcrossAny int
	// with PadAcross: 0 the band across the layer's direction, 1 the band along
	// it, 2 the corners (around the pad, not in line with it)
	PadBand int
	// cfPadImpact/cfSmdImpact only on 45 degree steps near a pad (PadImpact
	// steps all around; PadAcross 0)
	PadDiag bool
	// cfPadImpact as a bonus on cells in line with a pad along the layer's
	// direction, this many steps out (replaces the cost around pads)
	PadAlong    float64
	PadCentre   bool // tracks start and end at a pad's centre cell, not anywhere on its copper
	PadCentreTH bool // PadCentre for through-hole pads only (SMDs: anywhere on their copper)
	// a track may run anywhere deep enough in its own pad (half a track width
	// in), whatever other copper's zones say there
	PadInside bool
	// a step out of a cell of the track's own pad costs only the step (no
	// direction, turn or pad price)
	PadExitFree    bool
	PadCentreNoBus bool // PadCentre not in the Busses pass (its pairs end anywhere on the pads)
	// PadCentre only for the pad a search starts from; it may end anywhere on a
	// pad
	PadCentreStart bool
	// the search starts and ends anywhere on a pad's copper; the track then runs
	// on inside the pad to its centre's cell (Eagle's tracks meet pads there)
	PadCentreExtend bool
	// a pad cell is a search's start or goal only where the stub from it to the
	// pad's origin (laid at the track's width) clears other signals' tracks
	StubClear bool
	// a search's first step against the layer's direction (or 45 degrees) pays
	// cfPadImpact
	StartPref bool
	// a search may start with a via where it starts on a routed track (a
	// T-junction on a via), as Eagle's do
	StartVia bool
	// a search may start with a via at an existing wire's end (a top and a
	// bottom wire whose via RIPUP took)
	WireStartVia bool
	// the search queue starts at the lowest start estimate (not the first
	// start's): a correct best-first order from many starts
	QueueBase bool
	// after the passes, route pad to pad the connections split polygons leave
	// open (a Beagle helper; Eagle leaves them)
	PourRepair bool
	// copper without a contact (a wire whose via RIPUP took) is a piece to join
	// like any other, as Eagle's ratsnest takes it
	StrayPieces bool
	DiagNonPref bool // diagonal steps also cost cfNonPref on - and | layers
	// with DiagNonPref: the first 45 degree step after another direction is free
	// of cfNonPref (a jog round a via)
	DiagJog          bool
	DiagNonPrefScale float64 // with DiagNonPref: factor on that cfNonPref (0: 1)
	SoftBase         int32   // negotiation: price of a contested cell in the first round
	HistStep         int32   // negotiation: rise of a contested cell's price per round
	Rounds           int     // negotiation rounds per mnRipupLevel
	Ripup            bool    // run ripup and retry (negotiation) at all
	BusFactor        float64 // Busses: allowed cost over a straight track
	TopFactor        float64 // TopRouter: allowed cost over a straight track
	// TopRouter as Beagle's own pass, not Eagle's: a via-free grid search,
	// connection by connection (the default is Eagle's: TopWhole, TopOrder bbox,
	// TopFactor 5, TopFree and TopRip 2; see topEagle)
	TopBeagle bool
	TopWhole  bool // TopRouter: a signal is laid whole or not at all (as Eagle)
	// TopRouter with TopWhole: a connection on the first layer (Top) if it finds
	// a way there, else on any
	TopLayer1 bool
	// TopRouter with TopLayer1: Top unless its way costs more than this many
	// times the other layers' (default 1.2; 0 with TopLayer1: Top whenever it
	// has a way; below 0: any layer, as the search finds it)
	TopLayer1K float64
	TopDiag    float64 // TopRouter with TopWhole: a diagonal step costs this many straight steps more
	TopGrid    bool    // TopRouter: grid tracks, not pulled tight (TopFree off)
	// TopRouter: the topological router (topo.go) in place of the grid search
	// pulled tight (opt-in: its tracks are further from Eagle's than the grid
	// search's)
	TopTopo bool
	// TopRouter with TopTopo: a connection from any terminal of one piece to any
	// of the other, not the airwire's two
	TopPieces bool
	TopNoPush bool // TopRouter with TopTopo: a track never moves the tracks laid before it
	// TopRouter variant on half the pitch, not a quarter (set when every signal
	// is of net class 0, as Eagle's)
	TopHalf bool
	// TopRouter variant: half the pitch when its TopRouter pass lays every
	// connection on the quarter (the default is Eagle's rule: half when every
	// signal is of net class 0)
	TopGridPass bool
	TopQuarter  bool // TopRouter variant: a quarter of the pitch always (TopHalf never set)
	// TopRouter: every signal at net class 0's width and clearance, as Eagle's
	// (the Route pass lays them at their own)
	TopNarrow bool
	// TopRouter with TopWhole: a connection with no way may take up the tracks
	// of this many other signals, kept when they find their way again
	TopRip  int
	TopFree bool // TopRouter with TopWhole: gridless tracks, pulled tight (taut.go)
	// TopRouter with TopWhole: signal order: "" first connection's place,
	// "length" shortest airwires in all first, "conns" fewest connections first
	TopOrder   string
	ViaScale   float64 // factor on cfVia
	PresGrowth float64 // negotiation: price growth per round (<= 1: linear)
	HWeight    float64 // weight of the search's estimate (> 1 is faster, less exact)
	RipupMode  string  // "negotiate" or "classic" (ripup with backtracking)
	// more rounds of ripup and optimizing while connections are missing (only
	// with Retries)
	Retry int
	// extra whole attempts while connections are left (reruns, then families);
	// 0: one attempt, as Eagle
	Retries          int
	ChangeDirPerTurn bool    // cfChangeDir per turn, not per 45 degrees
	Seed             int64   // nonzero: shuffle the connection order a little
	RipPrice         int32   // classic ripup: price of crossing a track, in SoftBase
	LevelScale       float64 // classic ripup: factor on mnRipupLevel
	GridDiv          int     // divide the routing grid by this
	GridMul          int     // multiply the routing grid by this
	GridMM           float64 // routing grid in mm (0: the board's choice)
	GridMetric       bool    // the grid is one of the metric ones (Eagle writes it in mm)
	OuterDirs        string  // preferred directions of layers 1 and 16, as "|-" (Eagle's variants)
	NonPrefScale     float64 // factor on cfNonPref (0: 1)
	Detour           float64 // a search gives up beyond this factor on its estimate (0: never)...
	DetourMM         float64 // ...plus this much track and two vias
	// search one state per cell, the direction taken from the parent
	// (Eagle-like, 9x fewer states)
	CellState bool
	// with CellState: a state per cell and axis (direction mod 4), not one per
	// cell
	CellAxis    bool
	BusCellAxis bool // with CellState: CellAxis in the Busses pass only
	// a turn through a via pays cfChangeDir (Eagle: with cfVia 0 it keeps an L's
	// one via; at cfChangeDir 0 it lays Z shapes too)
	ViaTurn bool
	// lengths in whole mils (cut), equal ones in the order of their signals in
	// the board file (Eagle)
	TieFileOrder bool
	// a signal's connections in Prim order from its smallest-x+y pad, each in
	// the place of the shortest at or after it (Eagle's multi-pad order)
	EagleSeq  bool
	TopRouter bool // first pass TopRouter (Eagle's "Variant with TopRouter")
	// a signal's connections in Prim's order from its first contactref, in the
	// places the length order gave them
	PrimOrder  bool
	ClassOrder bool // net classes needing the most room (width + clearance) first, as Eagle
	Avoid      bool // cfAvoid: ripped tracks' cells cost more for the rest of the ripup
	BusPairs   bool // Busses: every aligned pair of a signal's pads, not only airwires
	// Busses: BusFactor applies to the cost of the straight track, pads' costs
	// included
	BusStraightCost bool
	// Busses: a track keeps within this many mm of its pads' line, at any cost
	// (0: BusFactor's cost limit)
	BusCorridor float64
	// Busses, with BusCorridor: each step off the pads' grid line costs this
	// many cfOrthStep
	BusLine float64
	// Busses: a pair laid takes up the shorter ones across it at a pad (vertical
	// against horizontal; of two as long the vertical counts longer); of a pad's
	// pairs to its right and above, the second laid takes up both; tracks run
	// pad to pad
	BusCorner bool
	// TopRouter (TopWhole): a signal's connections in this order ("short",
	// "long"; "": the airwires' tree's)
	TopConnOrder string
	// TopRouter (TopWhole): a connection that finds no way lets its piece join
	// any other piece of the signal
	TopAny bool
	// with Eagle's Busses or track shapes (BusCorner, StartCost, StartTie,
	// SearchBack): a variant that leaves 1 to this many connections routes again
	// without them and keeps the better result (0: never)
	EagleAlt      int
	eagleAltInner bool // the run inside EagleAlt
	// the search takes, of entries as dear, the top layer's first (Eagle's |-
	// and -| differ on through-hole boards; without it Beagle's are mirror
	// images)
	LayerTie bool
	// a search's start and goal cells on a pad cost their steps from the pad's
	// centre (as if the track ran from the centre), not nothing
	StartCost bool
	// of paths as dear the search takes the one whose ends lie nearest their
	// pads' centres (Eagle's tracks run on the pads' grid lines)
	StartTie bool
	// the search takes entries as dear in the order they came (first in, first
	// out), not the last first
	QueueFIFO bool
	// a search runs from the goal piece to the start piece (the track is the
	// same, found from its other end)
	SearchBack bool
	// Busses: pairs as long as each other in the order of these keys ("x", "y",
	// "-x", "-y": the pair's lower left end), not the signals'
	BusTies string
	// Busses, with BusCorridor: 1 or -1, a step off the line on that side
	// (higher or lower grid index) costs one more: equal ways go round the same
	// side
	BusSide int
	// Busses: a pair's track runs from one pad to the other, not to any copper
	// of the other's piece
	BusPadToPad bool
	// Busses: a short horizontal pair of two SMDs on a layer that is not "-"
	// goes on that layer (Eagle's nrf XL1)
	BusSmdShort bool
	// Busses: a short horizontal pair of a through pad and an smd goes on a "|"
	// layer, as two through pads
	BusMixedShort bool
	BusBothWays   bool // Busses: a pair that can't be laid from one end is tried from the other
	// overlapping pads of a signal split their shared cells by the nearer
	// centre, not the first listed
	PadOverlapNearest bool
	// Busses: a pair's "short" measure takes the pads' diameters (the smaller
	// side), not their extent along the pair
	BusShortMinDim bool
	// Busses: pairs may be two pads of one element (a module pin's hole and
	// castellated smd)
	BusSameElement bool
	// Busses: no pair with a pad lying in another pad of the signal (nrf: the
	// thermal vias in a QFN's exposed pad)
	BusInPad bool
	// Busses: a vertical through-pad pair shorter than three pad heights goes on
	// a "-" layer
	BusShortVert bool
	// eagle ripup: tracks that may not be ripped again: 1 the failed
	// connection's signal, 2 every signal laid by force in the ripup
	RipLock    int
	AvoidGrows bool // cfAvoid counts each time a cell was left by a ripped track
	// whole reruns of a variant that leaves connections (0: 2, negative: none),
	// the failed ones first
	Reruns    int
	RerunVary bool // reruns past the second also vary RipEntry and AvoidGrows
	RerunSeed bool // reruns past the second also shuffle the connection order a little
	// still failing after the reruns: start over without pad impact, with reruns
	// of its own
	RerunFamily bool
	// ripup: a forced path pays this many contested-cell prices for each other
	// signal it enters (0: price per cell)
	RipEntry float64
	// ripup with RipEntry: a forced path's via pays the entry price for each
	// signal it collides with
	ViaEntry bool
	// ripup with RipEntry: searches again, the entry price x4 each time, while
	// the forced path crosses more than mnRipupLevel tracks
	RipRetry int
	// Busses: pads line up when they snap to the same grid line (else within a
	// tolerance)
	BusSnap bool
	// ripup: a ripped signal need only be as connected as before, the failed one
	// gain one join
	RipupRestore       bool
	RestoreVictimsOnly bool // with RipupRestore: the failed connection's signal still must be made whole
	// ripup: a piece of the failed signal with no path at all is left, the
	// signal's others still routed
	DeadPieces bool
	// with DeadPieces: also for the signals the ripup took up (a pin no path
	// reaches, open before the ripup, does not fail it)
	DeadVictims  bool
	RipHistAfter int // with RipHist: only rips past this many of a signal count
	// ripup: entering a signal's track costs (1 + RipHist x the times the ripup
	// took that signal up already) the entry price, so two signals stop ripping
	// each other in turn
	RipHist float64
	// ripup: a forced path may put a via near routed vias' drills (ripping
	// them), not only near none
	SoftDrill bool
	// ripup: mnRipupLevel counts the signals in a forced path's way, not their
	// routes
	LevelSignals bool
	// ripup: a forced path needs fewer tracks in its way than mnRipupLevel
	// (Eagle rips nothing at mnRipupLevel 1)
	LevelStrict   bool
	RipCell       float64 // ripup with RipEntry: factor on the price per contested cell
	OptimizeFills bool    // each optimize pass also lays the connections still open
	// optimize the tracks of a signal left in pieces too (rejoin only what the
	// removal split)
	OptKeepOpen bool
	OptFillEach bool // optimize: after each track laid again, try the connections still open
	// optimize: the order routes are ripped and laid again: "" as laid, "vias"
	// most vias first, "cost" dearest first, "rev" last laid first;
	// "vias:Optimize2" that order up to that pass, as laid after
	OptOrder string
	// optimize: sweeps over the routes per pass (0, 1: one), again while one
	// improved
	OptSweeps    int
	OptSweepVias bool // with OptSweeps: the sweeps after the first only take routes that have vias
	// optimize: a route with vias the sweeps left is laid again through the
	// tracks of up to this many other signals, which are laid again too; kept
	// when all cost less
	OptRip int
	// optimize sweeps: a signal laid again with more vias than before goes back
	// as it was
	OptNoViaUp     bool
	OptNoViaUpFrom string // OptNoViaUp only from this pass on (by name: "Optimize3"; "": all)
	// optimize: the passes again from the Route pass's result in this order (as
	// OptOrder); the one with fewer vias is kept; only when the first leaves no
	// connection
	OptAlt string
	// OptAlt only on boards of fewer connections than this (0: all); the
	// optimize passes are 94% of a big board's time
	OptAltMax int
	// the optimize passes' result with the fewest vias (everything as connected)
	// is the one kept
	OptKeepBest bool
	OptRipPrice float64 // with OptRip: the price of entering another signal's track on the way
	// Params is the variant's own parameter set (edited in the Routing
	// Variants dialog); nil: the board's.
	Params *Params
}

// DefaultStrategy is the strategy AUTO uses.
func DefaultStrategy() Strategy {
	return Strategy{Name: "default", Order: "short", PadImpact: 2, SoftBase: 30, HistStep: 8, Rounds: 10,
		Ripup: true, BusFactor: 1.1, TopFactor: 1.5, ViaScale: 1, HWeight: 1, RipPrice: 10, LevelScale: 1}
}

// ParseStrategy reads "name" or "name:Field=value,Field=value" on top of the
// default strategy.
func ParseStrategy(s string) (Strategy, error) {
	st := DefaultStrategy()
	name, rest, ok := strings.Cut(s, ":")
	st.Name = name
	if !ok {
		return st, nil
	}
	if rest == "" {
		return st, nil
	}
	return st, st.Set(rest)
}

// eagleShapes tells whether a strategy lays Eagle's Busses or Eagle's track
// shapes (Strategy.EagleAlt).
func (st Strategy) eagleShapes() bool {
	return st.BusCorner || st.StartCost || st.StartTie || st.SearchBack
}

// Set changes fields of a strategy: "Field=value,Field=value".
func (st *Strategy) Set(rest string) error {
	v := reflect.ValueOf(st).Elem()
	for _, kv := range strings.Split(rest, ",") {
		k, val, _ := strings.Cut(kv, "=")
		f := v.FieldByNameFunc(func(n string) bool { return strings.EqualFold(n, strings.TrimSpace(k)) })
		if !f.IsValid() {
			return fmt.Errorf("strategy: no field %q", k)
		}
		var err error
		switch f.Kind() {
		case reflect.String:
			f.SetString(val)
		case reflect.Bool:
			var b bool
			b, err = strconv.ParseBool(val)
			f.SetBool(b)
		case reflect.Int, reflect.Int32, reflect.Int64:
			var n int64
			n, err = strconv.ParseInt(val, 10, 64)
			f.SetInt(n)
		case reflect.Float64:
			var x float64
			x, err = strconv.ParseFloat(val, 64)
			f.SetFloat(x)
		}
		if err != nil {
			return fmt.Errorf("strategy: %s: %v", k, err)
		}
	}
	return nil
}

// Portfolio is the set of strategies the router runs in parallel by
// default (twelve); the best result wins.
// No single strategy is best on all boards, and the variations in
// connection order alone change which connections end up unrouted
// (tools/arexp compares them).
func Portfolio() []Strategy {
	base := DefaultStrategy()
	base.RipupMode, base.Retry, base.PadImpact, base.DiagNonPref = "classic", 2, 4, true
	var out []Strategy
	add := func(name string, f func(s *Strategy)) {
		s := base
		s.Name = name
		f(&s)
		out = append(out, s)
	}
	add("pad4-diag", func(s *Strategy) {})
	add("pad4-diag-top20", func(s *Strategy) { s.TopFactor = 20 })
	add("pad4-diag-via2", func(s *Strategy) { s.ViaScale = 2 })
	add("pad4-diag-via05", func(s *Strategy) { s.ViaScale = 0.5 })
	add("pad4-diag-hug", func(s *Strategy) { s.Hug = true })
	add("pad4-diag-turn", func(s *Strategy) { s.ChangeDirPerTurn = true })
	add("pad4-diag-seed1", func(s *Strategy) { s.Seed = 1 })
	add("pad4-diag-grid2", func(s *Strategy) { s.GridMul = 2 })
	add("plain-grid4", func(s *Strategy) { s.PadImpact, s.DiagNonPref, s.GridMul = 2, false, 4 })
	add("pad6-diag", func(s *Strategy) { s.PadImpact = 6 })
	add("pad2", func(s *Strategy) { s.PadImpact, s.DiagNonPref = 2, false })
	add("pad2-top20", func(s *Strategy) { s.PadImpact, s.DiagNonPref, s.TopFactor = 2, false, 20 })
	return out
}

// EagleVariants are the variants Eagle routes for a board's settings
// (Efforts, AutoGrid): with Efforts 1 the grids 25, 12.5 and 6.25 mil,
// coarse first, each with the outer layers' directions |-, -| and **;
// Efforts 2 adds |*, -*, *| and *-. Efforts 0 is one variant with the
// board's own settings. Each variant uses Beagle's routing strategy.
func EagleVariants(p *Params) []Strategy { return EagleVariantsFor(p, false) }

// BoardVariants are Eagle's variants for a board: its parameters, and the
// grids in millimetres when the board's grid unit is metric.
func BoardVariants(f *eagle.File) []Strategy {
	metric := false
	if g := f.Drawing.Grid; g != nil {
		u := strings.ToLower(g.Unit.Or(""))
		metric = u == "mm" || u == "mic"
	}
	return EagleVariantsFor(FromBoard(f.Drawing.Board).WithDefaults(), metric)
}

// EagleVariantsFor are Eagle's variants for parameters; metric gives the
// grids in millimetres (Eagle: hexapod, whose grid unit is mm, routes Low
// on 0.5 and 0.25 mm instead of 25 and 12.5 mil).
func EagleVariantsFor(p *Params, metric bool) []Strategy {
	base := DefaultStrategy()
	// Twice cfVia, one cfChangeDir per turn and pad impact one step around
	// pads give about Eagle's vias and track length.
	// Ripup as Eagle's manual describes it, inline in the Route pass, leaves
	// fewer connections than "classic", which rips up after the pass, signal
	// by signal.
	base.RipupMode, base.Retry, base.PadImpact = "eagle", 2, 1
	base.ViaScale, base.ChangeDirPerTurn = 2, true
	// One search state per cell, as Eagle's two bytes per cell suggest:
	// four to five times as fast on fine grids, with about the same result.
	base.CellState = true
	// As Eagle on test boards (tools/arboard.py, tools/arcmp): Busses takes
	// any two pads of a signal lining up, keeping within about 3.2 mm of the
	// line; a 45 degree step on a | or - layer pays cfNonPref; cfAvoid grows
	// each time a ripped track leaves a cell. Reruns (with Retries only) are
	// shuffled past the second, as the same order tends to end the same way.
	base.BusPairs, base.BusCorridor, base.DiagNonPref = true, 3.3, true
	base.BusSnap = true
	base.Avoid, base.AvoidGrows = true, true
	base.Reruns, base.RerunSeed, base.RerunVary, base.RerunFamily = 6, true, true, true
	// Ripup as the manual words it: the forced path goes through the
	// fewest other tracks (priced per signal entered, not per cell), and
	// mnRipupLevel counts the signals in its way.
	base.RipEntry, base.RipCell, base.LevelSignals = 5, 0.1, true
	// A failed ripup leaves that connection, as the manual says, not the
	// whole signal: a pin past the board edge may have no path at all.
	base.DeadPieces = true
	// The same for the signals the ripup took up: a pin no path reaches
	// does not fail the ripup that lifted its signal.
	base.DeadVictims = true
	// The TopRouter pass is Eagle's (topEagle), not Beagle's own grid pass
	// (TopBeagle): it lays about the signals Eagle's lays, with fewer vias.
	// Its variant completes slightly fewer boards than with TopBeagle: here
	// Eagle's behaviour counts more than completion.
	// The optimize passes lay a track with vias again through up to three
	// other signals' tracks, which are laid again too, when that costs less
	// in all; on the test set this saves about a fifth of the vias. Entering
	// another signal's track is priced low (OptRipPrice 5, where the Route
	// pass's ripup has 300) so that the search takes a path through them
	// over a via.
	base.OptRip, base.OptRipPrice = 3, 5
	// Once everything is connected, an optimize sweep never lays a signal
	// again with more vias than it had: the passes' prices alone would trade
	// a via for fewer bends, which Eagle's result does not show.
	base.OptNoViaUp = true
	// The manual: signals are routed widest net class (width plus
	// clearance) first. Boards with a wide power class may route only so.
	base.ClassOrder = true
	// Eagle's Optimize passes also lay connections the Route pass left (its
	// .pro files' Routed row rises there, with 0 ripups).
	base.OptimizeFills = true
	// A forced path's via in other tracks' way pays the entry price for
	// each signal it hits: at one price per via place, forced paths drop
	// vias among four signals and cross 4 to 6 where Eagle crosses 1 or 2.
	base.ViaEntry = true
	// Eagle rips nothing at mnRipupLevel 1 and reports max. Level 1 at 2: a
	// forced path needs fewer tracks in its way than mnRipupLevel.
	base.LevelStrict = true
	// The manual: pads make good areas around them in the preferred
	// direction and bad ones across it. cfPadImpact only on the band
	// beside a pad across the layer's direction, 4 steps out (half a 100
	// mil pitch on 12.5 mil: the whole gap to the next pin), none on
	// layers without a direction. On the test set this routes more boards
	// and loses none, with fewer vias.
	base.PadAcross = 4
	// cfHugging (the Route pass: 3) only while a ripup lays tracks again,
	// which routes more boards of the test set and loses none. On every step
	// (Hug alone) it loses boards, and Eagle shows no hugging on test boards.
	// Only on layers with a direction: on ** it can cost a board its last
	// connection.
	base.Hug, base.HugRipup, base.HugDirOnly = true, true, true
	// The queue starts at the lowest start estimate, so that a search from
	// much copper is best first; from the first start's it can return paths
	// twice as dear.
	// PourRepair, a Beagle helper Eagle lacks, routes pad to pad the
	// connections a split polygon leaves open ("Polygons may have fallen
	// apart").
	base.QueueBase, base.PourRepair = true, true
	// Eagle's tracks meet pads at their centres; PadCentreExtend gets that
	// copper without narrowing the searches.
	base.PadCentreExtend = true
	// StubClear keeps a wide track's end off restrict areas, the board's
	// edge and other tracks; StrayPieces and WireStartVia join the wires
	// RIPUP leaves on hidden layers as Eagle does. Wide tracks into pads
	// near the edge stay unrouted, as Eagle leaves them.
	base.StubClear, base.StrayPieces, base.WireStartVia = true, true, true
	// Optimize: each pass sweeps the routes again while one got cheaper,
	// up to three times, the sweeps after the first only through routes
	// with vias, the open gaps tried after each. Nearly every sweep finds
	// something a little cheaper, so the limit is what ends them: five take
	// longer and save no vias over three, two leave more vias.
	base.OptSweeps, base.OptSweepVias = 3, true
	// Overlapping pads (a module's pins: hole and castellated SMD)
	// split their shared cells by the nearer centre, which Eagle's Busses
	// results on boards with such modules need.
	base.PadOverlapNearest = true
	// Busses pairs as long as each other go left to right, then bottom to
	// top: rows of identical parts nest only so, as Eagle's do. A
	// short hole-to-SMD pair goes on the "|" layer (BusMixedShort), as
	// Eagle's; it relies on this order, without which it can cost a
	// board connections.
	base.BusTies, base.BusMixedShort = "xy", true
	// Optimize also the tracks of signals left in pieces (rejoining only
	// what the removal split), which saves vias and time, and no Busses pair
	// from a pad lying in another pad of its signal (thermal vias), as Eagle
	// lays none.
	base.OptKeepOpen, base.BusInPad = true, true
	// The optimize passes take the routes with the most vias first
	// (OptOrder "vias"), which leaves fewer vias, and a short pair of two
	// SMDs on a layer that is not "-" goes on that layer, at most 0.75 of the
	// pads' widths along it apart (BusSmdShort), as Eagle's.
	base.OptOrder, base.BusSmdShort = "vias", true
	// The optimize passes run twice from the Route pass's result, most
	// vias first and as laid (OptAlt), and the better result is kept: the
	// order that stalls on one board is the one that gains on another. The
	// optimize passes are 94% of a big board's time, so only boards under
	// 200 connections: they give more than half of the vias saved for about
	// 2 s a board.
	base.OptAlt, base.OptAltMax = "laid", 200
	// Busses as Eagle's at a pad with pairs both ways (BusCorner); it lays
	// less than without, which leaves the Route pass more, so a variant that
	// then ends 1 to 4 connections short routes again without it and keeps the
	// better (EagleAlt).
	base.BusCorner, base.EagleAlt = true, 4
	// Eagle 9.6.1's variants (its job files, by effort): Low routes |- and
	// -| on 25 and 12.5 mil grids; Medium adds ** and 6.25 mil; High adds
	// |*, -*, *| and *-. Without Auto grid selection each direction set
	// runs once on the board's routing grid.
	efforts := p.Int("Default", "Efforts")
	dirs := []string{"|-", "-|"}
	grids := []float64{25, 12.5}
	if efforts >= 1 {
		dirs = append(dirs, "**")
		grids = append(grids, 6.25)
	}
	if efforts >= 2 {
		dirs = append(dirs, "|*", "-*", "*|", "*-")
	}
	if p.Get("Default", "AutoGrid") == "0" {
		grids = []float64{0}
	}
	// The directions vary only on outer layers set to Auto; with none,
	// one variant per grid (Eagle: demo2 and arduino, Top | and Bottom -,
	// route Low as two variants).
	auto := false
	for _, l := range []string{"PrefDir.1", "PrefDir.16"} {
		if v := p.Get("Default", l); v == "a" || v == "A" {
			auto = true
		}
	}
	if !auto {
		dirs = []string{""}
	}
	unit, scale := " mil ", 0.0254
	if metric {
		// 25, 12.5 and 6.25 become 0.5, 0.25 and 0.125 mm.
		unit, scale = " mm ", 0.02
	}
	var out []Strategy
	if p.Get("Default", "TopRouterVariant") == "1" {
		// "Variant with TopRouter": one more variant, listed first, whose
		// first pass is TopRouter, ** on a grid of a quarter of the pitch
		// (router.topRouterGrid; 5 mil for 10 mil tracks and clearance).
		s := base
		s.TopRouter, s.Name = true, "TopRouter"
		s.GridMM, s.OuterDirs = 5*0.0254, "**"
		out = append(out, s)
	}
	for _, g := range grids {
		for _, d := range dirs {
			s := base
			s.GridMM = g * scale
			s.GridMetric = metric
			s.OuterDirs = d
			s.Name = d
			if g > 0 {
				s.Name = strings.TrimSpace(strconv.FormatFloat(g*scale/map[bool]float64{true: 1, false: 0.0254}[metric], 'f', -1, 64) + unit + d)
			}
			out = append(out, s)
		}
	}
	return out
}

// topEagle is the strategy with the TopRouter pass as Eagle's lays it,
// unless TopBeagle: signals whole or not at all, the smallest box first,
// gridless tracks pulled tight, up to two signals pushed aside. Fields set
// already are kept.
func (s Strategy) topEagle() Strategy {
	if s.TopBeagle {
		return s
	}
	s.TopWhole, s.TopFree = true, !s.TopGrid
	s.TopTopo = s.TopTopo && !s.TopGrid
	if s.TopOrder == "" {
		s.TopOrder = "bbox"
	}
	if s.TopFactor == DefaultStrategy().TopFactor {
		s.TopFactor = 5
	}
	if s.TopRip == 0 {
		s.TopRip = 2
	}
	// Top first unless its way costs more than 1.2 times the other
	// layers', which puts most signals on the layers Eagle's pass does.
	// (TopLayer1K below 0: any layer, as the grid search finds it.)
	switch {
	case s.TopLayer1K < 0:
		s.TopLayer1, s.TopLayer1K = false, 0
	case s.TopLayer1K > 0:
		s.TopLayer1 = true
	case !s.TopLayer1:
		s.TopLayer1, s.TopLayer1K = true, 1.2
	}
	return s
}
