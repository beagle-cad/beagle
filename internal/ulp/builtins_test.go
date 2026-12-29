package ulp

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func runCases(t *testing.T, cases []struct{ src, want string }) {
	t.Helper()
	for _, c := range cases {
		got, _, err := run(t, c.src, nil)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}

func TestStringBuiltins(t *testing.T) {
	runCases(t, []struct{ src, want string }{
		{`printf("%d", strchr("This is a string", 'a'));`, "8"},
		{`printf("%d %d", strchr("abcabc", 'b', 2), strchr("abcabc", 'b', -2));`, "4 4"},
		{`printf("%d %d", strrchr("This is a string", 'i'), strrchr("abcabc", 'b', 3));`, "13 1"},
		{`printf("%d %d", strstr("This is a string", "is a"), strstr("abab", "ab", 1));`, "5 2"},
		{`printf("%d %d", strrstr("This is a string", "is"), strrstr("x", "y"));`, "5 -1"},
		{`printf("[%s][%s][%s][%s]", strsub("This is a string", 4, 7), strsub("abc", 1), strsub("abc", 5), strsub("abc", 1, 0));`, "[ is a s][bc][][]"},
		{`printf("%s %s", strupr("This Is A String"), strlwr("This Is A String"));`, "THIS IS A STRING this is a string"},
		{`printf("%g %g %g", strtod("3.1415"), strtod(" -2.5e2xyz"), strtod("abc"));`, "3.1415 -250 0"},
		{`printf("%d %d %d %d %d", strtol("1234"), strtol(" -12abc"), strtol("0x1F"), strtol("010"), strtol("x"));`, "1234 -12 31 8 0"},
		{`string a[]; int n = strsplit(a, "Field 1:Field 2:Field 3", ':'); printf("%d %s|%s", n, a[0], a[2]);`, "3 Field 1|Field 3"},
		{`string a[]; printf("%d", strsplit(a, "a:b:c:", ':'));`, "4"},
		{`string a[]; printf("%d", strsplit(a, "a\nb\n", '\n'));`, "2"},
		{`string a[] = { "Field 1", "Field 2", "Field 3" }; printf("%s", strjoin(a, ':'));`, "Field 1:Field 2:Field 3"},
		{`string a[] = { "x", "y" }; printf("%s", strjoin(a, '\n'));`, "x\ny\n"},
		{`int len = 0; int pos = strxstr("This is a string", "i.*a", 0, len); printf("%d %d", pos, len);`, "2 7"},
		{`int len = 0; printf("%d %d", strxstr("abc123def", "[0-9]+", 0, len), len);`, "3 3"},
		{`printf("%d %d", strxstr("abc", "x"), strxstr("aXbX", "X", 2));`, "-1 3"},
		{`printf("%d%d%d%d", isalpha('a'), isdigit('a'), isxdigit('F'), isspace('\t'));`, "1011"},
		{`printf("%d%d%d", ispunct('!'), iscntrl(127), isprint(' '));`, "111"},
		{`printf("%c%c%c", toupper('a'), tolower('B'), toupper('1'));`, "Ab1"},
		{`printf("%s %d", urnbase("urn:adsk.eagle:footprint:123/4"), urnversion("urn:adsk.eagle:footprint:123/4"));`, "urn:adsk.eagle:footprint:123 4"},
		{`printf("%s %d", urnbase("urn:x"), urnversion("urn:x"));`, "urn:x -1"},
	})
}

func TestLookup(t *testing.T) {
	src := `string db[] = { "Name;Manufacturer;Code;Price", "7400;Intel;I-01-234-97;$0.10",
	  "68HC12;Motorola;M68HC1201234;$3.50", "\"a;b\";\"say \"\"hi\"\"\";x" };
	printf("%s|%s|%s|", lookup(db, "7400", "Code", ';'), lookup(db, "68HC12", 3, ';'), lookup(db, "", "Code", ';'));
	printf("%s|%s|%s|%s", lookup(db, "nope", 1, ';'), lookup(db, "7400", "Nope", ';'), lookup(db, "a;b", 1, ';'), lookup(db, "7400", 9, ';'));
	string tab[] = { "k1\tv1", "k2\tv2" }; printf("|%s", lookup(tab, "k2", 1));
	string I18N[] = { "en\vde\v", "Hello\vHallo\v" }; printf("|%s", lookup(I18N, "Hello", 1, '\v'));`
	runCases(t, []struct{ src, want string }{
		{src, `I-01-234-97|$3.50|Code|||say "hi"||v2|Hallo`},
	})
}

func TestSort(t *testing.T) {
	runCases(t, []struct{ src, want string }{
		{`string A[]; int n = 0; A[n++] = "World"; A[n++] = "Hello"; A[n++] = "The truth"; sort(n, A);
		  for (int i = 0; i < n; ++i) printf("%s,", A[i]);`, "Hello,The truth,World,"},
		{`int A[] = { 5, 3, 9, 1 }; sort(3, A); printf("%d%d%d%d", A[0], A[1], A[2], A[3]);`, "3591"},
		{`string A[] = { "IC10", "IC2", "IC1" }; sort(3, A); printf("%s %s %s", A[0], A[1], A[2]);`, "IC1 IC10 IC2"},
		{`numeric string A[] = { "IC10", "IC2", "IC1", "C3" }; sort(4, A); printf("%s %s %s %s", A[0], A[1], A[2], A[3]);`, "C3 IC1 IC2 IC10"},
		{`numeric string Nets[] = { "N2", "N10", "N2", "N1" }; string Parts[] = { "R2", "R1", "R1", "R9" };
		  int index[]; sort(4, index, Nets, Parts);
		  for (int i = 0; i < 4; ++i) printf("%s/%s ", Nets[index[i]], Parts[index[i]]);`, "N1/R9 N2/R1 N2/R2 N10/R1 "},
	})
}

func TestMathBuiltins(t *testing.T) {
	runCases(t, []struct{ src, want string }{
		{`printf("%d %g %d", abs(-3), abs(-2.5), abs('a'));`, "3 2.5 97"},
		{`printf("%g %d %g", max(2.567, 3.14), max(2, 7), min(2, 1.5));`, "3.14 7 1.5"},
		{`int i = max(3, 4); char c = min('a', 'b'); printf("%d %c", i, c);`, "4 a"},
		{`printf("%g %g %g %g %g", ceil(2.1), floor(-2.1), round(2.5), trunc(-2.7), frac(2.25));`, "3 -3 3 -2 0.25"},
		{`printf("%g %g %g %g", sqrt(16), pow(2, 10), log10(1000), exp(0));`, "4 1024 3 1"},
		{`printf("%.4f %.4f %.4f", sin(PI / 2), cos(0), atan(1) * 4);`, "1.0000 1.0000 3.1416"},
		{`printf("%d %d", INT_MAX, INT_MIN);`, "2147483647 -2147483648"},
		{`printf("%d", 1.0 + REAL_EPSILON != 1.0);`, "1"},
	})
	_, _, err := run(t, "real x = -1.0;\nreal r = sqrt(2 * x);", nil)
	if err == nil || !strings.Contains(err.Error(), "Invalid argument in call to 'sqrt(-2)'") || !strings.Contains(err.Error(), "test.ulp:2") {
		t.Errorf("sqrt(-2): %v", err)
	}
	if _, _, err := run(t, `real r = log(0);`, nil); err == nil {
		t.Errorf("log(0) didn't fail")
	}
}

func TestUnits(t *testing.T) {
	runCases(t, []struct{ src, want string }{
		{`printf("%g %g %g %g", u2mm(320000), u2mic(320), u2inch(8128000), u2mil(8128));`, "1 1 1 1"},
		{`printf("%d %d %d %d", mm2u(1.5), mic2u(1), inch2u(0.1), mil2u(50));`, "480000 320 812800 406400"},
	})
}

func TestTimeBuiltins(t *testing.T) {
	old := timeLocation
	timeLocation = time.FixedZone("TEST", 2*3600)
	oldShort := shortDateTime
	shortDateTime = func() string { return "M/d/yyyy h:mm AP" }
	defer func() { timeLocation, shortDateTime = old, oldShort }()
	// 2026-11-02 18:05:09 UTC is 20:05:09 in the test zone, a Monday.
	ts := time.Date(2026, 11, 2, 18, 5, 9, 0, time.UTC).Unix()
	src := func(s string) string { return strings.ReplaceAll(s, "T0", itoa(ts)) }
	runCases(t, []struct{ src, want string }{
		{src(`int t = T0; printf("%d %d %d %d %d %d %d", t2year(t), t2month(t), t2day(t), t2dayofweek(t), t2hour(t), t2minute(t), t2second(t));`), "2026 10 2 1 20 5 9"},
		{src(`printf("%s", t2string(T0, "Uyyyy-MM-dd hh:mm:ss"));`), "2026-11-02 18:05:09"},
		{src(`printf("%s", t2string(T0, "Uyyyy-MM-ddThh:mm:ss.000"));`), "2026-11-02T18:05:09.000"},
		{src(`printf("%s", t2string(T0, "d.M.yy h:m:s"));`), "2.11.26 20:5:9"},
		{src(`printf("%s", t2string(T0, "ddd dddd MMM MMMM"));`), "Mon Monday Nov November"},
		{src(`printf("%s", t2string(T0, "h:mm AP / hh ap z zzz"));`), "8:05 PM / 08 pm 0 000"},
		{src(`printf("%s", t2string(T0, "'day' d, ''yy''"));`), "day 2, '26'"},
		{src(`printf("%s", t2string(T0));`), "11/2/2026 8:05 PM"},
		{`int a = timems(); printf("%d", a >= 0 && time() > 1700000000);`, "1"},
	})
}

func itoa(n int64) string {
	s, _ := Format("%d", []Value{Int(n)})
	return s
}

func TestFileBuiltins(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("line 1\r\nline 2\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.TXT"), []byte{1, 0, 2}, 0o644)
	os.WriteFile(filepath.Join(dir, "c.brd"), []byte("x"), 0o644)
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	d := filepath.ToSlash(dir)
	cases := []struct{ src, want string }{
		{`string a[]; int n = fileglob(a, "D/*.txt"); printf("%d %s %s", n, filename(a[0]), filename(a[1]));`, "2 a.TXT b.txt"},
		{`string a[]; int n = fileglob(a, "D/"); printf("%d %s %s", n, a[0], filename(a[3]));`, "4 D/sub/ c.brd"},
		{`string a[]; printf("%d %d", fileglob(a, "D/sub"), fileglob(a, "D/nope.txt"));`, "1 0"},
		{`string lines[]; int n = fileread(lines, "D/b.txt"); printf("%d [%s] [%s]", n, lines[0], lines[1]);`, "2 [line 1] [line 2]"},
		{`string s; int n = fileread(s, "D/b.txt"); printf("%d %d", n, strlen(s));`, "14 14"},
		{`char b[]; int n = fileread(b, "D/a.TXT"); printf("%d %d %d", n, b[0], b[2]);`, "3 1 2"},
		{`printf("%d %d", filesize("D/b.txt"), filetime("D/b.txt") > 1700000000);`, "15 1"},
		{`printf("%s|%s|%s|%s", filedir("C:/x/y.brd"), filename("C:/x/y.brd"), fileext("C:/x/y.brd"), filesetext("C:/x/y.brd", ".sch"));`, "C:/x/|y.brd|.brd|C:/x/y.sch"},
		{`printf("%s|%s", fileext("C:/x.d/y"), filesetext("y", ".txt"));`, "|y.txt"},
		{`string s; fileerror(); fileread(s, "D/nope"); printf("%d %d", fileerror(), fileerror());`, "1 0"},
	}
	for i := range cases {
		cases[i].src = strings.ReplaceAll(cases[i].src, "D/", d+"/")
		cases[i].want = strings.ReplaceAll(cases[i].want, "D/", d+"/")
	}
	runCases(t, cases)
	// Without a fileerror() call an I/O error stops the program.
	if _, _, err := run(t, `string s; fileread(s, "`+d+`/nope");`, nil); err == nil {
		t.Errorf("fileread of a missing file didn't stop the program")
	}
}

func TestMiscBuiltins(t *testing.T) {
	runCases(t, []struct{ src, want string }{
		{`printf("%s|", cfgget("t.x", "def")); cfgset("t.x", "v"); printf("%s|%s|%s", cfgget("t.x"), cfgget("ULP:t.x"), cfgget("t.y"));`, "def|v|v|"},
		{`printf("%s %s %d", language(), country(), EAGLE_VERSION * 10 + EAGLE_RELEASE);`, "en US 96"},
		{`status("hi"); printf("%d", system("x"));`, "-1"},
		{`printf("%d", strlen(fdlsignature("searchByKeyword2020", "key")) > 0);`, "1"},
	})
}

const testXML = `<root>
 <body abc="def" xyz="123">
  <contents>
   <string>Some text 1</string>
   <any>anything 1</any>
  </contents>
  <contents>
   <string>Some text 2</string>
   <any>anything 2</any>
  </contents>
  <appendix>
   <string>Some text 3</string>
  </appendix>
  <p>
 Some <b>text</b>.
 </p>
 </body>
</root>`

func TestXMLBuiltins(t *testing.T) {
	x := `string XML = "` + strings.NewReplacer(`"`, `\"`, "\n", `\n`).Replace(testXML) + `";`
	runCases(t, []struct{ src, want string }{
		{x + `string s[]; int n = xmlattributes(s, XML, "root/body"); printf("%d %s %s", n, s[0], s[1]);`, "2 abc xyz"},
		{x + `printf("%s", xmlattribute(XML, "root/body", "xyz"));`, "123"},
		{x + `printf("%s", xmlelement(XML, "root/body/appendix"));`, " <appendix>\n  <string>Some text 3</string>\n </appendix>\n"},
		{x + `string s[]; int n = xmlelements(s, XML, "root/body/contents"); printf("%d|%s|%s", n, s[0], s[1]);`,
			"2| <contents>\n  <string>Some text 1</string>\n  <any>anything 1</any>\n </contents>\n| <contents>\n  <string>Some text 2</string>\n  <any>anything 2</any>\n </contents>\n"},
		{x + `string s[]; int n = xmltags(s, XML, "root/body"); printf("%d %s %s %s", n, s[0], s[1], s[2]);`, "3 contents appendix p"},
		{x + `string s[]; int n = xmltags(s, XML, ""); printf("%d %s", n, s[0]);`, "1 root"},
		{x + `printf("[%s]", xmltext(XML, "root/body/p"));`, "[\n Some text.\n ]"},
		{x + `printf("[%s]", xmltext(XML, "root/body/contents/any"));`, "[anything 1]"},
		{x + `printf("[%s]", xmlelement(xmlelement(XML, "root/body"), "body/appendix/string"));`, "[ <string>Some text 3</string>\n]"},
		{`printf("[%s]", xmlelement("<a x=\"1\"><b/></a>", "a"));`, "[ <a x=\"1\" >\n  <b/>\n </a>\n]"},
		{`printf("[%s]", xmltext("<s:E xmlns:s=\"u\"><s:B>v &amp; w</s:B></s:E>", "s:E/s:B"));`, "[v & w]"},
		{`printf("[%s]", xmltext("<a><b>", "a/b"));`, "[]"},
	})
}

// TestEagleULPBuiltins lists the functions Eagle's ULPs call that are
// neither defined in them nor builtins. The dialog functions and the
// object functions are left out (they are registered elsewhere).
func TestEagleULPBuiltins(t *testing.T) {
	other := map[string]bool{"ingroup": true, "setgroup": true, "clrgroup": true, "setvariant": true,
		"variant": true, "palette": true}
	unknown := map[string][]string{}
	called := map[string]bool{}
	defer func() { t.Logf("%d different functions called", len(called)) }()
	for _, f := range eagleULPs(t) {
		prog, err := ParseFile(f, Options{IncludePath: []string{filepath.Dir(f)}})
		if err != nil {
			continue
		}
		user := map[string]bool{}
		var calls []string
		var walkS func(Stmt)
		var walkE func(Expr)
		walkE = func(x Expr) {
			switch x := x.(type) {
			case *Unary:
				walkE(x.X)
			case *Postfix:
				walkE(x.X)
			case *Binary:
				walkE(x.X)
				walkE(x.Y)
			case *Assign:
				walkE(x.L)
				walkE(x.R)
			case *Cond:
				walkE(x.C)
				walkE(x.A)
				walkE(x.B)
			case *Comma:
				for _, y := range x.List {
					walkE(y)
				}
			case *Index:
				walkE(x.X)
				walkE(x.I)
			case *Member:
				walkE(x.X)
			case *Cast:
				walkE(x.X)
			case *Call:
				if id, ok := x.Fn.(*Ident); ok {
					calls = append(calls, id.Name)
				} else {
					walkE(x.Fn)
				}
				for _, a := range x.Args {
					walkE(a)
				}
				if x.Body != nil {
					walkS(x.Body)
				}
			}
		}
		walkS = func(s Stmt) {
			switch s := s.(type) {
			case *Block:
				for _, y := range s.List {
					walkS(y)
				}
			case *ExprStmt:
				walkE(s.X)
			case *Decl:
				for _, v := range s.Vars {
					if v.Init != nil {
						walkE(v.Init)
					}
					for _, y := range v.InitList {
						walkE(y)
					}
				}
			case *EnumDecl:
				for _, y := range s.Values {
					if y != nil {
						walkE(y)
					}
				}
			case *If:
				walkE(s.C)
				walkS(s.Then)
				if s.Else != nil {
					walkS(s.Else)
				}
			case *While:
				walkE(s.C)
				walkS(s.Body)
			case *DoWhile:
				walkS(s.Body)
				walkE(s.C)
			case *For:
				if s.Init != nil {
					walkS(s.Init)
				}
				if s.C != nil {
					walkE(s.C)
				}
				if s.Post != nil {
					walkE(s.Post)
				}
				walkS(s.Body)
			case *Switch:
				walkE(s.X)
				walkS(s.Body)
			case *CaseLabel:
				if s.X != nil {
					walkE(s.X)
				}
			case *Return:
				if s.X != nil {
					walkE(s.X)
				}
			case *FuncDecl:
				user[s.Name] = true
				if s.Body != nil {
					walkS(s.Body)
				}
			}
		}
		for _, it := range prog.Items {
			walkS(it)
		}
		for _, name := range calls {
			called[name] = true
			if user[name] || builtins[name] != nil || other[name] || contextNames[name] || strings.HasPrefix(name, "dlg") {
				continue
			}
			unknown[name] = append(unknown[name], filepath.Base(f))
		}
	}
	var names []string
	for n := range unknown {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		t.Errorf("unknown function %s (in %s)", n, strings.Join(dedup(unknown[n]), ", "))
	}
}

func dedup(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// TestEagleExampleULPs runs the example ULPs Eagle ships that need no
// drawing, with stand-ins for the few dialogs they show.
func TestEagleExampleULPs(t *testing.T) {
	root := filepath.Join("..", "..", "eagle-9.6.1", "examples", "ulps", "examples")
	if _, err := os.Stat(root); err != nil {
		t.Skip("no Eagle ULPs here")
	}
	dir := filepath.ToSlash(t.TempDir())
	data := []byte("abc\x00\n\xff\r\nend")
	os.WriteFile(dir+"/data.bin", data, 0o644)
	runULP := func(name string) []string {
		prog, err := ParseFile(filepath.Join(root, name), Options{IncludePath: []string{root}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		in := NewInterp(prog, nil)
		var msgs []string
		in.Funcs["dlgMessageBox"] = func(c *CallCtx) (Value, error) {
			s, err := argStr(c, 0)
			msgs = append(msgs, s)
			return Int(0), err
		}
		in.Funcs["dlgFileOpen"] = func(c *CallCtx) (Value, error) { return Str(dir + "/data.bin"), nil }
		res, err := in.Run([]string{dir + "/" + name})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		msgs = append(msgs, "exit:"+res.Command)
		return msgs
	}
	if got := runULP("ex-argv-path.ulp"); got[0] != dir+"/" {
		t.Errorf("ex-argv-path: %q", got)
	}
	got := runULP("ex-run-script.ulp")
	if want := "exit:; SCR '" + dir + "/v4test.scr';\n"; got[0] != want {
		t.Errorf("ex-run-script: %q, want %q", got[0], want)
	}
	if b, err := os.ReadFile(dir + "/v4test.scr"); err != nil || !strings.Contains(string(b), "WIN FIT;") {
		t.Errorf("ex-run-script wrote %q, %v", b, err)
	}
	got = runULP("ex-file-copy.ulp")
	if !strings.HasPrefix(got[0], "Length of File = 11 = &b") {
		t.Errorf("ex-file-copy: %q", got)
	}
	if b, _ := os.ReadFile(dir + "/data.bin.copy"); string(b) != string(data) {
		t.Errorf("ex-file-copy copied %q", b)
	}
}
