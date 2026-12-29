package eagle

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The design rules and autorouter passes of a binary board, as Eagle
// 9.6.1 converts them.

// lengthStr is a design rule length as Eagle writes it: in mil when it
// is a whole number of mil, else in mm.
func lengthStr(v int) string {
	if v%254 == 0 {
		return strconv.Itoa(v/254) + "mil"
	}
	return formatReal(float64(v)/10000) + "mm"
}

func (c *binConv) block(magic uint32) []byte {
	for _, b := range c.f.blocks {
		if b.magic == magic {
			return b.data
		}
	}
	return nil
}

func (c *binConv) designRules() *Node {
	d := c.block(bbRules)
	if d == nil {
		return nil
	}
	// name, descriptions ("<language de>...</language de>..."), layer
	// setup, 0x12345678, the rules, 0xfedcba98.
	z := bytes.IndexByte(d, 0)
	if z < 0 {
		return nil
	}
	n := node("designrules", "name", text(string(d[:z])))
	rest := d[z+1:]
	z = bytes.IndexByte(rest, 0)
	if z < 0 {
		return nil
	}
	desc := text(string(rest[:z]))
	for desc != "" {
		i := strings.Index(desc, "<language ")
		if i < 0 {
			break
		}
		j := strings.IndexByte(desc[i:], '>')
		if j < 0 {
			break
		}
		lang := desc[i+len("<language ") : i+j]
		body := desc[i+j+1:]
		end := strings.Index(body, "</language "+lang+">")
		if end < 0 {
			break
		}
		dn := node("description", "language", lang)
		dn.Text = body[:end]
		n.add(dn)
		desc = body[end+len("</language "+lang+">"):]
	}
	rest = rest[z+1:]
	z = bytes.IndexByte(rest, 0)
	if z < 0 {
		return nil
	}
	setup := string(rest[:z])
	v := rest[z+1:]
	if len(v) < 4 || binary.LittleEndian.Uint32(v) != 0x12345678 {
		return nil
	}
	v = v[4:]
	if len(v) < 422 {
		return nil
	}
	i32 := func(o int) int { return int(int32(binary.LittleEndian.Uint32(v[o:]))) }
	f64 := func(o int) string { return formatReal(math.Float64frombits(binary.LittleEndian.Uint64(v[o:]))) }
	ln := func(o int) string { return lengthStr(i32(o)) }
	p := func(name, value string) { n.add(node("param", "name", name, "value", value)) }
	p("layerSetup", setup)
	var cu, iso []string
	for k := 0; k < 16; k++ {
		cu = append(cu, lengthStr(i32(298+4*k)))
	}
	for k := 0; k < 15; k++ {
		iso = append(iso, lengthStr(i32(362+4*k)))
	}
	p("mtCopper", strings.Join(cu, " "))
	p("mtIsolate", strings.Join(iso, " "))
	for k, name := range []string{"mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia",
		"mdViaVia", "mdSmdPad", "mdSmdVia", "mdSmdSmd", "mdViaViaSameLayer"} {
		p(name, ln(4*k))
	}
	p("mnLayersViaInSmd", strconv.Itoa(i32(40)))
	p("mdCopperDimension", ln(44))
	p("mdDrill", ln(52))
	p("mdSmdStop", ln(56))
	p("msWidth", ln(64))
	p("msDrill", ln(68))
	p("msMicroVia", ln(72))
	p("msBlindViaRatio", f64(76))
	for k, name := range []string{"rvPadTop", "rvPadInner", "rvPadBottom", "rvViaOuter", "rvViaInner",
		"rvMicroViaOuter", "rvMicroViaInner"} {
		p(name, f64(84+8*k))
	}
	for k, name := range []string{"PadTop", "PadInner", "PadBottom", "ViaOuter", "ViaInner",
		"MicroViaOuter", "MicroViaInner"} {
		p("rlMin"+name, ln(140+8*k))
		p("rlMax"+name, ln(144+8*k))
	}
	p("psTop", strconv.Itoa(i32(196)))
	p("psBottom", strconv.Itoa(i32(200)))
	p("psFirst", strconv.Itoa(i32(204)))
	fl := v[284:298]
	p("psElongationLong", strconv.Itoa(int(fl[12])))
	p("psElongationOffset", strconv.Itoa(int(fl[13])))
	p("mvStopFrame", f64(208))
	p("mvCreamFrame", f64(216))
	p("mlMinStopFrame", ln(224))
	p("mlMaxStopFrame", ln(228))
	p("mlMinCreamFrame", ln(232))
	p("mlMaxCreamFrame", ln(236))
	p("mlViaStopLimit", ln(240))
	p("srRoundness", f64(244))
	p("srMinRoundness", ln(252))
	p("srMaxRoundness", ln(256))
	p("slThermalIsolate", ln(280))
	// The rest did not differ in the files compared (Eagle 5.4 to
	// 5.11); these are the values Eagle wrote for them.
	p("slThermalsForVias", "0")
	p("dpMaxLengthDifference", "10mm")
	p("dpGapFactor", "2.5")
	p("checkAngle", "0")
	p("checkFont", "1")
	p("checkRestrict", "1")
	p("checkStop", "0")
	p("checkValues", "0")
	p("checkNames", "1")
	p("checkWireStubs", "1")
	p("checkPolygonWidth", "0")
	p("useDiameter", strconv.Itoa(int(fl[11])))
	p("maxErrors", strconv.Itoa(int(fl[5])))
	return n
}

// arOrder is the order Eagle writes autorouter parameters in.
var arOrder = func() []string {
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

// arPasses are the binary format's passes in order, each with the pass
// it refers to and Eagle's own changes, used for a pass the file lacks.
var arPasses = []struct {
	name, refer string
	deflt       []string
}{
	{"Default", "", nil},
	{"Busses", "Default", []string{"cfNonPref", "4", "cfBusImpact", "4", "cfHugging", "0", "mnVias", "0"}},
	{"Route", "Default", nil},
	{"Optimize1", "Default", []string{"cfVia", "99", "cfExtdStep", "10", "cfHugging", "1", "mnExtdSteps", "1", "mnRipupLevel", "0"}},
	{"Optimize2", "Optimize1", []string{"cfNonPref", "0", "cfChangeDir", "6", "cfExtdStep", "0", "cfBonusStep", "2",
		"cfMalusStep", "2", "cfPadImpact", "2", "cfSmdImpact", "2", "cfHugging", "0"}},
	{"Optimize3", "Optimize2", []string{"cfChangeDir", "8", "cfPadImpact", "0", "cfSmdImpact", "0"}},
	{"Optimize4", "Optimize3", []string{"cfChangeDir", "25"}},
}

// prefDirs are the binary format's preferred direction codes.
var prefDirs = map[byte]string{0x02: "0", 0x08: "|", 0x0a: "-"}

// arPass reads a pass block's parameters.
func arPass(d []byte) map[string]string {
	if len(d) < 198 {
		return nil
	}
	m := map[string]string{
		"RoutingGrid": lengthStr(int(math.Round(math.Float64frombits(binary.LittleEndian.Uint64(d[9:]))))),
		"AutoGrid":    "1", "Efforts": "0", "TopRouterVariant": "1", "tpViaShape": "round",
	}
	for i := 0; i < 16; i++ {
		v, ok := prefDirs[d[17+i]]
		if !ok {
			v = "*"
		}
		m[fmt.Sprintf("PrefDir.%d", i+1)] = v
	}
	i32 := func(o int) string { return strconv.Itoa(int(int32(binary.LittleEndian.Uint32(d[o:])))) }
	m["cfVia"] = i32(54)
	for k, name := range []string{"cfNonPref", "cfChangeDir", "cfOrthStep", "cfDiagStep", "cfExtdStep",
		"cfBonusStep", "cfMalusStep", "cfPadImpact", "cfSmdImpact", "cfBusImpact", "cfPolygon",
		"cfHugging", "cfAvoid"} {
		m[name] = i32(58 + 4*k)
	}
	for k := 0; k < 16; k++ {
		m[fmt.Sprintf("cfBase.%d", k+1)] = i32(110 + 4*k)
	}
	for k, name := range []string{"mnVias", "mnSegments", "mnExtdSteps", "mnRipupLevel", "mnRipupSteps", "mnRipupTotal"} {
		m[name] = i32(174 + 4*k)
	}
	return m
}

func (c *binConv) autorouter() *Node {
	var blocks [][]byte
	for _, b := range c.f.blocks {
		if b.magic == bbAutoroute && len(b.data) > 5 {
			blocks = append(blocks, b.data)
		}
	}
	if len(blocks) == 0 {
		return nil
	}
	// Seven blocks: Default, Busses, Route, Optimize1-4. Six (older
	// files): no Default, which is then the Route pass (Eagle's Route
	// changes nothing).
	byNum := map[int][]byte{}
	if len(blocks) < len(arPasses) {
		byNum[1] = blocks[min(1, len(blocks)-1)]
		for i, b := range blocks {
			byNum[i+2] = b
		}
	} else {
		for i, b := range blocks {
			byNum[i+1] = b
		}
	}
	full := map[string]map[string]string{}
	n := node("autorouter")
	write := func(name, refer string, act bool, vals map[string]string) {
		pn := node("pass", "name", name)
		if refer != "" {
			pn.Attrs = append(pn.Attrs, Attr{"refer", refer}, Attr{"active", yesno(act)})
		}
		for _, k := range arOrder {
			v, ok := vals[k]
			if !ok {
				continue
			}
			if refer != "" && (full[refer][k] == v || k == "RoutingGrid") {
				// Eagle keeps one routing grid, the Default pass's.
				continue
			}
			pn.add(node("param", "name", k, "value", v))
		}
		n.add(pn)
	}
	for i, p := range arPasses {
		vals := arPass(byNum[i+1])
		act := true
		if b := byNum[i+1]; b != nil {
			act = b[4] != 0
		}
		if vals == nil {
			// Missing: the refer pass with Eagle's own changes.
			vals = map[string]string{}
			for k, v := range full[p.refer] {
				vals[k] = v
			}
			for j := 0; j+1 < len(p.deflt); j += 2 {
				vals[p.deflt[j]] = p.deflt[j+1]
			}
		}
		if p.name == "Default" {
			// The routing grid is the first block's.
			if g := arPass(blocks[0]); g != nil {
				vals["RoutingGrid"] = g["RoutingGrid"]
			}
		}
		full[p.name] = vals
		write(p.name, p.refer, act, vals)
		if p.name == "Default" {
			// Follow-me came with Eagle 6: the Default pass unchanged.
			full["Follow-me"] = vals
			write("Follow-me", "Default", true, vals)
		}
	}
	return n
}
