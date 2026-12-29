package editor

import (
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// Copy Footprint / Symbol / Device to Library against Eagle 9.6.1's results
// (tools/refharness/uisteps/copylib.py: the same simulated libraries); a
// case without the library Eagle wrote is skipped.

// copyObject is the part copied (the synthetic pair's U2), its package and
// its device set (the symbol has the same name).
func copyObject() (part, pac, dev string) {
	return testfix.Pick("TestCopyToLibrary/part", "U2"), testfix.Pick("TestCopyToLibrary/package", "SO16"),
		testfix.Pick("TestCopyToLibrary/device", "CTRL16")
}

// copylibFile is the library lib as Eagle wrote it in case c.
func copylibFile(c, lib string) string {
	return testfix.UIRef("../../docs/ref/eagle-ui/copylib/" + c + "/out-" + lib + ".lbr")
}

type copyUI struct {
	nopUI
	asked  []string
	answer string
	mapped bool
}

func (u *copyUI) Prompt(title, label, initial string, done func(string) error) {
	u.asked = append(u.asked, title+": "+label)
	if u.answer != "" {
		done(u.answer)
	}
}

func (u *copyUI) MapPads(name string, cur, in *eagle.Package, done func(map[string]string) error) {
	u.mapped = true
	done(PadsByName(cur, in))
}

// simLibrary is one of the probe's simulated libraries: alpha (empty), beta
// (beagle-test.lbr), gamma (beagle-test.lbr with DIP2 named as the
// part's footprint), opened in a library editor.
func simLibrary(t *testing.T, name string) *Editor {
	t.Helper()
	base := "../../testdata/parity/base/"
	_, copyPac, _ := copyObject()
	var b []byte
	var err error
	switch name {
	case "alpha":
		b, err = os.ReadFile(testfix.Data(base + "empty.lbr"))
	default:
		b, err = os.ReadFile(testfix.Data(base + "beagle-test.lbr"))
		if name == "gamma" {
			s := strings.ReplaceAll(string(b), `<package name="DIP2"`, `<package name="`+copyPac+`"`)
			b = []byte(strings.ReplaceAll(s, `package="DIP2"`, `package="`+copyPac+`"`))
		}
	}
	if err != nil {
		t.Skip(err)
	}
	p := filepath.Join(t.TempDir(), name+".lbr")
	os.WriteFile(p, b, 0o644)
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(f, p)
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	return e
}

func copySource(t *testing.T, win string) *Editor {
	t.Helper()
	path := testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd")
	if win == "sch" {
		path = testfix.Path("../../testdata/parity/base/{base}.sch")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// libSummary: the names of a library's packages, symbols, device sets, and
// each device's package and connects.
func libSummary(l *eagle.Library) map[string][]string {
	m := map[string][]string{}
	if l.Packages != nil {
		for _, p := range l.Packages.Packages {
			m["packages"] = append(m["packages"], p.Name)
		}
	}
	if l.Symbols != nil {
		for _, s := range l.Symbols.Symbols {
			m["symbols"] = append(m["symbols"], s.Name)
		}
	}
	if l.Devicesets != nil {
		for _, d := range l.Devicesets.Devicesets {
			m["devicesets"] = append(m["devicesets"], d.Name)
			if d.Devices == nil {
				continue
			}
			for _, v := range d.Devices.Devices {
				row := d.Name + "/" + v.Name + ":" + v.Package.V
				if v.Connects != nil {
					for _, c := range v.Connects.Connects {
						row += " " + c.Gate + "." + c.Pin + "=" + c.Pad
					}
				}
				m["devices"] = append(m["devices"], row)
			}
		}
	}
	return m
}

func eagleLibrary(t *testing.T, c, lib string) *eagle.Library {
	t.Helper()
	f, err := eagle.ReadFile(copylibFile(c, lib))
	if err != nil {
		t.Skipf("Eagle's result: %v", err)
	}
	return f.Drawing.Library
}

func TestCopyToLibraryAgainstEagle(t *testing.T) {
	copyPart, copyPac, copyDev := copyObject()
	cases := []struct {
		name, win, lib, kind, obj string
		times                     int
		answer                    string // the second copy's new name
		edited                    string // the object the library edits after
		asked                     string // the question of the second copy
	}{
		{"brd-pac-alpha", "brd", "alpha", "pac", copyPac, 1, "", copyPac, ""},
		{"brd-pac-beta", "brd", "beta", "pac", copyPac, 1, "", copyPac, ""},
		{"brd-pac-twice", "brd", "alpha", "pac", copyPac, 2, "", copyPac, ""},
		{"brd-pac-conflict-ok", "brd", "gamma", "pac", copyPac, 1, "", copyPac, ""},
		{"sch-sym-alpha", "sch", "alpha", "sym", copyDev, 1, "", copyDev, ""},
		{"sch-sym-twice", "sch", "alpha", "sym", copyDev, 2, "", copyDev,
			"Copy Symbol: A symbol with the name " + copyDev + " already exists.\nPlease enter a new name"},
		{"sch-dev-alpha", "sch", "alpha", "dev", copyDev, 1, "", copyDev, ""},
		{"sch-dev-twice", "sch", "alpha", "dev", copyDev, 2, "", copyDev,
			"Copy Device Set: A device set with the name " + copyDev + " already exists.\nPlease enter a new name"},
		{"sch-dev-rename", "sch", "alpha", "dev", copyDev, 2, copyDev + "2", copyDev + "2",
			"Copy Device Set: A device set with the name " + copyDev + " already exists.\nPlease enter a new name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := eagleLibrary(t, c.name, c.lib)
			src := copySource(t, c.win)
			lib := simLibrary(t, c.lib)
			u := &copyUI{answer: c.answer}
			lib.UI = u
			// The object the entry acts on: the part (element or instance).
			var h Hit
			src.eachObject(func(r Ref) {
				switch o := r.Obj.(type) {
				case *eagle.Element:
					if o.Name == copyPart {
						h = Hit{Ref: r}
					}
				case *eagle.Instance:
					if o.Part == copyPart && h.Obj == nil {
						h = Hit{Ref: r}
					}
				}
			})
			libName, obj, ok := src.LibraryObject(h, c.kind)
			if !ok || obj != c.obj {
				t.Fatalf("library object %q %q %v, want %s", libName, obj, ok, c.obj)
			}
			from := src.DrawingLibrary(libName)
			if from == nil {
				t.Fatalf("no library %s in the drawing", libName)
			}
			for i := 0; i < c.times; i++ {
				if err := lib.CopyIntoLibrary(from, c.kind, obj); err != nil {
					t.Fatal(err)
				}
			}
			// The library's text as Eagle wrote it, from <library> on.
			var gb, wb strings.Builder
			eagle.Write(&gb, lib.File.Eagle)
			wf, _ := eagle.ReadFile(copylibFile(c.name, c.lib))
			eagle.Write(&wb, wf.Eagle)
			part := func(s string) string {
				if i := strings.Index(s, "<library"); i >= 0 {
					s = s[i:]
				}
				if i := strings.Index(s, "</library>"); i >= 0 {
					s = s[:i]
				}
				return s
			}
			if g, w := part(gb.String()), part(wb.String()); g != w {
				gl, wl := strings.Split(g, "\n"), strings.Split(w, "\n")
				for i := 0; i < len(gl) && i < len(wl); i++ {
					if gl[i] != wl[i] {
						t.Errorf("library text differs at line %d:\n got  %s\n want %s", i+1, gl[i], wl[i])
						break
					}
				}
				if len(gl) != len(wl) {
					t.Errorf("library text: %d lines, Eagle's %d", len(gl), len(wl))
				}
			}
			got := libSummary(lib.File.Drawing.Library)
			if w := libSummary(want); !reflect.DeepEqual(got, w) {
				t.Errorf("library\n got  %v\n want %v", got, w)
			}
			if c.asked != "" && (len(u.asked) != 1 || u.asked[0] != c.asked) {
				t.Errorf("asked %q, want %q", u.asked, c.asked)
			}
			if c.asked == "" && len(u.asked) > 0 {
				t.Errorf("asked %q, want nothing", u.asked)
			}
			if c.name == "brd-pac-conflict-ok" && !u.mapped {
				t.Error("no Map Pads of Footprint for a different footprint of the same name")
			}
			if c.name == "brd-pac-twice" && u.mapped {
				t.Error("the same footprint asked for a pad mapping")
			}
			ed := ""
			switch {
			case lib.libPackage() != nil:
				ed = lib.libPackage().Name
			case lib.libSymbol() != nil:
				ed = lib.libSymbol().Name
			case lib.libDeviceset() != nil:
				ed = lib.libDeviceset().Name
			}
			if ed != c.edited {
				t.Errorf("editing %q, want %q", ed, c.edited)
			}
		})
	}
}

// With no library editor the entry does nothing (Eagle shows it disabled).
func TestCopyToLibraryNeedsLibrary(t *testing.T) {
	src := copySource(t, "sch")
	_, _, copyDev := copyObject()
	if err := src.CopyIntoLibrary(src.DrawingLibrary(testfix.Name("{lib}")), "dev", copyDev); err == nil {
		t.Fatal("a schematic took the copy")
	}
}
