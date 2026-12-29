package mcp

import "fmt"

// helpChecks check that help examples do what their notes say; each
// returns what is wrong ("" when right). TestHelpExamples runs them.
var helpChecks = map[string]func(c *client, p string) string{
	"ADD 'R@test' 'R10' R90 (101.6mm 50.8mm);": func(c *client, p string) string {
		x, isErr := c.call("describe", map[string]any{"path": p, "what": "part", "name": "R10"})
		if isErr || x["gates"].([]any)[0].(map[string]any)["rotation"].(float64) != 90 {
			return fmt.Sprint(x)
		}
		return ""
	},
	"ADD 'DIL8@test' 'U5' (20mm 20mm);":       elementAt("U5", 20, 20),
	"MOVE 'R1' (60mm 60mm);":                  elementAt("R1", 60, 60),
	"MOVE (20.32mm 76.2mm) (25.4mm 101.6mm);": gateAt("R1", 25.4, 101.6, 0),
	"ROTATE R90 (20.32mm 76.2mm);":            gateAt("R1", 20.32, 76.2, 90),
	"COPY (20.32mm 76.2mm) (101.6mm 76.2mm);": partCount(4),
	"DELETE 'R2';":                            missing("R2"),
	"NAME 'R1' 'RLOAD';":                      present("RLOAD"),
	"MIRROR 'R1';":                            field("R1", "side", "bottom"),
	"ROTATE =R90 'U1';":                       field("U1", "rotation", 90.0),
	"LOCK 'R1';":                              field("R1", "locked", true),
	"VALUE 'R1' '4k7';":                       field("R1", "value", "4k7"),
	"VALUE 'R1' '2k'; UNDO; REDO;":            field("R1", "value", "2k"),
	"VALUE 'R1' '2k'; UNDO;":                  field("R1", "value", "1k"),
	"REPLACE 'R1' 'C@test';":                  field("R1", "device", "C"),
	"ADD 'AX4@test' 'R7' (20mm 20mm); ADD 'AX4@test' 'R8' (20mm 30mm); SIGNAL 'N1' 'R7' '1' 'R8' '1';": signalAtLeast("N1", "pads", 2),
	"VIA 'GND' (50mm 10mm);": signalAtLeast("GND", "vias", 1),
	"LAYER 16; POLYGON 'GND' 0.4mm (1mm 1mm) (99mm 1mm) (99mm 79mm) (1mm 79mm) (1mm 1mm); RATSNEST;": signalAtLeast("GND", "polygons", 1),
	"LAYER 1; LINE 'OUT' 0.3mm (26.19mm 43.81mm) (40mm 43.81mm);":                                    signalAtLeast("OUT", "wires", 1),
	"ADD 'INV2N@test' 'IC5' (101.6mm 101.6mm); INVOKE 'IC5' 'B' (127mm 101.6mm); INVOKE 'IC5' 'P' (152.4mm 101.6mm);": func(c *client, p string) string {
		if g := c.must("describe", map[string]any{"path": p, "what": "part", "name": "IC5"})["gates"].([]any); len(g) != 3 {
			return fmt.Sprintf("%d gates placed", len(g))
		}
		return ""
	},
	"NET 'CLK' (35.56mm 55.88mm) (30.48mm 55.88mm);": func(c *client, p string) string {
		n, isErr := c.call("describe", map[string]any{"path": p, "what": "net", "name": "CLK"})
		if isErr || len(n["pins"].([]any)) != 1 {
			return fmt.Sprint(n)
		}
		return ""
	},
	"EDIT S.sym; PIN 'A' pas short R0 (-7.62mm 0); PIN 'B' pas short R180 (7.62mm 0); EDIT S.pac; SMD 1mm 1mm '1' (-1mm 0); SMD 1mm 1mm '2' (1mm 0); EDIT S.dev; ADD S 'G$1' (0 0); PACKAGE S ''; CONNECT G$1.A 1 G$1.B 2;": libHas("deviceset", "S"),
	"EDIT TH.pac; CHANGE DRILL 0.8mm; PAD 1.6mm square '1' (0 0); PAD 1.6mm round '2' (2.54mm 0);":                                                                                                                          libHas("package", "TH"),
	"EDIT C0805.pac; SMD 1.0mm 1.3mm '1' (-0.95mm 0); SMD 1.0mm 1.3mm '2' (0.95mm 0);":                                                                                                                                      libHas("package", "C0805"),
	"EDIT JUNK.sym; LAYER 94; LINE 0.254 (0 0) (5mm 0); REMOVE JUNK.sym;": func(c *client, p string) string {
		if m := c.must("describe", map[string]any{"path": p, "what": "library", "filter": "JUNK"}); m["total"].(float64) != 0 {
			return "JUNK.sym is still there"
		}
		return ""
	},
}

func describePart(c *client, p, name string) (map[string]any, bool) {
	return c.call("describe", map[string]any{"path": p, "what": "part", "name": name})
}

func elementAt(name string, x, y float64) func(c *client, p string) string {
	return func(c *client, p string) string {
		e, isErr := describePart(c, p, name)
		if isErr || e["x"].(float64) != x || e["y"].(float64) != y {
			return fmt.Sprint(e)
		}
		return ""
	}
}

func gateAt(name string, x, y, rot float64) func(c *client, p string) string {
	return func(c *client, p string) string {
		e, isErr := describePart(c, p, name)
		if isErr {
			return fmt.Sprint(e)
		}
		g := e["gates"].([]any)[0].(map[string]any)
		if g["x"].(float64) != x || g["y"].(float64) != y || g["rotation"].(float64) != rot {
			return fmt.Sprint(g)
		}
		return ""
	}
}

func field(name, f string, want any) func(c *client, p string) string {
	return func(c *client, p string) string {
		e, isErr := describePart(c, p, name)
		if isErr || e[f] != want {
			return fmt.Sprintf("%s %v, want %v", f, e[f], want)
		}
		return ""
	}
}

func missing(name string) func(c *client, p string) string {
	return func(c *client, p string) string {
		if _, isErr := describePart(c, p, name); !isErr {
			return name + " is still there"
		}
		return ""
	}
}

func present(name string) func(c *client, p string) string {
	return func(c *client, p string) string {
		if _, isErr := describePart(c, p, name); isErr {
			return "no " + name
		}
		return ""
	}
}

func partCount(n float64) func(c *client, p string) string {
	return func(c *client, p string) string {
		if s := c.must("describe", map[string]any{"path": p}); s["parts"].(float64) != n {
			return fmt.Sprintf("%v parts, want %v", s["parts"], n)
		}
		return ""
	}
}

func signalAtLeast(name, f string, atLeast float64) func(c *client, p string) string {
	return func(c *client, p string) string {
		s, isErr := c.call("describe", map[string]any{"path": p, "what": "net", "name": name})
		if isErr {
			return fmt.Sprint(s)
		}
		v, _ := s[f].(float64)
		if l, ok := s[f].([]any); ok {
			v = float64(len(l))
		}
		if v < atLeast {
			return fmt.Sprintf("%s %v, want at least %v", f, s[f], atLeast)
		}
		return ""
	}
}

func libHas(kind, name string) func(c *client, p string) string {
	return func(c *client, p string) string {
		for _, x := range c.must("describe", map[string]any{"path": p, "what": "library"})["items"].([]any) {
			m := x.(map[string]any)
			if m["kind"] == kind && m["name"] == name {
				return ""
			}
		}
		return "no " + kind + " " + name
	}
}
