package dlg

import (
	"sync"
	"time"
)

// UI shows the windows of a ULP's dialogs. Show is called on the ULP's
// goroutine and must not block: the UI draws the window from then on and
// sends the user's actions with Window.Send, until Window.Closed is true.
// A window shown while another is up (a message box opened by a button)
// belongs on top of it, modal.
type UI interface {
	Show(w *Window)
}

// WindowKind is what a Window shows.
type WindowKind int

const (
	DialogWindow  WindowKind = iota // a dlgDialog
	MessageWindow                   // a dlgMessageBox
	FileWindow                      // a dlgFileOpen, dlgFileSave or dlgDirectory
)

// EventKind is what the user did.
type EventKind int

const (
	// EvClick is a push button clicked (Widget).
	EvClick EventKind = iota
	// EvChange is a check box toggled, a radio button selected or a combo
	// box changed (Widget, its new value in Values), for objects with a
	// statement.
	EvChange
	// EvSelect is a list's selection changed, for lists whose statement
	// calls dlgSelectionChanged (SelAction).
	EvSelect
	// EvActivate is a list item double clicked (or Enter on it).
	EvActivate
	// EvLink is a hyperlink clicked in a text view with a Link variable
	// (Str is its href).
	EvLink
	// EvClose is the window closed (its close box, Esc).
	EvClose
	// EvAnswer answers a message box (Index is the button) or a file
	// dialog (Str is the path, "" when cancelled).
	EvAnswer
)

// Event is a user action on a window.
type Event struct {
	Kind   EventKind
	Widget int    // the widget's ID
	Values []Data // a dialog's values as the user left them (nil: unchanged)
	Index  int
	Str    string
}

// Window is an open dialog, message box or file dialog, shared between
// the ULP's goroutine and the UI (its methods are safe for both).
type Window struct {
	Kind    WindowKind
	Dialog  *Dialog      // DialogWindow
	Message *Message     // MessageWindow
	File    *FileRequest // FileWindow
	// Depth is how many windows of the same ULP are open below this one.
	Depth int

	mu      sync.Mutex
	vals    []Data
	gen     int
	busy    bool
	closed  bool
	queue   []Event
	notify  chan struct{} // an event is queued
	changed chan struct{} // closed (and replaced) at every change
}

func newWindow(kind WindowKind) *Window {
	return &Window{Kind: kind, notify: make(chan struct{}, 1), changed: make(chan struct{})}
}

// Values returns the dialog's current values (a copy the UI may change:
// see Data), a number that grows with every change the ULP publishes, and
// whether the ULP is running a statement (the dialog then takes no input).
func (w *Window) Values() (vals []Data, gen int, busy bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]Data(nil), w.vals...), w.gen, w.busy
}

// Closed tells that the window is gone (the dialog ended, or the ULP
// stopped): the UI no longer draws it.
func (w *Window) Closed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

// Busy tells whether the ULP is handling an event of the window.
func (w *Window) Busy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.busy
}

// Changed returns a channel closed at the next change of the window (new
// values, busy state or closing).
func (w *Window) Changed() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.changed
}

// Send queues a user action for the ULP (it never blocks). Events of a
// closed window are dropped. All but EvClose make the window busy until
// the ULP has handled them.
func (w *Window) Send(e Event) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.queue = append(w.queue, e)
	if !w.busy && e.Kind != EvClose {
		w.busy = true
		w.signal()
	}
	w.mu.Unlock()
	select {
	case w.notify <- struct{}{}:
	default:
	}
}

// signal wakes those waiting on Changed (w.mu held).
func (w *Window) signal() {
	close(w.changed)
	w.changed = make(chan struct{})
}

// publish sets the dialog's values (on the ULP's goroutine).
func (w *Window) publish(vals []Data, busy bool) {
	w.mu.Lock()
	w.vals = vals
	w.gen++
	w.busy = busy
	w.signal()
	w.mu.Unlock()
}

// end closes the window.
func (w *Window) end() {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		w.signal()
	}
	w.mu.Unlock()
}

// next waits up to d for the next event.
func (w *Window) next(d time.Duration) (Event, bool) {
	for {
		w.mu.Lock()
		if len(w.queue) > 0 {
			e := w.queue[0]
			w.queue = w.queue[1:]
			w.mu.Unlock()
			return e, true
		}
		w.mu.Unlock()
		select {
		case <-w.notify:
		case <-time.After(d):
			return Event{}, false
		}
	}
}
