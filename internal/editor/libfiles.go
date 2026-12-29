package editor

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// LibraryFiles lists the .lbr files in the library directories, including
// one level of subdirectories (Eagle keeps each managed library in a
// folder of its own), sorted by file name.
func (s *Settings) LibraryFiles() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		k := strings.ToLower(p)
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	for _, dir := range s.LibraryPath {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, en := range ents {
			p := filepath.Join(dir, en.Name())
			if en.IsDir() {
				m, _ := filepath.Glob(filepath.Join(p, "*.lbr"))
				for _, q := range m {
					add(q)
				}
			} else if strings.EqualFold(filepath.Ext(en.Name()), ".lbr") {
				add(p)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(filepath.Base(out[i])) < strings.ToLower(filepath.Base(out[j]))
	})
	return out
}

// UsedLibraryFiles returns the libraries in use: all libraries in the
// library path, as in Eagle, until USE (or the control panel) changes the
// selection.
func (s *Settings) UsedLibraryFiles() []string {
	if !s.UsedExplicit && len(s.Used) == 0 {
		return s.LibraryFiles()
	}
	var out []string
	for _, p := range s.Used {
		if !strings.HasPrefix(strings.ToLower(p), "urn:") {
			out = append(out, p)
		}
	}
	return out
}

// IsUsed reports whether a library file is in use.
func (s *Settings) IsUsed(path string) bool {
	for _, u := range s.UsedLibraryFiles() {
		if strings.EqualFold(u, path) {
			return true
		}
	}
	return false
}

// explicitUse turns the implicit "all libraries" selection into a list
// before USE or the control panel changes it.
func (s *Settings) explicitUse() {
	if s.UsedExplicit || len(s.Used) > 0 {
		s.UsedExplicit = true
		return
	}
	s.Used = append(s.LibraryFiles(), s.Used...)
	s.UsedExplicit = true
}

// SetUsed marks a library file as in use or not (control panel).
func (s *Settings) SetUsed(path string, used bool) {
	s.explicitUse()
	if used {
		s.addUsed(path)
		return
	}
	var keep []string
	for _, u := range s.Used {
		if !strings.EqualFold(u, path) {
			keep = append(keep, u)
		}
	}
	s.Used = keep
}

// LoadLibraries reads library files, several at once (the first ADD of a
// session reads all libraries in use). Files that fail are skipped.
func LoadLibraries(paths []string) []*LoadedLibrary {
	out := make([]*LoadedLibrary, len(paths))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if l, err := LoadLibrary(p); err == nil {
				out[i] = &LoadedLibrary{Path: p, Lib: l}
			}
		}()
	}
	wg.Wait()
	var ok []*LoadedLibrary
	for _, l := range out {
		if l != nil {
			ok = append(ok, l)
		}
	}
	return ok
}
