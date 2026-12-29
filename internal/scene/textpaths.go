package scene

import "beagle/internal/geom"

// TextPaths lays out a text and returns its stroke centerlines in world
// coordinates and the stroke width (the vector font's strokes; other
// fonts have none). The User Language's UL_TEXT.wires() uses it.
func TextPaths(t TextSpec) ([][]geom.Pt, float64) {
	_, _, p := textGeometry(t)
	return p.Paths, p.W
}
