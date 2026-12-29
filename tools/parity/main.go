// Command parity checks that Beagle's editing commands behave like Eagle's.
// Each case is a script file in testdata/parity/cases whose first line
// names the base drawing:
//
//	# base: synth-base.sch
//	GRID MM; LAYER 94; LINE (0 0) (10 0);
//
// Other header lines: "# file: name" copies a file from the base folder
// next to the drawing, "# also: name" compares another drawing written,
// "# accept: Title" answers Eagle's dialog of that title with its default
// button, "# error: text" expects both to stop the script with an error
// containing the text, "# known: reason" marks a difference not matched
// yet (reported as KNOWN, not FAIL).
//
// The script is run on a copy of the base file by Eagle (via the hidden
// harness; results are cached until the script or base changes) and by
// Beagle. Both write the drawing, and the files must be identical.
//
// Cases, base drawings and Eagle's results are looked for in
// testdata/parity and in the same place of the validation folder
// (BEAGLE_PRIVATE, see internal/testfix). A case that comes from that
// folder, or uses a drawing kept there, has its results written there too.
// What is not a result (Beagle's file when it differs, pictures of Eagle's
// dialogs) goes to out/parity/<case>.
//
//	parity [-run regexp] [-eagle] [-v]
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/editor"
	"beagle/internal/testfix"
	"beagle/tools/refharness/eaglerun"
	"beagle/tools/valdir"
)

// root is the parity test directory (a variable so tests can point at it).
var root = "testdata/parity"

// cacheOnly skips cases without a current Eagle result instead of running
// Eagle (used by go test).
var cacheOnly bool

// basePath finds a base drawing (or a file beside them).
func basePath(name string) string { return testfix.Data(filepath.Join(root, "base", name)) }

// resultDir is where Eagle's results of a case are kept: in the repository
// when the case and the drawings it uses are, else in the validation
// folder, beside whichever of them is there (its owner/ part before its
// autodesk/ part).
func resultDir(name, path string, script []byte) string {
	dir := filepath.Join(root, "eagle", name)
	files := []string{path, basePath(baseOf(script))}
	for _, f := range headerValues(script, "# file:") {
		files = append(files, basePath(f))
	}
	out := dir
	for _, f := range files {
		if d := valdir.For(f, dir); d != dir && (out == dir || strings.Contains(filepath.ToSlash(d), "/owner/")) {
			out = d
		}
	}
	return out
}

// scratchDir is where a case's by-products go (untracked).
func scratchDir(name string) string {
	return filepath.Join(testfix.Root(), "out", "parity", name)
}

const skipped = "skipped: no cached Eagle result"

func main() {
	run := flag.String("run", "", "only cases matching this regexp")
	force := flag.Bool("eagle", false, "rerun Eagle even when cached")
	verbose := flag.Bool("v", false, "show differences for failing cases")
	newBase := flag.String("newbase", "", "let Eagle create this new, empty drawing (e.g. empty.sch) and store it as a base file")
	flag.Parse()
	if *newBase != "" {
		if err := makeNewBase(*newBase); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	re := regexp.MustCompile(*run)
	files := testfix.Glob(filepath.Join(root, "cases", "*.scr"))
	pass, fail := 0, 0
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".scr")
		if !re.MatchString(name) {
			continue
		}
		ok, msg := runCase(name, f, *force, *verbose)
		known := knownGap(f)
		switch {
		case ok && known != "":
			pass++
			fmt.Printf("PASS %s %s (marked known: remove its # known: line)\n", name, msg)
		case ok:
			pass++
			fmt.Printf("PASS %s %s\n", name, msg)
		case known != "":
			fmt.Printf("KNOWN %s: %s: %s\n", name, known, msg)
		default:
			fail++
			fmt.Printf("FAIL %s: %s\n", name, msg)
		}
	}
	fmt.Printf("%d passed, %d failed\n", pass, fail)
	if fail > 0 {
		os.Exit(1)
	}
}

func baseOf(script []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(script))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "# base:") {
			return strings.TrimSpace(strings.TrimPrefix(l, "# base:"))
		}
	}
	return ""
}

func runCase(name, path string, force, verbose bool) (bool, string) {
	script, err := os.ReadFile(path)
	if err != nil {
		return false, err.Error()
	}
	base := baseOf(script)
	if base == "" {
		return false, "no '# base:' line"
	}
	baseData, err := os.ReadFile(basePath(base))
	if err != nil {
		return false, err.Error()
	}
	h := sha256.Sum256(append(append([]byte{}, script...), baseData...))
	stamp := hex.EncodeToString(h[:8])
	cacheDir := resultDir(name, path, script)
	want := filepath.Join(cacheDir, base)
	if b, err := os.ReadFile(filepath.Join(cacheDir, "stamp")); force || err != nil || string(b) != stamp {
		if cacheOnly {
			return false, skipped
		}
		if err := runEagle(script, base, baseData, cacheDir, scratchDir(name)); err != nil {
			return false, "eagle: " + err.Error()
		}
		os.WriteFile(filepath.Join(cacheDir, "stamp"), []byte(stamp), 0o644)
	}
	if _, err := os.Stat(want); err != nil {
		return false, "no eagle result"
	}
	// Beagle.
	tmp, _ := os.MkdirTemp("", "parity-")
	defer os.RemoveAll(tmp)
	in := filepath.Join(tmp, base)
	os.WriteFile(in, baseData, 0o644)
	sp := filepath.Join(tmp, name+".scr")
	os.WriteFile(sp, prepWork(tmp, script), 0o644)
	// A schematic with a board of the same name next to it opens as a
	// pair (forward and back annotation), as in Eagle.
	e, err := editor.OpenProject(in)
	if err != nil {
		return false, err.Error()
	}
	// Each case starts from default settings, as Eagle does after ResetSettings.
	e.Settings = editor.NewSettings()
	if e.Pair != nil {
		e.Pair.Settings = e.Settings
	}
	// "# error: text" is a case where Eagle stops the script with that
	// message (its dialog answered with "# accept: Error"): Beagle must stop
	// with it too, and the drawings are compared as they are then.
	if err := e.RunScript(sp, os.ReadFile); err != nil {
		want := headerValues(script, "# error:")
		if len(want) == 0 || !strings.Contains(strings.Join(strings.Fields(err.Error()), " "), want[0]) {
			return false, "beagle: " + err.Error()
		}
	} else if want := headerValues(script, "# error:"); len(want) > 0 {
		return false, "beagle: no error, Eagle: " + want[0]
	}
	if err := e.Save(in); err != nil {
		return false, err.Error()
	}
	ok, note := true, ""
	var msgs []string
	for _, f := range append([]string{base}, alsoFiles(script)...) {
		wantData, werr := os.ReadFile(filepath.Join(cacheDir, f))
		got, gerr := os.ReadFile(filepath.Join(tmp, f))
		switch {
		case werr != nil && gerr != nil:
			continue
		case werr != nil:
			ok = false
			msgs = append(msgs, f+": Beagle wrote it, Eagle did not")
			continue
		case gerr != nil:
			ok = false
			msgs = append(msgs, f+": not written by Beagle")
			continue
		case bytes.Equal(got, wantData):
			continue
		case bytes.Equal(canon(got), canon(wantData)):
			note = "(airwire or track order, design rule description or grouprefs order differs)"
			continue
		case nearlyEqual(canon(got), canon(wantData)):
			// A walkaround's corners around pads: Eagle's octagon offsets
			// come out one of its units (3 nm) larger or smaller.
			note = "(coordinates within one Eagle unit)"
			continue
		}
		ok = false
		os.MkdirAll(scratchDir(name), 0o755)
		os.WriteFile(filepath.Join(scratchDir(name), "beagle-"+f), got, 0o644)
		m := f + ": files differ"
		if verbose {
			m += "\n" + diff(string(wantData), string(got))
		}
		msgs = append(msgs, m)
	}
	if !ok {
		return false, strings.Join(msgs, "\n")
	}
	return true, note
}

// runEagle runs a case in Eagle and keeps the drawings it wrote in out,
// pictures of dialogs that stopped it in scratch.
func runEagle(script []byte, base string, baseData []byte, out, scratch string) error {
	os.MkdirAll(out, 0o755)
	work, _ := os.MkdirTemp("", "parity-eagle-")
	defer os.RemoveAll(work)
	in := filepath.Join(work, base)
	os.WriteFile(in, baseData, 0o644)
	sp := filepath.Join(work, "case.scr")
	os.WriteFile(sp, prepWork(work, script), 0o644)
	ws := func(p string) string { return filepath.ToSlash(p) }
	eaglerun.SnapshotDir = filepath.Join(scratch, "dialogs")
	if err := eaglerun.ResetSettings(); err != nil {
		return err
	}
	// "# accept: Title" answers that dialog with its default button (the
	// board area Warning of a size-limited license) instead of failing the case.
	eaglerun.AcceptTitles = headerValues(script, "# accept:")
	defer func() { eaglerun.AcceptTitles = nil }()
	_, err := eaglerun.Run("eagle.exe", []string{"-C", fmt.Sprintf("SCRIPT '%s'; WRITE; QUIT;", ws(sp)), ws(in)}, 120*time.Second)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	for _, extra := range alsoFiles(script) {
		if b, err := os.ReadFile(filepath.Join(work, extra)); err == nil {
			os.WriteFile(filepath.Join(out, extra), b, 0o644)
		} else {
			os.Remove(filepath.Join(out, extra))
		}
	}
	return os.WriteFile(filepath.Join(out, base), b, 0o644)
}

// diff shows differing lines between want and got with a little context.
func diff(want, got string) string {
	w := strings.Split(want, "\n")
	g := strings.Split(got, "\n")
	var b strings.Builder
	i, j, shown := 0, 0, 0
	for i < len(w) && j < len(g) && shown < 12 {
		if w[i] == g[j] {
			i++
			j++
			continue
		}
		fmt.Fprintf(&b, "  line %d\n    eagle:  %s\n    beagle: %s\n", i+1, clip(w[i]), clip(g[j]))
		shown++
		synced := false
		for k := 1; k < 30 && !synced; k++ {
			if i+k < len(w) && w[i+k] == g[j] {
				for m := 0; m < k && shown < 12; m++ {
					fmt.Fprintf(&b, "    eagle only: %s\n", clip(w[i+m]))
				}
				i += k
				synced = true
			} else if j+k < len(g) && g[j+k] == w[i] {
				for m := 0; m < k && shown < 12; m++ {
					fmt.Fprintf(&b, "    beagle only: %s\n", clip(g[j+m]))
				}
				j += k
				synced = true
			}
		}
		if !synced {
			i++
			j++
		}
	}
	if len(w) != len(g) {
		fmt.Fprintf(&b, "  lines: eagle %d, beagle %d\n", len(w), len(g))
	}
	return b.String()
}

func clip(s string) string {
	if len(s) > 150 {
		return s[:150] + "..."
	}
	return s
}

// canonAirwires sorts each run of airwire lines (layer 19) and orders the
// ends of each, because Eagle's choice of the ratsnest's starting node
// depends on internal state that the file does not record.
func canonAirwires(data []byte) []byte {
	lines := strings.SplitAfter(string(data), "\n")
	isAir := func(l string) bool {
		return strings.HasPrefix(l, "<wire ") && strings.Contains(l, `layer="19"`)
	}
	re := regexp.MustCompile(`x1="([^"]*)" y1="([^"]*)" x2="([^"]*)" y2="([^"]*)"`)
	for i := 0; i < len(lines); {
		if !isAir(lines[i]) {
			i++
			continue
		}
		j := i
		for j < len(lines) && isAir(lines[j]) {
			m := re.FindStringSubmatch(lines[j])
			if m != nil && m[1]+","+m[2] > m[3]+","+m[4] {
				lines[j] = strings.Replace(lines[j], m[0], fmt.Sprintf(`x1="%s" y1="%s" x2="%s" y2="%s"`, m[3], m[4], m[1], m[2]), 1)
			}
			j++
		}
		sort.Strings(lines[i:j])
		i = j
	}
	return []byte(strings.Join(lines, ""))
}

// canonTrackOrder sorts each run of a signal's wires, tracks and airwires
// together: the order of a route's wires is Eagle's own (a walkaround's:
// the hull's pieces first, an airwire written among them:
// synth-brd-route-walk-hug), and means nothing.
func canonTrackOrder(data []byte) []byte {
	lines := strings.SplitAfter(string(data), "\n")
	isTrack := func(l string) bool {
		return strings.HasPrefix(l, "<wire ")
	}
	inSignal := false
	for i := 0; i < len(lines); {
		switch {
		case strings.HasPrefix(lines[i], "<signal "):
			inSignal = true
		case strings.HasPrefix(lines[i], "</signal>"):
			inSignal = false
		}
		if !inSignal || !isTrack(lines[i]) {
			i++
			continue
		}
		j := i
		for j < len(lines) && isTrack(lines[j]) {
			j++
		}
		sort.Strings(lines[i:j])
		i = j
	}
	return []byte(strings.Join(lines, ""))
}

var numRe = regexp.MustCompile(`-?\d+\.?\d*`)

// nearlyEqual reports whether two files differ only in numbers no more
// than one Eagle unit (1/320000 mm) apart, line by line.
func nearlyEqual(a, b []byte) bool {
	la, lb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	if len(la) != len(lb) {
		return false
	}
	for i := range la {
		if la[i] == lb[i] {
			continue
		}
		if numRe.ReplaceAllString(la[i], "#") != numRe.ReplaceAllString(lb[i], "#") {
			return false
		}
		na, nb := numRe.FindAllString(la[i], -1), numRe.FindAllString(lb[i], -1)
		for k := range na {
			x, err1 := strconv.ParseFloat(na[k], 64)
			y, err2 := strconv.ParseFloat(nb[k], 64)
			if err1 != nil || err2 != nil || math.Abs(x-y) > 1.5/320000 {
				return false
			}
		}
	}
	return true
}

// prepWork copies the extra files a case names with "# file: name" lines
// from the base directory into the work directory, and replaces %WORK% in
// the script with the work directory (forward slashes, as Eagle prefers).
func prepWork(work string, script []byte) []byte {
	for _, line := range strings.Split(string(script), "\n") {
		line = strings.TrimSpace(line)
		if f, ok := strings.CutPrefix(line, "# file:"); ok {
			f = strings.TrimSpace(f)
			if b, err := os.ReadFile(basePath(f)); err == nil {
				os.MkdirAll(filepath.Dir(filepath.Join(work, f)), 0o755)
				os.WriteFile(filepath.Join(work, f), b, 0o644)
			}
		}
	}
	return []byte(strings.ReplaceAll(string(script), "%WORK%", filepath.ToSlash(work)))
}

// makeNewBase has Eagle create a new drawing (the file does not exist yet)
// and write it, giving Eagle's defaults for new files.
func makeNewBase(name string) error {
	work, _ := os.MkdirTemp("", "parity-new-")
	defer os.RemoveAll(work)
	in := filepath.Join(work, name)
	eaglerun.SnapshotDir = filepath.Join(scratchDir("newbase"), "dialogs")
	if err := eaglerun.ResetSettings(); err != nil {
		return err
	}
	if _, err := eaglerun.Run("eagle.exe", []string{"-C", "WRITE; QUIT;", filepath.ToSlash(in)}, 120*time.Second); err != nil {
		return err
	}
	b, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "base", name), b, 0o644)
}

// knownGap is a case's "# known: reason" line: a difference from Eagle
// that is not matched yet; the case is reported as
// KNOWN (and skipped by go test) instead of failing.
func knownGap(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if v := headerValues(b, "# known:"); len(v) > 0 {
		return v[0]
	}
	return ""
}

// headerValues returns the values of a case's header lines with prefix.
func headerValues(script []byte, prefix string) []string {
	var out []string
	for _, line := range strings.Split(string(script), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// alsoFiles returns the extra output files a case compares, named with
// "# also: name" lines (for example the board of a schematic/board pair).
func alsoFiles(script []byte) []string {
	var out []string
	for _, line := range strings.Split(string(script), "\n") {
		if f, ok := strings.CutPrefix(strings.TrimSpace(line), "# also:"); ok {
			out = append(out, strings.TrimSpace(f))
		}
	}
	return out
}

// canon normalizes what may legitimately differ: airwire order (see
// canonAirwires), the wording of design rules descriptions and the order
// of group names in grouprefs.
func canon(data []byte) []byte {
	var out []string
	inRules, inDesc := false, false
	for _, l := range strings.Split(string(canonTrackOrder(canonAirwires(data))), "\n") {
		switch {
		case strings.HasPrefix(l, "<designrules"):
			inRules = true
		case strings.HasPrefix(l, "</designrules>"):
			inRules = false
		}
		if inRules && strings.HasPrefix(l, "<description") {
			inDesc = true
		}
		if inDesc {
			if strings.Contains(l, "</description>") {
				inDesc = false
			}
			continue
		}
		out = append(out, sortGrouprefs(l))
	}
	return []byte(strings.Join(out, "\n"))
}

var grouprefsRe = regexp.MustCompile(`grouprefs="([^"]*)"`)

// sortGrouprefs sorts the group names of a grouprefs attribute: Eagle
// writes an object's groups in an order that varies from run to run.
func sortGrouprefs(l string) string {
	return grouprefsRe.ReplaceAllStringFunc(l, func(m string) string {
		names := strings.Fields(grouprefsRe.FindStringSubmatch(m)[1])
		sort.Strings(names)
		return `grouprefs="` + strings.Join(names, " ") + `"`
	})
}
