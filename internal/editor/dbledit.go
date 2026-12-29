package editor

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"beagle/internal/eagle"
)

// Design block editing (EDIT name.dbl;): the block's schematic and board
// open as a pair of "Design Block" editors, as in Eagle; WRITE saves them
// back as a design block, with the description and attributes Design Block
// properties... edits.

// BlockInfo is what a design block keeps beside its drawings; the
// editors of one block share it.
type BlockInfo struct {
	Path        string // the .dbl file ("" for a new block)
	Description string
	Attributes  []eagle.BlockAttribute // the user's (the automatic ones are computed)
}

// DesignBlockEditor is implemented by user interfaces that edit design
// blocks: EDIT name.dbl opens Eagle's "Modify Design block" dialog for
// the file (typed without its semicolon) or the block's editors.
type DesignBlockEditor interface {
	EditDesignBlock(e *Editor, path string) error
}

// BlockPropertiesUI is implemented by user interfaces with Eagle's
// Design Block properties dialog (INFO .dbl).
type BlockPropertiesUI interface {
	ShowBlockProperties(e *Editor)
}

// DesignBlockSaver is implemented by user interfaces that ask where to
// save a design block (WRITE in a block's editor: Eagle's "Select a file
// name for the Design Block").
type DesignBlockSaver interface {
	SaveDesignBlockAs(e *Editor)
}

// OpenDesignBlock loads a design block's drawings into editors: a
// schematic and a board are linked as a pair. It returns the board's
// editor when there is one (Eagle numbers it 1), else the schematic's.
func OpenDesignBlock(path string) (*Editor, error) {
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil {
		return nil, err
	}
	return editorsOfBlock(b, &BlockInfo{Path: path, Description: b.Description, Attributes: userAttributes(b.Attributes)})
}

// NewDesignBlock is a new, empty design block: a schematic and its board.
func NewDesignBlock() (*Editor, error) {
	b := &eagle.DesignBlock{Version: NewDrawing(Schematic).Version}
	b.Drawings = []*eagle.Drawing{NewDrawing(Schematic).Drawing, NewDrawing(Board).Drawing}
	return editorsOfBlock(b, &BlockInfo{})
}

func editorsOfBlock(b *eagle.DesignBlock, info *BlockInfo) (*Editor, error) {
	var sch, brd *Editor
	for _, d := range b.Drawings {
		e, err := New(b.File(d), "")
		if err != nil {
			return nil, err
		}
		e.Block = info
		if d.Board != nil {
			brd = e
		} else {
			sch = e
		}
	}
	switch {
	case sch != nil && brd != nil:
		link(brd, sch)
		return brd, nil
	case brd != nil:
		return brd, nil
	case sch != nil:
		return sch, nil
	}
	return nil, errors.New("the design block has no drawings")
}

func userAttributes(as []eagle.BlockAttribute) []eagle.BlockAttribute {
	var out []eagle.BlockAttribute
	for _, a := range as {
		if !IsAutoBlockAttribute(a.Name) {
			out = append(out, a)
		}
	}
	return out
}

// SaveBlock writes the block being edited (WRITE in a block's editor):
// to name, or to its file; the editors are saved then.
func (e *Editor) SaveBlock(name string) error {
	if e.Block == nil {
		return errors.New("not a design block")
	}
	if name == "" {
		name = e.Block.Path
	}
	if name == "" {
		return errors.New("WRITE: give the design block's name")
	}
	if !strings.EqualFold(filepath.Ext(name), ".dbl") {
		name += ".dbl"
	}
	b, err := e.DesignBlock()
	if err != nil {
		return err
	}
	path, err := e.SaveDesignBlock(b, name, e.Block.Description, e.Block.Attributes)
	if err != nil {
		return err
	}
	e.Block.Path = path
	for _, x := range e.editors() {
		x.dirty = false
	}
	return nil
}

// ModifyDesignBlock rewrites a design block file with a new description
// and attributes (Eagle's "Modify Design block" dialog, Save).
func ModifyDesignBlock(path, description string, attrs []eagle.BlockAttribute) error {
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil {
		return err
	}
	b.Description = description
	all := AutoBlockAttributes(b)
	all = append(all, userAttributes(attrs)...)
	sortAttributes(all)
	b.Attributes = all
	if err := eagle.WriteDesignBlockFile(path, b); err != nil {
		return fmt.Errorf("design block %s: %v", filepath.Base(path), err)
	}
	return nil
}

// MarkModified marks the drawing as changed (the design block's
// description or attributes changed: WRITE saves them).
func (e *Editor) MarkModified() { e.modified() }

// modified marks the drawing as changed.
func (e *Editor) modified() {
	e.dirty = true
	e.edits++
}

// Edits changes whenever the drawing does (not on commands that change
// nothing, as Rev): Live DRC runs when it moves.
func (e *Editor) Edits() int { return e.edits }
