package main

// The GLFW library is linked in by the imgui backend; Beagle only switches
// contexts to read back the windows it owns.

/*
#include <stdint.h>
typedef struct GLFWwindow GLFWwindow;
extern void glfwMakeContextCurrent(GLFWwindow* window);
extern GLFWwindow* glfwGetCurrentContext(void);
static uintptr_t beagleCurrentContext(void) { return (uintptr_t)glfwGetCurrentContext(); }
static void beagleMakeCurrent(uintptr_t w) { glfwMakeContextCurrent((GLFWwindow*)w); }
*/
import "C"

// currentContext and makeCurrent take GLFW window handles (as imgui's
// viewports hold them).
func currentContext() uintptr { return uintptr(C.beagleCurrentContext()) }
func makeCurrent(w uintptr)   { C.beagleMakeCurrent(C.uintptr_t(w)) }
