package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/cam"
	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/starter"
	"beagle/internal/ulp"
)

var descCache = map[string]string{}

// describeFile returns the description shown in the control panel: the
// <description> of a drawing or library, or the leading comment of a text
// file.
func describeFile(p string) string {
	if d, ok := descCache[p]; ok {
		return d
	}
	d := describeFileUncached(p)
	descCache[p] = d
	return d
}

// describeFileUncached reads a file's description (no cache: safe off
// the GUI's goroutine).
func describeFileUncached(p string) string {
	d := ""
	switch strings.ToLower(filepath.Ext(p)) {
	case ".ulp":
		// Eagle shows a ULP's #usage text.
		if b, err := os.ReadFile(p); err == nil {
			d = stripTags(ulp.Usage(string(b)))
		}
		if d == "" {
			d = "(no description)"
		}
	case ".dbl":
		if b, err := eagle.ReadDesignBlockFile(p); err == nil {
			d = stripTags(b.Description)
			var parts []string
			if b.Schematic() != nil {
				parts = append(parts, "schematic")
			}
			if b.Board() != nil {
				parts = append(parts, "board")
			}
			d = strings.TrimSpace(d + "\n\nDesign block: " + strings.Join(parts, " and "))
			for _, a := range b.Attributes {
				d += "\n" + a.Name + " = " + a.Value
			}
		} else {
			d = err.Error()
		}
	case ".cam":
		// A CAM job's description (Eagle's: "EAGLE default 2 layer CAM job.").
		if j, err := cam.LoadJob(p); err == nil {
			d = j.Description()
		}
	case ".sch", ".brd", ".lbr":
		if f, err := eagle.ReadFile(p); err == nil && f.Drawing != nil {
			var desc *eagle.Description
			switch {
			case f.Drawing.Library != nil:
				desc = f.Drawing.Library.Description
			case f.Drawing.Schematic != nil:
				desc = f.Drawing.Schematic.Description
			case f.Drawing.Board != nil:
				desc = f.Drawing.Board.Description
			}
			if desc != nil {
				d = stripTags(desc.Text)
			}
			if d == "" {
				d = "(no description)"
			}
		} else if err != nil {
			d = err.Error()
		}
	default:
		if f, err := os.Open(p); err == nil {
			sc := bufio.NewScanner(f)
			var lines []string
			for sc.Scan() && len(lines) < 40 {
				lines = append(lines, sc.Text())
			}
			f.Close()
			d = strings.Join(lines, "\n")
		}
	}
	return d
}

// stripTags removes the HTML markup that descriptions may contain.
func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// dirDialog edits the directories of the control panel, as Eagle's
// Options/Directories: Libraries, Design Blocks, Design Rules, User
// Language Programs, Scripts, CAM Jobs, Projects, Simulator Path and SPICE
// Models (paths separated by ';'), Include EAGLE examples; OK, Browse... (a
// folder for the field last edited), Set to defaults, Cancel. Beagle's own:
// Add EAGLE folders.
type dirDialog struct {
	opened   bool
	fields   [len(dirLabels)]string
	examples bool
	focus    int
}

// dirLabels are the rows in Eagle's order; dirLists and dirPrefs hold
// their settings.
var dirLabels = [...]string{"Libraries", "Design Blocks", "Design Rules", "User Language Programs", "Scripts",
	"CAM Jobs", "Projects", "Simulator Path", "SPICE Models"}

// dirLists are the settings of the rows Beagle uses (nil: a preference).
func dirLists(s *editor.Settings) [len(dirLabels)]*[]string {
	return [len(dirLabels)]*[]string{&s.LibraryPath, &s.DblPath, &s.DruPath, &s.UlpPath, &s.ScriptPath, &s.CamPath, &s.ProjectPath, nil, nil}
}

// dirUnused notes the rows Beagle has no use for (shown disabled).
var dirUnused = map[int]string{7: "Beagle has no simulator", 8: "Beagle has no simulator"}

// dirPrefs are the preferences of the rows Beagle only keeps.
var dirPrefs = map[int]string{7: "Directories.Simulator", 8: "Directories.Spice"}

// dirValues are the rows' values of a settings.
func dirValues(s *editor.Settings) [len(dirLabels)]string {
	var v [len(dirLabels)]string
	for i, l := range dirLists(s) {
		if l != nil {
			v[i] = strings.Join(*l, ";")
		} else {
			v[i] = s.Pref(dirPrefs[i], "")
		}
	}
	return v
}

func newDirDialog() *dirDialog {
	s := editor.SharedSettings
	return &dirDialog{fields: dirValues(s), examples: s.PrefInt("Directories.IncludeExamples", 1) != 0}
}

func (dd *dirDialog) draw(a *app) {
	if !dd.opened {
		imgui.OpenPopupStr("Directories")
		dd.opened = true
	}
	if !beginModal("Directories", nil, imgui.WindowFlagsAlwaysAutoResize) {
		a.dirDlg = nil
		return
	}
	for i := range dd.fields {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(dirLabels[i])
		imgui.SameLineV(px(152), 0) // Eagle's fields at 152
		imgui.SetNextItemWidth(px(213))
		off := dirUnused[i] != ""
		imgui.BeginDisabledV(off)
		imgui.InputTextWithHint("##dir"+dirLabels[i], "", &dd.fields[i], 0, nil)
		imgui.EndDisabled()
		if off && imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
			tooltip(dirUnused[i])
		}
		if imgui.IsItemActive() {
			dd.focus = i
		}
		noteField("field:"+dirLabels[i], dd.fields[i])
	}
	imgui.BeginDisabled()
	checkbox("Include EAGLE examples", &dd.examples)
	imgui.EndDisabled()
	if imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
		tooltip("Beagle has no examples of its own and does not use an EAGLE installation's")
	}
	// Not in Eagle's dialog: the folders of an Eagle installation, for
	// those who come from it (nothing of Eagle's is used otherwise).
	eagleDirs := starter.EagleDirs()
	imgui.BeginDisabledV(len(eagleDirs) == 0)
	if dialogButton("Add EAGLE folders", imgui.Vec2{X: px(130), Y: 0}) {
		for i, sub := range starter.Subfolders {
			for _, d := range eagleDirs[sub] {
				if !dirListed(dd.fields[i], d) {
					dd.fields[i] = strings.TrimRight(strings.TrimSpace(dd.fields[i])+";"+d, ";")
					dd.fields[i] = strings.TrimLeft(dd.fields[i], ";")
				}
			}
		}
	}
	imgui.EndDisabled()
	if imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
		if len(eagleDirs) == 0 {
			tooltip("No EAGLE folders found (Documents\\EAGLE, AppData\\Roaming\\Eagle\\lbr)")
		} else {
			tooltip("Adds the libraries, design rules, ULPs, scripts, CAM jobs and projects of your EAGLE installation")
		}
	}
	bw := px(78)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		s := editor.SharedSettings
		for i, l := range dirLists(s) {
			if l == nil {
				s.SetPref(dirPrefs[i], strings.TrimSpace(dd.fields[i]))
				continue
			}
			*l = nil
			for _, p := range strings.Split(dd.fields[i], ";") {
				if p = strings.TrimSpace(p); p != "" {
					*l = append(*l, p)
				}
			}
		}
		s.SetPref("Directories.IncludeExamples", strconv.Itoa(b2i(dd.examples)))
		descCache = map[string]string{}
		close = true
	}
	imgui.SameLine()
	if dialogButton("Browse...", imgui.Vec2{X: bw, Y: 0}) && nativeDialogs {
		if p, ok := folderDialog(dirLabels[dd.focus]); ok {
			dd.fields[dd.focus] = p
		}
	}
	imgui.SameLine()
	if dialogButton("Set to defaults", imgui.Vec2{X: px(100), Y: 0}) {
		s := editor.NewSettings()
		starter.Defaults(s, starter.Base())
		dd.fields = dirValues(s)
		dd.examples = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		a.dirDlg = nil
	}
	imgui.EndPopup()
}

// dirListed reports whether a field of the Directories dialog (paths
// separated by ';') names a folder.
func dirListed(field, dir string) bool {
	for _, p := range strings.Split(field, ";") {
		if strings.EqualFold(filepath.Clean(strings.TrimSpace(p)), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

// libraryFiles returns the library files of the library path and the set
// of those in use (lower-case paths), refreshed every few seconds.
func (a *app) libraryFiles() ([]string, map[string]bool) {
	if time.Since(a.libFilesAt) > 3*time.Second {
		s := editor.SharedSettings
		a.libFiles = s.LibraryFiles()
		a.libUsed = map[string]bool{}
		for _, f := range s.UsedLibraryFiles() {
			a.libUsed[strings.ToLower(f)] = true
		}
		a.libFilesAt = time.Now()
	}
	return a.libFiles, a.libUsed
}

// isManagedDir reports Eagle's folder of downloaded (managed) libraries.
func isManagedDir(dir string) bool {
	d := os.Getenv("APPDATA")
	return d != "" && strings.EqualFold(filepath.Clean(dir), filepath.Join(d, "Eagle", "lbr"))
}

// managedAuthors maps the files of Eagle's managed libraries to their
// authors (the Managed Folder column of Eagle's ADD dialog: "Eagle Pcb").
func managedAuthors(path string) string { return managedLibrary(path).author }

// managedLib is what Eagle's settings record of a managed library.
type managedLib struct{ author, version string }

// managedLibrary returns a managed library's author and installed version,
// read once from Eagle's settings file.
var managedLibrary = func() func(path string) managedLib {
	var once sync.Once
	m := map[string]managedLib{}
	return func(path string) managedLib {
		once.Do(func() {
			dir := os.Getenv("APPDATA")
			for _, name := range []string{"eaglerc.usr", "eaglerc"} {
				b, err := os.ReadFile(filepath.Join(dir, "CadSoft", "EAGLE", name))
				if err != nil {
					continue
				}
				paths, authors, versions := map[string]string{}, map[string]string{}, map[string]string{}
				for _, line := range strings.Split(string(b), "\n") {
					k, v, ok := strings.Cut(line, " = ")
					if !ok || !strings.HasPrefix(k, "Lbr.Managed.") {
						continue
					}
					v = strings.Trim(strings.TrimSpace(v), `"`)
					n := strings.TrimPrefix(k, "Lbr.Managed.")
					switch {
					case strings.HasSuffix(n, ".path"):
						paths[strings.TrimSuffix(n, ".path")] = v
					case strings.HasSuffix(n, ".author"):
						authors[strings.TrimSuffix(n, ".author")] = v
					case strings.HasSuffix(n, ".version"):
						versions[strings.TrimSuffix(n, ".version")] = v
					}
				}
				for id, p := range paths {
					m[strings.ToLower(filepath.Clean(p))] = managedLib{titleCase(authors[id]), versions[id]}
				}
				break
			}
		})
		return m[strings.ToLower(filepath.Clean(path))]
	}
}()

// titleCase writes "EAGLE PCB" as Eagle shows it: "Eagle Pcb".
func titleCase(s string) string {
	w := strings.Fields(strings.ToLower(s))
	for i, x := range w {
		w[i] = strings.ToUpper(x[:1]) + x[1:]
	}
	return strings.Join(w, " ")
}

// refreshControl is the Control Panel's View > Refresh (F5): the library
// files are read again at once.
func (a *app) refreshControl() {
	a.libFilesAt = time.Time{}
	a.cpCache = nil
	cpDescMu.Lock()
	cpDesc, cpDescQueued = map[string]string{}, map[string]bool{}
	cpDescMu.Unlock()
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
