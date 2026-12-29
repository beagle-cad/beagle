package cam

import (
	"bytes"
	"fmt"
	"strconv"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/scene"
)

// dxfNum formats a coordinate as Eagle does: converted from internal
// units with the reciprocal, shortest round-trip form.
func dxfNum(mm float64) string {
	u := float64(eagle.FromMM(mm))
	return strconv.FormatFloat(u*(1.0/eagle.UnitsPerMM), 'g', -1, 64)
}

// julianDay returns the Julian date of t (DXF $TDCREATE).
func julianDay(t time.Time) float64 {
	return float64(t.Unix())/86400 + 2440587.5
}

// dxfDrawing writes the board outline as closed polylines (layer
// "outline") and the drills as circles (layers drills_PTH and
// drills_NPTH), with LF line ends and none after EOF.
func dxfDrawing(sc *scene.Scene, name string, now time.Time) []byte {
	var b bytes.Buffer
	pair := func(code int, v string) { fmt.Fprintf(&b, "%d\n%s\n", code, v) }
	pair(0, "SECTION")
	pair(2, "HEADER")
	pair(9, "$ANGDIR")
	pair(70, "1")
	pair(9, "$AUNITS")
	pair(70, "0")
	pair(9, "$PROJECTNAME")
	pair(1, name)
	pair(9, "$TDCREATE")
	pair(40, strconv.FormatFloat(julianDay(now), 'f', 8, 64))
	pair(9, "$INSUNITS")
	pair(70, "4")
	pair(0, "ENDSEC")
	pair(0, "SECTION")
	pair(2, "ENTITIES")
	for _, path := range scene.OutlinePaths(sc) {
		pair(0, "POLYLINE")
		pair(66, "1")
		pair(8, "outline")
		pair(10, "0.0")
		pair(20, "0.0")
		pair(30, "0.0")
		pair(70, "1")
		for _, p := range path {
			pair(0, "VERTEX")
			pair(8, "0")
			pair(10, dxfNum(p.X))
			pair(20, dxfNum(p.Y))
			pair(30, "0")
		}
		pair(0, "SEQEND")
	}
	for _, d := range sc.Drills {
		layer := "drills_PTH"
		if !d.Plated {
			layer = "drills_NPTH"
		}
		pair(0, "CIRCLE")
		pair(8, layer)
		pair(10, dxfNum(d.At.X))
		pair(20, dxfNum(d.At.Y))
		pair(30, "0")
		u := float64(eagle.FromMM(d.Dia))
		pair(40, strconv.FormatFloat(u*(1.0/eagle.UnitsPerMM)/2, 'g', -1, 64))
	}
	pair(0, "ENDSEC")
	pair(0, "EOF")
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
