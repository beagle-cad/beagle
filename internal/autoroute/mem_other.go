//go:build !windows && !linux

package autoroute

// availableMemory returns the physical memory free for use, in bytes (0:
// unknown).
func availableMemory() uint64 { return 0 }
