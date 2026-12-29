package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
)

// The Control Panel's tree, as Eagle 9.6.1's: four columns, Name, a mark
// (a library in use or the open project green, others gray), Description
// and Last Modified; the branches start closed; a folder shows its name
// and its DESCRIPTION file's first line; a library opens into its device
// sets, Footprints and Symbols; the status bar shows the selected entry's
// path (a file's with its date and size, a library item's as
// NAME@library). The tree is a model of rows read when shown (cpItem),
// which the drawing, View > Sort and Search in tree all walk.

// cpKind is what a row of the tree is.
type cpKind int

const (
	cpSection cpKind = iota // Libraries, Design Blocks, ...
	cpDir                   // a folder
	cpProject               // a folder of a projects directory
	cpFile                  // a file
	cpLibrary               // a library file
	cpGroup                 // a library's Footprints or Symbols
	cpLibItem               // a device set, package or symbol
	cpNote                  // a row of text (an empty project's)
)

// cpItem is a row of the tree.
type cpItem struct {
	id      string // the row's unique ID
	name    string
	kind    cpKind
	section string // the section the row is in ("Libraries", "Projects", ...)
	path    string // the file or folder (a library item's: its library)
	desc    string // the Description column (files: read in the background)
	text    string // a library item's whole description, for search
	used    int    // the mark: 0 none, 1 green, 2 gray
	mod     time.Time
	size    int64
	kids    func() []*cpItem // nil: a leaf
	depth   int              // 1: a directory of the section's list
}

// opens reports the kinds a double click opens.
func (it *cpItem) opens() bool { return it.kind == cpFile || it.kind == cpLibrary }

// cpExtended and cpByType are the tree's View menu state, kept in the settings as Eagle's
// eaglerc keeps it (ControlPanel.View.Extended, ControlPanel.View.Sort).
func cpExtended() bool { return editor.SharedSettings.PrefInt("ControlPanel.View.Extended", 1) != 0 }
func cpByType() bool   { return editor.SharedSettings.PrefInt("ControlPanel.View.Sort", 0) == 1 }

// setCpExtended switches View > Extended mode. Eagle builds the tree
// again, every branch closed; what it shows does not change (project
// folders show all their files either way).
func (a *app) setCpExtended(on bool) {
	editor.SharedSettings.SetPref("ControlPanel.View.Extended", fmt.Sprint(b2i(on)))
	a.cpGen++
	a.cpSel, a.cpSelItem = "", nil
	a.refreshControl()
}

// setCpSort is View > Sort > by name (0) or by type (1); the open
// branches stay open.
func (a *app) setCpSort(byType bool) {
	editor.SharedSettings.SetPref("ControlPanel.View.Sort", fmt.Sprint(b2i(byType)))
	a.refreshControl()
}

// cpSortEntries orders a folder's entries: folders first, then by name
// (numbers as numbers, ignoring case) or by type (the extension, then the
// name).
func cpSortEntries(ents []os.DirEntry, byType bool) {
	sort.SliceStable(ents, func(i, j int) bool {
		a, b := ents[i], ents[j]
		if a.IsDir() != b.IsDir() {
			return a.IsDir()
		}
		if byType && !a.IsDir() {
			ea, eb := strings.ToLower(filepath.Ext(a.Name())), strings.ToLower(filepath.Ext(b.Name()))
			if ea != eb {
				return ea < eb
			}
		}
		return editor.NaturalLess(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
}

// cpRoots are the tree's sections, from the settings as they are now.
func (a *app) cpRoots() []*cpItem {
	s := editor.SharedSettings
	byType := cpByType()
	files, used := a.libraryFiles()
	project := a.project
	section := func(title string, kids func() []*cpItem) *cpItem {
		return &cpItem{id: title, name: title, kind: cpSection, section: title, kids: kids}
	}
	dirs := func(title string, list []string, kids func(dir string) func() []*cpItem) func() []*cpItem {
		list = append([]string(nil), list...)
		return func() []*cpItem {
			var out []*cpItem
			for _, dir := range list {
				it := cpDirItem(title, dir, cpDirName(dir))
				it.kids, it.depth = kids(dir), 1
				out = append(out, it)
			}
			return out
		}
	}
	libs := func(dir string) func() []*cpItem {
		return func() []*cpItem {
			var out []*cpItem
			prefix := strings.ToLower(dir) + string(filepath.Separator)
			for _, f := range files {
				if !strings.HasPrefix(strings.ToLower(f), prefix) {
					continue
				}
				it := cpFileItem("Libraries", f)
				it.kind, it.used = cpLibrary, 2
				if used[strings.ToLower(f)] {
					it.used = 1
				}
				f := f
				it.kids = func() []*cpItem { return cpLibContents(f) }
				out = append(out, it)
			}
			return out
		}
	}
	tree := func(title string, exts ...string) func(dir string) func() []*cpItem {
		return func(dir string) func() []*cpItem { return cpFolder(title, dir, exts, byType) }
	}
	projects := func(dir string) func() []*cpItem { return cpProjects(dir, project, byType) }
	libDirs := dirs("Libraries", s.LibraryPath, libs)
	return []*cpItem{
		section("Libraries", func() []*cpItem {
			out := libDirs()
			for _, it := range out {
				if isManagedDir(it.path) {
					it.name = "Managed Libraries"
				}
			}
			return out
		}),
		section("Design Blocks", dirs("Design Blocks", s.DblPath, tree("Design Blocks", ".dbl"))),
		section("Design Rules", dirs("Design Rules", s.DruPath, tree("Design Rules", ".dru"))),
		section("User Language Programs", dirs("User Language Programs", s.UlpPath, tree("User Language Programs", ".ulp"))),
		section("Scripts", dirs("Scripts", s.ScriptPath, tree("Scripts", ".scr"))),
		section("CAM Jobs", dirs("CAM Jobs", s.CamPath, tree("CAM Jobs", ".cam"))),
		section("Projects", dirs("Projects", s.ProjectPath, projects)),
	}
}

// cpDirName is a folder's name in the tree.
func cpDirName(dir string) string {
	name := filepath.Base(strings.TrimRight(dir, `\/`))
	if name == "." || name == "" {
		name = dir
	}
	return name
}

// cpDirItem is a folder's row: its description is its DESCRIPTION file's
// first line, as Eagle's ("User ULP Files").
func cpDirItem(section, dir, name string) *cpItem {
	it := &cpItem{id: section + "|" + dir, name: name, kind: cpDir, section: section, path: dir}
	if b, err := os.ReadFile(filepath.Join(dir, "DESCRIPTION")); err == nil {
		it.desc = descLine(stripTags(string(b)))
		it.text = stripTags(string(b))
	}
	return it
}

// cpFileItem is a file's row.
func cpFileItem(section, p string) *cpItem {
	it := &cpItem{id: section + "|" + p, name: filepath.Base(p), kind: cpFile, section: section, path: p}
	if st, err := os.Stat(p); err == nil {
		it.mod, it.size = st.ModTime(), st.Size()
	}
	return it
}

// cpFolder lists a folder: its folders and the files of the given types
// (all files without types).
func cpFolder(section, dir string, exts []string, byType bool) func() []*cpItem {
	return func() []*cpItem {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		cpSortEntries(ents, byType)
		var out []*cpItem
		for _, en := range ents {
			p := filepath.Join(dir, en.Name())
			if strings.HasPrefix(en.Name(), ".") {
				continue
			}
			if en.IsDir() {
				it := cpDirItem(section, p, en.Name())
				it.kids = cpFolder(section, p, exts, byType)
				out = append(out, it)
				continue
			}
			ext := strings.ToLower(filepath.Ext(en.Name()))
			if exts == nil {
				// A project's files: all but the project file (Eagle's
				// eagle.epf, Beagle's beagle.project) and DESCRIPTION.
				if strings.EqualFold(en.Name(), "eagle.epf") || strings.EqualFold(en.Name(), "beagle.project") || en.Name() == "DESCRIPTION" {
					continue
				}
			} else if !containsStr(exts, ext) {
				continue
			}
			it := cpFileItem(section, p)
			if ext == ".lbr" {
				// A library outside the library path: not in use (gray).
				it.kind, it.used = cpLibrary, 2
				if editor.SharedSettings.IsUsed(p) {
					it.used = 1
				}
				it.kids = func() []*cpItem { return cpLibContents(p) }
			}
			out = append(out, it)
		}
		return out
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// cpProjects lists a projects directory: each folder a project (the open
// one marked green, the others gray) with all its files, then the
// drawings directly in it.
func cpProjects(dir, open string, byType bool) func() []*cpItem {
	return func() []*cpItem {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		cpSortEntries(ents, byType)
		var out []*cpItem
		for _, en := range ents {
			if !en.IsDir() || strings.HasPrefix(en.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, en.Name())
			it := cpDirItem("Projects", p, en.Name())
			it.kind, it.used = cpProject, 2
			if strings.EqualFold(p, open) {
				it.used = 1
			}
			kids := cpFolder("Projects", p, nil, byType)
			it.kids = func() []*cpItem {
				if k := kids(); len(k) > 0 {
					return k
				}
				return []*cpItem{cpEmptyProject(p)}
			}
			out = append(out, it)
		}
		for _, en := range ents {
			ext := strings.ToLower(filepath.Ext(en.Name()))
			if !en.IsDir() && (ext == ".sch" || ext == ".brd" || ext == ".lbr") {
				out = append(out, cpFileItem("Projects", filepath.Join(dir, en.Name())))
			}
		}
		return out
	}
}

// cpLibContents are a library's rows: its device sets, then Footprints
// (its packages) and Symbols, each sorted with numbers as numbers. A
// library is read once while its file stays the same.
func cpLibContents(p string) []*cpItem {
	st, err := os.Stat(p)
	if err != nil {
		return nil
	}
	cpLibMu.Lock()
	c, ok := cpLibCache[p]
	cpLibMu.Unlock()
	if ok && c.mod.Equal(st.ModTime()) {
		return c.items
	}
	var items []*cpItem
	if f, err := eagle.ReadFile(p); err == nil && f.Drawing != nil && f.Drawing.Library != nil {
		lib := f.Drawing.Library
		item := func(kind, name string, d *eagle.Description) *cpItem {
			it := &cpItem{id: "lbr|" + p + "|" + kind + "|" + name, name: name, kind: cpLibItem, section: "Libraries", path: p}
			if d != nil {
				it.text = stripTags(d.Text)
				it.desc = descLine(it.text)
			}
			return it
		}
		var sets, pkgs, syms []*cpItem
		if lib.Devicesets != nil {
			for _, ds := range lib.Devicesets.Devicesets {
				sets = append(sets, item("dev", ds.Name, ds.Description))
			}
		}
		if lib.Packages != nil {
			for _, pk := range lib.Packages.Packages {
				pkgs = append(pkgs, item("pac", pk.Name, pk.Description))
			}
		}
		if lib.Symbols != nil {
			for _, sy := range lib.Symbols.Symbols {
				syms = append(syms, item("sym", sy.Name, sy.Description))
			}
		}
		for _, l := range [][]*cpItem{sets, pkgs, syms} {
			sort.SliceStable(l, func(i, j int) bool { return editor.NaturalLess(l[i].name, l[j].name) })
		}
		group := func(name string, l []*cpItem) *cpItem {
			return &cpItem{id: "lbr|" + p + "|" + name, name: name, kind: cpGroup, section: "Libraries", path: p,
				kids: func() []*cpItem { return l }}
		}
		items = append(sets, group("Footprints", pkgs), group("Symbols", syms))
	}
	cpLibMu.Lock()
	cpLibCache[p] = cpLibEntry{st.ModTime(), items}
	cpLibMu.Unlock()
	return items
}

type cpLibEntry struct {
	mod   time.Time
	items []*cpItem
}

var (
	cpLibMu    sync.Mutex
	cpLibCache = map[string]cpLibEntry{}
)

// cpKidsOf returns a row's rows for drawing, read again every few seconds
// (a folder's files change outside Beagle).
func (a *app) cpKidsOf(it *cpItem) []*cpItem {
	if c, ok := a.cpCache[it.id]; ok && time.Since(c.at) < 3*time.Second {
		return c.items
	}
	items := it.kids()
	if a.cpCache == nil {
		a.cpCache = map[string]cpCached{}
	}
	a.cpCache[it.id] = cpCached{items, time.Now()}
	return items
}

type cpCached struct {
	items []*cpItem
	at    time.Time
}

// cpDraw draws the tree.
func (a *app) cpDraw() {
	flags := imgui.TableFlagsRowBg | imgui.TableFlagsBordersInnerV | imgui.TableFlagsResizable | imgui.TableFlagsScrollY |
		imgui.TableFlagsScrollX
	imgui.PushIDInt(int32(a.cpGen))
	defer imgui.PopID()
	// Eagle's rows: 16 pixels for the sections, 18 for the others (their
	// icons), 20 pixels of indent a level.
	imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
	imgui.PushStyleVarFloat(imgui.StyleVarIndentSpacing, px(20))
	defer imgui.PopStyleVarV(2)
	if !imgui.BeginTableV("##cptree", 4, flags, imgui.Vec2{}, 0) {
		return
	}
	imgui.TableSetupScrollFreeze(0, 1)
	// Eagle's widths (eaglerc ControlPanel.Header1 "0:161 1:37 2:100 3:100").
	imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(161), 0)
	imgui.TableSetupColumnV("##used", imgui.TableColumnFlagsWidthFixed, px(37), 0)
	imgui.TableSetupColumnV("Description", imgui.TableColumnFlagsWidthFixed, px(100), 0)
	imgui.TableSetupColumnV("Last Modified", imgui.TableColumnFlagsWidthFixed, px(100), 0)
	qtHeadersRow()
	for _, it := range a.cpRoots() {
		a.cpRow(it)
	}
	imgui.EndTable()
}

// cpRow draws a row and, when open, its rows.
func (a *app) cpRow(it *cpItem) {
	h := px(18)
	if it.kind == cpSection || it.kind == cpGroup {
		h = px(16)
	}
	imgui.TableNextRowV(0, h)
	imgui.TableNextColumn()
	imgui.SetCursorPosY(imgui.CursorPosY() + (h-imgui.TextLineHeight())/2)
	leaf := it.kids == nil
	flags := imgui.TreeNodeFlagsSpanAllColumns | imgui.TreeNodeFlagsOpenOnArrow
	switch {
	case leaf:
		flags |= imgui.TreeNodeFlagsLeaf | imgui.TreeNodeFlagsNoTreePushOnOpen
	case !it.opens():
		flags |= imgui.TreeNodeFlagsOpenOnDoubleClick
	}
	if a.cpSel == it.id {
		flags |= imgui.TreeNodeFlagsSelected
	}
	if a.cpReveal[it.id] {
		imgui.SetNextItemOpen(true)
		delete(a.cpReveal, it.id)
	}
	open := imgui.TreeNodeExStrV("##"+it.id, flags)
	noteShown("item:"+it.name, imgui.ItemRectMin(), imgui.ItemRectMax(), open && !leaf)
	if imgui.IsItemClicked() && !imgui.IsItemToggledOpen() {
		a.cpSelect(it)
		if it.opens() && imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
			a.cpOpen(it)
		}
	}
	if a.cpScrollTo == it.id {
		imgui.SetScrollHereYV(0.5)
		a.cpScrollTo = ""
	}
	if beginPopupContextItem() {
		a.cpSelect(it)
		a.cpMenu(it)
		imgui.EndPopup()
	}
	// The icon, then the name.
	imgui.SameLineV(0, 0)
	at := imgui.CursorScreenPos()
	if drawCpIcon(imgui.WindowDrawList(), it, open, imgui.Vec2{X: at.X, Y: at.Y + (imgui.TextLineHeight()-px(cpIconW))/2}) {
		imgui.Dummy(imgui.Vec2{X: px(cpIconW + cpIconGap), Y: imgui.TextLineHeight()})
		imgui.SameLineV(0, 0)
	}
	a.cpName(it)
	imgui.TableNextColumn()
	imgui.SetCursorPosY(imgui.CursorPosY() + (h-imgui.TextLineHeight())/2)
	if it.used != 0 {
		c := rgb(150, 150, 150)
		if it.used == 1 {
			c = rgb(34, 177, 76)
		}
		p := imgui.CursorScreenPos()
		dl := imgui.WindowDrawList()
		dl.AddCircleFilledV(imgui.Vec2{X: p.X + px(11), Y: p.Y + imgui.TextLineHeight()/2}, px(4), col(c), 12)
	}
	imgui.TableNextColumn()
	imgui.SetCursorPosY(imgui.CursorPosY() + (h-imgui.TextLineHeight())/2)
	desc := it.desc
	if (it.kind == cpFile || it.kind == cpLibrary) && cpDescribed(it.path) {
		desc = a.cpDescription(it.path)
	}
	imgui.TextUnformatted(desc)
	imgui.TableNextColumn()
	imgui.SetCursorPosY(imgui.CursorPosY() + (h-imgui.TextLineHeight())/2)
	if !it.mod.IsZero() {
		imgui.TextUnformatted(it.mod.Format("1/2/2006 3:04 PM"))
	}
	if open && !leaf {
		for _, k := range a.cpKidsOf(it) {
			a.cpRow(k)
		}
		imgui.TreePop()
	}
}

// cpDescribed reports the files whose description the tree shows: those
// with one of their own (Eagle's text files have none).
func cpDescribed(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".sch", ".brd", ".lbr", ".ulp", ".cam", ".dbl", ".scr", ".dru":
		return true
	}
	return false
}

// cpSelect makes a row the selected one (the Preview and the status bar
// show it).
func (a *app) cpSelect(it *cpItem) {
	a.cpSel, a.cpSelItem = it.id, it
	a.selected = ""
	if it.kind == cpFile || it.kind == cpLibrary {
		a.selected = it.path
	}
}

// cpOpen opens a file of the tree.
func (a *app) cpOpen(it *cpItem) {
	switch strings.ToLower(filepath.Ext(it.path)) {
	case ".sch", ".brd", ".lbr", ".scr", ".ulp", ".txt", ".dru", ".cam", ".dbl":
		if strings.EqualFold(filepath.Ext(it.path), ".dbl") {
			if err := a.openDesignBlock(it.path); err != nil {
				a.status = err.Error()
			}
			return
		}
		a.open(it.path)
	default:
		// Other files open in the system's program for them, as Eagle's.
		openExternal(it.path)
	}
}

// showInExplorer shows a file in the system's file browser (Windows:
// selected in its folder).
func showInExplorer(p string) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("explorer", "/select,"+p).Start()
		return
	}
	openExternal(filepath.Dir(p))
}

// cpUseAll is Use all / Use none: every library under the row in use, or
// none of them.
func (a *app) cpUseAll(it *cpItem, use bool) {
	s := editor.SharedSettings
	var walk func(it *cpItem)
	walk = func(it *cpItem) {
		if it.kind == cpLibrary {
			s.SetUsed(it.path, use)
			return
		}
		if it.kids != nil && it.kind != cpGroup {
			for _, k := range it.kids() {
				walk(k)
			}
		}
	}
	walk(it)
	a.refreshControl()
}

// cpStatus draws the status bar: the selected row's path; a file's with
// "Last Modified:" and "Size:" (in kB) beside it; a library item's as
// NAME@library. A search's state takes its place while there is one.
func (a *app) cpStatus() {
	text := func(s string) {
		imgui.TextUnformatted(s)
		noteField("field:Control Panel status", s)
	}
	if sr := a.cpFind; sr != nil && sr.status != "" {
		text(sr.status)
		return
	}
	it := a.cpSelItem
	if it == nil {
		text("")
		return
	}
	switch it.kind {
	case cpLibItem:
		text(it.name + "@" + it.path)
	case cpGroup, cpSection:
		text("")
	default:
		x := imgui.CursorPosX()
		text(it.path)
		if !it.mod.IsZero() {
			imgui.SameLineV(x+px(497), 0)
			imgui.TextUnformatted("Last Modified: " + it.mod.Format("1/2/2006 3:04 PM"))
			imgui.SameLineV(x+px(732), 0)
			imgui.TextUnformatted(fmt.Sprintf("Size: %.1f kB", float64(it.size)/1024))
		}
	}
}

// cpDescription is the Description column of a file: the first line of
// its description. Reading one means parsing the file, so they are read
// in the background, one after another: empty until then.
func (a *app) cpDescription(p string) string { return descLine(cpFullDescription(p, false)) }

// cpFullDescription is a file's whole description; wait reads it now
// (the search, off the GUI's goroutine), otherwise it is queued.
func cpFullDescription(p string, wait bool) string {
	cpDescMu.Lock()
	if d, ok := cpDesc[p]; ok {
		cpDescMu.Unlock()
		return d
	}
	if wait {
		cpDescMu.Unlock()
		d := describeFileUncached(p)
		cpDescMu.Lock()
		cpDesc[p] = d
		cpDescMu.Unlock()
		return d
	}
	defer cpDescMu.Unlock()
	if !cpDescQueued[p] {
		cpDescQueued[p] = true
		cpDescQueue = append(cpDescQueue, p)
		if len(cpDescQueue) == 1 {
			go cpDescribe()
		}
	}
	return ""
}

var (
	cpDescMu     sync.Mutex
	cpDesc       = map[string]string{}
	cpDescQueued = map[string]bool{}
	cpDescQueue  []string
)

// cpDescribe works through the queue of descriptions to read.
func cpDescribe() {
	for {
		cpDescMu.Lock()
		if len(cpDescQueue) == 0 {
			cpDescMu.Unlock()
			return
		}
		p := cpDescQueue[0]
		cpDescMu.Unlock()
		d := describeFileUncached(p)
		cpDescMu.Lock()
		cpDesc[p] = d
		cpDescQueue = cpDescQueue[1:]
		cpDescMu.Unlock()
	}
}

func descLine(d string) string {
	d = strings.TrimSpace(d)
	if i := strings.IndexByte(d, '\n'); i >= 0 {
		d = d[:i]
	}
	if d == "(no description)" {
		return ""
	}
	return d
}
