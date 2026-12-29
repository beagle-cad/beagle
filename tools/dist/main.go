// Command dist builds the release archive: the two executables, the
// licence, the README and the notices of everything linked into them.
//
//	go run ./tools/dist [-version v] [-o dir]
//
// Run it from the repository's root with the build environment of env.sh
// (the GUI needs cgo). The archive is dir/beagle-<version>-windows-amd64.zip
// with one folder inside.
//
// The executables are built with -trimpath and without symbols or version
// control stamps, and the run fails when one of them still names a folder
// of the machine it was built on. File times in the archive are the day of
// the build at midnight UTC.
package main

import (
	"archive/zip"
	"bytes"
	"debug/buildinfo"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// bundled lists the licences of libraries that come inside a module of
// another name: path is relative to that module's folder.
var bundled = []struct{ name, module, path string }{
	{"Dear ImGui", "github.com/AllenDang/cimgui-go", "cwrappers/imgui/LICENSE.txt"},
	{"GLFW", "github.com/AllenDang/cimgui-go", "thirdparty/glfw/LICENSE.md"},
}

// local lists the notices kept in the repository.
var local = []struct {
	name  string
	files []string
}{
	{"Liberation Sans and Liberation Mono", []string{"third_party/liberation/NOTICE", "third_party/liberation/LICENSE"}},
	{"Hershey Roman Simplex", []string{"third_party/hershey/NOTICE", "third_party/hershey/hershey.txt"}},
}

const toolchainNote = `The executables are linked statically with the GCC and mingw-w64 runtime
libraries (libgcc, libstdc++, the mingw-w64 C runtime and winpthreads) of
the compiler they were built with. libgcc and libstdc++ are licensed under
the GNU General Public License version 3 with the GCC Runtime Library
Exception 3.1, which permits distributing programs linked with them under
terms of the program's own. The mingw-w64 runtime is in the public domain
or under the Zope Public License 2.1; winpthreads is under the MIT and
3-clause BSD licences. Their texts are in the GCC sources (COPYING3,
COPYING.RUNTIME) and the mingw-w64 sources (COPYING,
COPYING.MinGW-w64-runtime, mingw-w64-libraries/winpthreads/COPYING).
`

func main() {
	version := flag.String("version", "dev", "the version in the archive's name")
	out := flag.String("o", "dist", "the folder the archive is written to")
	flag.Parse()
	if err := run(*version, *out); err != nil {
		fmt.Fprintln(os.Stderr, "dist:", err)
		os.Exit(1)
	}
}

func run(version, out string) error {
	if _, err := os.Stat("go.mod"); err != nil {
		return fmt.Errorf("run from the repository's root: %v", err)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("the release is built on windows/amd64, not %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	work, err := os.MkdirTemp("", "beagle-dist")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	exes := []struct{ name, pkg, ldflags string }{
		{"beagle.exe", "./cmd/beagle", `-s -w -extldflags "-static"`},
		{"beaglecon.exe", "./cmd/beaglecon", "-s -w"},
	}
	modules := map[string]string{} // path -> version
	for _, e := range exes {
		path := filepath.Join(work, e.name)
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", e.ldflags, "-o", path, e.pkg)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("building %s: %v", e.name, err)
		}
		if err := checkPaths(path); err != nil {
			return err
		}
		info, err := buildinfo.ReadFile(path)
		if err != nil {
			return err
		}
		for _, d := range info.Deps {
			if d.Replace != nil {
				d = d.Replace
			}
			modules[d.Path] = d.Version
		}
	}

	notices, err := thirdParty(modules)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	folder := "beagle-" + version
	name := filepath.Join(out, folder+"-windows-amd64.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	day := time.Now().UTC().Truncate(24 * time.Hour)
	add := func(as string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: folder + "/" + as, Method: zip.Deflate, Modified: day})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	for _, e := range exes {
		data, err := os.ReadFile(filepath.Join(work, e.name))
		if err != nil {
			return err
		}
		if err := add(e.name, data); err != nil {
			return err
		}
	}
	for _, f := range []string{"LICENSE", "README.md"} {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := add(f, data); err != nil {
			return err
		}
	}
	if err := add("THIRD-PARTY-NOTICES.txt", notices); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s (%.1f MB)\n", name, float64(buf.Len())/(1<<20))
	return nil
}

// checkPaths fails when the executable names a folder of this machine: the
// user's home, the Go folders or the repository.
func checkPaths(exe string) error {
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	data = bytes.ToLower(data)
	var dirs []string
	if d, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, d)
	}
	if d, err := os.Getwd(); err == nil {
		dirs = append(dirs, d)
	}
	for _, v := range []string{"GOROOT", "GOPATH", "GOMODCACHE", "GOCACHE"} {
		if b, err := exec.Command("go", "env", v).Output(); err == nil {
			dirs = append(dirs, strings.TrimSpace(string(b)))
		}
	}
	for _, d := range dirs {
		if len(d) < 4 {
			continue
		}
		for _, form := range []string{filepath.ToSlash(d), filepath.FromSlash(d)} {
			if bytes.Contains(data, []byte(strings.ToLower(form))) {
				return fmt.Errorf("%s names the local folder %s", filepath.Base(exe), form)
			}
		}
	}
	return nil
}

// thirdParty collects the notices: the Go distribution's, each linked
// module's, the libraries bundled in them and the fonts'.
func thirdParty(modules map[string]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("Beagle includes the following third-party software and data.\n")
	section := func(title string, texts ...[]byte) {
		fmt.Fprintf(&b, "\n%s\n%s\n%s\n\n", strings.Repeat("=", 72), title, strings.Repeat("=", 72))
		for i, t := range texts {
			if i > 0 {
				b.WriteString("\n")
			}
			b.Write(bytes.TrimRight(bytes.ReplaceAll(t, []byte("\r\n"), []byte("\n")), "\n"))
			b.WriteString("\n")
		}
	}

	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goroot)), "LICENSE"))
	if err != nil {
		return nil, err
	}
	section("Go ("+runtime.Version()+"), its runtime and standard library", text)

	dirs := map[string]string{}
	var paths []string
	for p := range modules {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", p).Output()
		if err != nil {
			return nil, fmt.Errorf("go list -m %s: %v", p, err)
		}
		dirs[p] = strings.TrimSpace(string(dir))
		text, err := licence(dirs[p])
		if err != nil {
			return nil, fmt.Errorf("%s: %v", p, err)
		}
		section(p+" "+modules[p], text)
	}
	for _, x := range bundled {
		dir, ok := dirs[x.module]
		if !ok {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(x.path)))
		if err != nil {
			return nil, err
		}
		section(x.name+" (in "+x.module+")", text)
	}
	for _, x := range local {
		var texts [][]byte
		for _, f := range x.files {
			text, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			texts = append(texts, text)
		}
		section(x.name, texts...)
	}
	section("GCC and mingw-w64 runtime libraries", []byte(toolchainNote))
	return b.Bytes(), nil
}

// licence reads the licence file at the top of a module's folder.
func licence(dir string) ([]byte, error) {
	for _, n := range []string{"LICENSE", "LICENSE.txt", "LICENSE.md", "COPYING", "LICENCE"} {
		if text, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			return text, nil
		}
	}
	return nil, fmt.Errorf("no licence file in the module")
}
