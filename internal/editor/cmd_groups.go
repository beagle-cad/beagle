package editor

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Persistent groups (NEWGROUP, EDITGROUP, UNGROUP) are named sets of
// objects saved in the drawing: a <schematic_group> or <board_group> in
// <groups>, and the group names in the members' grouprefs attributes.

func init() {
	register("NEWGROUP", func(e *Editor) Command { return &newGroupCmd{} })
	register("EDITGROUP", func(e *Editor) Command { return &editGroupCmd{} })
	register("UNGROUP", func(e *Editor) Command { return &ungroupCmd{} })
}

// pgroup is a persistent group of a schematic or board.
type pgroup struct {
	Name       *string
	Selectable *eagle.Opt[bool]
	Refs       *eagle.Opt[string] // groups this group is a member of
	Obj        any                // *eagle.SchematicGroup or *eagle.BoardGroup
}

// groupsElem returns the drawing's <groups> (nil in libraries), creating it
// when create is set.
func (e *Editor) groupsElem(create bool) *eagle.Groups {
	d := e.File.Drawing
	var p **eagle.Groups
	switch {
	case e.Kind == Schematic && d.Schematic != nil:
		p = &d.Schematic.Groups
	case e.Kind == Board && d.Board != nil:
		p = &d.Board.Groups
	default:
		return nil
	}
	if *p == nil && create {
		*p = eagle.NewGroups()
	}
	return *p
}

// persistentGroups lists the drawing's groups in file order.
func (e *Editor) persistentGroups() []pgroup {
	gs := e.groupsElem(false)
	if gs == nil {
		return nil
	}
	var out []pgroup
	for _, g := range gs.SchematicGroups {
		out = append(out, pgroup{&g.Name, &g.Selectable, &g.Grouprefs, g})
	}
	for _, g := range gs.BoardGroups {
		out = append(out, pgroup{&g.Name, &g.Selectable, &g.Grouprefs, g})
	}
	return out
}

// findGroup returns the group of that name (names are case insensitive).
func (e *Editor) findGroup(name string) (pgroup, bool) {
	for _, g := range e.persistentGroups() {
		if strings.EqualFold(*g.Name, name) {
			return g, true
		}
	}
	return pgroup{}, false
}

// grouprefsOf returns the grouprefs attribute of an object that can be a
// group member (nil for others).
func grouprefsOf(obj any) *eagle.Opt[string] {
	switch o := obj.(type) {
	case *eagle.Wire:
		return &o.Grouprefs
	case *eagle.Text:
		return &o.Grouprefs
	case *eagle.Circle:
		return &o.Grouprefs
	case *eagle.Rectangle:
		return &o.Grouprefs
	case *eagle.Polygon:
		return &o.Grouprefs
	case *eagle.Frame:
		return &o.Grouprefs
	case *eagle.Hole:
		return &o.Grouprefs
	case *eagle.Dimension:
		return &o.Grouprefs
	case *eagle.Instance:
		return &o.Grouprefs
	case *eagle.Element:
		return &o.Grouprefs
	case *eagle.Via:
		return &o.Grouprefs
	case *eagle.Junction:
		return &o.Grouprefs
	case *eagle.Label:
		return &o.Grouprefs
	case *eagle.Probe:
		return &o.Grouprefs
	case *eagle.SchematicGroup:
		return &o.Grouprefs
	case *eagle.BoardGroup:
		return &o.Grouprefs
	}
	return nil
}

// refNames splits a grouprefs value.
func refNames(r *eagle.Opt[string]) []string {
	if r == nil || !r.Set {
		return nil
	}
	return strings.Fields(r.V)
}

// hasRef reports whether a grouprefs value names the group.
func hasRef(r *eagle.Opt[string], name string) bool {
	for _, n := range refNames(r) {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// addRef appends a group name to a grouprefs value.
func addRef(r *eagle.Opt[string], name string) {
	if r == nil || hasRef(r, name) {
		return
	}
	*r = eagle.Some(strings.Join(append(refNames(r), name), " "))
}

// removeRef drops a group name from a grouprefs value.
func removeRef(r *eagle.Opt[string], name string) bool {
	if !hasRef(r, name) {
		return false
	}
	var keep []string
	for _, n := range refNames(r) {
		if !strings.EqualFold(n, name) {
			keep = append(keep, n)
		}
	}
	if len(keep) == 0 {
		*r = eagle.Opt[string]{}
	} else {
		*r = eagle.Some(strings.Join(keep, " "))
	}
	return true
}

// eachGrouprefs calls f with the grouprefs of every object of the drawing
// that can be a group member (all sheets of a schematic).
func (e *Editor) eachGrouprefs(f func(obj any, r *eagle.Opt[string])) {
	d := e.File.Drawing
	switch e.Kind {
	case Schematic:
		if s := d.Schematic; s != nil {
			walkGrouprefs(f, s.Sheets, s.Groups)
		}
	case Board:
		if b := d.Board; b != nil {
			walkGrouprefs(f, b.Plain, b.Elements, b.Signals, b.Groups)
		}
	}
}

// clearGrouprefs removes the group memberships of the objects in roots
// (copies do not belong to the groups of their originals).
func clearGrouprefs(roots ...any) {
	walkGrouprefs(func(_ any, r *eagle.Opt[string]) { *r = eagle.Opt[string]{} }, roots...)
}

// walkGrouprefs calls f for each object in roots that can be a group
// member.
func walkGrouprefs(f func(obj any, r *eagle.Opt[string]), roots ...any) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Pointer:
			if v.IsNil() {
				return
			}
			if r := grouprefsOf(v.Interface()); r != nil {
				f(v.Interface(), r)
			}
			if v.Elem().Kind() == reflect.Struct {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if fv := v.Field(i); fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Slice || fv.Kind() == reflect.Interface {
					walk(fv)
				}
			}
		}
	}
	for _, r := range roots {
		walk(reflect.ValueOf(r))
	}
}

// groupMembers returns the objects that belong to a group.
func (e *Editor) groupMembers(name string) []any {
	var out []any
	e.eachGrouprefs(func(obj any, r *eagle.Opt[string]) {
		if hasRef(r, name) {
			out = append(out, obj)
		}
	})
	return out
}

// groupNoteText is the compatibility note Eagle writes into drawings that
// have persistent groups.
const groupNoteText = "\nSince Version 9.5, EAGLE supports persistent groups with\nschematics, and board files. Those persistent groups\nwill not be understood (or retained) with this version.\n"

func isGroupNote(n *eagle.Note) bool {
	return n.Version == "9.5" && strings.Contains(n.Text, "persistent groups")
}

// syncGroupNote adds the compatibility note about persistent groups when
// the drawing has groups, and removes it when it has none.
func (e *Editor) syncGroupNote() {
	if e.Kind != Schematic && e.Kind != Board {
		return
	}
	has := len(e.persistentGroups()) > 0
	if gs := e.groupsElem(false); gs != nil && !has {
		// Eagle writes no empty <groups>.
		switch e.Kind {
		case Schematic:
			e.File.Drawing.Schematic.Groups = nil
		case Board:
			e.File.Drawing.Board.Groups = nil
		}
	}
	x := e.File.Eagle
	found := false
	for _, c := range []*eagle.Compatibility{x.Compatibility, x.Compatibility2} {
		if c == nil {
			continue
		}
		out := c.Notes[:0]
		for _, n := range c.Notes {
			if isGroupNote(n) {
				if has && !found {
					found = true
					out = append(out, n)
				}
				continue
			}
			out = append(out, n)
		}
		c.Notes = out
	}
	if x.Compatibility2 != nil && len(x.Compatibility2.Notes) == 0 && len(x.Compatibility2.Unknown) == 0 {
		x.Compatibility2 = nil
	}
	if !has || found {
		return
	}
	if x.Compatibility2 == nil {
		x.Compatibility2 = eagle.NewCompatibility()
	}
	n := &eagle.Note{Version: "9.5", Severity: "warning", Text: groupNoteText}
	// Eagle writes it before the note about SPICE data (version 8.4).
	notes := x.Compatibility2.Notes
	i := len(notes)
	for j, o := range notes {
		if o.Version == "8.4" {
			i = j
			break
		}
	}
	x.Compatibility2.Notes = append(notes[:i:i], append([]*eagle.Note{n}, notes[i:]...)...)
}

// checkGroupName validates the name of a new or renamed group.
func (e *Editor) checkGroupName(name string) error {
	if name == "" || strings.ContainsAny(name, " \t") {
		return fmt.Errorf("invalid group name '%s'", name)
	}
	// Group names share the name space of parts (elements).
	if _, ok := e.findGroup(name); ok || e.partExists(name) {
		return fmt.Errorf("Name '%s' already exists", name)
	}
	return nil
}

// newGroup adds a group with the given members.
func (e *Editor) newGroup(name string, selectable bool, members []any) {
	gs := e.groupsElem(true)
	switch e.Kind {
	case Schematic:
		g := eagle.NewSchematicGroup()
		g.Name = name
		if !selectable {
			g.Selectable = eagle.Some(false)
		}
		gs.SchematicGroups = append(gs.SchematicGroups, g)
	case Board:
		g := eagle.NewBoardGroup()
		g.Name = name
		if !selectable {
			g.Selectable = eagle.Some(false)
		}
		gs.BoardGroups = append(gs.BoardGroups, g)
	}
	for _, m := range members {
		addRef(grouprefsOf(m), name)
	}
	e.syncGroupNote()
}

// removeGroup deletes a group; its members stay in the drawing.
func (e *Editor) removeGroup(g pgroup) {
	name := *g.Name
	e.eachGrouprefs(func(_ any, r *eagle.Opt[string]) { removeRef(r, name) })
	if gs := e.groupsElem(false); gs != nil {
		for i, x := range gs.SchematicGroups {
			if x == g.Obj {
				gs.SchematicGroups = append(gs.SchematicGroups[:i], gs.SchematicGroups[i+1:]...)
			}
		}
		for i, x := range gs.BoardGroups {
			if x == g.Obj {
				gs.BoardGroups = append(gs.BoardGroups[:i], gs.BoardGroups[i+1:]...)
			}
		}
	}
	e.syncGroupNote()
}

// selectedMembers returns the objects of the selection (GROUP) that can be
// group members.
func (e *Editor) selectedMembers() []any {
	var out []any
	seen := map[any]bool{}
	for _, g := range e.Group {
		if grouprefsOf(g.Obj) == nil || seen[g.Obj] {
			continue
		}
		if w, ok := g.Obj.(*eagle.Wire); ok && w.Layer == 19 {
			continue // airwires are never group members
		}
		seen[g.Obj] = true
		out = append(out, g.Obj)
	}
	return out
}

func groupsUsable(e *Editor, cmd string) error {
	if e.Kind != Schematic && e.Kind != Board {
		return fmt.Errorf("%s: only in a schematic or board", cmd)
	}
	return nil
}

// --- NEWGROUP ----------------------------------------------------------------

// newGroupCmd creates a group of the selected objects: NEWGROUP name [0|1],
// where 0 makes the group not selectable.
type newGroupCmd struct {
	name       string
	selectable *bool
}

func (c *newGroupCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	switch {
	case c.name == "":
		// The first parameter is always the name ('' is skipped).
		if t.Text != "" {
			c.name = upper(t.Text)
		}
		return true, nil
	case c.selectable == nil && (t.Text == "0" || t.Text == "1"):
		s := t.Text == "1"
		c.selectable = &s
		return true, nil
	}
	return false, nil
}

func (c *newGroupCmd) Click(e *Editor, cl Click) error { return nil }

func (c *newGroupCmd) End(e *Editor) error {
	name, sel := c.name, c.selectable
	c.name, c.selectable = "", nil
	if err := groupsUsable(e, "NEWGROUP"); err != nil {
		return err
	}
	if name == "" {
		// Eagle asks for the name in a dialog; the members are the ones
		// selected now.
		if gn, ok := e.UI.(GroupNamer); ok {
			members := e.selectedMembers()
			gn.PromptNewGroup(func(n string, selectable bool) error {
				defer e.endOp()
				n = upper(n)
				if n == "" {
					return errors.New("NEWGROUP: group name missing")
				}
				if err := e.checkGroupName(n); err != nil {
					return err
				}
				e.Change()
				e.ratsDirty = e.Kind == Board // grouprefs change the signals (Eagle: their airwires again)
				e.newGroup(n, selectable, members)
				return nil
			})
			return nil
		}
		return errors.New("NEWGROUP: group name missing")
	}
	if err := e.checkGroupName(name); err != nil {
		return err
	}
	e.Change()
	e.ratsDirty = e.Kind == Board // grouprefs change the signals (Eagle: their airwires again)
	e.newGroup(name, sel == nil || *sel, e.selectedMembers())
	return nil
}

// --- UNGROUP -----------------------------------------------------------------

// ungroupCmd removes groups (by name or by clicking them); their members
// stay in the drawing.
type ungroupCmd struct{}

func (c *ungroupCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if err := groupsUsable(e, "UNGROUP"); err != nil {
		return true, err
	}
	g, err := e.namedGroup(t.Text)
	if err != nil {
		if _, isCmd := lookupCommand(t.Text); isCmd == nil && !e.partExists(t.Text) {
			return false, nil
		}
		return true, err
	}
	e.Change()
	e.ratsDirty = e.Kind == Board // grouprefs change the signals (Eagle: their airwires again)
	e.removeGroup(g)
	return true, nil
}

func (c *ungroupCmd) Click(e *Editor, cl Click) error {
	if err := groupsUsable(e, "UNGROUP"); err != nil {
		return err
	}
	g, ok := e.pickGroup(cl.Pos)
	if !ok {
		if _, hit := e.selectAt(cl); hit {
			return errors.New("Object is not a group!")
		}
		return nil
	}
	e.Change()
	e.ratsDirty = e.Kind == Board // grouprefs change the signals (Eagle: their airwires again)
	e.removeGroup(g)
	return nil
}

func (c *ungroupCmd) End(e *Editor) error { return nil }

// partExists reports whether a part (schematic) or element (board) has
// the name.
func (e *Editor) partExists(name string) bool {
	switch e.Kind {
	case Schematic:
		return e.partByName(name) != nil
	case Board:
		return e.elementByName(name) != nil
	}
	return false
}

// namedGroup resolves a group name as Eagle does: names of other objects
// are not groups, and unknown names are reported as parts.
func (e *Editor) namedGroup(name string) (pgroup, error) {
	if g, ok := e.findGroup(name); ok {
		return g, nil
	}
	if e.partExists(name) {
		return pgroup{}, errors.New("Object is not a group!")
	}
	return pgroup{}, fmt.Errorf("Unknown part: %s", upper(name))
}

// groupBox returns the extent of a selectable group's members in the
// current context (sheet), by their reference points.
func (e *Editor) groupBox(name string) (geom.Rect, bool) {
	r := geom.EmptyRect()
	e.eachObject(func(ref Ref) {
		if !hasRef(grouprefsOf(ref.Obj), name) {
			return
		}
		if h, ok := e.hitTest(ref, geom.Pt{}); ok {
			r = r.Extend(h.Point)
		}
		if w, ok := ref.Obj.(*eagle.Wire); ok {
			r = r.Extend(pt(w.X1, w.Y1)).Extend(pt(w.X2, w.Y2))
		}
	})
	return r, !r.Empty()
}

// pickGroup finds the selectable group at p. A board group is picked at
// its origin, the center of its members; a schematic group at its
// boundary (the members' extent) or its title at the top center.
func (e *Editor) pickGroup(p geom.Pt) (pgroup, bool) {
	tol := e.pickTolerance()
	best, bd := pgroup{}, math.Inf(1)
	for _, g := range e.persistentGroups() {
		if !g.Selectable.Or(true) {
			continue
		}
		r, ok := e.groupBox(*g.Name)
		if !ok {
			continue
		}
		c := r.Min.Add(r.Max).Scale(0.5)
		var d float64
		if e.Kind == Board {
			d = p.Dist(c)
		} else {
			corners := []geom.Pt{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}
			d = p.Dist(geom.Pt{X: c.X, Y: r.Max.Y})
			for i := range corners {
				d = math.Min(d, distToSeg(p, corners[i], corners[(i+1)%4]))
			}
		}
		if d <= tol && d < bd {
			best, bd = g, d
		}
	}
	return best, !math.IsInf(bd, 1)
}

// --- EDITGROUP ---------------------------------------------------------------

// editGroupCmd adds objects to groups or removes them:
// EDITGROUP ADD object.. TO group.. and EDITGROUP REMOVE object.. FROM
// group... Objects are parts (elements) or groups, by name.
type editGroupCmd struct {
	op      string // ADD or REMOVE
	targets bool   // after TO or FROM
	objs    []string
	groups  []string
}

func (c *editGroupCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	w := upper(t.Text)
	switch {
	case c.op == "" && t.Kind == command.Word && (w == "ADD" || w == "REMOVE"):
		c.op = w
	case c.op != "" && !c.targets && t.Kind == command.Word && ((c.op == "ADD" && w == "TO") || (c.op == "REMOVE" && w == "FROM")):
		c.targets = true
	case c.op != "" && !c.targets:
		c.objs = append(c.objs, t.Text)
	case c.targets:
		c.groups = append(c.groups, t.Text)
	default:
		return false, nil
	}
	return true, nil
}

func (c *editGroupCmd) Click(e *Editor, cl Click) error { return nil }

func (c *editGroupCmd) End(e *Editor) error {
	op, objs, names := c.op, c.objs, c.groups
	*c = editGroupCmd{}
	if op == "" {
		return nil
	}
	if err := groupsUsable(e, "EDITGROUP"); err != nil {
		return err
	}
	if len(e.persistentGroups()) == 0 {
		return errors.New("No groups exist. The EDITGROUP command can only be used on existing groups!")
	}
	if len(objs) == 0 {
		return errors.New("Objects not found")
	}
	var members []any
	for _, n := range objs {
		ms, err := e.namedMembers(n)
		if err != nil {
			return err
		}
		members = append(members, ms...)
	}
	if len(names) == 0 {
		return errors.New("EDITGROUP: group name missing")
	}
	var groups []pgroup
	for _, n := range names {
		g, err := e.namedGroup(n)
		if err != nil {
			return err
		}
		groups = append(groups, g)
	}
	if op == "ADD" {
		// A selectable group cannot contain a non-selectable one.
		for _, g := range groups {
			for _, m := range members {
				if sub, ok := e.groupOf(m); ok && g.Selectable.Or(true) && !sub.Selectable.Or(true) {
					return fmt.Errorf("Cannot add non-selectable group %s to selectable group %s.", *sub.Name, *g.Name)
				}
			}
		}
	}
	e.Change()
	e.ratsDirty = e.Kind == Board // grouprefs change the signals (Eagle: their airwires again)
	for _, g := range groups {
		for _, m := range members {
			if m == g.Obj {
				continue
			}
			if op == "ADD" {
				addRef(grouprefsOf(m), *g.Name)
			} else {
				removeRef(grouprefsOf(m), *g.Name)
			}
		}
	}
	return nil
}

// groupOf returns the group for a group object.
func (e *Editor) groupOf(obj any) (pgroup, bool) {
	for _, g := range e.persistentGroups() {
		if g.Obj == obj {
			return g, true
		}
	}
	return pgroup{}, false
}

// namedMembers resolves an object name for EDITGROUP: a group, or a part
// (all its gate instances) or element.
func (e *Editor) namedMembers(name string) ([]any, error) {
	if g, ok := e.findGroup(name); ok {
		return []any{g.Obj}, nil
	}
	d := e.File.Drawing
	var out []any
	switch e.Kind {
	case Schematic:
		if d.Schematic.Sheets != nil {
			for _, sh := range d.Schematic.Sheets.Sheets {
				if sh.Instances == nil {
					continue
				}
				for _, in := range sh.Instances.Instances {
					if strings.EqualFold(in.Part, name) {
						out = append(out, in)
					}
				}
			}
		}
	case Board:
		if el := e.elementByName(name); el != nil {
			out = append(out, el)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Unknown part: %s", upper(name))
	}
	return out, nil
}

// deleteGroup deletes a group with its members (and member groups) from
// the drawing (DELETE group_name).
func (e *Editor) deleteGroup(g pgroup) {
	name := *g.Name
	for _, m := range e.groupMembers(name) {
		if sub, ok := e.groupOf(m); ok {
			e.deleteGroup(sub)
		}
	}
	sheet := e.Sheet
	sheets := 1
	if e.Kind == Schematic {
		sheets = 0
		if ss := e.File.Drawing.Schematic.Sheets; ss != nil {
			sheets = len(ss.Sheets)
		}
	}
	for s := 0; s < sheets; s++ {
		if e.Kind == Schematic {
			e.Sheet = s
		}
		var refs []Ref
		e.eachObject(func(r Ref) {
			if hasRef(grouprefsOf(r.Obj), name) {
				refs = append(refs, r)
			}
		})
		for _, r := range refs {
			e.deleteRef(r)
		}
	}
	e.Sheet = sheet
	if g2, ok := e.findGroup(name); ok {
		e.removeGroup(g2)
	}
}
