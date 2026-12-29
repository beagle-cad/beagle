package cam

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// Input is what a job runs on: the board and, if present, its schematic
// (for the bill of material).
type Input struct {
	Board         *eagle.File
	Schematic     *eagle.File // may be nil
	SchematicPath string      // absolute path of the schematic (named in the bill of material)
	// Symbols assigns drill symbols (nil: Eagle's defaults).
	Symbols *DrillSymbols
	Name    string // drawing name (file name without extension)
}

// Run executes a job and writes its files under dir. It returns the paths
// written, relative to dir.
func Run(j *Job, in Input, dir string) ([]string, error) {
	if in.Board == nil || in.Board.Drawing.Board == nil {
		return nil, fmt.Errorf("CAM: no board")
	}
	b := in.Board.Drawing.Board
	// The CAM processor writes all texts in the vector font.
	sc := scene.Board(in.Board.Eagle, scene.BoardOptions{VectorFont: true})
	pour.Apply(sc, b, pour.Board(b, sc, nil))
	r := rules.New()
	if b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	outline := outlineBounds(sc)
	var written []string
	// A target ending in .zip collects the files in a zip archive (a
	// fab-ready package).
	var zipped []zipEntry
	zipTarget := strings.HasSuffix(strings.ToLower(dir), ".zip")
	put := func(rel string, data []byte) error {
		if zipTarget {
			zipped = append(zipped, zipEntry{rel, data})
			written = append(written, rel)
			return nil
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
		written = append(written, rel)
		return nil
	}
	copper := usedCopper(r)
	for _, s := range j.Sections() {
		vars := map[string]string{"N": in.Name}
		switch s.Type {
		case "gerber":
			vars["PREFIX"] = s.Prefix
			var files []jobFile
			for _, o := range s.Outputs {
				if o.Type != "gerber_layer" {
					continue
				}
				symbols := in.Symbols
				if symbols == nil {
					symbols = DefaultDrillSymbols()
				}
				data := gerberOutput(sc, o, s, outline, copper, symbols)
				name := gerberName(o, vars)
				if err := put(name, data); err != nil {
					return written, err
				}
				files = append(files, jobFile{path: name, function: fileFunction(o, copper)})
			}
			if s.JobFile {
				name := s.Prefix + "/gerber_job.gbrjob"
				if s.Prefix == "" {
					name = "gerber_job.gbrjob"
				}
				if err := put(name, gerberJob(in.Name, r, copper, outline)); err != nil {
					return written, err
				}
			}
		case "drill":
			vars["DRILLPREFIX"] = s.Prefix
			for _, o := range s.Outputs {
				xf := outputXform(o)
				sets := drillSets(sc, copper[0], copper[len(copper)-1])
				for _, set := range sets {
					holes := set.holes
					if o.Type == "excellon" {
						// An explicit drill file: the kinds and the layer span
						// asked for.
						if set.from != o.From || set.to != o.To {
							continue
						}
						holes = filterDrills(holes, o.Drills)
						if len(holes) == 0 {
							continue
						}
					}
					vars["FROM"], vars["TO"] = strconv.Itoa(set.from), strconv.Itoa(set.to)
					if err := put(expand(o.Filename, vars), excellon(holes, s.Integer, s.Decimal, xf)); err != nil {
						return written, err
					}
				}
			}
		case "drawing":
			vars["DRAWINGPREFIX"] = s.Prefix
			for _, o := range s.Outputs {
				if o.Type == "DXF" {
					if err := put(expand(o.Filename, vars), dxfDrawing(sc, in.Name, time.Now())); err != nil {
						return written, err
					}
				}
			}
		case "assembly":
			vars["ASSEMBLYPREFIX"] = s.Prefix
			for _, o := range s.Outputs {
				ext := "." + strings.ToLower(o.Format)
				if o.Format == "" {
					ext = ".txt"
				}
				switch o.Type {
				case "pick_and_place":
					for _, side := range []string{"front", "back"} {
						vars["BOARDSIDE"] = side
						if err := put(expand(o.Filename, vars)+ext, pickAndPlace(b, sc, side == "back", defaultValues(in.Schematic))); err != nil {
							return written, err
						}
					}
				case "bom":
					// The bill of material needs the schematic (as in Eagle).
					if in.Schematic == nil || in.Schematic.Drawing.Schematic == nil {
						continue
					}
					data := billOfMaterials(in.Schematic.Drawing.Schematic, in.SchematicPath, o.ListType == "parts", o.ListAttr, time.Now())
					if err := put(expand(o.Filename, vars)+ext, data); err != nil {
						return written, err
					}
				}
			}
		}
	}
	if zipTarget {
		return written, writeZip(dir, zipped)
	}
	return written, nil
}

var varRe = regexp.MustCompile(`%[A-Z]+`)

// expand substitutes %NAME placeholders in a file name format.
func expand(format string, vars map[string]string) string {
	out := varRe.ReplaceAllStringFunc(format, func(v string) string {
		if s, ok := vars[v[1:]]; ok {
			return s
		}
		// %N is a prefix of other names: try the longest known prefix.
		for k := len(v) - 1; k > 1; k-- {
			if s, ok := vars[v[1:k]]; ok {
				return s + v[k:]
			}
		}
		return v
	})
	return strings.TrimPrefix(filepath.ToSlash(out), "/")
}

// outputXform applies an output's mirror, rotation and offset options.
func outputXform(o Output) geom.Xform {
	t := geom.Identity
	if o.Rotate {
		t = t.Then(geom.Rotate(90))
	}
	if o.UpsideDown {
		t = t.Then(geom.Rotate(180))
	}
	if o.Mirror {
		t = t.Then(geom.MirrorX)
	}
	if o.OffsetX != 0 || o.OffsetY != 0 {
		t = t.Then(geom.Translate(o.OffsetX, o.OffsetY))
	}
	return t
}

// gerberOutput renders one Gerber file.
func gerberOutput(sc *scene.Scene, o Output, s Section, outline geom.Rect, copper []int, symbols *DrillSymbols) []byte {
	g := newGerber(s.Integer, s.Decimal, outputXform(o))
	g.symbols = symbols
	sel := selectLayers(o)
	for i := range sc.Items {
		it := &sc.Items[i]
		if sel.wants(it) {
			drawItem(g, it)
		}
	}
	drawOutlineOptions(g, sc, o)
	polarity := "Positive"
	if o.Negative {
		polarity = "Negative"
	}
	return g.bytes(fileAttributes{function: fileFunction(o, copper), polarity: polarity, version: s.Version}, o.Negative, outline)
}

// outlineBounds is the extent of the board outline: its outer closed
// Dimension contours, of the board's wires and its parts' (an open
// Dimension wire of a part is left out: a 50 mm board's Size is 50 mm,
// not 52 with the part's wire).
func outlineBounds(sc *scene.Scene) geom.Rect {
	r := geom.EmptyRect()
	outer, _ := dimensionContours(sc)
	for _, p := range outer {
		for _, q := range p {
			r = r.Extend(q)
		}
	}
	return r
}

// usedCopper lists the copper layers of the layer setup.
func usedCopper(r *rules.Rules) []int {
	seen := map[int]bool{}
	var out []int
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(string(r.Get("layerSetup")), -1) {
		n, _ := strconv.Atoi(m)
		if n >= 1 && n <= 16 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		out = []int{1, 16}
	}
	sortInts(out)
	return out
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

type jobFile struct{ path, function string }

// thickness is the board thickness: the copper of the used layers and the
// isolation between them (each gap takes the isolation value of its upper
// layer).
func thickness(r *rules.Rules, copper []int) float64 {
	cu := strings.Fields(string(r.Get("mtCopper")))
	iso := strings.Fields(string(r.Get("mtIsolate")))
	t := 0.0
	for i, l := range copper {
		if l-1 < len(cu) {
			t += rules.Value(cu[l-1]).MM()
		}
		if i+1 < len(copper) && l-1 < len(iso) {
			t += rules.Value(iso[l-1]).MM()
		}
	}
	return t
}

// gerberJob writes the Gerber job file (.gbrjob).
func gerberJob(name string, r *rules.Rules, copper []int, outline geom.Rect) []byte {
	round := func(v float64) string {
		return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	b.WriteString("    \"Header\": {\n")
	b.WriteString("        \"Comment\": \"All values are metric (mm)\",\n")
	fmt.Fprintf(&b, "        \"CreationDate\": %q,\n", time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	b.WriteString("        \"GenerationSoftware\": {\n")
	b.WriteString("            \"Application\": \"Beagle\",\n")
	b.WriteString("            \"Vendor\": \"Beagle\",\n")
	b.WriteString("            \"Version\": \"0.1\"\n")
	b.WriteString("        },\n")
	b.WriteString("        \"Part\": \"Single\"\n")
	b.WriteString("    },\n")
	b.WriteString("    \"Overall\": {\n")
	fmt.Fprintf(&b, "        \"BoardThickness\": %s,\n", round(thickness(r, copper)))
	fmt.Fprintf(&b, "        \"LayerNumber\": %d,\n", len(copper))
	b.WriteString("        \"Name\": {\n")
	fmt.Fprintf(&b, "            \"ProjectId\": %q\n", name)
	b.WriteString("        },\n")
	// Eagle's owner is its signed-in user, "  <>" without one.
	b.WriteString("        \"Owner\": \"  <>\"")
	// A board without an outline has no size (Eagle leaves it out).
	if !outline.Empty() {
		b.WriteString(",\n        \"Size\": {\n")
		fmt.Fprintf(&b, "            \"X\": %s,\n", round(outline.W()))
		fmt.Fprintf(&b, "            \"Y\": %s\n", round(outline.H()))
		b.WriteString("        }")
	}
	b.WriteString("\n    }\n")
	b.WriteString("}\n")
	return b.Bytes()
}

// filterDrills keeps the holes of the kinds asked for: plated (pads),
// vias and non-plated holes.
func filterDrills(holes []scene.DrillHit, kinds map[string]bool) []scene.DrillHit {
	var out []scene.DrillHit
	for _, h := range holes {
		kind := "PTH"
		switch h.Ref.(type) {
		case *eagle.Via:
			kind = "VIA"
		case *eagle.Hole:
			kind = "NPTH"
		}
		if kinds[kind] {
			out = append(out, h)
		}
	}
	return out
}

type zipEntry struct {
	name string
	data []byte
}

func writeZip(path string, files []zipEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, e := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			f.Close()
			return err
		}
		w.Write(e.data)
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func rulesOf(b *eagle.Board) *rules.Rules {
	if b.Designrules != nil {
		return rules.FromEagle(b.Designrules)
	}
	return rules.New()
}

// gerberName is a Gerber output's file name (%FF its file function).
func gerberName(o Output, vars map[string]string) string {
	v := map[string]string{"FF": fileFunctionName(o)}
	for k, s := range vars {
		v[k] = s
	}
	return expand(o.Filename, v)
}

// File is one Gerber or drill file a job writes, with what it holds.
type File struct {
	Path   string // relative to the output directory
	Output Output
	// Copper is the board copper layer of a copper Gerber file (its first
	// layer from 1 to 16), else 0.
	Copper int
	// Drill marks a drill file, From and To its layer span.
	Drill    bool
	From, To int
}

// Files lists the Gerber and drill files Run writes for in, named as Run
// names them.
func Files(j *Job, in Input) []File {
	var out []File
	if in.Board == nil || in.Board.Drawing.Board == nil {
		return nil
	}
	for _, s := range j.Sections() {
		vars := map[string]string{"N": in.Name}
		switch s.Type {
		case "gerber":
			vars["PREFIX"] = s.Prefix
			for _, o := range s.Outputs {
				if o.Type != "gerber_layer" {
					continue
				}
				f := File{Path: gerberName(o, vars), Output: o}
				if o.Function == "Copper" {
					for _, l := range o.Layers {
						if l >= 1 && l <= 16 {
							f.Copper = l
							break
						}
					}
				}
				out = append(out, f)
			}
		case "drill":
			vars["DRILLPREFIX"] = s.Prefix
			for _, o := range s.Outputs {
				for _, sp := range DrillSpans(in) {
					if o.Type == "excellon" && (sp[0] != o.From || sp[1] != o.To) {
						continue
					}
					vars["FROM"], vars["TO"] = strconv.Itoa(sp[0]), strconv.Itoa(sp[1])
					out = append(out, File{Path: expand(o.Filename, vars), Output: o, Drill: true, From: sp[0], To: sp[1]})
				}
			}
		}
	}
	return out
}

// Resolve expands a file name format as the CAM processor does: the
// resolved names its window shows ("%PREFIX/profile.gbr" with PREFIX
// "CAMOutputs/GerberFiles").
func Resolve(format string, vars map[string]string) string { return expand(format, vars) }

// DrillSpans are the layer spans the board's drill files cover, as From
// and To (1 and 16 for a two layer board without blind or buried vias).
func DrillSpans(in Input) [][2]int {
	if in.Board == nil || in.Board.Drawing.Board == nil {
		return nil
	}
	sc := scene.Board(in.Board.Eagle, scene.BoardOptions{})
	copper := usedCopper(rulesOf(in.Board.Drawing.Board))
	var out [][2]int
	for _, s := range drillSets(sc, copper[0], copper[len(copper)-1]) {
		out = append(out, [2]int{s.from, s.to})
	}
	return out
}
