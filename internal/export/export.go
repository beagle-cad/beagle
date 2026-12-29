// Package export writes the data files of Eagle's EXPORT command: netlists,
// partlists, pinlists, net scripts, SPICE netlists, library directories and
// library scripts, in Eagle's formats (CR LF line ends, columns padded with
// spaces).
package export

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

// Signature is the line Beagle writes where Eagle names its own version.
const Signature = "Beagle, compatible with EAGLE 9.6.1"

// header writes a file's title, source and signature lines, each followed
// by an empty line; comment is the prefix of script formats ("# ", "* ").
func header(b *bytes.Buffer, title, source string, now time.Time, comment string) {
	for _, l := range []string{title, "Exported from " + source + " at " + now.Format("1/2/2006 3:04 PM"), Signature} {
		b.WriteString(comment + l + "\r\n")
		b.WriteString(comment + "\r\n")
	}
}

// table writes rows in columns: each as wide as its widest entry or its
// minimum (only the minimum for fixed columns, which longer entries
// overflow), plus a space; the last column isn't padded.
type table struct {
	min   []int
	fixed []bool
	rows  [][]string
}

func (t *table) add(row ...string) { t.rows = append(t.rows, row) }

func (t *table) write(b *bytes.Buffer) {
	width := append([]int(nil), t.min...)
	for _, r := range t.rows {
		for i, c := range r {
			if i < len(width) && (i >= len(t.fixed) || !t.fixed[i]) {
				width[i] = max(width[i], len(c))
			}
		}
	}
	for _, r := range t.rows {
		if r == nil {
			b.WriteString("\r\n")
			continue
		}
		var l strings.Builder
		for i, c := range r {
			l.WriteString(c)
			if i < len(r)-1 {
				l.WriteString(strings.Repeat(" ", max(width[i]+1-len(c), 1)))
			}
		}
		b.WriteString(l.String() + "\r\n")
	}
}

// naturalLess compares names with numbers by value ("A9" < "A10"), other
// characters by their codes; equal numbers with fewer digits come first
// ("MSOP8" < "MSOP08").
func naturalLess(a, b string) bool {
	tie := 0 // -1: a has the shorter equal number first, 1: b has
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da != "" && db != "" {
			x, _ := strconv.Atoi(da)
			y, _ := strconv.Atoi(db)
			if x != y {
				return x < y
			}
			if tie == 0 && len(da) != len(db) {
				tie = 1
				if len(da) < len(db) {
					tie = -1
				}
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return tie < 0
}

func digits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
