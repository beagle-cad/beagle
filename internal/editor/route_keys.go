package editor

import (
	"fmt"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// keyHandler is implemented by commands that take keys while they run
// (ROUTE's Space and Enter).
type keyHandler interface {
	Key(e *Editor, name string) (bool, error)
}

// CommandKey gives a key ("space", "enter") to the active command; false
// when the command does not take it.
func (e *Editor) CommandKey(name string) (bool, error) {
	k, ok := e.active.(keyHandler)
	if !ok {
		return false, nil
	}
	e.settle()
	defer e.endOp()
	return k.Key(e, name)
}

// Key is ROUTE's keys while a route is begun, as Eagle 9.6.1's:
// Space picks the next copper
// layer of the layer setup in turn ("Next Layer: Bottom"; after
// the last none again); the next click ends its segment on the layer
// routed and places a via there. Enter places the segment to the cursor
// and ends the route (see enterEnd).
func (c *routeCmd) Key(e *Editor, name string) (bool, error) {
	if !c.have {
		return false, nil
	}
	switch name {
	case "space":
		c.nextLayer, c.nextShown = e.nextRouteLayer(c.layer, c.nextLayer), true
		e.rev++
		return true, nil
	case "enter":
		return true, c.enterEnd(e)
	}
	return false, nil
}

// nextRouteLayer is the layer Space picks after next (0: none yet): the
// copper layers of the layer setup after the one routed, in order and
// round, then none.
func (e *Editor) nextRouteLayer(cur, next int) int {
	stack := e.copperStack()
	var order []int
	for i, l := range stack {
		if l == cur {
			order = append(append(order, stack[i+1:]...), stack[:i]...)
			break
		}
	}
	if order == nil {
		order = stack
	}
	if next == 0 {
		if len(order) == 0 {
			return 0
		}
		return order[0]
	}
	for i, l := range order {
		if l == next && i+1 < len(order) {
			return order[i+1]
		}
	}
	return 0
}

// RouteLayers are the layers a route may change to (the center button's
// Layer dialog lists them): the copper layers of the layer setup.
func (e *Editor) RouteLayers() []int { return e.copperStack() }

// RouteLayer is the layer the begun route is on.
func (e *Editor) RouteLayer() int {
	if c, ok := e.active.(*routeCmd); ok && c.have {
		if c.nextLayer != 0 {
			return c.nextLayer
		}
		return c.layer
	}
	return e.Layer
}

// SetRouteNextLayer is the Layer dialog's choice while a route is begun:
// as Space's, without "Next Layer" in the prompt (Eagle's).
func (e *Editor) SetRouteNextLayer(l int) bool {
	c, ok := e.active.(*routeCmd)
	if !ok || !c.have {
		return false
	}
	if l == c.layer {
		l = 0
	}
	c.nextLayer, c.nextShown = l, false
	e.rev++
	return true
}

// RouteBegun reports whether ROUTE has a route begun (the center button
// then opens the Layer dialog for the next layer).
func (e *Editor) RouteBegun() bool {
	c, ok := e.active.(*routeCmd)
	return ok && c.have
}

// enterEnd is Enter: the segment to the cursor, and the route ends
// there. Eagle's prompt says Enter completes the route with Quick Route,
// but Eagle 9.6.1 routes nothing further, even 1.27 mm straight on to the
// pad.
func (c *routeCmd) enterEnd(e *Editor) error {
	at := e.Cursor
	if err := c.Click(e, Click{At: at, Pos: at}); err != nil {
		return err
	}
	if !c.have {
		return nil // reached the end
	}
	// The airwire routed goes (Eagle writes none for the signal until
	// the ratsnest is worked out again) and the route ends, the prompt
	// back at its first (no signal named).
	if c.target != nil && c.airAt >= 0 && c.airAt < len(c.sig.Items) {
		if w, ok := c.sig.Items[c.airAt].(*eagle.Wire); ok && w.Layer == 19 {
			c.sig.Items = append(c.sig.Items[:c.airAt:c.airAt], c.sig.Items[c.airAt+1:]...)
		}
	}
	*c = routeCmd{}
	return nil
}

// layerChangeVia ends a segment at p with a via to the next layer
// (Space's or the Layer dialog's), unless a through contact is there.
func (c *routeCmd) layerChangeVia(e *Editor, p geom.Pt) {
	if !e.throughContactAt(p) {
		v := eagle.NewVia()
		v.X, v.Y = coord(p.X), coord(p.Y)
		v.Extent = "1-16"
		v.Drill = max(e.viaDrill(), c.minDrill)
		if e.Params.Diameter > 0 {
			v.Diameter = e.Params.Diameter
		}
		v.Shape = e.Params.ViaShape
		c.sig.Items = append(c.sig.Items, v)
	}
	e.Layer = c.nextLayer
	c.layer, c.prev, c.nextLayer, c.nextShown = c.nextLayer, nil, 0, false
}

// nextLayerPrompt is the prompt's "Next Layer" part after Space.
func (e *Editor) nextLayerPrompt(c *routeCmd) string {
	name := fmt.Sprint(c.nextLayer)
	if d := e.File.Drawing; d != nil && d.Layers != nil {
		for _, l := range d.Layers.Layers {
			if l.Number == c.nextLayer {
				name = l.Name
			}
		}
	}
	return " Left-click to place wire (double-click ends wire) ◆ Next Layer: " + name
}
