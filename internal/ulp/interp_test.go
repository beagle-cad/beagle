package ulp

import (
	"strings"
	"testing"
)

// run runs ULP source and returns what it printed and how it ended.
func run(t *testing.T, src string, host Host) (string, Result, error) {
	t.Helper()
	prog, err := Parse("test.ulp", src, Options{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	in := NewInterp(prog, host)
	var out strings.Builder
	in.Stdout = &out
	res, err := in.Run([]string{"test.ulp"})
	return out.String(), res, err
}

func TestLanguage(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`printf("%d %s %5.2f|%-4s|%c\n", 42, "hi", 3.14159, "ab", 'z');`, "42 hi  3.14|ab  |z\n"},
		{`int count(string s) { int c = 0; for (int i = 0; s[i]; ++i) c += s[i]; return c; }
		  printf("%d", count("Hello"));`, "500"},
		{`string s = "abcde"; s[3] = 0; printf("%s %d", s, strlen(s));`, "abc 3"},
		{`int a[]; a[3] = 7; printf("%d %d", a[3], a[1]);`, "7 0"},
		{`enum { x, y = 5, z }; printf("%d%d%d", x, y, z);`, "056"},
		{`int i = 0, n = 0; while (1) { if (++i > 10) break; if (i % 2) continue; n += i; } printf("%d", n);`, "30"},
		{`int v = 0; do { v++; } while (v < 3); printf("%d", v);`, "3"},
		{`string r; switch (2) { case 1: r = "one"; break; case 2: r = "two"; case 3: r += "+three"; break; default: r = "d"; }
		  printf("%s", r);`, "two+three"},
		{`real r = 7 / 2; int i = int(3.9); printf("%g %d %g", r, i, 7.0 / 2);`, "3 3 3.5"},
		{`string s = "a" + 'b' + "c"; s += 'd'; printf("%s", s);`, "abcd"},
		{`printf("%d %d", "abc" < "abd", "x" == "x");`, "1 1"},
		{`int a = 1, b = 2; printf("%d", a < b ? a : b);`, "1"},
		{`string s; sprintf(s, "%03d-%x-%X", 7, 255, 255); printf("%s", s);`, "007-ff-FF"},
		{`int f(int n) { if (n <= 1) return 1; return n * f(n - 1); } printf("%d", f(5));`, "120"},
		{`void g(int a[]) { a[0] = 9; } int a[] = { 1, 2 }; g(a); printf("%d", a[0]);`, "1"},
		{`int main() { printf("main"); return 3; }`, "main"},
		{`string a[] = { "x", "yz" }; printf("%c", a[1][1]);`, "z"},
		{`char c = 255; c++; printf("%d", c);`, "0"},
		{`int i = 2147483647; i++; printf("%d", i);`, "-2147483648"},
		{`printf("%d", 1 << 4 | 1);`, "17"},
	} {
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

func TestExit(t *testing.T) {
	_, res, err := run(t, `printf("a"); exit("DISPLAY ALL;"); printf("b");`, nil)
	if err != nil || res.Command != "DISPLAY ALL;" {
		t.Fatalf("%+v %v", res, err)
	}
	_, res, err = run(t, `int main() { exit(2); }`, nil)
	if err != nil || res.Code != 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

// Parameters are passed by value: a reference parameter is a syntax error,
// as in Eagle.
func TestReferenceParameter(t *testing.T) {
	_, err := Parse("test.ulp", "void f(int &x) { x = 5; }\nint a = 1;\nf(a);", Options{})
	if err == nil || !strings.Contains(err.Error(), "test.ulp:1") {
		t.Fatalf("error %v", err)
	}
	out, _, err := run(t, "void f(int x) { x = 5; }\nint a = 1;\nf(a);\nprintf(\"%d\", a);", nil)
	if err != nil || out != "1" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestRuntimeError(t *testing.T) {
	_, _, err := run(t, "int a = 1;\nint b = a / 0;", nil)
	if err == nil || !strings.Contains(err.Error(), "test.ulp:2") {
		t.Fatalf("error %v", err)
	}
	_, _, err = run(t, `board(B) { }`, nil)
	if err == nil || !strings.Contains(err.Error(), "no board") {
		t.Fatalf("error %v", err)
	}
}
