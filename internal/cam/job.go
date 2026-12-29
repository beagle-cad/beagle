// Package cam implements the CAM processor: .cam job files and the
// outputs they describe (Gerber RS-274X with X2 attributes, the Gerber job
// file, Excellon drill files, pick and place lists and bills of material).
package cam

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Job is a CAM job. The JSON tree is kept as read so that saving writes
// back what was loaded (with Eagle's layout: keys sorted, four-space
// indent); the accessors interpret it.
type Job struct {
	Raw map[string]any
}

// LoadJob reads a .cam file.
func LoadJob(path string) (*Job, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseJob(data)
}

// ParseJob parses .cam JSON.
func ParseJob(data []byte) (*Job, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		return nil, fmt.Errorf("CAM job: %v", err)
	}
	if t, _ := m["type"].(string); t != "" && t != "EAGLE CAM job" {
		return nil, fmt.Errorf("CAM job: unknown type %q", t)
	}
	return &Job{Raw: m}, nil
}

// Marshal writes the job as Eagle does: keys sorted, four-space indent,
// empty lists and objects on two lines, CR LF line ends.
func (j *Job) Marshal() ([]byte, error) {
	var b bytes.Buffer
	if err := writeJSON(&b, j.Raw, 0); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeJSON(b *bytes.Buffer, v any, depth int) error {
	ind := strings.Repeat("    ", depth)
	nl := "\r\n"
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("{" + nl)
		for i, k := range keys {
			kb, _ := json.Marshal(k)
			b.WriteString(ind + "    " + string(kb) + ": ")
			if err := writeJSON(b, x[k], depth+1); err != nil {
				return err
			}
			if i < len(keys)-1 {
				b.WriteString(",")
			}
			b.WriteString(nl)
		}
		b.WriteString(ind + "}")
	case []any:
		b.WriteString("[" + nl)
		for i, e := range x {
			b.WriteString(ind + "    ")
			if err := writeJSON(b, e, depth+1); err != nil {
				return err
			}
			if i < len(x)-1 {
				b.WriteString(",")
			}
			b.WriteString(nl)
		}
		b.WriteString(ind + "]")
	default:
		var e bytes.Buffer
		enc := json.NewEncoder(&e)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(x); err != nil {
			return err
		}
		b.Write(bytes.TrimRight(e.Bytes(), "\n"))
	}
	if depth == 0 {
		b.WriteString(nl)
	}
	return nil
}

// Section is one output section of a job (gerber, drill, assembly,
// drawing).
type Section struct {
	Raw     map[string]any
	Type    string // gerber, drill, assembly, drawing
	Prefix  string
	Integer int // coordinate format
	Decimal int
	JobFile bool // generate_job_file (gerber)
	// Version is a Gerber section's output type: "X2", "RS274X" or
	// "RS274X_X2COMMENTS" (Gerber RS-274X with comments).
	Version string
	Outputs []Output
}

// Output is one file (or file set) of a section.
type Output struct {
	Raw        map[string]any
	Type       string // gerber_layer, autodrills, drill_layer..., bom, pick_and_place
	Name       string
	Filename   string
	Layers     []int
	Outline    bool // board_outline
	Milling    bool
	Negative   bool // polarity negative
	Mirror     bool
	Rotate     bool
	UpsideDown bool
	OffsetX    float64
	OffsetY    float64
	Function   string // config.file_function
	Index      int    // config.index, else config.layer
	Copper     int    // config.layer: a copper file's place in the stack (L1, L2, ...)
	Details    string // config.layer_details: mixed, plane, signal
	LayerType  string // top, bottom, inner
	Plating    string
	ListType   string // bom: values, parts
	ListAttr   bool
	Format     string          // assembly output_format
	Drills     map[string]bool // excellon: PTH, NPTH, VIA
	From, To   int             // excellon: layer span
}

// Units returns "metric" or "imperial".
func (j *Job) Units() string {
	u, _ := j.Raw["units"].(string)
	if u == "" {
		u = "metric"
	}
	return u
}

// Description returns the English description.
func (j *Job) Description() string {
	if d, ok := j.Raw["description"].(map[string]any); ok {
		if s, ok := d["EN"].(string); ok {
			return s
		}
	}
	return ""
}

// Sections returns the job's output sections.
func (j *Job) Sections() []Section {
	var out []Section
	list, _ := j.Raw["outputs"].([]any)
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		s := Section{Raw: m, Type: str(m, "output_type"), Prefix: str(m, "filename_prefix"), JobFile: boolean(m, "generate_job_file"),
			Version: str(m, "version")}
		if f, ok := m["format_specifier"].(map[string]any); ok {
			s.Integer, s.Decimal = int(num(f, "integer")), int(num(f, "decimal"))
		}
		outs, _ := m["outputs"].([]any)
		for _, y := range outs {
			om, ok := y.(map[string]any)
			if !ok {
				continue
			}
			o := Output{Raw: om, Type: str(om, "type"), Name: str(om, "name"), Filename: str(om, "filename_format"),
				Outline: boolean(om, "board_outline"), Milling: boolean(om, "milling"),
				Negative: str(om, "polarity") == "negative", ListType: str(om, "list_type"),
				ListAttr: boolean(om, "list_attribute"), Format: str(om, "output_format")}
			if ls, ok := om["layers"].([]any); ok {
				for _, l := range ls {
					if n, ok := l.(json.Number); ok {
						v, _ := n.Int64()
						o.Layers = append(o.Layers, int(v))
					}
				}
			}
			if d, ok := om["drills"].(map[string]any); ok {
				o.Drills = map[string]bool{}
				for k := range d {
					o.Drills[k] = boolean(d, k)
				}
			}
			if l, ok := om["layers"].(map[string]any); ok {
				o.From, o.To = int(num(l, "from")), int(num(l, "to"))
			}
			if a, ok := om["advanced_options"].(map[string]any); ok {
				o.Mirror, o.Rotate, o.UpsideDown = boolean(a, "mirror"), boolean(a, "rotate"), boolean(a, "upside_down")
				o.OffsetX, o.OffsetY = num(a, "offset_x"), num(a, "offset_y")
			}
			if c, ok := om["config"].(map[string]any); ok {
				o.Function, o.LayerType, o.Plating = str(c, "file_function"), strings.ToLower(str(c, "layer_type")), str(c, "plating")
				o.Index, o.Copper, o.Details = int(num(c, "index")), int(num(c, "layer")), str(c, "layer_details")
				if o.Index == 0 {
					o.Index = o.Copper
				}
			}
			s.Outputs = append(s.Outputs, o)
		}
		out = append(out, s)
	}
	return out
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func boolean(m map[string]any, k string) bool {
	b, _ := m[k].(bool)
	return b
}

func num(m map[string]any, k string) float64 {
	switch v := m[k].(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case float64:
		return v
	}
	return 0
}
