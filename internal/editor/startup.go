package editor

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

// DefaultStartupScript is Beagle's own startup script (beagle.scr).
//
//go:embed beagle.scr
var DefaultStartupScript string

// StartupScriptPath is where a user's own beagle.scr is looked for.
func StartupScriptPath() string { return filepath.Join(filepath.Dir(SettingsPath()), "beagle.scr") }

// LoadStartupScript returns the user's beagle.scr, or the default.
func LoadStartupScript() string {
	if b, err := os.ReadFile(StartupScriptPath()); err == nil {
		return string(b)
	}
	return DefaultStartupScript
}

// scriptSection returns the lines of a startup script that apply to an
// editor label: the lines before the first label, then the section of the
// label (up to the next label).
func scriptSection(script, label string) string {
	var b strings.Builder
	cur := ""
	for _, line := range strings.SplitAfter(script, "\n") {
		t := strings.TrimRight(line, "\r\n")
		if len(t) >= 4 && t[3] == ':' && strings.TrimSpace(t[4:]) == "" {
			switch strings.ToUpper(t[:3]) {
			case "SCH", "BRD", "LBR", "PAC", "SYM", "DEV":
				cur = strings.ToUpper(t[:3])
				continue
			}
		}
		if cur == "" || cur == label {
			b.WriteString(line)
		}
	}
	return b.String()
}

// RunStartup runs the startup script section for this editor. The GUI sets
// StartupScript and calls it after opening a drawing; library mode changes
// run it again.
func (e *Editor) RunStartup() error {
	if e.StartupScript == "" {
		return nil
	}
	// The script may run from inside a command (EDIT in a library); keep
	// that command active afterwards.
	active, name, stmt := e.active, e.activeName, e.newStmt
	defer func() { e.active, e.activeName, e.newStmt = active, name, stmt }()
	e.active, e.activeName, e.newStmt = nil, "", true
	return e.Exec(scriptSection(e.StartupScript, e.ScriptLabel()))
}
