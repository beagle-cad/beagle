package rules

import (
	"bufio"
	"bytes"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/eagle"
)

// Order lists the parameters Eagle 9.6.1 knows, in the order it writes
// them. Others (like checkGrid of older versions) are dropped on loading a
// .dru file.
var Order = []string{
	"layerSetup", "mtCopper", "mtIsolate",
	"mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia", "mdViaVia",
	"mdSmdPad", "mdSmdVia", "mdSmdSmd", "mdViaViaSameLayer", "mnLayersViaInSmd",
	"mdCopperDimension", "mdDrill", "mdSmdStop",
	"msWidth", "msDrill", "msMicroVia", "msBlindViaRatio",
	"rvPadTop", "rvPadInner", "rvPadBottom", "rvViaOuter", "rvViaInner",
	"rvMicroViaOuter", "rvMicroViaInner",
	"rlMinPadTop", "rlMaxPadTop", "rlMinPadInner", "rlMaxPadInner",
	"rlMinPadBottom", "rlMaxPadBottom", "rlMinViaOuter", "rlMaxViaOuter",
	"rlMinViaInner", "rlMaxViaInner", "rlMinMicroViaOuter", "rlMaxMicroViaOuter",
	"rlMinMicroViaInner", "rlMaxMicroViaInner",
	"psTop", "psBottom", "psFirst", "psElongationLong", "psElongationOffset",
	"mvStopFrame", "mvCreamFrame", "mlMinStopFrame", "mlMaxStopFrame",
	"mlMinCreamFrame", "mlMaxCreamFrame", "mlViaStopLimit",
	"srRoundness", "srMinRoundness", "srMaxRoundness",
	"slThermalIsolate", "slThermalsForVias",
	"dpMaxLengthDifference", "dpGapFactor",
	"checkAngle", "checkFont", "checkRestrict", "checkStop", "checkValues",
	"checkNames", "checkWireStubs", "checkPolygonWidth",
	"useDiameter", "maxErrors",
}

// floatParams are written as floating point numbers: "%f" in .dru files
// and shortest in drawings.
var floatParams = map[string]bool{
	"msBlindViaRatio": true, "rvPadTop": true, "rvPadInner": true, "rvPadBottom": true,
	"rvViaOuter": true, "rvViaInner": true, "rvMicroViaOuter": true, "rvMicroViaInner": true,
	"mvStopFrame": true, "mvCreamFrame": true, "srRoundness": true, "dpGapFactor": true,
}

// ParseDRU reads a .dru file: "description[lang] = text" lines (with \n
// escapes) and "name = value" lines. The descriptions keep their order.
func ParseDRU(data []byte) (descs []*eagle.Description, params map[string]string) {
	params = map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		name, value, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if lang, ok := strings.CutPrefix(name, "description"); ok {
			lang = strings.Trim(lang, "[]")
			if lang == "" {
				lang = "en"
			}
			descs = append(descs, &eagle.Description{Language: lang, Text: strings.ReplaceAll(value, `\n`, "\n")})
			continue
		}
		if name != "" {
			params[name] = value
		}
	}
	return descs, params
}

// LoadDRU builds the design rules of a drawing from a .dru file the way
// Eagle's DRC LOAD does: named after the file, with every known parameter
// (defaults for missing ones).
func LoadDRU(path string, data []byte) *eagle.Designrules {
	descs, params := ParseDRU(data)
	d := &eagle.Designrules{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Descriptions: descs}
	for _, n := range Order {
		v, ok := params[n]
		if !ok {
			v = string(Defaults[n])
		}
		if floatParams[n] {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				v = strconv.FormatFloat(f, 'f', -1, 64)
			}
		}
		d.Params = append(d.Params, &eagle.Param{Name: n, Value: v})
	}
	return d
}

// FormatDRU writes design rules as a .dru file the way Eagle's DRC SAVE
// does.
func FormatDRU(d *eagle.Designrules) []byte {
	var b bytes.Buffer
	for _, desc := range d.Descriptions {
		text := desc.Text
		// Eagle writes one more leading newline than a description has.
		if strings.HasPrefix(text, "\n") {
			text = "\n" + text
		}
		fmt.Fprintf(&b, "description[%s] = %s\r\n", desc.Language, strings.ReplaceAll(text, "\n", `\n`))
	}
	r := FromEagle(d)
	for _, n := range Order {
		v := string(r.Get(n))
		if floatParams[n] {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				v = fmt.Sprintf("%f", f)
			}
		}
		fmt.Fprintf(&b, "%s = %s\r\n", n, v)
	}
	return b.Bytes()
}
