package main

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/AllenDang/cimgui-go/imgui"
)

// View > Search in tree (Ctrl+F), as Eagle 9.6.1's: a bar under the tree and the preview,
// "Search", a button clearing the field, the field (a combo of the
// searches made), a stop button (on while searching) and "< Prev" and
// "> Next". A search goes from the selected row through the tree in its
// order, reading every branch (libraries' device sets, footprints and
// symbols too), and wraps around; the row found is selected and its
// branches opened. A row matches when each word of the search matches,
// ignoring case and with * and ? wildcards, its whole name, its name
// without the extension or a word of its description ("R" finds the
// device set R and "...Jack (R)"). "Searching ..." in the status bar
// while it runs, "No match for search!" when nothing matches. A folder's
// Search in folder searches only in it. The bar stays once opened.

// cpSearch is the search bar's state.
type cpSearch struct {
	text    string
	history []string
	scope   *cpItem // Search in folder (nil: the whole tree)
	status  string
	running bool
	cancel  chan struct{}
	done    chan cpFound
	focus   bool
}

// cpFound is a search's result: the row and the IDs of the rows above it.
type cpFound struct {
	item  *cpItem
	above []string
}

// cpOpenSearch shows the search bar with the keyboard in its field.
func (a *app) cpOpenSearch() {
	if a.cpFind == nil {
		a.cpFind = &cpSearch{}
	}
	a.cpFind.scope = nil
	a.cpFind.focus = true
}

// cpSearchIn is a folder's Search in folder.
func (a *app) cpSearchIn(it *cpItem) {
	a.cpOpenSearch()
	a.cpFind.scope = it
}

// cpStartSearch looks for the next (or the previous) match.
func (a *app) cpStartSearch(forward bool) {
	sr := a.cpFind
	words := strings.Fields(sr.text)
	if len(words) == 0 {
		return
	}
	sr.stop()
	if t := strings.TrimSpace(sr.text); t != "" {
		h := []string{t}
		for _, x := range sr.history {
			if x != t {
				h = append(h, x)
			}
		}
		sr.history = h
	}
	roots := a.cpRoots()
	if sr.scope != nil {
		roots = []*cpItem{sr.scope}
	}
	sel := a.cpSel
	sr.status, sr.running = "Searching ...", true
	sr.cancel, sr.done = make(chan struct{}), make(chan cpFound, 1)
	cancel, done := sr.cancel, sr.done
	go func() {
		done <- cpWalkSearch(roots, sel, words, forward, cancel)
	}()
}

func (sr *cpSearch) stop() {
	if sr.running {
		close(sr.cancel)
		sr.running = false
		sr.status = ""
	}
}

// cpWalkSearch walks the rows in the tree's order: forward, the first
// match after sel, else the first one before it; backward, the last one
// before sel, else the last one after it.
func cpWalkSearch(roots []*cpItem, sel string, words []string, forward bool, cancel chan struct{}) cpFound {
	var first, after, before, last *cpFound
	seen := false
	stopped := false
	var walk func(it *cpItem, above []string) bool
	walk = func(it *cpItem, above []string) bool {
		select {
		case <-cancel:
			stopped = true
			return false
		default:
		}
		if it.id == sel {
			seen = true
			if !forward && before != nil {
				return false
			}
		} else if cpMatches(it, words) {
			f := &cpFound{it, append([]string(nil), above...)}
			switch {
			case forward && seen:
				after = f
				return false
			case forward:
				if first == nil {
					first = f
				}
			case !seen:
				before = f
			default:
				last = f
			}
		}
		if it.kids == nil {
			return true
		}
		above = append(above, it.id)
		for _, k := range it.kids() {
			if !walk(k, above) {
				return false
			}
		}
		return true
	}
	for _, r := range roots {
		if !walk(r, nil) {
			break
		}
	}
	if stopped {
		return cpFound{}
	}
	pick := []*cpFound{before, last}
	if forward {
		pick = []*cpFound{after, first}
	}
	for _, f := range pick {
		if f != nil {
			return *f
		}
	}
	return cpFound{}
}

// cpMatches reports whether a row matches every word of a search.
func cpMatches(it *cpItem, words []string) bool {
	if it.kind == cpSection || it.kind == cpGroup || it.kind == cpNote {
		return false
	}
	names := []string{it.name}
	if it.kind == cpFile || it.kind == cpLibrary {
		names = append(names, strings.TrimSuffix(it.name, filepath.Ext(it.name)))
	}
	text := it.text
	if it.kind == cpFile || it.kind == cpLibrary {
		if cpDescribed(it.path) {
			text = cpFullDescription(it.path, true)
		}
	}
	descWords := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		ok := false
		for _, n := range names {
			ok = ok || wildcardMatch(w, n)
		}
		for _, d := range descWords {
			ok = ok || wildcardMatch(w, d)
		}
		if !ok {
			return false
		}
	}
	return true
}

// wildcardMatch matches a whole string against a pattern with * (any
// run) and ? (any one character), ignoring case.
func wildcardMatch(pattern, s string) bool {
	p, t := []rune(strings.ToLower(pattern)), []rune(strings.ToLower(s))
	pi, ti, star, mark := 0, 0, -1, 0
	for ti < len(t) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// cpSearchResult takes a finished search's result: the row selected, its
// branches opened and scrolled to.
func (a *app) cpSearchResult() {
	sr := a.cpFind
	if sr == nil || !sr.running {
		return
	}
	select {
	case f := <-sr.done:
		sr.running = false
		if f.item == nil {
			sr.status = "No match for search!"
			return
		}
		sr.status = ""
		if a.cpReveal == nil {
			a.cpReveal = map[string]bool{}
		}
		for _, id := range f.above {
			a.cpReveal[id] = true
		}
		a.cpSelect(f.item)
		a.cpScrollTo = f.item.id
	default:
	}
}

// cpSearchBar draws the search bar, the window's width, above the status
// bar: Eagle's places (from the window's left: "Search" at 17, the clear
// button 26 wide at 54, the field to 38 + 55 + 57 from the right, the
// stop button, < Prev, > Next).
func (a *app) cpSearchBar() {
	sr := a.cpFind
	a.cpSearchResult()
	x0 := imgui.CursorPosX()
	imgui.SetCursorPosX(x0 + px(9))
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Search")
	imgui.SameLineV(x0+px(46), 0)
	if clearButton("##cpsearch", imgui.Vec2{X: px(26), Y: px(24)}) {
		sr.text, sr.focus = "", true
	}
	imgui.SameLineV(0, 0)
	right := px(38 + 55 + 57)
	w := imgui.ContentRegionAvail().X - right
	if sr.focus {
		imgui.SetKeyboardFocusHere()
		sr.focus = false
	}
	// Eagle's editable combo (Qt): the field and its arrow in one frame,
	// the searches made dropping down under it, the field's width.
	at, fh := imgui.CursorScreenPos(), imgui.FrameHeight()
	imgui.PushStyleVarFloat(imgui.StyleVarFrameBorderSize, 0)
	imgui.SetNextItemWidth(w - px(20))
	enter := imgui.InputTextWithHint("##cpsearchtext", "", &sr.text, imgui.InputTextFlagsEnterReturnsTrue, nil)
	imgui.PopStyleVar()
	noteField("field:Search", sr.text)
	imgui.SameLineV(0, 0)
	dl := imgui.WindowDrawList()
	arrowAt := imgui.CursorScreenPos()
	if imgui.InvisibleButton("##cpsearchhist", imgui.Vec2{X: at.X + w - arrowAt.X, Y: fh}) {
		imgui.OpenPopupStr("##cpsearchhistory")
	}
	noteButton("combo:##Search", imgui.ItemRectMin(), imgui.ItemRectMax())
	dl.AddRectFilled(arrowAt, imgui.Vec2{X: at.X + w, Y: at.Y + fh}, col(imgui.CurrentStyle().Colors()[imgui.ColFrameBg]))
	border := imgui.CurrentStyle().Colors()[imgui.ColBorder]
	if imgui.IsItemHovered() || imgui.IsPopupOpenStr("##cpsearchhistory") {
		border = qtBlue
	}
	dl.AddRect(at, imgui.Vec2{X: at.X + w, Y: at.Y + fh}, col(border))
	comboArrow(dl, at, w, fh)
	imgui.SetNextWindowPos(imgui.Vec2{X: at.X, Y: at.Y + fh})
	imgui.SetNextWindowSizeConstraints(imgui.Vec2{X: w, Y: 0}, imgui.Vec2{X: 1e4, Y: 1e4})
	if beginPopup("##cpsearchhistory") {
		for i, h := range sr.history {
			if selectableV(h+"##h"+string(rune('a'+i%26)), h == sr.text, 0, imgui.Vec2{}) {
				sr.text = h
				imgui.CloseCurrentPopup()
			}
		}
		imgui.EndPopup()
	}
	imgui.SameLineV(0, 0)
	imgui.BeginDisabledV(!sr.running)
	if imgui.InvisibleButton("##cpsearchstop", imgui.Vec2{X: px(38), Y: px(26)}) {
		sr.stop()
	}
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	noteButton("dlg:Stop search", mn, mx)
	c := imgui.Vec2{X: (mn.X + mx.X) / 2, Y: (mn.Y + mx.Y) / 2}
	disc := rgb(220, 30, 40)
	if !sr.running {
		disc = rgb(200, 200, 200)
	}
	dl.AddCircleFilledV(c, px(8), col(disc), 20)
	dl.AddRectFilled(imgui.Vec2{X: c.X - px(4.5), Y: c.Y - px(1.5)}, imgui.Vec2{X: c.X + px(4.5), Y: c.Y + px(1.5)}, col(rgb(255, 255, 255)))
	imgui.EndDisabled()
	imgui.SameLineV(0, 0)
	if dialogButton("< Prev", imgui.Vec2{X: px(55), Y: px(26)}) {
		a.cpStartSearch(false)
	}
	imgui.SameLineV(0, 0)
	if dialogButton("> Next", imgui.Vec2{X: px(57), Y: px(26)}) || enter {
		a.cpStartSearch(true)
		if enter {
			sr.focus = true
		}
	}
}
