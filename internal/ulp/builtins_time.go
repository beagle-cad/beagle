package ulp

import (
	"strconv"
	"strings"
	"time"
)

// The time functions. Times are seconds since 1970-01-01 UTC, as ints; the
// t2... functions give local time.

// timeLocation is the local time zone of the t2... functions (tests set
// it).
var timeLocation = time.Local

// StartKey is the Interp.Data key of the time.Time a run started at, the
// origin of timems(). When nobody set it, the first timems() call sets it.
const StartKey = "ulp.start"

func init() {
	Register("time", func(c *CallCtx) (Value, error) {
		return Int(time.Now().Unix()), nil
	})
	Register("timems", func(c *CallCtx) (Value, error) {
		start, ok := c.In.Data[StartKey].(time.Time)
		if !ok {
			start = time.Now()
			c.In.Data[StartKey] = start
		}
		return Int(time.Since(start).Milliseconds() % 86400000), nil
	})
	part := func(name string, f func(t time.Time) int) {
		Register(name, func(c *CallCtx) (Value, error) {
			t, err := argInt(c, 0)
			if err != nil {
				return Int(0), err
			}
			return Int(int64(f(time.Unix(t, 0).In(timeLocation)))), nil
		})
	}
	part("t2day", func(t time.Time) int { return t.Day() })
	part("t2dayofweek", func(t time.Time) int { return int(t.Weekday()) })
	part("t2hour", func(t time.Time) int { return t.Hour() })
	part("t2minute", func(t time.Time) int { return t.Minute() })
	part("t2month", func(t time.Time) int { return int(t.Month()) - 1 })
	part("t2second", func(t time.Time) int { return t.Second() })
	part("t2year", func(t time.Time) int { return t.Year() })
	Register("t2string", func(c *CallCtx) (Value, error) {
		t, err := argInt(c, 0)
		if err != nil {
			return Str(""), err
		}
		format := ""
		if c.N() > 1 {
			if format, err = argStr(c, 1); err != nil {
				return Str(""), err
			}
		}
		return Str(t2string(t, format)), nil
	})
}

// t2string formats a time. Without a format it gives the system's short
// date and time, as Eagle 9.6.1 does ("1/31/2000 4:05 PM" in the US; the
// manual's "Wed Oct 11 13:50:10 2000" is not what it writes). A format has
// these expressions:
// d dd ddd dddd (day), M MM MMM MMMM (month), yy yyyy (year), h hh
// (hour, 1 to 12 with AP or ap in the format), m mm (minute), s ss
// (second), z zzz (milliseconds, always 0), AP ap (AM/PM); a U first
// gives UTC. Text in single quotes is copied (two quotes in a row give one);
// any other character is copied too.
func t2string(secs int64, format string) string {
	loc := timeLocation
	if strings.HasPrefix(format, "U") {
		loc = time.UTC
		format = format[1:]
	}
	t := time.Unix(secs, 0).In(loc)
	if format == "" {
		format = shortDateTime()
	}
	ampm := strings.Contains(format, "AP") || strings.Contains(format, "ap")
	var b strings.Builder
	run := func(i int) int { // the length of the run of format[i]
		j := i
		for j < len(format) && format[j] == format[i] {
			j++
		}
		return j - i
	}
	two := func(n int) string {
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	for i := 0; i < len(format); {
		ch := format[i]
		switch ch {
		case '\'':
			if i+1 < len(format) && format[i+1] == '\'' {
				b.WriteByte('\'')
				i += 2
				continue
			}
			j := strings.IndexByte(format[i+1:], '\'')
			if j < 0 {
				b.WriteString(format[i+1:])
				i = len(format)
				continue
			}
			b.WriteString(format[i+1 : i+1+j])
			i += j + 2
			continue
		case 'A', 'a':
			if i+1 < len(format) && format[i+1] == ch+'P'-'A' {
				s := "AM"
				if t.Hour() >= 12 {
					s = "PM"
				}
				if ch == 'a' {
					s = strings.ToLower(s)
				}
				b.WriteString(s)
				i += 2
				continue
			}
		case 'd', 'M', 'y', 'h', 'm', 's', 'z':
			n := run(i)
			w := n
			switch ch {
			case 'd':
				if w > 4 {
					w = 4
				}
				switch w {
				case 1:
					b.WriteString(strconv.Itoa(t.Day()))
				case 2:
					b.WriteString(two(t.Day()))
				case 3:
					b.WriteString(t.Weekday().String()[:3])
				case 4:
					b.WriteString(t.Weekday().String())
				}
			case 'M':
				if w > 4 {
					w = 4
				}
				switch w {
				case 1:
					b.WriteString(strconv.Itoa(int(t.Month())))
				case 2:
					b.WriteString(two(int(t.Month())))
				case 3:
					b.WriteString(t.Month().String()[:3])
				case 4:
					b.WriteString(t.Month().String())
				}
			case 'y':
				switch {
				case w >= 4:
					w = 4
					b.WriteString(strconv.Itoa(t.Year()))
				case w >= 2:
					w = 2
					b.WriteString(two(t.Year() % 100))
				default:
					b.WriteByte('y') // a lone y isn't an expression
				}
			case 'h', 'm', 's':
				if w > 2 {
					w = 2
				}
				v := t.Second()
				switch ch {
				case 'h':
					v = t.Hour()
					if ampm {
						if v = v % 12; v == 0 {
							v = 12
						}
					}
				case 'm':
					v = t.Minute()
				}
				if w == 1 {
					b.WriteString(strconv.Itoa(v))
				} else {
					b.WriteString(two(v))
				}
			case 'z':
				if w >= 3 {
					w = 3
					b.WriteString("000")
				} else {
					w = 1
					b.WriteString("0")
				}
			}
			i += w
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

// shortDateTime is the format t2string uses without one: the system's,
// else the US one. A variable for tests.
var shortDateTime = func() string {
	if f := systemShortDateTime(); f != "" {
		return f
	}
	return "M/d/yyyy h:mm AP"
}
