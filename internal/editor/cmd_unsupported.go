package editor

import (
	"fmt"

	"beagle/internal/command"
)

// Commands of Eagle's 3D models, SPICE simulation and Fusion 360 services are out of
// Beagle's scope; they are known (so scripts get a clear message instead
// of "unknown command") but do nothing.
var unsupported = map[string]string{
	"EDIT3D":         "3D models",
	"CUSTOM3D":       "3D models",
	"OVERRIDEREMOVE": "3D models",
	"LAUNCH":         "the web package generator",
	"FUSIONSYNC":     "Fusion 360",
	"FUSIONTEAM":     "Fusion Team",
	"MANUFACTURING":  "Fusion's manufacturing view (use the CAM processor)",
	"SIM":            "SPICE simulation",
	"SIMOPTOGGLE":    "SPICE simulation",
	"ADDMODEL":       "SPICE simulation",
	"REMOVEMODEL":    "SPICE simulation",
	"MAPTOMODEL":     "SPICE simulation",
	"SOURCESETUP":    "SPICE simulation",
	"DSOURCESETUP":   "SPICE simulation",
	"VPROBE":         "SPICE simulation",
	"VPPROBE":        "SPICE simulation",
}

func init() {
	for name, what := range unsupported {
		register(name, func(e *Editor) Command { return &unsupportedCmd{name: name, what: what} })
	}
}

type unsupportedCmd struct {
	name, what string
	used       bool
}

func (c *unsupportedCmd) Param(e *Editor, t command.Token) (bool, error) {
	c.used = true
	return true, nil // parameters are accepted and ignored
}

func (c *unsupportedCmd) Click(e *Editor, cl Click) error {
	return fmt.Errorf("%s: %s isn't supported by Beagle", c.name, c.what)
}

func (c *unsupportedCmd) End(e *Editor) error {
	return fmt.Errorf("%s: %s isn't supported by Beagle", c.name, c.what)
}
