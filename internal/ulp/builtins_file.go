package ulp

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// The file handling functions: fileerror, fileglob, the file name
// functions, filesize, filetime and fileread.

func init() {
	Register("fileerror", func(c *CallCtx) (Value, error) {
		st := fileStateOf(c.In)
		failed := st.failed
		st.armed, st.failed = true, false
		return Bool(failed), nil
	})
	Register("fileglob", fileglob)
	Register("filedir", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Str(s[:lastSep(s)+1]), err
	})
	Register("filename", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Str(s[lastSep(s)+1:]), err
	})
	Register("fileext", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Str(s[extStart(s):]), err
	})
	Register("filesetext", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		if err != nil {
			return Str(""), err
		}
		ext, err := argStr(c, 1)
		return Str(s[:extStart(s)] + ext), err
	})
	Register("filesize", func(c *CallCtx) (Value, error) {
		info, err := statArg(c)
		if err != nil || info == nil {
			return Int(0), err
		}
		return Int(info.Size()), nil
	})
	Register("filetime", func(c *CallCtx) (Value, error) {
		info, err := statArg(c)
		if err != nil || info == nil {
			return Int(0), err
		}
		return Int(info.ModTime().Unix()), nil
	})
	Register("fileread", func(c *CallCtx) (Value, error) {
		r, err := c.Ref(0)
		if err != nil {
			return Int(0), err
		}
		name, err := argStr(c, 1)
		if err != nil {
			return Int(0), err
		}
		data, rerr := os.ReadFile(resolve(c, name))
		if rerr != nil {
			clearDest(r)
			return Int(0), FileError(c.In, fmt.Errorf("can't read file '%s': %v", name, ioReason(rerr)))
		}
		return storeData(r, data)
	})
}

// fileState is a run's fileerror() state: an I/O error stops the program
// until fileerror() has been called once; after that, errors only show a
// warning and are remembered for the next fileerror() call.
type fileState struct {
	armed  bool
	failed bool
}

func fileStateOf(in *Interp) *fileState {
	if st, ok := in.Data["ulp.fileerror"].(*fileState); ok {
		return st
	}
	st := &fileState{}
	in.Data["ulp.fileerror"] = st
	return st
}

// FileError reports an I/O error of a builtin (output, fileread...)
// following fileerror() semantics: before the program has called
// fileerror() the error stops it (FileError returns the error); after,
// the user gets a warning, the next fileerror() call returns nonzero and
// FileError returns nil so that the program goes on.
func FileError(in *Interp, err error) error {
	st := fileStateOf(in)
	if !st.armed {
		return err
	}
	st.failed = true
	warn(in, err.Error())
	return nil
}

// ioReason is an OS error without the operation and file name.
func ioReason(err error) error {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err
	}
	return err
}

// statArg stats the file given as argument 0. A file that can't be found
// gives a nil info (and 0 from filesize and filetime) and counts as an
// I/O error for fileerror() without stopping the program.
func statArg(c *CallCtx) (os.FileInfo, error) {
	name, err := argStr(c, 0)
	if err != nil {
		return nil, err
	}
	info, serr := os.Stat(resolve(c, name))
	if serr != nil {
		if st := fileStateOf(c.In); st.armed {
			st.failed = true
		}
		return nil, nil
	}
	return info, nil
}

// lastSep is the place of a file name's last directory separator (/ or
// \ or a drive's colon), or -1.
func lastSep(s string) int {
	return strings.LastIndexAny(s, `/\:`)
}

// extStart is where a file name's extension (with its dot) starts: the
// end of the name when it has none.
func extStart(s string) int {
	base := lastSep(s) + 1
	if i := strings.LastIndexByte(s[base:], '.'); i >= 0 {
		return base + i
	}
	return len(s)
}

// clearDest empties a fileread/netget destination.
func clearDest(r Ref) {
	v := r.Get()
	if v.K == KArray && v.A != nil {
		v.A.V = nil
		return
	}
	r.Set(Str(""))
}

// storeData stores data read from a file or the network in dest, by its
// type: a char array gets the raw bytes (returning their count), a string
// array the text's lines without their line ends (returning the line
// count), a string the text up to the first zero byte (returning its
// length). Text has its CR LF line ends turned into LF.
func storeData(r Ref, data []byte) (Value, error) {
	v := r.Get()
	if v.K == KArray && v.A != nil {
		if v.A.Elem == "char" {
			vals := make([]Value, len(data))
			for i, b := range data {
				vals[i] = Char(int64(b))
			}
			v.A.V = vals
			return Int(int64(len(data))), nil
		}
		text := strings.ReplaceAll(cutZero(string(data)), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		if lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		for i, l := range lines {
			lines[i] = strings.TrimSuffix(l, "\r")
		}
		if err := fillStrings(v.A, lines); err != nil {
			return Int(0), err
		}
		return Int(int64(len(lines))), nil
	}
	text := strings.ReplaceAll(cutZero(string(data)), "\r\n", "\n")
	if err := r.Set(Str(text)); err != nil {
		return Int(0), err
	}
	return Int(int64(len(text))), nil
}

func cutZero(s string) string {
	if i := strings.IndexByte(s, 0); i >= 0 {
		return s[:i]
	}
	return s
}

// fileglob is fileglob(&array, pattern): the files matching pattern ('*'
// and '?' in its last part), or the contents of a directory when pattern
// ends with '/'. Names keep the pattern's directory part, use '/' as the
// separator and end with '/' for directories; directories come first,
// then the files, each sorted alphabetically (ignoring case on Windows).
func fileglob(c *CallCtx) (Value, error) {
	a, err := arrayRef(c, 0)
	if err != nil {
		return Int(0), err
	}
	pattern, err := argStr(c, 1)
	if err != nil {
		return Int(0), err
	}
	pattern = strings.ReplaceAll(pattern, `\`, "/")
	dirPart, base := "", pattern
	if i := strings.LastIndexByte(pattern, '/'); i >= 0 {
		dirPart, base = pattern[:i+1], pattern[i+1:]
	}
	var dirs, files []string
	add := func(name string, isDir bool) {
		if isDir {
			dirs = append(dirs, dirPart+name+"/")
		} else {
			files = append(files, dirPart+name)
		}
	}
	if base != "" && !strings.ContainsAny(base, "*?") {
		// A plain name: itself, if it exists.
		if info, err := os.Stat(resolve(c, pattern)); err == nil {
			add(base, info.IsDir())
		}
	} else {
		dir := dirPart
		if dir == "" {
			dir = "."
		}
		entries, err := os.ReadDir(resolve(c, dir))
		if err == nil {
			fold := runtime.GOOS == "windows"
			for _, e := range entries {
				name := e.Name()
				if base != "" && !wildMatch(base, name, fold) {
					continue
				}
				isDir := e.IsDir()
				if e.Type()&os.ModeSymlink != 0 {
					if info, err := os.Stat(filepath.Join(resolve(c, dir), name)); err == nil {
						isDir = info.IsDir()
					}
				}
				add(name, isDir)
			}
		}
	}
	less := func(s []string) func(i, j int) bool {
		return func(i, j int) bool {
			if runtime.GOOS == "windows" {
				a, b := strings.ToLower(s[i]), strings.ToLower(s[j])
				if a != b {
					return a < b
				}
			}
			return s[i] < s[j]
		}
	}
	sort.Slice(dirs, less(dirs))
	sort.Slice(files, less(files))
	all := append(dirs, files...)
	if err := fillStrings(a, all); err != nil {
		return Int(0), err
	}
	return Int(int64(len(all))), nil
}

// wildMatch matches a name against a pattern with '*' (any characters)
// and '?' (one character).
func wildMatch(pattern, name string, fold bool) bool {
	if fold {
		pattern, name = strings.ToLower(pattern), strings.ToLower(name)
	}
	p, n := 0, 0
	star, mark := -1, 0
	for n < len(name) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == name[n]):
			p++
			n++
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, n
			p++
		case star >= 0:
			p = star + 1
			mark++
			n = mark
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}
