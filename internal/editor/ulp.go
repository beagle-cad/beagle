package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/scene"
	"beagle/internal/ulp"
	"beagle/internal/ulp/dlg"
	"beagle/internal/ulp/model"
)

// User Language Programs: RUN name [arguments] runs name.ulp in the
// editor. The program reads the drawing through
// Eagle's object types; exit("command") hands a command back to run.

// ULPRunner is implemented by user interfaces that run ULPs themselves
// (with their dialogs, on a goroutine of their own); RUN asks them.
type ULPRunner interface {
	RunULP(e *Editor, path string, args []string) error
}

// FindULP finds a ULP by name: a path as given, beside the drawing, or in
// the ULP directories (".ulp" added when the name has no extension).
func (e *Editor) FindULP(name string) (string, error) {
	if filepath.Ext(name) == "" {
		name += ".ulp"
	}
	var try []string
	if filepath.IsAbs(name) {
		try = []string{name}
	} else {
		if e.Path != "" {
			try = append(try, filepath.Join(filepath.Dir(e.Path), name))
		}
		for _, d := range e.settings().UlpPath {
			try = append(try, filepath.Join(d, name))
		}
		try = append(try, name)
	}
	for _, p := range try {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("RUN: User Language Program %s not found", name)
}

// ULPHost is what a ULP running in this editor sees: the drawing, its
// pair (project.board, project.schematic), the edited library object, the
// sheet and the group. The objects are the editor's own: nothing may
// change the drawing while the program runs.
func (e *Editor) ULPHost() *model.Host {
	h := &model.Host{Sheet: e.Sheet, Module: e.hier.module, LibKind: e.LibKind, LibObject: e.LibObject}
	h.Kind = map[DrawingKind]string{Board: "board", Schematic: "schematic", Library: "library"}[e.Kind]
	for _, x := range e.editors() {
		switch x.Kind {
		case Board:
			h.Board, h.BoardPath = x.File, abs(x.Path)
			h.BoardErrors, h.BoardChecked = ulpErrors(x), x.errors != nil
			if x.poured && x.File.Drawing.Board != nil {
				// Calculated polygons (RATSNEST): UL_POLYGON.contours() and
				// fillings() draw them.
				h.Fills = map[*eagle.Polygon]geom.Shape{}
				for _, r := range pour.Board(x.File.Drawing.Board, scene.Board(x.File.Eagle, scene.BoardOptions{}), nil) {
					h.Fills[r.Polygon] = r.Copper
				}
			}
		case Schematic:
			h.Schematic, h.SchematicPath = x.File, abs(x.Path)
			h.SchematicErrors, h.SchematicChecked = ulpErrors(x), x.errors != nil
		case Library:
			h.Library, h.LibraryPath = x.File, abs(x.Path)
		}
	}
	group := map[any]bool{}
	for _, g := range e.Group {
		group[g.Obj] = true
		if g.Owner != nil {
			group[g.Owner] = true
		}
	}
	changes := map[any]bool{}
	h.InGroup = func(o any) bool {
		if v, ok := changes[o]; ok {
			return v
		}
		return group[o]
	}
	// setgroup()/clrgroup() take effect when the program ends
	// (ApplyULPGroup), ingroup() sees them at once.
	h.SetGroup = func(o any, on bool) { changes[o] = on }
	e.ulpGroup = changes
	return h
}

// ApplyULPGroup applies the group changes of the ULP that ran (setgroup,
// clrgroup) to the editor's group.
func (e *Editor) ApplyULPGroup() {
	changes := e.ulpGroup
	e.ulpGroup = nil
	if len(changes) == 0 {
		return
	}
	var g []groupItem
	have := map[any]bool{}
	for _, it := range e.Group {
		if on, ok := changes[it.Obj]; ok && !on {
			continue
		}
		g = append(g, it)
		have[it.Obj] = true
	}
	e.eachObject(func(r Ref) {
		if changes[r.Obj] && !have[r.Obj] {
			g = append(g, groupItem{Ref: r, end0: true, end1: true})
			have[r.Obj] = true
		}
	})
	e.Group = g
	e.rev++
}

func abs(p string) string {
	if p == "" {
		return ""
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// PrepareULP parses a ULP and sets up its run in this editor: the host,
// the output directory (the drawing's), the path constants.
func (e *Editor) PrepareULP(path string, host ulp.Host) (*ulp.Interp, error) {
	inc := append([]string{filepath.Dir(path)}, e.settings().UlpPath...)
	prog, err := ulp.ParseFile(path, ulp.Options{IncludePath: inc})
	if err != nil {
		return nil, err
	}
	in := ulp.NewInterp(prog, host)
	if e.Path != "" {
		in.Dir = filepath.Dir(abs(e.Path))
	}
	s := e.settings()
	for name, dirs := range map[string][]string{"path_lbr": s.LibraryPath, "path_dru": s.DruPath, "path_ulp": s.UlpPath,
		"path_scr": s.ScriptPath, "path_cam": s.CamPath, "path_epf": s.ProjectPath} {
		in.Consts[name] = stringArray(dirs)
	}
	in.Consts["used_libraries"] = stringArray(s.Used)
	return in, nil
}

func stringArray(ss []string) ulp.Value {
	a := &ulp.Array{Elem: "string"}
	for _, s := range ss {
		a.V = append(a.V, ulp.Str(s))
	}
	return ulp.Value{K: ulp.KArray, A: a, T: "string"}
}

// ULPArgs are RUN's argv: the ULP's full file name, then the arguments.
func ULPArgs(path string, args []string) []string {
	return append([]string{abs(path)}, args...)
}

// runULP runs a ULP here and now (scripts, and editors without a user
// interface): no dialogs; the command it exits with is executed.
func (e *Editor) runULP(path string, args []string) error {
	in, err := e.PrepareULP(path, e.ULPHost())
	if err != nil {
		return err
	}
	// No one to answer dialogs: each closes at once (a dialog returns -1).
	dlg.Install(in, nil)
	res, err := in.Run(ULPArgs(path, args))
	e.ApplyULPGroup()
	if err != nil {
		return fmt.Errorf("RUN %s: %v", filepath.Base(path), err)
	}
	if res.Command != "" {
		if err := e.Exec(res.Command); err != nil {
			return err
		}
	}
	if res.Code != 0 {
		// A script stops at a ULP that failed (Eagle).
		return &ULPFailed{Name: filepath.Base(path), Code: res.Code}
	}
	return nil
}

// ULPFailed is a ULP that ended with a code other than 0.
type ULPFailed struct {
	Name string
	Code int
}

func (f *ULPFailed) Error() string { return fmt.Sprintf("RUN %s ended with %d", f.Name, f.Code) }

var errNoULP = errors.New("RUN: give the User Language Program's name")

// ulpFile resolves RUN's first parameter.
func (e *Editor) ulpFile(args []string) (string, []string, error) {
	if len(args) == 0 {
		return "", nil, errNoULP
	}
	p, err := e.FindULP(strings.Trim(args[0], "'"))
	return p, args[1:], err
}

// ulpErrors is the last check's messages as UL_ERROR shows them (the
// codes and s1..s6 of ERC messages as their approvals sign them; Eagle's
// ULP gives ERC messages no signature).
func ulpErrors(e *Editor) []model.ErrorInfo {
	var out []model.ErrorInfo
	for _, m := range e.errors {
		ei := model.ErrorInfo{Description: m.Text, X: eagle.FromMM(m.At.X), Y: eagle.FromMM(m.At.Y), Sheet: m.Sheet + 1,
			Module: m.Module, Layer: m.Layer}
		switch {
		case m.Kind == "Airwire":
			// Eagle's DRC gives airwires a type of their own (4, beyond
			// the reference's constants: testdata/drc/eagle).
			ei.Type = 4
		case m.Severity == SevConsistency:
			ei.Type = 3
		case m.Severity == SevWarning:
			ei.Type = 1
		default:
			ei.Type = 2
		}
		switch {
		case m.Approved:
			ei.State = 1
		case m.Processed:
			ei.State = 2
		}
		if e.Kind == Board {
			ei.Description, ei.Signature = m.Desc, m.Sig
			if c, _, ok := strings.Cut(m.Sig, ","); ok {
				ei.Code, _ = strconv.Atoi(c)
			}
			if len(m.Area) > 0 {
				for _, p := range m.Area[0] {
					ei.Contour = append(ei.Contour, [2]eagle.Coord{eagle.FromMM(p.X), eagle.FromMM(p.Y)})
				}
			}
		} else if sig := ercSignature(m); sig != "" {
			f := strings.Split(sig, ",")
			ei.Code, _ = strconv.Atoi(f[0])
			for i := 0; i < 6 && 4+i < len(f); i++ {
				ei.S[i] = f[4+i]
			}
		}
		out = append(out, ei)
	}
	return out
}
