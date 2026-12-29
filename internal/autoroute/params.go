// Package autoroute is Beagle's autorouter: a grid-based maze router with
// Eagle's control parameters (cost factors, limits, passes), ripup and
// retry, and optimization passes, plus the parameter files (.ctl) and the
// board's <autorouter> block.
package autoroute

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/rules"
)

// Pass is one routing pass's parameters: its own values and the pass it
// takes the others from (refer).
type Pass struct {
	Name   string
	Refer  string
	Active bool
	Order  []string          // parameter names in the order they were given
	Values map[string]string // the pass's own values
}

// Params is the autorouter setup: the Default pass and the passes that
// refer to it.
type Params struct {
	Passes []*Pass
}

// DefaultOrder is the order of the Default pass's parameters.
var DefaultOrder = func() []string {
	o := []string{"RoutingGrid", "AutoGrid", "Efforts", "TopRouterVariant", "tpViaShape"}
	for i := 1; i <= 16; i++ {
		o = append(o, fmt.Sprintf("PrefDir.%d", i))
	}
	o = append(o, "cfVia", "cfNonPref", "cfChangeDir", "cfOrthStep", "cfDiagStep", "cfExtdStep",
		"cfBonusStep", "cfMalusStep", "cfPadImpact", "cfSmdImpact", "cfBusImpact", "cfHugging",
		"cfAvoid", "cfPolygon")
	for i := 1; i <= 16; i++ {
		o = append(o, fmt.Sprintf("cfBase.%d", i))
	}
	return append(o, "mnVias", "mnSegments", "mnExtdSteps", "mnRipupLevel", "mnRipupSteps", "mnRipupTotal")
}()

// DefaultParams returns the parameters Eagle 9.6.1 gives a new board.
func DefaultParams() *Params {
	d := map[string]string{
		"RoutingGrid": "50mil", "AutoGrid": "1", "Efforts": "1", "TopRouterVariant": "1", "tpViaShape": "round",
		"cfVia": "8", "cfNonPref": "5", "cfChangeDir": "2", "cfOrthStep": "2", "cfDiagStep": "3",
		"cfExtdStep": "0", "cfBonusStep": "1", "cfMalusStep": "1", "cfPadImpact": "4", "cfSmdImpact": "4",
		"cfBusImpact": "0", "cfHugging": "3", "cfAvoid": "4", "cfPolygon": "10",
		"mnVias": "20", "mnSegments": "9999", "mnExtdSteps": "9999", "mnRipupLevel": "10",
		"mnRipupSteps": "100", "mnRipupTotal": "100",
	}
	for i := 1; i <= 16; i++ {
		d[fmt.Sprintf("PrefDir.%d", i)] = "0"
		base := "1"
		if i == 1 || i == 16 {
			base = "0"
		}
		d[fmt.Sprintf("cfBase.%d", i)] = base
	}
	d["PrefDir.1"], d["PrefDir.16"] = "a", "a"
	pass := func(name, refer string, kv ...string) *Pass {
		p := &Pass{Name: name, Refer: refer, Active: true, Values: map[string]string{}}
		for i := 0; i+1 < len(kv); i += 2 {
			p.Order = append(p.Order, kv[i])
			p.Values[kv[i]] = kv[i+1]
		}
		return p
	}
	def := &Pass{Name: "Default", Active: true, Order: DefaultOrder, Values: d}
	return &Params{Passes: []*Pass{
		def,
		pass("Follow-me", "Default"),
		pass("Busses", "Default", "cfNonPref", "4", "cfBusImpact", "4", "cfHugging", "0", "mnVias", "0"),
		pass("Route", "Default"),
		pass("Optimize1", "Default", "cfVia", "99", "cfExtdStep", "10", "cfHugging", "1", "mnExtdSteps", "1", "mnRipupLevel", "0"),
		pass("Optimize2", "Optimize1", "cfNonPref", "0", "cfChangeDir", "6", "cfExtdStep", "0", "cfBonusStep", "2",
			"cfMalusStep", "2", "cfPadImpact", "2", "cfSmdImpact", "2", "cfHugging", "0"),
		pass("Optimize3", "Optimize2", "cfChangeDir", "8", "cfPadImpact", "0", "cfSmdImpact", "0"),
		pass("Optimize4", "Optimize3", "cfChangeDir", "25"),
	}}
}

// Pass returns a pass by name (nil if missing).
func (p *Params) Pass(name string) *Pass {
	for _, x := range p.Passes {
		if strings.EqualFold(x.Name, name) {
			return x
		}
	}
	return nil
}

// Get returns a parameter of a pass, following refer links to the
// Default pass.
func (p *Params) Get(pass, name string) string {
	seen := map[string]bool{}
	for x := p.Pass(pass); x != nil && !seen[x.Name]; x = p.Pass(x.Refer) {
		seen[x.Name] = true
		if v, ok := x.Values[name]; ok {
			return v
		}
		if x.Refer == "" {
			break
		}
	}
	if d := p.Pass("Default"); d != nil {
		if v, ok := d.Values[name]; ok {
			return v
		}
	}
	return DefaultParams().Passes[0].Values[name]
}

// Int returns an integer parameter.
func (p *Params) Int(pass, name string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(p.Get(pass, name)))
	return v
}

// Grid returns the routing grid in mm.
func (p *Params) Grid() float64 {
	return rules.Value(p.Get("Default", "RoutingGrid")).MM()
}

// FromBoard reads a board's <autorouter> block (Eagle's defaults when
// there is none).
func FromBoard(b *eagle.Board) *Params {
	if b == nil || b.Autorouter == nil || len(b.Autorouter.Passes) == 0 {
		return DefaultParams()
	}
	p := &Params{}
	for _, x := range b.Autorouter.Passes {
		ps := &Pass{Name: x.Name, Refer: x.Refer.V, Active: x.Active, Values: map[string]string{}}
		for _, v := range x.Params {
			ps.Order = append(ps.Order, v.Name)
			ps.Values[v.Name] = v.Value
		}
		p.Passes = append(p.Passes, ps)
	}
	return p
}

// ToBoard stores the parameters in a board's <autorouter> block.
func (p *Params) ToBoard(b *eagle.Board) {
	a := eagle.NewAutorouter()
	for _, x := range p.Passes {
		ps := eagle.NewPass()
		ps.Name, ps.Active = x.Name, x.Active
		if x.Refer != "" {
			ps.Refer = eagle.Some(x.Refer)
		}
		for _, n := range x.Order {
			ps.Params = append(ps.Params, &eagle.Param{Name: n, Value: x.Values[n]})
		}
		a.Passes = append(a.Passes, ps)
	}
	b.Autorouter = a
}

// ParseCTL reads an autorouter control file: [Pass] sections, "@Refer"
// lines and "name = value" parameters (";" starts a comment). Passes
// missing from the file keep the given defaults.
func ParseCTL(data []byte, base *Params) *Params {
	p := &Params{}
	var cur *Pass
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if i := strings.IndexByte(l, ';'); i >= 0 {
			l = strings.TrimSpace(l[:i])
		}
		switch {
		case l == "":
		case strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			cur = &Pass{Name: l[1 : len(l)-1], Active: true, Values: map[string]string{}}
			p.Passes = append(p.Passes, cur)
		case strings.HasPrefix(l, "@") && cur != nil:
			cur.Refer = strings.TrimSpace(l[1:])
		case cur != nil:
			k, v, ok := strings.Cut(l, "=")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if k == "Active" {
				cur.Active = v != "0"
				continue
			}
			cur.Order = append(cur.Order, k)
			cur.Values[k] = v
		}
	}
	if base != nil {
		// Passes the file doesn't mention (Follow-me in older files) stay.
		for _, b := range base.Passes {
			if p.Pass(b.Name) == nil {
				p.Passes = append(p.Passes, b)
			}
		}
	}
	return p
}

// FormatCTL writes a control file the way Eagle does.
func (p *Params) FormatCTL() []byte {
	var b bytes.Buffer
	nl := "\r\n"
	b.WriteString("; EAGLE Autorouter Control File" + nl + nl)
	param := func(k, v string) {
		if _, err := strconv.Atoi(v); err == nil && !strings.HasPrefix(k, "PrefDir.") {
			v = fmt.Sprintf("%4s", v)
		}
		fmt.Fprintf(&b, "  %-16s= %s%s", k, v, nl)
	}
	for _, x := range p.Passes {
		fmt.Fprintf(&b, "[%s]%s%s", x.Name, nl, nl)
		if x.Name == "Default" {
			groups := []struct {
				comment string
				prefix  func(string) bool
			}{
				{"", func(k string) bool {
					return k == "RoutingGrid" || k == "AutoGrid" || k == "Efforts" || k == "TopRouterVariant"
				}},
				{"; Trace Parameters:", func(k string) bool { return k == "tpViaShape" }},
				{"; Preferred Directions:", func(k string) bool { return strings.HasPrefix(k, "PrefDir.") }},
			}
			for _, g := range groups {
				if g.comment != "" {
					b.WriteString("  " + g.comment + nl + nl)
				}
				for _, k := range x.Order {
					if g.prefix(k) {
						param(k, x.Values[k])
					}
				}
				b.WriteString(nl)
			}
			param("Active", boolDigit(x.Active))
			b.WriteString("  ; Cost Factors:" + nl + nl)
			for _, k := range x.Order {
				if strings.HasPrefix(k, "cf") && !strings.HasPrefix(k, "cfBase.") {
					param(k, x.Values[k])
				}
			}
			b.WriteString(nl)
			for _, k := range x.Order {
				if strings.HasPrefix(k, "cfBase.") {
					param(k, x.Values[k])
				}
			}
			b.WriteString(nl + "  ; Maximum Number of...:" + nl + nl)
			for _, k := range x.Order {
				if strings.HasPrefix(k, "mn") {
					param(k, x.Values[k])
				}
			}
			b.WriteString(nl)
			continue
		}
		if x.Refer != "" {
			fmt.Fprintf(&b, "  @%s%s%s", x.Refer, nl, nl)
		}
		param("Active", boolDigit(x.Active))
		for _, k := range x.Order {
			param(k, x.Values[k])
		}
		b.WriteString(nl)
	}
	return b.Bytes()
}

func boolDigit(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// Clone returns a deep copy of the parameters.
func (p *Params) Clone() *Params {
	c := &Params{}
	for _, x := range p.Passes {
		n := &Pass{Name: x.Name, Refer: x.Refer, Active: x.Active, Order: append([]string(nil), x.Order...), Values: map[string]string{}}
		for k, v := range x.Values {
			n.Values[k] = v
		}
		c.Passes = append(c.Passes, n)
	}
	return c
}

// Set gives a pass its own value for a parameter, or drops its own value
// when the value is what the pass inherits anyway.
func (p *Params) Set(pass, name, value string) {
	x := p.Pass(pass)
	if x == nil {
		return
	}
	if _, own := x.Values[name]; !own {
		if x.Refer != "" && p.Get(x.Refer, name) == value {
			return
		}
		x.Order = append(x.Order, name)
	}
	x.Values[name] = value
	if x.Refer != "" && p.Get(x.Refer, name) == value {
		delete(x.Values, name)
		for i, n := range x.Order {
			if n == name {
				x.Order = append(x.Order[:i], x.Order[i+1:]...)
				break
			}
		}
	}
}

// WithDefaults returns the parameters with Eagle's default passes added
// where they are missing (older boards have no Optimize passes; Eagle
// runs its own then, without storing them in the board).
func (p *Params) WithDefaults() *Params {
	out := p.Clone()
	var prev string
	// A pass missing from a board's block does not run in Eagle (arduino
	// and demo2 have no Optimize passes: Eagle's variants end "completed
	// Route"); it is added inactive, for the dialog to show.
	fromBoard := len(out.Passes) > 0
	for _, d := range DefaultParams().Passes {
		if out.Pass(d.Name) == nil {
			if fromBoard && d.Name != "Default" {
				d.Active = false
			}
			at := len(out.Passes)
			for i, x := range out.Passes {
				if strings.EqualFold(x.Name, prev) {
					at = i + 1
				}
			}
			out.Passes = append(out.Passes[:at], append([]*Pass{d}, out.Passes[at:]...)...)
		}
		prev = d.Name
	}
	return out
}
