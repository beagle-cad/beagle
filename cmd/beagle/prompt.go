package main

import (
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// promptDialog asks for a line of text: Eagle's small Name, Value and
// Text dialogs (editor.Prompter).
type promptDialog struct {
	opened       bool
	focus        bool
	title, label string
	value        string
	multiline    bool // TEXT's: Shift+Enter adds a line
	// A net's Name dialog: "Change Name of" (scopes, when the net has
	// several segments) and "Place label".
	net     bool
	scopes  []string
	scope   int
	place   bool
	doneNet func(name string, scope int, label bool) error
	done    func(string) error
	// Eagle's New Group dialog: "Name" beside the field and "Selectable".
	group      bool
	selectable bool
	doneGroup  func(name string, selectable bool) error
	cancel     func() // on Cancel (TEXT's ends with its dialog)
	err        string
	// about is the object asked about (editor.PromptRef): the dialog
	// opens beside it.
	about *editor.Ref
}

// Prompt opens the dialog; done runs on OK.
func (d *drawingTab) Prompt(title, label, initial string, done func(string) error) {
	d.promptDlg = &promptDialog{title: title, label: label, value: initial, done: done, focus: true, about: d.ed.PromptRef}
	d.ed.PromptRef = nil
}

// PromptNetName opens Eagle's Name dialog for a net (editor.NetNamer).
func (d *drawingTab) PromptNetName(old string, scopes []string, label bool, done func(string, int, bool) error) {
	d.promptDlg = &promptDialog{title: "Name", label: "New name:", value: old, focus: true,
		net: true, scopes: scopes, place: label, doneNet: done}
}

// PromptNewGroup opens Eagle's New Group dialog (editor.GroupNamer).
func (d *drawingTab) PromptNewGroup(done func(string, bool) error) {
	d.promptDlg = &promptDialog{title: "New Group", label: "Name", focus: true, group: true, selectable: true,
		doneGroup: done}
}

func (pd *promptDialog) draw(d *drawingTab) {
	if !pd.opened {
		imgui.OpenPopupStr(pd.title)
		pd.opened = true
	}
	// Eagle's sizes, whole windows: Name and Value open 216 wide and go
	// down to 200, as high as their contents; a net's Name with "Change
	// Name of" 242 x 251 and no smaller (a net of one segment has the
	// plain one); Text opens 424 x 440, its box growing and shrinking with
	// it, down to 201 x 225.
	// (A height of 0 fits the dialog to what it holds.)
	size, smallest := imgui.Vec2{X: dialogSize(216, 0).X}, imgui.Vec2{X: 200}
	switch {
	case pd.multiline:
		size, smallest = dialogSize(424, 440), imgui.Vec2{X: 201, Y: 225}
	case pd.net && len(pd.scopes) > 0:
		size, smallest = imgui.Vec2{X: dialogSize(242, 0).X}, imgui.Vec2{X: 242}
	case pd.group:
		// Eagle's: 236 wide, Name and its field on one line.
		size, smallest = imgui.Vec2{X: dialogSize(236, 0).X}, imgui.Vec2{X: 236}
	}
	imgui.SetNextWindowSizeV(size, imgui.CondAppearing)
	dialogMinNext = &smallest
	if pd.about != nil {
		// Beside the part, as Eagle's.
		dialogBesideNext = d.besideRef(*pd.about, 0)
	}
	open := beginModal(pd.title, nil, 0)
	dialogBesideNext = nil
	if !open {
		dialogMinNext = nil
		d.promptDlg = nil
		return
	}
	if pd.group {
		imgui.AlignTextToFramePadding()
		imgui.Text(pd.label)
		imgui.SameLineV(px(82), -1)
	} else {
		imgui.Text(pd.label)
	}
	imgui.SetNextItemWidth(-1)
	if pd.focus {
		imgui.SetKeyboardFocusHere()
		pd.focus = false
	}
	var enter bool
	if pd.multiline {
		// Eagle's Text dialog: a box of several lines; Enter is OK and
		// Shift+Enter adds a line (imgui's field adds one on Ctrl+Enter).
		io := imgui.CurrentIO()
		newline := io.KeyShift() && imgui.IsKeyPressedBool(imgui.KeyEnter)
		if newline {
			io.SetKeyCtrl(true)
		}
		// The box takes the height the hint and the buttons leave.
		boxH := imgui.ContentRegionAvail().Y - imgui.TextLineHeightWithSpacing() - imgui.FrameHeightWithSpacing() - 2*imgui.CurrentStyle().ItemSpacing().Y
		enter = imgui.InputTextMultiline("##prompt", &pd.value, imgui.Vec2{X: -1, Y: max(boxH, px(40))},
			imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsCtrlEnterForNewLine, nil)
		if newline {
			io.SetKeyCtrl(false)
		}
		imgui.Text("Shift+Enter to add a new line")
	} else {
		// The old text is selected, as in Eagle: typing replaces it.
		enter = imgui.InputTextWithHint("##prompt", "", &pd.value, imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsAutoSelectAll, nil)
	}
	noteField("field:"+pd.label, pd.value)
	if pd.net {
		if len(pd.scopes) > 0 {
			imgui.TextUnformatted("Change Name of")
			// Eagle's group: the radio buttons 20 pixels apart.
			pad := px(10)
			h := float32(len(pd.scopes))*px(20) - px(4) + 2*pad
			imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: pad, Y: pad})
			beginGroupBox("##scope", imgui.Vec2{X: -1, Y: h})
			for i, s := range pd.scopes {
				if i > 0 {
					imgui.SetCursorPosY(pad + float32(i)*px(20))
				}
				if qtRadio(s, pd.scope == i) {
					pd.scope = i
				}
				noteButton("radio:"+s, imgui.ItemRectMin(), imgui.ItemRectMax())
			}
			endGroupBox()
			imgui.PopStyleVar()
		}
		checkbox("Place label", &pd.place)
		noteShown("check:Place label", imgui.ItemRectMin(), imgui.ItemRectMax(), pd.place)
	}
	if pd.group {
		checkbox("Selectable", &pd.selectable)
		noteShown("check:Selectable", imgui.ItemRectMin(), imgui.ItemRectMax(), pd.selectable)
	}
	if pd.err != "" {
		imgui.TextWrapped(pd.err)
	}
	imgui.Spacing()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enter {
		var err error
		if pd.net {
			// As an input: a question it asks ("Connect +5V and GND?")
			// runs it again with the answer.
			name, scope, place, done := pd.value, pd.scope, pd.place, pd.doneNet
			d.input(func() error { return done(name, scope, place) })
		} else if pd.group {
			err = pd.doneGroup(pd.value, pd.selectable)
		} else {
			err = pd.done(pd.value)
		}
		if err != nil {
			pd.err = err.Error()
		} else {
			close = true
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
		if pd.cancel != nil {
			pd.cancel()
		}
	}
	if close {
		imgui.CloseCurrentPopup()
		d.promptDlg = nil
	}
	imgui.EndPopup()
}

// openTextPrompt asks for the text when TEXT starts without one, as Eagle
// does; the text then hangs at the cursor.
func (d *drawingTab) openTextPrompt(text string) {
	t := lastStatement(text)
	if t != "TEXT" || d.ed.Active() != "TEXT" {
		return
	}
	d.Prompt("Text", "Enter text:", "", func(v string) error {
		if v == "" {
			return nil
		}
		d.startCommand("TEXT '" + strings.ReplaceAll(v, "'", "''") + "'")
		return nil
	})
	d.promptDlg.multiline = true
	d.promptDlg.cancel = func() {
		// Eagle: TEXT ends when its dialog is cancelled.
		if d.ed.Active() == "TEXT" {
			d.ed.Stop()
		}
	}
}

// lastStatement is the command text after the last semicolon, upper case:
// "GRID MM; ADD" starts ADD as "ADD" alone does.
func lastStatement(text string) string {
	t := strings.TrimSpace(text)
	t = strings.TrimSuffix(t, ";")
	if i := strings.LastIndex(t, ";"); i >= 0 {
		t = t[i+1:]
	}
	return strings.ToUpper(strings.TrimSpace(t))
}
