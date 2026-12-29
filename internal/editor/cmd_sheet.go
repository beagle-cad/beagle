package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("REMOVE", func(e *Editor) Command { return &removeCmd{} })
	register("FRAME", func(e *Editor) Command { return &frameCmd{} })
	register("DESCRIPTION", func(e *Editor) Command { return &descriptionCmd{} })
	register("CLASS", func(e *Editor) Command { return &classCmd{} })
}

// --- REMOVE -------------------------------------------------------------------------

type removeCmd struct{ names []string }

func (c *removeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.names = append(c.names, t.Text)
	return true, nil
}
func (c *removeCmd) Click(e *Editor, cl Click) error { return nil }

func (c *removeCmd) End(e *Editor) error {
	names := c.names
	c.names = nil
	for _, n := range names {
		if err := e.remove(n); err != nil {
			return err
		}
	}
	return nil
}

func (e *Editor) remove(name string) error {
	if ok, err := e.removeHier(name); ok {
		return err // modules and their sheets
	}
	low := strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(name))
	base := strings.TrimSuffix(name, filepath.Ext(name))
	switch {
	case e.Kind == Schematic && strings.HasPrefix(ext, ".s") && base == "" || (e.Kind == Schematic && strings.HasPrefix(low, ".s")):
		n, err := strconv.Atoi(low[strings.LastIndex(low, ".s")+2:])
		if err != nil {
			return fmt.Errorf("REMOVE: bad sheet %s", name)
		}
		if e.confirmChoice(fmt.Sprintf("Remove sheet .s%d?", n), []string{"Yes", "No"}, 0) != 0 {
			return nil
		}
		return e.removeSheet(n - 1)
	case e.Kind == Library:
		kind := e.LibKind
		switch ext {
		case ".pac", ".fpt":
			kind = "package"
		case ".sym":
			kind = "symbol"
		case ".dev":
			kind = "deviceset"
		default:
			base = name
		}
		return e.removeLibObject(kind, base)
	}
	// A file name: delete the file.
	if e.confirmChoice("Remove file "+name+"?", []string{"Yes", "No"}, 1) != 0 {
		return nil
	}
	p := name
	if !filepath.IsAbs(p) && e.Path != "" {
		p = filepath.Join(filepath.Dir(e.Path), p)
	}
	return os.Remove(p)
}

// removeSheet deletes a sheet; parts left without any placed gate are
// deleted too.
func (e *Editor) removeSheet(i int) error {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil || i < 0 || i >= len(s.Sheets.Sheets) {
		return fmt.Errorf("REMOVE: no sheet %d", i+1)
	}
	if len(s.Sheets.Sheets) == 1 {
		return errors.New("REMOVE: the only sheet cannot be removed")
	}
	e.Change()
	gone := s.Sheets.Sheets[i]
	s.Sheets.Sheets = append(s.Sheets.Sheets[:i], s.Sheets.Sheets[i+1:]...)
	if gone.Instances != nil {
		for _, in := range gone.Instances.Instances {
			if len(e.placedGates(in.Part)) == 0 {
				e.deletePart(in.Part)
			}
		}
	}
	if e.Sheet == i || e.Sheet >= len(s.Sheets.Sheets) {
		e.Sheet = 0
	} else if e.Sheet > i {
		e.Sheet--
	}
	e.Group = nil
	return nil
}

// deletePart removes a part from the schematic's part list.
func (e *Editor) deletePart(name string) {
	s := e.File.Drawing.Schematic
	if s.Parts == nil {
		return
	}
	for j, p := range s.Parts.Parts {
		if p.Name == name {
			s.Parts.Parts = append(s.Parts.Parts[:j], s.Parts.Parts[j+1:]...)
			return
		}
	}
}

// removeLibObject deletes a package, symbol or device set from the
// library; packages and symbols in use by a device cannot be removed.
func (e *Editor) removeLibObject(kind, name string) error {
	l := e.library()
	used := func() bool {
		if l.Devicesets == nil {
			return false
		}
		for _, ds := range l.Devicesets.Devicesets {
			if kind == "symbol" && ds.Gates != nil {
				for _, g := range ds.Gates.Gates {
					if strings.EqualFold(g.Symbol, name) {
						return true
					}
				}
			}
			if kind == "package" && ds.Devices != nil {
				for _, d := range ds.Devices.Devices {
					if d.Package.Set && strings.EqualFold(d.Package.V, name) {
						return true
					}
				}
			}
		}
		return false
	}
	if used() {
		return fmt.Errorf("REMOVE: %s is used by a device", name)
	}
	e.Change()
	found := false
	switch kind {
	case "package":
		if l.Packages != nil {
			for i, p := range l.Packages.Packages {
				if strings.EqualFold(p.Name, name) {
					l.Packages.Packages = append(l.Packages.Packages[:i], l.Packages.Packages[i+1:]...)
					found = true
					break
				}
			}
		}
	case "symbol":
		if l.Symbols != nil {
			for i, s := range l.Symbols.Symbols {
				if strings.EqualFold(s.Name, name) {
					l.Symbols.Symbols = append(l.Symbols.Symbols[:i], l.Symbols.Symbols[i+1:]...)
					found = true
					break
				}
			}
		}
	case "deviceset":
		if l.Devicesets != nil {
			for i, d := range l.Devicesets.Devicesets {
				if strings.EqualFold(d.Name, name) {
					l.Devicesets.Devicesets = append(l.Devicesets.Devicesets[:i], l.Devicesets.Devicesets[i+1:]...)
					found = true
					break
				}
			}
		}
	default:
		return fmt.Errorf("REMOVE: give %s with .pac, .sym or .dev", name)
	}
	if !found {
		return fmt.Errorf("REMOVE: %s not found", name)
	}
	if strings.EqualFold(e.LibObject, name) && e.LibKind == kind {
		e.LibKind, e.LibObject = "", ""
	}
	// REMOVE in a library clears the undo buffer.
	e.clearHistory()
	return nil
}

// --- FRAME --------------------------------------------------------------------------

type frameCmd struct {
	have   bool
	first  geom.Pt
	nums   int
	placed bool // a frame was just drawn (the GUI's FRAME then ends)
}

func (c *frameCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	p := &e.Params
	if n, err := strconv.Atoi(t.Text); err == nil {
		if c.nums == 0 {
			p.FrameCols = n
		} else {
			p.FrameRows = n
		}
		c.nums++
		return true, nil
	}
	k, err := command.Match(t.Text, []string{"LEFT", "TOP", "RIGHT", "BOTTOM", "NONE", "ALL"})
	if err != nil {
		return false, nil
	}
	if !c.have && !p.frameBordersSet {
		p.FrameBorders = [4]bool{}
		p.frameBordersSet = true
	}
	switch k {
	case "LEFT":
		p.FrameBorders[0] = true
	case "TOP":
		p.FrameBorders[1] = true
	case "RIGHT":
		p.FrameBorders[2] = true
	case "BOTTOM":
		p.FrameBorders[3] = true
	case "NONE":
		p.FrameBorders = [4]bool{}
	case "ALL":
		p.FrameBorders = [4]bool{true, true, true, true}
	}
	return true, nil
}

func (c *frameCmd) Click(e *Editor, cl Click) error {
	if !c.have {
		c.have, c.first, c.placed = true, cl.At, false
		return nil
	}
	e.Change()
	c.placed = true
	f := eagle.NewFrame()
	f.X1, f.Y1, f.X2, f.Y2 = coord(c.first.X), coord(c.first.Y), coord(cl.At.X), coord(cl.At.Y)
	f.Columns, f.Rows = e.Params.FrameCols, e.Params.FrameRows
	f.Layer = e.Layer
	b := e.Params.FrameBorders
	f.BorderLeft, f.BorderTop, f.BorderRight, f.BorderBottom = b[0], b[1], b[2], b[3]
	if items := e.plainItems(); items != nil {
		*items = append(*items, f)
	}
	c.have = false
	return nil
}

func (c *frameCmd) End(e *Editor) error {
	c.have, c.nums = false, 0
	e.Params.frameBordersSet = false
	return nil
}

func (c *frameCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	a := c.first
	return Preview{Lines: [][]geom.Pt{{a, {X: at.X, Y: a.Y}, at, {X: a.X, Y: at.Y}, a}}}
}

// --- DESCRIPTION ----------------------------------------------------------------------

type descriptionCmd struct {
	top  bool
	text *string
}

func (c *descriptionCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && t.Text == "*" && c.text == nil {
		c.top = true
		return true, nil
	}
	if t.Kind == command.String || t.Kind == command.Word {
		s := unescapeText(t.Text)
		c.text = &s
		return true, nil
	}
	return false, nil
}
func (c *descriptionCmd) Click(e *Editor, cl Click) error { return nil }

func (c *descriptionCmd) End(e *Editor) error {
	defer func() { *c = descriptionCmd{} }()
	target := e.descriptionTarget(c.top)
	if target == nil {
		return errors.New("DESCRIPTION: nothing to describe here")
	}
	if c.text == nil {
		cur := ""
		if *target != nil {
			cur = (*target).Text
		}
		e.UI.Info(cur)
		return nil
	}
	e.Change()
	if *target == nil {
		*target = eagle.NewDescription()
	}
	(*target).Text = *c.text
	return nil
}

// Description returns the text DESCRIPTION edits (top: the library's or
// the schematic's own, as DESCRIPTION *) and the name of what it
// describes: the drawing's file name without its extension, or the
// library object's name.
func (e *Editor) Description(top bool) (text, of string, ok bool) {
	t := e.descriptionTarget(top)
	if t == nil {
		return "", "", false
	}
	if *t != nil {
		text = (*t).Text
	}
	of = strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	if e.Kind == Library && !top && e.LibObject != "" {
		of = e.LibObject
	}
	return text, of, true
}

// descriptionTarget returns the description field DESCRIPTION edits: the
// current library object or sheet, or with top the library or schematic.
func (e *Editor) descriptionTarget(top bool) **eagle.Description {
	d := e.File.Drawing
	switch e.Kind {
	case Schematic:
		if top {
			return &d.Schematic.Description
		}
		if sh := e.sheet(); sh != nil {
			return &sh.Description
		}
	case Board:
		return &d.Board.Description
	case Library:
		l := d.Library
		if top || e.LibObject == "" {
			return &l.Description
		}
		switch e.LibKind {
		case "package":
			if p := e.libPackage(); p != nil {
				return &p.Description
			}
		case "symbol":
			if s := e.libSymbol(); s != nil {
				return &s.Description
			}
		case "deviceset":
			if l.Devicesets != nil {
				for _, ds := range l.Devicesets.Devicesets {
					if strings.EqualFold(ds.Name, e.LibObject) {
						return &ds.Description
					}
				}
			}
		}
	}
	return nil
}

// --- CLASS ----------------------------------------------------------------------------

type classCmd struct{ args []string }

func (c *classCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}
func (c *classCmd) Click(e *Editor, cl Click) error { return nil }

func (e *Editor) classes() **eagle.Classes {
	d := e.File.Drawing
	switch {
	case d.Schematic != nil:
		return &d.Schematic.Classes
	case d.Board != nil:
		return &d.Board.Classes
	}
	return nil
}

func (c *classCmd) End(e *Editor) error {
	a := c.args
	c.args = nil
	cp := e.classes()
	if cp == nil {
		return errors.New("CLASS: no net classes in this drawing")
	}
	if *cp == nil {
		*cp = eagle.NewClasses()
	}
	cls := *cp
	find := func(n int) *eagle.Class {
		for _, x := range cls.Classes {
			if x.Number == n {
				return x
			}
		}
		return nil
	}
	if len(a) == 0 {
		if u, ok := e.UI.(interface{ ShowClasses(*Editor) }); ok {
			u.ShowClasses(e)
			return nil
		}
		var b strings.Builder
		for _, x := range cls.Classes {
			fmt.Fprintf(&b, "%d %s width %v drill %v\n", x.Number, x.Name, x.Width, x.Drill)
		}
		e.UI.Info(b.String())
		return nil
	}
	n, err := strconv.Atoi(a[0])
	if err != nil {
		// Select a class by name.
		for _, x := range cls.Classes {
			if strings.EqualFold(x.Name, a[0]) {
				e.Params.Class = x.Number
				return nil
			}
		}
		return fmt.Errorf("CLASS: unknown net class %s", a[0])
	}
	if n < 0 {
		if find(-n) == nil {
			return nil
		}
		e.Change()
		for i, x := range cls.Classes {
			if x.Number == -n {
				cls.Classes = append(cls.Classes[:i], cls.Classes[i+1:]...)
				break
			}
		}
		if e.Params.Class == -n {
			e.Params.Class = 0
		}
		return nil
	}
	if len(a) == 1 {
		if find(n) == nil {
			return fmt.Errorf("CLASS: net class %d is not defined", n)
		}
		e.Params.Class = n
		return nil
	}
	e.Change()
	x := find(n)
	if x == nil {
		x = eagle.NewClass()
		x.Number = n
		cls.Classes = append(cls.Classes, x)
		sort.SliceStable(cls.Classes, func(i, j int) bool { return cls.Classes[i].Number < cls.Classes[j].Number })
	}
	x.Name = a[1]
	val := func(s string) (eagle.Coord, error) {
		num, err := command.ParseNumber(s)
		if err != nil {
			return 0, err
		}
		return eagle.FromMM(e.ToMM(num)), nil
	}
	rest := a[2:]
	var plain []string
	for _, r := range rest {
		// number:clearance pairs give the clearance to another class.
		if i := strings.IndexByte(r, ':'); i > 0 {
			other, err := strconv.Atoi(r[:i])
			if err != nil {
				return fmt.Errorf("CLASS: bad clearance %s", r)
			}
			v, err := val(r[i+1:])
			if err != nil {
				return err
			}
			setClearance(x, other, v)
			continue
		}
		plain = append(plain, r)
	}
	if len(plain) > 0 {
		v, err := val(plain[0])
		if err != nil {
			return err
		}
		x.Width = v
	}
	if len(plain) > 1 {
		v, err := val(plain[1])
		if err != nil {
			return err
		}
		setClearance(x, n, v)
	}
	if len(plain) > 2 {
		v, err := val(plain[2])
		if err != nil {
			return err
		}
		x.Drill = v
	}
	e.Params.Class = n
	return nil
}

func setClearance(x *eagle.Class, other int, v eagle.Coord) {
	for i, c := range x.Clearances {
		if c.Class == other {
			if v == 0 {
				x.Clearances = append(x.Clearances[:i], x.Clearances[i+1:]...)
				return
			}
			c.Value = v
			return
		}
	}
	if v == 0 {
		return // Eagle keeps no zero clearances
	}
	c := eagle.NewClearance()
	c.Class, c.Value = other, v
	x.Clearances = append(x.Clearances, c)
	sort.SliceStable(x.Clearances, func(i, j int) bool { return x.Clearances[i].Class < x.Clearances[j].Class })
}

// moveSheet carries out "EDIT .sN .sM": sheet N moves before sheet M
// (M may be one past the last sheet, to move it to the end).
func (e *Editor) moveSheet(from, to string) error {
	parse := func(s string) (int, error) {
		n, err := strconv.Atoi(strings.ToLower(s)[2:])
		if err != nil {
			return 0, fmt.Errorf("EDIT: bad sheet %q", s)
		}
		return n - 1, nil
	}
	a, err := parse(from)
	if err != nil {
		return err
	}
	b, err := parse(to)
	if err != nil {
		return err
	}
	sh := e.File.Drawing.Schematic.Sheets
	n := len(sh.Sheets)
	if a < 0 || a >= n || b < 0 || b > n {
		return fmt.Errorf("EDIT: no sheet %s", from)
	}
	if a == b || a+1 == b {
		return nil
	}
	e.Change()
	cur := sh.Sheets[e.Sheet]
	s := sh.Sheets[a]
	rest := append(append([]*eagle.Sheet{}, sh.Sheets[:a]...), sh.Sheets[a+1:]...)
	if b > a {
		b--
	}
	sh.Sheets = append(rest[:b], append([]*eagle.Sheet{s}, rest[b:]...)...)
	for i, x := range sh.Sheets {
		if x == cur {
			e.Sheet = i
		}
	}
	return nil
}

// Classes returns the drawing's net classes.
func (e *Editor) Classes() []*eagle.Class {
	if cp := e.classes(); cp != nil && *cp != nil {
		return (*cp).Classes
	}
	return nil
}
