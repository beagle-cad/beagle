package rules

// Eagle's plausibility check of the Clearance values, which its DRC dialog
// runs before it takes the values (Check, Select, Apply, and OK of DRC *).
// Each warning found is a line of its question, "Use these settings
// anyway?": Yes takes the values (and goes on), No keeps the old ones and
// leaves the dialog open.
//
// Measured on Eagle 9.6.1 (tools/refharness/uisteps/plausible.py):
//   - any of the six different-signal clearances at 0 warns; the other
//     Distance values and net class clearances do not count;
//   - a same-signal value above its different-signal counterpart warns:
//     mdSmdPad and mdSmdSmd against mdPadPad, mdSmdVia against mdPadVia
//     (strictly above; equal is fine). No other pair is compared.

// Plausibility warning lines, Eagle's wording, in Eagle's order.
const (
	WarnDifferentZero = "Some of the Clearance parameters for different signals are zero"
	WarnSameLarger    = "Some of the Clearance parameters for same signals are larger than those for different signals"
)

// PlausibilityQuestion is the question Eagle asks with the warnings, each
// on a line of its own starting with a bullet (U+2022 and a space): Eagle
// shows them as a list.
func PlausibilityQuestion(warnings []string) string {
	s := "The plausibility check of the Design Rules resulted in the following warnings:\n"
	for _, w := range warnings {
		s += string(rune(0x2022)) + " " + w + "\n"
	}
	return s + "Use these settings anyway?"
}

// DifferentClearances are the different-signal clearances.
var DifferentClearances = []string{"mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia", "mdViaVia"}

// SameAgainst pairs each same-signal clearance with the different-signal
// clearance Eagle compares it with.
var SameAgainst = [][2]string{{"mdSmdPad", "mdPadPad"}, {"mdSmdVia", "mdPadVia"}, {"mdSmdSmd", "mdPadPad"}}

// Plausibility returns the warnings of Eagle's plausibility check for the
// rules (none when they pass).
func (r *Rules) Plausibility() []string {
	const eps = 1e-6 // mm; 6mil and 0.1524mm are equal
	var out []string
	for _, n := range DifferentClearances {
		if r.Get(n).MM() <= eps {
			out = append(out, WarnDifferentZero)
			break
		}
	}
	for _, p := range SameAgainst {
		if r.Get(p[0]).MM() > r.Get(p[1]).MM()+eps {
			out = append(out, WarnSameLarger)
			break
		}
	}
	return out
}

// PlausibilityDetails names the values behind each warning, for tools
// that report them (Eagle's question does not).
func (r *Rules) PlausibilityDetails() []string {
	const eps = 1e-6
	var out []string
	for _, n := range DifferentClearances {
		if r.Get(n).MM() <= eps {
			out = append(out, n+" is 0")
		}
	}
	for _, p := range SameAgainst {
		if a, b := r.Get(p[0]), r.Get(p[1]); a.MM() > b.MM()+eps {
			out = append(out, p[0]+" ("+string(a)+") is larger than "+p[1]+" ("+string(b)+")")
		}
	}
	return out
}
