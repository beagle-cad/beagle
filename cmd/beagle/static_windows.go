package main

// The C++ parts (Dear ImGui, GLFW) are linked with the GCC runtime
// (libgcc, libstdc++, winpthread) built in, so beagle.exe is a single file
// that needs only Windows' own DLLs.

// #cgo windows LDFLAGS: -static
import "C"
