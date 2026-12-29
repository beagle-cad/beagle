package ulp

import (
	"strings"
	"syscall"
	"unsafe"
)

// systemShortDateTime is the user's short date and time format from
// Windows (GetLocaleInfoEx LOCALE_SSHORTDATE, LOCALE_SSHORTTIME), in
// t2string's notation ("M/d/yyyy h:mm AP" in the US).
func systemShortDateTime() string {
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GetLocaleInfoEx")
	if k.Find() != nil {
		return ""
	}
	get := func(lctype uint32) string {
		buf := make([]uint16, 128)
		n, _, _ := k.Call(0, uintptr(lctype), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	d, t := get(0x1F), get(0x79) // LOCALE_SSHORTDATE, LOCALE_SSHORTTIME
	if d == "" || t == "" {
		return ""
	}
	return windowsPicture(d) + " " + windowsPicture(t)
}

// windowsPicture turns a Windows date/time picture into t2string's
// notation: tt is AP, H (24 hours) is h (t2string's h is 0-23 without AP).
func windowsPicture(p string) string {
	p = strings.ReplaceAll(p, "tt", "AP")
	p = strings.ReplaceAll(p, "t", "A")
	return strings.ReplaceAll(p, "H", "h")
}
