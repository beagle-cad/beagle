package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"beagle/internal/winfo"
	"beagle/tools/refharness/eaglerun"
)

// ui runs Eagle on the hidden desktop and drives its windows with UI
// Automation, following a step file, to capture how Eagle's dialogs look
// and behave:
//
//	refharness ui -steps steps.txt -out dir [-timeout 120s] [-visible] -- <eagle.exe args...>
//
// -visible (or REFHARNESS_VISIBLE set) runs Eagle on the user's desktop
// and sends real input (SendInput) for mouse, key, hold, type and
// activate, and snap copies the screen: for what Eagle ignores when it is
// posted. Only on a desktop nobody is using.
//
// Steps, one per line ("#" starts a comment):
//
//	wait <title>                  the window to work on (by title or part of
//	                              it; waits up to 60 s)
//	windows                       list the open windows
//	winfo [file]                  each open window as a window: owner, on
//	                              top, active, enabled, frame (winfo.Info),
//	                              and how small the current one goes
//	closenew [file]               close the windows opened since mark (their
//	                              titles to file)
//	trynew                        waitnew, but none in 5 s skips the steps on it
//	mark, waitnew                 remember the open windows; work on the
//	                              next one that opens (any title)
//	dump <file>                   its controls (type, name, value, state, place)
//	menudump <file>               the items of the open popup menus (a
//	                              checked one "checked")
//	popupsnap <name>              a picture of each untitled window (a
//	                              popup menu): name-1.png and on
//	menuclick <item>              a click on an item of an open popup menu
//	tabs <prefix>                 each tab: <prefix>-<tab>.txt and .png
//	snap <file.png>               a picture of it
//	select|invoke|toggle|expand|collapse <control>
//	set <control> = <text>        a field's text
//	click <control>               a posted left click on it
//	rclick, dclick <control>      a right click, a double click
//	activate                      make the window the active one (for keys)
//	type <text>                   characters to the focused control
//	hold alt|ctrl|shift, release  a modifier held down across steps
//	key enter|esc|tab|delete|backspace|up|down|left|right|home|end|space
//	sleep <ms>
//	close                         close the window
//
// A control is "Name", "Type:Name" (Type as in dumps: TabItem, Button,
// CheckBox, Edit, ...) or either followed by "#n" for the n-th match;
// "id=X" for the name is the automation id (alone: a Button's or a
// SplitButton's, "id=1" a system file dialog's Open or Save).
func ui(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	stepsFile := fs.String("steps", "", "step file")
	out := fs.String("out", ".", "directory for dumps and pictures")
	timeout := fs.Duration("timeout", 120*time.Second, "kill Eagle after this long")
	visible := fs.Bool("visible", os.Getenv("REFHARNESS_VISIBLE") != "", "run on the visible desktop with real input")
	fs.Parse(args)
	eaglerun.Visible = *visible
	b, err := os.ReadFile(*stepsFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.MkdirAll(*out, 0o755)
	var steps []string
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
			steps = append(steps, l)
		}
	}
	eaglerun.Driver = func(desk uintptr, pid uint32) error {
		return drive(desk, pid, steps, *out)
	}
	res, err := eaglerun.Run("eagle.exe", fs.Args(), *timeout)
	if res != nil {
		fmt.Printf("elapsed=%s\n", res.Elapsed.Round(time.Millisecond))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func drive(desk uintptr, pid uint32, steps []string, out string) error {
	u, err := eaglerun.NewUIA(desk)
	if err != nil {
		return err
	}
	var hwnd uintptr
	var title string
	marked := map[uintptr]bool{}
	// The keys held down by "hold" steps, released by "release".
	var released []func()
	// The last place of each "largest:Type" control, for mouse steps while
	// UI Automation cannot list Eagle's controls (FindAll fails with a
	// mouse button held or a popup menu open, for seconds).
	largest := map[string]eaglerun.Control{}
	skipping := false // trynew found no window: skip its steps
	for _, st := range steps {
		verb, arg, _ := strings.Cut(st, " ")
		arg = strings.TrimSpace(arg)
		fmt.Println(">", st)
		if skipping && verb != "wait" && verb != "sleep" && verb != "mark" && verb != "closenew" && verb != "windows" {
			continue
		}
		if verb != "wait" && verb != "sleep" && verb != "windows" && verb != "mark" && verb != "waitnew" && verb != "trynew" && verb != "menudump" && verb != "popupsnap" && verb != "menuclick" && verb != "closenew" && hwnd == 0 {
			return fmt.Errorf("%s: no window (wait first)", st)
		}
		switch verb {
		case "wait":
			skipping = false
			hwnd = 0
			for end := time.Now().Add(60 * time.Second); time.Now().Before(end) && hwnd == 0; time.Sleep(250 * time.Millisecond) {
				for _, w := range eaglerun.Windows(desk, pid) {
					if w.Title == arg || strings.Contains(w.Title, arg) {
						hwnd, title = w.Hwnd, w.Title
					}
				}
			}
			if hwnd == 0 {
				var have []string
				for _, w := range eaglerun.Windows(desk, pid) {
					have = append(have, w.Title)
				}
				return fmt.Errorf("no window %q (windows: %q)", arg, have)
			}
			time.Sleep(700 * time.Millisecond) // let it lay out
		case "menudump":
			cs, err := u.MenuControls()
			if err != nil {
				failedDump(filepath.Join(out, arg), "", err)
				continue
			}
			var sb strings.Builder
			for _, c := range cs {
				sb.WriteString(c.String() + "\n")
			}
			eaglerun.ReleaseControls(cs)
			if err := os.WriteFile(filepath.Join(out, arg), []byte(sb.String()), 0o644); err != nil {
				return err
			}
		case "menuclick":
			// menuclick <item>: a click on an item of the open popup menu
			// (real input with -visible).
			cs, err := u.MenuControls()
			if err != nil {
				return fmt.Errorf("%s: %w", st, err)
			}
			c, err := findControl(cs, arg)
			if err == nil {
				if eaglerun.Visible {
					err = c.RealMouse(hwnd, "click", 0.5, 0.5)
				} else {
					c.Click(hwnd)
				}
			}
			eaglerun.ReleaseControls(cs)
			if err != nil {
				return fmt.Errorf("%s: %w", st, err)
			}
			time.Sleep(500 * time.Millisecond)
		case "dump":
			if err := dumpWindow(u, hwnd, title, filepath.Join(out, arg)); err != nil {
				failedDump(filepath.Join(out, arg), title, err)
			}
		case "snap":
			if eaglerun.Visible {
				// What the screen shows (the OpenGL canvas included).
				if err := eaglerun.Foreground(hwnd); err != nil {
					return err
				}
				time.Sleep(200 * time.Millisecond)
				if err := eaglerun.ScreenSnapshot(hwnd, filepath.Join(out, arg)); err != nil {
					return err
				}
				continue
			}
			if err := eaglerun.Snapshot(hwnd, filepath.Join(out, arg)); err != nil {
				return err
			}
		case "select", "invoke", "toggle", "expand", "collapse", "set", "click", "rclick", "dclick":
			name, value := arg, ""
			if verb == "set" {
				n, v, ok := strings.Cut(arg, "=")
				if !ok {
					return fmt.Errorf("%s: set needs control = text", st)
				}
				name, value = strings.TrimSpace(n), strings.TrimSpace(v)
			}
			cs, err := u.Controls(hwnd)
			if err != nil {
				return err
			}
			c, err := findControl(cs, name)
			if err == nil {
				switch verb {
				case "click":
					c.Click(hwnd)
				case "rclick":
					c.RightClick(hwnd)
				case "dclick":
					c.DoubleClick(hwnd)
				default:
					err = c.Act(verb, value)
				}
			}
			eaglerun.ReleaseControls(cs)
			if err != nil {
				return fmt.Errorf("%s: %w", st, err)
			}
			time.Sleep(500 * time.Millisecond)
		case "waitdone":
			// waitdone SECONDS: until no list item reads "waiting" or
			// "running" (the autorouter's variants), at most that long.
			secs, _ := strconv.Atoi(arg)
			end := time.Now().Add(time.Duration(secs) * time.Second)
			for {
				cs, err := u.Controls(hwnd)
				if err != nil {
					return err
				}
				busy, items := false, 0
				for _, c := range cs {
					if c.Type == "ListItem" {
						items++
						if strings.Contains(c.Name, " waiting") || strings.Contains(c.Name, " running") {
							busy = true
						}
					}
				}
				eaglerun.ReleaseControls(cs)
				if (!busy && items > 0) || time.Now().After(end) {
					break
				}
				time.Sleep(2 * time.Second)
			}
		case "mouse":
			// mouse [shift+|ctrl+|alt+]move|wheelup|wheeldown|drag|rdrag|mdrag|down|up|rdown|rup|mdown|mup|click|dclick|rclick|mclick SPEC FX FY: at a point of
			// a control (FX, FY: fractions of its size); SPEC "largest:Type"
			// is the largest control of a type (Eagle's canvas: largest:Custom).
			f := strings.Fields(arg)
			if len(f) > 4 {
				// A control name with spaces.
				f = []string{f[0], strings.Join(f[1:len(f)-2], " "), f[len(f)-2], f[len(f)-1]}
			}
			if len(f) != 4 {
				return fmt.Errorf("%s: mouse what control fx fy", st)
			}
			fx, err1 := strconv.ParseFloat(f[2], 64)
			fy, err2 := strconv.ParseFloat(f[3], 64)
			if err1 != nil || err2 != nil {
				return fmt.Errorf("%s: bad fractions", st)
			}
			key := fmt.Sprint(hwnd, f[1])
			cs, err := u.Controls(hwnd)
			if err != nil {
				last, ok := largest[key]
				if !ok {
					return err
				}
				fmt.Println("  (controls unavailable, last place:", err, ")")
				if eaglerun.Visible {
					if err := last.RealMouse(hwnd, f[0], fx, fy); err != nil {
						return err
					}
				} else {
					last.Mouse(hwnd, f[0], fx, fy)
				}
				time.Sleep(300 * time.Millisecond)
				continue
			}
			var c *eaglerun.Control
			if t, ok := strings.CutPrefix(f[1], "canvas:"); ok {
				// The largest control of a type with a horizontal scroll
				// bar along its bottom: the drawing's canvas also where a
				// larger pane is beside it (the library editor's
				// Description).
				for _, x := range cs {
					if x.Type != t || (c != nil && x.W*x.H <= c.W*c.H) {
						continue
					}
					for _, sb := range cs {
						if sb.Type == "ScrollBar" && sb.W > sb.H && sb.X >= x.X-2 && sb.X+sb.W <= x.X+x.W+2 &&
							abs(sb.Y+sb.H-(x.Y+x.H)) <= 2 {
							c = x
							break
						}
					}
				}
				if c == nil {
					err = fmt.Errorf("no %s with a scroll bar", t)
				} else {
					largest[key] = eaglerun.Control{Type: c.Type, X: c.X, Y: c.Y, W: c.W, H: c.H}
				}
			} else if t, ok := strings.CutPrefix(f[1], "largest:"); ok {
				for _, x := range cs {
					if x.Type == t && (c == nil || x.W*x.H > c.W*c.H) {
						c = x
					}
				}
				if c == nil {
					err = fmt.Errorf("no control of type %s", t)
				} else {
					largest[key] = eaglerun.Control{Type: c.Type, X: c.X, Y: c.Y, W: c.W, H: c.H}
				}
			} else {
				c, err = findControl(cs, f[1])
			}
			if err == nil {
				if eaglerun.Visible {
					err = c.RealMouse(hwnd, f[0], fx, fy)
				} else {
					c.Mouse(hwnd, f[0], fx, fy)
				}
			}
			eaglerun.ReleaseControls(cs)
			if err != nil {
				return fmt.Errorf("%s: %w", st, err)
			}
			time.Sleep(300 * time.Millisecond)
		case "tabs":
			// Each tab in turn: a click, then its controls and picture.
			cs, err := u.Controls(hwnd)
			if err != nil {
				return err
			}
			var tabs []string
			for _, c := range cs {
				if c.Type == "TabItem" {
					tabs = append(tabs, c.Name)
				}
			}
			eaglerun.ReleaseControls(cs)
			for _, t := range tabs {
				cs, err := u.Controls(hwnd)
				if err != nil {
					return err
				}
				c, err := findControl(cs, "TabItem:"+t)
				if err == nil {
					c.Click(hwnd)
				}
				eaglerun.ReleaseControls(cs)
				if err != nil {
					return err
				}
				time.Sleep(700 * time.Millisecond)
				name := arg + "-" + strings.NewReplacer(" ", "_", "/", "_", "&", "").Replace(t)
				if err := dumpWindow(u, hwnd, title, filepath.Join(out, name+".txt")); err != nil {
					return err
				}
				if err := eaglerun.Snapshot(hwnd, filepath.Join(out, name+".png")); err != nil {
					return err
				}
			}
		case "mark":
			// The windows open now; waitnew takes the next one.
			marked = map[uintptr]bool{}
			for _, w := range eaglerun.Windows(desk, pid) {
				marked[w.Hwnd] = true
			}
		case "trynew":
			// Like waitnew, but no window within 5 s is no error: the
			// steps on it are skipped until the next wait.
			hwnd = 0
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && hwnd == 0; time.Sleep(250 * time.Millisecond) {
				for _, w := range eaglerun.Windows(desk, pid) {
					if !marked[w.Hwnd] && w.Title != "Sign in" {
						hwnd, title = w.Hwnd, w.Title
					}
				}
			}
			if hwnd == 0 {
				fmt.Println("  no new window")
				skipping = true
				continue
			}
			fmt.Printf("  new window: %q\n", title)
			time.Sleep(700 * time.Millisecond)
		case "waitnew":
			hwnd = 0
			for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && hwnd == 0; time.Sleep(250 * time.Millisecond) {
				for _, w := range eaglerun.Windows(desk, pid) {
					if !marked[w.Hwnd] && w.Title != "Sign in" {
						hwnd, title = w.Hwnd, w.Title
					}
				}
			}
			if hwnd == 0 {
				return fmt.Errorf("%s: no new window", st)
			}
			fmt.Printf("  new window: %q\n", title)
			time.Sleep(700 * time.Millisecond)
		case "closenew":
			// Close the windows opened since mark (a dialog a tool opened),
			// noting their titles; the work goes on in the window before.
			var closed []string
			for _, w := range eaglerun.Windows(desk, pid) {
				if !marked[w.Hwnd] && w.Title != "Sign in" {
					closed = append(closed, w.Title)
					eaglerun.CloseWindow(w.Hwnd)
				}
			}
			if len(closed) > 0 {
				fmt.Printf("  closed: %q\n", closed)
				if arg != "" {
					os.WriteFile(filepath.Join(out, arg), []byte(strings.Join(closed, "\n")+"\n"), 0o644)
				}
				time.Sleep(500 * time.Millisecond)
			}
		case "popupsnap":
			// popupsnap NAME: a picture of each untitled window open (a
			// popup menu, which snap of the window behind it misses),
			// NAME-1.png and on.
			n := 0
			for _, w := range eaglerun.Windows(desk, pid) {
				if w.Title == "" {
					n++
					if err := eaglerun.Snapshot(w.Hwnd, filepath.Join(out, fmt.Sprintf("%s-%d.png", arg, n))); err != nil {
						fmt.Println("  popupsnap:", err)
					}
				}
			}
		case "winfo":
			var lines []string
			for _, w := range eaglerun.Windows(desk, pid) {
				lines = append(lines, winfo.Info(w.Hwnd).String())
			}
			if hwnd != 0 {
				sw, sh := winfo.Smallest(hwnd)
				lines = append(lines, fmt.Sprintf("smallest %q: %dx%d", title, sw, sh))
			}
			fmt.Println("  " + strings.Join(lines, "\n  "))
			if arg != "" {
				os.WriteFile(filepath.Join(out, arg), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
			}
		case "windows":
			var have []string
			for _, w := range eaglerun.Windows(desk, pid) {
				have = append(have, w.Title)
			}
			fmt.Printf("  windows: %q\n", have)
		case "activate":
			if eaglerun.Visible {
				if err := eaglerun.Foreground(hwnd); err != nil {
					return err
				}
				continue
			}
			eaglerun.Activate(hwnd)
			time.Sleep(300 * time.Millisecond)
		case "key":
			if eaglerun.Visible {
				if err := eaglerun.RealKey(hwnd, arg); err != nil {
					return err
				}
				time.Sleep(500 * time.Millisecond)
				continue
			}
			if err := eaglerun.Key(hwnd, arg); err != nil {
				return err
			}
			time.Sleep(500 * time.Millisecond)
		case "hold":
			// hold alt|ctrl|shift: the key goes down and stays down (in the
			// keyboard state Qt reads) until release.
			hold := eaglerun.Hold
			if eaglerun.Visible {
				hold = eaglerun.RealHold
			}
			r, err := hold(hwnd, arg)
			if err != nil {
				return err
			}
			released = append(released, r)
			time.Sleep(300 * time.Millisecond)
		case "release":
			for _, r := range released {
				r()
			}
			released = nil
			time.Sleep(300 * time.Millisecond)
		case "type":
			if eaglerun.Visible {
				if err := eaglerun.RealType(hwnd, arg); err != nil {
					return err
				}
				time.Sleep(300 * time.Millisecond)
				continue
			}
			eaglerun.Type(hwnd, arg)
			time.Sleep(300 * time.Millisecond)
		case "sleep":
			ms, _ := strconv.Atoi(arg)
			time.Sleep(time.Duration(ms) * time.Millisecond)
		case "resize":
			// resize X Y W H: the window's place and size, frame included.
			var x, y, w, h int
			if _, err := fmt.Sscan(arg, &x, &y, &w, &h); err != nil {
				return fmt.Errorf("%s: resize x y w h", st)
			}
			eaglerun.MoveWindow(hwnd, x, y, w, h)
			time.Sleep(800 * time.Millisecond)
		case "close":
			eaglerun.CloseWindow(hwnd)
			hwnd = 0
			time.Sleep(500 * time.Millisecond)
		default:
			return fmt.Errorf("unknown step %q", st)
		}
	}
	return nil
}

// failedDump records a dump UI Automation could not take, and the steps
// go on, so that one failure does not end a whole capture batch.
func failedDump(path, title string, err error) {
	fmt.Println("  dump failed:", err)
	os.WriteFile(path, []byte(fmt.Sprintf("window %q\nerror: %v\n", title, err)), 0o644)
}

// dumpWindow writes a window's controls to a file.
func dumpWindow(u *eaglerun.UIA, hwnd uintptr, title, path string) error {
	cs, err := u.Controls(hwnd)
	if err != nil {
		return err
	}
	defer eaglerun.ReleaseControls(cs)
	var sb strings.Builder
	fmt.Fprintf(&sb, "window %q\n", title)
	for _, c := range cs {
		sb.WriteString(c.String() + "\n")
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

// findControl finds "Name", "Type:Name", with "#n" for the n-th match.
func findControl(cs []*eaglerun.Control, spec string) (*eaglerun.Control, error) {
	nth := 1
	if i := strings.LastIndex(spec, "#"); i > 0 {
		if n, err := strconv.Atoi(spec[i+1:]); err == nil {
			spec, nth = spec[:i], n
		}
	}
	typ, name := "", spec
	if t, n, ok := strings.Cut(spec, ":"); ok && !strings.Contains(t, " ") {
		typ, name = t, n
	}
	if label, ok := strings.CutPrefix(name, "rightof:"); ok {
		// "Edit:rightof:Expression:": the nearest control of the type
		// right of a label and level with it (an unnamed field).
		var l, best *eaglerun.Control
		for _, c := range cs {
			if c.Type == "Text" && (c.Name == label || strings.HasPrefix(c.Name, label+" ")) {
				l = c
				break
			}
		}
		if l == nil {
			return nil, fmt.Errorf("no label %q", label)
		}
		for _, c := range cs {
			if c.Type == typ && c.X > l.X && abs(c.Y-l.Y) <= 6 && (best == nil || c.X < best.X) {
				best = c
			}
		}
		if best == nil {
			return nil, fmt.Errorf("no %s right of %q", typ, label)
		}
		return best, nil
	}
	k := 0
	for _, c := range cs {
		// Names may end with the shortcut ("OK Enter").
		named := c.Name == name || strings.HasPrefix(c.Name, name+" ")
		if id, ok := strings.CutPrefix(name, "id="); ok {
			// By automation id ("id=1": a system file dialog's Open or Save,
			// a Button or a SplitButton by the dialog's style).
			named = c.ID == id && (typ != "" || c.Type == "Button" || c.Type == "SplitButton")
		}
		if named && (typ == "" || c.Type == typ) {
			if k++; k == nth {
				return c, nil
			}
		}
	}
	return nil, fmt.Errorf("no control %q", spec)
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
