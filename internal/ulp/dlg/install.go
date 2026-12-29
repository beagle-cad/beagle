package dlg

import (
	"fmt"
	"math"
	"strings"
	"time"

	"beagle/internal/ulp"
)

// StopPoll is how often a ULP waiting for the user checks whether it was
// stopped (Interp.Stop).
var StopPoll = 50 * time.Millisecond

// runtime is the dialog state of one interpreter.
type runtime struct {
	in         *ulp.Interp
	ui         UI
	build      *builder // the dialog being built, if any
	runs       []*run   // the dialogs shown, innermost last
	depth      int      // windows open
	selChanged bool     // the statement running is for a list's new selection
}

// Install adds the dialog functions and objects to an interpreter; ui
// shows its windows (nil closes each at once: a dialog returns -1, a
// message box its cancel button, a file dialog "").
func Install(in *ulp.Interp, ui UI) {
	if ui == nil {
		ui = closingUI{}
	}
	rt := &runtime{in: in, ui: ui}
	in.Data["dlg"] = rt
	fs := map[string]func(*ulp.CallCtx) (ulp.Value, error){
		"dlgDialog":           rt.dialog,
		"dlgMessageBox":       rt.messageBox,
		"dlgFileOpen":         func(c *ulp.CallCtx) (ulp.Value, error) { return rt.fileDialog(c, FileOpen) },
		"dlgFileSave":         func(c *ulp.CallCtx) (ulp.Value, error) { return rt.fileDialog(c, FileSave) },
		"dlgDirectory":        func(c *ulp.CallCtx) (ulp.Value, error) { return rt.fileDialog(c, Directory) },
		"dlgAccept":           rt.accept,
		"dlgReject":           rt.reject,
		"dlgReset":            rt.reset,
		"dlgRedisplay":        rt.redisplay,
		"dlgSelectionChanged": func(c *ulp.CallCtx) (ulp.Value, error) { return ulp.Bool(rt.selChanged), nil },

		"dlgVBoxLayout":  rt.layout(VBox),
		"dlgHBoxLayout":  rt.layout(HBox),
		"dlgGridLayout":  rt.layout(Grid),
		"dlgCell":        rt.cell,
		"dlgGroup":       rt.titled(Group),
		"dlgTabPage":     rt.titled(TabPage),
		"dlgTabWidget":   rt.tabWidget,
		"dlgStretch":     rt.space(Stretch),
		"dlgSpacing":     rt.space(Spacing),
		"dlgLabel":       rt.label,
		"dlgPushButton":  rt.pushButton,
		"dlgCheckBox":    rt.toggle(CheckBox),
		"dlgRadioButton": rt.toggle(RadioButton),
		"dlgComboBox":    rt.list(ComboBox),
		"dlgListBox":     rt.list(ListBox),
		"dlgListView":    rt.listView,
		"dlgIntEdit":     rt.intEdit(IntEdit),
		"dlgSpinBox":     rt.intEdit(SpinBox),
		"dlgRealEdit":    rt.realEdit,
		"dlgStringEdit":  rt.stringEdit,
		"dlgTextEdit":    rt.textEdit,
		"dlgTextView":    rt.textView,
	}
	for name, f := range fs {
		in.Funcs[name] = f
	}
}

// closingUI closes every window as it opens.
type closingUI struct{}

func (closingUI) Show(w *Window) { w.Send(Event{Kind: EvClose}) }

// open shows a window; the returned function closes it.
func (rt *runtime) open(w *Window) func() {
	w.Depth = rt.depth
	rt.depth++
	rt.ui.Show(w)
	return func() {
		w.end()
		rt.depth--
	}
}

// stopped tells whether the program was stopped (Interp.Stop) while it
// waits for the user.
func (rt *runtime) stopped() bool {
	select {
	case <-rt.in.Done():
		return true
	default:
		return false
	}
}

// wait waits for a window's next event, failing when the program is
// stopped.
func (rt *runtime) wait(w *Window) (Event, error) {
	for {
		if e, ok := w.next(StopPoll); ok {
			return e, nil
		}
		if rt.stopped() {
			return Event{}, ulp.ErrStopped
		}
	}
}

// --- predefined dialogs -------------------------------------------------------------

func (rt *runtime) messageBox(c *ulp.CallCtx) (ulp.Value, error) {
	tv, err := c.Arg(0)
	if err != nil {
		return ulp.Int(-1), err
	}
	var buttons []string
	for i := 1; i < c.N(); i++ {
		bv, err := c.Arg(i)
		if err != nil {
			return ulp.Int(-1), err
		}
		buttons = append(buttons, bv.AsString())
	}
	w := newWindow(MessageWindow)
	w.Message = NewMessage(tv.AsString(), buttons)
	defer rt.open(w)()
	for {
		e, err := rt.wait(w)
		if err != nil {
			return ulp.Int(-1), err
		}
		switch e.Kind {
		case EvAnswer:
			if e.Index >= 0 && e.Index < len(w.Message.Buttons) {
				return ulp.Int(int64(e.Index)), nil
			}
		case EvClose:
			return ulp.Int(int64(w.Message.Cancel)), nil
		}
	}
}

func (rt *runtime) fileDialog(c *ulp.CallCtx, kind FileKind) (ulp.Value, error) {
	var s [3]string
	for i := 0; i < c.N() && i < 3; i++ {
		v, err := c.Arg(i)
		if err != nil {
			return ulp.Str(""), err
		}
		s[i] = v.AsString()
	}
	w := newWindow(FileWindow)
	w.File = &FileRequest{Kind: kind, Title: s[0], Start: s[1], Filter: s[2]}
	if kind == Directory {
		w.File.Filter = ""
	}
	defer rt.open(w)()
	for {
		e, err := rt.wait(w)
		if err != nil {
			return ulp.Str(""), err
		}
		switch e.Kind {
		case EvAnswer:
			return ulp.Str(e.Str), nil
		case EvClose:
			return ulp.Str(""), nil
		}
	}
}

// --- dlgDialog ----------------------------------------------------------------------

// binding ties a widget to the ULP: its variables and its statement.
type binding struct {
	w      *Widget
	ref    ulp.Ref   // the bound variable
	init   ulp.Value // its value when the object was defined
	arr    ulp.Ref   // a list's array or a string edit's history (nil: items)
	items  ulp.Value // a list's array when it is not a variable
	header string    // a list view's headers
	sort   ulp.Ref   // a list view's sort column
	sortIn ulp.Value
	text   ulp.Ref // a label's (Update) or text view's text variable
	static string  // the text when it is not a variable
	link   ulp.Ref // a text view's Link variable
	action func() error
}

// builder records the objects of a dialog while its block runs.
type builder struct {
	d      *Dialog
	stack  []*Widget
	binds  []*binding // by widget ID
	radios map[*Widget]int
	done   bool // dlgAccept or dlgReject while building
	reject bool
	result int
}

// run is a dialog being shown.
type run struct {
	rt       *runtime
	d        *Dialog
	binds    []*binding
	win      *Window
	done     bool
	rejected bool
	result   int
}

func (rt *runtime) dialog(c *ulp.CallCtx) (ulp.Value, error) {
	tv, err := c.Arg(0)
	if err != nil {
		return ulp.Int(-1), err
	}
	if c.Body() == nil {
		return ulp.Int(-1), fmt.Errorf("a dialog needs its objects")
	}
	root := &Widget{Kind: VBox}
	b := &builder{d: &Dialog{Title: tv.AsString(), Root: root, Widgets: []*Widget{root}},
		stack: []*Widget{root}, binds: []*binding{nil}, radios: map[*Widget]int{}}
	prev := rt.build
	rt.build = b
	err = c.RunBody()
	rt.build = prev
	if err != nil {
		return ulp.Int(-1), err
	}
	r := &run{rt: rt, d: b.d, binds: b.binds, done: b.done, rejected: b.reject, result: b.result}
	rt.runs = append(rt.runs, r)
	defer func() { rt.runs = rt.runs[:len(rt.runs)-1] }()

	// A list whose statement asks dlgSelectionChanged gets its statement
	// run for an initial selection, before the dialog shows.
	for _, bd := range r.binds {
		if r.done {
			break
		}
		if bd == nil || !bd.w.SelAction || bd.action == nil {
			continue
		}
		if v := r.read1(bd); v.Int >= 0 {
			if err := r.act(bd, true); err != nil {
				return ulp.Int(-1), err
			}
		}
	}
	if !r.done {
		r.win = newWindow(DialogWindow)
		r.win.Dialog = r.d
		vals, err := r.read()
		if err != nil {
			return ulp.Int(-1), err
		}
		r.win.publish(vals, false)
		closeWin := rt.open(r.win)
		defer closeWin()
		for !r.done {
			e, err := rt.wait(r.win)
			if err != nil {
				return ulp.Int(-1), err
			}
			if err := r.handle(e); err != nil {
				return ulp.Int(-1), err
			}
		}
	}
	if err := r.finish(); err != nil {
		return ulp.Int(-1), err
	}
	return ulp.Int(int64(r.result)), nil
}

// finish leaves the variables as the dialog's end wants them: restored
// after dlgReject (or closing), with the string edit histories updated
// after dlgAccept.
func (r *run) finish() error {
	if r.rejected {
		return r.resetVars()
	}
	for _, bd := range r.binds {
		if bd == nil || bd.w.Kind != StringEdit || !bd.w.History || bd.arr == nil {
			continue
		}
		s := bd.ref.Get().AsString()
		if s == "" {
			continue
		}
		hist := []ulp.Value{ulp.Str(s)}
		for _, h := range listItems(strArray(bd.arr.Get())) {
			if h != s {
				hist = append(hist, ulp.Str(h))
			}
		}
		if n := bd.w.HistorySize; n > 0 && len(hist) > n {
			hist = hist[:n]
		}
		a := &ulp.Array{Elem: "string", V: hist}
		if err := bd.arr.Set(ulp.Value{K: ulp.KArray, A: a, T: "string"}); err != nil {
			return err
		}
	}
	return nil
}

// handle applies a user action: the window's values go into the
// variables, the object's statement runs and the variables' values come
// back to the window.
func (r *run) handle(e Event) error {
	if e.Kind == EvClose {
		cb := r.d.CancelButton()
		if cb == nil {
			// No cancel button: -1, the values discarded.
			r.done, r.rejected, r.result = true, true, -1
			return nil
		}
		// Closing clicks the cancel button.
		e = Event{Kind: EvClick, Widget: cb.ID, Values: e.Values}
	}
	if e.Values != nil {
		if err := r.write(e.Values); err != nil {
			return err
		}
	}
	var bd *binding
	if e.Widget >= 0 && e.Widget < len(r.binds) {
		bd = r.binds[e.Widget]
	}
	if bd != nil && bd.action != nil {
		if e.Kind == EvLink && bd.link != nil {
			if err := bd.link.Set(ulp.Str(e.Str)); err != nil {
				return err
			}
		}
		if err := r.act(bd, e.Kind == EvSelect); err != nil {
			return err
		}
	}
	if r.done {
		return nil
	}
	vals, err := r.read()
	if err != nil {
		return err
	}
	if e.Kind == EvLink && bd != nil && bd.link != nil {
		// A Link left set after the statement is followed.
		vals[bd.w.ID].Link = bd.link.Get().AsString()
	}
	r.win.publish(vals, false)
	return nil
}

// act runs an object's statement.
func (r *run) act(bd *binding, sel bool) error {
	prev := r.rt.selChanged
	r.rt.selChanged = sel
	err := bd.action()
	r.rt.selChanged = prev
	return err
}

// read reads the variables into the widgets' values.
func (r *run) read() ([]Data, error) {
	vals := make([]Data, len(r.d.Widgets))
	for i, bd := range r.binds {
		if bd != nil {
			vals[i] = r.read1(bd)
		}
	}
	return vals, nil
}

func (r *run) read1(bd *binding) Data {
	var v Data
	w := bd.w
	get := func() ulp.Value {
		if bd.ref == nil {
			return ulp.Value{}
		}
		return bd.ref.Get()
	}
	switch w.Kind {
	case Label, TextView:
		v.Str = bd.static
		if bd.text != nil {
			v.Str = bd.text.Get().AsString()
		}
	case CheckBox:
		if get().Truth() {
			v.Int = 1
		}
	case RadioButton, TabWidget:
		v.Int = int(get().AsInt())
	case ComboBox, ListBox:
		v.Items = listItems(strArray(bd.array()))
		v.Int = int(get().AsInt())
		if v.Int < 0 || v.Int >= len(v.Items) {
			v.Int = -1
			if w.Kind == ComboBox && len(v.Items) > 0 {
				v.Int = 0
			}
		}
	case ListView:
		a := bd.array()
		v.Headers, v.Rows = listRows(bd.header, strArray(a))
		v.Numeric = a.A != nil && a.A.Numeric
		v.Int = -1
		sel := int(get().AsInt())
		for _, row := range v.Rows {
			if row.Index == sel {
				v.Int = sel
				break
			}
		}
		v.Sort = 1
		if bd.sort != nil {
			v.Sort = int(bd.sort.Get().AsInt())
		}
	case IntEdit, SpinBox:
		v.Int = clampInt(int(get().AsInt()), w.IntMin, w.IntMax)
	case RealEdit:
		v.Real = math.Min(math.Max(get().AsReal(), w.RealMin), w.RealMax)
	case StringEdit:
		v.Str = get().AsString()
		if bd.arr != nil {
			v.History = listItems(strArray(bd.arr.Get()))
		}
	case TextEdit:
		v.Str = get().AsString()
	}
	return v
}

// array is a list's array value.
func (bd *binding) array() ulp.Value {
	if bd.arr != nil {
		return bd.arr.Get()
	}
	return bd.items
}

// write copies the window's values into the variables.
func (r *run) write(vals []Data) error {
	if len(vals) != len(r.binds) {
		return nil
	}
	for i, bd := range r.binds {
		if bd == nil || bd.ref == nil {
			continue
		}
		v := vals[i]
		var x ulp.Value
		switch bd.w.Kind {
		case CheckBox:
			x = ulp.Bool(v.Int != 0)
		case RadioButton, TabWidget, ComboBox, ListBox, ListView:
			x = ulp.Int(int64(v.Int))
		case IntEdit, SpinBox:
			x = ulp.Int(int64(clampInt(v.Int, bd.w.IntMin, bd.w.IntMax)))
		case RealEdit:
			x = ulp.Real(math.Min(math.Max(v.Real, bd.w.RealMin), bd.w.RealMax))
		case StringEdit:
			x = ulp.Str(v.Str)
		case TextEdit:
			x = ulp.Str(trimText(v.Str))
		default:
			continue
		}
		if err := bd.ref.Set(x); err != nil {
			return err
		}
		if bd.w.Kind == ListView && bd.sort != nil {
			if err := bd.sort.Set(ulp.Int(int64(v.Sort))); err != nil {
				return err
			}
		}
	}
	return nil
}

// resetVars gives the variables their values from when the dialog was
// defined.
func (r *run) resetVars() error {
	for _, bd := range r.binds {
		if bd == nil {
			continue
		}
		if bd.ref != nil && bd.w.Kind != Label && bd.w.Kind != TextView {
			if err := bd.ref.Set(bd.init); err != nil {
				return err
			}
		}
		if bd.sort != nil {
			if err := bd.sort.Set(bd.sortIn); err != nil {
				return err
			}
		}
	}
	return nil
}

// trimText is a text edit's text as Eagle returns it: no whitespace at
// the ends of the lines, no empty lines at the end.
func trimText(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r\f\v")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }

// strArray is an array's elements as strings.
func strArray(v ulp.Value) []string {
	if v.K != ulp.KArray || v.A == nil {
		return nil
	}
	out := make([]string, len(v.A.V))
	for i, x := range v.A.V {
		out[i] = x.AsString()
	}
	return out
}

// --- dialog functions -----------------------------------------------------------------

func (rt *runtime) top() *run {
	if n := len(rt.runs); n > 0 {
		return rt.runs[n-1]
	}
	return nil
}

// optInt is an optional int argument.
func optInt(c *ulp.CallCtx, i int, def int) (int, error) {
	if c.N() <= i {
		return def, nil
	}
	v, err := c.Arg(i)
	if err != nil {
		return def, err
	}
	return int(v.AsInt()), nil
}

// accept is dlgAccept([Result]): the dialog ends with Result (1) after
// the statement has run to its end.
func (rt *runtime) accept(c *ulp.CallCtx) (ulp.Value, error) {
	n, err := optInt(c, 0, 1)
	if err != nil {
		return ulp.Value{}, err
	}
	rt.end(n, false)
	return ulp.Value{}, nil
}

// reject is dlgReject([Result]): the dialog ends with Result (0) after
// the statement, its variables restored.
func (rt *runtime) reject(c *ulp.CallCtx) (ulp.Value, error) {
	n, err := optInt(c, 0, 0)
	if err != nil {
		return ulp.Value{}, err
	}
	rt.end(n, true)
	return ulp.Value{}, nil
}

func (rt *runtime) end(result int, reject bool) {
	if b := rt.build; b != nil {
		b.done, b.result, b.reject = true, result, reject
		return
	}
	if r := rt.top(); r != nil {
		r.done, r.result, r.rejected = true, result, reject
	}
}

// reset is dlgReset: the dialog's objects (and so their variables) get
// their initial values back.
func (rt *runtime) reset(c *ulp.CallCtx) (ulp.Value, error) {
	if rt.build != nil {
		return ulp.Value{}, nil
	}
	if r := rt.top(); r != nil {
		return ulp.Value{}, r.resetVars()
	}
	return ulp.Value{}, nil
}

// redisplay is dlgRedisplay: the dialog shows the variables' values now,
// while the statement goes on.
func (rt *runtime) redisplay(c *ulp.CallCtx) (ulp.Value, error) {
	if rt.build != nil {
		return ulp.Value{}, nil
	}
	if r := rt.top(); r != nil && r.win != nil {
		vals, err := r.read()
		if err != nil {
			return ulp.Value{}, err
		}
		r.win.publish(vals, true)
	}
	return ulp.Value{}, nil
}

// --- dialog objects ---------------------------------------------------------------------

// builder returns the dialog being built (dialog objects only exist in a
// dlgDialog's block).
func (rt *runtime) builder(c *ulp.CallCtx) (*builder, error) {
	if rt.build == nil {
		return nil, fmt.Errorf("%s outside a dialog", funcName(c))
	}
	return rt.build, nil
}

func funcName(c *ulp.CallCtx) string {
	if id, ok := c.Call.Fn.(*ulp.Ident); ok {
		return id.Name
	}
	return "dialog object"
}

// add adds an object to the current layout. An object put directly into
// a grid gets a cell of its own in a new row.
func (b *builder) add(w *Widget, bd *binding) {
	parent := b.stack[len(b.stack)-1]
	if parent.Kind == Grid && w.Kind != Cell {
		row := 0
		for _, ch := range parent.Children {
			row = max(row, ch.Row2+1)
		}
		cell := &Widget{Kind: Cell, Row: row, Row2: row}
		b.add(cell, nil)
		parent = cell
	}
	w.ID = len(b.d.Widgets)
	w.Parent = parent
	parent.Children = append(parent.Children, w)
	b.d.Widgets = append(b.d.Widgets, w)
	if bd != nil {
		bd.w = w
	}
	b.binds = append(b.binds, bd)
}

// contain adds a layout object and runs its statement inside it.
func (b *builder) contain(c *ulp.CallCtx, w *Widget, bd *binding) error {
	b.add(w, bd)
	b.stack = append(b.stack, w)
	err := c.RunBody()
	b.stack = b.stack[:len(b.stack)-1]
	return err
}

func (rt *runtime) layout(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		return ulp.Value{}, b.contain(c, &Widget{Kind: k}, nil)
	}
}

// cell is dlgCell(row, column[, row2, column2]) statement.
func (rt *runtime) cell(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	var n [4]int
	for i := 0; i < c.N() && i < 4; i++ {
		if n[i], err = optInt(c, i, 0); err != nil {
			return ulp.Value{}, err
		}
	}
	if c.N() < 4 {
		n[2], n[3] = n[0], n[1]
	}
	w := &Widget{Kind: Cell, Row: n[0], Col: n[1], Row2: max(n[2], n[0]), Col2: max(n[3], n[1])}
	if p := b.stack[len(b.stack)-1]; p.Kind != Grid {
		// A cell outside a grid is a horizontal box.
		w = &Widget{Kind: HBox}
	}
	return ulp.Value{}, b.contain(c, w, nil)
}

// titled is dlgGroup(Title) and dlgTabPage(Title).
func (rt *runtime) titled(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		t, err := c.Arg(0)
		if err != nil {
			return ulp.Value{}, err
		}
		w := &Widget{Kind: k}
		w.Text, w.Accel, _, _ = ParseText(t.AsString(), false)
		return ulp.Value{}, b.contain(c, w, nil)
	}
}

// tabWidget is dlgTabWidget[(Index)] { tab pages }.
func (rt *runtime) tabWidget(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: TabWidget}
	bd := &binding{}
	if c.N() > 0 {
		if bd.ref, err = c.Ref(0); err != nil {
			return ulp.Value{}, err
		}
		bd.init = bd.ref.Get()
	}
	return ulp.Value{}, b.contain(c, w, bd)
}

// space is dlgStretch(Factor) and dlgSpacing(Size).
func (rt *runtime) space(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		n, err := optInt(c, 0, 0)
		if err != nil {
			return ulp.Value{}, err
		}
		w := &Widget{Kind: k, Factor: n, Size: n}
		b.add(w, nil)
		return ulp.Value{}, nil
	}
}

// label is dlgLabel(Text[, Update]).
func (rt *runtime) label(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: Label}
	bd := &binding{}
	upd, err := optInt(c, 1, 0)
	if err != nil {
		return ulp.Value{}, err
	}
	if upd != 0 {
		if ref, err := c.Ref(0); err == nil {
			bd.text, w.Update = ref, true
		}
	}
	v, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	bd.static = v.AsString()
	b.add(w, bd)
	return ulp.Value{}, nil
}

// pushButton is dlgPushButton(Text) statement.
func (rt *runtime) pushButton(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	t, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: PushButton}
	w.Text, w.Accel, w.Default, w.Cancel = ParseText(t.AsString(), true)
	bd := &binding{action: c.Closure()}
	w.Action = bd.action != nil
	b.add(w, bd)
	return ulp.Value{}, nil
}

// toggle is dlgCheckBox(Text, Checked) and dlgRadioButton(Text,
// Selected), each with an optional statement. Radio buttons are numbered
// within their dlgGroup.
func (rt *runtime) toggle(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		t, err := c.Arg(0)
		if err != nil {
			return ulp.Value{}, err
		}
		w := &Widget{Kind: k}
		w.Text, w.Accel, _, _ = ParseText(t.AsString(), false)
		bd := &binding{action: c.Closure()}
		w.Action = bd.action != nil
		if bd.ref, err = c.Ref(1); err != nil {
			return ulp.Value{}, err
		}
		bd.init = bd.ref.Get()
		if k == RadioButton {
			g := b.stack[0]
			for i := len(b.stack) - 1; i > 0; i-- {
				if b.stack[i].Kind == Group {
					g = b.stack[i]
					break
				}
			}
			w.Group, w.Index = g.ID, b.radios[g]
			b.radios[g]++
		}
		b.add(w, bd)
		return ulp.Value{}, nil
	}
}

// arrayArg is an array argument: a variable to re-read, or its value.
func arrayArg(c *ulp.CallCtx, i int, bd *binding) error {
	if ref, err := c.Ref(i); err == nil && ref.Get().K == ulp.KArray {
		bd.arr = ref
		return nil
	}
	v, err := c.Arg(i)
	if err != nil {
		return err
	}
	if v.K != ulp.KArray {
		return fmt.Errorf("argument %d must be an array", i+1)
	}
	bd.items = v
	return nil
}

// list is dlgComboBox(array, Selected) and dlgListBox(array, Selected),
// each with an optional statement.
func (rt *runtime) list(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		w := &Widget{Kind: k}
		bd := &binding{action: c.Closure()}
		w.Action = bd.action != nil
		if k == ListBox && w.Action {
			w.SelAction = callsSelectionChanged(c.In.Program(), c.Body())
		}
		if err := arrayArg(c, 0, bd); err != nil {
			return ulp.Value{}, err
		}
		if bd.ref, err = c.Ref(1); err != nil {
			return ulp.Value{}, err
		}
		bd.init = bd.ref.Get()
		b.add(w, bd)
		return ulp.Value{}, nil
	}
}

// listView is dlgListView(Headers, array, Selected[, Sort]) with an
// optional statement.
func (rt *runtime) listView(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: ListView}
	bd := &binding{action: c.Closure()}
	w.Action = bd.action != nil
	if w.Action {
		w.SelAction = callsSelectionChanged(c.In.Program(), c.Body())
	}
	h, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	bd.header = h.AsString()
	if err := arrayArg(c, 1, bd); err != nil {
		return ulp.Value{}, err
	}
	if bd.ref, err = c.Ref(2); err != nil {
		return ulp.Value{}, err
	}
	bd.init = bd.ref.Get()
	sortCol := 1
	if c.N() > 3 {
		if bd.sort, err = c.Ref(3); err != nil {
			return ulp.Value{}, err
		}
		bd.sortIn = bd.sort.Get()
		sortCol = int(bd.sortIn.AsInt())
	}
	if bd.init.AsInt() == -2 {
		// -2: the first line in the sort order.
		a := bd.array()
		_, rows := listRows(bd.header, strArray(a))
		sel := -1
		if s := SortRows(rows, sortCol, a.A != nil && a.A.Numeric); len(s) > 0 {
			sel = s[0].Index
		}
		if err := bd.ref.Set(ulp.Int(int64(sel))); err != nil {
			return ulp.Value{}, err
		}
	}
	b.add(w, bd)
	return ulp.Value{}, nil
}

// intEdit is dlgIntEdit(Value[, Min, Max]) and dlgSpinBox(Value, Min,
// Max).
func (rt *runtime) intEdit(k Kind) ulp.Builtin {
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		b, err := rt.builder(c)
		if err != nil {
			return ulp.Value{}, err
		}
		w := &Widget{Kind: k, IntMin: math.MinInt32, IntMax: math.MaxInt32}
		bd := &binding{}
		if bd.ref, err = c.Ref(0); err != nil {
			return ulp.Value{}, err
		}
		bd.init = bd.ref.Get()
		if w.IntMin, err = optInt(c, 1, w.IntMin); err != nil {
			return ulp.Value{}, err
		}
		if w.IntMax, err = optInt(c, 2, w.IntMax); err != nil {
			return ulp.Value{}, err
		}
		if w.IntMax < w.IntMin {
			w.IntMax = w.IntMin
		}
		b.add(w, bd)
		return ulp.Value{}, nil
	}
}

// realEdit is dlgRealEdit(Value[, Min, Max]).
func (rt *runtime) realEdit(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: RealEdit, RealMin: -math.MaxFloat64, RealMax: math.MaxFloat64}
	bd := &binding{}
	if bd.ref, err = c.Ref(0); err != nil {
		return ulp.Value{}, err
	}
	bd.init = bd.ref.Get()
	for i, p := range []*float64{&w.RealMin, &w.RealMax} {
		if c.N() > i+1 {
			v, err := c.Arg(i + 1)
			if err != nil {
				return ulp.Value{}, err
			}
			*p = v.AsReal()
		}
	}
	if w.RealMax < w.RealMin {
		w.RealMax = w.RealMin
	}
	b.add(w, bd)
	return ulp.Value{}, nil
}

// stringEdit is dlgStringEdit(Text[, History[, Size]]).
func (rt *runtime) stringEdit(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: StringEdit}
	bd := &binding{}
	if bd.ref, err = c.Ref(0); err != nil {
		return ulp.Value{}, err
	}
	bd.init = bd.ref.Get()
	if c.N() > 1 {
		if bd.arr, err = c.Ref(1); err != nil {
			return ulp.Value{}, err
		}
		w.History = true
		if w.HistorySize, err = optInt(c, 2, 0); err != nil {
			return ulp.Value{}, err
		}
	}
	b.add(w, bd)
	return ulp.Value{}, nil
}

// textEdit is dlgTextEdit(Text).
func (rt *runtime) textEdit(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: TextEdit}
	bd := &binding{}
	if bd.ref, err = c.Ref(0); err != nil {
		return ulp.Value{}, err
	}
	bd.init = bd.ref.Get()
	b.add(w, bd)
	return ulp.Value{}, nil
}

// textView is dlgTextView(Text) and dlgTextView(Text, Link) statement. A
// text given as a variable follows it.
func (rt *runtime) textView(c *ulp.CallCtx) (ulp.Value, error) {
	b, err := rt.builder(c)
	if err != nil {
		return ulp.Value{}, err
	}
	w := &Widget{Kind: TextView}
	bd := &binding{}
	if ref, err := c.Ref(0); err == nil {
		bd.text = ref
	}
	v, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	bd.static = v.AsString()
	if c.N() > 1 {
		if bd.link, err = c.Ref(1); err != nil {
			return ulp.Value{}, err
		}
		w.Link = true
		bd.action = c.Closure()
		if bd.action == nil {
			bd.action = func() error { return nil }
		}
		w.Action = true
	}
	b.add(w, bd)
	return ulp.Value{}, nil
}
