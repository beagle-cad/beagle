package eagle

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
)

// DesignBlock is a design block file (.dbl): Eagle XML whose <eagle> holds
// a <designblock> with an HTML description, attributes and the drawings,
// a schematic and/or a board, each a <drawing> as in a .sch or .brd file.
type DesignBlock struct {
	Version     string
	Description string
	Attributes  []BlockAttribute
	Drawings    []*Drawing
}

// BlockAttribute is a design block's attribute (name and value).
type BlockAttribute struct {
	Name, Value string
}

// Schematic and Board return the block's drawings of each kind (nil when
// it has none).
func (b *DesignBlock) Schematic() *Drawing {
	return b.drawing(func(d *Drawing) bool { return d.Schematic != nil })
}
func (b *DesignBlock) Board() *Drawing {
	return b.drawing(func(d *Drawing) bool { return d.Board != nil })
}

func (b *DesignBlock) drawing(ok func(*Drawing) bool) *Drawing {
	for _, d := range b.Drawings {
		if ok(d) {
			return d
		}
	}
	return nil
}

// File wraps one of the block's drawings as a drawing file.
func (b *DesignBlock) File(d *Drawing) *File {
	return &File{Eagle: &Eagle{Version: b.Version, Drawing: d}}
}

// Attribute returns the value of a block attribute.
func (b *DesignBlock) Attribute(name string) (string, bool) {
	for _, a := range b.Attributes {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// ReadDesignBlock parses a design block.
func ReadDesignBlock(r io.Reader) (*DesignBlock, error) {
	root, err := parseTree(r)
	if err != nil {
		return nil, err
	}
	if root.Name != "eagle" {
		return nil, fmt.Errorf("root element is <%s>, not <eagle>", root.Name)
	}
	b := &DesignBlock{}
	for _, a := range root.Attrs {
		if a.Name == "version" {
			b.Version = a.Value
		}
	}
	var blk *Node
	for _, c := range root.Children {
		if c.Name == "designblock" {
			blk = c
		}
	}
	if blk == nil {
		return nil, fmt.Errorf("not a design block (no <designblock>)")
	}
	d := &decoder{}
	for _, c := range blk.Children {
		switch c.Name {
		case "description":
			b.Description = c.Text
		case "attributes":
			for _, a := range c.Children {
				if a.Name != "attribute" {
					continue
				}
				var ba BlockAttribute
				for _, x := range a.Attrs {
					switch x.Name {
					case "name":
						ba.Name = x.Value
					case "value":
						ba.Value = x.Value
					}
				}
				b.Attributes = append(b.Attributes, ba)
			}
		case "drawings":
			for _, dn := range c.Children {
				if dn.Name != "drawing" {
					continue
				}
				e := &Eagle{Version: b.Version, Drawing: decodeDrawing(dn, d)}
				normalize(e)
				b.Drawings = append(b.Drawings, e.Drawing)
			}
		}
	}
	return b, nil
}

// ReadDesignBlockFile parses the design block at path.
func ReadDesignBlockFile(path string) (*DesignBlock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := ReadDesignBlock(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

// WriteDesignBlock writes b in Eagle's design block format.
func WriteDesignBlock(w io.Writer, b *DesignBlock) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	wr := &writer{w: bw}
	bw.WriteString(prolog)
	wr.open("eagle")
	wr.str("version", b.Version)
	wr.endOpen()
	wr.open("designblock")
	wr.endOpen()
	wr.open("description")
	wr.textClose("description", b.Description)
	if len(b.Attributes) > 0 {
		wr.open("attributes")
		wr.endOpen()
		for _, a := range b.Attributes {
			wr.open("attribute")
			wr.str("name", a.Name)
			wr.str("value", a.Value)
			wr.selfClose()
		}
		wr.close("attributes")
	}
	wr.open("drawings")
	wr.endOpen()
	for _, d := range b.Drawings {
		d.encode(wr, "drawings")
	}
	wr.close("drawings")
	wr.close("designblock")
	wr.close("eagle")
	if wr.err != nil {
		return wr.err
	}
	return bw.Flush()
}

// WriteDesignBlockFile writes b to path.
func WriteDesignBlockFile(path string, b *DesignBlock) error {
	var buf bytes.Buffer
	if err := WriteDesignBlock(&buf, b); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
