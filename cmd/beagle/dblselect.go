package main

import "beagle/internal/editor"

// File > Save Selection as Design Block: as in Eagle, GROUP selects (adding to what is selected);
// Ctrl+right-click finishes. A schematic's selection must stand on its
// own (an Error lists what's missing); with the board or schematic open
// too, the selection goes on there, its counterparts already selected,
// and a second Ctrl+right-click opens "Generate Design Block" for both.

// dblSelection is the selection in progress in a drawing window.
type dblSelection struct {
	second bool // the pair's editor, after the first finished
}

// startDblSelection is the menu item.
func (d *drawingTab) startDblSelection() {
	d.dblSel = &dblSelection{}
	d.startCommand("GROUP")
	d.ed.Group = nil
	if p := d.ed.Pair; p != nil {
		p.Group = nil
	}
}

// dblSelSuffix is what Eagle adds to GROUP's prompt while selecting.
func (d *drawingTab) dblSelSuffix() string {
	if d.dblSel != nil && d.ed.Active() != "GROUP" {
		d.dblSel = nil // ended (Esc, another command)
	}
	if d.dblSel == nil {
		return ""
	}
	if !d.dblSel.second && d.ed.Pair != nil {
		return ". Ctrl+right-click to continue selection in the other editor."
	}
	return ". Ctrl+right-click to finish selection."
}

// finishDblSelection is Ctrl+right-click while selecting.
func (d *drawingTab) finishDblSelection() {
	sel := d.dblSel
	e := d.ed
	if probs := e.SelectionProblems(); len(probs) > 0 {
		d.errMsg = editor.SelectionError(probs)
		return
	}
	if !sel.second && e.Pair != nil {
		// On in the other editor, with the counterparts selected.
		e.GroupCounterparts()
		d.dblSel = nil
		mine, theirs := e.Group, e.Pair.Group
		d.ed.Stop()
		e.Group = mine // kept for the block
		d.a.ShowEditor(e.Pair)
		if o := d.a.tabOf(e.Pair); o != nil {
			o.dblSel = &dblSelection{second: true}
			o.startCommand("GROUP")
			o.ed.Group = theirs
		}
		return
	}
	d.dblSel = nil
	mine := e.Group
	d.ed.Stop()
	e.Group = mine
	b, err := e.SelectionBlock()
	if err != nil {
		d.errMsg = err.Error()
		return
	}
	d.genBlock = &genBlockDialog{block: b, sel: -1, name: "design-block"}
}
