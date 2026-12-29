package editor

import (
	"strings"

	"beagle/internal/eagle"
)

// A device names its 3D models by URN (<package3dinstance package3d_urn>),
// and the library holding the device must define each one in <packages3d>.
// Eagle refuses to open a file where it does not ("attribute
// 'package3d_urn' references undefined object ... in tag
// <package3dinstance>"), so copying a device into a drawing copies the 3D
// packages it names, as Eagle does.

// findPackage3d returns l's 3D package with the URN, or nil.
func findPackage3d(l *eagle.Library, urn string) *eagle.Package3d {
	if l == nil || l.Packages3d == nil {
		return nil
	}
	for _, p := range l.Packages3d.Package3ds {
		if p.Urn == urn {
			return p
		}
	}
	return nil
}

// each3dRef calls f for each 3D reference of dst's devices; f returns
// false to drop the reference.
func each3dRef(dst *eagle.Library, f func(urn string) bool) {
	if dst == nil || dst.Devicesets == nil {
		return
	}
	for _, ds := range dst.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, dev := range ds.Devices.Devices {
			pi := dev.Package3dinstances
			if pi == nil {
				continue
			}
			keep := pi.Package3dinstances[:0]
			for _, in := range pi.Package3dinstances {
				if f(in.Package3dUrn) {
					keep = append(keep, in)
				}
			}
			pi.Package3dinstances = keep
			if len(keep) == 0 && len(pi.Unknown) == 0 && len(pi.Extra) == 0 {
				dev.Package3dinstances = nil
			}
		}
	}
}

// link3d makes each 3D reference of dst's devices resolve: a 3D package
// dst lacks is copied from the first of srcs that defines it, and a
// reference none of them defines is dropped (the device keeps its
// footprint; only the 3D model link goes).
func link3d(dst *eagle.Library, srcs ...*eagle.Library) {
	each3dRef(dst, func(urn string) bool {
		if findPackage3d(dst, urn) != nil {
			return true
		}
		for _, s := range srcs {
			if p := findPackage3d(s, urn); p != nil {
				if dst.Packages3d == nil {
					dst.Packages3d = eagle.NewPackages3d()
				}
				dst.Packages3d.Package3ds = append(dst.Packages3d.Package3ds, eagle.Clone(p))
				return true
			}
		}
		return false
	})
}

// dangling3d reports whether a library has a 3D reference it does not
// define.
func dangling3d(l *eagle.Library) bool {
	bad := false
	if l == nil || l.Devicesets == nil {
		return false
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, dev := range ds.Devices.Devices {
			if dev.Package3dinstances == nil {
				continue
			}
			for _, in := range dev.Package3dinstances.Package3dinstances {
				bad = bad || findPackage3d(l, in.Package3dUrn) == nil
			}
		}
	}
	return bad
}

// repair3d, before saving, resolves the drawing's dangling 3D references:
// from the library of the same name in use, else by dropping them, so
// Eagle can open the file.
func (e *Editor) repair3d() {
	if e.File == nil || e.File.Drawing == nil {
		return
	}
	d := e.File.Drawing
	var libs []*eagle.Library
	if d.Library != nil {
		libs = append(libs, d.Library)
	}
	for _, ls := range []*eagle.Libraries{schLibs(d), brdLibs(d)} {
		if ls != nil {
			libs = append(libs, ls.Libraries...)
		}
	}
	for _, l := range libs {
		if !dangling3d(l) {
			continue
		}
		var srcs []*eagle.Library
		if l != d.Library {
			name := l.Name.Or("")
			for _, s := range e.usedLibrariesNamed(name) {
				if strings.EqualFold(s.Name.Or(""), name) || libMatches(s, name) {
					srcs = append(srcs, s)
				}
			}
		}
		link3d(l, srcs...)
	}
}

func schLibs(d *eagle.Drawing) *eagle.Libraries {
	if d.Schematic == nil {
		return nil
	}
	return d.Schematic.Libraries
}

func brdLibs(d *eagle.Drawing) *eagle.Libraries {
	if d.Board == nil {
		return nil
	}
	return d.Board.Libraries
}
