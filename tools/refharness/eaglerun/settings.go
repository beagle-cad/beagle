package eaglerun

import (
	"regexp"
	"strings"
)

// Entries of an Eagle settings file that say what its user worked on: the
// recent files, and what was last added or typed as a value, name or text
// (the layer presets and bus names of the command popups stay).
var settingsPersonal = regexp.MustCompile(`^(Recent\.|Cam\.RecentCAMFiles\.|Printer\.Name |Project\.Dir |[A-Za-z]+\.CommandPopup\.)`)
var settingsKept = regexp.MustCompile(`^[A-Za-z]+\.CommandPopup\.(Display|Bus)\.`)

// Eagle's own values for the folders of Options > Directories.
var settingsDirs = map[string]string{
	"Cam": "$HOME/EAGLE/cam", "Dbl": "$HOME/EAGLE/design blocks", "Dru": "$HOME/EAGLE/design rules",
	"Epf": "$HOME/EAGLE/projects", "Lbr": "$HOME/EAGLE/libraries", "Scr": "$HOME/EAGLE/scripts",
	"Sim": "$EAGLEDIR/ngspice/bin", "SimModels": "$HOME/EAGLE/spice", "Ulp": "$HOME/EAGLE/ulps",
}

var settingsDir = regexp.MustCompile(`^Directories\.([A-Za-z]+) = "(.*)"$`)

// CleanSettings returns an Eagle settings file without what is its user's
// own: recent files, the history of the command popups, the printer, and
// folders of Options > Directories other than Eagle's (those become
// Eagle's again). Display options, key assignments and window sizes stay,
// so that Eagle looks the same. tools/eaglefiles.py does the same.
func CleanSettings(b []byte) []byte {
	var out []string
	for _, line := range strings.SplitAfter(string(b), "\n") {
		text := strings.TrimRight(line, "\r\n")
		if settingsPersonal.MatchString(text) && !settingsKept.MatchString(text) {
			continue
		}
		if m := settingsDir.FindStringSubmatch(text); m != nil {
			if def, ok := settingsDirs[m[1]]; ok && !settingsOwnDirs(m[2]) {
				line = "Directories." + m[1] + ` = "` + def + `"` + line[len(text):]
			}
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, ""))
}

// settingsOwnDirs reports whether every folder of a path list starts at
// one of Eagle's variables.
func settingsOwnDirs(v string) bool {
	for _, d := range strings.Split(v, ";") {
		if d != "" && !strings.HasPrefix(d, "$HOME") && !strings.HasPrefix(d, "$EAGLEDIR") {
			return false
		}
	}
	return true
}
