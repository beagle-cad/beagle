package autoroute

import (
	"syscall"
	"unsafe"
)

var globalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// availableMemory returns the physical memory free for use, in bytes (0:
// unknown).
func availableMemory() uint64 {
	var st struct {
		length, memoryLoad                 uint32
		totalPhys, availPhys               uint64
		totalPageFile, availPageFile       uint64
		totalVirtual, availVirtual, extVir uint64
	}
	st.length = uint32(unsafe.Sizeof(st))
	if r, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return 0
	}
	return st.availPhys
}
