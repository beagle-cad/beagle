// Package cmdline parses Eagle's command line options: value options
// ("-Cxxx" or "-C xxx") and flag options ("-N-", "-e+", combined as in
// "-ec-f+"), followed by file names.
package cmdline

import "strings"

// valueOptions take a value: assembly variant, command, tolerances, pens,
// drill rack, script, user settings, aperture wheel, device, page size,
// output, pen diameter, scale, velocity, offsets and CAM job.
const valueOptions = "ACDEFPRSUWdhopsvwxyj"

// Options are a parsed command line.
type Options struct {
	values map[byte]string
	flags  map[byte]bool
	Files  []string
}

// Parse reads the arguments (without the program name).
func Parse(args []string) Options {
	o := Options{values: map[byte]string{}, flags: map[byte]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) < 2 || a[0] != '-' {
			o.Files = append(o.Files, a)
			continue
		}
		if strings.IndexByte(valueOptions, a[1]) >= 0 {
			v := a[2:]
			if v == "" && i+1 < len(args) {
				// "-C xxx": the value follows (it may be empty: -C "").
				i++
				v = args[i]
			}
			o.values[a[1]] = v
			continue
		}
		for j := 1; j < len(a); j++ {
			on := true
			if j+1 < len(a) && (a[j+1] == '+' || a[j+1] == '-') {
				on = a[j+1] == '+'
				o.flags[a[j]] = on
				j++
				continue
			}
			o.flags[a[j]] = on
		}
	}
	return o
}

// Value returns a value option and whether it was given.
func (o Options) Value(c byte) (string, bool) {
	v, ok := o.values[c]
	return v, ok
}

// Flag returns a flag option, or def when it wasn't given.
func (o Options) Flag(c byte, def bool) bool {
	if v, ok := o.flags[c]; ok {
		return v
	}
	return def
}
