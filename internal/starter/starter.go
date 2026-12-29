// Package starter holds what Beagle brings along for a new user: part
// libraries, CAM jobs and design rules of its own. They are written to
// the user's Beagle folder (Documents\Beagle) at the first start, and the
// directory settings that are empty are set to that folder's subfolders.
// An Eagle installation's folders are never used unless the user adds
// them (EagleDirs; Options > Directories > Add EAGLE folders).
package starter

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/editor"
)

//go:embed all:files
var files embed.FS

// The subfolders of the Beagle folder (and of Eagle's Documents\EAGLE).
const (
	Libraries    = "libraries"
	DesignBlocks = "design blocks"
	DesignRules  = "design rules"
	Ulps         = "ulps"
	Scripts      = "scripts"
	Cam          = "cam"
	Projects     = "projects"
)

// Subfolders lists them in the order of Options > Directories.
var Subfolders = []string{Libraries, DesignBlocks, DesignRules, Ulps, Scripts, Cam, Projects}

// Base returns the user's Beagle folder: BEAGLE_HOME, else a Beagle
// folder beside a settings file named by BEAGLE_SETTINGS (tests never
// touch the user's documents), else Documents\Beagle.
func Base() string {
	if d := os.Getenv("BEAGLE_HOME"); d != "" {
		return d
	}
	if p := os.Getenv("BEAGLE_SETTINGS"); p != "" {
		return filepath.Join(filepath.Dir(p), "Beagle")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "Beagle")
}

// lists are the directory settings by subfolder.
func lists(s *editor.Settings) map[string]*[]string {
	return map[string]*[]string{Libraries: &s.LibraryPath, DesignBlocks: &s.DblPath, DesignRules: &s.DruPath,
		Ulps: &s.UlpPath, Scripts: &s.ScriptPath, Cam: &s.CamPath, Projects: &s.ProjectPath}
}

// Defaults sets the directory settings that are empty to the subfolders
// of base.
func Defaults(s *editor.Settings, base string) {
	if len(s.DblPath) == 0 {
		// Older settings files name them in a preference.
		for _, p := range strings.Split(s.Pref("Directories.DesignBlocks", ""), ";") {
			if p = strings.TrimSpace(p); p != "" {
				s.DblPath = append(s.DblPath, p)
			}
		}
	}
	for sub, l := range lists(s) {
		if len(*l) == 0 {
			*l = []string{filepath.Join(base, sub)}
		}
	}
}

// Install makes the subfolders of base and writes the starter files that
// are not there. A file the user changed or a newer one is never
// replaced; a file the user deleted comes back only when its folder is
// gone as well (the folder is made once, with its files).
func Install(base string) error {
	for _, sub := range Subfolders {
		dir := filepath.Join(base, sub)
		if _, err := os.Stat(dir); err == nil {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		entries, err := fs.ReadDir(files, "files/"+sub)
		if err != nil {
			continue // no starter files for this folder
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			b, err := files.ReadFile("files/" + sub + "/" + e.Name())
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// Setup is what a start does: the starter files in the user's Beagle
// folder, and the empty directory settings set to it. The files are
// written only when a setting is going to name the folder.
func Setup(s *editor.Settings) {
	base := Base()
	for _, l := range lists(s) {
		if len(*l) == 0 {
			Install(base) // a folder that cannot be made is just empty
			break
		}
	}
	Defaults(s, base)
}

// EagleDirs returns the folders of an Eagle installation that exist, by
// subfolder: those of Documents\EAGLE and, for libraries, the managed
// libraries Eagle downloaded (AppData\Roaming\Eagle\lbr).
func EagleDirs() map[string][]string {
	out := map[string][]string{}
	home, _ := os.UserHomeDir()
	for _, sub := range Subfolders {
		if d := filepath.Join(home, "Documents", "EAGLE", sub); isDir(d) {
			out[sub] = append(out[sub], d)
		}
	}
	if d := os.Getenv("APPDATA"); d != "" && isDir(filepath.Join(d, "Eagle", "lbr")) {
		out[Libraries] = append(out[Libraries], filepath.Join(d, "Eagle", "lbr"))
	}
	return out
}

// AddEagleDirs appends Eagle's folders to the directory settings that do
// not name them yet and returns how many it added.
func AddEagleDirs(s *editor.Settings) int {
	n := 0
	ls := lists(s)
	for sub, dirs := range EagleDirs() {
		for _, d := range dirs {
			if !has(*ls[sub], d) {
				*ls[sub] = append(*ls[sub], d)
				n++
			}
		}
	}
	return n
}

func has(list []string, dir string) bool {
	for _, p := range list {
		if strings.EqualFold(filepath.Clean(p), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// MissingEagleDirs returns the folders of an Eagle installation that the
// directory settings do not name, by subfolder, and whether any Eagle
// folder was found at all.
func MissingEagleDirs(s *editor.Settings) (missing map[string][]string, found bool) {
	missing = map[string][]string{}
	ls := lists(s)
	for sub, dirs := range EagleDirs() {
		for _, d := range dirs {
			found = true
			if !has(*ls[sub], d) {
				missing[sub] = append(missing[sub], d)
			}
		}
	}
	return missing, found
}
