package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/geom"
)

// question is a pending confirmation asked by a command (Asker). The
// command was cancelled; once the user answers, the same input is
// replayed with SET CONFIRM set to the answer.
type question struct {
	editor.Question
	replay func() error
	// later, for a question asked after its input (editor.LaterAsker):
	// the answer's operation, given the choice (-1 for Cancel).
	later func(choice int) error
}

// input runs one user input (typed command or mouse click) and remembers
// it, so that it can be replayed after a confirmation question.
func (d *drawingTab) input(f func() error) {
	if d.ulp != nil {
		// The program reads the drawing: nothing changes it meanwhile.
		d.status = d.ulp.name + " is running (Stop ends it)"
		return
	}
	d.lastInput = f
	if err := f(); err != nil && !editor.IsPaused(err) {
		d.errMsg = err.Error()
		d.status = err.Error()
	}
	if d.asked != nil && d.asked.later == nil {
		d.asked.replay = f
	}
}

// AskLater asks once the input is over (editor.LaterAsker).
func (d *drawingTab) AskLater(q editor.Question, done func(int) error) {
	d.asked = &question{Question: q, later: done}
}

// Ask is called by commands that need a decision (editor.Asker). The GUI
// cannot block inside a command, so it cancels and asks afterwards.
func (d *drawingTab) Ask(q editor.Question) int {
	if d.answer > 0 {
		n := d.answer - 1
		d.answer = 0
		return n
	}
	d.asked = &question{Question: q}
	return -1
}

// ViewRect returns the visible area (editor.Viewer).
func (d *drawingTab) ViewRect() geom.Rect {
	c := d.canvas
	a := c.ScreenToWorld(0, float64(d.canvasH))
	b := c.ScreenToWorld(float64(d.canvasW), 0)
	if a.X > b.X { // flipped
		a.X, b.X = b.X, a.X
	}
	return geom.Rect{Min: a, Max: b}
}

// canvasPopups shows the object context menu (right button without a
// command) and confirmation questions.
func (d *drawingTab) canvasPopups() {
	e := d.ed
	if d.contextReopen {
		// Next closed the menu: open it again for the next object.
		d.contextReopen = false
		imgui.OpenPopupStr("context")
	}
	d.contextShown = false
	if beginPopup("context") {
		d.contextShown = true
		if d.contextGroup {
			// The active command for the group, as Ctrl+Right does.
			name := strings.ToUpper(e.ActiveName()[:1]) + strings.ToLower(e.ActiveName()[1:])
			if menuItem(name + ": Group") {
				at := d.contextRaw
				d.input(func() error { return e.MouseClick(at, true, false, true, false) })
			}
			if d.context != nil {
				imgui.Separator()
			}
		}
		if h := d.context; h != nil {
			at := fmt.Sprintf("(%gmm %gmm)", d.contextAt.X, d.contextAt.Y)
			item := func(label, cmd string) {
				if menuItem(label) {
					d.contextExec(";" + cmd + " " + at + ";")
				}
			}
			if n := len(d.contextCands); n > 1 && menuItemV("Next", "Alt+X", false, true) {
				// The next object's menu, as Eagle's.
				d.contextIdx = (d.contextIdx + 1) % n
				next := d.contextCands[d.contextIdx]
				d.context = &next
				d.contextReopen = true
			}
			if es := contextEntries(e, *h); es != nil {
				// Eagle's menu for this kind of object.
				d.drawContextEntries(es, at)
			} else {
				item("Properties", "INFO")
				item("Show", "SHOW")
				item("Move", "MOVE")
				item("Copy", "COPY")
				item("Rotate", "ROTATE")
				item("Mirror", "MIRROR")
				item("Delete", "DELETE")
				item("Name", "NAME")
				item("Value", "VALUE")
			}
			// Beagle's breakout helpers for gates (Eagle's Breakout Pins
			// and Breakout Bus are in the menu above).
			if gate, _ := e.ContextBreakout(*h); gate != "" {
				imgui.Separator()
				if beginMenu("Pin Breakout") {
					for i, s := range []string{"Unique (part_gate_pin)", "Pin names", "Default (N$n)", "No names"} {
						if menuItem(s) {
							d.exec(fmt.Sprintf(";PINBREAKOUT '%s' %d;", gate, i+1))
						}
					}
					imgui.EndMenu()
				}
				if menuItem("Pin to Bus (grouped busses)") {
					d.exec(fmt.Sprintf(";PINTOBUS '%s';", gate))
				}

			}
			// Entries added with SET CONTEXT for this object type.
			if extra := editor.SharedSettings.Context[contextType(h)]; len(extra) > 0 {
				imgui.Separator()
				for text, cmd := range extra {
					if menuItem(text) {
						d.ed.Cancel()
						d.ed.GroupObject(*h)
						d.exec(cmd + ";")
					}
				}
			}
		}
		imgui.EndPopup()
	}
	// Eagle's Warning box: its icon, the question, and the options (then
	// Cancel, for some) at the right; Enter picks the default.
	if d.asked != nil && (d.asked.replay != nil || d.asked.later != nil) && !imgui.IsPopupOpenStr(questionTitle) {
		imgui.OpenPopupStr(questionTitle)
	}
	if beginModal(questionTitle, nil, imgui.WindowFlagsAlwaysAutoResize) {
		q := d.asked
		if q == nil {
			imgui.CloseCurrentPopup()
		} else {
			labels := q.Options
			if q.Cancel {
				labels = append(labels[:len(labels):len(labels)], "Cancel")
			}
			choice := messageBox(iconWarning, q.Text, labels, q.Enter)
			if choice < 0 && escPressed() {
				// Esc: Cancel, or the last option.
				choice = len(labels) - 1
			}
			if choice >= 0 && q.later != nil {
				d.asked = nil
				if choice >= len(q.Options) {
					choice = -1 // Cancel
				}
				d.input(func() error { return q.later(choice) })
				imgui.CloseCurrentPopup()
			} else if choice >= 0 {
				d.asked = nil
				if choice < len(q.Options) {
					d.answer = choice + 1
					d.input(q.replay)
					d.answer = 0
				}
				imgui.CloseCurrentPopup()
			}
		}
		imgui.EndPopup()
	}
}

// questionTitle is the confirmation box's title (Eagle's: "Warning").
const questionTitle = "Warning###question"

type msgIcon int

const (
	iconWarning msgIcon = iota
	iconError
	iconInfo
)

// messageBox draws the inside of a message box as Eagle lays it out: the
// icon (Beagle's own drawing) left of the text, the buttons at the bottom right.
// It returns the button clicked, or the default on Enter; -1 for none.
func messageBox(icon msgIcon, text string, buttons []string, def int) int {
	const size = 32
	p := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	switch icon {
	case iconWarning:
		// A yellow triangle with an exclamation mark.
		dl.AddTriangleFilled(imgui.Vec2{X: p.X + size/2, Y: p.Y + 1}, imgui.Vec2{X: p.X + size - 1, Y: p.Y + size - 3},
			imgui.Vec2{X: p.X + 1, Y: p.Y + size - 3}, imgui.ColorU32Vec4(imgui.Vec4{X: 0.98, Y: 0.78, Z: 0.15, W: 1}))
		dark := imgui.ColorU32Vec4(imgui.Vec4{X: 0.15, Y: 0.15, Z: 0.15, W: 1})
		dl.AddRectFilled(imgui.Vec2{X: p.X + size/2 - 1.5, Y: p.Y + 10}, imgui.Vec2{X: p.X + size/2 + 1.5, Y: p.Y + 21}, dark)
		dl.AddRectFilled(imgui.Vec2{X: p.X + size/2 - 1.5, Y: p.Y + 23}, imgui.Vec2{X: p.X + size/2 + 1.5, Y: p.Y + 26}, dark)
	case iconError:
		// A red disc with a white cross.
		c := imgui.Vec2{X: p.X + size/2, Y: p.Y + size/2}
		dl.AddCircleFilled(c, size/2-1, imgui.ColorU32Vec4(imgui.Vec4{X: 0.85, Y: 0.2, Z: 0.18, W: 1}))
		white := imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		const r = 6
		dl.AddLineArgs(imgui.Vec2{X: c.X - r, Y: c.Y - r}, imgui.Vec2{X: c.X + r, Y: c.Y + r}, white, 3)
		dl.AddLineArgs(imgui.Vec2{X: c.X + r, Y: c.Y - r}, imgui.Vec2{X: c.X - r, Y: c.Y + r}, white, 3)
	case iconInfo:
		// A blue disc with a white "i".
		c := imgui.Vec2{X: p.X + size/2, Y: p.Y + size/2}
		dl.AddCircleFilled(c, size/2-1, imgui.ColorU32Vec4(imgui.Vec4{X: 0.0, Y: 0.4, Z: 0.8, W: 1}))
		white := imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		dl.AddCircleFilled(imgui.Vec2{X: c.X, Y: c.Y - 7}, 2, white)
		dl.AddRectFilled(imgui.Vec2{X: c.X - 1.5, Y: c.Y - 3}, imgui.Vec2{X: c.X + 1.5, Y: c.Y + 9}, white)
	}
	imgui.Dummy(imgui.Vec2{X: size, Y: size})
	imgui.SameLineV(0, 19)
	// Long lines wrap, as Eagle's do (at about 430 pixels).
	messageText(text, 430)
	// Eagle's buttons: 6 below the icon or 12 below the text, whichever
	// is lower, then 9 more.
	textBottom := imgui.ItemRectMax().Y
	imgui.SetCursorScreenPos(imgui.Vec2{X: imgui.CursorScreenPos().X, Y: max(p.Y+size+6, textBottom+12) + 9})
	bw := px(78)
	sp := imgui.CurrentStyle().ItemSpacing().X
	all := float32(len(buttons))*bw + float32(len(buttons)-1)*sp
	textEnd := imgui.ItemRectMax().X - imgui.WindowPos().X
	imgui.SetCursorPosX(max(imgui.CursorPosX(), textEnd-all))
	choice := -1
	for i, b := range buttons {
		if i > 0 {
			imgui.SameLine()
		}
		if i == def {
			// The Enter button stands out.
			imgui.PushStyleColorVec4(imgui.ColButton, imgui.Vec4{X: 0.80, Y: 0.89, Z: 0.97, W: 1})
			imgui.PushStyleColorVec4(imgui.ColBorder, imgui.Vec4{X: 0.0, Y: 0.47, Z: 0.84, W: 1})
		}
		if dialogButton(b, imgui.Vec2{X: bw, Y: 0}) {
			choice = i
		}
		if i == def {
			imgui.PopStyleColorV(2)
		}
	}
	if choice < 0 && enterPressed() && def >= 0 && def < len(buttons) {
		choice = def
	}
	return choice
}

// contextType names an object type as SET CONTEXT does.
func contextType(h *editor.Hit) string {
	t := fmt.Sprintf("%T", h.Obj)
	return strings.ToUpper(strings.TrimPrefix(t, "*eagle."))
}

// userMenu shows the text menu defined with MENU, as a column of buttons.
func (d *drawingTab) userMenu(height float32) {
	items := d.ed.Menu()
	if len(items) == 0 {
		return
	}
	imgui.SameLineV(0, 0)
	imgui.BeginChildStrV("usermenu", imgui.Vec2{X: px(130), Y: height}, imgui.ChildFlagsBorders, 0)
	d.menuItems(items, false)
	imgui.EndChild()
}

func (d *drawingTab) menuItems(items []editor.MenuItem, popup bool) {
	for i, it := range items {
		id := "##m" + strconv.Itoa(i)
		switch {
		case it.Sep:
			imgui.Separator()
		case len(it.Sub) > 0:
			if popup {
				if beginMenu(it.Text + id) {
					d.menuItems(it.Sub, true)
					imgui.EndMenu()
				}
				continue
			}
			if dialogButton(it.Text+" >"+id, imgui.Vec2{X: -1}) {
				imgui.OpenPopupStr("sub" + id)
			}
			if beginPopup("sub" + id) {
				d.menuItems(it.Sub, true)
				imgui.EndPopup()
			}
		default:
			pressed := false
			if popup {
				pressed = menuItem(it.Text + id)
			} else {
				pressed = dialogButton(it.Text+id, imgui.Vec2{X: -1})
			}
			if it.Icon != "" && imgui.IsItemHovered() {
				tooltip(it.Text)
			}
			if pressed {
				cmd := it.MenuCommand()
				if strings.HasSuffix(strings.TrimSpace(cmd), ";") {
					d.exec(cmd)
				} else {
					d.startCommand(cmd)
				}
			}
		}
	}
}

// canvasWidth leaves room for the user menu column when there is one.
func canvasWidth(d *drawingTab) float32 {
	w := float32(0)
	if len(d.ed.Menu()) > 0 {
		w -= px(130)
	}
	if d.ed.Deviceset() != nil {
		w -= devicePanelWidth
	}
	return w
}

// ShowEditor is forwarded to the application (BOARD, EDIT .brd).
func (d *drawingTab) ShowEditor(e *editor.Editor) { d.a.ShowEditor(e) }

// drawHighlight outlines the object the selection question offers, or the
// one an idle click selected.
func (d *drawingTab) drawHighlight(dl *imgui.DrawList) {
	qc := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	if _, r, ok := d.ed.Question(); ok {
		// The object the selection question offers.
		d.outlineObjects(dl, []any{r.Obj}, geom.Xform{A: 1, E: 1}, qc)
	} else if r, ok := d.ed.Selected(); ok {
		// The object an idle click selected.
		d.outlineObjects(dl, []any{r.Obj}, geom.Xform{A: 1, E: 1}, qc)
	}
	// What SHOW highlights the canvas draws in the highlight colors.
}

// tooltip shows a hint for the hovered item, unless bubble help is off
// (User interface options).
func tooltip(s string) {
	if editor.SharedSettings.UI.BubbleHelp {
		imgui.SetTooltip(strings.ReplaceAll(s, "%", "%%"))
	}
}

// messageText draws a message box's text, wrapped at width. Lines
// starting with a bullet (U+2022 and a space) are a list, as Eagle's HTML
// messages show one (the plausibility check's warnings): indented, wrapped
// lines under the text, and a little space above and below the list.
func messageText(text string, width float32) {
	dot := string(rune(0x2022))
	mark := dot + " "
	if !strings.Contains(text, "\n"+mark) {
		imgui.PushTextWrapPosV(imgui.CursorPosX() + width)
		imgui.TextUnformatted(text)
		imgui.PopTextWrapPos()
		return
	}
	const gap, bullet, indent = 8, 8, 18
	imgui.BeginGroup()
	x := imgui.CursorPosX()
	inList := false
	for _, l := range strings.Split(text, "\n") {
		item := strings.HasPrefix(l, mark)
		if item != inList {
			imgui.Dummy(imgui.Vec2{X: 1, Y: gap})
			inList = item
		}
		if item {
			imgui.SetCursorPosX(x + bullet)
			imgui.TextUnformatted(dot)
			imgui.SameLineV(indent, 0) // from the group's start
			imgui.PushTextWrapPosV(x + width)
			imgui.TextUnformatted(strings.TrimPrefix(l, mark))
			imgui.PopTextWrapPos()
			continue
		}
		imgui.SetCursorPosX(x)
		imgui.PushTextWrapPosV(x + width)
		imgui.TextUnformatted(l)
		imgui.PopTextWrapPos()
	}
	imgui.EndGroup()
}
