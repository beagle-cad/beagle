package dlg

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Step answers one window of a Scripted UI.
type Step func(d *Driver)

// Scripted is a UI without a screen for tests and scripted runs: it
// answers the windows in the order they open with its steps, each on a
// goroutine of its own. A window without a step gets the default answer:
// a dialog is closed, a message box gets its default button, a file
// dialog "". A step that returns with its window still open closes it.
type Scripted struct {
	// Timeout bounds the wait for the ULP to handle an action (10s when
	// zero).
	Timeout time.Duration

	mu    sync.Mutex
	steps []Step
	log   []string
	errs  []error
}

// NewScripted makes a scripted UI answering with steps.
func NewScripted(steps ...Step) *Scripted { return &Scripted{steps: steps} }

// Show answers a window with the next step.
func (s *Scripted) Show(w *Window) {
	s.mu.Lock()
	s.log = append(s.log, describe(w))
	var st Step
	if len(s.steps) > 0 {
		st, s.steps = s.steps[0], s.steps[1:]
	}
	s.mu.Unlock()
	go func() {
		d := &Driver{W: w, s: s}
		d.refresh()
		if st == nil {
			d.defaultAnswer()
			return
		}
		st(d)
		if !w.Closed() {
			d.Close()
		}
	}()
}

// describe is a window's line in the log: "dialog: Title", "message:
// Text [Yes|No]" or "file: Title".
func describe(w *Window) string {
	switch w.Kind {
	case DialogWindow:
		return "dialog: " + w.Dialog.Title
	case MessageWindow:
		var b []string
		for _, x := range w.Message.Buttons {
			b = append(b, x.Text)
		}
		return fmt.Sprintf("message: %s [%s]", w.Message.Text, strings.Join(b, "|"))
	}
	return "file: " + w.File.Title
}

// Log is a line per window shown (see describe), in order.
func (s *Scripted) Log() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

// Left is the number of steps not used.
func (s *Scripted) Left() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.steps)
}

// Err is the first failure of a step (a widget not found, a timeout).
func (s *Scripted) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.errs) > 0 {
		return s.errs[0]
	}
	return nil
}

func (s *Scripted) fail(format string, a ...any) {
	s.mu.Lock()
	s.errs = append(s.errs, fmt.Errorf(format, a...))
	s.mu.Unlock()
}

// Driver works a window as a user would, for a Step.
type Driver struct {
	W    *Window
	s    *Scripted
	vals []Data
}

func (d *Driver) refresh() { d.vals, _, _ = d.W.Values() }

func (d *Driver) defaultAnswer() {
	switch d.W.Kind {
	case MessageWindow:
		d.Answer(d.W.Message.Default)
	case FileWindow:
		d.File("")
	default:
		d.Close()
	}
}

// Widget finds a dialog object: a *Widget as it is; a string names a
// button, check box, radio button, group or tab page by its text (without
// the '&'), or else the first object for a value after the label with
// that text ("Name:" finds the string edit after dlgLabel("&Name:")).
func (d *Driver) Widget(ref any) *Widget {
	if w, ok := ref.(*Widget); ok {
		return w
	}
	name, _ := ref.(string)
	if d.W.Dialog == nil {
		return nil
	}
	ws := d.W.Dialog.Widgets
	for _, w := range ws {
		switch w.Kind {
		case PushButton, CheckBox, RadioButton, Group, TabPage:
			if w.Text == name {
				return w
			}
		}
	}
	for i, w := range ws {
		if w.Kind != Label {
			continue
		}
		if t, _ := LabelText(d.vals[i].Str); strings.TrimSpace(t) != name {
			continue
		}
		for _, x := range ws[i+1:] {
			switch x.Kind {
			case ComboBox, ListBox, ListView, IntEdit, RealEdit, SpinBox, StringEdit, TextEdit, TextView, CheckBox:
				return x
			}
		}
	}
	d.s.fail("%s: no object %q", d.W.Dialog.Title, name)
	return nil
}

// Nth is the n-th object (from 0) of a kind.
func (d *Driver) Nth(k Kind, n int) *Widget {
	for _, w := range d.W.Dialog.Widgets {
		if w.Kind == k {
			if n == 0 {
				return w
			}
			n--
		}
	}
	d.s.fail("%s: no %v #%d", d.W.Dialog.Title, k, n)
	return nil
}

// Value is an object's value as the dialog shows it now.
func (d *Driver) Value(ref any) Data {
	d.refresh()
	if w := d.Widget(ref); w != nil {
		return d.vals[w.ID]
	}
	return Data{}
}

// SetText types into a string or text edit.
func (d *Driver) SetText(ref any, s string) {
	if w := d.Widget(ref); w != nil {
		d.vals[w.ID].Str = s
	}
}

// SetInt sets an int edit, spin box or a tab widget's page.
func (d *Driver) SetInt(ref any, n int) {
	if w := d.Widget(ref); w != nil {
		d.vals[w.ID].Int = n
	}
}

// SetReal sets a real edit.
func (d *Driver) SetReal(ref any, r float64) {
	if w := d.Widget(ref); w != nil {
		d.vals[w.ID].Real = r
	}
}

// SetSort sets a list view's sort column.
func (d *Driver) SetSort(ref any, col int) {
	if w := d.Widget(ref); w != nil {
		d.vals[w.ID].Sort = col
	}
}

// Check sets a check box (running its statement, if any).
func (d *Driver) Check(ref any, on bool) {
	w := d.Widget(ref)
	if w == nil {
		return
	}
	d.vals[w.ID].Int = 0
	if on {
		d.vals[w.ID].Int = 1
	}
	if w.Action {
		d.send(Event{Kind: EvChange, Widget: w.ID})
	}
}

// Choose selects a radio button (running its statement, if any).
func (d *Driver) Choose(ref any) {
	w := d.Widget(ref)
	if w == nil {
		return
	}
	for _, x := range d.W.Dialog.Widgets {
		if x.Kind == RadioButton && x.Group == w.Group {
			d.vals[x.ID].Int = w.Index
		}
	}
	if w.Action {
		d.send(Event{Kind: EvChange, Widget: w.ID})
	}
}

// Select selects a combo box's or list's entry by its array index: a
// combo box runs its statement, a list the statement that asks
// dlgSelectionChanged.
func (d *Driver) Select(ref any, index int) {
	w := d.Widget(ref)
	if w == nil {
		return
	}
	d.vals[w.ID].Int = index
	switch {
	case w.Kind == ComboBox && w.Action:
		d.send(Event{Kind: EvChange, Widget: w.ID})
	case w.SelAction:
		d.send(Event{Kind: EvSelect, Widget: w.ID})
	}
}

// Activate double clicks a list's entry (by its array index).
func (d *Driver) Activate(ref any, index int) {
	w := d.Widget(ref)
	if w == nil {
		return
	}
	if d.vals[w.ID].Int != index {
		d.Select(w, index)
	}
	if w.Action {
		d.send(Event{Kind: EvActivate, Widget: w.ID})
	}
}

// Click clicks a push button.
func (d *Driver) Click(ref any) {
	if w := d.Widget(ref); w != nil {
		d.send(Event{Kind: EvClick, Widget: w.ID})
	}
}

// Link clicks a hyperlink of a text view.
func (d *Driver) Link(ref any, href string) {
	if w := d.Widget(ref); w != nil {
		d.send(Event{Kind: EvLink, Widget: w.ID, Str: href})
	}
}

// Close closes the window (its close box).
func (d *Driver) Close() { d.send(Event{Kind: EvClose}) }

// Answer selects a message box's button by its index.
func (d *Driver) Answer(i int) { d.send(Event{Kind: EvAnswer, Index: i}) }

// AnswerButton selects a message box's button by its text.
func (d *Driver) AnswerButton(text string) {
	for i, b := range d.W.Message.Buttons {
		if b.Text == text {
			d.Answer(i)
			return
		}
	}
	d.s.fail("message %q: no button %q", d.W.Message.Text, text)
	d.Close()
}

// File answers a file dialog ("" cancels it).
func (d *Driver) File(path string) { d.send(Event{Kind: EvAnswer, Str: path}) }

// send sends an event with the values set so far and waits until the ULP
// has handled it (or closed the window).
func (d *Driver) send(e Event) {
	_, gen, _ := d.W.Values()
	if d.W.Kind == DialogWindow {
		e.Values = append([]Data(nil), d.vals...)
	}
	d.W.Send(e)
	timeout := d.s.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	deadline := time.After(timeout)
	for {
		ch := d.W.Changed()
		if d.W.Closed() {
			return
		}
		if _, g, busy := d.W.Values(); g > gen && !busy {
			d.refresh()
			return
		}
		select {
		case <-ch:
		case <-deadline:
			d.s.fail("timeout waiting for the ULP after %v", e.Kind)
			return
		}
	}
}
