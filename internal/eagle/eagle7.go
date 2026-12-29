package eagle

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
)

// Write7 writes e for EAGLE 7.x, as Eagle 9.6.1's WRITE 7 does (measured
// on drawings and libraries, byte for byte, tools/w7check): the file
// Write would write, with what EAGLE 8 and 9 added taken out:
//   - the version is 7.7.0;
//   - the URNs of managed libraries and their assets, their versions and
//     the locally modified flags, the 3D packages and their instances,
//     the SPICE models and probes, the Design Manager's filters, the
//     persistent groups, the labels' alignment and the keepoldvectorfont
//     setting are dropped (other attributes EAGLE 8 added, such as a
//     dimension's textsize, Eagle keeps);
//   - compatibility notes newer than 7.7 are dropped (the block too when
//     none is left);
//   - a library whose name an earlier library of the drawing has (a
//     managed and a local one, told apart only by the URN) is renamed
//     name@1 (@2, ...), and its parts and elements with it.
func Write7(w io.Writer, e *Eagle) error {
	var buf bytes.Buffer
	if err := Write(&buf, e); err != nil {
		return err
	}
	root, err := parseTree(&buf)
	if err != nil {
		return err
	}
	to7(root)
	bw := bufio.NewWriterSize(w, 1<<16)
	wr := &writer{w: bw}
	bw.WriteString(prolog)
	root.encode(wr)
	if wr.err != nil {
		return wr.err
	}
	return bw.Flush()
}

// WriteFile7 writes e to path for EAGLE 7.x.
func WriteFile7(path string, e *Eagle) error {
	var buf bytes.Buffer
	if err := Write7(&buf, e); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// Attributes and elements EAGLE 7 does not know.
var (
	drop7Attrs = map[string]bool{"urn": true, "library_version": true, "library_urn": true, "package3d_urn": true,
		"override_package3d_urn": true, "override_package_urn": true, "override_locally_modified": true,
		"locally_modified": true, "library_locally_modified": true, "grouprefs": true}
	drop7Elems = map[string]bool{"packages3d": true, "package3dinstances": true, "spice": true, "probe": true,
		"filters": true, "groups": true}
)

func to7(root *Node) {
	setAttr(root, "version", "7.7.0")
	renameLibraries7(root)
	var walk func(n *Node)
	walk = func(n *Node) {
		attrs := n.Attrs[:0]
		for _, a := range n.Attrs {
			if !drop7Attrs[a.Name] {
				attrs = append(attrs, a)
			}
		}
		n.Attrs = attrs
		if n.Name == "label" {
			n.Attrs = without(n.Attrs, "align")
		}
		kids := n.Children[:0]
		for _, c := range n.Children {
			switch {
			case drop7Elems[c.Name]:
				continue
			case c.Name == "setting" && c.Has("keepoldvectorfont"):
				if len(c.Attrs) == 1 {
					continue
				}
				c.Attrs = without(c.Attrs, "keepoldvectorfont")
			case c.Name == "note" && newerThan7(attr(c, "version")):
				continue
			}
			walk(c)
			if c.Name == "compatibility" && len(c.Children) == 0 {
				continue
			}
			kids = append(kids, c)
		}
		n.Children = kids
	}
	walk(root)
}

// newerThan7 reports whether a compatibility note's version is after 7.7.
func newerThan7(v string) bool {
	maj, min, _ := strings.Cut(v, ".")
	a, err1 := strconv.Atoi(maj)
	b, _ := strconv.Atoi(min)
	return err1 == nil && (a > 7 || a == 7 && b > 7)
}

// renameLibraries7 gives the libraries of a schematic or board that share
// a name (EAGLE 7 tells libraries apart by name alone) names of their own,
// and their parts and elements the new names.
func renameLibraries7(root *Node) {
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Name == "schematic" || n.Name == "board" {
			renameIn7(n)
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

func renameIn7(n *Node) {
	libs := child(n, "libraries")
	if libs == nil {
		return
	}
	used := map[string]bool{}
	for _, l := range libs.Children {
		used[strings.ToLower(attr(l, "name"))] = true
	}
	seen := map[string]bool{}
	type key struct{ name, urn string }
	renamed := map[key]string{}
	for _, l := range libs.Children {
		name := attr(l, "name")
		if !seen[strings.ToLower(name)] {
			seen[strings.ToLower(name)] = true
			continue
		}
		nn := name
		for k := 1; ; k++ {
			nn = name + "@" + strconv.Itoa(k)
			if !used[strings.ToLower(nn)] {
				break
			}
		}
		used[strings.ToLower(nn)] = true
		renamed[key{name, attr(l, "urn")}] = nn
		setAttr(l, "name", nn)
	}
	if len(renamed) == 0 {
		return
	}
	var walk func(m *Node)
	walk = func(m *Node) {
		if (m.Name == "part" || m.Name == "element") && m.Has("library") {
			if nn, ok := renamed[key{attr(m, "library"), attr(m, "library_urn")}]; ok {
				setAttr(m, "library", nn)
			}
		}
		for _, c := range m.Children {
			if c != libs {
				walk(c)
			}
		}
	}
	walk(n)
}

func child(n *Node, name string) *Node {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func attr(n *Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

func setAttr(n *Node, name, v string) {
	for i := range n.Attrs {
		if n.Attrs[i].Name == name {
			n.Attrs[i].Value = v
			return
		}
	}
	n.Attrs = append(n.Attrs, Attr{Name: name, Value: v})
}

func without(as []Attr, name string) []Attr {
	var out []Attr
	for _, a := range as {
		if a.Name != name {
			out = append(out, a)
		}
	}
	return out
}
