# Beagle

An independent, open-source PCB design tool, written in Go, that reads and
writes Eagle 9 files and follows Eagle's commands and workflow: schematic,
board and library editors, autorouter, DRC and ERC, CAM output, and an MCP
server for AI agents ([docs/mcp.md](docs/mcp.md)).

Beagle is not affiliated with or endorsed by Autodesk. EAGLE is a trademark
of Autodesk, Inc.

## Coming from Eagle: use your Eagle libraries

Beagle reads and writes Eagle 9 files as they are, so your schematics,
boards, libraries, CAM jobs, design rules, scripts and ULPs work without
conversion. Beagle does not look into an Eagle installation on its own;
tell it once to use yours:

At its start Beagle shows this in the Control Panel's Preview, with an
**Add EAGLE folders** button, for as long as the folders are not added.
One click there is all it takes. The same in the menus:

1. Start Beagle. In the Control Panel choose **Options > Directories...**
2. Click **Add EAGLE folders**. It appends the folders of your Eagle
   installation to each row: `Documents\EAGLE\libraries`, `design blocks`,
   `design rules`, `ulps`, `scripts`, `cam` and `projects`, and the
   libraries Eagle downloaded (`%AppData%\Eagle\lbr`, the "managed"
   libraries: `rcl`, `supply1`, `74xx-eu` and the rest).
3. Click **OK**.

Your Eagle libraries now show in the Control Panel and in ADD, next to
Beagle's own, and your projects under Projects. Beagle uses the folders in
place: nothing is copied, and a library you edit in Beagle is the file
Eagle reads. The button is grey when no Eagle folders are found; then
type the folders into the rows yourself, separated by `;` (for example a
copy of your libraries from another machine), or start Beagle with
`-libpath dir;dir`.

The MCP server reads the same settings, so an agent sees the libraries the
GUI sees. Without the GUI, `beaglecon mcp -eagle` adds the same folders
for that run ([docs/mcp.md](docs/mcp.md)).

Beagle does not include Eagle's libraries and cannot download them: they
come with an Eagle installation of your own.

## Starting without Eagle

At its first start Beagle makes `Documents\Beagle` with the folders
`libraries`, `design blocks`, `design rules`, `ulps`, `scripts`, `cam` and
`projects`, and puts a starter set of its own there: part libraries
(`beagle-passives`, `beagle-semiconductors`, `beagle-ic`,
`beagle-connectors`, `beagle-supply`, `beagle-frames`), two CAM jobs
(`beagle-2layer.cam`, `beagle-4layer.cam`) and design rules
(`beagle-default.dru`). They are yours to change: Beagle never writes
them again. Any library in Eagle 9 format put into `libraries` (or a
folder added in Options > Directories) is found as well. The generator of
the starter libraries is `tools/starterlib`.

## Building

Beagle is developed and tested on Windows. The command-line tool has no
cgo and also compiles for Linux and macOS, where it is untested.

The GUI uses cgo (Dear ImGui via cimgui-go, GLFW, OpenGL) and needs a
64-bit mingw-w64 GCC, such as WinLibs'. `env.sh` sets the environment; when
that GCC is not the first one on PATH, name its folder in `MINGW_BIN` or in
an `env.local.sh` (see `env.sh`).

```sh
source ./env.sh
go build -ldflags '-extldflags "-static"' -o bin/beagle.exe ./cmd/beagle   # GUI, statically linked
go build -o bin/beaglecon.exe ./cmd/beaglecon                             # command-line tool (no cgo)
go test ./...
```

`make dist` (or `go run ./tools/dist -version v`) writes the release
archive to `dist/`: both executables, `LICENSE`, this README and the
notices of the third-party software linked into them. The executables
need nothing beside them at run time.

## Test data

`testdata/` holds synthetic drawings only (generated boards, a schematic and
board pair, and Eagle's results for them; see `testdata/synth/README.md`),
and `go test ./...` runs on those. Tests that compare with material that
can't be in the repository skip when it is missing: Eagle's own example
boards, pictures of its windows, and designs that are not public. They look
for it in a validation folder of your own, named by `BEAGLE_PRIVATE` and
laid out as `internal/testfix` describes.

```sh
make test                                          # go vet and go test on the synthetic data
make test-private BEAGLE_PRIVATE=/path/to/folder   # with a validation folder
```

## Command-line tool

```sh
beaglecon roundtrip [-golden dir] paths...        # read + write files, compare byte for byte
beaglecon export-image [-layers 1,16,17,18,20] [-dpi 300] [-pour] [-sheet n] in.brd|in.sch out.png
beaglecon cam -job job.cam [-o dir|file.zip] board.brd   # run a CAM job (also: -X -dCAMJOB -jjob -odir board.brd)
beaglecon autoroute [-pre 'SET CONFIRM YES; RIPUP;'] [-signals 'GND VCC'] [-effort low|medium|high] [-stop 2] [-o out.brd] board.brd   # AUTO, writes board.pro
```

## GUI

```sh
beagle [files...] [-libpath dir;dir] [-projects dir]
beagle -c "GRID MM; MOVE 'R1' (10 10);" file.sch   # run commands after loading
beagle -screenshot out.png file.brd    # render with an invisible window, save, exit
beagle -bench 300 file.brd             # pan/zoom benchmark, prints frames per second
```

Each drawing opens in a window with menus, toolbars, a command line and a
status bar. A schematic and a board of the same name open together and stay
in step (forward and back annotation) when they are consistent; BOARD
creates the board from a schematic. ADD without a name opens the library
browser for the libraries marked with USE. Windows start docked as tabs;
drag a tab out to make it a separate window.

Commands are typed (Eagle syntax) or picked from the toolbar; left clicks
feed coordinates, right clicks give the command's alternate action, Esc
cancels. Typing over the drawing goes to the command line. The mouse wheel
zooms, middle drag pans.

Key assignments (`ASSIGN`), parameter aliases and libraries in use are saved
in `%AppData%\Beagle\beaglerc.json`; automated runs (`-screenshot`,
`-bench`) do not read or write it. At every editor start Beagle runs its
startup script; copy `internal/editor/beagle.scr` to
`%AppData%\Beagle\beagle.scr` to change the default key assignments or add
`MENU` text menus.

## Parity tests

`tools/parity` runs each script in `testdata/parity/cases` in Eagle (on the
hidden desktop, results cached in `testdata/parity/eagle`) and in Beagle,
and compares the written files byte for byte.

```sh
go run ./tools/parity [-run regexp] [-v] [-eagle]   # -eagle reruns Eagle
go test ./tools/parity                              # cached Eagle results only (what go test ./... runs)
```

## CAM comparison

Eagle's CAM output for the synthetic boards is kept under
`testdata/golden/camjobs` (made by `tools/camfab.py`), which `go test
./internal/fabcheck` holds Beagle's to; `go test ./internal/cam` compares
the cases under `testdata/golden/cam/NAME/{in,out}` of a validation folder
(made with `refharness con -- -X -dCAMJOB ...`). `tools/camcmp` renders
Gerber and drill files of both and counts differing pixels.

```sh
go run ./tools/camcmp [-dpi 1000] [-png dir] eagle_out_dir beagle_out_dir
go run ./tools/camcmp -render file.gbr out.png
```

## DRC comparison

`tools/drccheck` runs Eagle's DRC on boards (hidden desktop) and caches
the errors in `testdata/drc/eagle`; `tools/drccmp` compares Beagle's DRC
with them (by code, layer and position). `go test ./internal/drc` checks
the boards with cached results.

```sh
go run ./tools/drccheck board.brd ...
go run ./tools/drccmp [-v] board.brd ...   # -v lists unmatched errors
```

## Reference tooling

`tools/refharness` drives an Eagle 9.6.1 installation of your own (in
`eagle-9.6.1/`, or named by `BEAGLE_EAGLE_DIR`) on a hidden Windows desktop,
so its windows and dialogs never appear on screen. Dialogs are detected,
snapshotted (`BEAGLE_SNAPSHOT_DIR`), and the run is stopped.

```sh
refharness eagle -- -C "EXPORT IMAGE 'out.png' MONOCHROME 300; QUIT;" board.brd
refharness con -- -X -dCAMJOB -jjob.cam -ooutdir board.brd
refharness resave -out out/resave roots...                 # Eagle re-saves files as 9.6.1
refharness hidden -- program args...                       # run anything on the hidden desktop
```

Other tools: `tools/dtdgen` (generates `internal/eagle/zz_generated.go` from
the installed DTD), `tools/hersheygen` (font data), `tools/xmlstats` (writer
convention statistics), `tools/imgcmp` and `tools/imgbbox` (image comparison).

## Autodesk material

Beagle is not affiliated with or endorsed by Autodesk. EAGLE is a trademark
of Autodesk, Inc.

Beagle contains no Autodesk fonts, icons, libraries or other assets. The
Eagle installation, its manuals, captures of its windows and outputs
generated from its example files are local reference material only and are
never committed.

The vector font is the public-domain Hershey Roman Simplex set; see
`third_party/hershey/NOTICE`. The proportional and fixed fonts are
Liberation Sans and Liberation Mono (SIL Open Font License); see
`third_party/liberation/NOTICE`.

## Comparison tests against Eagle

Golden files are made by an Eagle installation. Those of the synthetic
drawings are in `testdata/golden`; the rest go to the validation folder.
Regenerate them with:

```sh
go build -o bin/refharness.exe ./tools/refharness
sh tools/goldens.sh          # or: synth | calib, and with a validation folder pair | resave | pour
go test ./internal/...       # golden tests skip when their files are absent
```

`tools/calib` measures schematic objects (texts, pins, labels, frames,
dashes) in Eagle's exports next to Beagle's: `go run ./tools/calib
measure -dir testdata/calib`, and `compare` writes side-by-side images.

## License

Apache License 2.0; see `LICENSE`.
