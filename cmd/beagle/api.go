package main

// The automation API (-api host:port) lets programs drive Beagle as a user
// would: JSON requests, one per line, over TCP; one JSON response per line.
// tools/pybeagle is the Python client. Requests run on the UI thread
// between frames; input requests (mouse, keys) are fed to imgui like real
// input and answered once they have been processed.
//
//	{"id": 1, "cmd": "exec", "text": "GRID MM; LINE (0 0) (10 0);"}
//	{"id": 1, "ok": true, "result": ...}  or  {"id": 1, "ok": false, "error": "..."}

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/geom"
)

// apiRequest is one request; the fields used depend on cmd.
type apiRequest struct {
	ID      int64    `json:"id"`
	Cmd     string   `json:"cmd"`
	Text    string   `json:"text,omitempty"`    // exec, type
	Path    string   `json:"path,omitempty"`    // open, screenshot
	Window  int      `json:"window,omitempty"`  // drawing window number (0: the current or first)
	X       float64  `json:"x,omitempty"`       // world mm (at, click, drag) or pixels (px)
	Y       float64  `json:"y,omitempty"`       //
	X2      float64  `json:"x2,omitempty"`      // drag end
	Y2      float64  `json:"y2,omitempty"`      //
	Button  string   `json:"button,omitempty"`  // l, r, m
	Mods    []string `json:"mods,omitempty"`    // ctrl, shift, alt
	Name    string   `json:"name,omitempty"`    // button, properties, key
	Frames  int      `json:"frames,omitempty"`  // wait
	Events  []string `json:"events,omitempty"`  // raw -events verbs, one frame apart
	Message string   `json:"message,omitempty"` //

	reply chan apiResponse
}

type apiResponse struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// startAPI listens for clients; requests go to a.apiQueue.
func (a *app) startAPI(addr, portFile string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if portFile != "" {
		os.WriteFile(portFile, []byte(fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)), 0o644)
	}
	a.apiQueue = make(chan *apiRequest, 64)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go a.serveAPI(c)
		}
	}()
	return nil
}

func (a *app) serveAPI(c net.Conn) {
	defer c.Close()
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	enc := json.NewEncoder(c)
	for sc.Scan() {
		var req apiRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			enc.Encode(apiResponse{OK: false, Error: "bad request: " + err.Error()})
			continue
		}
		if req.Cmd == "file_dialog" {
			// Not on the GUI thread: it is in the system's modal dialog.
			if err := answerFileDialog(req.Name, req.Path, 20*time.Second); err != nil {
				enc.Encode(apiResponse{ID: req.ID, OK: false, Error: err.Error()})
			} else {
				enc.Encode(apiResponse{ID: req.ID, OK: true})
			}
			continue
		}
		req.reply = make(chan apiResponse, 1)
		a.apiQueue <- &req
		resp := <-req.reply
		resp.ID = req.ID
		enc.Encode(resp)
	}
}

// apiPending is a request answered after its input events were processed.
type apiPending struct {
	req   *apiRequest
	frame int // answer once a.frameNo reaches this
	done  func() apiResponse
	// act, when set, runs at that frame instead, and the answer comes a
	// few frames later (once its input went through).
	act func()
}

// serviceAPI runs at the start of each frame: answers requests whose
// input has gone through, then takes new ones.
func (a *app) serviceAPI() {
	if a.apiQueue == nil || !a.glReady || a.frameNo < 2 {
		return
	}
	keep := a.apiWaiting[:0]
	for _, p := range a.apiWaiting {
		if a.frameNo >= p.frame {
			if p.act != nil {
				p.act()
				keep = append(keep, apiPending{req: p.req, frame: a.frameNo + 3, done: p.done})
				continue
			}
			resp := apiResponse{OK: true}
			if p.done != nil {
				resp = p.done()
			}
			p.req.reply <- resp
			continue
		}
		keep = append(keep, p)
	}
	a.apiWaiting = keep
	for {
		select {
		case req := <-a.apiQueue:
			a.handleAPI(req)
		default:
			return
		}
	}
}

func ok(v any) apiResponse       { return apiResponse{OK: true, Result: v} }
func fail(err error) apiResponse { return apiResponse{OK: false, Error: err.Error()} }

// schedule queues input events (verbs of -events) from the next frame on,
// one frame apart, and answers when they have been processed.
func (a *app) schedule(req *apiRequest, verbs []string, done func() apiResponse) {
	f := a.frameNo + 1
	for _, v := range verbs {
		fields := strings.Fields(v)
		if len(fields) == 0 {
			continue
		}
		a.events = append(a.events, inputEvent{frame: f, verb: fields[0], args: fields[1:]})
		f += 2
	}
	// Two more frames: the last event reaches the widgets, then the
	// command it triggered runs.
	a.apiWaiting = append(a.apiWaiting, apiPending{req: req, frame: f + 2, done: done})
}

// apiDrawing finds the drawing a request is for.
func (a *app) apiDrawing(n int) (*drawingTab, error) {
	if n == 0 {
		if d, ok := a.current.(*drawingTab); ok && d != nil {
			return d, nil
		}
		if a.lastDrawing != nil {
			return a.lastDrawing, nil
		}
		if d := a.firstDrawing(); d != nil {
			return d, nil
		}
		return nil, fmt.Errorf("no drawing open")
	}
	for t, no := range a.winNo {
		if no == n {
			if d, ok := t.(*drawingTab); ok {
				return d, nil
			}
		}
	}
	return nil, fmt.Errorf("no drawing window %d", n)
}

func (a *app) handleAPI(req *apiRequest) {
	reply := func(r apiResponse) { req.reply <- r }
	switch req.Cmd {
	case "front":
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		if vp := a.viewports[tab(d)]; !a.single && vp != nil {
			// Its own desktop window comes to the front, where it is.
			nativeRaise(vp.PlatformHandleRaw())
			raiseViewport(vp.PlatformHandleRaw())
			a.selectNext = d
		} else {
			a.raise = d
		}
		a.schedule(req, nil, nil)
	case "native_click":
		// A real Windows click on a button (by name) or a screen point;
		// button "r" for a right click, "m" for the middle button, "move"
		// to only move the mouse there, "wheelup" / "wheeldown" for a notch
		// of the mouse wheel there.
		x, y := float32(req.X), float32(req.Y)
		if req.Name != "" {
			c, ok := buttonCenter(req.Name)
			if !ok {
				reply(fail(fmt.Errorf("no button %q on screen", req.Name)))
				return
			}
			x, y = c.X, c.Y
		}
		// The GLFW backend tells imgui which window is under the real OS
		// cursor, which never is on the hidden desktop: imgui would give the
		// click to the main window. Without that flag, imgui finds the window
		// from the mouse position itself.
		io := imgui.CurrentIO()
		io.SetBackendFlags(io.BackendFlags() &^ imgui.BackendFlagsHasMouseHoveredViewport)
		if _, ok := nativeClick(x, y, "move"); !ok {
			reply(fail(fmt.Errorf("no window at (%g %g)", x, y)))
			return
		}
		moved := a.nativeMouse == nil || a.nativeMouse.X != x || a.nativeMouse.Y != y
		a.nativeMouse = &imgui.Vec2{X: x, Y: y}
		if req.Button == "move" {
			a.schedule(req, nil, nil)
			return
		}
		// As a real mouse, it gets there first (imgui needs the control
		// hovered before the press, or the click is lost), then clicks.
		wait := 0
		if moved {
			wait = 2
		}
		a.apiWaiting = append(a.apiWaiting, apiPending{req: req, frame: a.frameNo + wait, act: func() {
			if root, ok := nativeClick(x, y, req.Button); ok {
				raiseViewport(root)
			}
		}})
	case "native_close":
		// The X of a desktop window's title bar (by title, or the main
		// window when none is given).
		var hwnd uintptr
		for _, w := range zOrder() {
			if w.Title == req.Name || (req.Name == "" && w.Hwnd == a.mainHwnd()) {
				hwnd = w.Hwnd
				break
			}
		}
		if hwnd == 0 {
			reply(fail(fmt.Errorf("no window %q", req.Name)))
			return
		}
		nativeClose(hwnd)
		a.schedule(req, nil, nil)
	case "native_resize":
		// A desktop window (by title) made x by y pixels bigger, as
		// dragging its frame does.
		for _, w := range zOrder() {
			if w.Title == req.Name {
				nativeGrow(w.Hwnd, int(req.X), int(req.Y))
				dialogResizedBy(w.Hwnd)
				a.schedule(req, nil, nil)
				return
			}
		}
		reply(fail(fmt.Errorf("no window %q", req.Name)))
	case "zorder":
		reply(ok(zOrder()))
	case "winfo":
		info, found := windowInfo(req.Name)
		if !found {
			reply(fail(fmt.Errorf("no window %q", req.Name)))
			return
		}
		reply(ok(info))
	case "to_screen":
		// A drawing point (mm) in screen pixels, whether a click there
		// reaches the drawing (on the canvas, clear of its edges and the
		// scroll bars), the pixels per mm and the canvas (x, y, w, h).
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		v := d.toScreen(geom.Pt{X: req.X, Y: req.Y})
		const edge = 6
		bar := float32(scrollbarSize() + edge)
		in := v.X >= d.origin.X+edge && v.Y >= d.origin.Y+edge &&
			v.X < d.origin.X+float32(d.canvasW)-bar && v.Y < d.origin.Y+float32(d.canvasH)-bar
		reply(ok(map[string]any{"x": v.X, "y": v.Y, "inside": in, "scale": d.canvas.Scale,
			"canvas": []float32{d.origin.X, d.origin.Y, float32(d.canvasW), float32(d.canvasH)}}))
	case "screen":
		w, h := screenSize()
		reply(ok(map[string]int{"w": w, "h": h}))
	case "buttons":
		// The buttons, combos and fields drawn in the last frame: where, and
		// in which imgui window.
		var out []map[string]any
		for _, b := range currentButtons() {
			m := map[string]any{"name": b.Name, "window": b.Window, "disabled": b.Disabled, "clipped": b.Clipped, "open": b.Open, "scrolls": b.Scrolls, "focused": b.Focused,
				"x": b.Min.X, "y": b.Min.Y, "w": b.Max.X - b.Min.X, "h": b.Max.Y - b.Min.Y}
			if b.HasValue {
				m["value"] = b.Value // a field's text
			}
			out = append(out, m)
		}
		reply(ok(out))
	case "windows":
		reply(ok(imguiWindows()))
	case "ping":
		reply(ok("pong"))
	case "state":
		reply(ok(a.apiState()))
	case "open":
		if err := a.OpenDrawing(req.Path); err != nil {
			reply(fail(err))
			return
		}
		a.schedule(req, nil, func() apiResponse { return ok(a.apiState()) })
	case "exec", "enter":
		// As if typed on the command line of the drawing: the command runs,
		// and dialogs that open when a command starts (ADD's browser, the
		// autorouter's setup) open. Errors are returned instead of shown.
		// "enter" is the text typed and Enter pressed: a semicolon ends a
		// command that waits for no clicks, as the command line adds it.
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		if req.Cmd == "enter" {
			t := strings.TrimSpace(req.Text)
			d.typedSemi, d.lastTyped = strings.HasSuffix(t, ";"), true
			defer func() { d.typedSemi, d.lastTyped = false, false }()
			var run bool
			if req.Text, run = d.typedCommand(t); !run {
				a.schedule(req, nil, nil)
				return
			}
		}
		a.selectNext = d
		// As d.input does: a question the command asks replays it.
		f := func() error { return d.ed.Exec(req.Text) }
		d.lastInput = f
		err = f()
		if editor.IsPaused(err) {
			err = nil // a script waits for a ULP it ran
		}
		if d.asked != nil && d.asked.later == nil {
			d.asked.replay = f
		}
		d.openCommandDialogs(req.Text)
		if err != nil {
			reply(fail(err))
			return
		}
		a.schedule(req, nil, nil)
	case "wait":
		n := max(req.Frames, 1)
		a.apiWaiting = append(a.apiWaiting, apiPending{req: req, frame: a.frameNo + n})
	case "events":
		a.schedule(req, req.Events, nil)
	case "at", "hover":
		if d, err := a.apiDrawing(req.Window); err == nil {
			a.eventTarget = d
		}
		a.schedule(req, []string{fmt.Sprintf("at %g %g", req.X, req.Y)}, nil)
	case "px":
		a.schedule(req, []string{fmt.Sprintf("px %g %g", req.X, req.Y)}, nil)
	case "click":
		// A click at a world point (mm) of the drawing: mods held.
		if d, err := a.apiDrawing(req.Window); err == nil {
			a.eventTarget = d
		}
		b := req.Button
		if b == "" {
			b = "l"
		}
		var v []string
		for _, m := range req.Mods {
			v = append(v, "key "+m+" 1")
		}
		v = append(v, fmt.Sprintf("at %g %g", req.X, req.Y), "down "+b, "up "+b)
		for _, m := range req.Mods {
			v = append(v, "key "+m+" 0")
		}
		a.schedule(req, v, nil)
	case "drag":
		if d, err := a.apiDrawing(req.Window); err == nil {
			a.eventTarget = d
		}
		b := req.Button
		if b == "" {
			b = "l"
		}
		var v []string
		for _, m := range req.Mods {
			v = append(v, "key "+m+" 1")
		}
		v = append(v, fmt.Sprintf("at %g %g", req.X, req.Y), "down "+b)
		for i := 1; i <= 4; i++ {
			t := float64(i) / 4
			v = append(v, fmt.Sprintf("at %g %g", req.X+(req.X2-req.X)*t, req.Y+(req.Y2-req.Y)*t))
		}
		v = append(v, "up "+b)
		for _, m := range req.Mods {
			v = append(v, "key "+m+" 0")
		}
		a.schedule(req, v, nil)
	case "button":
		// A toolbar or palette button ("tb:GO", "MOVE") or a dialog
		// button ("dlg:OK").
		if _, ok := buttonCenter(req.Name); !ok {
			reply(fail(fmt.Errorf("no button %q on screen", req.Name)))
			return
		}
		a.schedule(req, []string{"button " + req.Name, "down l", "up l"}, nil)
	case "key":
		a.schedule(req, []string{"press " + req.Name}, nil)
	case "type":
		// The text as given: the verbs' parsing would drop repeated spaces.
		a.events = append(a.events, inputEvent{frame: a.frameNo + 1, verb: "type", text: req.Text})
		a.schedule(req, nil, nil)
	case "screenshot":
		// Saved after the next frame: path, path-1.png (window 1) ...
		a.shots = append(a.shots, req.Path)
		a.apiWaiting = append(a.apiWaiting, apiPending{req: req, frame: a.frameNo + 2, done: func() apiResponse {
			m, _ := filepath.Glob(strings.TrimSuffix(req.Path, filepath.Ext(req.Path)) + "*" + filepath.Ext(req.Path))
			return ok(m)
		}})
	case "canvas":
		// One drawing's canvas alone (no other window can cover it),
		// after the next frame.
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		path := req.Path
		a.apiWaiting = append(a.apiWaiting, apiPending{req: req, frame: a.frameNo + 2, done: func() apiResponse {
			img := d.canvas.Image()
			if img == nil {
				return fail(fmt.Errorf("the canvas has not been drawn"))
			}
			writePNG(path, img)
			return ok(path)
		}})
	case "properties_at":
		// INFO's Properties of the object at a point (mm).
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		h, found := d.ed.Pick(geom.Pt{X: req.X, Y: req.Y}, nil)
		if !found {
			reply(fail(fmt.Errorf("nothing at (%g %g)", req.X, req.Y)))
			return
		}
		reply(ok(propsResult(d, h.Ref)))
	case "properties":
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		r, found := d.ed.FindByName(req.Name)
		if !found {
			reply(fail(fmt.Errorf("%s not found", req.Name)))
			return
		}
		reply(ok(propsResult(d, r)))
	case "pins":
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		reply(ok(d.ed.PartPins(req.Name)))
	case "layers":
		d, err := a.apiDrawing(req.Window)
		if err != nil {
			reply(fail(err))
			return
		}
		var out []map[string]any
		for _, n := range d.layerNumbers() {
			l := d.canvas.Layers[n]
			out = append(out, map[string]any{"number": n, "name": l.Name, "color": l.Color, "fill": l.Fill, "visible": d.canvas.Visible[n], "active": l.Active})
		}
		reply(ok(out))
	case "quit":
		a.forceQuit = true
		a.be.SetShouldClose(true)
		reply(ok(nil))
	default:
		reply(fail(fmt.Errorf("unknown command %q", req.Cmd)))
	}
}

// apiState describes what is on screen.
func (a *app) apiState() map[string]any {
	var wins []map[string]any
	for _, t := range a.tabs {
		w := map[string]any{"title": a.windowTitle(t), "number": a.winNo[t], "dirty": t.dirty(), "path": t.path()}
		if d, ok := t.(*drawingTab); ok {
			e := d.ed
			w["kind"] = e.Kind.String()
			w["command"] = e.Active()
			w["layer"] = e.Layer
			w["status"] = d.status
			w["prompt"] = d.prompt()
			if d.asked != nil {
				w["question"] = d.asked.Text // the Warning's text
			} else if d.drcDlg != nil && d.drcDlg.plaus != "" {
				w["question"] = d.drcDlg.plaus // the DRC dialog's plausibility question
			}
			w["error"] = d.errMsg
			w["info"] = d.info
			if e.Kind == editor.Board {
				// The DRC errors held (a DRC's or Live DRC's) and whether a
				// Live DRC is under way.
				w["drc_errors"] = len(e.Errors())
				w["live_drc_busy"] = d.liveBusy
			}
			w["grid_mm"] = e.GridStep(false)
			w["unit"] = e.Unit()
			w["sheet"] = e.Sheet + 1
			w["group"] = len(e.Group)
			w["cursor"] = []float64{d.cursor.X, d.cursor.Y}
			if j := d.autoJob; j != nil {
				line, pct := j.progress()
				var vs []map[string]any
				for _, v := range j.job.Live.Variants() {
					vs = append(vs, map[string]any{"name": v.Name, "state": v.State.String(), "pass": v.Pass,
						"percent": v.Percent, "vias": v.Vias, "unrouted": v.Unrouted})
				}
				w["autorouter"] = map[string]any{"status": line, "percent": pct, "running": j.job.Running(), "variants": vs,
					"started": j.job.Started(), "evaluating": j.hidden, "retries": e.AutorouteRetries()}
			}
			var open []string
			for _, p := range []string{"ADD", "REPLACE", "Properties", "Visible Layers", "Grid", "Error", "Information", "Warning",
				"Autorouter Main Setup", "Routing Variants", "Name", "Value", "Text", "Invoke", "Main assembly variants", "Description", "Undo/Redo", "Update", "Script",
				"Edit", "Import", "Remove", "Rename", "Prefix", "Library Manager", "Global Attributes", "Select", "Net classes", "File locking",
				"Place Pads", "Place Smds", "Place Pins", "DRC"} {
				if d.dialogOpen(p) {
					open = append(open, p)
				}
			}
			w["dialogs"] = open
		}
		if c, ok := t.(*camTab); ok {
			w["kind"] = "cam"
			w["message"] = c.msg
			w["files"] = len(c.results)
			var open []string
			if c.ask != nil {
				open = append(open, c.ask.title)
			}
			if c.done != "" {
				open = append(open, camDone)
			}
			w["dialogs"] = open
		}
		wins = append(wins, w)
	}
	var buttons []string
	for _, b := range currentButtons() {
		if len(buttons) == 0 || buttons[len(buttons)-1] != b.Name {
			buttons = append(buttons, b.Name)
		}
	}
	io := imgui.CurrentIO()
	mouse := map[string]any{"x": io.MousePos().X, "y": io.MousePos().Y, "down": imgui.IsMouseDown(imgui.MouseButtonLeft)}
	if hw := imgui.CurrentContext().HoveredWindow(); hw != nil && hw.CData != nil {
		mouse["window"] = hw.Name()
	}
	return map[string]any{"frame": a.frameNo, "windows": wins, "buttons": buttons, "status": a.status,
		"closing": a.closing != nil, "mouse": mouse}
}

// dialogOpen reports whether a dialog of the drawing is up.
func (d *drawingTab) dialogOpen(name string) bool {
	switch name {
	case "ADD":
		return d.addDlg != nil && !d.addDlg.replace
	case "REPLACE":
		return d.addDlg != nil && d.addDlg.replace
	case "Properties":
		return d.a.propDlg != nil && d.a.propDlg.d == d
	case "Visible Layers":
		return d.layerDlg != nil
	case "Grid":
		return d.gridDlg != nil
	case "Error":
		return d.errMsg != ""
	case "Information":
		return d.info != ""
	case "Warning":
		return d.asked != nil || (d.drcDlg != nil && d.drcDlg.plaus != "")
	case "DRC":
		return d.drcDlg != nil
	case "Generate Design Block", "Modify Design block":
		return d.genBlock != nil && d.genBlock.title() == name
	case "Paste Design Block":
		return d.pasteBlock != nil
	case "Place Pads", "Place Smds", "Place Pins":
		return d.arrayDlg != nil && d.arrayDlg.title() == name
	case "File locking":
		return len(d.a.lockDlgs) > 0 && d.a.lockDlgs[0].d == d
	case "Autorouter Main Setup":
		return d.autoDlg != nil
	case "Routing Variants":
		return d.autoJob != nil && !d.autoJob.hidden
	case "Name", "Value", "Text":
		return d.promptDlg != nil && d.promptDlg.title == name
	case "Invoke":
		return d.invokeDlg != nil
	case "Description":
		return d.descDlg != nil
	case "Undo/Redo":
		return d.undoDlg != nil
	case "Update":
		return d.updateDlg != nil
	case "Script":
		return d.scriptDlg != nil
	case "Main assembly variants":
		return d.variantDlg != nil
	case "Edit":
		return d.libEditDlg != nil
	case "Remove", "Rename", "Prefix":
		return d.fieldDlg != nil && d.fieldDlg.title == name
	case "Library Manager":
		return d.libMgr != nil
	case "Select":
		return d.moduleDlg != nil
	case "Net classes":
		return d.classDlg != nil
	case "Global Attributes":
		return d.globalAttrDlg != nil
	}
	return false
}

func propsResult(d *drawingTab, r editor.Ref) map[string]any {
	var props []map[string]any
	for _, p := range d.ed.Properties(r) {
		props = append(props, map[string]any{"name": p.Name, "value": p.Value, "readonly": p.ReadOnly, "disabled": p.Disabled, "choices": p.Choices})
	}
	return map[string]any{"title": d.ed.PropertiesTitle(r), "properties": props, "attributes": d.ed.PropertyAttributes(r)}
}

// imguiWindows lists the imgui windows drawn in the last frame (dialogs,
// dropdowns, menus, tooltips), with the desktop window each is in.
func imguiWindows() []map[string]any {
	var out []map[string]any
	focus := ""
	if w := imgui.CurrentContext().NavWindow(); w != nil && w.CData != nil {
		focus = w.RootWindow().Name()
	}
	for _, w := range contextWindows() {
		if !w.WasActive() || w.Hidden() {
			continue
		}
		f := w.Flags()
		if f&imgui.WindowFlagsChildWindow != 0 && f&imgui.WindowFlagsPopup == 0 {
			continue
		}
		pos, size := w.Pos(), w.Size()
		var hwnd uintptr
		if vp := w.Viewport(); vp != nil && vp.CData != nil {
			v := vp.ImGuiViewport()
			hwnd = v.PlatformHandleRaw()
		}
		out = append(out, map[string]any{
			"name": windowKey(w.Name()), "x": pos.X, "y": pos.Y, "w": size.X, "h": size.Y,
			"popup": f&imgui.WindowFlagsPopup != 0, "modal": f&imgui.WindowFlagsModal != 0,
			"menu": f&imgui.WindowFlagsChildMenu != 0, "tooltip": f&imgui.WindowFlagsTooltip != 0,
			"focused": w.Name() == focus, "hwnd": hwnd,
		})
	}
	return out
}

// mainHwnd is the desktop window of the main viewport (the Control Panel).
func (a *app) mainHwnd() uintptr { return imgui.MainViewport().PlatformHandleRaw() }

// contextWindows are imgui's windows. cimgui-go's Context.Windows wraps
// the array of window pointers as if it held windows; its Data is the
// array itself.
func contextWindows() []*imgui.Window {
	v := imgui.CurrentContext().Windows()
	if v.Size == 0 || v.Data == nil {
		return nil
	}
	ptrs := unsafe.Slice((*unsafe.Pointer)(unsafe.Pointer(v.Data.CData)), v.Size)
	out := make([]*imgui.Window, len(ptrs))
	for i, p := range ptrs {
		out[i] = imgui.NewWindowFromC(p)
	}
	return out
}

// raiseViewport tells imgui that a desktop window came to the front, as it
// learns from the OS focus after a real click: imgui gives the mouse to the
// frontmost window under it, by these stamps. (On the hidden desktop no
// window gets the OS focus.)
func raiseViewport(hwnd uintptr) {
	ctx := imgui.CurrentContext()
	for _, w := range contextWindows() {
		if !w.WasActive() {
			continue
		}
		vp := w.Viewport()
		if vp == nil || vp.CData == nil {
			continue
		}
		if v := vp.ImGuiViewport(); v.PlatformHandleRaw() == hwnd {
			n := ctx.ViewportFocusedStampCount() + 1
			ctx.SetViewportFocusedStampCount(n)
			vp.SetLastFocusedStampCount(n)
			return
		}
	}
}
