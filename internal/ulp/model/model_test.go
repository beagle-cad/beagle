package model

import (
	"beagle/internal/testfix"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/ulp"
)

// mmFunc converts internal units to millimeters inside test ULPs.
const mmFunc = "real mm(int u) { return u / 320000.0; }\n"

// run runs ULP source with a host and returns what it printed.
func run(t *testing.T, h *Host, src string) string {
	t.Helper()
	prog, err := ulp.Parse("test.ulp", mmFunc+src, ulp.Options{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	in := ulp.NewInterp(prog, h)
	var out strings.Builder
	in.Stdout = &out
	if _, err := in.Run([]string{"test.ulp"}); err != nil {
		t.Fatalf("run: %v\noutput so far: %s", err, out.String())
	}
	return out.String()
}

func load(t *testing.T, name string) *eagle.File {
	t.Helper()
	f, err := eagle.ReadFile(testfix.Data(filepath.Join(baseDir, name)))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func check(t *testing.T, h *Host, src, want string) {
	t.Helper()
	if got := run(t, h, src); got != want {
		t.Errorf("%s\n got %q\nwant %q", src, got, want)
	}
}

// TestBoard reads the synthetic board (tools/synthboards/genpair.py): its
// elements, a part's placement, a technology attribute, a power signal's
// class.
func TestBoard(t *testing.T) {
	h := hostFor(t, "synth-base.brd")
	check(t, h, `board(B) { int n, s; B.elements(E) n++; B.signals(S) s++; printf("%d %d", n, s); }`, "31 33")
	check(t, h, `board(B) { string s; B.elements(E) if (E.name[0] == 'R') s += E.name + " "; printf("%s", s); }`,
		"R1 R2 R3 R6 R7 R8 R9 R10 ")
	check(t, h, `board(B) B.elements(E) if (E.name == "C1") printf("%.4f %.4f %.1f %s %s", mm(E.x), mm(E.y), E.angle, E.value, E.footprint.name);`,
		"20.0000 65.0000 0.0 10u RADIAL2")
	check(t, h, `board(B) B.elements(E) if (E.name == "J2") printf("%.1f %d", E.angle, E.mirror);`, "180.0 1")
	check(t, h, `board(B) B.elements(E) if (E.name == "U2") printf("%s|%s|%s", E.attribute["MPN"], E.attribute["mpn"], E.attribute["NONE"]);`,
		"CTRL-16|CTRL-16|")
	check(t, h, `board(B) B.elements(E) if (E.name == "C1") printf("%d %d %d", E.smashed, E.smashed["NAME"], E.smashed[">REMARK"]);`,
		"1 1 0")
	check(t, h, `board(B) B.elements(E) if (E.name == "U2") { int n; E.footprint.wires(W) if (!W.arc && !n++) printf("straight %d|", W.cap); }`,
		"straight 1|")
	check(t, h, `board(B) B.signals(S) if (S.name == "VCC") { int n; S.contactrefs(C) n++; printf("%d %s %d", n, S.class.name, S.class.number); }`,
		"12 POWER 1")
}

func TestContextsAndProject(t *testing.T) {
	h := &Host{Kind: "schematic", Schematic: load(t, "pair.sch"), Board: load(t, "pair.brd"), SchematicPath: "C:\\x\\pair.sch"}
	check(t, h, `printf("%d%d%d%d", board, schematic, library, sheet);`, "0101")
	check(t, h, `project.board(B) { int n; B.elements(E) n++; printf("%d ", n); } schematic(S) printf("%s", S.name);`,
		"3 C:/x/pair.sch")
	check(t, h, `sheet(SH) { int n; SH.nets(N) n++; printf("%d %d", SH.number, n); }`, "1 2")
	// The schematic's pins find their board contacts.
	check(t, h, `schematic(S) S.parts(P) if (P.name == "R2") P.instances(I) I.gate.symbol.pins(N)
		printf("%s:%s:%s:%.2f ", N.name, N.net, N.contact.name, mm(N.contact.x));`,
		"1:N$1:1:49.05 2:GND:2:50.95 ")
	b := &Host{Kind: "board", Board: load(t, "pair.brd"), Schematic: load(t, "pair.sch")}
	check(t, b, `printf("%d%d", board, schematic); project.schematic(S) { int n; S.parts(P) n++; printf(" %d", n); }`, "10 4")
}

func TestSchematic(t *testing.T) {
	h := hostFor(t, "pair.sch")
	check(t, h, `schematic(S) S.parts(P) printf("%s=%s(%s) ", P.name, P.value, P.device.name);`,
		"GND1=GND(GND) IC1=7400LSN(7400LSN) R1=(R) R2=(R) ")
	check(t, h, `schematic(S) S.parts(P) if (P.name == "IC1") P.instances(I) printf("%s:%s:%d ", I.name, I.gate.name, I.sheet);`,
		"IC1A:A:1 IC1B:B:0 IC1P:P:0 ")
	check(t, h, `schematic(S) S.nets(N) { printf("%s:", N.name); N.pinrefs(R) printf("%s.%s ", R.part.name, R.pin.name); }`,
		"GND:R2.2 GND1.GND N$1:R1.2 R2.1 ")
	check(t, h, `schematic(S) S.sheets(SH) SH.nets(N) N.segments(G) G.wires(W) printf("%d ", W.layer);`, "91 91 91 ")
}

func TestLibrary(t *testing.T) {
	h := hostFor(t, "beagle-test.lbr")
	check(t, h, `library(L) { L.devicesets(D) printf("%s ", D.name); L.symbols(S) printf("%s ", S.name); }`,
		"7400 C GND R C GND NAND PWRN R ")
	// Loop members with an argument: a technology's attributes.
	check(t, h, `library(L) L.devicesets(DS) if (DS.name == "C") DS.devices(D) D.attributes(A, "") printf("%s=%s ", A.name, A.value);`,
		"DIELECTRIC=X7R ")
	check(t, h, `library(L) L.footprints(F) if (F.name == "R0805") F.contacts(C)
		printf("%s %d %d %d|", C.name, C.smd.dx, C.smd.dx[LAYER_TCREAM] <= C.smd.dx, C.smd.dx[LAYER_BOTTOM]);`,
		"1 416000 1 0|2 416000 1 0|")
	l := &Host{Kind: "library", Library: load(t, "beagle-test.lbr"), LibKind: "deviceset", LibObject: "7400"}
	check(t, l, `printf("%d%d%d ", deviceset, footprint, symbol); deviceset(D) printf("%s", D.prefix);`, "100 IC")
}

func TestVariants(t *testing.T) {
	h := hostFor(t, "variant.sch")
	src := `schematic(S) S.parts(P) if (P.name != "GND1") printf("%s=%s:%d:%s ", P.name, P.value, P.populate, P.device.activetechnology);`
	check(t, h, `printf("%s|", variant());`+src, "V1|IC1=7400HCN:1:HC R1=:0: R2=10k:1: ")
	check(t, h, `printf("%d%d|", setvariant(""), setvariant("nope"));`+src, "10|IC1=7400LSN:1:LS R1=:1: R2=:1: ")
	check(t, h, `schematic(S) S.parts(P) P.variants(V) printf("%s:%s:%d ", P.name, V.variantdef.name, V.populate);`,
		"IC1:V1:1 R1:V1:0 R2:V1:1 ")
	b := &Host{Kind: "board", Board: load(t, "variant.brd"), Schematic: load(t, "variant.sch")}
	check(t, b, `board(B) { B.elements(E) printf("%s=%s:%d ", E.name, E.value, E.populate); setvariant("");
		B.elements(E) printf("%s=%s:%d ", E.name, E.value, E.populate); }`,
		"IC1=7400HCN:1 R1=:0 R2=10k:1 IC1=7400LSN:1 R1=:1 R2=:1 ")
}

func TestObjectFunctions(t *testing.T) {
	h := hostFor(t, "pair.brd")
	var grouped any
	h.InGroup = func(o any) bool { return o == grouped }
	h.Board.Drawing.Board.Elements.Elements[0].Name = "IC1"
	for _, e := range h.Board.Drawing.Board.Elements.Elements {
		if e.Name == "R1" {
			grouped = e
		}
	}
	check(t, h, `board(B) B.elements(E) printf("%s%d ", E.name, ingroup(E));`, "IC10 R11 R20 ")
	for _, s := range h.Board.Drawing.Board.Signals.Signals {
		if s.Name == "GND" {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok {
					grouped = w
				}
			}
		}
	}
	check(t, h, `board(B) B.signals(S) { printf("%s%d", S.name, ingroup(S)); S.wires(W) printf(":%d", ingroup(W)); printf(" "); }`,
		"GND1:3 N$10:0 VCC0 ")
	check(t, h, `printf("%d %08x %08x", palette(-1), palette(0), palette(0, PALETTE_WHITE));`, "0 ff000000 ffffffff")
}

func TestTextsAndPieces(t *testing.T) {
	h := hostFor(t, "pair.brd")
	check(t, h, `board(B) B.elements(E) if (E.name == "IC1") E.texts(T) { int n; T.wires(W) n++; printf("%s %d ", T.value, n > 5); }`,
		"IC1 1 7400LSN 1 ")
	check(t, h, `board(B) B.wires(W) { int n; W.pieces(P) n++; printf("%d", n); }`, "1111")
}

func TestNatLess(t *testing.T) {
	for _, c := range [][2]string{{"R2", "R10"}, {"A", "B"}, {"IC1A", "IC1B"}, {"!CE", "A0"}, {"R9", "R10A"}, {"C", "C1"}} {
		if !natLess(c[0], c[1]) || natLess(c[1], c[0]) {
			t.Errorf("%s < %s", c[0], c[1])
		}
	}
}
