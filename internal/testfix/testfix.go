// Package testfix finds the data tests run on.
//
// The repository holds synthetic test data only (generated boards and
// Eagle's results for them). Everything else a test may compare with lives
// in a separate validation folder, named by the environment variable
// BEAGLE_PRIVATE: designs that are not public under owner/, and material
// from an Eagle installation under autodesk/, each laid out as in this
// repository (owner/testdata/..., autodesk/docs/ref/...). Data, Glob and
// List look in the repository first and then in those two folders, so a
// test names a file by its place in the repository and skips when it is
// in neither.
//
// Tests that open "the" schematic and board pair name it "{base}" (and its
// second library "{lib}"): Path turns that into the synthetic pair
// (testdata/parity/base/synth-base.sch/.brd, synth-parts.lbr, made by
// tools/synthboards/genpair.py) or, with a validation folder, into the
// pair its testfix.json names. What a test expects of the pair is chosen
// with Pick; the validation folder's values are registered from test
// files kept there (tools/privtest.py adds them to the build).
//
// Without BEAGLE_PRIVATE tests run on the synthetic pair. With it they
// run on the validation pair, or on the synthetic one when
// BEAGLE_TESTDATA=synth (the synthetic tests with the Autodesk references
// at hand).
package testfix

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// PrivateDir is the validation folder, or "" when there is none.
func PrivateDir() string { return os.Getenv("BEAGLE_PRIVATE") }

// Private reports whether a validation folder is set.
func Private() bool { return PrivateDir() != "" }

// Synth reports whether tests run on the synthetic drawings.
func Synth() bool { return !Private() || os.Getenv("BEAGLE_TESTDATA") == "synth" }

// privateRoots are the folders of the validation folder that mirror the
// repository.
var privateRoots = []string{"owner", "autodesk"}

var (
	rootOnce sync.Once
	root     string
)

// Root is the repository's top folder (the one holding go.mod), found from
// the working directory upward; "" when there is none.
func Root() string {
	rootOnce.Do(func() {
		d, err := os.Getwd()
		for err == nil {
			if _, e := os.Stat(filepath.Join(d, "go.mod")); e == nil {
				root = d
				return
			}
			up := filepath.Dir(d)
			if up == d {
				return
			}
			d = up
		}
	})
	return root
}

// rel is p relative to the repository, and whether p lies inside it.
func rel(p string) (string, bool) {
	abs, err := filepath.Abs(p)
	if err != nil || Root() == "" {
		return "", false
	}
	r, err := filepath.Rel(Root(), abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return r, true
}

// Data finds a file or folder of test data. p is a path as a test writes
// it (relative to the test's folder, or absolute). It is returned as given
// when it exists; otherwise the same place under the validation folder's
// owner/ or autodesk/ is returned when it exists there; otherwise p.
func Data(p string) string {
	if _, err := os.Stat(p); err == nil || !Private() {
		return p
	}
	r, ok := rel(p)
	if !ok {
		return p
	}
	for _, d := range privateRoots {
		q := filepath.Join(PrivateDir(), d, r)
		if _, err := os.Stat(q); err == nil {
			return q
		}
	}
	return p
}

// Have reports whether Data finds p.
func Have(p string) bool {
	_, err := os.Stat(Data(p))
	return err == nil
}

// Glob is filepath.Glob over the repository and the validation folder
// together: the matches of pattern, each once, in the order of their
// paths in the repository.
func Glob(pattern string) []string {
	return merged(pattern, func(p string) []string {
		m, _ := filepath.Glob(p)
		return m
	})
}

// List is the entries of a folder (their paths), over the repository and
// the validation folder together, in name order.
func List(dir string) []string {
	return merged(dir, func(d string) []string {
		es, _ := os.ReadDir(d)
		var out []string
		for _, e := range es {
			out = append(out, filepath.Join(d, e.Name()))
		}
		return out
	})
}

// merged runs find on p and on p's place in each folder of the validation
// folder, and returns the results keyed and sorted by their place under p's
// own folder, the first found winning.
func merged(p string, find func(string) []string) []string {
	type hit struct{ key, path string }
	seen := map[string]bool{}
	var hits []hit
	add := func(base string, paths []string) {
		for _, m := range paths {
			k, err := filepath.Rel(base, m)
			if err != nil {
				k = m
			}
			k = filepath.ToSlash(k)
			if !seen[k] {
				seen[k] = true
				hits = append(hits, hit{k, m})
			}
		}
	}
	// The fixed part of p (up to its first wildcard) anchors the keys.
	anchor := p
	if i := strings.IndexAny(p, "*?["); i >= 0 {
		anchor = filepath.Dir(p[:i] + "x")
	}
	add(anchor, find(p))
	if r, ok := rel(p); ok && Private() {
		ra, _ := rel(anchor)
		for _, d := range privateRoots {
			add(filepath.Join(PrivateDir(), d, ra), find(filepath.Join(PrivateDir(), d, r)))
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].key < hits[j].key })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.path
	}
	return out
}

// synthNames are what the names in braces stand for on the synthetic pair.
var synthNames = map[string]string{"base": "synth-base", "lib": "synth-parts"}

// synthHome are the folders the validation pair is read from, whose
// synthetic counterpart is in testdata/parity/base.
var synthHome = []string{"testdata/golden/autoroute/{base}/", "sample/"}

var (
	namesOnce sync.Once
	names     map[string]string
)

// privateNames reads the validation folder's testfix.json: {"names":
// {"base": ..., "lib": ...}}.
func privateNames() map[string]string {
	namesOnce.Do(func() {
		var cfg struct {
			Names map[string]string `json:"names"`
		}
		b, err := os.ReadFile(filepath.Join(PrivateDir(), "testfix.json"))
		if err == nil {
			err = json.Unmarshal(b, &cfg)
		}
		if err != nil {
			panic(fmt.Sprintf("testfix: BEAGLE_PRIVATE is set but its testfix.json cannot be read: %v", err))
		}
		names = cfg.Names
	})
	return names
}

// Path turns a path or name written with "{base}" (the schematic and board
// pair) or "{lib}" (its second library) into the drawing tests run on, and
// finds it as Data does. On the synthetic pair the folders the validation
// pair is read from (its routed golden, sample/) become
// testdata/parity/base. Paths without braces only go through Data.
func Path(p string) string {
	if !strings.Contains(p, "{") {
		return Data(p)
	}
	s := filepath.ToSlash(p)
	if Synth() {
		for _, pre := range synthHome {
			if i := strings.Index(s, pre); i >= 0 {
				s = s[:i] + "testdata/parity/base/" + s[i+len(pre):]
				break
			}
		}
		for k, v := range synthNames {
			s = strings.ReplaceAll(s, "{"+k+"}", v)
		}
		return Data(s)
	}
	for k, v := range privateNames() {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return Data(s)
}

// Name turns a bare name written with braces ("{base}") into the drawing's
// name, without looking for a file.
func Name(n string) string {
	m := synthNames
	if !Synth() {
		m = privateNames()
	}
	for k, v := range m {
		n = strings.ReplaceAll(n, "{"+k+"}", v)
	}
	return n
}

var picks = map[string]any{}

// Register gives the value Pick returns for key on the validation pair.
// The validation folder's test files call it from init.
func Register(key string, v any) { picks[key] = v }

// Pick returns what a test expects of the drawing it opens: synth on the
// synthetic pair, and on the validation pair the value registered for key
// (name keys "TestName/what").
func Pick[T any](key string, synth T) T {
	if Synth() {
		return synth
	}
	v, ok := picks[key]
	if !ok {
		panic("testfix: no value registered for " + key + " (run the tests through tools/privtest.py)")
	}
	t, ok := v.(T)
	if !ok {
		panic(fmt.Sprintf("testfix: the value registered for %s is a %T, the test wants a %T", key, v, synth))
	}
	return t
}

// UIRef finds a capture of Eagle's UI given by its path under
// docs/ref/eagle-ui/: on the synthetic pair the same capture under
// docs/ref/eagle-ui-synth/ (tools/refharness/uisteps with
// BEAGLE_TESTDATA=synth). Captures are material from Eagle and are only
// ever in the validation folder.
func UIRef(p string) string {
	if Synth() {
		p = strings.Replace(filepath.ToSlash(p), "docs/ref/eagle-ui/", "docs/ref/eagle-ui-synth/", 1)
	}
	return Data(p)
}
