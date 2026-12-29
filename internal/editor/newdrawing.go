package editor

import (
	"bytes"
	"embed"

	"beagle/internal/eagle"
)

// The templates hold the defaults of new drawings: layer tables, grids,
// net classes, and for boards the design rules, autorouter passes and
// preview colors, with Eagle's default values. The design rules
// description is Beagle's own.
//
//go:embed templates/new.sch templates/new.brd templates/new.lbr
var templates embed.FS

// NewDrawing returns an empty drawing of the given kind, as Eagle creates
// for File > New.
func NewDrawing(kind DrawingKind) *eagle.File {
	name := map[DrawingKind]string{Schematic: "new.sch", Board: "new.brd", Library: "new.lbr"}[kind]
	b, err := templates.ReadFile("templates/" + name)
	if err != nil {
		panic(err)
	}
	f, err := eagle.Read(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	// Vertical texts read as the User interface options say.
	if v := SharedSettings.UI.VerticalText; v == "down" && f.Drawing.Settings != nil {
		for _, s := range f.Drawing.Settings.Settings {
			if s.Verticaltext.Set {
				s.Verticaltext.V = v
			}
		}
	}
	return f
}
