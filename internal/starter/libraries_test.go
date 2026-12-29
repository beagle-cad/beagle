package starter

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// The libraries tools/starterlib/gen.py writes.
var wantLibraries = []string{
	"beagle-connectors", "beagle-frames", "beagle-ic", "beagle-passives",
	"beagle-semiconductors", "beagle-supply",
}

// Pads that are deliberately on no pin, by library/deviceset.
var openPads = map[string][]string{
	// Offset or unused, depending on the make.
	"beagle-ic/OPAMP-SINGLE": {"1", "5", "8"},
	// A mark for assembly machines, not part of the circuit.
	"beagle-connectors/FIDUCIAL": {"1"},
}

// Packages and symbols that show no value: holes and fiducials have none.
var noValue = regexp.MustCompile(`^(HOLE|FIDUCIAL)`)

func readLibraries(t *testing.T) map[string]*eagle.Library {
	t.Helper()
	files, err := filepath.Glob("files/libraries/*.lbr")
	if err != nil {
		t.Fatal(err)
	}
	libs := map[string]*eagle.Library{}
	var names []string
	for _, p := range files {
		name := strings.TrimSuffix(filepath.Base(p), ".lbr")
		names = append(names, name)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, err := eagle.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, w := range f.Warnings {
			// A library file doesn't name its library.
			if !strings.Contains(w.Error(), "library") || !strings.Contains(w.Error(), "name") {
				t.Errorf("%s: %v", name, w)
			}
		}
		var b bytes.Buffer
		if err := eagle.Write(&b, f.Eagle); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(b.Bytes(), data) {
			g, w := strings.Split(b.String(), "\n"), strings.Split(string(data), "\n")
			for i := range min(len(g), len(w)) {
				if g[i] != w[i] {
					t.Errorf("%s: written back differs, line %d:\n got  %s\n file %s", name, i+1, g[i], w[i])
					break
				}
			}
			t.Errorf("%s: written back differs (%d and %d bytes)", name, b.Len(), len(data))
		}
		for _, s := range []string{"urn:", "library_version", "package3d"} {
			if bytes.Contains(data, []byte(s)) {
				t.Errorf("%s: contains %q", name, s)
			}
		}
		l := f.Drawing.Library
		if l == nil || l.Packages == nil || l.Symbols == nil || l.Devicesets == nil {
			t.Fatalf("%s: not a complete library", name)
		}
		libs[name] = l
	}
	sort.Strings(names)
	if got, want := strings.Join(names, " "), strings.Join(wantLibraries, " "); got != want {
		t.Errorf("libraries: %s, want %s", got, want)
	}
	return libs
}

func described(d *eagle.Description) bool { return d != nil && strings.TrimSpace(d.Text) != "" }

func hasText(items []eagle.Elem, text string, layer int) bool {
	for _, it := range items {
		if x, ok := it.(*eagle.Text); ok && x.Text == text && x.Layer == layer {
			return true
		}
	}
	return false
}

// names reports a name used twice.
type names struct {
	t    *testing.T
	what string
	seen map[string]bool
}

func (n *names) add(s string) {
	if n.seen == nil {
		n.seen = map[string]bool{}
	}
	// Eagle's names don't tell upper from lower case.
	if k := strings.ToUpper(s); n.seen[k] {
		n.t.Errorf("%s: %q twice", n.what, s)
	} else {
		n.seen[k] = true
	}
}

func TestLibraries(t *testing.T) {
	for lib, l := range readLibraries(t) {
		t.Run(lib, func(t *testing.T) {
			if !described(l.Description) {
				t.Error("no description")
			}
			pads := map[string][]string{}
			used := map[string]bool{}
			dup := names{t: t, what: "packages"}
			for _, p := range l.Packages.Packages {
				dup.add(p.Name)
				pads[p.Name] = checkPackage(t, p)
			}
			pins := map[string][]string{}
			dup = names{t: t, what: "symbols"}
			for _, s := range l.Symbols.Symbols {
				dup.add(s.Name)
				pins[s.Name] = checkSymbol(t, lib, s)
			}
			dup = names{t: t, what: "device sets"}
			for _, ds := range l.Devicesets.Devicesets {
				dup.add(ds.Name)
				if !described(ds.Description) {
					t.Errorf("device set %s: no description", ds.Name)
				}
				if ds.Prefix == "" {
					t.Errorf("device set %s: no prefix", ds.Name)
				}
				checkDeviceset(t, lib, ds, pins, pads, used)
			}
			for n := range pads {
				if !used["p:"+n] {
					t.Errorf("package %s is in no device", n)
				}
			}
			for n := range pins {
				if !used["s:"+n] {
					t.Errorf("symbol %s is in no device set", n)
				}
			}
		})
	}
}

func checkDeviceset(t *testing.T, lib string, ds *eagle.Deviceset, pins, pads map[string][]string, used map[string]bool) {
	want := map[string]bool{} // gate + "\x00" + pin
	dup := names{t: t, what: ds.Name + " gates"}
	for _, g := range ds.Gates.Gates {
		dup.add(g.Name)
		used["s:"+g.Symbol] = true
		ps, ok := pins[g.Symbol]
		if !ok {
			t.Errorf("%s gate %s: no symbol %s", ds.Name, g.Name, g.Symbol)
		}
		for _, p := range ps {
			want[g.Name+"\x00"+p] = true
		}
	}
	if len(ds.Devices.Devices) == 0 {
		t.Errorf("%s: no devices", ds.Name)
	}
	dup = names{t: t, what: ds.Name + " devices"}
	for _, d := range ds.Devices.Devices {
		dup.add(d.Name)
		id := ds.Name + d.Name
		if d.Technologies == nil || len(d.Technologies.Technologies) == 0 {
			t.Errorf("%s: no technology", id)
		}
		if !d.Package.Set {
			// Supply symbols and frames have none.
			if lib != "beagle-supply" && lib != "beagle-frames" {
				t.Errorf("%s: no package", id)
			}
			continue
		}
		used["p:"+d.Package.V] = true
		have, ok := pads[d.Package.V]
		if !ok {
			t.Errorf("%s: no package %s", id, d.Package.V)
			continue
		}
		free := map[string]bool{}
		for _, p := range have {
			free[p] = true
		}
		got := map[string]bool{}
		if d.Connects != nil {
			for _, c := range d.Connects.Connects {
				k := c.Gate + "\x00" + c.Pin
				if !want[k] || got[k] {
					t.Errorf("%s: connect of %s.%s: no such pin, or twice", id, c.Gate, c.Pin)
				}
				got[k] = true
				if c.Pad == "" {
					t.Errorf("%s: %s.%s is on no pad", id, c.Gate, c.Pin)
				}
				for _, p := range strings.Fields(c.Pad) {
					if !free[p] {
						t.Errorf("%s: pad %s missing or connected twice", id, p)
					}
					delete(free, p)
				}
			}
		}
		for k := range want {
			if !got[k] {
				t.Errorf("%s: pin %s is not connected", id, strings.ReplaceAll(k, "\x00", "."))
			}
		}
		var open []string
		for p := range free {
			open = append(open, p)
		}
		sort.Strings(open)
		if g, w := strings.Join(open, " "), strings.Join(openPads[lib+"/"+ds.Name], " "); g != w {
			t.Errorf("%s: pads without a pin: %q, expected %q", id, g, w)
		}
	}
}

func checkSymbol(t *testing.T, lib string, s *eagle.Symbol) []string {
	if !described(s.Description) {
		t.Errorf("symbol %s: no description", s.Name)
	}
	wantName, wantValue := true, !noValue.MatchString(s.Name)
	switch {
	case lib == "beagle-frames":
		wantName, wantValue = false, false
	case lib == "beagle-supply":
		wantName = false // only the voltage shows
	case strings.HasPrefix(s.Name, "PWR-"):
		wantValue = false // the part's other gates show it
	}
	if hasText(s.Items, ">NAME", 95) != wantName {
		t.Errorf("symbol %s: >NAME on layer 95: want %v", s.Name, wantName)
	}
	if hasText(s.Items, ">VALUE", 96) != wantValue {
		t.Errorf("symbol %s: >VALUE on layer 96: want %v", s.Name, wantValue)
	}
	var pins []string
	at := map[[2]float64]bool{}
	dup := names{t: t, what: "symbol " + s.Name + " pins"}
	for _, it := range s.Items {
		p, ok := it.(*eagle.Pin)
		if !ok {
			continue
		}
		dup.add(p.Name)
		pins = append(pins, p.Name)
		x, y := p.X.MM(), p.Y.MM()
		for _, v := range []float64{x, y} {
			if n := v / 2.54; math.Abs(n-math.Round(n)) > 1e-6 {
				t.Errorf("symbol %s: pin %s is off the 0.1 inch grid", s.Name, p.Name)
			}
		}
		if at[[2]float64{x, y}] {
			t.Errorf("symbol %s: pin %s is on another", s.Name, p.Name)
		}
		at[[2]float64{x, y}] = true
		if lib == "beagle-supply" && (p.Name != s.Name || p.Direction != "sup") {
			t.Errorf("supply symbol %s: pin %s, direction %s", s.Name, p.Name, p.Direction)
		}
	}
	return pins
}

// land is a pad's or smd's copper as a rectangle or a disc.
type land struct {
	name         string
	x, y, hw, hh float64
	round        bool
}

// dist is the distance of a point from the land's edge, negative inside.
func (l land) dist(x, y float64) float64 {
	if l.round {
		return math.Hypot(x-l.x, y-l.y) - l.hw
	}
	dx, dy := math.Abs(x-l.x)-l.hw, math.Abs(y-l.y)-l.hh
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0)
}

func checkPackage(t *testing.T, p *eagle.Package) []string {
	if !described(p.Description) {
		t.Errorf("package %s: no description", p.Name)
	}
	if !hasText(p.Items, ">NAME", 25) {
		t.Errorf("package %s: no >NAME on layer 25", p.Name)
	}
	if got, want := hasText(p.Items, ">VALUE", 27), !noValue.MatchString(p.Name); got != want {
		t.Errorf("package %s: >VALUE on layer 27: want %v", p.Name, want)
	}
	var lands []land
	var pads []string
	dup := names{t: t, what: "package " + p.Name + " pads"}
	for _, it := range p.Items {
		switch v := it.(type) {
		case *eagle.Pad:
			dup.add(v.Name)
			pads = append(pads, v.Name)
			r, drill := v.Diameter.MM()/2, v.Drill.MM()
			if r-drill/2 < 0.25 {
				t.Errorf("package %s: pad %s: ring of %.2f mm", p.Name, v.Name, r-drill/2)
			}
			lands = append(lands, land{v.Name, v.X.MM(), v.Y.MM(), r, r, v.Shape == "round"})
		case *eagle.Smd:
			dup.add(v.Name)
			pads = append(pads, v.Name)
			lands = append(lands, land{v.Name, v.X.MM(), v.Y.MM(), v.Dx.MM() / 2, v.Dy.MM() / 2, v.Roundness == 100})
		}
	}
	// Lands keep apart: 0.2 mm, the fine-pitch ones' own gap.
	for i, a := range lands {
		for _, b := range lands[:i] {
			dx := math.Abs(a.x-b.x) - a.hw - b.hw
			dy := math.Abs(a.y-b.y) - a.hh - b.hh
			if math.Max(dx, dy) < 0.199 {
				t.Errorf("package %s: pads %s and %s are too close", p.Name, a.name, b.name)
			}
		}
	}
	// The silkscreen stays off the lands.
	for _, it := range p.Items {
		pts, w := outline(it)
	points:
		for _, q := range pts {
			for _, l := range lands {
				if d := l.dist(q[0], q[1]) - w/2; d < 0.1 {
					t.Errorf("package %s: silkscreen %.2f mm from pad %s at (%.2f %.2f)", p.Name, d, l.name, q[0], q[1])
					break points
				}
			}
		}
	}
	return pads
}

// outline samples a silkscreen (layer 21) wire or circle.
func outline(it eagle.Elem) (pts [][2]float64, width float64) {
	const n = 200
	switch v := it.(type) {
	case *eagle.Circle:
		if v.Layer != 21 {
			return nil, 0
		}
		x, y, r := v.X.MM(), v.Y.MM(), v.Radius.MM()
		for i := range n {
			s, c := math.Sincos(2 * math.Pi * float64(i) / n)
			pts = append(pts, [2]float64{x + r*c, y + r*s})
		}
		return pts, v.Width.MM()
	case *eagle.Wire:
		if v.Layer != 21 {
			return nil, 0
		}
		x1, y1, x2, y2 := v.X1.MM(), v.Y1.MM(), v.X2.MM(), v.Y2.MM()
		a := v.Curve * math.Pi / 180
		for i := range n + 1 {
			f := float64(i) / n
			x, y := x1+(x2-x1)*f, y1+(y2-y1)*f
			if a != 0 {
				// About the centre, from the first end.
				h := 0.5 / math.Tan(a/2)
				cx, cy := (x1+x2)/2-(y2-y1)*h, (y1+y2)/2+(x2-x1)*h
				s, c := math.Sincos(a * f)
				x, y = cx+(x1-cx)*c-(y1-cy)*s, cy+(x1-cx)*s+(y1-cy)*c
			}
			pts = append(pts, [2]float64{x, y})
		}
		return pts, v.Width.MM()
	}
	return nil, 0
}
