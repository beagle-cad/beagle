package rules

import (
	"reflect"
	"testing"

	"beagle/internal/eagle"
)

func rulesOf(kv ...string) *Rules {
	d := &eagle.Designrules{Name: "t"}
	for i := 0; i+1 < len(kv); i += 2 {
		d.Params = append(d.Params, &eagle.Param{Name: kv[i], Value: kv[i+1]})
	}
	return FromEagle(d)
}

// The cases measured on Eagle 9.6.1 (tools/refharness/uisteps/plausible.py):
// different-signal clearances 10 mil, same-signal 0, then the changes.
func TestPlausibilityMatchesEagle(t *testing.T) {
	base := []string{"mdWireWire", "10mil", "mdWirePad", "10mil", "mdWireVia", "10mil", "mdPadPad", "10mil",
		"mdPadVia", "10mil", "mdViaVia", "10mil", "mdSmdPad", "0mil", "mdSmdVia", "0mil", "mdSmdSmd", "0mil"}
	with := func(kv ...string) *Rules { return rulesOf(append(append([]string{}, base...), kv...)...) }
	same, zero := []string{WarnSameLarger}, []string{WarnDifferentZero}
	cases := []struct {
		name string
		r    *Rules
		want []string
	}{
		{"defaults", New(), nil},
		{"mixed units", rulesOf("mdWireWire", "0.15mm", "mdWirePad", "0.15mm", "mdWireVia", "0.15mm", "mdPadPad", "0.2mm",
			"mdPadVia", "0.15mm", "mdViaVia", "0.2mm", "mdSmdPad", "6mil", "mdSmdVia", "6mil", "mdSmdSmd", "6mil"), same},
		{"all 6 mil", rulesOf("mdWireWire", "6mil", "mdWirePad", "6mil", "mdWireVia", "6mil", "mdPadPad", "6mil",
			"mdPadVia", "6mil", "mdViaVia", "6mil", "mdSmdPad", "6mil", "mdSmdVia", "6mil", "mdSmdSmd", "6mil"), nil},
		{"SmdPad>PadPad", with("mdSmdPad", "6mil", "mdPadPad", "5mil"), same},
		{"SmdPad>WireWire", with("mdSmdPad", "6mil", "mdWireWire", "5mil"), nil},
		{"SmdPad>WirePad", with("mdSmdPad", "6mil", "mdWirePad", "5mil"), nil},
		{"SmdPad>PadVia", with("mdSmdPad", "6mil", "mdPadVia", "5mil"), nil},
		{"SmdVia>PadVia", with("mdSmdVia", "6mil", "mdPadVia", "5mil"), same},
		{"SmdVia>PadPad", with("mdSmdVia", "6mil", "mdPadPad", "5mil"), nil},
		{"SmdVia>WireVia", with("mdSmdVia", "6mil", "mdWireVia", "5mil"), nil},
		{"SmdVia>ViaVia", with("mdSmdVia", "6mil", "mdViaVia", "5mil"), nil},
		{"SmdSmd>PadPad", with("mdSmdSmd", "6mil", "mdPadPad", "5mil"), same},
		{"SmdSmd>PadVia", with("mdSmdSmd", "6mil", "mdPadVia", "5mil"), nil},
		{"equal", with("mdSmdPad", "6mil", "mdPadPad", "6mil"), nil},
		{"equal across units", with("mdSmdVia", "6mil", "mdPadVia", "0.1524mm"), nil},
		{"above all", with("mdSmdSmd", "11mil"), same},
		{"same zero", with("mdWireWire", "1mil"), nil},
		{"ViaViaSameLayer", with("mdSmdPad", "6mil", "mdSmdVia", "6mil", "mdSmdSmd", "6mil", "mdViaViaSameLayer", "5mil"), nil},
		{"CopperDimension", with("mdCopperDimension", "5mil", "mdSmdPad", "6mil"), nil},
		{"zero WireWire", with("mdWireWire", "0mil"), zero},
		{"zero ViaVia", with("mdViaVia", "0"), zero},
		{"zero ViaViaSameLayer", with("mdViaViaSameLayer", "0mil"), nil},
		{"zero Drill", with("mdDrill", "0mil"), nil},
		{"zero CopperDimension", with("mdCopperDimension", "0mil"), nil},
		{"both", with("mdWireWire", "0mil", "mdPadPad", "5mil", "mdSmdPad", "6mil"), []string{WarnDifferentZero, WarnSameLarger}},
	}
	for _, c := range cases {
		if got := c.r.Plausibility(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	d := with("mdWireWire", "0mil", "mdPadPad", "5mil", "mdSmdPad", "6mil").PlausibilityDetails()
	if want := []string{"mdWireWire is 0", "mdSmdPad (6mil) is larger than mdPadPad (5mil)"}; !reflect.DeepEqual(d, want) {
		t.Errorf("details %q", d)
	}
	q := PlausibilityQuestion([]string{WarnDifferentZero})
	if q != "The plausibility check of the Design Rules resulted in the following warnings:\n"+string(rune(0x2022))+" "+WarnDifferentZero+"\nUse these settings anyway?" {
		t.Errorf("question %q", q)
	}
}
