package dlg

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"beagle/internal/ulp"
)

// runULP runs ULP source with a scripted UI and returns what it printed.
func runULP(t *testing.T, src string, steps ...Step) (string, *Scripted, error) {
	t.Helper()
	ui := NewScripted(steps...)
	ui.Timeout = 5 * time.Second
	out, err := runWith(t, src, ui, nil)
	if e := ui.Err(); e != nil {
		t.Errorf("script: %v", e)
	}
	if n := ui.Left(); n != 0 {
		t.Errorf("%d steps not used; windows: %q", n, ui.Log())
	}
	return out, ui, err
}

func runWith(t *testing.T, src string, ui UI, setup func(*ulp.Interp)) (string, error) {
	t.Helper()
	prog, err := ulp.Parse("test.ulp", src, ulp.Options{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	in := ulp.NewInterp(prog, nil)
	var out strings.Builder
	in.Stdout = &out
	Install(in, ui)
	if setup != nil {
		setup(in)
	}
	done := make(chan error, 1)
	go func() {
		_, err := in.Run([]string{"test.ulp"})
		done <- err
	}()
	select {
	case err := <-done:
		return out.String(), err
	case <-time.After(20 * time.Second):
		t.Fatal("the ULP did not end")
	}
	return "", nil
}

func TestHello(t *testing.T) {
	out, ui, err := runULP(t, `
int Result = dlgDialog("Hello") {
   dlgLabel("Hello world");
   dlgPushButton("+OK") dlgAccept();
   };
printf("%d", Result);`, func(d *Driver) {
		if b := d.W.Dialog.DefaultButton(); b == nil || b.Text != "OK" {
			t.Errorf("default button %+v", b)
		}
		if got := d.Value(d.Nth(Label, 0)).Str; got != "Hello world" {
			t.Errorf("label %q", got)
		}
		d.Click("OK")
	})
	if err != nil || out != "1" {
		t.Fatalf("got %q, %v", out, err)
	}
	if got := ui.Log(); !reflect.DeepEqual(got, []string{"dialog: Hello"}) {
		t.Errorf("log %q", got)
	}
}

// The reference's complete example: radio button groups, a string edit
// with a Browse button opening a file dialog, a grid.
func TestCompleteExample(t *testing.T) {
	src := `
int hor = 1;
int ver = 1;
string fileName;
int Result = dlgDialog("Enter Parameters") {
   dlgHBoxLayout {
       dlgStretch(1);
       dlgLabel("This is a simple dialog");
       dlgStretch(1);
       }
   dlgHBoxLayout {
       dlgGroup("Horizontal") {
          dlgRadioButton("&Top", hor);
          dlgRadioButton("&Center", hor);
          dlgRadioButton("&Bottom", hor);
          }
       dlgGroup("Vertical") {
          dlgRadioButton("&Left", ver);
          dlgRadioButton("C&enter", ver);
          dlgRadioButton("&Right", ver);
          }
       }
   dlgHBoxLayout {
       dlgLabel("File &name:");
       dlgStringEdit(fileName);
       dlgPushButton("Bro&wse") {
          fileName = dlgFileOpen("Select a file", fileName, "Boards (*.brd);;All (*)");
          }
       }
   dlgGridLayout {
       dlgCell(0, 0) dlgLabel("Row 0/Col 0");
       dlgCell(1, 0) dlgLabel("Row 1/Col 0");
       dlgCell(0, 1) dlgLabel("Row 0/Col 1");
       dlgCell(1, 1, 2, 3) dlgLabel("Row 1/Col 1");
       }
   dlgSpacing(10);
   dlgHBoxLayout {
       dlgStretch(1);
       dlgPushButton("+OK") dlgAccept();
       dlgPushButton("Cancel") dlgReject();
       }
   };
printf("%d %d %d %s", Result, hor, ver, fileName);`
	out, ui, err := runULP(t, src, func(d *Driver) {
		top := d.Widget("Top")
		if top == nil || top.Accel != 't' || top.Index != 0 {
			t.Fatalf("Top %+v", top)
		}
		bottom, right := d.Widget("Bottom"), d.Widget("Right")
		if bottom.Index != 2 || right.Index != 2 || bottom.Group == right.Group {
			t.Errorf("radio groups: %+v %+v", bottom, right)
		}
		if v := d.Value("Center").Int; v != 1 {
			t.Errorf("initial radio %d", v)
		}
		cell := d.W.Dialog.Find(func(w *Widget) bool { return w.Kind == Cell && w.Row2 == 2 })
		if cell == nil || cell.Row != 1 || cell.Col != 1 || cell.Col2 != 3 {
			t.Errorf("spanning cell %+v", cell)
		}
		d.Choose("Bottom")
		d.Choose("Left")
		d.SetText("File name:", "typed.brd")
		d.Click("Browse")
		if got := d.Value("File name:").Str; got != "/tmp/chosen.brd" {
			t.Errorf("after Browse: %q", got)
		}
		d.Click("OK")
	}, func(d *Driver) {
		f := d.W.File
		if f.Kind != FileOpen || f.Start != "typed.brd" || len(f.Filters()) != 2 || f.Filters()[0].Patterns[0] != "*.brd" {
			t.Errorf("file request %+v %+v", f, f.Filters())
		}
		d.File("/tmp/chosen.brd")
	})
	if err != nil || out != "1 2 0 /tmp/chosen.brd" {
		t.Fatalf("got %q, %v", out, err)
	}
	if got := ui.Log(); len(got) != 2 || got[1] != "file: Select a file" {
		t.Errorf("log %q", got)
	}
}

// dlgReject and closing restore the variables; closing without a cancel
// button returns -1.
func TestRejectAndClose(t *testing.T) {
	src := `
int Number = 1;
real r = 2.5;
string s = "abc";
int Result = dlgDialog("Test") {
   dlgIntEdit(Number, 0, 10);
   dlgRealEdit(r, 0.0, 5.0);
   dlgStringEdit(s);
   dlgPushButton("+OK") dlgAccept(42);
   dlgPushButton("Cancel") dlgReject();
   };
printf("%d %d %.1f %s|", Result, Number, r, s);
Result = dlgDialog("Test") {
   dlgIntEdit(Number, 0, 10);
   dlgPushButton("+OK") dlgAccept(42);
   };
printf("%d %d|", Result, Number);
Result = dlgDialog("Test") {
   dlgIntEdit(Number, 0, 10);
   dlgRealEdit(r, 0.0, 5.0);
   dlgPushButton("+OK") dlgAccept(42);
   };
printf("%d %d %.1f", Result, Number, r);`
	out, _, err := runULP(t, src, func(d *Driver) {
		d.SetInt(d.Nth(IntEdit, 0), 7)
		d.SetReal(d.Nth(RealEdit, 0), 3)
		d.SetText(d.Nth(StringEdit, 0), "xyz")
		d.Click("Cancel")
	}, func(d *Driver) {
		d.SetInt(d.Nth(IntEdit, 0), 7)
		d.Close()
	}, func(d *Driver) {
		d.SetInt(d.Nth(IntEdit, 0), 99) // limited to 10
		d.SetReal(d.Nth(RealEdit, 0), -1)
		d.Click("OK")
	})
	if err != nil || out != "0 1 2.5 abc|-1 1|42 10 0.0" {
		t.Fatalf("got %q, %v", out, err)
	}
}

// A cancel button asking for confirmation: closing the dialog clicks it,
// and the dialog stays when the answer is No.
func TestCancelConfirm(t *testing.T) {
	src := `
int n = 0;
int Result = dlgDialog("Confirm") {
   dlgSpinBox(n, 0, 9);
   dlgPushButton("+&Accept") dlgAccept();
   dlgPushButton("-Cancel") { if (dlgMessageBox("!Are you sure?", "&Yes", "&No") == 0) dlgReject(-5); }
   };
printf("%d %d", Result, n);`
	out, ui, err := runULP(t, src, func(d *Driver) {
		d.SetInt(d.Nth(SpinBox, 0), 4)
		d.Close()
		if d.W.Closed() {
			t.Fatal("closed although the answer was No")
		}
		if v := d.Value(d.Nth(SpinBox, 0)).Int; v != 4 {
			t.Errorf("value after No: %d", v)
		}
		d.Close()
	}, func(d *Driver) {
		m := d.W.Message
		if m.Icon != Warning || m.Text != "Are you sure?" || m.Default != 0 || m.Cancel != 1 || m.Buttons[0].Accel != 'y' {
			t.Errorf("message %+v", m)
		}
		d.AnswerButton("No")
	}, func(d *Driver) {
		d.AnswerButton("Yes")
	})
	if err != nil || out != "-5 0" {
		t.Fatalf("got %q, %v", out, err)
	}
	if got := ui.Log(); len(got) != 3 || got[1] != "message: Are you sure? [Yes|No]" {
		t.Errorf("log %q", got)
	}
}

// dlgRedisplay shows a label with Update while the statement runs;
// dlgReset gives the objects their first values back.
func TestRedisplayReset(t *testing.T) {
	src := `
string Status = "Idle";
int Number = 1;
string Fixed = "fixed";
int Result = dlgDialog("Test") {
   dlgLabel(Status, 1);
   dlgLabel(Fixed);
   dlgIntEdit(Number);
   dlgPushButton("+OK") dlgAccept(42);
   dlgPushButton("Run") {
      Status = "Running...";
      Fixed = "changed";
      dlgRedisplay();
      dlgMessageBox("Look");
      Number = 5;
      Status = "Finished.";
      }
   dlgPushButton("Reset") dlgReset();
   };
printf("%d %d %s", Result, Number, Status);`
	var outer *Window
	var label *Widget
	out, _, err := runULP(t, src, func(d *Driver) {
		outer, label = d.W, d.Nth(Label, 0)
		if !label.Update {
			t.Error("label without update")
		}
		d.Click("Run")
		if v := d.Value(label).Str; v != "Finished." {
			t.Errorf("label after Run %q", v)
		}
		if v := d.Value(d.Nth(Label, 1)).Str; v != "fixed" {
			t.Errorf("label without update shows %q", v)
		}
		if v := d.Value(d.Nth(IntEdit, 0)).Int; v != 5 {
			t.Errorf("after Run %d", v)
		}
		d.SetInt(d.Nth(IntEdit, 0), 8)
		d.Click("Reset")
		if v := d.Value(d.Nth(IntEdit, 0)).Int; v != 1 {
			t.Errorf("after Reset %d", v)
		}
		d.Click("OK")
	}, func(d *Driver) {
		// The message box of the statement: the dialog under it shows
		// what dlgRedisplay published, and takes no input.
		vals, _, busy := outer.Values()
		if vals[label.ID].Str != "Running..." || !busy {
			t.Errorf("redisplayed %q busy %v", vals[label.ID].Str, busy)
		}
		d.Answer(0)
	})
	if err != nil || out != "42 1 Finished." {
		t.Fatalf("got %q, %v", out, err)
	}
}

// A list view whose statement asks dlgSelectionChanged (as the shipped
// ULPs do): it runs for the initial selection, for each new selection,
// and for a double click.
func TestListViewSelection(t *testing.T) {
	src := `
string Colors[] = { "red\tThe color RED", "green\tThe color GREEN", "blue\tThe color BLUE" };
int Selected = 0;
int sort = 1;
string MyColor;
int changes = 0;
void show() { MyColor = Colors[Selected]; changes++; }
int Result = dlgDialog("Colors") {
   dlgLabel(MyColor, 1);
   dlgListView("Name\tDescription", Colors, Selected, sort) {
      if (dlgSelectionChanged())
         show();
      else
         dlgMessageBox("You have chosen " + Colors[Selected]);
      }
   dlgPushButton("-Close") dlgReject(3);
   };
printf("%d %d %d %d %s", Result, Selected, sort, changes, MyColor);`
	out, ui, err := runULP(t, src, func(d *Driver) {
		lv := d.Nth(ListView, 0)
		if !lv.SelAction || !lv.Action {
			t.Errorf("list view %+v", lv)
		}
		v := d.Value(lv)
		if !reflect.DeepEqual(v.Headers, []string{"Name", "Description"}) || len(v.Rows) != 3 || v.Rows[2].Cols[1] != "The color BLUE" {
			t.Errorf("list %+v", v)
		}
		if got := SortRows(v.Rows, 1, false); got[0].Index != 2 || got[2].Index != 0 {
			t.Errorf("sorted %+v", got)
		}
		if s := d.Value(d.Nth(Label, 0)).Str; s != "red\tThe color RED" {
			t.Errorf("initial selection: %q", s)
		}
		d.Select(lv, 2)
		if s := d.Value(d.Nth(Label, 0)).Str; s != "blue\tThe color BLUE" {
			t.Errorf("after select: %q", s)
		}
		d.SetSort(lv, -2)
		d.Activate(lv, 1)
		d.Click("Close")
	}, func(d *Driver) {
		if d.W.Message.Text != "You have chosen green\tThe color GREEN" {
			t.Errorf("message %q", d.W.Message.Text)
		}
		d.Answer(0)
	})
	// dlgReject restores Selected and sort.
	if err != nil || out != "3 0 1 3 green\tThe color GREEN" {
		t.Fatalf("got %q, %v", out, err)
	}
	if len(ui.Log()) != 2 {
		t.Errorf("log %q", ui.Log())
	}
}

// An empty header takes the first entry; -2 selects the first line in the
// sort order; a numeric string array sorts alphanumerically.
func TestListViewHeaderFromArray(t *testing.T) {
	src := `
numeric string Parts[] = { "Name\tValue", "R10\t1k", "R2\t10k", "R1\t4k7" };
int sel = -2;
dlgDialog("Parts") {
   dlgListView("", Parts, sel);
   dlgPushButton("+OK") dlgAccept();
   };
printf("%d", sel);`
	out, _, err := runULP(t, src, func(d *Driver) {
		v := d.Value(d.Nth(ListView, 0))
		if v.Headers[1] != "Value" || len(v.Rows) != 3 || v.Rows[0].Index != 1 || !v.Numeric {
			t.Errorf("list %+v", v)
		}
		if got := SortRows(v.Rows, 1, true); got[0].Cols[0] != "R1" || got[1].Cols[0] != "R2" || got[2].Cols[0] != "R10" {
			t.Errorf("sorted %+v", got)
		}
		d.Click("OK")
	})
	if err != nil || out != "3" {
		t.Fatalf("got %q, %v", out, err)
	}
}

// Tab pages built in a loop with check boxes bound to array elements, a
// combo box with a statement, radio buttons in a group, a string edit with
// a history and a text edit.
func TestTabsComboHistory(t *testing.T) {
	src := `
int TabNr = 0;
int Check[];
string Colors[] = { "red", "green", "blue", "", "never" };
int color = 7;
string picked;
int align = 1;
string Name = "Linus";
string History[] = { "Ada", "Linus" };
string Text = "line 1   \nline 2\t\n\n\n";
int Result = dlgDialog("Tabs") {
   dlgTabWidget(TabNr) {
      for (int i = 0; i < 3; i++) {
         string s;
         sprintf(s, "%d", i);
         dlgTabPage("Tab &" + s) {
            dlgLabel("This is page " + s);
            dlgCheckBox("Check " + s, Check[i]) printf("toggled %d=%d;", TabNr, Check[TabNr]);
            }
         }
      }
   dlgComboBox(Colors, color) picked = Colors[color];
   dlgGroup("Alignment") {
      dlgRadioButton("&Top", align);
      dlgRadioButton("&Center", align) printf("center;");
      dlgRadioButton("&Bottom", align);
      }
   dlgHBoxLayout {
      dlgLabel("&Name:");
      dlgStringEdit(Name, History, 2);
      }
   dlgTextEdit(Text);
   dlgPushButton("+OK") dlgAccept();
   };
printf("%d %d %d%d%d %d %s %d %s %s,%s,%d [%s]", Result, TabNr, Check[0], Check[1], Check[2], color, picked, align,
   Name, History[0], History[1], strlen(History[2]), Text);`
	out, _, err := runULP(t, src, func(d *Driver) {
		pages := 0
		for _, w := range d.W.Dialog.Widgets {
			if w.Kind == TabPage {
				pages++
				if w.Parent.Kind != TabWidget {
					t.Errorf("tab page in %v", w.Parent.Kind)
				}
			}
		}
		if pages != 3 || d.Widget("Tab 2").Accel != '2' {
			t.Errorf("%d pages", pages)
		}
		combo := d.Nth(ComboBox, 0)
		if v := d.Value(combo); v.Int != 0 || len(v.Items) != 3 {
			t.Errorf("combo %+v", v)
		}
		if v := d.Value("Name:"); v.Str != "Linus" || len(v.History) != 2 {
			t.Errorf("string edit %+v", v)
		}
		d.SetInt(d.Nth(TabWidget, 0), 2)
		d.Check("Check 2", true)
		d.Check("Check 0", true)
		d.Select(combo, 2)
		if v := d.Value(combo).Int; v != 2 {
			t.Errorf("combo after select %d", v)
		}
		d.Choose("Center") // already selected: its statement runs anyway
		d.Choose("Bottom")
		d.SetText("Name:", "Grace")
		d.Click("OK")
	})
	want := "toggled 2=1;toggled 2=1;center;1 2 101 2 blue 2 Grace Grace,Ada,0 [line 1\nline 2]"
	if err != nil || out != want {
		t.Fatalf("got\n%q, %v\nwant\n%q", out, err, want)
	}
}

// A dialog opened by a button of another dialog.
func TestNestedDialog(t *testing.T) {
	src := `
int inner = -9;
string s = "outer";
int Result = dlgDialog("Outer") {
   dlgStringEdit(s);
   dlgPushButton("More...") {
      int v = 3;
      inner = dlgDialog("Inner") {
         dlgIntEdit(v);
         dlgPushButton("+OK") { s = "from inner"; dlgAccept(v); }
         };
      }
   dlgPushButton("+OK") dlgAccept();
   };
printf("%d %d %s", Result, inner, s);`
	out, ui, err := runULP(t, src, func(d *Driver) {
		d.Click("More...")
		if v := d.Value(d.Nth(StringEdit, 0)).Str; v != "from inner" {
			t.Errorf("outer after inner: %q", v)
		}
		d.Click("OK")
	}, func(d *Driver) {
		if d.W.Depth != 1 {
			t.Errorf("depth %d", d.W.Depth)
		}
		d.SetInt(d.Nth(IntEdit, 0), 8)
		d.Click("OK")
	})
	if err != nil || out != "1 8 from inner" {
		t.Fatalf("got %q, %v", out, err)
	}
	if got := ui.Log(); !reflect.DeepEqual(got, []string{"dialog: Outer", "dialog: Inner"}) {
		t.Errorf("log %q", got)
	}
}

// Stopping the program while a dialog is up ends it.
func TestStop(t *testing.T) {
	var in *ulp.Interp
	ui := NewScripted(func(d *Driver) {
		in.Stop()
		for !d.W.Closed() {
			<-d.W.Changed()
		}
	})
	out, err := runWith(t, `
dlgDialog("Wait") { dlgPushButton("+OK") dlgAccept(); };
printf("after");`, ui, func(i *ulp.Interp) { in = i })
	if !errors.Is(err, ulp.ErrStopped) || out != "" {
		t.Fatalf("got %q, %v", out, err)
	}
}

// Without a UI, dialogs close at once.
func TestNoUI(t *testing.T) {
	out, err := runWith(t, `
int r = dlgDialog("X") { dlgPushButton("+OK") dlgAccept(); };
int m = dlgMessageBox("Sure?", "+Yes", "-No", "Maybe");
string f = dlgFileSave("Save", "", "*.txt");
printf("%d %d [%s]", r, m, f);`, nil, nil)
	if err != nil || out != "-1 1 []" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestObjectOutsideDialog(t *testing.T) {
	_, err := runWith(t, `dlgLabel("x");`, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "outside a dialog") {
		t.Fatalf("got %v", err)
	}
}

// A text view with a Link variable gets the clicked link; a Link left set
// is followed.
func TestTextViewLink(t *testing.T) {
	src := `
string Text = "<a href=\"#a\">A</a> <a href=\"http://x\">X</a>";
string Link;
string clicked;
dlgDialog("View") {
   dlgTextView(Text, Link) { clicked += Link + ";"; if (Link == "#a") Link = ""; }
   dlgPushButton("+OK") dlgAccept();
   };
printf("%s", clicked);`
	out, _, err := runULP(t, src, func(d *Driver) {
		tv := d.Nth(TextView, 0)
		if !tv.Link || !IsHTML(d.Value(tv).Str) {
			t.Errorf("text view %+v", tv)
		}
		d.Link(tv, "#a")
		if l := d.vals[tv.ID].Link; l != "" {
			t.Errorf("link followed: %q", l)
		}
		d.Link(tv, "http://x")
		if l := d.vals[tv.ID].Link; l != "http://x" {
			t.Errorf("link not followed: %q", l)
		}
		d.Click("OK")
	})
	if err != nil || out != "#a;http://x;" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestTexts(t *testing.T) {
	for _, c := range []struct {
		in        string
		text      string
		accel     rune
		def, canc bool
	}{
		{"+&OK", "OK", 'o', true, false},
		{"-Cancel", "Cancel", 0, false, true},
		{`\+1`, "+1", 0, false, false},
		{`Miller \& Co.`, "Miller & Co.", 0, false, false},
		{"Fish && Chips", "Fish & Chips", 0, false, false},
		{"Bro&wse", "Browse", 'w', false, false},
	} {
		text, a, d, cn := ParseText(c.in, true)
		if text != c.text || a != c.accel || d != c.def || cn != c.canc {
			t.Errorf("%q: %q %q %v %v", c.in, text, a, d, cn)
		}
	}
	for s, want := range map[string]bool{"<b>Bold</b>": true, "a < b > c": false, "x\n<b>y</b>": false, "Value <i>x</i>": true} {
		if IsHTML(s) != want {
			t.Errorf("IsHTML(%q) = %v", s, !want)
		}
	}
	m := NewMessage(`\;not an icon`, []string{"A", "+B", "C"})
	if m.Icon != NoIcon || m.Text != ";not an icon" || m.Default != 1 || m.Cancel != 2 {
		t.Errorf("message %+v", m)
	}
	f := (&FileRequest{Filter: "*.BRD\n*.SCH"}).Filters()
	if len(f) != 2 || f[1].Patterns[0] != "*.SCH" {
		t.Errorf("filters %+v", f)
	}
	if NaturalCompare("x9", "x10") >= 0 || NaturalCompare("b", "a") <= 0 {
		t.Error("natural compare")
	}
}
