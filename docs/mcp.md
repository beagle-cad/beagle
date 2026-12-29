# Beagle's MCP server

`beaglecon mcp` lets an AI agent (Claude Code, or any MCP client) build
Eagle 9 designs without a window. It can make schematics, boards and
library parts, place and connect parts, route and check boards, and
write verified manufacturing files.

It speaks MCP (JSON-RPC 2.0, one message per line) on stdin and stdout,
and needs no Eagle, GUI or hidden desktop.

The agents' own guide is `internal/mcp/guide.md`. It is compiled into the
server, so an agent in any project reads it with the `guide` tool, and
`initialize` tells agents to read it first. Its recipes are run by
`internal/mcp/guide_test.go`, so a guide that stops working fails the
tests.

## Setup

Build:

```
source ./env.sh
go build -o bin/beaglecon.exe ./cmd/beaglecon
```

**This repository:** `.mcp.json` at its root registers the server with
Claude Code:

```json
{"mcpServers": {"beagle": {"command": "bin/beaglecon.exe", "args": ["mcp"]}}}
```

Claude Code asks once to approve a project's server. Servers start with
the session, so open a new session after building.

**Anywhere else** (your own designs, in another folder), add it for
yourself with absolute paths:

```
claude mcp add --scope user beagle -- C:/path/to/beagle/bin/beaglecon.exe mcp -root C:/path/to/designs
```

**Other clients** (Claude Desktop and others) run the same command:
`beaglecon.exe mcp` with the flags below.

| Flag | Meaning |
|---|---|
| `-root dir` | A directory the tools may read and write (repeatable). Default: the working directory. |
| `-lib dir` | A library directory, added to the library path (repeatable). |
| `-eagle` | Adds the folders of an Eagle installation on this machine for this run: `Documents\EAGLE\libraries` and the others, and the libraries Eagle downloaded (`%AppData%\Eagle\lbr`). |
| `-U file` | Settings to read, for the library path (`-U -` for none). Default: Beagle's own settings, so the server sees the libraries the GUI sees. Never written. |

## Libraries: Eagle's or Beagle's own

**Coming from Eagle?** Give the agent your Eagle libraries, one of two
ways:

- In Beagle's GUI: Control Panel, **Options > Directories... > Add EAGLE
  folders > OK**. The server reads the GUI's settings, so this is all it
  takes, for every later session.
- Without the GUI: start the server with `-eagle`:

  ```
  claude mcp add --scope user beagle -- C:/path/to/beagle/bin/beaglecon.exe mcp -eagle -root C:/path/to/designs
  ```

`search_library` then finds the parts of your Eagle libraries (`rcl`,
`supply1`, `74xx-eu`, your own) beside Beagle's. Libraries copied from
another machine work the same with `-lib dir`.

**Without Eagle** the server uses Beagle's starter libraries in
`Documents\Beagle\libraries` (`beagle-passives`, `beagle-semiconductors`,
`beagle-ic`, `beagle-connectors`, `beagle-supply`, `beagle-frames`),
written there at the first start of the GUI or the server, with its CAM
jobs and design rules. Beagle includes none of Eagle's libraries.

## Tools

| Tool | What it does |
|---|---|
| `guide` | The agents' guide, by topic. |
| `open` | Opens a .sch, .brd or .lbr, with its schematic or board partner; `create: true` starts a new one. |
| `save` | Writes a drawing. A linked schematic and board are saved (and renamed, with `as`) together. `as` refuses existing files unless `overwrite: true`. |
| `close` | Closes a drawing and its partner. Refuses unsaved changes unless `discard: true`. |
| `describe` | A drawing's summary (with a board's outline), parts, one part with its pins or pads (and a package's bounds), nets or signals (with track widths), one net, layers, or a library's contents. Lists can be filtered and paged. |
| `render` | A PNG of a sheet, a board or a library object, and optionally a file. |
| `search_library` | Devices or packages in the libraries in use. A plain word also matches inside names, a few common words have synonyms (barrel, header, terminal, ceramic...), and when nothing matches every word the best partial hits come back with a hint on Eagle's naming. `add` is the name `add_part` takes. |
| `describe_device` | A device's package and its size, prefix, gates, and each pin with its direction and pads. |
| `run` | Any Eagle command text: UNDO, library editing, pours, holes, texts, exports. Refuses commands that would block (AUTO) or switch drawings. |
| `help` | Beagle's help for a command. |
| `add_part` | ADD, VALUE, and INVOKE for further gates. Refuses positions where pins would touch; warns about overlapping symbols and missing values. Returns the pins. |
| `connect` | Puts pins (by pin name or pad) on a net: a labelled stub at each pin in a schematic, SIGNAL in a board without one. Checks each pin, and takes back stubs that would join something else. |
| `create_board` | BOARD from a saved schematic. |
| `disconnect` | Takes pins off their nets (deletes the stub and label `connect` drew). |
| `rename_net` | Renames a net on every segment and sheet, or a signal of a board without a schematic. |
| `drawings` | Lists the open drawings: kind, unsaved changes, partner, routing. |
| `set_outline` | Replaces the board outline with a rectangle or a polygon. |
| `design_rules` | Reads and sets the board's design rules (Eagle's names, values with units), or loads a .dru. `rule_warnings` lists what Eagle's plausibility check would ask about before a DRC. |
| `net_class` | Defines a net class (track width, clearance, via drill) and puts nets in it. |
| `place` | Moves, turns and flips elements, then RATSNEST. Checks each element arrived (a locked one fails). Warns about overlaps and elements outside the outline. |
| `check` | ERC or DRC, the schematic and board's consistency, and airwires left; with DRC, `rule_warnings` as `design_rules` gives them. Read-only. |
| `silkscreen` | Every part label (NAME, VALUE) and silkscreen text with its position, how it is drawn, and its bounds as the Gerbers draw it, and what each overlaps on its side: pads, smds, vias, holes, other parts' outlines, other labels and texts, the board's edge, outside the board. `printed` says whether the default CAM job prints it. Beagle's check, not Eagle's DRC. Read-only. |
| `labels` | Sets part labels in one call (one UNDO step): position, rotation, size, ratio, align, layer, visible. Smashes as needed; refuses the whole call if one label is wrong. Returns the labels with their overlaps. |
| `autoroute` | Routes with the board's settings, TopRouter off unless asked, and stops after two complete variants (`stop_when_complete`). `effort` sets Eagle's Effort (low, medium, high), stored in the board. Call it again until `running` is false. Tools on a board being routed report it busy. |
| `cam` | Gerbers, drills, pick and place and BOM from the saved board (Beagle's default job or an Eagle .cam), read back and checked: opens, shorts, holes. Refuses a board with airwires unless `force: true`. |

## Rules

- **Units:** millimetres and degrees in every tool. The exception is
  command text in `run`, which uses the drawing's grid unit unless the
  numbers carry units.
- **Saving:** nothing is written until `save`. When the server stops,
  unsaved drawings are named on stderr and lost.
- **Questions** Eagle would ask take their default answer.
- **Paths** given to tools must lie inside a root. `run` text is not
  confined (`WRITE`, `EXPORT`, `SCRIPT`, `RUN` can name any file); the
  client's permission prompt guards that. `run` refuses commands that
  open, close or switch drawings.
- **One request at a time.** Most calls take milliseconds. Slower ones:
  - `autoroute` waits up to 50 s per call;
  - DRC on a large board with pours can take over a minute;
  - `cam` with verification takes a second or two.
- **Limits:**
  - hierarchical designs: `describe` lists only the main schematic;
  - files open in the Beagle GUI at the same time: the GUI does not
    reload them.

## Python client

`tools/pybeagle/mcpclient.py` starts the server and calls its tools
(standard library only), for scripts and tests:

```python
from mcpclient import Beagle
with Beagle(root=r"C:\work") as b:
    b.call("open", path="led.sch", create=True)
    b.call("add_part", path="led.sch", device="R@rcl", x=25.4, y=25.4)
```

`python tools/pybeagle/mcpclient.py -root dir < calls.jsonl` runs tool
calls from JSON lines (`{"tool": ..., "args": {...}}`) in one session.

## Tests

`go test ./internal/mcp/` runs everything over pipes, with no local data:
the tests draw their own library through the server.

- `protocol_test.go`: the protocol itself. Versions, notifications,
  errors, a 200 KB request, a tool that panics, and each tool's schema
  against its argument struct.
- `tools_test.go`, `board_test.go`: each tool, plus:
  - placements that touch or overlap;
  - saving a linked pair under a new name;
  - designs over several sheets;
  - odd names and values;
  - file commands inside `run`;
  - a new SMD part from library to verified Gerbers.
- `abuse_test.go`: about 70 malformed or out-of-range calls. Each must
  give a clean error, and the server must keep serving.
- `labels_test.go`: labels and the silkscreen check. Default labels and
  their bounds, setting every property, UNDO, overlaps with pads, outlines,
  labels, vias, the edge and outside the board, clearance, bottom-side
  labels, hidden labels, labels following a moved part, save and reopen,
  and refused calls that change nothing.
- `vet_test.go`:
  - the repair tools (`disconnect`, `rename_net`, `drawings`);
  - save-as safety;
  - locked elements;
  - a board without a schematic, through to Gerbers;
  - an unlinked pair;
  - AUTO refused in `run`.
- `stress_test.go`: random operations on a linked pair (add, connect,
  disconnect, rename, delete, move, place, UNDO/REDO, classes, outlines,
  routing, saving). After every step the schematic and board must still
  agree, and the pair must read back the same. `BEAGLE_MCP_STRESS=n` and
  `BEAGLE_MCP_SEED=s` run it longer.
- Fuzz targets (`go test -fuzz`):
  - `FuzzHandleLine`: any line of input gives a proper reply.
  - `FuzzRun`: no command text makes the editor panic or hang.
- `guide_test.go`: every recipe and example in the guide, and every
  example in `help` (77, run in a fresh drawing each; 25 of them checked
  for their effect).
- `flasher_test.go`: a 555 LED flasher from nothing to a routed, saved
  board through MCP calls alone. `BEAGLE_MCP_OUT=dir` keeps its images.
