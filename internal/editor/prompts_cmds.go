package editor

import (
	"fmt"
	"math"
	"strings"

	"beagle/internal/eagle"
)

// The status bar prompts of commands part way through (Eagle's).

// MOVE with an object attached names it before "(Left-click to place
// object)" where Eagle does (a text: the parentheses alone); with a group,
// "(Left-click to place group)".
func (c *moveCmd) StatusPrompt(e *Editor) string {
	if c.group {
		return "(Left-click to place group)"
	}
	if c.sel == nil {
		return ""
	}
	if l := e.ObjectLabel(c.sel.Ref); l != "" {
		return l + " (Left-click to place object)"
	}
	return "(Left-click to place object)"
}

func (c *copyCmd) StatusPrompt(e *Editor) string {
	if c.sel != nil || c.clip != nil {
		return "Left-click to place object"
	}
	return ""
}

func (c *routeCmd) StatusPrompt(e *Editor) string {
	if !c.have || c.sig == nil {
		if c.shown != nil {
			// The signal routed last stays named until a right click.
			return "Signal: " + c.shown.Name + ", Class: " + e.classLabel(c.shown.Class) + " " + firstPrompt("ROUTE", e.Kind)
		}
		return ""
	}
	if c.nextLayer != 0 && c.nextShown {
		return "Signal: " + c.sig.Name + ", Class: " + e.classLabel(c.sig.Class) + e.nextLayerPrompt(c)
	}
	return "Signal: " + c.sig.Name + ", Class: " + e.classLabel(c.sig.Class) +
		" Left-click to place wire (double-click ends wire), Press SPACE to change layers, or Press ENTER to complete the route using Quick Route."
}

func (c *groupCmd) StatusPrompt(e *Editor) string {
	if len(c.pts) > 0 && !c.closed {
		return "Left-click to define group polygon edges (right-click closes polygon)"
	}
	if c.closed && len(e.Group) == 0 {
		// A group polygon (or rectangle) that took nothing, as Eagle says.
		return "Group is empty! " + firstPrompts["GROUP"]
	}
	return ""
}

func (c *wireCmd) StatusPrompt(e *Editor) string {
	if a := e.Active(); c.have && (a == "LINE" || a == "WIRE") {
		return "Left-click to draw line (double-click ends line)"
	}
	return ""
}

func (c *polygonCmd) StatusPrompt(e *Editor) string {
	if len(c.pts) > 0 {
		return "Left-click to draw polygon edges (double-click closes polygon)"
	}
	return ""
}

func (c *rectCmd) StatusPrompt(e *Editor) string {
	if c.have {
		return "Left-click to draw rectangle"
	}
	return ""
}

func (c *signalCmd) StatusPrompt(e *Editor) string {
	if c.first != nil {
		return "Left-click on pad to define signal (double-click ends signal)"
	}
	return ""
}

func (c *pinswapCmd) StatusPrompt(e *Editor) string {
	if c.first != nil || c.pad != nil {
		return "Left-click to select second pin to swap"
	}
	return ""
}

// After a first signal, Eagle drops "or click GO to optimize all".
func (c *optimizeCmd) StatusPrompt(e *Editor) string {
	if c.did {
		if e.Kind == Schematic {
			return "Left-click to select net or bus segment to optimize"
		}
		return "Left-click to select signal to optimize"
	}
	return ""
}

func (c *arcCmd) StatusPrompt(e *Editor) string {
	switch len(c.pts) {
	case 1:
		return "Left-click to define arc's diameter and center"
	case 2:
		return "Left-click to define arc's end point"
	}
	return ""
}

func (c *circleCmd) StatusPrompt(e *Editor) string {
	if c.have {
		return "Left-click to define circle's radius"
	}
	return ""
}

func (c *splineCmd) StatusPrompt(e *Editor) string {
	if len(c.pts) > 0 {
		return "Left-click to define spline control point. Left-click twice to terminate."
	}
	return ""
}

func (c *dimensionCmd) StatusPrompt(e *Editor) string {
	if len(c.pts) > 0 {
		return "Left-click to draw dimension"
	}
	return ""
}

// CHANGE with a property: "Left-click on object to change Width".
func (c *changeCmd) StatusPrompt(e *Editor) string {
	if c.option == "" {
		return ""
	}
	if n, ok := changeNames[c.option]; ok {
		return "Left-click on object to change " + n
	}
	o := strings.ToLower(c.option)
	return "Left-click on object to change " + strings.ToUpper(o[:1]) + o[1:]
}

// changeNames are CHANGE's properties Eagle's prompt writes in two words.
var changeNames = map[string]string{"SWAPLEVEL": "SwapLevel", "ADDLEVEL": "AddLevel"}

// ALIGN with no group: Eagle says so before GROUP's prompt.
func (c *alignCmd) StatusPrompt(e *Editor) string {
	if len(e.Group) == 0 {
		if c.grp != nil && len(c.grp.pts) > 0 {
			return "No group defined! " + c.grp.StatusPrompt(e)
		}
		return "No group defined! " + firstPrompts["GROUP"]
	}
	return ""
}

func (c *splitCmd) StatusPrompt(e *Editor) string {
	if c.w != nil {
		return "Left-click to place wire"
	}
	return ""
}

func (c *sliceCmd) StatusPrompt(e *Editor) string {
	switch {
	case c.have && c.none:
		return "No lines sliced! Left-click to define slice line"
	case c.have:
		return "Left-click to define slice line"
	}
	return ""
}

// NET and BUS while drawing. Eagle puts the net in front once it is known:
// started on a net ("Net: +5V, Class: 1 PWR Left-click to draw net
// wire ..."), or a new one once its first wire is drawn ("Net: N$17, ...").
func (c *netCmd) StatusPrompt(e *Editor) string {
	if !c.have {
		return ""
	}
	if c.bus {
		return "Left-click to draw bus wire (double-click ends bus)"
	}
	const draw = "Left-click to draw net wire (double-click ends net)"
	owner := c.owner
	if owner == nil {
		if nw, ok, _ := e.wireAt(c.last, false, nil); ok {
			owner = nw.owner
		}
	}
	if n, ok := owner.(*eagle.Net); ok {
		return e.ObjectLabel(Ref{Owner: n}) + " " + draw
	}
	return draw
}

// rotationHolder is implemented by commands with an orientation for what
// they place or turn: the parameter toolbar's Angle, spin and mirror.
type rotationHolder interface{ rotation() *eagle.Rotation }

func (c *rotateCmd) rotation() *eagle.Rotation { return &c.rot }
func (c *addCmd) rotation() *eagle.Rotation    { return &c.rot }
func (c *textCmd) rotation() *eagle.Rotation   { return &c.rot }
func (c *pasteCmd) rotation() *eagle.Rotation  { return &c.rot }
func (c *copyCmd) rotation() *eagle.Rotation   { return &c.rot }
func (c *invokeCmd) rotation() *eagle.Rotation { return &c.rot }

// ActiveRotation is the active command's orientation (false: it has none).
func (e *Editor) ActiveRotation() (eagle.Rotation, bool) {
	if h, ok := e.active.(rotationHolder); ok {
		return *h.rotation(), true
	}
	if c, ok := e.active.(*moveCmd); ok && c.sel != nil {
		// MOVE: the orientation of the object attached.
		if r := rotOf(c.sel.Obj); r != nil {
			return *r, true
		}
	}
	return eagle.Rotation{}, false
}

// turnAttached gives the object MOVE has attached the orientation r: it
// turns and mirrors about the grab point, as MOVE's right click and MIRROR
// do, and takes the spin flag.
func (c *moveCmd) turnAttached(e *Editor, r eagle.Rotation) {
	cur := rotOf(c.sel.Obj)
	if cur == nil {
		return
	}
	c.settle(e)
	if r.Mirror != cur.Mirror {
		e.Change()
		e.mirrorRef(c.sel.Ref, c.grab)
	}
	if d := r.Angle - cur.Angle; d != 0 {
		c.rotateAttached(e, d)
	}
	cur.Spin = r.Spin
}

// SetActiveRotation sets it, as the command's orientation parameter
// ("R90", "SMR45") does; a schematic takes multiples of 90 degrees only.
func (e *Editor) SetActiveRotation(r eagle.Rotation) error {
	if ok, err := e.setMoveRotation(r); ok {
		return err
	}
	h, ok := e.active.(rotationHolder)
	if !ok {
		return nil
	}
	if e.Kind == Schematic && math.Mod(r.Angle, 90) != 0 {
		return fmt.Errorf("non orthogonal orientations can only be used in a board or footprint")
	}
	*h.rotation() = r
	return nil
}

// setMoveRotation is SetActiveRotation for MOVE with an object attached.
func (e *Editor) setMoveRotation(r eagle.Rotation) (bool, error) {
	c, ok := e.active.(*moveCmd)
	if !ok || c.sel == nil {
		return false, nil
	}
	if e.Kind == Schematic && math.Mod(r.Angle, 90) != 0 {
		return true, fmt.Errorf("non orthogonal orientations can only be used in a board or footprint")
	}
	c.turnAttached(e, r)
	return true, nil
}

// ActiveArc reports ARC's direction and cap for the parameter toolbar
// (Clockwise / Counterclockwise, Flat / Round arc caps).
func (e *Editor) ActiveArc() (cw bool, flat bool, ok bool) {
	if _, ok := e.active.(*arcCmd); !ok {
		return false, false, false
	}
	return !e.Params.ArcCCW, e.Params.Cap == "flat", true
}

// SetActiveArc sets them, as ARC's CW/CCW and ROUND/FLAT parameters do.
func (e *Editor) SetActiveArc(cw, flat bool) {
	if _, ok := e.active.(*arcCmd); !ok {
		return
	}
	e.Params.ArcCCW = !cw
	e.Params.Cap = "round"
	if flat {
		e.Params.Cap = "flat"
	}
}

func (c *labelCmd) rotation() *eagle.Rotation { return &c.rot }

// ActiveXref reports LABEL's Xref Off / Xref On for the parameter toolbar.
func (e *Editor) ActiveXref() (on, ok bool) {
	c, ok := e.active.(*labelCmd)
	if !ok {
		return false, false
	}
	return c.xref, true
}

// SetActiveXref sets it, as LABEL's XREF parameter does.
func (e *Editor) SetActiveXref(on bool) {
	if c, ok := e.active.(*labelCmd); ok {
		c.xref = on
	}
}

// PortDir is the direction of new ports (PORT's Direction:, "io" until
// one is chosen).
func (e *Editor) PortDir() string {
	if e.hier.portDir == "" {
		return "io"
	}
	return e.hier.portDir
}

// SetPortDir sets it, as PORT's direction parameter does.
func (e *Editor) SetPortDir(d string) {
	if portDirections[d] {
		e.hier.portDir = d
	}
}

// ActiveFanout reports FANOUT's mode (Fanout Device / Fanout Signal) and
// direction (OUT, IN, ALTERNATE; "" is OUT) for the parameter toolbar.
func (e *Editor) ActiveFanout() (signal bool, dir string, ok bool) {
	c, ok := e.active.(*fanoutCmd)
	if !ok {
		return false, "", false
	}
	dir = c.dir
	if dir == "" {
		dir = "OUT"
	}
	return c.signal, dir, true
}

// SetActiveFanout sets them, as FANOUT's DEVICE/SIGNAL and OUT/IN/ALTERNATE
// parameters do.
func (e *Editor) SetActiveFanout(signal bool, dir string) {
	if c, ok := e.active.(*fanoutCmd); ok {
		c.signal, c.dir = signal, dir
	}
}

// FRAME after its first corner.
func (c *frameCmd) StatusPrompt(e *Editor) string {
	if c.have {
		return "Left-click to draw frame"
	}
	return ""
}

// MEANDER with a wire chosen.
func (c *meanderCmd) StatusPrompt(e *Editor) string {
	if c.wire != nil {
		return "Left-click to place meander"
	}
	return ""
}

// TECHNOLOGY in a schematic or board (CHANGE TECHNOLOGY's prompt).
func (c *technologyCmd) StatusPrompt(e *Editor) string {
	if e.libDeviceset() == nil && (e.Kind == Schematic || e.Kind == Board) {
		return "Left-click on object to change Technology"
	}
	return ""
}

// StatusPrompt is LABEL's while the label hangs at the mouse: Eagle's
// " Left-click to place label", with its leading space.
func (c *labelCmd) StatusPrompt(e *Editor) string {
	if c.seg != nil {
		return " Left-click to place label"
	}
	return ""
}

// BREAKOUTSEL once the nets are chosen.
func (c *breakoutBusCmd) StatusPrompt(e *Editor) string {
	if c.pick == pickSome && c.where != nil && len(c.only) > 0 {
		return "Left-click to place group, right-click to reverse order"
	}
	return ""
}
