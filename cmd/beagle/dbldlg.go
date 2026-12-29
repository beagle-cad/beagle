package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/scene"
)

// genBlockDialog is WRITE DBL's dialog, laid out as Eagle 9.6.1's
// "Generate Design Block": at the left "Description:" with the description's preview over
// its HTML source, "Attributes:" (Name, Value; the automatic AIRWIRES,
// BOARDSIZE and LAYERS first, not changeable) with New, Change and Del; at
// the right the schematic's preview over the board's; Save as... (a file
// dialog in the design block directory) and Cancel.
type genBlockDialog struct {
	opened bool
	block  *eagle.DesignBlock
	desc   string
	attrs  []eagle.BlockAttribute // the user's
	sel    int                    // the selected row (-1: none)
	edit   *blockAttrEdit
	pv     [2]preview
	err    string
	name   string // the file name, typed where there is no file dialog
	// Eagle's "Modify Design block" (Save instead of Save as...): of a
	// block file (EDIT name.dbl), or of the block being edited (Design
	// Block properties..., INFO .dbl).
	file  string
	props *editor.BlockInfo
}

func (g *genBlockDialog) title() string {
	if g.file != "" || g.props != nil {
		return "Modify Design block"
	}
	return "Generate Design Block"
}

// modifyBlockFile opens "Modify Design block" for a design block file.
func (d *drawingTab) modifyBlockFile(path string) error {
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil {
		return err
	}
	g := &genBlockDialog{block: blockWithAutos(b), sel: -1, file: path, desc: b.Description}
	g.attrs = userAttrs(b.Attributes)
	d.genBlock = g
	return nil
}

// ShowBlockProperties is Edit > Design Block properties... and INFO .dbl
// in a design block's editor (editor.BlockPropertiesUI).
func (d *drawingTab) ShowBlockProperties(e *editor.Editor) {
	b, err := e.DesignBlock()
	if err != nil {
		d.errMsg = err.Error()
		return
	}
	g := &genBlockDialog{block: b, sel: -1, props: e.Block, desc: e.Block.Description}
	g.attrs = append([]eagle.BlockAttribute(nil), e.Block.Attributes...)
	d.genBlock = g
}

// blockWithAutos is a block whose attributes are its automatic ones only
// (the dialog lists the user's after them).
func blockWithAutos(b *eagle.DesignBlock) *eagle.DesignBlock {
	c := *b
	c.Attributes = editor.AutoBlockAttributes(b)
	return &c
}

func userAttrs(as []eagle.BlockAttribute) []eagle.BlockAttribute {
	var out []eagle.BlockAttribute
	for _, a := range as {
		if !editor.IsAutoBlockAttribute(a.Name) {
			out = append(out, a)
		}
	}
	return out
}

// blockAttrEdit is New's or Change's small dialog.
type blockAttrEdit struct {
	opened      bool
	index       int // -1: New
	name, value string
}

// GenerateDesignBlock opens the dialog (editor.DesignBlockUI).
func (d *drawingTab) GenerateDesignBlock(e *editor.Editor) {
	b, err := e.DesignBlock()
	if err != nil {
		d.errMsg = err.Error()
		return
	}
	name := "design-block"
	if e.Path != "" {
		name = strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	}
	g := &genBlockDialog{block: b, sel: -1, name: name}
	if d.typedSemi && nativeDialogs {
		// "WRITE DBL;": straight to the file dialog, without a description,
		// as Eagle.
		if p, ok := g.target(d); ok {
			if path, err := e.WriteDesignBlock(p, "", nil); err != nil {
				d.errMsg = err.Error()
			} else {
				d.status = "Design block saved as " + path
			}
		}
		return
	}
	d.genBlock = g
}

func (g *genBlockDialog) rows() []eagle.BlockAttribute {
	return append(append([]eagle.BlockAttribute(nil), g.block.Attributes...), g.attrs...)
}

func (g *genBlockDialog) draw(d *drawingTab) {
	title := g.title()
	if !g.opened {
		imgui.OpenPopupStr(title)
		g.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(1044, 759), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.genBlock = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + px(8)
	avail := imgui.ContentRegionAvail()
	leftW := avail.X * 579 / 1006
	imgui.BeginChildStrV("##dblleft", imgui.Vec2{X: leftW, Y: avail.Y - foot}, 0, 0)
	imgui.TextUnformatted("Description:")
	h := imgui.ContentRegionAvail().Y
	paneH := (h*379/634 - imgui.TextLineHeightWithSpacing()) / 2
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##dblpreview", imgui.Vec2{X: -1, Y: paneH}, imgui.ChildFlagsBorders, 0)
	head, body := descriptionText(g.desc)
	if head == "" && body == "" {
		imgui.TextDisabled("<Here you will see a preview of your description.>")
	} else {
		if head != "" {
			imgui.TextWrapped(strings.ReplaceAll(head, "%", "%%"))
		}
		if body != "" {
			imgui.TextWrapped(strings.ReplaceAll(body, "%", "%%"))
		}
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	imgui.InputTextMultiline("##dblsource", &g.desc, imgui.Vec2{X: -1, Y: paneH}, 0, nil)
	if g.desc == "" {
		min := imgui.ItemRectMin()
		imgui.WindowDrawList().AddTextVec2(imgui.Vec2{X: min.X + px(5), Y: min.Y + px(4)},
			imgui.ColorU32Vec4(imgui.Vec4{X: 0.55, Y: 0.55, Z: 0.55, W: 1}), "<Enter your html description here.>")
	}
	noteField("field:Description", g.desc)
	imgui.TextUnformatted("Attributes:")
	rows := g.rows()
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
	tableH := imgui.ContentRegionAvail().Y - imgui.FrameHeightWithSpacing() - px(6)
	if imgui.BeginTableV("##dblattrs", 2, flags, imgui.Vec2{X: -1, Y: tableH}, 0) {
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableSetupColumnV("Value", imgui.TableColumnFlagsWidthStretch, 1, 1)
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableHeadersRow()
		for i, a := range rows {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(fmt.Sprintf("%s##dbla%d", a.Name, i), g.sel == i, imgui.SelectableFlagsSpanAllColumns, imgui.Vec2{}) {
				g.sel = i
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(a.Value)
		}
		imgui.EndTable()
	}
	bw := px(78)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.CursorPosX() + imgui.ContentRegionAvail().X - 3*bw - 2*sp)
	if dialogButton("New", imgui.Vec2{X: bw, Y: 0}) {
		g.edit = &blockAttrEdit{index: -1}
	}
	user := g.sel >= len(g.block.Attributes) && g.sel < len(rows)
	imgui.SameLine()
	imgui.BeginDisabledV(!user)
	if dialogButton("Change", imgui.Vec2{X: bw, Y: 0}) && user {
		a := rows[g.sel]
		g.edit = &blockAttrEdit{index: g.sel - len(g.block.Attributes), name: a.Name, value: a.Value}
	}
	imgui.SameLine()
	if dialogButton("Del", imgui.Vec2{X: bw, Y: 0}) && user {
		k := g.sel - len(g.block.Attributes)
		g.attrs = append(g.attrs[:k], g.attrs[k+1:]...)
		g.sel = -1
	}
	imgui.EndDisabled()
	g.drawEdit()
	imgui.EndChild()

	imgui.SameLine()
	imgui.BeginChildStrV("##dblright", imgui.Vec2{X: -1, Y: avail.Y - foot}, 0, 0)
	g.previews()
	imgui.EndChild()

	if g.err != "" {
		imgui.TextUnformatted(g.err)
		imgui.SameLine()
	}
	if !nativeDialogs && g.file == "" && g.props == nil {
		// No file dialog (scripted runs): the name is typed here.
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("File name:")
		imgui.SameLine()
		imgui.SetNextItemWidth(px(300))
		imgui.InputTextWithHint("##dblname", "", &g.name, 0, nil)
		noteField("field:File name", g.name)
		imgui.SameLine()
	}
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*px(80) - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	label := "Save as..."
	if g.file != "" || g.props != nil {
		label = "Save"
	}
	if dialogButton(label, imgui.Vec2{X: px(80), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive() && g.edit == nil) {
		switch {
		case g.file != "":
			if err := editor.ModifyDesignBlock(g.file, g.desc, g.attrs); err != nil {
				g.err = err.Error()
			} else {
				d.status = "Design block " + g.file + " saved"
				close = true
			}
		case g.props != nil:
			// Kept with the block; WRITE saves it.
			g.props.Description, g.props.Attributes = g.desc, g.attrs
			d.ed.MarkModified()
			close = true
		default:
			if p, ok := g.target(d); ok {
				if path, err := d.ed.SaveDesignBlock(g.block, p, g.desc, g.attrs); err != nil {
					g.err = err.Error()
				} else {
					d.status = "Design block saved as " + path
					close = true
				}
			}
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(80), Y: 0}) || (escPressed() && g.edit == nil) {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.genBlock = nil
	}
	imgui.EndPopup()
}

// target asks where to save: Eagle's "Select a file name for the Design
// Block" in the design block directory (*.dbl), or the typed name.
func (g *genBlockDialog) target(d *drawingTab) (string, bool) {
	if !nativeDialogs {
		n := strings.TrimSpace(g.name)
		return n, n != ""
	}
	dir := ""
	if dirs := d.ed.DesignBlockDirs(); len(dirs) > 0 {
		dir = dirs[0]
		os.MkdirAll(dir, 0o755)
	}
	return saveFileDialog("Select a file name for the Design Block", filterFor(".dbl", "Design blocks"), dir, g.name+".dbl", ".dbl")
}

// previews draws the block's schematic over its board (one fills the
// pane alone).
func (g *genBlockDialog) previews() {
	drawBlockPreviews(g.block, &g.pv, "gen", imgui.ContentRegionAvail())
}

// drawBlockPreviews draws a design block's schematic (its first sheet)
// over its board, on white as Eagle's dialogs show them.
func drawBlockPreviews(b *eagle.DesignBlock, pv *[2]preview, id string, avail imgui.Vec2) {
	sch, brd := b.Schematic(), b.Board()
	n := 0
	if sch != nil {
		n++
	}
	if brd != nil {
		n++
	}
	if n == 0 {
		return
	}
	h := (avail.Y - float32(n-1)*imgui.CurrentStyle().ItemSpacing().Y) / float32(n)
	key := fmt.Sprintf("%p", b)
	if sch != nil {
		f := b.File(sch)
		pv[0].draw(id+"sch", key, func() *scene.Scene { return scene.Schematic(f.Eagle, 0) }, false, imgui.Vec2{X: -1, Y: h})
	}
	if brd != nil {
		f := b.File(brd)
		pv[1].light = true
		pv[1].draw(id+"brd", key, func() *scene.Scene { return scene.Board(f.Eagle, scene.BoardOptions{}) }, true, imgui.Vec2{X: -1, Y: h})
	}
}

// drawEdit is New's and Change's dialog: Name and Value.
func (g *genBlockDialog) drawEdit() {
	ed := g.edit
	if ed == nil {
		return
	}
	const title = "Attribute"
	if !ed.opened {
		imgui.OpenPopupStr(title)
		ed.opened = true
	}
	if !beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		g.edit = nil
		return
	}
	for _, f := range []struct {
		label string
		v     *string
	}{{"Name", &ed.name}, {"Value", &ed.value}} {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(f.label)
		imgui.SameLineV(px(60), 0)
		imgui.SetNextItemWidth(px(260))
		imgui.BeginDisabledV(f.label == "Name" && ed.index >= 0)
		imgui.InputTextWithHint("##attr"+f.label, "", f.v, 0, nil)
		imgui.EndDisabled()
		noteField("field:"+f.label, *f.v)
	}
	done := false
	if dialogButton("OK", imgui.Vec2{X: px(78), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		name := strings.ToUpper(strings.TrimSpace(ed.name))
		switch {
		case name == "" || strings.ContainsAny(name, " \t"):
		case editor.IsAutoBlockAttribute(name):
		case ed.index >= 0:
			g.attrs[ed.index].Value = ed.value
			done = true
		default:
			replaced := false
			for i := range g.attrs {
				if g.attrs[i].Name == name {
					g.attrs[i].Value, replaced = ed.value, true
				}
			}
			if !replaced {
				g.attrs = append(g.attrs, eagle.BlockAttribute{Name: name, Value: ed.value})
				sort.SliceStable(g.attrs, func(i, j int) bool { return g.attrs[i].Name < g.attrs[j].Name })
			}
			done = true
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		g.edit = nil
	}
	imgui.EndPopup()
}

// pasteBlockDialog is PASTE DBL's dialog, as Eagle 9.6.1's "Paste Design
// Block": at the left the design
// block directories as a tree ("Design block"; folders and blocks sorted
// together, ignoring case, named without ".dbl"), Search with
// Description and Attributes to search in; at the right the block's
// preview, its description and its attributes (Attribute, Value); OK
// pastes it (in a board attached to the cursor), Cancel.
type pasteBlockDialog struct {
	opened     bool
	search     string
	inDesc     bool
	inAttrs    bool
	sel        string // the chosen file
	block      *eagle.DesignBlock
	err        string
	pv         [2]preview
	dirs       []string
	cache      map[string]*eagle.DesignBlock
	focusFirst bool
}

// ChooseDesignBlock opens the dialog (editor.DesignBlockChooser).
func (d *drawingTab) ChooseDesignBlock(e *editor.Editor) {
	if d.pasteBlock != nil {
		return
	}
	d.pasteBlock = &pasteBlockDialog{inDesc: true, inAttrs: true, dirs: e.DesignBlockDirs(), cache: map[string]*eagle.DesignBlock{}}
}

// blockEntry is a row of the tree: a folder or a design block.
type blockEntry struct {
	name, path string
	dir        bool
}

func blockEntries(dir string) []blockEntry {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []blockEntry
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		switch {
		case de.IsDir():
			out = append(out, blockEntry{name: de.Name(), path: p, dir: true})
		case strings.EqualFold(filepath.Ext(de.Name()), ".dbl"):
			// Eagle names a block up to its first dot ("Oscillator-32"
			// for Oscillator-32.768K.dbl).
			n := de.Name()
			if i := strings.Index(n, "."); i > 0 {
				n = n[:i]
			}
			out = append(out, blockEntry{name: n, path: p})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	return out
}

func (pb *pasteBlockDialog) load(path string) *eagle.DesignBlock {
	if b, ok := pb.cache[path]; ok {
		return b
	}
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil {
		pb.err = err.Error()
	}
	pb.cache[path] = b
	return b
}

// matches reports whether a block is shown for the search text: its name,
// and its description and attributes as chosen.
func (pb *pasteBlockDialog) matches(e blockEntry) bool {
	q := strings.ToLower(strings.TrimSpace(pb.search))
	if q == "" || strings.Contains(strings.ToLower(e.name), q) {
		return true
	}
	b := pb.load(e.path)
	if b == nil {
		return false
	}
	if pb.inDesc && strings.Contains(strings.ToLower(stripTags(b.Description)), q) {
		return true
	}
	if pb.inAttrs {
		for _, a := range b.Attributes {
			if strings.Contains(strings.ToLower(a.Name+" "+a.Value), q) {
				return true
			}
		}
	}
	return false
}

func (pb *pasteBlockDialog) tree(dir string, depth int) {
	for _, e := range blockEntries(dir) {
		if e.dir {
			if depth > 8 {
				continue
			}
			if treeNodeEx(e.name+"##"+e.path, 0) {
				pb.tree(e.path, depth+1)
				imgui.TreePop()
			}
			continue
		}
		if !pb.matches(e) {
			continue
		}
		flags := imgui.TreeNodeFlagsLeaf | imgui.TreeNodeFlagsNoTreePushOnOpen | imgui.TreeNodeFlagsSpanAvailWidth
		if pb.sel == e.path {
			flags |= imgui.TreeNodeFlagsSelected
		}
		treeNodeEx(e.name+"##"+e.path, flags)
		noteItem(e.name)
		if imgui.IsItemClicked() {
			pb.sel, pb.block = e.path, pb.load(e.path)
		}
		if imgui.IsItemHovered() && imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
			pb.sel, pb.block = e.path, pb.load(e.path)
			pb.focusFirst = true // OK at once
		}
	}
}

func (pb *pasteBlockDialog) draw(d *drawingTab) {
	const title = "Paste Design Block"
	if !pb.opened {
		imgui.OpenPopupStr(title)
		pb.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(784, 759), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.pasteBlock = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + px(8)
	avail := imgui.ContentRegionAvail()
	leftW := avail.X * 372 / 746
	imgui.BeginChildStrV("##pbleft", imgui.Vec2{X: leftW, Y: avail.Y - foot}, 0, 0)
	listH := imgui.ContentRegionAvail().Y - 2*imgui.FrameHeightWithSpacing()
	imgui.BeginChildStrV("##pbtree", imgui.Vec2{X: -1, Y: listH}, imgui.ChildFlagsBorders, 0)
	imgui.TextDisabled("Design block")
	imgui.Separator()
	for _, dir := range pb.dirs {
		if treeNodeEx(filepath.Base(dir)+"##"+dir, imgui.TreeNodeFlagsDefaultOpen) {
			pb.tree(dir, 0)
			imgui.TreePop()
		}
	}
	imgui.EndChild()
	imgui.SetCursorPosX(px(60))
	checkbox("Description", &pb.inDesc)
	imgui.SameLine()
	checkbox("Attributes", &pb.inAttrs)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Search")
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	imgui.InputTextWithHint("##pbsearch", "", &pb.search, 0, nil)
	noteField("field:Search", pb.search)
	imgui.EndChild()

	imgui.SameLine()
	imgui.BeginChildStrV("##pbright", imgui.Vec2{X: -1, Y: avail.Y - foot}, 0, 0)
	h := imgui.ContentRegionAvail().Y
	if pb.block != nil {
		drawBlockPreviews(pb.block, &pb.pv, "paste", imgui.Vec2{X: imgui.ContentRegionAvail().X, Y: h * 221 / 654})
	} else {
		imgui.BeginChildStrV("##pbempty", imgui.Vec2{X: -1, Y: h * 221 / 654}, imgui.ChildFlagsBorders, 0)
		imgui.EndChild()
	}
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##pbdesc", imgui.Vec2{X: -1, Y: h * 211 / 654}, imgui.ChildFlagsBorders, 0)
	if pb.block != nil {
		head, body := descriptionText(pb.block.Description)
		for _, t := range []string{head, body} {
			if t != "" {
				imgui.TextWrapped(strings.ReplaceAll(t, "%", "%%"))
			}
		}
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##pbattrs", 2, flags, imgui.Vec2{X: -1, Y: -1}, 0) {
		imgui.TableSetupColumnV("Attribute", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableSetupColumnV("Value", imgui.TableColumnFlagsWidthStretch, 1, 1)
		imgui.TableHeadersRow()
		if pb.block != nil {
			for _, a := range pb.block.Attributes {
				imgui.TableNextRow()
				imgui.TableNextColumn()
				imgui.TextUnformatted(a.Name)
				imgui.TableNextColumn()
				imgui.TextUnformatted(a.Value)
			}
		}
		imgui.EndTable()
	}
	imgui.EndChild()

	if pb.err != "" {
		imgui.TextUnformatted(pb.err)
		imgui.SameLine()
	}
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*px(80) - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	ok := pb.block != nil
	imgui.BeginDisabledV(!ok)
	if (dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || pb.focusFirst || (enterPressed() && !imgui.IsAnyItemActive())) && ok {
		pb.focusFirst = false
		d.startCommand("PASTE DBL '" + strings.ReplaceAll(pb.sel, "'", "''") + "'")
		close = true
	}
	imgui.EndDisabled()
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(80), Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.pasteBlock = nil
	}
	imgui.EndPopup()
}

// EditDesignBlock is EDIT name.dbl (editor.DesignBlockEditor): typed
// without its semicolon, Eagle's "Modify Design block" for the file;
// otherwise the block's editors.
func (d *drawingTab) EditDesignBlock(e *editor.Editor, path string) error {
	if e.Interactive() && !d.typedSemi && d.lastTyped {
		return d.modifyBlockFile(path)
	}
	a := d.a
	n := len(a.tabs)
	if err := a.openDesignBlock(path); err != nil {
		return err
	}
	if len(a.tabs) == n || d.ed.Block != nil {
		return nil // the block was open already, or edited from a block
	}
	// Eagle loads the block into the window EDIT was typed in ("1 Board"
	// becomes "1 Design Block Board", the schematic a window of its own): the
	// block's editor of the drawing's kind takes the drawing's place, and the
	// drawing closes (asking to save changes first).
	added := a.tabs[n:]
	var same tab
	for _, t := range added {
		if bd, ok := t.(*drawingTab); ok && bd.ed.Kind == d.ed.Kind {
			same = t
		}
	}
	if same == nil {
		return nil
	}
	rest := slices.DeleteFunc(slices.Clone(a.tabs), func(t tab) bool { return t == same })
	if i := slices.Index(rest, tab(d)); i >= 0 {
		a.tabs = slices.Insert(rest, i, same)
	}
	if no, ok := a.winNo[d]; ok && !d.dirty() {
		// (A drawing with changes keeps its window until its save
		// question is answered; the block then has a number of its own.)
		r := inheritedWindow{no: no}
		if vp := a.viewports[d]; vp != nil {
			r.pos, r.size = vp.Pos(), vp.Size()
		}
		if a.inherit == nil {
			a.inherit = map[tab]inheritedWindow{}
		}
		a.inherit[same] = r
	}
	a.selectNext = same
	a.requestClose(d)
	return nil
}

// SaveDesignBlockAs is WRITE in a design block's editor
// (editor.DesignBlockSaver): Eagle's "Select a file name for the Design
// Block".
func (d *drawingTab) SaveDesignBlockAs(e *editor.Editor) {
	if !nativeDialogs {
		if err := e.SaveBlock(""); err != nil {
			d.errMsg = err.Error()
		}
		return
	}
	dir, name := "", "design-block.dbl"
	if dirs := e.DesignBlockDirs(); len(dirs) > 0 {
		dir = dirs[0]
	}
	if e.Block.Path != "" {
		dir, name = filepath.Dir(e.Block.Path), filepath.Base(e.Block.Path)
	}
	if p, ok := saveFileDialog("Select a file name for the Design Block", filterFor(".dbl", "Design blocks"), dir, name, ".dbl"); ok {
		if err := e.SaveBlock(p); err != nil {
			d.errMsg = err.Error()
		} else {
			d.status = "Design block saved as " + p
		}
	}
}

// openDesignBlock opens a design block's editors (or brings them to the
// front).
func (a *app) openDesignBlock(path string) error {
	abs, _ := filepath.Abs(path)
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok && d.ed.Block != nil && strings.EqualFold(d.ed.Block.Path, abs) {
			a.selectNext = d
			return nil
		}
	}
	e, err := editor.OpenDesignBlock(abs)
	if err != nil {
		return err
	}
	a.addBlockTabs(e)
	return nil
}

// newDesignBlock is the Control Panel's New > Design Block.
func (a *app) newDesignBlock() {
	e, err := editor.NewDesignBlock()
	if err != nil {
		a.status = err.Error()
		return
	}
	a.addBlockTabs(e)
}

func (a *app) addBlockTabs(e *editor.Editor) {
	a.addTab(newDrawingTab(a, e))
	if p := e.Pair; p != nil && a.tabOf(p) == nil {
		a.tabs = append(a.tabs, newDrawingTab(a, p))
	}
}
