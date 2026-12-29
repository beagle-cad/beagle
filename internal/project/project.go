// Package project keeps a project's state between sessions, as Eagle's
// eagle.epf does: the drawings that were open, with the sheet and view of
// each. Beagle writes its own file (beagle.project, JSON) in the project
// directory and leaves Eagle's eagle.epf alone.
package project

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// FileName is the project file in a project directory.
const FileName = "beagle.project"

// Window is a drawing that was open.
type Window struct {
	File   string  // relative to the project directory when inside it
	Sheet  int     `json:",omitempty"`
	X, Y   float64 `json:",omitempty"` // view center, mm
	Scale  float64 `json:",omitempty"` // pixels per mm (0: fit)
	Active bool    `json:",omitempty"`
}

// Project is a project's saved state.
type Project struct {
	Windows []Window
}

// Is tells whether a directory holds a Beagle project file.
func Is(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, FileName))
	return err == nil
}

// Load reads a project directory's file (a missing one is an empty
// project).
func Load(dir string) (*Project, error) {
	p := &Project{}
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, p); err != nil {
		return nil, err
	}
	for i, w := range p.Windows {
		if !filepath.IsAbs(w.File) {
			p.Windows[i].File = filepath.Join(dir, w.File)
		}
	}
	return p, nil
}

// Save writes the project file; drawings inside the directory are stored
// with relative paths, so the project can be moved.
func (p *Project) Save(dir string) error {
	out := Project{}
	for _, w := range p.Windows {
		if rel, err := filepath.Rel(dir, w.File); err == nil && filepath.IsLocal(rel) {
			w.File = rel
		}
		out.Windows = append(out.Windows, w)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, FileName), b, 0o644)
}
