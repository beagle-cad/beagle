// Package dlg implements the User Language dialogs (dlgDialog and its
// dialog objects, the predefined dialogs and the dialog functions) for the
// interpreter in package ulp.
//
// A ULP runs on a goroutine of its own while the user interface draws on
// the main thread, so the two only talk through Windows: dlgDialog runs its
// block once in a build mode that records the dialog objects (a Dialog, a
// tree of Widgets) with the variables they are bound to and their
// statements, hands a Window to the UI and waits for its Events. An event
// carries the values the user has entered; the ULP goroutine copies them
// into the variables, runs the object's statement and publishes the
// variables' new values back to the window. Only the ULP goroutine touches
// the interpreter.
package dlg

import (
	"sort"
	"strings"
	"unicode"
)

// Kind is a dialog object's kind.
type Kind int

const (
	VBox        Kind = iota // dlgVBoxLayout, and the contents of a dialog, group or tab page
	HBox                    // dlgHBoxLayout
	Grid                    // dlgGridLayout: its children are Cells
	Cell                    // dlgCell: a grid cell laying out its children horizontally
	Group                   // dlgGroup: a titled frame laying out its children vertically
	TabWidget               // dlgTabWidget: its children are TabPages
	TabPage                 // dlgTabPage: a page laying out its children vertically
	Stretch                 // dlgStretch
	Spacing                 // dlgSpacing
	Label                   // dlgLabel
	PushButton              // dlgPushButton
	CheckBox                // dlgCheckBox
	RadioButton             // dlgRadioButton
	ComboBox                // dlgComboBox
	ListBox                 // dlgListBox
	ListView                // dlgListView
	IntEdit                 // dlgIntEdit
	RealEdit                // dlgRealEdit
	SpinBox                 // dlgSpinBox
	StringEdit              // dlgStringEdit
	TextEdit                // dlgTextEdit
	TextView                // dlgTextView
)

var kindNames = [...]string{"VBox", "HBox", "Grid", "Cell", "Group", "TabWidget", "TabPage", "Stretch", "Spacing",
	"Label", "PushButton", "CheckBox", "RadioButton", "ComboBox", "ListBox", "ListView", "IntEdit", "RealEdit",
	"SpinBox", "StringEdit", "TextEdit", "TextView"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "?"
}

// IsLayout tells whether a kind holds other objects.
func (k Kind) IsLayout() bool { return k <= TabPage }

// Widget is one dialog object. Its fixed properties are here; what the
// user can change (and what the ULP can change through its variables) is
// in the Data the window publishes, indexed by ID.
type Widget struct {
	ID   int
	Kind Kind
	// Text is the shown text of a button, check box, radio button,
	// group or tab page: escapes resolved, the '&' and the '+'/'-'
	// markers removed. Labels and text views take their text from Data.
	Text  string
	Accel rune // the hotkey ('&' before it), 0 for none
	// Default and Cancel mark the push buttons given with '+' and '-':
	// Enter clicks the default one, closing the dialog the cancel one.
	Default, Cancel bool
	Children        []*Widget
	Parent          *Widget

	Row, Col, Row2, Col2 int // a Cell's grid cells (Row2/Col2 = Row/Col for one cell)

	Factor int // a Stretch's stretch factor
	Size   int // a Spacing's size in pixels

	IntMin, IntMax   int     // IntEdit, SpinBox
	RealMin, RealMax float64 // RealEdit

	// Group and Index place a radio button: the ID of the dlgGroup (or
	// the dialog's root) it belongs to, and its number in that group.
	Group, Index int

	// Action tells that the object has a statement: the UI sends an
	// event when it is used (a button clicked, a check box toggled, a
	// combo box changed, a list item double clicked, a link clicked).
	Action bool
	// SelAction tells that a list's statement calls dlgSelectionChanged:
	// the UI also sends an event when only the selection changes.
	SelAction bool
	// Link tells that a text view has a Link variable: the UI sends
	// EvLink for a clicked hyperlink instead of opening it.
	Link bool
	// History tells that a string edit keeps a history (HistorySize
	// entries at most when positive).
	History     bool
	HistorySize int
	// Update tells that a label's text follows its variable.
	Update bool
}

// Dialog is a dialog built by dlgDialog: a title and its objects.
type Dialog struct {
	Title   string
	Root    *Widget   // a VBox
	Widgets []*Widget // by ID
}

// Find returns the first widget for which f is true, in definition order.
func (d *Dialog) Find(f func(*Widget) bool) *Widget {
	for _, w := range d.Widgets {
		if f(w) {
			return w
		}
	}
	return nil
}

// DefaultButton is the dialog's '+' button (nil for none).
func (d *Dialog) DefaultButton() *Widget {
	return d.Find(func(w *Widget) bool { return w.Kind == PushButton && w.Default })
}

// CancelButton is the dialog's '-' button (nil for none).
func (d *Dialog) CancelButton() *Widget {
	return d.Find(func(w *Widget) bool { return w.Kind == PushButton && w.Cancel })
}

// Row is a list view line: its index in the ULP's array and its columns
// (as many as there are headers).
type Row struct {
	Index int
	Cols  []string
}

// Data is a widget's current value. The UI may change the scalar fields
// of its copy (Int, Real, Str, Sort) as the user edits them and sends
// them back with its events; it must not modify the slices.
type Data struct {
	// Int is a check box's state (0/1), a radio button group's selected
	// index, a combo box's, list box's or list view's selected array
	// index (-1 for none), an int edit's or spin box's value or a tab
	// widget's page.
	Int  int
	Real float64 // a real edit's value
	// Str is a label's or text view's text (it may be HTML: see IsHTML
	// and LabelText), a string or text edit's text.
	Str  string
	Sort int // a list view's sort column (1 the first, negative descending, 0 none)

	Items   []string // a combo box's or list box's entries
	Headers []string // a list view's column headers
	Rows    []Row    // a list view's lines in array order
	Numeric bool     // the list view's array is a "numeric string" (sorted alphanumerically)
	History []string // a string edit's history, most recent first
	// Link is where a text view should go (an anchor or URL): its Link
	// variable after its statement, when not empty.
	Link string
}

// --- texts ----------------------------------------------------------------------

// ParseText resolves a button's, check box's or label's text: a backslash
// makes the next character literal, '&' marks the next character as the
// hotkey ("&&" is an '&'), and with markers a leading '+' or '-' makes a
// push button the default or cancel button.
func ParseText(s string, markers bool) (text string, accel rune, def, cancel bool) {
	if markers && s != "" {
		switch s[0] {
		case '+':
			def, s = true, s[1:]
		case '-':
			cancel, s = true, s[1:]
		}
	}
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\\' && i+1 < len(rs):
			i++
			b.WriteRune(rs[i])
		case r == '&' && i+1 < len(rs):
			i++
			if rs[i] == '&' {
				b.WriteRune('&')
				continue
			}
			if accel == 0 {
				accel = unicode.ToLower(rs[i])
			}
			if rs[i] == '\\' && i+1 < len(rs) {
				i++
			}
			b.WriteRune(rs[i])
		default:
			b.WriteRune(r)
		}
	}
	return b.String(), accel, def, cancel
}

// IsHTML tells whether a text is HTML: Eagle takes a text as HTML when
// its first line contains a tag.
func IsHTML(s string) bool {
	line, _, _ := strings.Cut(s, "\n")
	for {
		i := strings.IndexByte(line, '<')
		if i < 0 || i+1 >= len(line) {
			return false
		}
		c := line[i+1]
		if (c == '/' || c == '!' || unicode.IsLetter(rune(c))) && strings.IndexByte(line[i:], '>') > 0 {
			return true
		}
		line = line[i+1:]
	}
}

// LabelText is how a label's text shows when it is not HTML: escapes
// resolved and the hotkey marker removed.
func LabelText(s string) (string, rune) {
	t, a, _, _ := ParseText(s, false)
	return t, a
}

// --- lists ----------------------------------------------------------------------

// listItems are an array's entries up to the first empty one (Eagle drops
// an empty string and all after it).
func listItems(v []string) []string {
	for i, s := range v {
		if s == "" {
			return v[:i]
		}
	}
	return v
}

// listRows splits a list view's header and lines into columns. An empty
// header takes the array's first entry as the header; the lines then
// start at index 1.
func listRows(header string, items []string) ([]string, []Row) {
	items = listItems(items)
	first := 0
	if header == "" && len(items) > 0 {
		header, first = items[0], 1
	}
	headers := strings.Split(header, "\t")
	rows := make([]Row, 0, len(items))
	for i := first; i < len(items); i++ {
		cols := strings.Split(items[i], "\t")
		if len(cols) > len(headers) {
			cols = cols[:len(headers)]
		}
		for len(cols) < len(headers) {
			cols = append(cols, "")
		}
		rows = append(rows, Row{Index: i, Cols: cols})
	}
	return headers, rows
}

// SortRows returns a list view's lines in display order for a sort column
// (1 the first; negative sorts descending; 0 or a column that does not
// exist leaves the array order). numeric compares runs of digits by their
// value, as a "numeric string" array does.
func SortRows(rows []Row, col int, numeric bool) []Row {
	out := append([]Row(nil), rows...)
	desc := col < 0
	if desc {
		col = -col
	}
	if col == 0 || len(rows) == 0 || col > len(rows[0].Cols) {
		return out
	}
	c := col - 1
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Cols[c], out[j].Cols[c]
		var r int
		if numeric {
			r = NaturalCompare(a, b)
		} else {
			r = strings.Compare(a, b)
		}
		if desc {
			return r > 0
		}
		return r < 0
	})
	return out
}

// NaturalCompare orders strings alphanumerically: runs of digits compare
// by their value ("R2" before "R10").
func NaturalCompare(a, b string) int {
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			i, j := digits(a), digits(b)
			na, nb := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			if a[0] < b[0] {
				return -1
			}
			return 1
		}
		a, b = a[1:], b[1:]
	}
	return strings.Compare(a, b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digits(s string) int {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}

// --- predefined dialogs -----------------------------------------------------------

// Icon is a message box's icon, from the first character of its message.
type Icon int

const (
	NoIcon      Icon = iota
	Information      // ';'
	Warning          // '!'
	Critical         // ':'
)

// Button is a message box button.
type Button struct {
	Text  string
	Accel rune
}

// Message is a dlgMessageBox.
type Message struct {
	Text    string // without the icon marker (it may be HTML)
	Icon    Icon
	Buttons []Button
	// Default is the button Enter selects, Cancel the one Esc or closing
	// the box selects.
	Default, Cancel int
}

// NewMessage parses dlgMessageBox's message and buttons: a leading ';',
// '!' or ':' is the icon (escaped with a backslash, it is text); the
// first button is the default and the last the cancel button unless '+'
// and '-' mark others; no buttons is one "OK".
func NewMessage(text string, buttons []string) *Message {
	m := &Message{Text: text}
	if text != "" {
		switch text[0] {
		case ';':
			m.Icon, m.Text = Information, text[1:]
		case '!':
			m.Icon, m.Text = Warning, text[1:]
		case ':':
			m.Icon, m.Text = Critical, text[1:]
		case '\\':
			if len(text) > 1 && strings.ContainsRune(";!:", rune(text[1])) {
				m.Text = text[1:]
			}
		}
	}
	if len(buttons) == 0 {
		buttons = []string{"OK"}
	}
	m.Default, m.Cancel = 0, len(buttons)-1
	def, cancel := -1, -1
	for i, b := range buttons {
		t, a, d, c := ParseText(b, true)
		if d && def < 0 {
			def = i
		}
		if c && cancel < 0 {
			cancel = i
		}
		m.Buttons = append(m.Buttons, Button{Text: t, Accel: a})
	}
	if def >= 0 {
		m.Default = def
	}
	if cancel >= 0 {
		m.Cancel = cancel
	}
	return m
}

// FileKind is the kind of a file dialog.
type FileKind int

const (
	FileOpen  FileKind = iota // dlgFileOpen
	FileSave                  // dlgFileSave
	Directory                 // dlgDirectory
)

// FileRequest is a dlgFileOpen, dlgFileSave or dlgDirectory.
type FileRequest struct {
	Kind   FileKind
	Title  string
	Start  string // the start directory or file ("" the current directory)
	Filter string // as the ULP gave it: see Filters
}

// Filter is one entry of a file dialog's type list.
type Filter struct {
	Name     string   // "Bitmap files (*.bmp)"
	Patterns []string // "*.bmp"
}

// Filters splits a file dialog's filter: entries separated by ";;" (or
// newlines, which older ULPs use), each a list of wildcards or a
// description with the wildcards in parentheses. An empty filter is no
// entries (all files).
func (f *FileRequest) Filters() []Filter {
	s := strings.ReplaceAll(f.Filter, "\n", ";;")
	var out []Filter
	for _, e := range strings.Split(s, ";;") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		pats := e
		if i := strings.LastIndexByte(e, '('); i >= 0 {
			if j := strings.IndexByte(e[i:], ')'); j > 0 {
				pats = e[i+1 : i+j]
			}
		}
		out = append(out, Filter{Name: e, Patterns: strings.Fields(pats)})
	}
	return out
}
