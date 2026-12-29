package fabcheck

import (
	"os"
	"path/filepath"

	"beagle/internal/cam"
)

// FilesOf are the files job writes for in under dir (those that exist).
func FilesOf(j *cam.Job, in cam.Input, dir string) Files {
	fs := Files{Copper: map[int]string{}, Mask: map[string]string{}, Legend: map[string]string{}, Paste: map[string]string{}}
	for _, f := range cam.Files(j, in) {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if f.Drill {
			fs.Drills = append(fs.Drills, p)
			continue
		}
		o := f.Output
		side := o.LayerType
		switch o.Function {
		case "Copper":
			if f.Copper != 0 {
				fs.Copper[f.Copper] = p
			}
		case "Profile":
			fs.Profile = p
		case "Soldermask":
			fs.Mask[side] = p
		case "Legend":
			fs.Legend[side] = p
		case "Paste":
			fs.Paste[side] = p
		}
	}
	return fs
}
